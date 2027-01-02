# Changelog

All notable changes to this project are documented here.

## [Unreleased]

## [0.3.5] - Durable job state

### Fixed

- A change that could not be saved is retried and stays visible in `/health`; a cancellation that was not saved answers an error.
- Job changes, stop acknowledgements and the hold are written to disk before they are answered (`-durable-jobs`, on).
- What a robot declared (that it can confirm a stop, that it is not available) survives a restart, and a faulted robot that can confirm a stop is asked to stop before its job is given to another.
- A job signed for one robot is not given to another after a restart or a requeue.
- The published state lists the jobs with unknown outcome per robot and when it was made.
- `/events` streams are no longer cut by the read timeout, and event ids do not restart from one after a restart.
- Tool confirmations are asked in parallel.
- A job submitted under the id of an archived one no longer overwrites the archived record.
- A repeated completion with the same attempt and outcome is accepted.
- A new robot starts at the lowest load of the others instead of taking every job.
- The service shuts down in order on a signal and sends the pending events first.
- Closed maintenance proposals are dropped after seven days.

### Added

- `-max-id-length` (128): longer identifiers and control characters are refused.
- `replan.cancel_in_flight` (off): a running job can be cancelled on a robot that confirms stops.

### Security

- An operation whose `params.requires_approval` is set is refused unless it carries `params.approval_proof`, signed by the
  planner with the key named by `HYDRA_UMC_RELEASE_KEY_FILE`, for that task and plan, and not expired. With no key
  configured every such operation is refused.

### Changed

- The README files in the eight languages state the current number of automated tests, 427.

### Added

- A screenshot in the README, in the eight languages, from a real run with made-up sample data.

- READMEs: the safety note says which real machines motion commands have moved (a 3D printer and a pick and place machine, not a CNC or a laser).

## [0.3.4] - Boundary tests and coverage floor

### Changed

- **Three more test files carry the author header:** `reload_test.go`, `hold_contract_test.go` and `hold_and_robot_tokens_test.go` now start with the name and e-mail of the author, as the rest of the code does.

- **Boundary tests for the gaps the coverage report still showed:** the events of the hold (announced only on a real change, nothing for a refused release), the clamping of the estimate settings and the range checks of the estimate interval, the defaults and overrides of the maintenance and events sections, the limits of the events setting, the host matching of the webhook list, the decisions on unknown or already decided proposals, the proposal expiry at exactly the limit and the shape checks of job dependencies.

- The lock of the shared tools records the current text of `tools/status_lights.py` and `tools/universal_readme_check.py`.
- The name and e-mail of the author are now in the file headers.

- **The shared project tool and validator are refreshed:** `doctor` counts a CHANGELOG note written right under the version heading, and the ecosystem release check reports a clear problem when `repositories` is not a list.
- **The README is regenerated from its source:** the iOS app is listed as SwiftUI in the related repositories, in the eight languages.

- **The statement coverage of the Go tests has a floor that does not go down:** the new workflow `coverage-floor.yml` runs every test of the module with a coverage profile and fails when the share of statements that ran is under `docs/coverage_threshold.json` (89 at first) (`tools/hold_coverage_floor.py`, generated protocol buffer code not counted).

- **More tests for the gaps the coverage report showed:** the hold of assignments (kept, restored, refused when it cannot be saved, in memory and in SQLite), the closed and damaged database paths of the store, the configuration reload route (local callers only, a file that is not valid keeps the old values, the maintenance section), the stop routes, the range checks of the health service section, the mission state setting, the loop that publishes the state and the MQTT packet exchange against a local test broker, and the tool catalog lookups.

## [0.3.3] - Hardening and fixes

- **The shared tool lock no longer names the removed workflow:** `tools/shared_tools.lock.json` drops `dashboard-dispatch.yml`, which is not part of the repository any more.

- **No workflow runs on a timer any more:** the scheduled triggers (and the notice sent to the central dashboard, where there was one) are removed, so GitHub Actions only works on the software of this repository when it changes or when a person starts it.

- **A web page can no longer use this service through the browser of its own machine:** with no token configured, a page opened on the same computer could point its domain at 127.0.0.1 (DNS rebinding) and reach the HTTP API. While the service listens on loopback with no token, a request whose `Host` or `Origin` header does not name this machine now gets `421`; `HYDRA_UMC_JOB_DISPATCHER_ALLOWED_HOSTS` lists other names to accept (comma separated). A service with a token is not affected.

## [0.3.2] - The hold of the queue is checked against the contract shared with the

- **The hold of the queue is checked against the contract shared with the orchestrator:** `src/api/testdata/job-dispatcher-hold.json` is a byte copy of the fixture of HYDRA-UMC-SDK. Test added.
- **The whole queue can be held:** with `{"hold": {"enabled": true}}` in the configuration file (off by default), `POST /dispatch/hold` stops every new assignment (`POST /dispatch` answers `423`), `GET /dispatch/hold` says whether it is held and `POST /dispatch/release` releases it with the token of the API or an admin identity only. The hold survives a restart with `-db`, and `held`/`released` are announced as events. A job already on a robot goes on: this stops the queue, not a machine. Tests added.
- **A robot can have a token of its own:** the `robot_tokens` section (robot id to the name of an environment variable, empty by default) lets a robot complete its jobs, acknowledge stops and send its heartbeat with that token and nothing else; another robot's token is refused with `403`, and a robot with its own token is spoken for only by it or by the token of the API. Tests added.
- **Key and token files saved with a byte order mark are read:** a file written by an editor of Windows as "UTF-8 with BOM" kept the mark in front of the identity key or the token, so the server refused every request. The mark is dropped now; a UTF-16 file is refused. Test added.
- **The stop acknowledgement can name the attempt it confirms:** `GET /jobs/stop-requests` now lists the `attempt` of each request and `POST /jobs/stop-ack` takes an optional `attempt`. An acknowledgement of another attempt than the open request is a `409`, so a late or repeated acknowledgement of an earlier assignment of the same job to the same robot is no longer taken for the stop of the current one (and no longer saved as the proof of the new attempt). `0` or no attempt matches as before, so bridges that do not send it keep working. The OpenAPI file and the API guide are updated; tests cover the engine and the route.

## [0.3.1]

- **Comments describe what the code does, not what it used to do:** four comments in `api.go` and `dispatcher.go` say the present behaviour and the reason for it. Comments only: no behaviour changes.
- **The SDK pin and the shared tools are up to date:** the SDK dependency names the newest release tag, and the shared tools are the canonical copies again.
- **The robot lists can carry camelCase names next to the original ones (`robot_json.camel_case_aliases`, off by default):** `GET /robots`, `POST /robots` and `DELETE /robots/{id}` answer the robots with the field names of the Go structure (`ID`, `Location`, `Tool`, `Available`, `Load`, `LastHeartbeat`) next to the camelCase `stopCapable`, and the consumers read those names, so none is renamed or removed. With `{"robot_json": {"camel_case_aliases": true}}` in the configuration file (read at start) every robot also carries `id`, `location`, `tool`, `available`, `load` and `lastHeartbeat` with the same values, so a client can read one style for every field. The list is an empty array, never `null`, with the switch on or off. Tests: off by default the list is exactly what it was, on the aliases carry the same values, and the three routes agree.
- **The shared tools and the CI jobs have time limits:** the project tool, the validators and the build test pass a timeout to every child process (`HYDRA_UMC_GIT_TIMEOUT_S`, 120 s by default, and `HYDRA_UMC_COMMAND_TIMEOUT_S`, 3600 s by default; a value that is not a positive number means the default), and the baseline and notify jobs of the workflows carry `timeout-minutes`, so a stuck step ends with a message instead of holding a runner.
- **A simulated fleet with injected faults, and tests for why a job waits:** a simulation bench (the `Simulation bench` workflow) runs the real queue engine against four simulated robots with a controlled clock and a fixed seed, in which robots fail jobs and fall silent; at every tick it checks that no job is given before its dependencies are done, that a tool is only given to a robot that carries it, that no robot holds two jobs and that the counts add up. New tests also cover every reason a pending job is waiting and the document of the state of the queue.
- **README: the platform statement:** a note says that where the README speaks of the CM5 it means the pilot bench that runs today, and that the target platform of HYDRA-UMC, an NVIDIA Jetson Orin NX 16 GB, is a design that has not been built or tested.
- **The stop acknowledgements can be kept as proof (off by default):** with `replan.persist_stop_acks`, every accepted `POST /jobs/stop-ack` is written down (in the database, when there is one) before the job goes back to the queue, survives a restart and is listed at `GET /jobs/stop-acks`, so a standby orchestrator that takes over while the dispatcher is down can read whether a robot stopped its job. If the acknowledgement cannot be kept it is refused and the robot sends it again. Tested with a store that fails, a restart, the database and the route. Simulation only: evidence is the simulator.
- **Jobs that ended long ago are archived:** with the database (`-db`), a job that ended (done, failed or cancelled) more than 30 days ago leaves the live queue and stays in the database; `GET /jobs?archived=1` reads them (`limit`, `offset`, `X-Total-Count`). A job that another job in the queue still depends on stays, so no verdict changes. The time and the interval are the `archive` section of the configuration file (`days`, `every_minutes`; `days` 0 turns it off). A queue that only grows made every read and every scheduling pass slower.
- **The jobs of one robot are found through an index, not by walking the whole queue:** listing the jobs of a robot (`GET /jobs?robot=<id>`), checking whether a robot is reserved, removing a robot and replanning one now read a per-robot index that is rebuilt on start and pruned as it is read, so the cost no longer grows with the size of the queue. The answers are the same; a test compares the index with a full scan after dispatch, cancel and re-dispatch.

- Build version synchronized with `hydra-umc.project.json` and the repository-native version source.

## [0.3.0] - A job can carry a signed trajectory proposal that the server checks before it is queued (off by default): the proposalverify section of the configuration file turns on the check of the optional proposal and expectedRobotId of... (and 8 more changes)

- **A job can carry a signed trajectory proposal that the server checks before it is queued (off by default):** the `proposal_verify` section of the configuration file turns on the check of the optional `proposal` and `expectedRobotId` of `POST /jobs` and `POST /jobs/submit` with `POST /api/trajectory/proposals/verify` of HYDRA-UMC-SERVER. A proposal the server does not find valid is `422`, one that could not be checked is `503` (it fails closed), and `require` refuses a job without a proposal. The credential is a file (the signing key of the server or a token), only goes over HTTPS or to this machine, and no redirect is followed.

- **The jobs of one robot, and the state of the queue as one small document:** `GET /jobs?robot=<id>` lists only the jobs assigned to that robot (additive; the orchestrator no longer has to download the whole queue), and `GET /dispatch/state` answers `job-dispatch-state/1` (counts by status and the jobs each robot holds). With the `mission_state` section of the configuration file on (off by default) the same document is published retained and read-only on `hydra/jobs/state` of the MQTT broker, so the node watchdog can know which robots hold a mission. Tests for the filter, the document, the packets and the publisher.

- **The build test of the repository compiles only on CI or when allowed:** for the stacks that compile (`rust`, `go`, `android`, `flutter`, `firmware-c`), `tools/build_test.py` prints `BUILD_TEST=SKIPPED` with exit status 2 on a plain PC, never a pass; `ALLOW_LOCAL_BUILD=1` allows it and a CI runner always may. The `python` and `node` stacks are not locked.

- **The gRPC health service accepts the identity of the server:** with `-identity-key-file` set, `Check` and `Watch` take the signed token of HYDRA-UMC-SERVER as a bearer token next to the token of their own (which keeps working), a call with no credential is refused even on loopback, and an address reachable from the network needs no token of its own. Without the key file nothing changes.

- **The identity of HYDRA-UMC-SERVER, off by default (`-identity-key-file FILE`, or `JOB_DISPATCHER_IDENTITY_KEY_FILE`):** the service verifies the signed token (HS256 JWT with `exp`, `username` and `role`) that the server issues at login and accepts it next to its own token. A viewer may read but not change, and a request with no credential is refused even on loopback, `GET /health` and `GET /stats` included: nothing is open. An address that is not loopback no longer needs a token of the service. The key is the signing key of the server, read from a file that only the group of the service may read, at least 32 characters; without the switch nothing changes.

- **The production events can carry the identity of the SERVER:** `-production-events-identity-key-file` (or `JOB_DISPATCHER_PRODUCTION_EVENTS_IDENTITY_KEY_FILE`) names a file with the signing key of HYDRA-UMC-SERVER; every `POST` of `-production-events-url` then presents a short-lived token signed with it (role `operator`) instead of a fixed bearer token, so the events can reach `POST /events/production` of the production reports without pasting a token that expires. Off unless the file is named.
- **The minimum Go of the project goes from 1.25 to 1.26:** `go.mod` and the README now ask for Go 1.26 or newer.

- **`GET /metrics` is off by default and loopback-only:** the new `metrics` section of the configuration file (`{"metrics": {"enabled": true}}`) opens it. Closed, the route answers `404`; open, it answers a caller on this machine, or any caller with the bearer token when the API has one. It also publishes the real version when no token is set (it said `unknown`).
- **The manifest declares the gRPC health port:** the `service` block of `hydra-umc.project.json` names `grpc_port` (50090) and `grpc_service` (`hydra.common.v1.HealthService`), so the registry of ports of the SDK lists the loopback gRPC health service next to the HTTP port and a clash between the two is caught.

## [0.2.9] - A gRPC health service with a streaming watch that reports the queue and the store, maintenance proposals that a person approves, signed events and a confirmation of the tool of a robot

- **The health service over gRPC, off by default:** with the `health_grpc` section of the configuration file the dispatcher serves `Check()` and the streaming `Watch()` of the shared `HealthService`, so HYDRA-UMC-NODE-HEALING can follow it without polling `GET /health`. It listens on loopback unless told otherwise (an address reachable from the network needs a bearer token, or the service does not start), says OK while the queue answers and the store accepts writes (DEGRADED when the store reported an error, UNHEALTHY when the queue does not answer), limits connections and open streams, pings idle clients, and ends every stream goroutine when its client goes away or the service stops. The bindings of the contract are in `src/healthpb`. See `docs/HEALTH_GRPC.md`. Tested with a real gRPC client against the real server; never against a live watchdog, a robot or a cell.

- **A stream of job events and signed webhooks, off by default:** with `"events": {"enabled": true, "sse": true}` in the configuration file, `GET /events` streams `assigned`, `done`, `failed` and `unknown` as server-sent events, with replay from `Last-Event-ID` (or `?since=`) while the bounded buffer still holds them, a filter by type and a keep-alive line. Every webhook of the section receives the same events as a `POST` signed with HMAC-SHA256 (`X-Hydra-Signature`, over the timestamp and the body); its secret is read from an environment variable and never from the file, its host must be in `allowed_hosts`, plain `http` is only accepted for this machine, redirects are never followed and the retries are bounded. Publishing never waits for a receiver. Without the section the route answers `404` and nothing is published. 22 new tests with the confirmation below.

- **Physical confirmation of the tool, off by default:** with the `tool_confirmation` section, every `POST /dispatch` first asks the controller of each free robot which tool it really carries and a job that needs a tool only goes to a robot whose confirmed tool matches. An answer expires after `ttl_seconds`; a robot that does not answer is not offered the job unless `on_unconfirmed` says `allow`, and `GET /dispatch/waiting` explains the wait with `robot_tool_not_confirmed_by_its_controller`. The questions are asked without holding the queue.

## [0.2.8] - Maintenance proposals that a person approves or rejects, with a cap, a cooldown per source and an expiry, reloadable from the config file

- **Maintenance proposals from a sustained drift, off by default:** with `"maintenance": {"enabled": true}` in the configuration file the service accepts `POST /maintenance/proposals` (a source, a reason, the latest score and the drift), lists them with `GET /maintenance/proposals` and lets a person decide with `POST /maintenance/proposals/approve` or `/reject`. A proposal never reaches the queue and never stops a machine: approving it submits one ordinary job with the priority, tool and location of the section; the list is bounded (`max_open`), a decided source waits `cooldown_seconds` before it can be proposed again and an open proposal nobody decides expires. Without the section the four routes answer `404`. The section is reloaded by `POST /admin/reload-config`. 11 new tests.

- **`GET /metrics` in the text format of Prometheus:** the version, the uptime, the responses by class of status (2xx to 5xx) and the health, the aggregate of the checks of the service (the persistence store answers); only numbers about the service, never a job, a robot, a path, an address or a token. Behind the token when the service has one (`401` without it). The code is the canonical `service_metrics.go` of HYDRA-UMC-SDK, copied byte for byte.

- **The system library moves to a release without known advisories:** `golang.org/x/sys` 0.47.0. It needs Go 1.25, so the minimum Go of the project goes from 1.21 to 1.25 (`go.mod` and the README).

## [0.2.7] - The configuration file can be reloaded while the service runs and the documentation says who delivers the stop requests

- **The configuration file can be reloaded while the service runs:** `POST /admin/reload-config` (only when `-config` was given; from this machine only, with the token when one is set) re-reads it and installs the location costs, the replanning and the range of the estimates. A file that cannot be used changes nothing: `422` and the previous values stay in force. The SERVER calls it after it writes the two replanning options.

- **The documentation says who delivers the stop requests:** HYDRA-UMC-SERVER reads `GET /jobs/stop-requests`, stops the robot and sends `POST /jobs/stop-ack`, behind its own switch.

## [0.2.6] - A robot that goes silent is asked to stop before its job goes to another robot, with replanning on

- **A robot that goes silent is asked to stop before its job goes to another robot, with replanning on:** a robot that declares `stopCapable` in its heartbeat gets a stop request when it is found silent (`GET /jobs/stop-requests`), and its job goes back to the queue only after it acknowledges (`POST /jobs/stop-ack`). Without an acknowledgement within `stop_ack_timeout_seconds` (default 30, in the configuration file) the job becomes `unknown` as before; `allow_unconfirmed` (default `false`) lets it go back to the queue anyway. A late acknowledgement resolves an `unknown` job. A robot that did not declare the capability keeps the plain replanning. Tests run on a simulated clock.

## [0.2.5] - The closest robot by a table of costs, replanning of the jobs of a failed robot, a range next to every estimate, estimated times and a production event for every job that ends, all off by default

- **Closest robot by a declared table of costs, off by default:** a configuration file given with `-config` (or `JOB_DISPATCHER_CONFIG`) can declare `location_costs`, a table of non-negative costs between locations (a distance, a travel time). With it on, a job that names a location goes to the eligible robot whose location has the lowest cost to it, ties by load and then ID, and a pair that is not declared ranks after every known one; the location stays a preference, never a requirement, and `GET /dispatch/eta` follows the same rule among the robots free at the same moment. Without the section nothing changes. The values live in the file, never in the code.
- **Replanning of the jobs of a robot that failed, off by default:** with `"replan": {"enabled": true}` in the configuration file, `POST /jobs/replan` sends every job assigned to a robot back to the queue in submission order (no job duplicated or lost, calling it twice requeues nothing the second time, the report of the abandoned attempt is refused) and holds the robot unavailable until its next heartbeat; `on_stale` does the same for a robot that went silent, in place of marking its jobs `unknown`, and `on_fault` for a robot that reports itself unavailable in the middle of a job. `POST /jobs/detect-stale` then also answers `requeuedJobIds`. The estimate is recalculated without the failed robot on the next read. Without the section, routes and answers are exactly as before (the route answers `404`).
- **A range next to every estimate, off by default:** with `"eta_interval": {"enabled": true}` in the configuration file (and `-eta`), `GET /dispatch/eta` also gives the start, the end and the duration at the low and the high percentile (default 25 and 75, configurable with `min_samples`, default 3) of the recent durations of the same tool, `drainLowMs` and `drainHighMs` for the queue, and `intervalReason` (`too_few_samples` or `no_history_for_tool`) when a range cannot be given. The single values are the same with or without it. Tested with an injected clock and properties over seeded random queues (the range always contains the single value; with random failures, no job is duplicated or lost, no robot holds two jobs and none runs before its dependencies).
- **A production event for every job that ends, off by default:** with `-production-events` (or `JOB_DISPATCHER_PRODUCTION_EVENTS=1`) and a destination, `-production-events-file` (one JSON line per event) and/or `-production-events-url` (a JSON `POST`, with the bearer token of `-production-events-token`, sent on its own goroutine so a slow receiver never holds up a completion), every report that a job ended hands over a `ProductionEvent` of the shared contract of HYDRA-UMC-SDK: the robot as `source_id`, the end of the job as `at_utc`, whether it went well as `good`, the time between its assignment and its end as `cycle_time_s` and the job as `job_id`, which the production reports turn into OEE. The event is checked against the contract before it leaves; a cycle the contract cannot describe (no start time, longer than a week, an id outside the contract) is logged and skipped instead of invented, a sink that fails is logged and never fails the completion, and the sink runs after the engine has been released. Switched on without a destination the process refuses to start. Without the switch nothing changes. The valid and the invalid example of the contract are kept in `src/dispatcher/testdata`.

- **Estimated time of each job and of the queue, off by default:** with `-eta` (or `JOB_DISPATCHER_ETA=1`) `GET /dispatch/eta` answers when every job that has not ended is expected to start and end, on which robot, and when the queue will be empty; `?job=ID` narrows it to one job. A job lasts as long as the recent finished jobs of its tool did (`-eta-window`, default 20), then the average over every tool, then `-eta-default-duration` (default 60 s, `0` = no guess); a job that cannot be estimated says why. Without `-eta` the route does not exist (the same 404 as any unknown path) and nothing else changes; asking changes no state. Tested with an injected clock.
- **The limits of the HTTP server are options:** `-max-body-bytes` (default 65536), `-read-header-timeout` (5s), `-read-timeout` (15s), `-write-timeout` (30s) and `-idle-timeout` (60s); the defaults are the values the server always used, and a zero or negative value stops the start.
- **`POST /jobs/submit` takes the common Operation of the SDK:** a body with `operation_id` (what the semantic planner hands over) becomes a job whose id and dedup key are the id of the operation, so posting it again is the same job; `priority`, `required_tool`, `location` and `depends_on` are read from its `params`. Only an operation in the state `received` with `schema_version` `1.0` is taken (anything else is a `400`). The OpenAPI document names the new body as `OperationIntake`.
## [0.2.4] - The list of waiting jobs with the reason of each, the vulnerability check of the Go libraries and the universal README

- **`GET /dispatch/waiting`:** the pending jobs in dispatch order with the reason each has no robot (no robots, no robot with the tool, matching robots busy, matching robots silent, or a robot free for the next pass). Read-only; `POST /dispatch` still answers the plain list of assignments, so existing callers are unaffected.
- **README in the universal layout:** the README and its seven translations follow the layout that the four families share (22 sections in a fixed order), with an architecture picture and a repository-structure picture drawn from `docs/architecture.json` and `docs/structure.json`; the CI validator checks both pictures and the file tree. Where the repository has a service or an MQTT transport, the README now says how to start it and which environment variables it reads.

- **The CI looks for known vulnerabilities of the Go libraries (it only warns):** `govulncheck` runs after `staticcheck` and writes a warning in the log when it finds some, without failing the check, because the standard library of the runner can have vulnerabilities that this code does not call.
- **The layout of the README is checked in the CI:** the validator runs `tools/universal_readme_check.py` and lists, as a warning, what differs from the universal layout of the README.
- The Go module is named `github.com/JuanenRac/HYDRA-UMC-JOB-DISPATCHER`, with the same capitals as the repository and the other Go modules of the family (it was in lower case).
- CI runs `staticcheck` and fails when `go mod tidy` would change `go.mod` or `go.sum` (both are clean today).

## [0.2.3] - Configurable tool catalog that only warns

- **Configurable tool catalog that only warns.** `-tools-file` (a JSON list of tool names or TOOL_* profiles, also `JOB_DISPATCHER_TOOLS_FILE`) and `-tools` (`JOB_DISPATCHER_TOOLS`) declare the known tools. A job whose `RequiredTool`, or a robot whose `Tool`, is not in the catalog is accepted as before and logged once as a warning, with a hint when only the case differs. Without a catalog nothing changes.
- A completion, cancellation, requeue or stale sweep is written to SQLite in one transaction, and the database runs in WAL mode: a crash can no longer leave a job done with its robot still reserved.
- A robot heartbeat dated more than a minute in the future (the clock stepped back) is no longer taken as proof of life: the robot gets no work until it checks in again.
- `GET /jobs` accepts `status`, `limit` and `offset` and answers `X-Total-Count`; without parameters it returns everything, as before.
- Every job carries `SubmittedAtMs`, `AssignedAtMs`, `CompletedAtMs` and an `Attempt` counter (existing databases are migrated in place); `POST /jobs/complete` accepts an optional `attempt` and answers 409 for an abandoned assignment.
- `DELETE /robots/{id}` forgets a robot that has no job assigned.
- `docs/openapi.yaml` describes every route in OpenAPI.
- Building no longer changes the version; raising it is the explicit `bump` command (`python tools/hydra_project_tool.py bump`). The build scripts only report the version they built, and CI fails if a build script runs a bump.
- The banner follows the animated style of the ecosystem banners, with the name, the kind and the technologies of the project.
- Tests only: completion fencing (unknown job or robot, wrong robot, duplicate report), the stale-heartbeat boundary and the robots it skips, the operator requeue (a failed dependency keeps the job unreachable, a silent robot is not handed the job back), dependency fall-out, and a store that fails halfway through a dispatch pass are now asserted.
- Added `tools/hydra_project_tool.py`: the same `validate`, `test`, `version`, `status` and `bump` commands in every repository. The checks run with `HYDRA_UMC_CI=1` and fail if the version changes; only `bump` changes it.

## [0.2.2]

- Maturity is functional: nothing here has been verified on real hardware yet.
- The READMEs say, in the eight languages, what is planned and what has only been tested against fakes, emulators or fixtures, and carry a short safety and security status note.

## [0.2.1]

- Build version synchronized with `hydra-umc.project.json` and the repository-native version source.
- The licence is written as GPL-3.0-or-later in every header and in the package metadata.

## [0.2.0] - Failed jobs weigh on the balance, operator requeue, partial heartbeats

- **Fair sharing:** `Load` now counts every finished assignment, failed ones included. Before, a robot that failed every job kept the lowest load and was always chosen first, so one broken robot attracted the whole queue.
- **No dependency cycles on retry:** retrying a failed job with a `dependsOn` that leads back to it is refused with `400` instead of leaving both jobs unreachable for good.
- **Cancelled jobs can be retried** through `POST /jobs/submit` with the same `dedupKey`; their dependents go back to `blocked`. A retry also refreshes `location`.
- **`POST /jobs/requeue`:** the operator's way out of an `assigned` or `unknown` job whose robot will never report. The job goes back to `pending` and the robot is held unavailable until its own next heartbeat.
- **`GET /jobs/{id}`:** one job without downloading the whole list.
- **Partial heartbeats:** `POST /robots` keeps the tool, location and availability a request leaves out, so a bare `{"id": "..."}` heartbeat no longer wipes the robot.
- **Silent robots are detected by the process itself:** a ticker runs the stale-assignment check every half of `-robot-timeout`.
- **`GET /health` answers `503` with `"degraded"`** while the store is failing, and no longer echoes the store's error text on a route that needs no token.
- `docs/API.md` corrected: `/jobs/complete` answers `404`/`409`, a missing dependency on `POST /jobs` is `400`, `POST /jobs/cancel`, the `cancelled` status and the fairness counter are documented. The README no longer presents Production Reports and PATH-PLANNER-3D checks as existing. The systemd unit reads an optional environment file for the token and creates its data directory. `build.sh` and `build.bat` now both stop when the version bump fails. 8 new tests (98 in all).

## [0.1.9] - Safe by default, no work for a robot that stopped answering, a preferred location and a persisted heartbeat

- The API listens on `127.0.0.1:8090` by default (it was `:8090`, every interface, with no authentication). Another address needs a bearer token (`-token` or `JOB_DISPATCHER_TOKEN`, required by every route except `GET /health`) or an explicit `-allow-anonymous`, and the process refuses to start without one of them.
- The HTTP server has read, write and idle timeouts, and a request body over 64 KB is refused with `413` instead of being decoded without a limit.
- A robot that has not checked in for longer than `-robot-timeout` (default 2 minutes) is not offered new work: it kept `Available=true` after it stopped answering and went on receiving jobs.
- A job can name a preferred `location` (`POST /jobs`, `POST /jobs/submit`): robots in that location are preferred, never required. The README promised dispatch by location and the code ignored it.
- The last heartbeat of every robot is persisted (`Robot.LastHeartbeat`, shown by `GET /robots`), so a restarted dispatcher still detects an assignment whose robot went silent; a SQLite database from the previous version is migrated in place (`jobs.location`, `robots.last_heartbeat_ns`).
- 18 new tests (90 in total); the 7 READMEs, `docs/API.md` and a Portuguese README say so.

## [0.1.8] - Cancellation and restart tests at every stage

- **`POST /jobs/cancel` and `Engine.CancelJob`:** a job no robot has been given
  (pending, blocked or unreachable) can be withdrawn; it becomes `cancelled`, is never
  dispatched, and stays cancelled across a restart. Cancelling twice is safe. A job that
  may be running (assigned, or unknown after a stale heartbeat) answers 409: the
  dispatcher cannot stop physical work, so only that robot's own report ends it.
  Jobs that depend on a cancelled job become unreachable.
- New restart tests at each stage: an assigned job is not dispatched again, a completion
  reported after a restart is honoured and durable, a failed dependency keeps its
  dependents unreachable, a dedup key still deduplicates, and an unknown job stays
  unknown until its robot reports.

## [0.1.7] - POST /jobs/complete now returns distinct HTTP statuses per failure mode

- **The gap.** Every failure from `dispatcher.Engine.CompleteJob` - an
  unknown job ID, an unknown robot ID, a job that isn't currently
  Assigned/Unknown, or a robot ID that doesn't match the job's real
  assignee - collapsed to the same generic `400 Bad Request`, with only
  the message text to tell them apart.
- **The fix.** A new `completeJobErrorStatus` maps each of the engine's
  own sentinel errors to a distinct, meaningful status: `404 Not Found`
  for `ErrUnknownJob`/`ErrUnknownRobot` (the named job or robot simply
  doesn't exist), `409 Conflict` for `ErrJobNotAssigned`/`ErrRobotMismatch`
  (the job and robot both exist, but completing it right now conflicts
  with real server-side state), and `400 Bad Request` still covers
  malformed/missing request fields. Every other handler in this file
  already distinguished `400` from `409` this way (`POST /jobs`,
  `POST /jobs/submit`) - `POST /jobs/complete` was the one handler still
  flattening everything to `400`.

## [0.1.6] - CompleteJob now verifies the reporting robot, not just a job ID and a success flag

- **The gap.** `POST /jobs/complete` accepted just `{"id", "success"}` -
  ANY caller naming a real job ID could report its completion, with no
  way at all to verify the report actually came from the robot the
  dispatcher assigned that job to. A wrong or malicious report for job
  X could silently corrupt a DIFFERENT robot's own `Load`/`Available`
  bookkeeping - freeing a robot that never actually did the work, or
  crediting one that isn't the real assignee.
- **The fix.** `CompleteJob` (and the HTTP handler) now require a
  `robotId` that must match the job's own real `AssignedRobot` - a
  mismatch is rejected outright with the new `ErrRobotMismatch`, and
  the job/robot state is left completely untouched, not partially
  applied. This does not yet track retry attempt/generation numbers:
  `DispatchOnce` has no real mechanism today to reassign a `"unknown"`
  job to a different robot (see `DetectStaleAssignments`'s own doc
  comment), so there is no real "which attempt is this" ambiguity to
  resolve yet - only which ROBOT is reporting, which this closes.
- 3 new tests (a real mismatch rejected at the engine level and via a
  real HTTP round-trip, plus a missing-`robotId` HTTP rejection);
  confirmed with the check itself disabled that both new tests fail for
  real, restored before committing. 60/60 tests pass across
  `src/dispatcher`/`src/api`/`src/sqlitestore`. `docs/API.md` and the
  README's own curl examples (all 7 languages) updated to match.

## [0.1.5] - New StatusUnknown: a job whose robot went silent mid-task is never silently forgotten

- **The gap.** A robot that stopped heartbeating entirely while holding an
  Assigned job (crash, power loss, network partition) left that job
  Assigned forever - nothing in the engine ever noticed or surfaced it.
  An operator had no honest way to tell "still genuinely running" from
  "the dispatcher has no idea what happened to this".
- **New `Robot.lastHeartbeatAt`** (package-private, updated on every real
  `UpsertRobot` call) and **`Engine.DetectStaleAssignments(timeout)`**:
  marks every Assigned job whose robot's last heartbeat is older than
  `timeout` as the new `StatusUnknown` - never automatically resolved to
  Done/Failed by anything but a real, later `CompleteJob` call for that
  same job. A robot that has never heartbeated even once since this
  process started (e.g. one just restored from a restart) is never
  flagged stale on its own account - `lastHeartbeatAt` is deliberately
  not persisted (same tradeoff as the existing `selfReportedUnavailable`
  field), so this can only ever catch silence that happens after this
  process's own current run began.
- Marking a job Unknown does not lock its robot: `robotHasActiveAssignmentLocked`
  only counts a `StatusAssigned` job as a reservation, so a robot whose
  only job just went Unknown is immediately eligible for new work on its
  next positive heartbeat, rather than being stranded. `CompleteJob` was
  extended to accept a late, genuine report for a formerly-Unknown job
  too - and now double-checks the robot has no *other* active assignment
  before marking it `Available` again, since `DetectStaleAssignments` can
  let the same robot pick up a newer job while the old one is still
  unresolved.
- New `POST /jobs/detect-stale` HTTP endpoint (`{"timeoutSeconds": N}` ->
  `{"unknownJobIds": [...]}`), meant to be polled on the same cadence as
  the existing `POST /dispatch`.
- 10 new tests (7 in `src/dispatcher`, 3 in `src/api`), confirmed to fail
  against a deliberately broken guard (a robot wrongly re-enabled while
  busy with a newer job; a never-heartbeated robot wrongly flagged
  stale) - restored before committing. 57/57 `go test ./...` pass,
  `go vet` clean.
- `docs/API.md` updated: the `Status` enum, `POST /jobs/complete`'s
  accepted states, and the new endpoint's full reference.

## [0.1.4] - a mid-task fault silently cleared on completion, and a non-durable assignment emitted anyway

- `CompleteJob` unconditionally set `robot.Available = true`
  on every completion, success or failure. A robot that self-reported
  `Available=false` mid-task (a real fault/negative heartbeat, correctly
  refused by the scheduler's own existing guard from overriding its active
  reservation) had that signal silently discarded the instant its job
  ended - it came back fully available with no memory anything was ever
  wrong. `CompleteJob` now leaves such a robot unavailable; only a fresh,
  genuinely positive heartbeat (via `UpsertRobot`) re-arms it.
- `DispatchOnce` emitted an assignment - and kept the
  in-memory Assigned/Available state - even when the underlying
  `SaveJob`/`SaveRobot` write failed, combining the failure into
  `LastPersistError()` for a caller to notice only later, out of band. A
  process restart before a later retry happened to persist it would read
  that exact job back as Pending and dispatch it again - a second,
  invisible dispatch of work already sent out once. The robot is now
  saved first (its own availability self-heals from its next real
  heartbeat regardless), and the job is only marked Assigned - and only
  emitted - once its own save also succeeds; any failure rolls the whole
  attempt back (with a best-effort compensating write reverting an
  already-saved robot) so a restart at any point in the sequence can
  never observe a job durably Assigned with no durable robot reservation
  behind it.
- 4 new regression tests (`go test ./...` all green, `go vet ./...` clean).

## [0.1.3] - Honesty check section in every README

Added a "Honesty check" paragraph right after the badges in `README.md`
and all 6 translated READMEs, naming the real, tested modules
(`src/dispatcher/dispatcher.go`, `src/api/api.go`,
`src/sqlitestore/sqlitestore.go`) and the real test count (43 passing
across `go test ./...`). States plainly the one known, already-documented
gap: tool-aware routing trusts a robot's own `POST /robots` claim about
its attached tool rather than confirming it over a real URTC/CAN link,
and the 4 roadmap phases are aspirational with no code behind them yet.
Documents the real, current state of what's implemented vs. planned; no
behavior changed.

## [0.1.2] - Defensive copies and a real reservation guard

- `Job.DependsOn` was only ever struct-shallow-copied - a slice's backing
  array is shared across a plain `*j` dereference. A caller mutating a
  `[]string` it got back from `Job()`/`Jobs()`/`SubmitJob`, or later
  mutating a `[]string` it originally passed into `AddJob`/`SubmitJob`,
  silently rewrote Engine's real dependency graph - bypassing the mutex
  entirely and never going through persistence. Every read/write boundary
  (`addJobLocked`, `SubmitJob`'s retry path, `Job()`, `Jobs()`) now goes
  through a real, allocated copy (`cloneJob`/`cloneStrings`).
- `Robot.Available` doubled as
  both the robot's own self-reported heartbeat readiness AND the
  scheduler's real reservation flag. A heartbeat/re-registration declaring
  `Available=true` could silently reopen a robot `DispatchOnce` had
  already assigned a job to (e.g. a heartbeat racing that assignment),
  letting a second `DispatchOnce` call hand a different job to the same
  physically-busy robot. `UpsertRobot` now checks the scheduler's own real
  reservation (any job still `StatusAssigned` to that robot) before ever
  letting a heartbeat's `Available` value take effect - a heartbeat can
  still freely report `Available=false` for a genuinely idle robot, it
  just can no longer flip a reserved one back to available.
- 7 new regression tests (dispatcher package) reproducing each finding's
  own exact scenario (external mutation of a returned/submitted
  `DependsOn`; two jobs, one robot, a heartbeat in between - exactly one
  active assignment). `go test -mod=readonly ./...`: all passing. `-race`
  could not be run in this environment (no cgo/C toolchain available, and
  this repo's own CI does not run it either); every new/changed field
  access still happens exclusively under `e.mu`, the same discipline the
  rest of this file already follows.
- Full lease/epoch-based reservation, restart/expiry reconciliation and
  crash-replay tests remain real, deferred future work - this closes the
  concrete, reproduced double-assignment race, not the full aspirational
  reservation contract.

## [0.1.1] - Real SQLite-backed persistence: the mission queue survives a restart

- The README's
  own "Persistence: fault-tolerant mission state using local Redis/
  Database storage" was real, disclosed future work, not forgotten -
  `dispatcher.Engine`'s state had been kept behind exported methods only
  from day one specifically so a real backing store could be added
  later without changing every caller. This is that store, real and
  verified end-to-end, not a stub.
- **`src/dispatcher/dispatcher.go`** - new `Store` interface
  (`SaveJob`/`SaveRobot`/`LoadAll`) and `JobRecord` (a job's public
  fields plus its internal sequence number, needed to restore FIFO
  order across a restart). `NewEngineWithStore(store)` loads existing
  state first, then every mutation writes through: a brand-new job's
  first-ever persist is a real, returned error (nothing is left
  half-written in memory if it fails); every other transition
  (assignment, completion, retry, the cascading Blocked/Unreachable
  re-evaluation) persists too, but a failure there is recorded via the
  new `LastPersistError()` instead of undoing an already-real, already-
  physical event (a robot that just finished a job is never told "sorry,
  undone" because a database write hiccuped afterward). `NewEngine()`'s
  existing purely in-memory behavior is completely unchanged - every one
  of the ~30 existing call sites across this package's own tests needed
  zero changes.
- **`src/sqlitestore`** (new package) - the real, shipped `Store`
  implementation: `modernc.org/sqlite` (pure Go, no CGO), this repo's
  first external dependency - deliberate, so `GOOS=linux GOARCH=arm64 go
  build` for the CM5 keeps working from any dev machine without a
  matching C cross-toolchain. One real file (or `:memory:` for tests) is
  the whole deployment story.
- **`src/api/api.go`** - new `GET /health`, reporting
  `persistenceHealthy`/`lastPersistError` from `LastPersistError()` - a
  degraded store is now a real, observable signal, not a silent one.
- **`main.go`** - new `-db PATH` flag: unset, this runs exactly as
  before (purely in-memory); set, the mission queue survives this
  process restarting.
- Verified for real, not just via unit tests: built the actual binary,
  ran it against a real SQLite file, submitted a job, registered a
  robot, dispatched it - then killed the process and started a genuinely
  new one pointed at the same file. `GET /jobs`/`GET /robots` from the
  second process reported the exact same in-flight state (job
  `assigned` to the robot, robot `unavailable`) the first process had
  reached, and `GET /health` reported healthy.
- `go vet`/`go build`/`go test ./...` all pass (dispatcher: 20 tests
  including a real cross-process restart test against `sqlitestore`;
  sqlitestore: 6 tests including its own real reopen-the-same-file test;
  api: 11 tests including the new `/health` coverage).

## [0.1.0] - Fixed: a retried dependency never un-stuck its Unreachable dependents

- **`dispatcher.go`** - `SubmitJob()`'s
  retry path (a previously `Failed` job resubmitted with the same
  `DedupKey`) only ever recomputed the retried job's own `Status` - it
  never called `refreshBlocked()`, the only mechanism that re-evaluates
  *other* jobs' eligibility. A dependent already marked `Unreachable`
  because this job had failed stayed `Unreachable` forever after the
  retry, even though the retried job went straight back to `Pending` -
  directly contradicting `Job.Status`'s own documented contract for
  `StatusUnreachable` ("Resolves back to Pending/Blocked if that
  dependency is later retried"). Reproduced with a real repro (`pick`
  fails, `place` becomes `Unreachable`; `pick` is retried via
  `SubmitJob` - `place` stayed `Unreachable` instead of returning to
  `Blocked`) and confirmed fixed: the retry path now calls
  `refreshBlocked()`, the same fixed-point re-evaluation `CompleteJob()`
  already used for the Done/Failed transitions.
- New test (`TestSubmitJob_RetryUnsticksDependentFromUnreachable`) - full
  suite passing.

**Validated job identity and dependency graph**

- **`dispatcher.go` / `api.go`** - direct engine callers and both submit
  routes now reject blank job IDs, self-dependencies and repeated dependency
  IDs. Invalid request topology is returned as HTTP 400 rather than being
  stored as work that can never become eligible.
- Added engine and HTTP regression coverage for the rejected inputs.

## [0.0.9] - Real CM5 deployment

- **`systemd/hydra-umc-job-dispatcher.service`** (new) - loopback-only
  unit for `HYDRA-UMC-OS/provisioning/install_job_dispatcher.sh` (new,
  that repo), which builds this pure-Go binary on-device (no cgo
  dependency, so no C toolchain beyond `golang-go` itself is needed).
  Real gap on actual CM5 hardware: the
  priority mission queue and its real HTTP API (`src/api`,
  `src/dispatcher`) had never been built or installed anywhere.

## [0.0.8] - Real ecosystem live-status opt-in

- **`hydra-umc.project.json`** declares its real `service.port` (8090)
  and `health_path` (`/jobs`) - HYDRA-UMC-SERVER's ecosystem status
  endpoint now does a real HTTP GET against it (expecting 2xx) instead
  of only reporting static manifest metadata.

## [0.0.7] - Fixed: a job stuck `Blocked` forever behind a permanently failed dependency

- **`dispatcher.go`** - `computeStatus()` only ever distinguished "dependency still unfinished" from "dependency `Done`", so a dependent job whose dependency ended `Failed` stayed `Blocked` forever - no state transition, no error, nothing visible via the API to tell an operator the job was permanently stuck rather than legitimately waiting. A multi-step mission (e.g. a `place` job depending on a `pick` job) whose first step failed left every later step wedged, since `DispatchOnce()` only ever considers `Pending` jobs and `refreshBlocked()` could only promote a `Blocked` job once *every* dependency reached `Done`, never `Failed`.
- New `StatusUnreachable` status: `computeStatus()` now returns it as soon as any `DependsOn` entry is itself `Failed` or `Unreachable` - a real, queryable-via-the-API distinction from `Blocked` (which still means "will resolve on its own, given time") and from `Failed` (which means "this job itself ran and failed", not "one of its dependencies did"). `refreshBlocked()` now loops to a fixed point instead of a single pass, so an `Unreachable` verdict propagates through an entire multi-step dependency chain in one `CompleteJob()` call rather than only the immediate next stage. It also re-evaluates `Unreachable` jobs, not only `Pending`/`Blocked` ones, so a dependent un-sticks on its own if the failed dependency is later retried (`SubmitJob`, already supported) and succeeds.
- **`docs/API.md`** - documented `"unreachable"` alongside the existing `Status` values, and updated the `POST /jobs`/`POST /jobs/complete` sections to describe when a job starts or transitions into it.
- 2 new tests (`TestRefreshBlocked_DependencyFailureMakesDependentUnreachable`, `TestRefreshBlocked_UnreachablePropagatesThroughMultiStepChain`) - full suite (23 tests across both packages) passing.

## [0.0.6] - Idempotent job submission: real deduplication and safe retry

- **`dispatcher.go`** - `Job` gains an opt-in `DedupKey` field and `Engine` gains `SubmitJob()`, a new idempotent entry point alongside the existing `AddJob()` (unchanged: still always inserts, still errors on an ID collision). `SubmitJob()` treats a repeated `DedupKey` as the same logical unit of work: a job that's Pending, Blocked, Assigned, or already Done is returned **unchanged** on a repeat submission (`SubmitDuplicate`) - the real guarantee this closes is that a client retrying a request it's unsure was received (a timed-out HTTP call, for example) can never cause the same job to be scheduled or run twice. A job that previously ended `Failed` is instead reset to `Pending` under its **original job ID** (`SubmitRetried`), refreshed with the retry's own `Priority`/`RequiredTool`/`DependsOn` - a genuine retry-after-failure keeps its whole history under one ID instead of minting a new one.
- **`api.go`** - new `POST /jobs/submit` route wraps `SubmitJob()` (`201` on a real creation, `200` on a duplicate or a retry, with a `result` field in the response body); the existing `POST /jobs` route is untouched, still backed by `AddJob()`, same response shape as before for every current caller.
- Deterministic priority ordering (already true in practice - `DispatchOnce()` sorts by `Priority` descending, then submission order ascending as a stable tie-break) is now covered by an explicit regression test that rebuilds the same job set from scratch 20 times and asserts the dispatch order never varies - guards against a future accidental dependency on Go's randomized map iteration order.
- **`build.sh`** - fixed a version double-bump: the manifest-sync step ran `bump_manifest_version.py` without `--sync` *before* the native `bump_version.py` step, so `version.go` advanced twice per build while the manifest advanced once. Reordered to bump native first, then `--sync` after (matching `build.bat`'s already-correct order). Also added a `go test ./...` step to both `build.sh` and `build.bat` - previously neither actually ran the test suite as part of a real build, despite advertising "verification" in their own banner text.
- 10 new tests (`TestSubmitJob_*`, `TestDispatchOnce_PriorityOrderIsDeterministicAcrossRepeatedRuns`, `TestHandleSubmitJob_*`) - 22 total, all passing. Verified live against the real running HTTP server: a duplicate submission returned the original job untouched, a retry-after-failure reused the same job ID and reset it to `Pending`, and `GET /jobs` showed exactly one job throughout.

## [0.0.4] - Source layout: `src/` instead of `internal/`, unused folders removed

- Moved `internal/dispatcher` and `internal/api` (added in 0.0.2) to
  `src/dispatcher` and `src/api` - this repo's real source now lives
  where the README always said it would (`src/`), rather than
  introducing a second, competing location. `main.go`/`version.go` stay
  at the repo root as the entry point.
- Removed the empty, unused `docs/`, `images/` and `scripts/` folders while
  there was nothing real to put in them; real content can recreate them later.
- `run.sh`/`run.bat` now forward CLI arguments (`"$@"`/`%*`) to the
  compiled binary - a gap from 0.0.2 (the README already showed
  `run.bat -addr ...`, but the script silently dropped the flag).
- `build.sh`/`build.bat` and `run.sh`/`run.bat` no longer close their
  window immediately on exit: `build`/`run.bat` now `pause` (including
  on a failed build), and `build`/`run.sh` set an `EXIT` trap that
  prompts before closing - but only when stdin is actually a terminal
  (`[ -t 0 ]`), so CI/piped/non-interactive runs are unaffected.
- Verified for real: `go build ./...`, `go vet ./...` and `go test ./...`
  all clean after the move (import paths updated accordingly); `build.sh`
  run for real end-to-end (version bump + compile) after the trap change,
  confirmed it does not hang non-interactively.

## [0.0.2] - Real scheduler: priority queue, tool-aware routing, multi-stage dependencies

- **`src/dispatcher`** - the real engine: a global job queue where
  `DispatchOnce()` matches the highest-priority eligible job (ties broken
  FIFO) to the best available robot with a matching `Tool` and the
  lowest `Load` (spreads work across the fleet instead of piling onto
  one robot). A job with `DependsOn` stays `blocked` until every
  dependency reaches `done` - multi-stage missions ("Pick" before
  "Place") are enforced, not just documented. `CompleteJob` frees the
  robot and re-evaluates every blocked job in case this completion just
  unblocked the next stage.
- **`src/api`** - plain JSON/HTTP surface (stdlib `net/http`, no
  framework) over the engine: `POST /robots`, `POST /jobs`,
  `POST /dispatch`, `POST /jobs/complete`, `GET /jobs`, `GET /robots`.
- **`main.go`** - now wires the engine to the API and listens on
  `-addr` (default `:8090`), instead of only printing identity and
  exiting.
- Verified for real: `go vet ./...` clean; 12 `go test ./...` cases
  (scheduling algorithm unit tests in `src/dispatcher` + real HTTP
  round-trips via `httptest` in `src/api`) covering tool-aware
  routing, priority bypass, multi-stage dependency blocking/unblocking,
  and fleet load-balancing. Additionally smoke-tested the compiled
  binary end-to-end with real `curl` requests against a real listening
  port: register a robot, submit a job, dispatch it, complete it, and
  confirm the robot's `Load` incremented and it became available again.
- Corrected a stale "Tech: Node.js / Redis" badge (all 7 README
  languages) - this project has always actually been Go, per its own
  `go.mod`; the badge now reads "Go / net/http".
- What's still not real: persistence (Redis/DB, per the README) - see
  `src/dispatcher`'s own doc comment for why the scheduling
  algorithm needed to be proven correct first; and the tool-availability
  check is registration-based, not yet confirmed against a real URTC
  over CAN.

## [0.0.1] - Initial scaffolding

- **`main.go`** - minimal real entry point (prints identity/version/role, exits 0). No dispatch logic yet - job queueing/scheduling across the cell's available robots lands in a later pass.
- **`version.go`** - version identity (`Version` constant).
- **`build.sh` / `build.bat`**, **`run.sh` / `run.bat`** - `go build` and run the resulting binary.

## Earlier history

### Documentation - Real HTTP API reference

- **`docs/API.md`** (new) - every real endpoint (`GET`/`POST /jobs`,
  `POST /jobs/complete`, `GET`/`POST /robots`, `POST /dispatch`)
  documented from the actual handler code in `api.go` and the scheduling
  semantics in `dispatcher.go`: request/response bodies, every status
  code, and precisely how `Status`/`Load`/dependency-unblocking behave.
  Cross-checked against `api_test.go`'s real status-code assertions.
  Documentation-only - no code changed, no version bump.
