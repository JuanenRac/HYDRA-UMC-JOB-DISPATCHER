# HTTP API Reference

Real, plain JSON/HTTP surface (`net/http`, no framework) implemented in
[`src/api/api.go`](../src/api/api.go), over the scheduling logic in
[`src/dispatcher/dispatcher.go`](../src/dispatcher/dispatcher.go). One
`Engine` instance, safe for concurrent use (internal mutex).

## Access

The process listens on `127.0.0.1:8090` unless `-addr` says otherwise. An address that is
reachable from the network (`:8090`, `0.0.0.0:8090`, a LAN address) **needs a bearer token**
(`-token`, or the `JOB_DISPATCHER_TOKEN` environment variable) or an explicit
`-allow-anonymous` (an open lab dispatcher), and the process refuses to start without one of
them. With a token every route except `GET /health` answers `401` unless the request carries
`Authorization: Bearer <token>`. The HTTP server has read/write/idle timeouts, and a request
body over 64 KB is refused with `413` (a malformed body is `400`).

`-identity-key-file FILE` (or `JOB_DISPATCHER_IDENTITY_KEY_FILE`; off by default) accepts the signed token of HYDRA-UMC-SERVER next to the token of the service: a viewer may read but not change, and a request with no credential is refused even on loopback, `GET /health` and `GET /stats` included.

| Flag | Default | Meaning |
|---|---|---|
| `-addr` | `127.0.0.1:8090` | Where the API listens. |
| `-token` | `$JOB_DISPATCHER_TOKEN` | Bearer token every route but `GET /health` requires. |
| `-identity-key-file` | `$JOB_DISPATCHER_IDENTITY_KEY_FILE` | File with the signing key of HYDRA-UMC-SERVER: its signed tokens are accepted and nothing is open (off by default). |
| `-allow-anonymous` | off | Allows an address other than loopback without a token. |
| `-robot-timeout` | `2m` | A robot silent for longer is not offered new work (`0` disables the check). |
| `-db` | unset | SQLite file for persistence (see below). |

## Choosing the robot

`POST /jobs` and `POST /jobs/submit` accept an optional `location`. A job goes to the available
robot with the required tool and the lowest load, **preferring** a robot whose `location` is
the job's (the preference never blocks the job: when no robot there is available, another one
takes it). A robot that has not checked in (`POST /robots`) for longer than `-robot-timeout`
is not eligible: it kept `Available=true` in the registry after it stopped answering and went
on receiving jobs. The last heartbeat of each robot is persisted with it (`GET /robots` shows
`LastHeartbeat`), so a restart does not forget when a robot was last heard; a database written
by the previous version is migrated in place, and a robot with no recorded heartbeat waits for
its first check-in before it is offered work.

## Persistence

Purely in-memory by default - the mission queue and fleet registry are
lost on a restart, which is fine for local development/testing. Pass a
real file to `main.go`'s own `-db PATH` flag (e.g.
`-db /opt/hydra-umc/job-dispatcher/data/job-dispatcher.sqlite3`, the real
path [`systemd/hydra-umc-job-dispatcher.service`](../systemd/hydra-umc-job-dispatcher.service)
already uses) to make it durable: every job/robot state change writes
through to a real SQLite database (`src/sqlitestore`, pure Go - no CGO),
and the queue is reloaded, in its original order, the next time this
process starts. See [`GET /health`](#get-health) below for how a
degraded store surfaces.

A completion, a cancellation, a requeue and the stale-heartbeat sweep change several records together (the job, its robot and the jobs that depended on it); they are written to SQLite in **one transaction**, so a crash in the middle leaves either all of it or none. The database runs in WAL mode (`synchronous=NORMAL`), which avoids an extra `fsync` per write on an SD card or eMMC. A heartbeat recorded more than one minute **ahead** of the dispatcher's clock (the clock stepped back since, for example a board without a battery clock that booted with a wrong date) is not trusted: that robot is not offered work until it checks in again, and an assignment whose robot has only such a heartbeat is treated as stale.

---

## `GET /health`

A fast liveness/durability probe - answers "is this process up, and is
its own persistence (if configured) currently working".

**Response** - `200`, or `503` while the store is failing:

```json
{"status": "ok", "persistenceHealthy": true, "lastPersistError": null}
```

- `status` - `"ok"`, or `"degraded"` (with HTTP `503`) while the store is
  failing, so a probe that only looks at the status code notices a
  dispatcher that is losing transitions.
- `persistenceHealthy` - `false` once a real Store write has failed and
  hasn't yet been followed by a successful one (see
  `dispatcher.Engine.LastPersistError()`'s own doc comment for exactly
  which failures this covers - a `-db`-less deployment is always `true`,
  since there is nothing to fail).
- `lastPersistError` - a generic message when `persistenceHealthy` is
  `false`, otherwise `null`. The underlying error text stays in the
  process log: this route needs no token and the text can hold paths.

---

## `GET /jobs`

Lists the jobs known to the engine, oldest submission first. Without parameters it returns all of them.

| Parameter | Meaning |
|---|---|
| `status` | Only the jobs in that status (`pending`, `blocked`, `assigned`, `done`, `failed`, `unreachable`, `unknown`, `cancelled`); another value is a `400`. |
| `limit` | At most this many jobs (a positive whole number). |
| `offset` | Skip this many jobs first. |
| `robot` | Only the jobs assigned to that robot (`AssignedRobot`). An unknown robot gives an empty list; a value longer than 256 characters is a `400`. A client that cares about one robot (the orchestrator) reads only its jobs instead of the whole queue. |

The `X-Total-Count` header says how many jobs matched the `status` filter, whatever `limit` and `offset` cut (the `robot` filter counts too), so a client can read a long queue in pieces. A machine-readable description of every route is in [`openapi.yaml`](openapi.yaml).

**Response** - `200`, a JSON array of `Job`:

```json
[
  {
    "ID": "weld-42",
    "Priority": 5,
    "RequiredTool": "Laser",
    "DependsOn": ["prep-42"],
    "Status": "blocked",
    "AssignedRobot": "",
    "SubmittedAtMs": 1735689600000,
    "AssignedAtMs": 0,
    "CompletedAtMs": 0,
    "Attempt": 0
  }
]
```

`SubmittedAtMs`, `AssignedAtMs` and `CompletedAtMs` are unix milliseconds of the dispatcher's clock (`0`: it has not happened yet): when the job was submitted (or retried), when it was last given to a robot (cleared by a requeue) and when it ended (done, failed or cancelled). Queue time and cycle time are the differences. `Attempt` counts how many times the job has been given to a robot; see `POST /jobs/complete`.

`Status` is one of `"pending"`, `"blocked"`, `"assigned"`, `"done"`, `"failed"`, `"cancelled"`, `"unreachable"`, `"unknown"` - computed by the engine, never caller-supplied (see `POST /jobs` below). `"unreachable"` means a `dependsOn` entry itself ended `"failed"` (or is itself `"unreachable"`) - unlike `"blocked"`, which just means "still waiting", an `"unreachable"` job can never become eligible on its own; it only resolves back to `"pending"`/`"blocked"` if that dependency is retried (see `POST /jobs/submit`) and eventually succeeds. `"unknown"` means the job was `"assigned"` to a robot whose heartbeat then went stale with no completion ever reported (see `POST /jobs/detect-stale` below) - the dispatcher genuinely cannot tell whether it succeeded, is still running, or was lost with the robot; it only ever resolves via a real, later `POST /jobs/complete` for that same job.

### `GET /jobs?archived=1`

The jobs that ended more than `archive.days` (30 by default) ago and left the live queue, oldest finished first, in the shape `GET /jobs` lists. `limit` and `offset` apply and `X-Total-Count` says how many are archived; `status` and `robot` do not (`400`). `404` when the service keeps no database; the `404` of `GET /jobs/{id}` for an archived job says where to look. `GET /jobs` itself lists the live queue only. A job submitted again under the id of an archived one keeps the old record, renamed to `id~<archive time in ms>`.

## `GET /jobs/{id}`

One job, in the shape `GET /jobs` lists. `404` for an unknown id. Use it instead of downloading the whole list to learn the state of one job.

## `POST /jobs`

Submits a new job to the queue.

**Request body**

```json
{
  "id": "weld-42",
  "priority": 5,
  "requiredTool": "Laser",
  "dependsOn": ["prep-42"]
}
```

- `id` (string, required) - must be unique.
- `priority` (int) - higher runs first.
- `requiredTool` (string, optional) - must exactly match a robot's `Tool`; empty/omitted means any available robot qualifies.
- `dependsOn` (array of strings, optional) - job IDs that must already exist and must reach `"done"` before this job becomes eligible. A job with unfinished dependencies starts as `"blocked"`, not `"pending"` - or, if a dependency already ended `"failed"` (or is itself `"unreachable"`), it starts `"unreachable"` instead.
- `proposal` (object, optional) and `expectedRobotId` (string) - a signed trajectory proposal (Ed25519) the job is for and the robot it was signed for. Both are ignored unless the `proposal_verify` section of the configuration file is on; see "Signed trajectory proposals" below. The same two fields are read by `POST /jobs/submit`.

**Responses**

| Status | Body | Meaning |
|---|---|---|
| 201 | the created `Job` (see `GET /jobs`'s shape) | Job accepted; `Status` is `"pending"` or `"blocked"` depending on `dependsOn`. |
| 400 | `{"error": "\"id\" is required"}` or a JSON decode error | Missing `id`, or malformed JSON body. |
| 400 | `{"error": "invalid job: job ID must not be empty"}` | `id` is whitespace-only (e.g. `" "`) - rejected at the engine level even though it passed the HTTP layer's plain `req.ID == ""` check. No `id` is echoed back here - there's nothing meaningful to quote. |
| 400 | `{"error": "invalid job: job \"<id>\" has an empty dependency"}` | A `dependsOn` entry is `""` or whitespace-only. |
| 400 | `{"error": "invalid job: job \"<id>\" cannot depend on itself"}` | A `dependsOn` entry equals the job's own `id`. |
| 400 | `{"error": "invalid job: job \"<id>\" repeats dependency \"<dep>\""}` | The same `dependsOn` entry appears more than once. |
| 409 | `{"error": "job ID already exists: \"<id>\""}` | A job with that `id` already exists. |
| 400 | `{"error": "dependency job ID does not exist: job \"<id>\" depends on \"<dep>\""}` | A `dependsOn` entry references a job ID that was never submitted - caught at submission time, not left to silently never become eligible. |

---

## `POST /jobs/submit`

The idempotent counterpart to `POST /jobs`: submits work identified by an
opt-in `dedupKey` instead of relying solely on the caller picking a unique
`id`. Built for a client that may retry a submission (a timed-out HTTP
response, a process restart mid-request) and needs a guarantee that the
same logical job is never scheduled or run twice.

**Request body**

```json
{
  "id": "weld-42",
  "priority": 5,
  "requiredTool": "Laser",
  "dependsOn": ["prep-42"],
  "dedupKey": "req-9f2a"
}
```

Same fields as `POST /jobs`, plus:

- `dedupKey` (string, optional) - identifies the logical unit of work behind this submission, independent of `id`. Omitted or empty means no deduplication: behaves exactly like `POST /jobs`.

**Taking the common Operation of the SDK.** A body with `operation_id` (what HYDRA-UMC-SEMANTIC-PLANNER hands over, the `OperationIntake` schema of `docs/openapi.yaml`) becomes a job whose `id` and `dedupKey` are the id of the operation, so posting it again is the same job (`"duplicate"`); `priority`, `required_tool`, `location` and `depends_on` are read from its `params`. Only an operation in the state `received` with `schema_version` `1.0` is taken; anything else is a `400`.

**Responses**

| Status | Body | Meaning |
|---|---|---|
| 201 | the created `Job` + `"result": "created"` | No job with this `dedupKey` existed yet - a real new job was inserted, same as `POST /jobs`. |
| 200 | the existing `Job` + `"result": "duplicate"` | A job with this `dedupKey` is already `"pending"`, `"blocked"`, `"assigned"`, `"unknown"`, `"unreachable"` or `"done"` - returned **unchanged**. The submitted `id`/`priority`/etc. are ignored; nothing new is scheduled. |
| 200 | the reset `Job` + `"result": "retried"` | A job with this `dedupKey` previously ended `"failed"` or `"cancelled"` - it is reset to `"pending"` under its **original `id`**, refreshed with this submission's `priority`/`requiredTool`/`location`/`dependsOn`. Dependents that were `"unreachable"` because of it go back to `"blocked"`. |
| 400 | `"invalid job: ... (dependency cycle)"` | The retry's `dependsOn` would make the job depend on itself through other jobs; the job is left untouched. |
| 400 | `{"error": "\"id\" is required"}` or a JSON decode error | Missing `id`, or malformed JSON body. |
| 400 | same `"invalid job"` shapes as `POST /jobs` (whitespace-only `id`, empty/self/repeated `dependsOn` entry) | Same job-shape validation as `POST /jobs`, applied before dedup lookup. |
| 409 | same error shapes as `POST /jobs` | No matching `dedupKey` on record and the plain insert failed (ID collision or unknown dependency), or a `"retried"` reset was attempted with an unknown `dependsOn` entry. |

```bash
curl -X POST localhost:8090/jobs/submit -d '{"id":"job-2","priority":5,"dedupKey":"req-abc"}'
# -> 201 {"ID":"job-2", "Status":"pending", ..., "result":"created"}

curl -X POST localhost:8090/jobs/submit -d '{"id":"job-2-retry","priority":5,"dedupKey":"req-abc"}'
# -> 200 {"ID":"job-2", "Status":"pending", ..., "result":"duplicate"} - job-2, untouched
```

---

**Request body as an Operation.** The body may instead be the common Operation of the SDK (`operation.schema.json`), which is what the semantic planner hands over. A body with `operation_id` is read that way:

```json
{
  "schema_version": "1.0",
  "operation_id": "plan-3f9c2b1a",
  "kind": "execute_plan",
  "target": {"kind": "cell", "id": "cell-2"},
  "status": "received",
  "params": {"priority": 4, "required_tool": "Laser", "location": "cell-2", "depends_on": []}
}
```

The `operation_id` is the id of the job and also its `dedupKey`, so posting the same operation again is the same job (`200` the second time). `priority`, `required_tool`, `location` and `depends_on` are read from `params` (all optional). Only an operation in the state `received` (nothing authorized, queued or sent yet) with `schema_version` `1.0` is taken; a wrong state, an unknown schema version, a `params` that is not an object or a field of the wrong type is a `400` and nothing is stored.

## `POST /jobs/complete`

Marks an assigned (or `"unknown"` - see `POST /jobs/detect-stale` below) job as finished (success or failure).

**Request body**

```json
{"id": "weld-42", "success": true, "robotId": "arm-3", "attempt": 1}
```

`attempt` is optional: the `Attempt` the job had when the robot received it. A report for an older assignment than the current one (the job was requeued and given again) is a `409` and changes nothing, so the late report of an abandoned assignment cannot close the new one. Omitted or `0`, it is not checked.

`robotId` is required and must match the job's own real `AssignedRobot` - without it, any caller naming just a job ID and a success flag could report completion for a job assigned to a DIFFERENT robot, silently corrupting that other robot's own `Load`/`Available` bookkeeping.

**Responses**

| Status | Body | Meaning |
|---|---|---|
| 200 | the updated `Job` | `Status` becomes `"done"` (if `success: true`) or `"failed"` (if `success: false`). Either way, every other job's `dependsOn` is re-evaluated: completing to `"done"` may flip a `"blocked"` dependent to `"pending"`; completing to `"failed"` may instead flip one or more downstream dependents (transitively, through a whole multi-step chain) to `"unreachable"` - it can never happen on its own. The robot becomes `Available` again only if it isn't already busy with a different job it picked up while this one sat `"unknown"`. |
| 400 | `{"error": "\"robotId\" is required"}` | `robotId` was missing or empty. |
| 404 | `{"error": "..."}` | Unknown job `id` (or the robot it is assigned to no longer exists). |
| 409 | `{"error": "..."}` | The job exists but is not `"assigned"` (never dispatched, or already finished) - `"unknown"` is accepted, everything else is not. |
| 409 | `{"error": "..."}` | `robotId` does not match the job's own real `AssignedRobot`, or `attempt` is not the job's current one - the job/robot state is left completely untouched, not partially applied. |

Clients written before `robotId` became required (it answers `400` without it) must send it: the robot a job was given by `POST /dispatch` is in the `AssignedRobot` field of `GET /jobs/{id}`.

### Production event of a job that ends

Off by default. With `-production-events` (or `JOB_DISPATCHER_PRODUCTION_EVENTS=1`) and a destination, every report that a job ended hands over one `ProductionEvent` of the shared contract of HYDRA-UMC-SDK: `source_id` (the robot), `at_utc` (the end of the job), `good` (whether it went well), `cycle_time_s` (the time between its assignment and its end) and `job_id`. Destinations: `-production-events-file` (one JSON line per event) and/or `-production-events-url` (a JSON `POST` with the bearer token of `-production-events-token`, sent on its own goroutine so a slow receiver never holds up a completion). With `-production-events-identity-key-file` (or `JOB_DISPATCHER_PRODUCTION_EVENTS_IDENTITY_KEY_FILE`), a file with the signing key of HYDRA-UMC-SERVER (at least 32 characters, never printed), every `POST` instead carries a token of the SERVER format signed with that key for the request (`username` `job-dispatcher`, role `operator`, valid for one minute): that is what `POST /events/production` of the production reports asks for, and nothing that expires has to be pasted into a setting. The event is checked against the contract before it leaves; a cycle the contract cannot describe (no start time, longer than a week, an id outside the contract) is logged and skipped instead of invented. The production reports (HYDRA-UMC-PRODUCTION-REPORTS) turn these events into OEE. The response of this route is not changed.

---

## `POST /jobs/cancel`

Withdraws a job nobody has been given.

```json
{"id": "weld-42"}
```

| Status | Meaning |
|---|---|
| 200 | The updated `Job`. `"pending"`, `"blocked"` and `"unreachable"` become `"cancelled"` (terminal, never dispatched, also not after a restart); cancelling a `"cancelled"` job again is a no-op. Dependents become `"unreachable"`. |
| 400 | `"id"` missing. |
| 404 | Unknown job. |
| 409 | The job is `"assigned"` or `"unknown"` (it may be running on a robot; only that robot's own report ends it, or `POST /jobs/requeue`), or it already finished. |

## `POST /jobs/requeue`

The operator's way out of a job whose robot will never report (a destroyed or replaced robot): an `"assigned"` or `"unknown"` job goes back to `"pending"` with no robot, ready for the next `POST /dispatch`, and the robot it was given to is held unavailable until its own next heartbeat says `available: true`, so the same dead robot is not handed the job again.

```json
{"id": "weld-42", "robotId": "arm-3", "reason": "node declared down"}
```

`robotId` is optional; when present it must be the robot the job is assigned to.

| Status | Meaning |
|---|---|
| 200 | The updated `Job` (also when it was already `"pending"`, `"blocked"` or `"unreachable"`). |
| 400 | `"id"` missing. |
| 404 | Unknown job. |
| 409 | The job already finished (`"done"`, `"failed"`, `"cancelled"`), or `robotId` is not the robot the job is assigned to. |

---

## `GET /robots`

Lists every robot in the fleet registry.

**Response** - `200`, a JSON array of `Robot`:

```json
[
  {"ID": "arm-3", "Location": "cell-2", "Tool": "Laser", "Available": true, "Load": 4}
]
```

`Load` is a fairness counter: how many jobs this robot has finished this session, failed ones included, so a robot that fails everything it is given does not stay the least-loaded one and keep attracting the queue (see `POST /dispatch` below for how it's used) - it is never set directly by `POST /robots`, only incremented internally when a job it was assigned reaches `"done"` or `"failed"`.

## `POST /robots`

Registers a new robot, or updates an existing one's `location`/`tool`/`available` fields (its `Load` fairness counter is preserved either way - not resettable via this endpoint). It is also the heartbeat: a field left out keeps the value the registry already holds, so a bare `{"id": "arm-3"}` heartbeat does not wipe the tool, location or availability.

**Request body**

```json
{"id": "arm-3", "location": "cell-2", "tool": "Laser", "available": true}
```

An optional `"stopCapable": true` declares that the robot can confirm a requested stop (see `POST /jobs/stop-ack`); it only matters with replanning on.

**Responses**

| Status | Body | Meaning |
|---|---|---|
| 200 | the full updated robot list (same shape as `GET /robots`) | Registered/updated. |
| 400 | `{"error": "\"id\" is required"}` or a JSON decode error | Missing `id`, or malformed JSON body. |

## `DELETE /robots/{id}`

Forgets a robot (decommissioned, or registered by mistake). Answers `200` with the registry without it, `404` for an unknown robot and `409` while a job is still `assigned` or `unknown` on it (the outcome of that job would have nobody to be reported by; end it with `POST /jobs/complete` or `POST /jobs/requeue` first). A robot that is still alive registers itself again with its next heartbeat. Requires the token when one is set, like every route except `GET /health`.

---

## `POST /dispatch`

Runs one scheduling pass: every eligible (`"pending"`) job, highest `Priority` first (oldest submission breaks ties), is matched to the best available robot - matching `Tool` (or any robot if `RequiredTool` is empty) with the lowest `Load`, so work spreads across the fleet rather than piling onto one robot. A job with no matching robot right now stays `"pending"` and is reconsidered on the next `/dispatch` call.

No request body.

**Response** - `200`, a JSON array of `Assignment` (empty array `[]` if nothing was assigned this pass):

```json
[{"JobID": "weld-42", "RobotID": "arm-3"}]
```

Each assigned job's `Status` becomes `"assigned"` and `AssignedRobot` is set; the matched robot's `Available` becomes `false` until `POST /jobs/complete` (or a `POST /robots` update) changes it.

---

## `GET /dispatch/hold`, `POST /dispatch/hold` and `POST /dispatch/release`

Off unless the configuration file has `{"hold": {"enabled": true}}`; off, the routes answer `404`. While held no job is given to a robot
(`POST /dispatch` answers `423`); jobs are still accepted, the robots still report and a job already on a robot goes on. `GET` answers
`{"held": true|false}`. Releasing takes the token of the API or an admin identity of HYDRA-UMC-SERVER (`403` otherwise). With `-db` the hold
survives a restart. A hold that cannot be saved is applied and answers `503`; a release that cannot be saved is refused with `503`. The
events `held` and `released` have an empty `jobId`.

## Tokens of the robots

`{"robot_tokens": {"arm-1": "ARM1_TOKEN"}}` reads the token of `arm-1` from the environment variable `ARM1_TOKEN` (the service refuses to
start when it is empty, shared or equal to the token of the API). That token opens `POST /jobs/complete`, `POST /jobs/stop-ack` and
`POST /robots` for `arm-1` only (`403` for another robot) and reads `GET /jobs/stop-requests`. A robot with a token of its own is spoken for by
it or by the token of the API. Robots without one are unchanged. A change needs a restart.

## `GET /dispatch/state`

Read-only: the state of the queue as one small document, `job-dispatch-state/1`, for a reader that must not fetch every job. `counts` is the number of jobs in each status and `by_robot` lists, for each robot that holds a job, the ids of the jobs assigned to it in submission order (a robot with none is not listed). It carries no job content. Requires the token when one is set.

```json
{"schema": "job-dispatch-state/1", "counts": {"pending": 2, "assigned": 1}, "by_robot": {"arm-3": ["weld-42"]}}
```

The same document is published retained on MQTT when the `mission_state` section is on (see the configuration file below).

---

## `GET /dispatch/waiting`

Read-only: the `"pending"` jobs in dispatch order, each with the reason it has no robot right now. It assigns nothing and `POST /dispatch` keeps answering the plain list of assignments above.

```json
[{"jobId": "weld-43", "priority": 5, "requiredTool": "Laser", "reason": "matching_robots_busy"}]
```

`reason` is one of `no_robots_registered`, `no_robot_with_required_tool` (no robot has that tool attached), `matching_robots_busy`, `matching_robots_not_heard_from_recently` (they are free but their heartbeat is older than the freshness window) or `robot_available_waiting_for_dispatch` (a robot is free; the next `POST /dispatch` takes it) or `robot_tool_not_confirmed_by_its_controller` (a robot with the tool is free but its controller has not confirmed the tool, see the `tool_confirmation` section). Requires the token when one is set.

---

## `GET /dispatch/eta`

Off by default: the route exists only when the service starts with `-eta` (or `JOB_DISPATCHER_ETA=1`); otherwise it answers the same `404` as any unknown path. Read-only: it estimates, for every job that has not ended, when it starts and ends, and when the queue is expected to be empty. It assigns nothing and changes no state. Requires the token when one is set.

```json
{
  "generatedAtMs": 1760000000000,
  "drainMs": 1760000180000,
  "observed": [{"tool": "PnP", "samples": 12, "meanMs": 61000}],
  "jobs": [
    {"jobId": "weld-42", "status": "assigned", "estimated": true, "robotId": "arm-3", "startMs": 1760000000000, "endMs": 1760000061000, "durationMs": 61000, "basis": "observed_tool"},
    {"jobId": "weld-43", "status": "pending", "estimated": true, "robotId": "arm-3", "startMs": 1760000061000, "endMs": 1760000122000, "durationMs": 61000, "basis": "observed_tool"},
    {"jobId": "weld-44", "status": "pending", "estimated": false, "reason": "no_robot_with_required_tool"}
  ]
}
```

`?job=ID` answers only the row of that job (`404` for an unknown job and for one that has already ended). Times are unix milliseconds of the service's own clock.

How the estimate is made:

- **Duration of a job:** the average time from assignment to completion of the most recent finished jobs (`done`, at most `-eta-window`, default 20) of the same tool (`basis` `observed_tool`); when that tool has none yet, the average over every tool (`observed_all`); when nothing has finished yet, `-eta-default-duration` (default 60 s, `basis` `default`; `0` means no guess, so the job gets no estimate).
- **Robots:** each robot works through its jobs one after another. A robot with an assigned job is free when that job's expected duration is over (`overdue: true` and an end of "now" once it has run longer than expected). A free robot that is available and, when `-robot-timeout` is on, has checked in recently is free now. Any other robot is not counted.
- **Order:** the waiting jobs (`pending` and `blocked`) are placed in dispatch order (priority, then arrival), each on the matching robot that is free the earliest (ties: the lower load, then the lower ID; with the location costs of the configuration file on, a tie goes to the robot with the lowest declared cost for the job's location first), and never before the end of the jobs they depend on. The estimate assumes a dispatch pass happens as soon as a robot is free, so the real start can be later when nobody calls `POST /dispatch`. A robot that was declared failed (see `POST /jobs/replan`) is not counted until its own next heartbeat, so the estimate is recalculated without it on the next read.
- **No estimate:** `estimated` is `false` with a `reason`: `no_robot_with_required_tool`, `no_robot_available`, `no_duration_known`, `dependency_will_not_finish` or `outcome_unknown` (the job is `unknown` after a silent robot). Jobs that can never run (`unreachable`, `failed`, `cancelled`) and finished jobs are not listed.

It is an estimate, not a promise: a job lasts as long as the recent ones of its tool did.

**Ranges (off by default).** With `"eta_interval": {"enabled": true}` in the configuration file (it needs `-eta`; see [Configuration file](#configuration-file)) every estimate also carries a range next to the single value: the plan is laid out two more times with the low and the high percentile (default 25 and 75) of the durations of the recent finished jobs of the same tool, so the uncertainty of the jobs ahead adds up. The extra fields appear only when they apply:

```json
{"jobId": "weld-43", "status": "pending", "estimated": true, "robotId": "arm-3", "startMs": 1760000061000, "endMs": 1760000122000, "durationMs": 61000, "basis": "observed_tool",
 "startLowMs": 1760000040000, "startHighMs": 1760000080000, "endLowMs": 1760000090000, "endHighMs": 1760000160000, "durationLowMs": 50000, "durationHighMs": 80000}
```

The queue answer gets `drainLowMs` and `drainHighMs`, and each row of `observed` gets `lowMs` and `highMs`. The range never excludes the single value. A range needs at least `min_samples` (default 3) finished jobs of the tool; without them the row has `intervalReason` instead: `too_few_samples` (the tool has finished fewer jobs than the minimum) or `no_history_for_tool` (the duration is the average over every tool or the default, not the tool's own). A job that cannot be estimated at all keeps its `reason`. A job whose tool lacks history counts with its single value inside the ranges of the jobs behind it, so those ranges are narrower than the real uncertainty; the percentiles are linear interpolations between the two closest ranks, rounded down to a millisecond. Without the switch none of these fields exist.

---

## `POST /jobs/detect-stale`

Marks every `"assigned"` job whose robot has not sent a real heartbeat (a `POST /robots` call) within `timeoutSeconds` as `"unknown"` - see `Status`'s own description above. A caller may invoke this with its own timeout.

The last heartbeat of every robot is persisted, so a robot that went silent before a restart can still be flagged. A robot with no recorded heartbeat at all is never flagged stale on its own account.

The process also runs this check by itself, every half of `-robot-timeout`, when that flag is not `0`; calling this route is only needed for a different timeout.

Marking a job `"unknown"` does not touch its robot's `Available` field: a robot whose only job just became `"unknown"` is immediately eligible for new work on its own next heartbeat reporting `available: true`, rather than being stranded over one unresolved outcome. If that stale job's own late, genuine report later arrives via `POST /jobs/complete`, it resolves normally - without disturbing whatever newer job the robot has since picked up.

**Request body**

```json
{"timeoutSeconds": 300}
```

**Responses**

| Status | Body | Meaning |
|---|---|---|
| 200 | `{"unknownJobIds": ["weld-42"]}` | The IDs of every job just marked `"unknown"` this pass (`[]` if none). With replanning on for silent robots (see [Configuration file](#configuration-file)) the answer also has `requeuedJobIds`, the jobs that went back to the queue instead, and `unknownJobIds` is `[]`; `stopRequestedJobIds` (only when not empty) lists the jobs of silent robots that were asked to confirm a stop first (see `POST /jobs/stop-ack`). |
| 400 | `{"error": "\"timeoutSeconds\" must be a positive number"}` | Missing, zero, negative, or malformed `timeoutSeconds`. |

---

## Limits, durability and repeated reports

- Job, robot and tool identifiers are refused when they are longer than `-max-id-length` (128) characters or hold control characters; `0` removes the check.
- With `-db`, a change of a job, a stop acknowledgement and the hold are on disk before the answer (`-durable-jobs`, on). Off is faster on an SD card, but a power cut can repeat an assignment.
- A change that cannot be saved is retried by the next operations and by the stale check; until then `GET /health` answers `503`, and a cancellation that was not saved answers `500`.
- A completion repeated with the same attempt and outcome is accepted again, so a robot that lost the answer can resend it.
- With `"replan": {"enabled": true, "cancel_in_flight": true}` (off), cancelling a job that runs on a robot able to confirm a stop records a stop request and answers `202`; the job becomes `cancelled` when the stop is acknowledged. The wish to cancel is kept in memory only.
- A `400` answers a job that depends on an unknown job. There is no `GET /stats` route.

## `POST /jobs/replan`

Off by default: the route exists only when the configuration file turns replanning on (`"replan": {"enabled": true}`); otherwise it answers the same `404` as any unknown path. It declares a robot failed or gone: the robot is held unavailable until its own next heartbeat reports `available: true`, and every job assigned to it (or whose outcome is `unknown`) goes back to the queue, `pending` or `blocked` as its dependencies say, in the order they were submitted. A requeued job keeps its place in the dispatch order and its `attempt` count; the next assignment raises it, so the late report of the abandoned attempt (`POST /jobs/complete` with the old `attempt`, or from the old robot) is refused with `409` and cannot close the new one. No job is duplicated or lost, and calling it twice requeues nothing the second time. Requires the token when one is set.

**Request body**

```json
{"robotId": "arm-3", "reason": "cable cut"}
```

**Responses**

| Status | Body | Meaning |
|---|---|---|
| 200 | `{"requeuedJobIds": ["weld-42"]}` | The jobs sent back to the queue (`[]` when the robot had none). |
| 400 | `{"error": "\"robotId\" is required"}` | Missing or malformed body. |
| 404 | `{"error": "robot ID does not exist: ..."}` | Unknown robot. |

The same requeue happens by itself when the configuration file asks for it: `on_stale` sends the jobs of a robot that went silent (`POST /jobs/detect-stale` and the process's own check) back to the queue instead of marking them `unknown`, and `on_fault` does it for the assigned job of a robot whose heartbeat says `available: false` in the middle of the job. Without replanning those jobs stay `assigned` or become `unknown`, as always.

---

## `GET /jobs/stop-requests` and `POST /jobs/stop-ack`

Off by default: both routes exist only when the configuration file turns replanning on; otherwise they answer the same `404` as any unknown path.

A robot that is silent is not necessarily stopped: it may still be executing its job. A robot that can confirm a stop says so in its heartbeat (`POST /robots` with `"stopCapable": true`; a field left out keeps the last value, and the value lives in memory only, so a robot declares it again after a restart). With `on_stale` on, the first time such a robot is found silent its job is **not** given to another robot: a stop request is recorded (`stopRequestedJobIds` in the `POST /jobs/detect-stale` answer) and the job stays `assigned`. `GET /jobs/stop-requests` lists the open requests, `[{"jobId": "weld-42", "robotId": "arm-3", "requestedAtMs": 1760000000000, "expired": false, "attempt": 1}]`, for the bridge of the robot to deliver. In the ecosystem HYDRA-UMC-SERVER does it when its stop relay is on (`jobDispatcher.stopRelay`, off by default): it stops the robot of its roster that the request names and only then sends the acknowledgement, so a stop that failed is never acknowledged. The robot (or its bridge) answers with `POST /jobs/stop-ack` and `{"robotId": "arm-3", "jobId": "weld-42", "attempt": 1}` (`attempt` is optional: when it is given and is not the attempt of the open request the answer is `409`, so a late acknowledgement of an earlier assignment is not taken for the current one; `0` or absent matches as before), and the job goes back to the queue (`{"requeuedJobIds": ["weld-42"]}`); the robot stays held unavailable until its own next heartbeat.

If no acknowledgement arrives within `stop_ack_timeout_seconds` (default 30), the next check decides: with `allow_unconfirmed` off (the default) the job becomes `unknown`, exactly as when replanning is off, because the robot may still be executing it; with `allow_unconfirmed` on it goes back to the queue anyway. An acknowledgement that arrives late still counts: it resolves an `unknown` job by sending it back to the queue. If the robot is heard again before it acknowledged, the request is withdrawn and the job carries on. A silent robot that never declared the capability cannot be asked and keeps the plain replanning (its job goes back to the queue at once).

| Status | Body | Meaning |
|---|---|---|
| 200 | `{"requeuedJobIds": ["weld-42"]}` | `stop-ack`: the job went back to the queue. |
| 400 | `{"error": "\"robotId\" and \"jobId\" are required"}` | `stop-ack`: missing or malformed body. |
| 404 | `{"error": "job ID does not exist: ..."}` | `stop-ack`: unknown job. |
| 409 | `{"error": "..."}` | `stop-ack`: the job is not assigned to that robot, or no stop request is open for it (never asked, already acknowledged, or already sent back under `allow_unconfirmed`). |

---

### `GET /jobs/stop-acks`

Off by default: the route exists only when `replan.persist_stop_acks` is on, and answers the same `404` as any unknown path otherwise. With it on, every accepted `POST /jobs/stop-ack` is written down (in the database, when there is one) before the job goes back to the queue; if it cannot be written the acknowledgement is refused and the robot sends it again. The list is the proof a standby reads when the dispatcher that asked for the stop is gone: `[{"jobId": "weld-42", "robotId": "arm-1", "attempt": 1, "ackedAtMs": 1700000000000}]`, newest attempt of each job, in job order.

## `POST /admin/reload-config`

Off unless the service was started with a configuration file (`-config`, see below): without one the route answers the same `404` as any unknown path. It re-reads that file and installs, while the service runs, the values it can change: the table of `location_costs`, the `replan` section and the range of `eta_interval` (which needs `-eta`, as at start). What is fixed by the switches of the process (`-eta`, the address, the token, the database) is not in the file and stays as started.

Only a caller on this machine may use it (a request from another address is a `403`, whatever its token), and the bearer token is required as for every other route when one is set. A file that cannot be used (unreadable, not valid JSON, an unknown key, a value out of range, or a range for the estimates without `-eta`) changes nothing: the answer is `422` with the reason and `"kept": "the previous values"`, and the values in force stay exactly as they were. A reload that works answers `200` with `{"reloaded": true, "applied": {...}}` (the replanning in force, whether location costs and ranges are on). Two reloads never interleave. A stop request that was open when the values changed keeps its place; the timeout and `allow_unconfirmed` in force are read at the next check.

## `GET /maintenance/proposals`, `POST /maintenance/proposals`, `POST /maintenance/proposals/approve` and `POST /maintenance/proposals/reject`

Off unless the configuration file turns the `maintenance` section on: until then the four routes answer the same `404` as any unknown path. A maintenance order raised by a sustained drift (see the anomaly detector) is only a **proposal**: it waits in a list of its own, never reaches the queue and is never given to a robot, and nothing here stops a machine. A person approves it (the dispatcher then submits one ordinary job `maint-<proposal id>` with the priority, tool and location of the section) or rejects it.

- `POST /maintenance/proposals` with `{"source": "...", "reason": "...", "score": 3.2, "drift": 1.1}` (the source is 1 to 128 characters of letters, digits, `_ - . :`; the reason 1 to 500 characters without control characters; both numbers finite) answers `201` with `{"proposal": {...}, "created": true}`. A second proposal for a source that already has an open one updates its evidence and answers `200` with `"created": false`. A source whose last proposal was decided less than `cooldown_seconds` ago is refused with `409`, and so is any proposal once `max_open` wait for a decision (`400`).
- `GET /maintenance/proposals[?status=proposed|approved|rejected|expired]` answers `{"proposals": [...]}`, newest first.
- `POST /maintenance/proposals/approve` and `.../reject` with `{"id": "...", "by": "...", "reason": "..."}` (`by` up to 128 and `reason` up to 500 characters; `reason` is kept only on a rejection). `404` for an unknown id, `409` for a proposal that is not open any more.
- An open proposal nobody decides is closed as `expired` after `expire_seconds`. The list is kept in memory: a restart clears it (the detector proposes again while the drift lasts); an approved proposal is an ordinary job and persists like any other.

The same bearer token protects the four routes; telling the proposer from the approver by role is the job of the layer in front (the SERVER relay), not of this service.

## `GET /events` and the webhooks

Off unless the configuration file turns the `events` section on (`"enabled": true`, plus `"sse": true` for this route): until then `GET /events` answers the same `404` as any unknown path and nothing is published. The events tell a listener what happened to a job so that it does not have to poll: `assigned` (a dispatch pass gave the job to a robot), `done`, `failed` (the robot reported the end) and `unknown` (the robot went silent while it held the job). Publishing an event only appends it to a bounded buffer in memory; it never waits for a receiver and never changes what the dispatcher does.

- `GET /events[?types=done,failed][&since=N]` is a stream of server-sent events (`text/event-stream`). Every event is `id: N`, `event: <type>` and `data: {"id":N,"type":"done","jobId":"...","robotId":"...","attempt":1,"atMs":1700000000000}`; the ids go up by one. A client that reconnects with the header `Last-Event-ID: N` (or `?since=N`) receives first what it missed, as far as the buffer (`buffer`, default 256) still holds it, and then follows. A comment line `: keepalive` is sent every `keepalive_seconds` (default 15). A reader that falls behind is dropped and must reconnect. `types` narrows the stream to the listed types; an unknown type is a `400`. The route needs the token when one is set.
- **Webhooks** (`webhooks` in the same section) receive the same events, each as a `POST` with a JSON body and the headers `X-Hydra-Event`, `X-Hydra-Event-Id`, `X-Hydra-Timestamp` (Unix seconds) and `X-Hydra-Signature: sha256=<hex>`, the HMAC-SHA256 of `"<timestamp>.<body>"` with the secret of the destination. A receiver recomputes it, compares in constant time and refuses an old timestamp. The secret is never in the file: `secret_env` names the environment variable that holds it, and the process refuses to start when it is empty. A destination is accepted only when its host (with its port, when it names one) is listed in `allowed_hosts`; it must be `https`, except for this machine (`localhost`, `127.0.0.1`, `::1`); it cannot carry a user name or a password; redirects are never followed. A delivery that does not get a `2xx` is retried up to `max_attempts` times (default 3, `retry_seconds` apart, growing) and then given up with a line in the log. `types` limits a destination to some event types. A change of the `events` section needs a restart.

```json
{
  "events": {
    "enabled": true, "sse": true, "buffer": 256, "keepalive_seconds": 15,
    "allowed_hosts": ["orchestrator.local:8114"],
    "timeout_seconds": 5, "max_attempts": 3, "retry_seconds": 1,
    "webhooks": [{"url": "https://orchestrator.local:8114/events/job-dispatcher", "secret_env": "JOB_DISPATCHER_HOOK_SECRET", "types": ["assigned", "done", "failed", "unknown"]}]
  }
}
```

## Physical confirmation of the tool

Off unless the configuration file turns the `tool_confirmation` section on. A robot declares the tool it carries in its heartbeat, but the controller of the robot reads the identifier of the tool head from the bus. With the section on, every `POST /dispatch` first asks the controller of each free robot which tool it really carries (`GET` on `url_template`, with `{robot}` replaced by the escaped robot id; the answer is JSON with `tool_id`, or `tool`; the bearer token comes from the environment variable named by `token_env`) and a job that needs a tool only goes to a robot whose confirmed tool is that one. The questions are asked without holding the queue. An answer is valid for `ttl_seconds` (default 30). A robot that does not answer, or whose answer is older than that, is handled by `on_unconfirmed`: `skip` (the default and the conservative choice) does not offer it the job, `allow` trusts the declared tool. A job that needs no tool is never held up. The contract of the route of the server that answers is described in the documentation of that project.

```json
{"tool_confirmation": {"enabled": true, "url_template": "http://127.0.0.1:18080/api/robots/{robot}/tool", "token_env": "JOB_DISPATCHER_SERVER_TOKEN", "ttl_seconds": 30, "timeout_seconds": 5, "on_unconfirmed": "skip"}}
```

## Configuration file

The tuned values of seven optional behaviours live in a JSON file given with `-config` (or `JOB_DISPATCHER_CONFIG`), never in the code. The file is read when the service starts and again on `POST /admin/reload-config`. Every section is optional and every switch is off unless the file turns it on, so no file, an empty file or `{}` change nothing. A misspelt key, a negative cost or percentiles that make no range stop the start with a clear message.

```json
{
  "location_costs": {
    "enabled": true,
    "costs": {"cell-A": {"cell-B": 5, "cell-C": 1}, "cell-B": {"cell-C": 2}}
  },
  "replan": {"enabled": true, "on_stale": true, "on_fault": true, "stop_ack_timeout_seconds": 30, "allow_unconfirmed": false},
  "eta_interval": {"enabled": true, "low_percentile": 25, "high_percentile": 75, "min_samples": 3},
  "maintenance": {"enabled": true, "priority": 1, "required_tool": "", "location": "", "max_open": 100, "cooldown_seconds": 86400, "expire_seconds": 604800},
  "mission_state": {"enabled": true, "url": "mqtt://127.0.0.1:1883", "topic": "hydra/jobs/state", "user_env": "JOB_DISPATCHER_MQTT_USER", "password_env": "JOB_DISPATCHER_MQTT_PASSWORD", "interval_seconds": 5, "refresh_seconds": 60}
}
```

- **`location_costs`:** a job that names a `location` goes to the eligible robot (available, tool attached, heard from recently) whose location has the lowest declared cost to it, instead of only preferring the robots in exactly that location. `costs[from][to]` is any non-negative number (a distance, a travel time); the table is read both ways and a location is at cost 0 from itself. A pair that is not declared has an unknown cost and ranks after every known one; ties go to the lower load, then the lower ID. A job without a location, and a configuration without this section, behave as before. The location stays a preference, never a requirement. The estimate follows the same rule among the robots free at the same moment.
- **`replan`:** see `POST /jobs/replan`. `on_stale` and `on_fault` are `true` when the section is enabled unless the file says `false`. `stop_ack_timeout_seconds` (greater than 0, at most 86400; default 30) and `allow_unconfirmed` (default `false`) govern the confirmed stop of a silent robot that declared it can confirm one: see `GET /jobs/stop-requests` and `POST /jobs/stop-ack`. `persist_stop_acks` (default `false`) keeps every acknowledgement (in the database when `-db` is used) and lists it at `GET /jobs/stop-acks`.
- **`eta_interval`:** the ranges of `GET /dispatch/eta`; the process refuses to start with it enabled and without `-eta`.
- **`events`:** the stream of job events and the signed webhooks, see `GET /events` and the webhooks. Off unless `enabled` is `true`; secrets only by environment variable; read at start (a change needs a restart).
- **`tool_confirmation`:** the physical confirmation of the tool, see above. Off unless `enabled` is `true`; read at start.
- **`metrics`:** `GET /metrics` in the text format of Prometheus, off unless `enabled` is `true` (closed, the route answers `404` like any unknown path); read at start. Open, it answers a caller on this machine, or any caller that presents the bearer token when the API has one; a caller that is neither gets `401`. It publishes numbers only (version, uptime, responses by class of status, health and the persistence check) and no label carries a path, an address, a robot or a job. Example: `{"metrics": {"enabled": true}}`.
- **`robot_json`:** `{"robot_json": {"camel_case_aliases": true}}` adds the camelCase names `id`, `location`, `tool`, `available`, `load` and `lastHeartbeat` to every robot of `GET /robots`, `POST /robots` and `DELETE /robots/{id}`, next to the original names (`ID`, `Location`, `Tool`, `Available`, `Load`, `LastHeartbeat`) with the same values; nothing is renamed or removed. Off unless `camel_case_aliases` is `true`; read at start.
- **`health_grpc`:** the health service of the shared contract over gRPC (`Check()` and `Watch()`), off unless `enabled` is `true`; loopback by default, a token on any other address; read at start. See [`HEALTH_GRPC.md`](HEALTH_GRPC.md).
- **`archive`:** how long a job that ended (`done`, `failed` or `cancelled`) stays in the live queue before it is archived, and how often the service looks. `days` (0 to 3650, default 30; `0` turns the archive off) and `every_minutes` (1 to 1440, default 60). An archived job stays in the database (`-db`) and is read with `GET /jobs?archived=1`; without the database nothing is archived. A job that another job still in the queue depends on stays, so the verdict of the jobs that wait for it never changes. Read at start.
- **`maintenance`:** the proposals of maintenance orders (see `POST /maintenance/proposals`), off unless `enabled` is `true`. `priority` (0 to 1000, default 1), `required_tool` and `location` are those of the job an approval submits; `max_open` (1 to 10000, default 100), `cooldown_seconds` (default 86400) and `expire_seconds` (default 604800, 0 = never) bound the list. It can be reloaded while the service runs.

---

### The state of the queue on MQTT

With `mission_state` on, the service looks at the state of the queue every `interval_seconds` (default 5) and publishes `job-dispatch-state/1` on `topic` (default `hydra/jobs/state`) at QoS 0, retained, when it changed, and again every `refresh_seconds` (default 60) even if it did not, so a reader that connects late finds a current one. It is read-only for every reader: HYDRA-UMC-NODE-HEALING reads it to know which robots hold a mission before it acts. `url` is `mqtt://` only for this machine and `mqtts://` for another host (no credentials in the URL); the user and password of the broker come from the environment variables named by `user_env` and `password_env`. A change of this section needs a restart. Off by default.

## Errors

Any other path/method returns Go's default `405 Method Not Allowed` (with an `Allow` header) for a known path with the wrong verb, or `404 page not found` (stdlib `net/http` default) for an unknown path.

## Signed trajectory proposals (`proposal_verify`)

Off unless the `proposal_verify` section of the configuration file is enabled; until then `proposal` and `expectedRobotId` are ignored. A job that carries a signed trajectory proposal (the Ed25519 proposal of the trajectory engine) is queued only when HYDRA-UMC-SERVER finds it valid: before the job is created, the dispatcher asks `POST /api/trajectory/proposals/verify` of the server with `{"proposal": ..., "expected_robot_id": ...}`. The server keeps the public keys of the operators; the dispatcher holds none. The answer is a fact about the proposal and never an order.

The section: `enabled`, `server_url`, the credential as a file (exactly one of `identity_key_file`, the signing key of the server, from which a short token is signed for every request, and `token_file`), `timeout_seconds` (0 to 60, default 5), `require` (a job without a proposal is refused) and `allow_plain_http` (the credential otherwise only goes over HTTPS or to this machine). A redirect is never followed. A change of the section needs a restart.

| Status | Meaning |
|---|---|
| 201 | no proposal and `require` is off, or the proposal is valid: the job is queued |
| 400 | a proposal without `expectedRobotId` |
| 422 | the server finds the proposal not valid (the reason is in the error), or `require` is on and there is no proposal |
| 503 | the proposal could not be checked (the server is away, refuses the credential, has the check off or holds no key): it fails closed and nothing is queued |

The server judges the time window of the proposal when it is asked, so a proposal that expires before the job runs has been valid only at submission.

## Operations that need an approval

`POST /jobs/submit` refuses an operation whose `params.requires_approval` is set unless `params.approval_proof`
(`operation_id`, `plan_fingerprint`, `approved_by`, `expires_at_ms`, `signature`) is genuine, current and for that task.
The semantic planner signs it in the answer of `POST /release`. Give both programs the same key file (16 bytes or more) in
`HYDRA_UMC_RELEASE_KEY_FILE`.
