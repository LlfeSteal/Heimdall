# Heimdall backend

Go 1.22 + Gin. Holds the GitLab token, reads GitLab over GraphQL only, caches answers for 5 minutes
(SPEC §14.1) and serves the JSON contract in `../frontend/src/api/types.ts`.

## Environment

| Variable | Default | Meaning |
|---|---|---|
| `ROOT_GROUP` | *(required)* | Full path of the parent GitLab group, e.g. `my-org/delivery` (any case; surrounding `/` ignored) |
| `GITLAB_URL` | *(required unless `GITLAB_MOCK=1`)* | GitLab's **canonical** base URL, e.g. `https://gitlab.example.com` (see below) |
| `GITLAB_TOKEN` | | Token sent as `Authorization: Bearer …`; read-only scope is enough. Never exposed or logged |
| `GROUP_TERM` | `Team` | Noun used for groups in the UI (singular; the UI appends "s") |
| `BLOCKED_STATUSES` | `Blocked` | GitLab statuses (Status widget) of a blocked issue, comma-separated, case ignored |
| `DORA_ENVIRONMENT_TIERS` | `PRODUCTION` | Deployment tiers counted by the DORA reads, comma-separated, case ignored, among `PRODUCTION`, `STAGING`, `TESTING`, `DEVELOPMENT`, `OTHER`; an unknown tier fails at start-up |
| `FLOW_FEATURE_LABELS` | `type::feature` | Labels of a feature in the flow read by Odin (Amendment G), comma-separated |
| `FLOW_DEFECT_LABELS` | `type::bug,type::incident` | Labels of a defect (bug) in the flow, comma-separated; an issue of the type Incident is always a defect, and an issue carrying both kinds of label too |
| `PORT` | `8080` | Listen port |
| `GITLAB_MOCK` | | `1` serves built-in fixture data (dates relative to today, UTC) instead of GitLab |
| `STATIC_DIR` | | Directory of the built SPA; non-`/api` paths are served from it, falling back to `index.html` |
| `GITLAB_MAX_CONCURRENCY` | `12` | Most GitLab requests in flight across the whole process (all groups share it; each group read also uses at most 4) |
| `GITLAB_READ_TIMEOUT` | `90s` | Deadline of one logical GitLab read (e.g. a group's whole report read); `90`, `90s`, `2m` accepted. Running out is a failed read, never cached |
| `GIN_MODE` | `debug` | Set to `release` in production |

**Redirects are refused.** Go would replay a redirected GraphQL `POST` as a body-less `GET`, which GitLab
answers with a confusing error. If `GITLAB_URL` redirects (e.g. `http://` → `https://`, or an old hostname),
every request fails with `GitLab redirected the request to "<target>"; set GITLAB_URL to GitLab's canonical
address…`. Set `GITLAB_URL` to that target's base URL.

## GitLab requirements

- GitLab Premium/Ultimate (iterations and burnup reports are EE features) with GraphQL enabled.
- The schema must have `TimeboxReport.error` (selected by every report request). Older versions reject every
  report request with "Field 'error' doesn't exist on type 'TimeboxReport'": every chart then errors and
  every group stays listed. The exact first version was not verified here (believed to be in the GitLab 15
  series). Check an instance with
  `{ __type(name: "TimeboxReport") { fields { name } } }` in GraphiQL (`/-/graphql-explorer`).
- A token with `read_api` scope that can read the groups under `ROOT_GROUP`.
- DORA metrics (the Performance view, SPEC Amendment E): GitLab **Ultimate** and at least the Reporter role
  on the groups. Without them GitLab answers `dora: null` and the view says the metrics are not available
  (not an error). The `group.dora.projects` arguments follow the SPEC and were not checked against
  a live Ultimate instance.

## GitLab reads

- Group list: `descendantGroups` of `ROOT_GROUP`, every page.
- `/api/iterations`: one page of `iterations(includeAncestors: true)` (unpaginated by design, ledger #2).
- `/api/reports` (one cached read per group): every page of the lightweight iteration list → newest 50 by the
  §5.1 rule → one `iteration(id:) { report(fullPath:) }` request each (GitLab's query-complexity limit allows
  one report per query), at most 4 in flight. Any failed request (including an iteration GitLab returns as
  `null`) fails the whole read; nothing is cached.
- `/api/predictability`: nothing beyond the group list; each offered group's score comes from the same
  cached report read as the group list's data check (a group whose read failed is asked once more, since
  failures are never cached).
- `/api/dora` (one cached read per group and range): `group.dora.metrics(interval: DAILY)` in chunks of at
  most 180 days (GitLab's limit), newest first; any failed chunk fails the read. The breakdown's sub-teams
  and `/api/dora/teams` reuse the same cached read per team.
- `/api/dora/breakdown`: every page of `group.dora.projects(includeSubgroups: true)`, each project's
  `interval: ALL` metrics, over the range or its last 180 days.
- `/api/dora/incidents`: every page of `group.issues(types: [INCIDENT], includeSubgroups: true)` created
  since the range start, then every page of those closed since then, then every page of those still open
  (`state: opened`, whenever opened), merged.
- Busy answers (429/502/503/504) are retried, 3 attempts in total, waiting for `Retry-After` (capped at
  10 s) or a jittered backoff; other failures are not retried.

**Request budget** (each answer is reused for 5 minutes):

| Read | GitLab requests |
|---|---|
| Group list (`/api/groups`) | ⌈descendants / 100⌉ + the report read of every depth-1/2 candidate (below) |
| Report read of one group (`/api/reports`, and the group list's data check) | ⌈iterations / 100⌉ + min(50, iterations), i.e. about **1 + N** |
| `/api/iterations` | 1 |
| `/api/predictability` | the group list's (above), served from the same cache |
| `/api/dora` | 1 (3 months), 2 (6 months) or 3 (12 months) |
| `/api/dora/breakdown` | ⌈projects / 100⌉ + one `/api/dora` read per sub-team (shared) + the group list (cached) |
| `/api/dora/incidents` | ⌈created / 100⌉ + ⌈closed / 100⌉ + ⌈open / 100⌉, at least 3 |
| `/api/dora/teams` | the group list (cached) + one `/api/dora` read per offered group |
| `/api/dora/pace` | the group list (cached) + one `/api/dora` read (6 months, shared) per leaf team |
| `/api/flow` | the group list (cached) + for each label and for the incidents: ⌈created / 100⌉ + ⌈closed / 100⌉, at least 2 (8 with the default labels) |

E.g. 40 teams × 50 iterations ≈ 2,040 requests on a cold or refreshed group list, at most
`GITLAB_MAX_CONCURRENCY` at a time, which is close to GitLab.com's authenticated rate limit of
2,000 requests/min; 429s are retried as above.

## Run

All Go commands need `GOFLAGS=-buildvcs=false` in this repository.

```sh
export GOFLAGS=-buildvcs=false

# against fixtures
GITLAB_MOCK=1 ROOT_GROUP=org/delivery go run ./cmd/heimdall

# against GitLab
GITLAB_URL=https://gitlab.example.com GITLAB_TOKEN=… ROOT_GROUP=my-org/delivery go run ./cmd/heimdall

# serve the built frontend too
STATIC_DIR=../frontend/dist GITLAB_MOCK=1 ROOT_GROUP=org/delivery go run ./cmd/heimdall

# checks
go vet ./... && go test -race ./... && go build ./...
```

## API

| Route | Response |
|---|---|
| `GET /api/health` | `{"status":"ok"}` |
| `GET /api/config` | `{ groupTerm, rootGroup, gitlabUrl }` (`gitlabUrl` = `GITLAB_URL`, `""` in mock mode) |
| `GET /api/groups[?refresh=1]` | `GroupCard[]` |
| `GET /api/iterations?group=<fullPath>` | `Iteration[]`, newest first, upcoming included (`refresh` ignored) |
| `GET /api/reports?group=<fullPath>[&refresh=1]` | `IterationReport[]` (≤ 50), newest first; `reportError` = GitLab's reason when it refused a report |
| `GET /api/predictability[?refresh=1]` | `{ window, teams, summary }`: the §11.2 score of every offered group (cards, then their tiles; `score: null` when none) and their mean (SPEC Amendment C) |
| `GET /api/blocked[?refresh=1]` | the blocked issues of every offered group's current sprints (SPEC Amendment D) |
| `GET /api/iterations/blocked?group=&iteration=[&refresh=1]` | the blocked issues of one sprint (SPEC Amendment D) |
| `GET /api/dora?group=[&months=][&refresh=1]` | `{ available, tiers, range, summary, change, monthly, weekly }`: the group's DORA metrics over `months` = `3`, `6` (default) or `12` (SPEC Amendment E.8) |
| `GET /api/dora/breakdown?group=[&months=][&refresh=1]` | `{ period, subteams, projects }` (SPEC Amendment E.6) |
| `GET /api/dora/incidents?group=[&months=][&refresh=1]` | `{ incidents }`, newest first (SPEC Amendment E.6) |
| `GET /api/dora/teams[?months=][&refresh=1]` | `{ range, tiers, teams }`: every offered group's DORA summary (SPEC Amendment E.8) |
| `GET /api/dora/pace[?refresh=1]` | the leaf teams' deployments per week, the last 4 complete weeks against the median of the 12 before, and the other three metrics over the same windows (SPEC Amendment F; read by Odin) |
| `GET /api/flow[?refresh=1]` | `{ range, labels, weeks, current, baseline, features, defects, teams }`: the root group's features and defects opened and closed per week, the last 4 complete weeks against the median of the 12 before (SPEC Amendment G; read by Odin) |

Errors: `400` for a missing `group` (or `iteration`) or a `months` other than `3`, `6`, `12`, `502` when GitLab fails; body `{"error":"<GitLab's message verbatim>"}`.
