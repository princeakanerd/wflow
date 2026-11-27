# Pehli Saans backend

Go 1.24+ and SQLite serve a fictional six-bed labour ward with four seeded encounters. The API is at `/api/v1`. The demonstration starts at 10:40 IST and advances through a dedicated endpoint. Observation dates follow this clock. Confirmation deadlines and audio retention use wall time.

## Run and test

Run these commands from the project root.

```sh
cd backend
make lint race      # gofmt check, go vet, tests with the race detector
make build          # bin/pehli-saans with the git version embedded
make run
```

Requires Go 1.24 or newer (`brew install go`). The functional requirements and version plan are in [docs/FUNCTIONAL_REQUIREMENTS.md](docs/FUNCTIONAL_REQUIREMENTS.md).

The default URL is `http://127.0.0.1:8787`. When launched from `backend`, the database defaults to `backend/data/ward.sqlite`. The Go server opens databases written by the previous prototype, including earlier idempotency receipts. Stop the old server before opening the same database with Go. Set `PEHLI_DB` to a fresh path to start a new synthetic ward while retaining the previous database.

```sh
curl -fsS http://127.0.0.1:8787/health      # liveness
curl -fsS http://127.0.0.1:8787/ready       # database, schema version and voice providers
curl -fsS http://127.0.0.1:8787/metrics     # Prometheus text format (requires auth when tokens are set)
curl -fsS http://127.0.0.1:8787/api/v1/due
```

Every response carries `X-Request-ID` (a valid incoming value is reused) and error bodies repeat it as `requestId`. Logs are JSON on stderr and contain route patterns, status and latency, never transcripts, names or measurements.

| Environment variable | Purpose |
|---|---|
| `PEHLI_HOST`, `PEHLI_PORT` | Bind address and port. Defaults are loopback and 8787. |
| `PEHLI_DB` | SQLite file path. |
| `PEHLI_API_TOKEN`, `PEHLI_REVIEWER_TOKEN`, `PEHLI_OBSERVER_TOKEN` | Optional distinct bearer tokens of at least 24 characters for synthetic roles. Configure a token for frontend-origin requests or non-loopback binding. |
| `PEHLI_ORIGIN` | Exact allowed browser origin. Keep unset for CLI-based local testing. |
| `SARVAM_API_KEY` | Enables the optional server-side voice adapter when bearer authorization is configured. |
| `PEHLI_LOG_LEVEL` | `debug`, `info` (default), `warn` or `error`. |
| `PEHLI_RATE_LIMIT` | POST requests per actor per minute, default 240; `0` disables limiting. |
| `PEHLI_SWEEP_SECONDS` | Interval of the background job that expires lapsed proposals, default 5. |

The demo uses a single ward and SQLite transactions. It stores the ward as a structured snapshot with separate SQLite tables for idempotency receipts and bounded audio clips. The recorder, reviewer, and observer credentials are demonstration identities. Use synthetic data.

## Backend layout

| Directory | Responsibilities |
|---|---|
| `cmd/pehli-saans` | Dependency wiring, background workers, and server lifecycle |
| `internal/config` | The only reader of environment variables; typed, validated configuration |
| `internal/telemetry` | Counters and latency histograms rendered in Prometheus text format |
| `internal/httpapi` | Versioned routing, authentication, rate limiting, request IDs, access logs, recovery, and HTTP responses |
| `internal/service` | Charting commands, offline sync, reports, and voice workflows |
| `internal/ward` | Bed assignments, encounters, readings, proposals, read-back, review rules, alerts, and reminders |
| `internal/storage/sqlite` | Schema, ward snapshots, idempotency receipts, and audio retention |
| `internal/speech` | Hindi and English command grammar and the speech provider contract |
| `internal/speech/sarvam` | Sarvam transcription and synthesis requests |
| `internal/input`, `internal/fault` | Shared input validation and errors returned to clients |

The API calls the service, which coordinates ward rules and uses interfaces for SQLite and speech operations. SQLite commits the ward state, idempotency receipt, and any audio changes together. Unit tests live beside the domain, speech, and storage code. The HTTP integration suite exercises these packages through the public routes.

## API contract

JSON mutations use `Content-Type: application/json` and a unique `Idempotency-Key` per distinct action. A retry sends the same key and payload. When configured, send `Authorization: Bearer <token>`. Error bodies use `{ "error": { "code": "...", "message": "..." } }`. A `409` means a conflict or an expired context. Refresh the applicable data before proposing another write.

| Method and path under `/api/v1` | Result |
|---|---|
| GET `/capabilities` | Actor, supported interpretation languages, and voice availability |
| GET `/ward` | Beds, encounter revisions, chart summary, due tasks, and alerts |
| POST `/encounters` | Admit a synthetic patient. Minimum body is `{ "name": "Demo", "bed": 5 }`. |
| POST `/encounters/{id}/move` | Move the encounter using `bed` and `expectedRevision`. |
| GET `/encounters/{id}/report` | Confirmed observations, full revision history, assignments, alerts, and audit events |
| GET `/encounters/{id}/observations.csv` | Download the observation history as CSV |
| GET `/due` | FHR tasks ordered by overdue duration |
| POST `/encounters/{id}/defer` | Record a follow-up time using `field`, UTC `until`, and `reason`. |
| GET `/notifications` | Alerts ready for playback. An API read does not mark them heard. |
| POST `/alerts/{id}/events` | Record `type` and `expectedVersion` plus applicable `note`, `recipient`, or delivery fields. |
| GET `/handover?bed=3` | Handover snapshot. Omit `bed` for the ward. |
| POST `/proposals` | Create a record, amendment, void, or stage proposal. |
| POST `/proposals/{id}/arm` | Open the reply window after read-back. Body contains `sessionId` and `version`. |
| POST `/proposals/{id}/revise` | Change one proposed value. Body includes `sessionId`, `version`, `value`, and optional `bed`, `field`, or `unit`. |
| POST `/proposals/{id}/confirm` or `/cancel` | Accept or cancel the matching armed proposal version. Cancellation also works before arming. |
| POST `/voice/interpret` | Interpret a bounded transcript. Write commands return a proposal or apply an explicitly scoped confirmation/action. |
| POST `/voice/transcribe?language=hi-IN` | Transcribe a single raw audio upload using its audio MIME type. Add `retain=true` to opt in to storing accepted command audio. |
| POST `/voice/speak` | Synthesize a proposal read-back using `proposalId`, `sessionId`, `version`, `bed`, and `language`. For an alert awaiting delivery, send `alertId` and `language`. |
| GET `/audio/{clipId}` | Retrieve a confirmed, unexpired source recording. |
| POST `/sync` | Submit an outbox batch with an independent receipt for each event. |
| POST `/demo/advance` | Move synthetic time forward by `minutes`. |

### Observation flow

1. Send `{ "sessionId": "demo-1", "transcript": "Bed teen, dhadkan ek sau chaar", "language": "hi-IN" }` to `/voice/interpret`.
2. Show the returned proposal and read-back text. If the optional provider is configured, `/voice/speak` returns WAV for one proposed bed.
3. After the read-back finishes and the reply channel is available, call `/proposals/{id}/arm` with the proposal's `sessionId` and `version`.
4. Submit the same reference to `/proposals/{id}/confirm` or send `haan` to `/voice/interpret` with `proposalId`, `proposalVersion`, and `sessionId`. Use `verifiedExceptions: true` on the explicit confirmation route after rechecking an exceptional reading.
5. Refresh the ward and notification list. If playback is attempted, send an alert event such as `{ "type": "delivery", "expectedVersion": 1, "channel": "audio", "result": "delivered" }`.

For voice commands captured before transcription, pass `bedAssignments` as a map from bed number to assignment ID, for example `{"3":"<assignment ID>"}`. Capture the ID from `/ward` when recording begins. The server rejects a charting command if the recorded bed assignment has changed.

For manual input, create a proposal with `{ "kind": "record", "sessionId": "demo-1", "entries": [{ "bed": 3, "observations": [{ "field": "fhr", "value": 140 }] }] }`. Each entry may include an explicit `observedAt` in UTC. Core fields are `fhr`, `pulse`, `dilation`, `contractions`, `duration`, `temperature`, `bp`, `liquor`, `assessment`, and `plan`. BP uses `{ "systolic": 140, "diastolic": 90 }`. The contraction count represents an observed ten-minute interval. Temperature defaults to Celsius and accepts `"unit": "°F"` explicitly.

A stage proposal uses `kind: "stage"`, `bed`, `sessionId`, and `stageChange`. Stage changes accept `stage` and optional `effectiveAt`, `pushing`, `reason`, `destination`, or `birth` details. To close an encounter after birth or transfer releases its bed, use `encounterId` and `expectedRevision` in place of `bed`. An amendment or void uses `observationId`, `expectedRevision`, and `reason`. An amendment also supplies the replacement `value` and optional `unit`.

### Outbox and audio

An outbox request contains `{ "events": [{ "key": "event-1", "operation": "offline-record", "body": { ... } }] }`. Each result is acknowledged, rejected, or conflicted. An offline record must contain `sessionId`, UTC `capturedAt` and `confirmedAt`, and an `entries` array. Each entry includes `bed`, `encounterId`, `assignmentId`, `expectedRevision`, `observedAt`, and `observations`. Use the revision and assignment from the local chart when the operator reviewed the entry. The backend validates both and stores the client-reported confirmation timestamp separately from receipt time. The browser outbox and its local confirmation workflow belong to the frontend.

When transcription opt-in returns an `audioClipId`, pass it together with the unchanged transcript and `kind: "speech"` to interpretation. The backend binds the clip to that actor and proposal during its transaction. Pending clips expire after five minutes and confirmed clips after 24 hours. The audio endpoint exposes confirmed clips, and the chart report indicates when playback has expired.

### Go development milestones

| Version | Tested increment |
|---|---|
| 0.1.0 | Encounters, bed assignments, stages, SQLite rollback and replay |
| 0.2.0 | Versioned proposals, read-back confirmation, atomic writes, corrections and voids |
| 0.3.0 | Review criteria, observation timers, alert delivery and action history |
| 0.4.0 | Hindi and English transcript interpretation, read-backs, and vendor adapter |
| 0.5.0 | HTTP integration, reports, handover, roles, and batch sync |
| 0.6.0 | Offline observation receipts, source clip retention, concurrent retry coverage, and a database migration smoke test |
| 0.6.1 | Package separation, API compatibility checks, and regression coverage for atomic audio and ward changes |
| 0.7.0 | Typed configuration, structured logs, request IDs, panic recovery, `/ready`, `/metrics`, per-actor rate limiting, background proposal expiry, Makefile |

The scope is the backend for the synthetic demonstration. The voice adapter uses bounded REST clips and the live provider requires credentials. Provider request/response handling is tested with fixtures. The deployed acoustic performance, continuous browser capture, playback, printing, and browser-side persistence are separate from the backend tests. The interpretation grammar covers the documented Hindi and English command families. Marathi, Bengali, Tamil, and the full Labour Care Guide sections remain future work.

The review profile follows the published reference thresholds for supported fields. Clinical deployment and clinical evaluation are outside this prototype. [WHO Labour Care Guide chart](https://www.who.int/docs/default-source/reproductive-health/maternal-health/who-labour-care-guide.pdf)

Provider contracts were checked against the official documentation. [Sarvam speech-to-text](https://docs.sarvam.ai/api/api-guides-tutorials/speech-to-text/overview) · [Sarvam text-to-speech](https://docs.sarvam.ai/api/api-reference/text-to-speech/convert)
