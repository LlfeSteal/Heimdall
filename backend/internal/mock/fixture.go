package mock

import (
	"errors"
	"fmt"
	"math"
	"time"

	"heimdall/internal/gitlab"
)

// Fixture constants — the SPEC A.5 acceptance table, ROOT_GROUP = org/delivery.
const (
	FixtureRoot = "org/delivery"

	PathAlpha      = "org/delivery/alpha"            // data → card "alpha"
	PathAlphaTeam1 = "org/delivery/alpha/team-1"     // data → tile in alpha
	PathAlphaTeam2 = "org/delivery/alpha/team-2"     // all series empty → hidden
	PathAlphaSub   = "org/delivery/alpha/team-1/sub" // data, depth 3 → never offered
	PathBeta       = "org/delivery/beta"             // no data, child has data → card shown
	PathBetaX      = "org/delivery/beta/x"           // data → tile in beta
	PathGamma      = "org/delivery/gamma"            // no iterations, no children → hidden
	PathDelta      = "org/delivery/delta"            // every read fails → card (fail open)
	PathZeta       = "org/other/zeta"                // data, outside root → never offered

	// Team1ReportError is the verbatim TimeboxReport.error message of
	// alpha/team-1 iid 1 (GitLab refused to build that report).
	Team1ReportError = "Burnup chart could not be generated due to too many events"

	// DeltaError is the verbatim message every read of PathDelta fails with.
	DeltaError = "The resource that you are attempting to access does not exist or you don't have permission to perform this action"
)

// Display names deliberately differ from the last path segment so tests can
// tell the card label (segment) from the name.
var fixtureGroups = map[string]gitlab.Group{
	FixtureRoot:    {ID: "gid://gitlab/Group/100", FullPath: FixtureRoot, Name: "Delivery"},
	PathAlpha:      {ID: "gid://gitlab/Group/101", FullPath: PathAlpha, Name: "Alpha Release Train"},
	PathAlphaTeam1: {ID: "gid://gitlab/Group/102", FullPath: PathAlphaTeam1, Name: "Team One"},
	PathAlphaTeam2: {ID: "gid://gitlab/Group/103", FullPath: PathAlphaTeam2, Name: "Team Two"},
	PathAlphaSub:   {ID: "gid://gitlab/Group/104", FullPath: PathAlphaSub, Name: "Sub Team"},
	PathBeta:       {ID: "gid://gitlab/Group/105", FullPath: PathBeta, Name: "Beta Release Train"},
	PathBetaX:      {ID: "gid://gitlab/Group/106", FullPath: PathBetaX, Name: "Team X"},
	PathGamma:      {ID: "gid://gitlab/Group/107", FullPath: PathGamma, Name: "Gamma Release Train"},
	PathDelta:      {ID: "gid://gitlab/Group/108", FullPath: PathDelta, Name: "Delta Release Train"},
	PathZeta:       {ID: "gid://gitlab/Group/109", FullPath: PathZeta, Name: "Zeta"},
}

// FixtureGroup returns the fixture group for a path (zero value if unknown).
func FixtureGroup(path string) gitlab.Group { return fixtureGroups[path] }

// FixtureDescendants is what DescendantGroups(FixtureRoot) returns: NOT
// sorted, contains the root itself, a depth-3 group, a group outside the root
// and a duplicate of team-1 (same ID, different name, appearing LAST so
// keep-first must retain "Team One").
func FixtureDescendants() []gitlab.Group {
	dup := fixtureGroups[PathAlphaTeam1]
	dup.Name = "Team One (duplicate)"
	return []gitlab.Group{
		fixtureGroups[PathDelta],
		fixtureGroups[PathAlphaTeam1],
		fixtureGroups[FixtureRoot],
		fixtureGroups[PathAlpha],
		fixtureGroups[PathGamma],
		fixtureGroups[PathBetaX],
		fixtureGroups[PathBeta],
		fixtureGroups[PathAlphaTeam2],
		fixtureGroups[PathAlphaSub],
		fixtureGroups[PathZeta],
		dup,
	}
}

// Team1SprintIssues are the open issues of alpha/team-1's current sprint.
func Team1SprintIssues() []gitlab.SprintIssue {
	issue := func(iid int, title, status string) gitlab.SprintIssue {
		return gitlab.SprintIssue{
			ID: fmt.Sprintf("gid://gitlab/WorkItem/%d", 9000+iid), IID: fmt.Sprint(iid), Title: title,
			WebURL: fmt.Sprintf("https://gitlab.example.com/org/delivery/alpha/team-1/app/-/issues/%d", iid),
			Status: status, Iteration: "Sprint 7",
		}
	}
	return []gitlab.SprintIssue{
		issue(41, "Checkout fails on expired cards", "Blocked"),
		issue(42, "Export invoices as PDF", "In progress"),
		issue(43, "Waiting for the payment provider's sandbox", "blocked"),
		issue(44, "Refund flow", "To do"),
	}
}

// Fixture returns a Fake loaded with the A.5 estate. Dates are relative to
// today (UTC calendar day), so the "current" iteration is always live:
//
// Data-bearing groups (alpha, alpha/team-1, alpha/team-1/sub, beta/x, zeta)
// each have 9 two-week-ish iterations, stored OLDEST FIRST (GitLab's default
// due-date order — the backend must sort):
//
//	iid 1  closed    start today-89   (alpha: report null)
//	iid 2  closed    start today-75
//	iid 3  closed    start today-61   series stops 2 days before due
//	iid 9  closed    start today-47   7-day hardening sprint — TIED start with iid 4
//	iid 4  closed    start today-47
//	iid 5  closed    start today-33   over-delivered: delivered > committed at the end
//	iid 6  closed    start today-19   series stops 1 day before due
//	iid 7  current   start today-5    series up to YESTERDAY (no point for today)
//	iid 8  upcoming  start today+9    report with empty series
//
// Every series has scope added on day 3 and removed on day 8, and stalls
// (no progress) on some days. alpha/team-1 iid 1 carries a report error
// (Team1ReportError, null series). alpha/team-2 and beta have the same calendar
// but every series is empty (team-2 iid 1: report null). gamma has no
// iterations. Every read of delta fails with DeltaError.
//
// DORA (Amendment E): the data-bearing groups have 420 days of DAILY rows up to
// today, each with its own profile (alpha deploys several times a working day,
// beta/x about once a fortnight); beta answers `dora: null` (not available),
// gamma has nothing. alpha (its subgroups' included) and beta/x have projects,
// team-1 none; alpha has incidents in the last six months, closed and still
// open (one of them opened about 200 days ago); team-1 has none.
func Fixture(today time.Time) *Fake {
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	f := NewFake()
	f.SetDescendants(FixtureRoot, FixtureDescendants())

	type groupData struct {
		path   string
		seed   int
		scope0 float64
		mode   string // "data" | "empty"
	}
	for _, gd := range []groupData{
		{PathAlpha, 0, 40, "data"},
		{PathAlphaTeam1, 1, 30, "data"},
		{PathAlphaSub, 2, 20, "data"},
		{PathBetaX, 3, 24, "data"},
		{PathZeta, 4, 50, "data"},
		{PathAlphaTeam2, 5, 30, "empty"},
		{PathBeta, 6, 30, "empty"},
	} {
		f.SetIterations(gd.path, genIterations(today, gd.path, gd.seed, gd.scope0, gd.mode))
	}
	// Amendment D: team-1's current sprint (iid 7) has 4 open issues, 2 of them
	// with the status "Blocked"; alpha sees the first of them too, the others none.
	f.SetSprintIssues(PathAlphaTeam1, "gid://gitlab/Iteration/10207", Team1SprintIssues())
	// alpha's read includes its subgroups' issues (includeDescendants): team-1's first one.
	f.SetSprintIssues(PathAlpha, "gid://gitlab/Iteration/10107", Team1SprintIssues()[:1])
	f.SetIterations(PathGamma, nil)
	f.SetError("", PathDelta, errors.New(DeltaError))
	setDoraFixture(f, today)
	setFlowFixture(f, today)
	return f
}

// doraProfile shapes a group's generated DAILY DORA rows.
type doraProfile struct {
	seed        uint32
	perWorkDay  float64 // mean deployments on a working day (weekends: a tenth)
	leadHours   float64 // typical lead time for changes
	failureRate float64 // chance that a deployment day has an incident
	restoreMins float64 // typical time to restore service
	improving   bool    // lead time and failures fall over the year
}

var doraProfiles = map[string]doraProfile{
	PathAlpha:      {seed: 11, perWorkDay: 3.2, leadHours: 9, failureRate: 0.12, restoreMins: 50, improving: true},
	PathAlphaTeam1: {seed: 12, perWorkDay: 1.1, leadHours: 30, failureRate: 0.08, restoreMins: 180},
	PathAlphaSub:   {seed: 13, perWorkDay: 0.35, leadHours: 120, failureRate: 0.15, restoreMins: 600},
	PathBetaX:      {seed: 14, perWorkDay: 0.08, leadHours: 700, failureRate: 0.6, restoreMins: 2900},
	PathZeta:       {seed: 15, perWorkDay: 0.9, leadHours: 48, failureRate: 0.1, restoreMins: 240},
}

// doraFixtureDays is how far back the generated DAILY rows go (12 months + the current one).
const doraFixtureDays = 420

func setDoraFixture(f *Fake, today time.Time) {
	for path, p := range doraProfiles {
		f.SetDora(path, genDoraDays(today, p))
	}
	f.SetDoraUnavailable(PathBeta)

	project := func(path, name string, df, lt, ttrs, cfr *float64) gitlab.DoraProject {
		return gitlab.DoraProject{
			FullPath: path, Name: name, WebURL: "https://gitlab.example.com/" + path,
			Metrics: gitlab.DoraMetrics{DeploymentFrequency: df, LeadTimeForChanges: lt, TimeToRestoreService: ttrs, ChangeFailureRate: cfr},
		}
	}
	f.SetDoraProjects(PathAlpha, []gitlab.DoraProject{
		project(PathAlpha+"/checkout-api", "Checkout API", f64p(1.8), f64p(7*3600), f64p(40*60), f64p(0.04)),
		project(PathAlpha+"/storefront", "Storefront", f64p(1.2), f64p(11*3600), f64p(75*60), f64p(0.09)),
		project(PathAlphaTeam1+"/payments", "Payments", f64p(0.9), f64p(26*3600), f64p(2.5*3600), f64p(0.07)),
		project(PathAlphaSub+"/ledger", "Ledger", f64p(0.3), f64p(5.5*86400), f64p(9*3600), f64p(0.14)),
		project(PathAlpha+"/design-system", "Design System", f64p(0.05), f64p(9*86400), nil, f64p(0)),
		project(PathAlpha+"/handbook", "Handbook", nil, nil, nil, nil), // no deployment: no row
	})
	f.SetDoraProjects(PathBetaX, []gitlab.DoraProject{
		project(PathBetaX+"/legacy-portal", "Legacy Portal", f64p(0.07), f64p(26*86400), f64p(2*86400), f64p(0.5)),
	})

	f.SetIncidents(PathAlpha, alphaIncidents(today))
	f.SetIncidents(PathAlphaTeam1, nil)
	f.SetIncidents(PathBetaX, []gitlab.Incident{
		fixtureIncident(today, PathBetaX+"/legacy-portal", 3101, "Portal login loop after the certificate renewal", "HIGH", -40, 9, 2*24*60),
		fixtureIncident(today, PathBetaX+"/legacy-portal", 3102, "Nightly export missing rows", "MEDIUM", -12, 14, -1),
	})
}

// genDoraDays builds doraFixtureDays deterministic rows ending today, oldest first.
func genDoraDays(today time.Time, p doraProfile) []gitlab.DoraDay {
	days := make([]gitlab.DoraDay, 0, doraFixtureDays)
	for k := doraFixtureDays - 1; k >= 0; k-- {
		d := today.AddDate(0, 0, -k)
		age := float64(k) / doraFixtureDays // 1 = a year ago, 0 = today
		trend := 1.0
		if p.improving {
			trend = 0.6 + 0.8*age // a year ago 1.4×, today 0.6×
		}
		mean := p.perWorkDay
		if wd := d.Weekday(); wd == time.Saturday || wd == time.Sunday {
			mean /= 10
		}
		deployments := math.Floor(mean*2*noise(p.seed, k, 1) + noise(p.seed, k, 2))
		row := gitlab.DoraDay{Date: d.Format("2006-01-02"), DoraMetrics: gitlab.DoraMetrics{DeploymentFrequency: f64p(deployments)}}
		if deployments > 0 {
			lead := p.leadHours * 3600 * trend * (0.5 + noise(p.seed, k, 3))
			row.LeadTimeForChanges = f64p(math.Round(lead))
			incidents := 0.0
			if noise(p.seed, k, 4) < p.failureRate*trend {
				incidents = 1
			}
			row.ChangeFailureRate = f64p(incidents / deployments)
		}
		// A service is restored on most incident days, now and then on another day (an older incident).
		if r := noise(p.seed, k, 5); (row.ChangeFailureRate != nil && *row.ChangeFailureRate > 0 && r < 0.85) || r < 0.02 {
			restore := p.restoreMins * 60 * (0.4 + 1.2*noise(p.seed, k, 6))
			row.TimeToRestoreService = f64p(math.Round(restore))
		}
		days = append(days, row)
	}
	return days
}

// noise is a deterministic value in [0, 1) for (seed, day, salt).
func noise(seed uint32, k, salt int) float64 {
	h := seed*2654435761 ^ uint32(k)*40503 ^ uint32(salt)*2246822519
	h ^= h >> 15
	h *= 2654435761
	h ^= h >> 13
	return float64(h%10000) / 10000
}

func alphaIncidents(today time.Time) []gitlab.Incident {
	return []gitlab.Incident{
		fixtureIncident(today, PathAlpha+"/checkout-api", 2101, "Checkout returns 500 for saved cards", "CRITICAL", -2, 10, -1),
		fixtureIncident(today, PathAlphaTeam1+"/payments", 2102, "Refund webhook retries flood the queue", "HIGH", -6, 15, 95),
		fixtureIncident(today, PathAlpha+"/storefront", 2103, "Product images missing on the home page", "MEDIUM", -19, 8, 35),
		fixtureIncident(today, PathAlpha+"/checkout-api", 2104, "Payment provider timeout not handled", "HIGH", -27, 13, -1),
		fixtureIncident(today, PathAlpha+"/storefront", 2105, "Search returns stale prices", "LOW", -48, 9, 26*60),
		fixtureIncident(today, PathAlpha+"/checkout-api", 2106, "Release 4.12 rolled back: cart totals off by one cent", "CRITICAL", -73, 16, 50),
		fixtureIncident(today, PathAlphaSub+"/ledger", 2107, "Ledger reconciliation job stuck", "UNKNOWN", -121, 7, 7*60),
		fixtureIncident(today, PathAlpha+"/storefront", 2108, "CDN misconfiguration after the migration", "HIGH", -260, 11, 3*60),
		// Opened before a 6-month range and still open: read by the `state: opened` pass.
		fixtureIncident(today, PathAlphaSub+"/ledger", 2109, "Month-end ledger totals drift by a few cents", "LOW", -200, 14, -1),
	}
}

// The flow fixture (Amendment G): issues of the root's projects, opened and closed per complete
// week, k weeks before the current one (k = 1 is the last complete week). Over the 4 current weeks
// against the median of the 12 before: features opened stable (6 → 6), features closed up (4 → 6),
// defects opened down (5 → 3), defects closed stable (4 → 4).
var (
	flowBaseline = []int{4, 5, 3, 4, 6, 4, 2, 4, 5, 4, 3, 4} // k = 16 … 5, median 4
	flowCounts   = map[string]func(k int) int{
		"featuresOpened": func(k int) int { return flowWeek(k, []int{6, 5, 7, 6}, func(int) int { return 6 }) },
		"featuresClosed": func(k int) int { return flowWeek(k, []int{6, 7, 5, 6}, func(b int) int { return b }) },
		"defectsOpened":  func(k int) int { return flowWeek(k, []int{3, 2, 4, 3}, func(b int) int { return b + 1 }) },
		"defectsClosed":  func(k int) int { return flowWeek(k, []int{4, 4, 3, 5}, func(b int) int { return b }) },
	}
	flowProjects = []string{
		PathAlpha + "/checkout-api", PathAlphaTeam1 + "/payments", PathAlphaSub + "/ledger", PathBetaX + "/legacy-portal",
	}
)

// FlowFixtureWeeks is how many complete weeks back the flow fixture goes (more than the 16 read).
const FlowFixtureWeeks = 20

// flowWeek is week k's count: current[k-1] in the current weeks, baseline(flowBaseline) before.
func flowWeek(k int, current []int, baseline func(int) int) int {
	if k <= len(current) {
		return current[k-1]
	}
	return baseline(flowBaseline[(k-len(current)-1)%len(flowBaseline)])
}

// setFlowFixture stores the flow issues of FixtureRoot. Opened issues are still open; closed ones
// were opened long before the weeks read (so only their closing counts). Defects alternate between
// a type::bug label and the type INCIDENT; one item carries both kinds of label (a defect). The
// current week has an opened feature (left out: partial week), and one issue closed before the
// weeks read is never returned.
func setFlowFixture(f *Fake, today time.Time) {
	monday := today.AddDate(0, 0, -(int(today.Weekday())+6)%7)
	items := []FlowItem{}
	add := func(created time.Time, closed *time.Time, incident bool, labels ...string) {
		n := len(items) + 1
		project := flowProjects[n%len(flowProjects)]
		it := FlowItem{FlowIssue: gitlab.FlowIssue{
			ID: fmt.Sprintf("gid://gitlab/Issue/%d", 90000+n), Reference: fmt.Sprintf("%s#%d", project, 4000+n),
			CreatedAt: created.Format(time.RFC3339),
		}, Labels: labels, Incident: incident}
		if closed != nil {
			it.ClosedAt = strp(closed.Format(time.RFC3339))
		}
		items = append(items, it)
	}
	defect := func(created time.Time, closed *time.Time, i int) {
		if i%2 == 0 {
			add(created, closed, false, "type::bug")
		} else {
			add(created, closed, true) // an incident, without a label
		}
	}
	at := func(k, i int) time.Time { // the i-th event of week k: weekdays, office hours
		return monday.AddDate(0, 0, -7*k+i%5).Add(time.Duration(9+i%8) * time.Hour)
	}
	old := today.AddDate(0, 0, -7*(FlowFixtureWeeks+10))
	for k := 1; k <= FlowFixtureWeeks; k++ {
		for i := 0; i < flowCounts["featuresOpened"](k); i++ {
			add(at(k, i), nil, false, "type::feature")
		}
		for i := 0; i < flowCounts["featuresClosed"](k); i++ {
			closed := at(k, i)
			add(old, &closed, false, "type::feature", "frontend")
		}
		for i := 0; i < flowCounts["defectsOpened"](k); i++ {
			defect(at(k, i+2), nil, i)
		}
		for i := 0; i < flowCounts["defectsClosed"](k); i++ {
			closed := at(k, i+1)
			defect(old, &closed, i)
		}
	}
	// Both kinds of label: a defect (G.1), opened in the last complete week, closed in the current
	// one (left out: partial week). FlowFixtureCount adds it to defectsOpened's week 1.
	closed := today.Add(8 * time.Hour)
	add(at(1, 4), &closed, false, "type::feature", "type::bug")
	add(today.Add(10*time.Hour), nil, false, "type::feature") // the current week: left out
	gone := old.AddDate(0, 0, 7)
	add(old, &gone, false, "type::bug") // closed before the weeks read: never returned
	f.SetFlowIssues(FixtureRoot, items)
}

// FlowFixtureCount is the flow fixture's count of metric ("featuresOpened", "featuresClosed",
// "defectsOpened", "defectsClosed") in complete week k (1 = the last one), the item with both
// kinds of label included.
func FlowFixtureCount(metric string, k int) int {
	c := flowCounts[metric](k)
	if metric == "defectsOpened" && k == 1 {
		c++
	}
	return c
}

// fixtureIncident is an incident created dayOff days from today at hour (UTC), closed after
// openMins minutes (still open when openMins < 0).
func fixtureIncident(today time.Time, project string, iid int, title, severity string, dayOff, hour, openMins int) gitlab.Incident {
	created := today.AddDate(0, 0, dayOff).Add(time.Duration(hour) * time.Hour)
	in := gitlab.Incident{
		ID: fmt.Sprintf("gid://gitlab/Issue/%d", 70000+iid), IID: fmt.Sprint(iid), Title: title,
		WebURL:    fmt.Sprintf("https://gitlab.example.com/%s/-/issues/%d", project, iid),
		Severity:  severity,
		CreatedAt: created.Format(time.RFC3339),
	}
	if openMins >= 0 {
		in.ClosedAt = strp(created.Add(time.Duration(openMins) * time.Minute).Format(time.RFC3339))
	}
	return in
}

type iterPlan struct {
	iid      int
	startOff int
	length   int // due = start + length - 1
	state    string
	trimEnd  int // closed: trailing days missing from the series
	over     bool
	title    string
}

var plans = []iterPlan{
	{iid: 1, startOff: -89, length: 14, state: "closed"},
	{iid: 2, startOff: -75, length: 14, state: "closed"},
	{iid: 3, startOff: -61, length: 14, state: "closed", trimEnd: 2},
	{iid: 9, startOff: -47, length: 7, state: "closed", title: "Hardening 9"},
	{iid: 4, startOff: -47, length: 14, state: "closed"},
	{iid: 5, startOff: -33, length: 14, state: "closed", over: true},
	{iid: 6, startOff: -19, length: 14, state: "closed", trimEnd: 1},
	{iid: 7, startOff: -5, length: 14, state: "current"},
	{iid: 8, startOff: 9, length: 14, state: "upcoming"},
}

func genIterations(today time.Time, path string, seed int, scope0 float64, mode string) []gitlab.IterationReport {
	gid := fixtureGroups[path].ID
	var groupNum int
	fmt.Sscanf(gid, "gid://gitlab/Group/%d", &groupNum)
	out := make([]gitlab.IterationReport, 0, len(plans))
	for _, p := range plans {
		start := today.AddDate(0, 0, p.startOff)
		due := start.AddDate(0, 0, p.length-1)
		title := p.title
		if title == "" {
			title = fmt.Sprintf("Sprint %d", p.iid)
		}
		it := gitlab.Iteration{
			ID:        fmt.Sprintf("gid://gitlab/Iteration/%d", groupNum*100+p.iid),
			IID:       fmt.Sprint(p.iid),
			Title:     title,
			StartDate: strp(start.Format("2006-01-02")),
			DueDate:   strp(due.Format("2006-01-02")),
			State:     p.state,
		}
		ir := gitlab.IterationReport{Iteration: it}
		switch {
		case p.iid == 1 && (path == PathAlpha || path == PathAlphaTeam2):
			ir.Report = nil // `report: null` must be tolerated
		case p.iid == 1 && path == PathAlphaTeam1:
			ir.Report = &gitlab.Report{Error: &gitlab.ReportError{Code: "TOO_MANY_EVENTS", Message: Team1ReportError}}
		case mode == "empty" || p.state == "upcoming":
			sc := scope0 + float64(p.iid%3)
			ir.Report = &gitlab.Report{
				BurnupTimeSeries: []gitlab.BurnupPoint{},
				Stats: &gitlab.ReportStats{
					Total:      cwp(math.Ceil(sc/3), sc),
					Complete:   cwp(0, 0),
					Incomplete: cwp(math.Ceil(sc/3), sc),
				},
			}
		default:
			ir.Report = genReport(start, p, seed, scope0, today)
		}
		out = append(out, ir)
	}
	return out
}

// genReport builds a deterministic daily series with mid-iteration scope
// changes and stalls; stats reflect the iteration's last generated day
// (today for the current iteration, the due date for closed ones).
func genReport(start time.Time, p iterPlan, seed int, scope0 float64, today time.Time) *gitlab.Report {
	scope0 += float64((p.iid*7 + seed*3) % 9) // vary commitment per iteration
	add := float64(3 + (p.iid+seed)%4)        // scope added on day 3
	drop := float64(1 + (p.iid*seed)%3)       // scope removed on day 8
	vel := math.Round(scope0 / 10)
	if (p.iid+seed)%2 == 0 {
		vel-- // some sprints under-deliver
	}
	if p.over {
		vel += 3
	}
	lastGen := p.length - 1 // closed: through the due date
	seriesEnd := lastGen - p.trimEnd
	if p.state == "current" {
		lastGen = int(today.Sub(start).Hours() / 24) // today
		seriesEnd = lastGen - 1                      // series stops yesterday
	}
	var pts []gitlab.BurnupPoint
	var scope, comp float64
	for d := 0; d <= lastGen; d++ {
		scope = scope0
		if d >= 3 {
			scope += add
		}
		if d >= 8 {
			scope -= drop
		}
		if d > 0 && (d+seed+p.iid)%5 != 0 {
			comp += vel
		}
		limit := scope
		if p.over {
			limit = scope + 3
		}
		if comp > limit {
			comp = limit
		}
		if d <= seriesEnd {
			pts = append(pts, gitlab.BurnupPoint{
				Date:            start.AddDate(0, 0, d).Format("2006-01-02"),
				ScopeCount:      f64p(math.Ceil(scope / 3)),
				ScopeWeight:     f64p(scope),
				CompletedCount:  f64p(math.Floor(comp / 3)),
				CompletedWeight: f64p(comp),
			})
		}
	}
	inc := math.Max(0, scope-comp)
	return &gitlab.Report{
		BurnupTimeSeries: pts,
		Stats: &gitlab.ReportStats{
			Total:      cwp(math.Ceil(scope/3), scope),
			Complete:   cwp(math.Floor(comp/3), comp),
			Incomplete: cwp(math.Max(0, math.Ceil(scope/3)-math.Floor(comp/3)), inc),
		},
	}
}

func strp(s string) *string   { return &s }
func f64p(v float64) *float64 { return &v }
func cwp(count, weight float64) *gitlab.CountWeight {
	return &gitlab.CountWeight{Count: f64p(count), Weight: f64p(weight)}
}
