package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"heimdall/internal/api"
	"heimdall/internal/gitlab"
	"heimdall/internal/mock"
	"heimdall/internal/predictability"
	"heimdall/internal/service"
)

var (
	ctx   = context.Background()
	today = time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func setup(t *testing.T) (*service.Service, *mock.Fake, *fakeClock) {
	t.Helper()
	f := mock.Fixture(today)
	clk := &fakeClock{now: today.Add(9 * time.Hour)}
	s := service.New(f, service.Options{RootGroup: mock.FixtureRoot, Now: clk.Now})
	return s, f, clk
}

// The A.5 expected cards for the fixture estate.
func a5Cards() []api.GroupCard {
	return []api.GroupCard{
		{GroupTile: api.GroupTile{FullPath: mock.PathAlpha, Name: "Alpha Release Train", Segment: "alpha"},
			Children: []api.GroupTile{{FullPath: mock.PathAlphaTeam1, Name: "Team One", Segment: "team-1"}}},
		{GroupTile: api.GroupTile{FullPath: mock.PathBeta, Name: "Beta Release Train", Segment: "beta"},
			Children: []api.GroupTile{{FullPath: mock.PathBetaX, Name: "Team X", Segment: "x"}}},
		{GroupTile: api.GroupTile{FullPath: mock.PathDelta, Name: "Delta Release Train", Segment: "delta"},
			Children: []api.GroupTile{}},
	}
}

// A.5 table end to end (root, depth 3, outside root never offered; team-2 and
// gamma hidden; beta shown for its child; delta shown fail-open; heading 3;
// dedupe keeps first "Team One").
func TestGroups_A5Table(t *testing.T) {
	s, _, _ := setup(t)
	got, err := s.Groups(ctx, false)
	if err != nil {
		t.Fatalf("Groups error: %v", err)
	}
	if want := a5Cards(); !reflect.DeepEqual(got, want) {
		gj, _ := json.MarshalIndent(got, "", " ")
		wj, _ := json.MarshalIndent(want, "", " ")
		t.Fatalf("Groups =\n%s\nwant\n%s", gj, wj)
	}
	if len(got) != 3 {
		t.Errorf("card count = %d, want 3 ('Available ARTs (3)')", len(got))
	}
}

// §4.4: data check uses the report read, once per candidate, never for
// non-candidates, and never the iteration list.
func TestGroups_DataCheckReadsEachCandidateOnce(t *testing.T) {
	s, f, _ := setup(t)
	if _, err := s.Groups(ctx, false); err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		mock.PathAlpha: 1, mock.PathAlphaTeam1: 1, mock.PathAlphaTeam2: 1, mock.PathBeta: 1,
		mock.PathBetaX: 1, mock.PathGamma: 1, mock.PathDelta: 1,
		mock.PathAlphaSub: 0, mock.PathZeta: 0, mock.FixtureRoot: 0,
	}
	for p, n := range want {
		if got := f.Calls(mock.MethodReports, p); got != n {
			t.Errorf("Reports(%s) calls = %d, want %d", p, got, n)
		}
	}
	if got := f.TotalCalls(mock.MethodIterations); got != 0 {
		t.Errorf("data check must not read the iteration list (calls = %d)", got)
	}
	if got := f.Calls(mock.MethodDescendantGroups, mock.FixtureRoot); got != 1 {
		t.Errorf("DescendantGroups calls = %d, want 1", got)
	}
}

// §14.1 + §14.2: group list re-used within 5 min; refresh forces descendants
// AND the data check; failed reads (delta) are never remembered.
func TestGroups_FreshnessAndRefresh(t *testing.T) {
	s, f, _ := setup(t)
	mustGroups := func(refresh bool) {
		t.Helper()
		if _, err := s.Groups(ctx, refresh); err != nil {
			t.Fatal(err)
		}
	}
	mustGroups(false)
	mustGroups(false)
	if got := f.Calls(mock.MethodDescendantGroups, mock.FixtureRoot); got != 1 {
		t.Errorf("after 2 plain reads: descendants calls = %d, want 1", got)
	}
	if got := f.Calls(mock.MethodReports, mock.PathAlpha); got != 1 {
		t.Errorf("after 2 plain reads: Reports(alpha) = %d, want 1", got)
	}
	if got := f.Calls(mock.MethodReports, mock.PathDelta); got != 2 {
		t.Errorf("after 2 plain reads: Reports(delta) = %d, want 2 (errors never remembered)", got)
	}
	mustGroups(true)
	if got := f.Calls(mock.MethodDescendantGroups, mock.FixtureRoot); got != 2 {
		t.Errorf("after refresh: descendants calls = %d, want 2", got)
	}
	for _, p := range []string{mock.PathAlpha, mock.PathAlphaTeam1, mock.PathAlphaTeam2, mock.PathBeta, mock.PathBetaX, mock.PathGamma} {
		if got := f.Calls(mock.MethodReports, p); got != 2 {
			t.Errorf("after refresh: Reports(%s) = %d, want 2 (data check re-read with freshness forced)", p, got)
		}
	}
}

func TestGroups_TTLExpiry(t *testing.T) {
	s, f, clk := setup(t)
	_, _ = s.Groups(ctx, false)
	clk.Advance(4*time.Minute + 59*time.Second)
	_, _ = s.Groups(ctx, false)
	if got := f.Calls(mock.MethodDescendantGroups, mock.FixtureRoot); got != 1 {
		t.Errorf("within 5 min: descendants calls = %d, want 1", got)
	}
	clk.Advance(time.Second)
	_, _ = s.Groups(ctx, false)
	if got := f.Calls(mock.MethodDescendantGroups, mock.FixtureRoot); got != 2 {
		t.Errorf("at 5 min: descendants calls = %d, want 2", got)
	}
	if got := f.Calls(mock.MethodReports, mock.PathAlpha); got != 2 {
		t.Errorf("at 5 min: Reports(alpha) = %d, want 2", got)
	}
}

// §4.4 "the very same read the chart later uses" + §5.2 one read per group.
func TestGroups_WarmsReportsCache(t *testing.T) {
	s, f, _ := setup(t)
	_, _ = s.Groups(ctx, false)
	if _, err := s.Reports(ctx, mock.PathAlpha, false); err != nil {
		t.Fatal(err)
	}
	if got := f.Calls(mock.MethodReports, mock.PathAlpha); got != 1 {
		t.Errorf("Reports(alpha) calls = %d, want 1 (data check and chart share one read)", got)
	}
}

func TestGroups_DescendantsErrorVerbatim(t *testing.T) {
	f := mock.NewFake()
	const msg = "401 Unauthorized"
	f.SetError(mock.MethodDescendantGroups, "org/delivery", errors.New(msg))
	s := service.New(f, service.Options{RootGroup: "org/delivery"})
	_, err := s.Groups(ctx, false)
	if err == nil || err.Error() != msg {
		t.Fatalf("err = %v, want verbatim %q", err, msg)
	}
	f.SetError(mock.MethodDescendantGroups, "org/delivery", nil)
	if _, err := s.Groups(ctx, false); err != nil {
		t.Errorf("error must not be remembered; second call err = %v", err)
	}
	if got := f.Calls(mock.MethodDescendantGroups, "org/delivery"); got != 2 {
		t.Errorf("descendants calls = %d, want 2", got)
	}
}

func TestGroups_NothingEligibleIsEmptyNotNil(t *testing.T) {
	f := mock.NewFake()
	s := service.New(f, service.Options{RootGroup: "org/empty"})
	got, err := s.Groups(ctx, false)
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("Groups(empty estate) = %#v, %v; want empty non-nil, nil", got, err)
	}
}

// §4.4 "at most 8 in flight" through the real pipeline with the instrumented fake.
func TestGroups_DataCheckAtMost8InFlight(t *testing.T) {
	f := mock.NewFake()
	var desc []gitlab.Group
	for i := 0; i < 30; i++ {
		p := fmt.Sprintf("org/big/g%02d", i)
		desc = append(desc, gitlab.Group{ID: fmt.Sprint(i), FullPath: p, Name: p})
		f.SetIterations(p, []gitlab.IterationReport{{
			Iteration: gitlab.Iteration{IID: "1"},
			Report:    &gitlab.Report{BurnupTimeSeries: []gitlab.BurnupPoint{{Date: "2026-09-30"}}},
		}})
	}
	f.SetDescendants("org/big", desc)
	f.SetDelay(15 * time.Millisecond)
	s := service.New(f, service.Options{RootGroup: "org/big"})
	got, err := s.Groups(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 30 {
		t.Errorf("cards = %d, want 30", len(got))
	}
	if m := f.MaxInFlight(mock.MethodReports); m > 8 {
		t.Errorf("max Reports in flight = %d, must never exceed 8", m)
	}
	if got[0].FullPath != "org/big/g00" || got[29].FullPath != "org/big/g29" {
		t.Errorf("cards not in path order: first %s last %s", got[0].FullPath, got[29].FullPath)
	}
}

func iidsOf(its []api.Iteration) []string {
	out := []string{}
	for _, it := range its {
		out = append(out, it.IID)
	}
	return out
}

// §5.1: newest first, tie by numeric iid, unfiltered (upcoming included).
func TestIterations_OrderedNewestFirstUnfiltered(t *testing.T) {
	s, _, _ := setup(t)
	got, err := s.Iterations(ctx, mock.PathAlpha)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"8", "7", "6", "5", "9", "4", "3", "2", "1"}
	if ids := iidsOf(got); !reflect.DeepEqual(ids, want) {
		t.Errorf("order = %v, want %v", ids, want)
	}
	if got[0].State != "upcoming" {
		t.Errorf("upcoming iteration must be included (unfiltered), first state = %s", got[0].State)
	}
}

// §5.1 / §15.2: missing group → empty list, not an error.
func TestIterationsAndReports_MissingGroupEmpty(t *testing.T) {
	s, _, _ := setup(t)
	its, err := s.Iterations(ctx, "org/delivery/does-not-exist")
	if err != nil || its == nil || len(its) != 0 {
		t.Errorf("Iterations(missing) = %#v, %v; want empty non-nil, nil", its, err)
	}
	rs, err := s.Reports(ctx, "org/delivery/does-not-exist", false)
	if err != nil || rs == nil || len(rs) != 0 {
		t.Errorf("Reports(missing) = %#v, %v; want empty non-nil, nil", rs, err)
	}
	g, err := s.Iterations(ctx, mock.PathGamma)
	if err != nil || g == nil || len(g) != 0 {
		t.Errorf("Iterations(gamma, no iterations) = %#v, %v", g, err)
	}
}

func TestIterations_Cached(t *testing.T) {
	s, f, clk := setup(t)
	_, _ = s.Iterations(ctx, mock.PathAlpha)
	_, _ = s.Iterations(ctx, mock.PathAlpha)
	if got := f.Calls(mock.MethodIterations, mock.PathAlpha); got != 1 {
		t.Errorf("Iterations calls = %d, want 1", got)
	}
	_, _ = s.Iterations(ctx, mock.PathBetaX)
	if got := f.Calls(mock.MethodIterations, mock.PathBetaX); got != 1 {
		t.Errorf("different group must be a different question; calls = %d", got)
	}
	clk.Advance(5 * time.Minute)
	_, _ = s.Iterations(ctx, mock.PathAlpha)
	if got := f.Calls(mock.MethodIterations, mock.PathAlpha); got != 2 {
		t.Errorf("after 5 min Iterations calls = %d, want 2", got)
	}
}

func TestIterations_ErrorVerbatimNotCached(t *testing.T) {
	s, f, _ := setup(t)
	for i := 0; i < 2; i++ {
		_, err := s.Iterations(ctx, mock.PathDelta)
		if err == nil || err.Error() != mock.DeltaError {
			t.Fatalf("err = %v, want verbatim %q", err, mock.DeltaError)
		}
	}
	if got := f.Calls(mock.MethodIterations, mock.PathDelta); got != 2 {
		t.Errorf("Iterations(delta) calls = %d, want 2", got)
	}
}

// §5.2 + §7.1: normalised, newest first, null report preserved.
func TestReports_NormalisedAndOrdered(t *testing.T) {
	s, _, _ := setup(t)
	rs, err := s.Reports(ctx, mock.PathAlpha, false)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, r := range rs {
		ids = append(ids, r.IID)
	}
	if want := []string{"8", "7", "6", "5", "9", "4", "3", "2", "1"}; !reflect.DeepEqual(ids, want) {
		t.Errorf("order = %v, want %v", ids, want)
	}
	last := rs[len(rs)-1]
	if last.IID != "1" || last.Report != nil {
		t.Errorf("alpha iid 1 must keep report: null, got %+v", last.Report)
	}
	var over *api.IterationReport
	for i := range rs {
		if rs[i].IID == "5" {
			over = &rs[i]
		}
		if rs[i].Report == nil {
			continue
		}
		for _, p := range rs[i].Report.Series {
			if p.Remaining != p.Committed-p.Delivered {
				t.Errorf("iid %s %s: remaining %v != committed %v − delivered %v", rs[i].IID, p.Date, p.Remaining, p.Committed, p.Delivered)
			}
		}
	}
	if over == nil || over.Report == nil {
		t.Fatal("iid 5 missing")
	}
	sp := over.Report.Series[len(over.Report.Series)-1]
	if sp.Remaining >= 0 {
		t.Errorf("over-delivered iid 5 last point remaining = %v, want negative (not clamped)", sp.Remaining)
	}
	if over.Report.Totals.Delivered.Weight <= over.Report.Totals.Committed.Weight {
		t.Errorf("totals not mapped from stats: %+v", over.Report.Totals)
	}
}

// §15.9 + §5.2.
func TestReports_FreshnessRules(t *testing.T) {
	s, f, clk := setup(t)
	read := func(refresh bool) {
		t.Helper()
		if _, err := s.Reports(ctx, mock.PathAlpha, refresh); err != nil {
			t.Fatal(err)
		}
	}
	read(false)
	read(false) // e.g. opening a 2nd iteration of the same group
	if got := f.Calls(mock.MethodReports, mock.PathAlpha); got != 1 {
		t.Errorf("two reads: calls = %d, want 1", got)
	}
	read(true)
	if got := f.Calls(mock.MethodReports, mock.PathAlpha); got != 2 {
		t.Errorf("refresh: calls = %d, want 2", got)
	}
	read(false)
	if got := f.Calls(mock.MethodReports, mock.PathAlpha); got != 2 {
		t.Errorf("after refresh plain read: calls = %d, want 2", got)
	}
	if got := f.TotalCalls(mock.MethodIterations); got != 0 {
		t.Errorf("Reports refresh must never re-read the iteration list (calls = %d)", got)
	}
	if got := f.TotalCalls(mock.MethodDescendantGroups); got != 0 {
		t.Errorf("Reports refresh must never re-read the group list (calls = %d)", got)
	}
	clk.Advance(5 * time.Minute)
	read(false)
	if got := f.Calls(mock.MethodReports, mock.PathAlpha); got != 3 {
		t.Errorf("after TTL: calls = %d, want 3", got)
	}
}

func TestReports_ConcurrentSingleFlight(t *testing.T) {
	s, f, _ := setup(t)
	release := f.Hold()
	const n = 8
	var wg sync.WaitGroup
	errs := make([]error, n)
	lens := make([]int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			rs, err := s.Reports(ctx, mock.PathBetaX, false)
			errs[i], lens[i] = err, len(rs)
		}(i)
	}
	time.Sleep(50 * time.Millisecond)
	release()
	wg.Wait()
	if got := f.Calls(mock.MethodReports, mock.PathBetaX); got != 1 {
		t.Errorf("simultaneous reads: calls = %d, want 1", got)
	}
	for i := range errs {
		if errs[i] != nil || lens[i] != 9 {
			t.Errorf("caller %d: %d reports, %v; want 9, nil", i, lens[i], errs[i])
		}
	}
}

func TestReports_ErrorVerbatimNotCached(t *testing.T) {
	s, f, _ := setup(t)
	for i := 0; i < 2; i++ {
		_, err := s.Reports(ctx, mock.PathDelta, false)
		if err == nil || err.Error() != mock.DeltaError {
			t.Fatalf("err = %v, want verbatim %q", err, mock.DeltaError)
		}
	}
	if got := f.Calls(mock.MethodReports, mock.PathDelta); got != 2 {
		t.Errorf("Reports(delta) calls = %d, want 2 (asked again immediately)", got)
	}
}

func TestReports_DifferentGroupsDifferentQuestions(t *testing.T) {
	s, f, _ := setup(t)
	a, _ := s.Reports(ctx, mock.PathAlpha, false)
	b, _ := s.Reports(ctx, mock.PathAlphaTeam1, false)
	if f.Calls(mock.MethodReports, mock.PathAlpha) != 1 || f.Calls(mock.MethodReports, mock.PathAlphaTeam1) != 1 {
		t.Error("each group must be fetched once")
	}
	if len(a) == 0 || len(b) == 0 || a[1].ID == b[1].ID {
		t.Error("answers for different groups must differ")
	}
	_, _ = s.Reports(ctx, mock.PathAlpha, true)
	_, _ = s.Reports(ctx, mock.PathAlphaTeam1, false)
	if got := f.Calls(mock.MethodReports, mock.PathAlphaTeam1); got != 1 {
		t.Errorf("refreshing alpha must not refetch team-1 (calls = %d)", got)
	}
}

// Results handed to different callers must not share mutable state with the
// cache: mutating one answer must not change the next one.
func TestReports_CallersCannotCorruptCache(t *testing.T) {
	s, _, _ := setup(t)
	a, _ := s.Reports(ctx, mock.PathAlpha, false)
	firstID := a[0].ID
	a[0].ID = "mutated"
	b, _ := s.Reports(ctx, mock.PathAlpha, false)
	if b[0].ID != firstID {
		t.Errorf("cached answer was mutated through a previous result: %q", b[0].ID)
	}
}

// Amendment C: every offered group (card, then its tiles, list order), each
// scored by §11.2 from the same reports /api/reports serves; summary = plain
// mean over the scored teams.
func TestPredictability_Fixture(t *testing.T) {
	s, _, _ := setup(t)
	got, err := s.Predictability(ctx, false)
	if err != nil {
		t.Fatalf("Predictability error: %v", err)
	}
	if got.Window != 4 {
		t.Errorf("window = %d, want 4", got.Window)
	}
	var want []api.TeamPredictability
	for _, card := range a5Cards() {
		for _, tile := range append([]api.GroupTile{card.GroupTile}, card.Children...) {
			team := api.TeamPredictability{FullPath: tile.FullPath, Name: tile.Name}
			if rs, err := s.Reports(ctx, tile.FullPath, false); err == nil {
				team.Score = predictability.Score(rs)
			}
			want = append(want, team)
		}
	}
	if !reflect.DeepEqual(got.Teams, want) {
		gj, _ := json.MarshalIndent(got.Teams, "", " ")
		wj, _ := json.MarshalIndent(want, "", " ")
		t.Fatalf("teams =\n%s\nwant\n%s", gj, wj)
	}

	var deviations, shares []float64
	for _, team := range want {
		if team.Score != nil {
			deviations = append(deviations, team.Score.AverageDeviation)
			shares = append(shares, team.Score.CompliantShare)
		}
	}
	if len(deviations) == 0 {
		t.Fatal("fixture must score at least one team")
	}
	mean := func(xs []float64) float64 {
		sum := 0.0
		for _, x := range xs {
			sum += x
		}
		return sum / float64(len(xs))
	}
	sum := got.Summary
	if sum.TeamsTotal != len(want) || sum.TeamsScored != len(deviations) {
		t.Errorf("summary counts = %d/%d, want %d/%d", sum.TeamsScored, sum.TeamsTotal, len(deviations), len(want))
	}
	if sum.AverageDeviation == nil || *sum.AverageDeviation != mean(deviations) {
		t.Errorf("summary averageDeviation = %v, want %v", sum.AverageDeviation, mean(deviations))
	}
	if sum.CompliantShare == nil || *sum.CompliantShare != mean(shares) {
		t.Errorf("summary compliantShare = %v, want %v", sum.CompliantShare, mean(shares))
	}
}

// Amendment C: nothing is read beyond the group list (the data check's reads
// serve the scores), and refresh forces them exactly like Groups(refresh).
func TestPredictability_ReadsAndRefresh(t *testing.T) {
	s, f, _ := setup(t)
	readable := []string{mock.PathAlpha, mock.PathAlphaTeam1, mock.PathBeta, mock.PathBetaX}
	mustPredictability := func(refresh bool) {
		t.Helper()
		if _, err := s.Predictability(ctx, refresh); err != nil {
			t.Fatal(err)
		}
	}
	mustPredictability(false)
	mustPredictability(false)
	for _, p := range readable {
		if got := f.Calls(mock.MethodReports, p); got != 1 {
			t.Errorf("after 2 plain reads: Reports(%s) = %d, want 1", p, got)
		}
	}
	if got := f.Calls(mock.MethodDescendantGroups, mock.FixtureRoot); got != 1 {
		t.Errorf("after 2 plain reads: descendants calls = %d, want 1", got)
	}
	if got := f.TotalCalls(mock.MethodIterations); got != 0 {
		t.Errorf("must not read the iteration list (calls = %d)", got)
	}
	mustPredictability(true)
	if got := f.Calls(mock.MethodDescendantGroups, mock.FixtureRoot); got != 2 {
		t.Errorf("after refresh: descendants calls = %d, want 2", got)
	}
	for _, p := range readable {
		if got := f.Calls(mock.MethodReports, p); got != 2 {
			t.Errorf("after refresh: Reports(%s) = %d, want 2 (one forced read, no extra)", p, got)
		}
	}
}

// Fail open: a team whose read fails (delta) is listed without a score.
func TestPredictability_FailedReadIsNoScore(t *testing.T) {
	s, _, _ := setup(t)
	got, err := s.Predictability(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, team := range got.Teams {
		if team.FullPath == mock.PathDelta {
			if team.Score != nil {
				t.Errorf("delta (read fails) score = %+v, want nil", team.Score)
			}
			return
		}
	}
	t.Errorf("delta must be listed: %+v", got.Teams)
}

func TestPredictability_GroupsErrorVerbatim(t *testing.T) {
	f := mock.NewFake()
	const msg = "401 Unauthorized"
	f.SetError(mock.MethodDescendantGroups, "org/delivery", errors.New(msg))
	s := service.New(f, service.Options{RootGroup: "org/delivery"})
	if _, err := s.Predictability(ctx, false); err == nil || err.Error() != msg {
		t.Fatalf("err = %v, want verbatim %q", err, msg)
	}
}

func TestPredictability_NothingOfferedIsEmptyNotNil(t *testing.T) {
	s := service.New(mock.NewFake(), service.Options{RootGroup: "org/empty"})
	got, err := s.Predictability(ctx, false)
	if err != nil || got.Teams == nil || len(got.Teams) != 0 {
		t.Fatalf("Predictability(empty estate) = %#v, %v; want empty non-nil teams", got, err)
	}
	if got.Summary.TeamsTotal != 0 || got.Summary.TeamsScored != 0 ||
		got.Summary.AverageDeviation != nil || got.Summary.CompliantShare != nil {
		t.Errorf("summary = %+v, want zero counts and nil averages", got.Summary)
	}
}

// Amendment D: every offered team, the blocked issues of its current sprint; a failing team
// carries its message (fail open).
func TestBlocked_Fixture(t *testing.T) {
	s, f, _ := setup(t)
	got, err := s.Blocked(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Statuses, []string{"Blocked"}) {
		t.Errorf("statuses = %v", got.Statuses)
	}
	byPath := map[string]api.TeamBlocked{}
	for _, team := range got.Teams {
		byPath[team.FullPath] = team
	}
	team1 := byPath[mock.PathAlphaTeam1]
	if team1.OpenCount != 4 || !reflect.DeepEqual(team1.Sprints, []string{"Sprint 7"}) || team1.Error != nil {
		t.Errorf("team-1 = %+v", team1)
	}
	var iids []string
	for _, issue := range team1.Blocked {
		iids = append(iids, issue.IID+":"+issue.Status)
	}
	if !reflect.DeepEqual(iids, []string{"41:Blocked", "43:blocked"}) {
		t.Errorf("team-1 blocked = %v (case ignored, GitLab's spelling kept)", iids)
	}
	if delta := byPath[mock.PathDelta]; delta.Error == nil || *delta.Error != mock.DeltaError || len(delta.Blocked) != 0 {
		t.Errorf("delta = %+v, want its read error and nothing blocked", delta)
	}
	if alpha := byPath[mock.PathAlpha]; alpha.Error != nil || len(alpha.Blocked) != 1 || alpha.OpenCount != 1 {
		t.Errorf("alpha = %+v, want team-1's first issue (its subgroups' issues are its own)", alpha)
	}
	// Issue 41 is under alpha and team-1: the total counts it once.
	if got.Summary != (api.BlockedSummary{Blocked: 2, TeamsWithBlocked: 2, TeamsTotal: len(got.Teams)}) {
		t.Errorf("summary = %+v", got.Summary)
	}

	// Cached; refresh re-reads the sprints only.
	calls := f.Calls(mock.MethodSprintIssues, mock.PathAlphaTeam1)
	descendants := f.Calls(mock.MethodDescendantGroups, mock.FixtureRoot)
	if _, err := s.Blocked(ctx, false); err != nil {
		t.Fatal(err)
	}
	if got := f.Calls(mock.MethodSprintIssues, mock.PathAlphaTeam1); got != calls {
		t.Errorf("plain read: SprintIssues calls %d → %d, want cached", calls, got)
	}
	if _, err := s.Blocked(ctx, true); err != nil {
		t.Fatal(err)
	}
	if got := f.Calls(mock.MethodSprintIssues, mock.PathAlphaTeam1); got != calls+1 {
		t.Errorf("refresh: SprintIssues calls %d → %d, want one more", calls, got)
	}
	if got := f.Calls(mock.MethodDescendantGroups, mock.FixtureRoot); got != descendants {
		t.Errorf("refresh re-read the group list (%d → %d)", descendants, got)
	}
}

func TestSprintBlocked(t *testing.T) {
	s, _, _ := setup(t)
	got, err := s.SprintBlocked(ctx, mock.PathAlphaTeam1, "gid://gitlab/Iteration/10207", false)
	if err != nil {
		t.Fatal(err)
	}
	if got.OpenCount != 4 || len(got.Blocked) != 2 || got.Blocked[0].Title != "Checkout fails on expired cards" {
		t.Errorf("sprint 7 = %+v", got)
	}
	if got, _ := s.SprintBlocked(ctx, mock.PathAlphaTeam1, "gid://gitlab/Iteration/10206", false); got.OpenCount != 0 || got.Blocked == nil {
		t.Errorf("a sprint without issues = %+v (blocked must be [], not null)", got)
	}
	if _, err := s.SprintBlocked(ctx, mock.PathDelta, "x", false); err == nil || err.Error() != mock.DeltaError {
		t.Errorf("delta error = %v, want verbatim", err)
	}

	custom := service.New(mock.Fixture(today), service.Options{RootGroup: mock.FixtureRoot, BlockedStatuses: []string{"To do", "In progress"}})
	if got, _ := custom.SprintBlocked(ctx, mock.PathAlphaTeam1, "gid://gitlab/Iteration/10207", false); len(got.Blocked) != 2 ||
		!reflect.DeepEqual(got.Statuses, []string{"To do", "In progress"}) {
		t.Errorf("custom statuses = %+v", got)
	}
}
