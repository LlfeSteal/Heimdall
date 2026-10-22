# DORA backend conformance checklist (Amendment E)

Scope: SPEC Amendment E, backend part: E.1 (source, chunks, `dora: null`, caching), E.2 (range), E.3
(aggregation), E.4 (levels), E.6 (breakdown and incidents reads), E.8 (routes), the `DORA_ENVIRONMENT_TIERS`
configuration and `gitlabUrl` in `/api/config`. E.5 (screen) and E.7 (display formats) are frontend scope.

Run: `cd backend && GOFLAGS=-buildvcs=false go vet ./... && GOFLAGS=-buildvcs=false go test -race -count=1 ./...`

The new tests do not compile until the symbols below exist; that is expected. Every test was run green
against a throwaway reference implementation (outside the repository, `-race`), so a failing test means
the implementation is wrong, not the test.

---

## Builder brief

### Package layout

| Package | Change | Role |
|---|---|---|
| `internal/gitlab` | `types.go`: new types and 3 `Client` methods; `http.go` (or a new `dora.go`): the 3 queries + `DoraChunks` | raw GitLab DORA reads |
| `internal/dora` | **new**, pure (imports `api` and `gitlab` only) | E.2 range, E.3 aggregation, E.4 levels |
| `internal/mock` | `fake.go`: 3 methods, setters, recorders; `fixture.go`: DORA data | in-memory GitLab |
| `internal/service` | 3 caches + 4 methods, `Options.DoraTiers` | implements `api.Service` |
| `internal/api` | `types.go`: DORA types + `AppConfig.GitLabURL`; `router.go`: 4 routes, `api.Service` grows 4 methods | HTTP contract |
| `internal/config` | `DoraTiers`, `DeploymentTiers` | env |
| `cmd/heimdall` | pass `cfg.DoraTiers` to `service.Options`, `cfg.GitLabURL` to `api.AppConfig` (`""` in mock mode) | wiring |

Dependencies: `dora` → {`api`, `gitlab`}; `service` → `dora`. `gitlab` must NOT import `dora` (cycle): this
is why the chunking (`DoraChunks`) lives in `gitlab`.

Existing test changed: `api.TestConfig` now expects the keys `groupTerm, rootGroup, gitlabUrl` (`gitlabUrl`
`""` in that harness).

### Pinned Go symbols (exact; the tests use them)

```go
// ---- internal/gitlab -------------------------------------------------------------------------
const DoraMaxRangeDays = 180

// DoraMetrics is a DoraMetric without its date (json tags = GraphQL names; null → nil).
type DoraMetrics struct {
	DeploymentFrequency  *float64 `json:"deploymentFrequency"`
	LeadTimeForChanges   *float64 `json:"leadTimeForChanges"`
	TimeToRestoreService *float64 `json:"timeToRestoreService"`
	ChangeFailureRate    *float64 `json:"changeFailureRate"`
}
// DoraDay is one row of group.dora.metrics(interval: DAILY). Date "YYYY-MM-DD".
type DoraDay struct {
	Date string `json:"date"`
	DoraMetrics          // embedded, no tag
}
// DoraProject is one project of group.dora.projects with its ALL metrics (all nil when GitLab sent
// `dora: null` or no row).
type DoraProject struct {
	FullPath string
	Name     string
	WebURL   string
	Metrics  DoraMetrics
}
// Incident is a node of group.issues(types: [INCIDENT]). Times are GitLab's ISO 8601 strings verbatim.
type Incident struct {
	ID        string
	IID       string
	Title     string
	WebURL    string
	Severity  string  // GitLab's IssuableSeverity verbatim (UNKNOWN, LOW, MEDIUM, HIGH, CRITICAL); "" when null
	CreatedAt string
	ClosedAt  *string // nil while open
}
// DoraChunk is the calendar days [Start, End] (UTC midnights, inclusive) covered by one request.
type DoraChunk struct{ Start, End time.Time }

func DoraChunks(start, end time.Time) []DoraChunk // E.1; newest first; nil/empty when start > end

// Client grows (implemented by *HTTPClient and *mock.Fake):
DoraDaily(ctx context.Context, groupFullPath string, start, end time.Time, tiers []string) (days []DoraDay, available bool, err error)
DoraProjects(ctx context.Context, groupFullPath string, start, end time.Time, tiers []string) ([]DoraProject, error)
Incidents(ctx context.Context, groupFullPath string, since time.Time) ([]Incident, error)

// ---- internal/dora ---------------------------------------------------------------------------
const DefaultMonths = 6
func ValidMonths(months int) bool                         // 3, 6, 12
func Range(today time.Time, months int) (start, end time.Time) // UTC midnights

type Metric string
const (
	DeploymentFrequency  Metric = "deploymentFrequency"
	LeadTimeForChanges   Metric = "leadTimeForChanges"
	TimeToRestoreService Metric = "timeToRestoreService"
	ChangeFailureRate    Metric = "changeFailureRate"
)
const (
	Elite  = "elite"
	High   = "high"
	Medium = "medium"
	Low    = "low"
)
func Level(m Metric, v float64) string
func Rated(m Metric, v *float64) api.DoraMetric            // nil → {nil, nil}; value copied
func FromGitLab(m gitlab.DoraMetrics) api.DoraMetrics      // a project's ALL values, rated
func Metrics(b api.DoraBucket) api.DoraMetrics             // a bucket's 4 values, rated

func Aggregate(days []gitlab.DoraDay, from, to time.Time) api.DoraBucket // E.3 over [from, to]; Partial false; rows outside ignored
func Monthly(days []gitlab.DoraDay, start, end time.Time) []api.DoraBucket // never nil
func Weekly(days []gitlab.DoraDay, start, end time.Time) []api.DoraBucket  // never nil
func Change(monthly []api.DoraBucket) api.DoraChange
func Build(days []gitlab.DoraDay, start, end time.Time) api.Dora    // Available true; Tiers left nil (the service sets it)
func Unavailable(start, end time.Time) api.Dora                       // Available false; Range set; zero Summary/Change; [] lists; Tiers nil

// ---- internal/api (types.go) ----------------------------------------------------------------
type AppConfig struct {
	GroupTerm string `json:"groupTerm"`
	RootGroup string `json:"rootGroup"`
	GitLabURL string `json:"gitlabUrl"`
}
type DoraMetric struct {
	Value *float64 `json:"value"`
	Level *string  `json:"level"` // "elite" | "high" | "medium" | "low" | null
}
type DoraMetrics struct {
	DeploymentFrequency  DoraMetric `json:"deploymentFrequency"`
	LeadTimeForChanges   DoraMetric `json:"leadTimeForChanges"`
	TimeToRestoreService DoraMetric `json:"timeToRestoreService"`
	ChangeFailureRate    DoraMetric `json:"changeFailureRate"`
}
type DoraSummary struct {
	DoraMetrics                    // embedded, no tag (Metrics & { deployments, incidents })
	Deployments float64 `json:"deployments"`
	Incidents   float64 `json:"incidents"`
}
type DoraChange struct { // percent | null
	DeploymentFrequency  *float64 `json:"deploymentFrequency"`
	LeadTimeForChanges   *float64 `json:"leadTimeForChanges"`
	TimeToRestoreService *float64 `json:"timeToRestoreService"`
	ChangeFailureRate    *float64 `json:"changeFailureRate"`
}
type DoraBucket struct {
	Start                string   `json:"start"` // YYYY-MM-DD, cut to the range
	End                  string   `json:"end"`
	Partial              bool     `json:"partial"`
	Deployments          float64  `json:"deployments"`
	Incidents            float64  `json:"incidents"`
	DeploymentFrequency  *float64 `json:"deploymentFrequency"`
	LeadTimeForChanges   *float64 `json:"leadTimeForChanges"`
	TimeToRestoreService *float64 `json:"timeToRestoreService"`
	ChangeFailureRate    *float64 `json:"changeFailureRate"`
}
type DoraRange struct {
	Start string `json:"start"`
	End   string `json:"end"`
}
type Dora struct { // GET /api/dora
	Available bool         `json:"available"`
	Tiers     []string     `json:"tiers"`
	Range     DoraRange    `json:"range"`
	Summary   DoraSummary  `json:"summary"`
	Change    DoraChange   `json:"change"`
	Monthly   []DoraBucket `json:"monthly"`
	Weekly    []DoraBucket `json:"weekly"`
}
type DoraSubteam struct {
	FullPath string       `json:"fullPath"`
	Name     string       `json:"name"`
	Metrics  *DoraMetrics `json:"metrics"` // nil on a failed read
	Error    *string      `json:"error"`
}
type DoraProject struct {
	FullPath string      `json:"fullPath"`
	Name     string      `json:"name"`
	WebURL   string      `json:"webUrl"`
	Metrics  DoraMetrics `json:"metrics"`
}
type DoraBreakdown struct { // GET /api/dora/breakdown
	Period   DoraRange     `json:"period"`
	Subteams []DoraSubteam `json:"subteams"`
	Projects []DoraProject `json:"projects"`
}
type DoraIncident struct {
	IID         string   `json:"iid"`
	Title       string   `json:"title"`
	WebURL      string   `json:"webUrl"`
	Severity    string   `json:"severity"`
	CreatedAt   string   `json:"createdAt"`
	ClosedAt    *string  `json:"closedAt"`
	OpenSeconds *float64 `json:"openSeconds"`
}
type DoraIncidents struct { // GET /api/dora/incidents
	Incidents []DoraIncident `json:"incidents"`
}
type DoraTeam struct {
	FullPath  string       `json:"fullPath"`
	Name      string       `json:"name"`
	Available bool         `json:"available"`
	Summary   *DoraMetrics `json:"summary"` // nil on a failed read
	Error     *string      `json:"error"`
}
type DoraTeams struct { // GET /api/dora/teams
	Range DoraRange  `json:"range"`
	Tiers []string   `json:"tiers"`
	Teams []DoraTeam `json:"teams"`
}

// api.Service grows:
Dora(ctx context.Context, group string, months int, refresh bool) (Dora, error)
DoraBreakdown(ctx context.Context, group string, months int, refresh bool) (DoraBreakdown, error)
DoraIncidents(ctx context.Context, group string, months int, refresh bool) (DoraIncidents, error)
DoraTeams(ctx context.Context, months int, refresh bool) (DoraTeams, error)

// ---- internal/service ------------------------------------------------------------------------
var DefaultDoraTiers = []string{"PRODUCTION"}
// Options grows:   DoraTiers []string   // empty → DefaultDoraTiers
// "today" for E.2 is the UTC day of Options.Now() (time.Now when nil) — the same clock as the caches.

// ---- internal/config -------------------------------------------------------------------------
var DeploymentTiers = []string{"PRODUCTION", "STAGING", "TESTING", "DEVELOPMENT", "OTHER"}
// Config grows:    DoraTiers []string   // DORA_ENVIRONMENT_TIERS, upper-cased, de-duplicated; unset → ["PRODUCTION"]

// ---- internal/mock ---------------------------------------------------------------------------
const (
	MethodDoraDaily    = "DoraDaily"
	MethodDoraProjects = "DoraProjects"
	MethodIncidents    = "Incidents"
)
func (f *Fake) SetDora(group string, days []gitlab.DoraDay)            // available, with these rows (nil = no row)
func (f *Fake) SetDoraUnavailable(group string)                        // `dora: null`
func (f *Fake) SetDoraProjects(group string, ps []gitlab.DoraProject)
func (f *Fake) SetIncidents(group string, is []gitlab.Incident)
func (f *Fake) LastDoraRange(method, group string) (start, end time.Time, tiers []string) // last DoraDaily / DoraProjects call
func (f *Fake) LastIncidentsSince(group string) time.Time
```

Fake behaviour: every new method goes through `enter` (counted per path, `SetError`, delay, `Hold`, and
`SetError("", path)` applies to them too, so delta fails every DORA read). `DoraDaily` returns the stored
rows whose date is in `[start, end]`, oldest first, with `available`; a group never set → no row and
`available: false` (like `group: null`). `DoraProjects` returns the stored list (`[]` when unset).
`Incidents(since)` returns the stored incidents created **or** closed at or after `since` (`[]` when unset),
in stored order. `LastDoraRange` / `LastIncidentsSince` record the arguments of the last call for that path
(case ignored, like the stored data).

### Fixture requirements (`mock.Fixture(today)`, for `GITLAB_MOCK=1` and `service.TestDora_FixtureEstate`)

- Deterministic DAILY rows relative to `today`, at least 400 days back, for alpha, alpha/team-1,
  alpha/team-1/sub, beta/x and zeta, with deployments, lead times, some incidents (CFR > 0) and restore times;
  the 6-month summary of alpha must have `deployments > 0` and `incidents > 0`.
- beta: `SetDoraUnavailable` (the "not available" state). gamma: nothing. delta: fails (existing `SetError("")`).
- Projects for alpha (≥ 1; others optional).
- Incidents for alpha inside the last 6 months: at least one closed and one still open. alpha/team-1: none.

### HTTP client contract (pinned by `gitlab/dora_http_test.go`)

- **DoraDaily**: one request per `DoraChunks` chunk (any order or concurrency). Variables: `fullPath`,
  `startDate`, `endDate` (`YYYY-MM-DD`), `interval: "DAILY"`, `environmentTiers` (list). Query contains
  `group(fullPath: $fullPath)`, `dora`, `metrics(` and the 4 field names. A single-day chunk `[d, d]` is
  requested as `startDate = d−1`, `endDate = d`; rows outside the chunk are dropped. Result: oldest first,
  each date once. `group.dora == null` or `group == null` → `([], false, nil)`. Any failed chunk → `(nil,
  false, err)` with the message verbatim.
- **DoraProjects**: variables `fullPath`, `startDate`, `endDate`, `environmentTiers`, `after`; query contains
  `projects(`, `includeSubgroups: true`, `interval: ALL`, `webUrl`, `pageInfo`; paginates on `after` until
  `hasNextPage` is false. A project's metrics = the first row of `dora.metrics` (none / `dora: null` → all
  nil). `dora: null` / `group: null` → `[]`, nil.
- **Incidents**: two passes, each every page: one with variable `createdAfter`, one with `closedAfter`, both
  `since.UTC().Format(time.RFC3339)` (`2026-04-01T00:00:00Z`); exactly one of the two is set (non-null) in any
  request. Query contains `issues(`, `types: [INCIDENT]`, `includeSubgroups: true`, `severity`, `createdAt`,
  `closedAt`, `webUrl`, `pageInfo`. Merged by `id` (first seen kept). `group: null` → `[]`. A failed pass fails
  the read.

### Service design points

- Caches (each `cache.New(opts.TTL, opts.CacheCapacity, opts.Now)`):
  `dora` keyed (group, range start, range end) → `{days, available}`; `doraProjects` keyed (group, period
  start, period end); `incidents` keyed (group, since). Every fetch under `within(s.readTimeout, …)`. Errors are
  never remembered (cache rule).
- `Dora`: range = `dora.Range(today, months)`; `Build` or `Unavailable`; `Tiers` = the configured tiers
  (copy, never nil). Never reads the group list.
- `DoraBreakdown`: `Groups(ctx, false)`; when `group` is a card's `FullPath` with children, one sub-team per
  child (card order) from the child's **cached `dora` read over the same range** (= `Build(...).Summary.DoraMetrics`,
  unavailable → `Unavailable(...).Summary.DoraMetrics`, failed → `Metrics nil`, `Error` = message). A Groups
  failure → no sub-team (fail open). Projects: period = range, or `[end − 179 days, end]` when the range has
  more than 180 days; `FromGitLab` per project, GitLab order; a projects failure fails the call. `refresh`
  forces the projects read **and** the sub-teams' DAILY reads, never the group list. Lists never nil.
- `DoraIncidents`: `since` = range start; `openSeconds` = closedAt − createdAt in seconds (closed only);
  ordered by createdAt newest first (stable). Never nil.
- `DoraTeams`: `Groups(ctx, false)` (an error → returned verbatim); `offeredTeams` order; per team the cached
  `dora` read (≤ `groups.MaxInFlight` in flight, `recover` → error, like `Blocked`); `Summary` = the summary
  metrics (also when unavailable: null values), nil on error. `Teams` and `Tiers` never nil.

### Router design points

- `months`: `""` or missing → 6; exactly `"3"`, `"6"`, `"12"` accepted; anything else → 400 `{error}` before
  any read. `group` checked first on the three group routes (missing/empty → 400).
- Service error → 502 `{error}` verbatim. `refresh` on iff `"1"`.

---

## Checklist

| # | Requirement | § | Pinned by |
|---|---|---|---|
| **E.2 range** | | | |
| 1 | `months ∈ {3, 6, 12}`; default 6 | E.2 | `dora.TestValidMonths` |
| 2 | `end` = today (UTC calendar day, time of day ignored, any input zone) | E.2, ledger #9 | `dora.TestRange` |
| 3 | `start` = the 1st of the month `months` months before today's month (6 on 2026-10-22 → 2026-04-01) | E.2 | `dora.TestRange` (incl. year wrap, month end) |
| 4 | The service's today is its clock (`Options.Now`) | E.2 | `service.TestDora_ReadAggregateAndCache` (range checked on the fake) |
| **E.1 source** | | | |
| 5 | DAILY read: `fullPath`, `startDate`, `endDate`, `interval DAILY`, `environmentTiers` | E.1 | `gitlab.TestHTTPClient_DoraDaily_OneRequest` |
| 6 | Rows decoded with nulls kept as null; returned oldest first | E.1 | `gitlab.TestHTTPClient_DoraDaily_OneRequest`, `…_ChunksAndSingleDayRule` |
| 7 | Chunks of ≤ 180 days, newest first, anchored on the range end | E.1 | `gitlab.TestDoraChunks`, `gitlab.TestHTTPClient_DoraDaily_TwelveMonthsThreeRequests` |
| 8 | One request per chunk (12 months → 3) | E.1 | `gitlab.TestHTTPClient_DoraDaily_TwelveMonthsThreeRequests` |
| 9 | Single-day chunk read as the two-day range ending on it; the extra day dropped | E.1 | `gitlab.TestDoraChunks`, `gitlab.TestHTTPClient_DoraDaily_ChunksAndSingleDayRule` |
| 10 | Any failed chunk fails the whole read, message verbatim, no data | E.1, §13 | `gitlab.TestHTTPClient_DoraDaily_FailedChunkFailsTheRead` |
| 11 | `dora: null` (or `group: null`) → success, `available: false`, no data | E.1 | `gitlab.TestHTTPClient_DoraDaily_Unavailable`, `service.TestDora_UnavailableAndErrors` |
| 12 | `environmentTiers` = `DORA_ENVIRONMENT_TIERS` (default `PRODUCTION`) and reported as `tiers` | E.1, E.8 | `service.TestDora_TiersOption`, `service.TestDora_ReadAggregateAndCache`, `api.TestDoraRoute_Contract` |
| 13 | `DORA_ENVIRONMENT_TIERS`: comma-separated, case ignored, duplicates dropped, default `PRODUCTION` | E.1 | `config.TestLoad_DoraTiers` |
| 14 | Unknown tier → start-up (`config.Load`) error naming the variable | E.1 | `config.TestLoad_DoraTiers` |
| 15 | Cached like the reports: one read per question per 5 min; a range is a different question | E.1, §14.1 | `service.TestDora_ReadAggregateAndCache` |
| 16 | Failed reads never remembered | §14.1 | `service.TestDora_UnavailableAndErrors`, `service.TestDoraBreakdown_FailOpenPerTile` |
| 17 | `refresh=1` forces only the DORA reads, never the group list | E.1 | `service.TestDora_ReadAggregateAndCache`, `service.TestDoraBreakdown_Refresh`, `service.TestDoraIncidents`, `service.TestDoraTeams`, `api.TestDoraRoute_Refresh` |
| **E.3 aggregation** | | | |
| 18 | `deployments(d)` = deploymentFrequency, 0 when null | E.3 | `dora.TestAggregate_OneDay` |
| 19 | `incidents(d)` = round(CFR × max(deployments, 1)), 0 when CFR null; half rounds up; float noise absorbed | E.3 | `dora.TestAggregate_OneDay` |
| 20 | An incident on a day without deployment counts (CFR = incidents / 1) | E.3 | `dora.TestAggregate_OneDay` |
| 21 | Bucket = days inside the range only (never after today); rows outside ignored | E.3 | `dora.TestAggregate_WholeRange` (rows before/after) |
| 22 | deploymentFrequency = Σ deployments / \|D\|, days without a row counted | E.3 | `dora.TestAggregate_WholeRange`, `dora.TestMonthly`, `dora.TestWeekly_ISOWeeksCutToTheRange` |
| 23 | Lead time and restore time = median of the non-null daily values; null when none | E.3 | `dora.TestAggregate_WholeRange`, `dora.TestMonthly` |
| 24 | Median of an even count = mean of the two middle values | E.3 | `dora.TestAggregate_WholeRange` (5400), `dora.TestWeekly_…` |
| 25 | CFR = Σ incidents / max(Σ deployments, 1); null when both are 0; 0 when incidents 0 and deployments > 0 | E.3 | `dora.TestAggregate_OneDay`, `dora.TestWeekly_…` |
| 26 | summary = the whole range, with `deployments` and `incidents` | E.3, E.8 | `dora.TestBuild`, `api.TestDoraRoute_Contract` |
| 27 | monthly = each calendar month of the range, oldest first, cut to the range | E.3 | `dora.TestMonthly`, `dora.TestMonthly_OldestFirstOverTwelveMonths` |
| 28 | weekly = ISO weeks (Monday → Sunday) touching the range, oldest first, cut to the range, `partial` when cut | E.3 | `dora.TestWeekly_ISOWeeksCutToTheRange`, `dora.TestPartial_TodaysBucketIsAlwaysToDate` |
| 29 | The current month is `partial` (month to date) | E.3 | `dora.TestMonthly`, `dora.TestMonthly_OldestFirstOverTwelveMonths`, `api.TestDoraRoute_Contract` |
| 30 | change = (last − previous) / previous × 100; last = newest complete month, previous = the month before | E.3 | `dora.TestChange`, `dora.TestBuild` |
| 31 | change null when either value is null or previous is 0 (or fewer than two months to compare) | E.3 | `dora.TestChange` |
| **E.4 levels** | | | |
| 32 | Deployment frequency: ≥ 1 elite, ≥ 1/7 high, ≥ 1/30 medium, else low (boundaries inclusive) | E.4 | `dora.TestLevel_Thresholds` |
| 33 | Lead time: < 1 day elite, ≤ 7 days high, ≤ 30 days medium, else low | E.4 | `dora.TestLevel_Thresholds` |
| 34 | Time to restore: < 1 hour elite, < 1 day high, ≤ 7 days medium, else low | E.4 | `dora.TestLevel_Thresholds`, `dora.TestMetrics_ValuesAndLevels` (exactly 1 h → high) |
| 35 | CFR: ≤ 5 % elite, ≤ 10 % high, ≤ 15 % medium, else low (also for 1/20, 2/20, 3/20) | E.4 | `dora.TestLevel_Thresholds` |
| 36 | Level null when the value is null; JSON values `elite`/`high`/`medium`/`low` | E.4, E.8 | `dora.TestRated`, `dora.TestLevelNamesAndMetricNames`, `api.TestDoraRoute_Contract` |
| 37 | Summary and breakdown values carry a level (projects: GitLab's ALL values) | E.4, E.6 | `dora.TestMetrics_ValuesAndLevels`, `dora.TestFromGitLab`, `api.TestDoraBreakdownRoute_Contract` |
| **E.6 breakdown and incidents** | | | |
| 38 | A card with tiles: one sub-team per tile, its E.3 summary over the same range | E.6 | `service.TestDoraBreakdown_CardSubteamsAndProjects`, `api.TestDoraBreakdownRoute_Contract` |
| 39 | A sub-team uses the tile's own DORA read (same cache as `/api/dora`) | E.6 | `service.TestDoraBreakdown_CardSubteamsAndProjects` |
| 40 | A failed tile read → its row carries the message, metrics null (fail open) | E.6 | `service.TestDoraBreakdown_FailOpenPerTile` |
| 41 | A tile (or a group that is not a card) has no sub-team: `[]` | E.6 | `service.TestDoraBreakdown_CardSubteamsAndProjects`, `api.TestDoraBreakdownRoute_Contract` |
| 42 | Projects: `dora.projects(startDate, endDate, includeSubgroups: true)`, every page, `interval: ALL`, `environmentTiers` | E.6 | `gitlab.TestHTTPClient_DoraProjects` |
| 43 | Project with no row or `dora: null` → null values; `dora: null` group → `[]` | E.6 | `gitlab.TestHTTPClient_DoraProjects`, `gitlab.TestHTTPClient_DoraProjects_UnavailableIsEmpty` |
| 44 | Projects period = the range, or its last 180 days when longer; reported as `period` | E.6, E.5 | `service.TestDoraBreakdown_ProjectsPeriod`, `api.TestDoraBreakdownRoute_Contract` |
| 45 | Incidents: `issues(includeSubgroups: true, types: [INCIDENT])` with `createdAfter: start`, and with `closedAfter: start`, every page, merged by id | E.6 | `gitlab.TestHTTPClient_Incidents`, `service.TestDoraIncidents` (since = range start) |
| 46 | Incident fields `iid title webUrl severity createdAt closedAt`; `openSeconds` = closedAt − createdAt, else null | E.6, E.8 | `service.TestDoraIncidents`, `api.TestDoraIncidentsRoute_Contract` |
| 47 | Incidents ordered by createdAt, newest first | E.6 | `service.TestDoraIncidents`, `api.TestDoraIncidentsRoute_Contract` |
| 48 | Any failed incidents pass fails the read | E.6 | `gitlab.TestHTTPClient_Incidents_EmptyAndErrors` |
| **E.8 routes** | | | |
| 49 | `GET /api/dora` body keys exactly `available, tiers, range, summary, change, monthly, weekly`; `summary` = Metrics & `{deployments, incidents}`; Metric = `{value, level}`; Bucket keys exact | E.8 | `api.TestDoraRoute_Contract` |
| 50 | `GET /api/dora/breakdown` → `{period, subteams: [{fullPath, name, metrics, error}], projects: [{fullPath, name, webUrl, metrics}]}` | E.8 | `api.TestDoraBreakdownRoute_Contract` |
| 51 | `GET /api/dora/incidents` → `{incidents: [{iid, title, webUrl, severity, createdAt, closedAt, openSeconds}]}` | E.8 | `api.TestDoraIncidentsRoute_Contract` |
| 52 | `GET /api/dora/teams` → `{range, tiers, teams: [{fullPath, name, available, summary, error}]}` | E.8 | `api.TestDoraTeamsRoute_Contract` |
| 53 | Teams = each card then its tiles (Amendment C order), each path once | E.8, C | `service.TestDoraTeams`, `api.TestDoraTeamsRoute_Contract` |
| 54 | A team's failed read → its `error`, `summary: null` (fail open); a group-list failure → 502 | E.8 | `service.TestDoraTeams`, `service.TestDoraTeams_GroupsErrorAndEmptyEstate`, `api.TestDoraRoutes_ErrorVerbatim` |
| 55 | `months` missing (or empty) → 6; `3`/`6`/`12` honoured | E.8, E.2 | `api.TestDoraRoute_Months`, `api.TestDoraTeamsRoute_Contract` |
| 56 | `months` invalid (`4`, `abc`, `0`, `-6`, `24`, `6.0`) → 400 `{error}` on all four routes, no GitLab read | E.8 | `api.TestDoraRoutes_BadRequests` |
| 57 | Missing / empty `group` → 400 `{error}` (dora, breakdown, incidents) | E.8 | `api.TestDoraRoutes_BadRequests` |
| 58 | GitLab errors → 502 `{error}` verbatim | E.8, §13 | `api.TestDoraRoutes_ErrorVerbatim`, `service.TestDora_UnavailableAndErrors` |
| 59 | Unavailable → `available: false`, summary values and levels null, change null, `monthly: []`, `weekly: []` | E.8 | `dora.TestUnavailable`, `service.TestDora_UnavailableAndErrors`, `api.TestDoraRoute_UnavailableListsAreArrays` |
| 60 | Lists encode as `[]`, never `null` (monthly, weekly, subteams, projects, incidents, teams) | E.8 | `dora.TestBuild_ListsNeverNull`, `api.TestDoraRoute_UnavailableListsAreArrays`, `api.TestDoraBreakdownRoute_Contract`, `api.TestDoraIncidentsRoute_Contract`, `api.TestDoraTeamsRoute_Contract`, `service.TestDoraTeams_GroupsErrorAndEmptyEstate` |
| 61 | `refresh` on only for `1` | E.8 | `api.TestDoraRoute_Refresh` (`refresh=0`) |
| 62 | `GET /api/config` returns `gitlabUrl` (configured `GITLAB_URL`) | E.8 | `api.TestConfig_GitLabURL`, `api.TestConfig` |
| 63 | `gitlabUrl` is `""` in mock mode | E.8 | manual (`cmd/heimdall/main.go`) |
| **Mock mode** | | | |
| 64 | `GITLAB_MOCK=1` fixture carries DORA data, an unavailable team (beta), projects and incidents | plan | `service.TestDora_FixtureEstate` |
| **Out of backend scope** | | | |
| 65 | E.5 screen, E.7 display formats, tones of a change | E.5, E.7 | frontend |

---

## Spec ambiguities and the resolutions pinned here

1. **Where the chunking lives.** E.1 is a GitLab-read rule and `dora` must import `gitlab` (for
   `gitlab.DoraDay`), so `gitlab` cannot import `dora`. Pinned: `gitlab.DoraChunks` + `gitlab.DoraMaxRangeDays`,
   tested in `gitlab/dora_http_test.go` instead of `dora_test.go`.
2. **"Chunks of at most 180 days"** = 180 calendar days inclusive (`end − start = 179 days`), which is
   below GitLab's limit whichever way it counts.
3. **`group: null`** (missing or unreadable group) on the DAILY read is treated like `dora: null`:
   `available: false`, not an error (the body's "missing group → empty, not an error" rule).
4. **`partial` on the last day of a month / on a Sunday.** E.3's formula ("does not cover its whole
   calendar period") and its note ("the current month is `partial`: month to date") disagree on the last
   day of a month, since today is inside the range. Pinned: the bucket that holds today (the range end) is
   always `partial`, so on the 31st the change still compares the two previous months.
5. **Change with fewer than two complete months** (only possible in unit tests): all null.
6. **Incident rounding**: `math.Round` (half away from zero; 0.5 → 1), same as JS `Math.round` for positives.
7. **`deployments` / `incidents` types**: JSON numbers (`float64`), because GitLab types
   `deploymentFrequency` as `Float`.
8. **`/api/dora/teams` for an unavailable team**: `available: false`, `summary` = Metrics with null values,
   `error: null`; `summary: null` only on a failed read (mirrors `/api/dora`, where unavailable still has a
   summary object).
9. **Breakdown when the group list fails**: sub-teams `[]` (fail open), the projects are still served; a
   failed projects read fails the route (502).
10. **Breakdown refresh**: forces the projects read and the sub-teams' DAILY reads ("the view's DORA reads"),
    never the group list.
11. **Projects period on 6 months**: a 6-month range has 182–214 days, so 6 months also uses the last 180
    days (`Last 180 days`), not only 12 months as the plan suggested. The SPEC's rule wins.
12. **"Longer than 180 days"** = more than 180 calendar days inclusive; the period is then
    `[end − 179 days, end]`.
13. **`months=` (empty)** is treated as missing (→ 6); any other value but `3`, `6`, `12` → 400 (no lenient
    parsing: `06`, `6.0` are not accepted; only `6.0` is tested).
14. **Incidents variables**: `createdAfter` / `closedAfter` are GraphQL variables of type `Time` in RFC 3339
    (`2026-04-01T00:00:00Z`); the pass that does not use one sends it null or omits it.
15. **Incident severity**: served as GitLab's enum value verbatim (`CRITICAL`, …); null → `""`.
16. **Incidents scope**: the route returns the union (created or closed in the range); E.5's per-zoom
    filtering (closed then still open for restore time, created for CFR) is frontend work.
17. **Order of projects** in the breakdown: GitLab's order (the screen sorts, E.5).
18. **GraphQL schema** of `group.dora.projects` (argument names, pagination) is from the plan and the SPEC,
    **not verified against a live GitLab Ultimate**; check the query complexity and the arguments on a real
    instance.
