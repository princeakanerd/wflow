# Pehli Saans backend

Go 1.25+ and SQLite serve a fictional six-bed labour ward with four seeded encounters. The API is at `/api/v1`. The demonstration starts at 10:40 IST and advances through a dedicated endpoint. Observation dates follow this clock. Confirmation deadlines and audio retention use wall time.

## Run and test

Run these commands from the project root.

```sh
cd backend
make lint race      # gofmt check, go vet, tests with the race detector
make build          # bin/pehli-saans with the git version embedded
make run
make web run-web    # build the web app, then serve it and the API on :8787
```

For the full demo with voice (Whisper hears, Indian voices speak, the local follow-up assistant reads replies):

```sh
make voices         # once: the Indian Piper voices (about 600 MB)
make demo           # Whisper, Piper, macOS voices, the assistant if its model is present, and the app on :8787
DEMO_MMS=1 make demo  # also native-speaker voices for Punjabi, Assamese and Odia (non-commercial)
```

The assistant's model (once, about 7 GB): `curl -L -C - -o ~/models/gemma-3-12b-it-Q4_K_M.gguf https://huggingface.co/ggml-org/gemma-3-12b-it-GGUF/resolve/main/gemma-3-12b-it-Q4_K_M.gguf`. Keys for Wispr Flow and the assistant can also be set in the app under System → Connections.

On Windows, run the same commands from Git Bash, and use Microsoft Edge, which has Indian English voices built in:

```sh
python -m venv ~/tools/piper-venv && ~/tools/piper-venv/Scripts/python -m pip install "piper-tts[http]"
make voices demo     # Piper from ~/tools/piper-venv (or PIPER_PYTHON); the browser recogniser hears
```

Speech-to-text then uses the browser's recogniser, which is fast and accurate. Whisper on a laptop CPU takes seconds per command. If the whisper.cpp release binaries cannot be installed, `pip install pywhispercpp` into the same venv and run `DEMO_WHISPER=1 make demo` to serve the same `/inference` API from [tools/whisper-py](tools/whisper-py/server.py). On Windows it uses `models/ggml-small-q5_1.bin` when present (`WHISPER_MODEL` overrides it). For a smaller assistant, set `PEHLI_LLM_GGUF` to a Gemma 3 4B file and `PEHLI_LLM_MODEL=gemma-3-4b`. Without a Wispr Flow API key, nurses can still dictate with the Wispr Flow desktop app: switch on "Dictate with Wispr Flow" and use Flow's own shortcut in the command box. What Flow types is sent and read back by itself.

Requires Go 1.25 or newer (`brew install go`). The functional requirements and version plan are in [docs/FUNCTIONAL_REQUIREMENTS.md](docs/FUNCTIONAL_REQUIREMENTS.md).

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
| `SARVAM_API_KEY` | Enables the optional paid Sarvam engines when bearer authorization is configured. |
| `PEHLI_STT_PROVIDERS` | Recogniser preference order, default `whisper,openai,sarvam`. Only configured engines join. |
| `PEHLI_TTS_PROVIDERS` | Voice preference order, default `piper,espeak,sarvam`. |
| `PEHLI_WHISPER_URL`, `PEHLI_WHISPER_MODEL` | whisper.cpp server URL and the model label shown in diagnostics. |
| `PEHLI_WHISPER_PROMPT` | `none` (default) or `vocabulary` — a numbers-free list of clinical terms sent as Whisper's prompt. |
| `PEHLI_OPENAI_STT_URL`, `PEHLI_OPENAI_STT_KEY`, `PEHLI_OPENAI_STT_MODEL` | Any OpenAI-compatible transcription API, e.g. Groq's free tier `https://api.groq.com/openai/v1` with `whisper-large-v3-turbo`. |
| `PEHLI_PIPER_URL`, `PEHLI_PIPER_VOICES` | Piper server URL and `locale=voice` pairs, default `hi-IN=hi_IN-pratham-medium,en-IN=en_US-lessac-medium`. |
| `PEHLI_ESPEAK_PATH` | eSpeak NG binary. Empty auto-detects `espeak-ng` on `PATH`; `off` disables it. |
| `PEHLI_VOICE_TIMEOUT_SECONDS` | Per-call engine timeout, default 20. |
| `PEHLI_LOG_LEVEL` | `debug`, `info` (default), `warn` or `error`. |
| `PEHLI_RATE_LIMIT` | POST requests per actor per minute, default 240; `0` disables limiting. |
| `PEHLI_RECEIPT_RETENTION_DAYS` | Days idempotency receipts are kept, default 30; `0` keeps them forever. Keep it longer than any device stays offline, because a replayed event whose receipt is gone would write again. |
| `PEHLI_SWEEP_SECONDS` | Interval of the background job that expires lapsed proposals and runs postpartum follow-up, default 5. |
| `PEHLI_WEB_DIR` | Serve the built web app (`frontend/dist`) at `/`. Empty serves the API only. |
| `PEHLI_FOLLOWUP_CHANNEL` | `simulator` (default) or `whatsapp`. See [docs/FOLLOW_UP.md](docs/FOLLOW_UP.md). |
| `PEHLI_FACILITY_NAME`, `PEHLI_EMERGENCY_NUMBER` | Name in follow-up greetings (default: the ward name) and the number in danger advice (default 108). |
| `PEHLI_ABDM_CLIENT_ID`, `_CLIENT_SECRET`, `_GATEWAY`, `_CM_ID`, `_JWKS_URL` | ABDM gateway as a Health Information Provider; on when the client ID is set, which also requires `PEHLI_HFR_ID`. |
| `PEHLI_HFR_ID` | The facility's ABDM Health Facility Registry ID, carried in ABDM-profiled FHIR exports. |
| `PEHLI_WISPR_API_KEY`, `_URL` | Wispr Flow API for in-app push-to-talk dictation (or set the key in System → Connections). Without it, the ward's recogniser transcribes. |
| `PEHLI_LLM_URL`, `_MODEL`, `_KEY` | The follow-up assistant: any OpenAI-compatible chat endpoint, e.g. a local llama.cpp server (or set it in System → Connections). |
| `PEHLI_LLM_REASONING_EFFORT` | `low`, `medium` or `high` for a hosted reasoning model (e.g. `openai/gpt-oss-120b` on Groq, as in `render.yaml`): sent as `reasoning_effort`, with room added to `max_tokens` for its thinking. |
| `PEHLI_MACOS_SAY` | macOS Indian voices (auto-detected on a Mac; `off` disables). |
| `PEHLI_MMS_TTS_URL` | Opt-in Meta MMS voices for Punjabi, Assamese and Odia (tools/mms-tts; CC-BY-NC, demonstrations only). |
| `PEHLI_SETTINGS_FILE` | Where keys set from the app are kept (default beside the database, mode 0600). |
| `PEHLI_CALL_CHANNEL` | Follow-up calls for mothers enrolled for them: `simulator` (default with the simulator channel), `twilio` or `off`. |
| `PEHLI_TWILIO_ACCOUNT_SID`, `_AUTH_TOKEN`, `_FROM`, `_API`, `PEHLI_PUBLIC_URL` | Twilio Programmable Voice; all but the API are required for `twilio`. The public URL is the https base Twilio reaches, used to verify webhook signatures. |
| `PEHLI_WHATSAPP_PHONE_ID`, `_TOKEN`, `_TEMPLATE`, `_APP_SECRET`, `_VERIFY_TOKEN`, `_API`, `_ASHA_URGENT_TEMPLATE`, `_ASHA_ROUTINE_TEMPLATE` | WhatsApp Business Cloud API (Graph v27.0 by default). All but the templates and API are required for the `whatsapp` channel. |

The demo uses a single ward and SQLite transactions. It stores the ward as a structured snapshot with separate SQLite tables for idempotency receipts and bounded audio clips. The recorder, reviewer, and observer credentials are demonstration identities. Use synthetic data.

## Languages, accessibility and communication (v2)

The research behind these features is in [docs/RESEARCH.md](docs/RESEARCH.md).

- **Fifteen languages.** Hindi, English, Bengali, Marathi, Telugu, Tamil, Gujarati, Urdu, Kannada, Odia, Malayalam, Punjabi, Assamese, Nepali and Sindhi (the last two added in v2.1 because Wispr Flow lists them, BFR-LNG-18). `GET /api/v1/languages` shows what each one supports today, with tested example commands. Since v2.1, commands are interpreted in all fifteen (BFR-LNG-15); spoken commands in a language that has not passed the recorded-speech gate are verified value by value (BFR-LNG-16); text typed by a dictation app such as Wispr Flow is read in every one (BFR-LNG-17).
  - **Spoken output works everywhere already:** read-backs, answers, alerts, handover, narration and counselling, in every one of the fifteen.
  - **Commands:** interpreted in all fifteen. Each non-Hindi, non-English language has a grammar front-end (`internal/speech/lang`, numbers from Unicode CLDR). Spoken commands count as validated only once `make eval-languages` passes ([docs/SPEECH_EVAL_LANGUAGES.md](docs/SPEECH_EVAL_LANGUAGES.md)); until then every spoken value is read back digit by digit and must be verified.
  - **Wording:** lives in `internal/i18n/locales/*.json`, editable by native-speaking reviewers.
- **No language picker.** Send `language: "auto"` and the script, Whisper's own detection, or a small locally trained model (`make train-langid`, [docs/LANGID_MODEL.md](docs/LANGID_MODEL.md)) chooses the language.
- **Indic engines.** `tools/indic-asr`, `tools/indic-tts` and `tools/indic-mt` serve AI4Bharat IndicConformer, Indic Parler-TTS and IndicTrans2 (MIT or Apache-2.0). Set `PEHLI_INDIC_ASR_URL`, `PEHLI_INDIC_TTS_URL` and `PEHLI_TRANSLATE_URL` to use them. The weights are gated on Hugging Face, so log in first.
- **Dictation.** `POST /encounters/{id}/notes` and `POST /voice/dictate` take free-text notes, with spoken punctuation and machine translation labelled as such. The stream's `mode: "dictation"` dictates continuously. Notes never become chart values.
- **Blind and low-vision users.**
  - **Narration:** `POST /narration` and `/narration/{id}/next|previous|repeat` read any view aloud, chunk by chunk, in any language. Voice navigation works in every language ("next", "अगला", "తర్వాత"…).
  - **Speech:** `/voice/speak` with `narrationId` and `rate` speaks a chunk faster or slower.
  - **Earcons:** `GET /earcons/{name}` signals confirmed, cancelled, alert, error or listening.
- **After birth.** The bed stays held for postpartum monitoring:
  - **Fields:** blood loss, uterine tone, APGAR, birth weight, breastfeeding, skin-to-skin contact and oxytocin.
  - **Haemorrhage alert:** fires on the WHO E-MOTIVE trigger.
  - **Breastfeeding:** a reminder is due one hour after birth.
- **Talking with the mother.**
  - **Language:** `POST /encounters/{id}/language` sets the mother's preferred language.
  - **Counselling:** `/counselling` serves scripts on danger signs, breastfeeding and warmth.
  - **Phrasebook:** the nurse says "zor lagao" and it plays in the mother's language (`/phrasebook`).
  - **Her answers:** `/answers` and `/voice/answer` understand her yes or no.
  - **Referral:** `/encounters/{id}/referral` gives the receiving hospital a summary and the family an explanation in their language.

Real-speech evaluation uses a frozen, consented recording set: see [docs/RECORDING_PROTOCOL.md](docs/RECORDING_PROTOCOL.md) and `go run ./cmd/human-eval prompts|freeze|run`.

## Care continuity (v2.1)

Requirements: section 14 of [docs/FUNCTIONAL_REQUIREMENTS.md](docs/FUNCTIONAL_REQUIREMENTS.md).

- **Labour Sentinel** (`GET /insights`, and `insights` on each bed of `/ward`). Counts down to each time-based review threshold from 75% of it: cervical lag at the current dilatation, and second-stage duration (new rule RULE-013, alert `SECOND_STAGE_LONG`: 3 h for a first birth, 2 h otherwise, WHO 2018). It marks the referral packet ready for stalled progress, a haemorrhage trigger, or any review alert unresolved for 15 minutes. Deterministic and cited; it never recommends treatment or referral.
- **FHIR R4 export** (`GET /encounters/{id}/fhir`). A document Bundle with LOINC-coded observations, the newborn linked to the mother (HL7 maternal and infant health IG), oxytocin as MedicationAdministration and review alerts as Flags.
- **ABHA** (`POST /encounters/{id}/abha`). Links the mother's ABHA number or address (self-declared until ABDM verification), exported with the ABDM identifier system. What the ABDM gateway still needs: [docs/ABDM_INTEGRATION.md](docs/ABDM_INTEGRATION.md).
- **Postpartum follow-up** (`POST /encounters/{id}/followup`, `GET /followups`, `POST /followups/{id}/replies`, `POST /community-tasks/{id}/events`, `/webhooks/whatsapp`). Danger-sign check-ins at 24 h, 48 h, day 7 and week 6 in the mother's language, over the simulator or WhatsApp, with urgent or routine tasks for her ASHA. Design, WhatsApp setup and reliability: [docs/FOLLOW_UP.md](docs/FOLLOW_UP.md).
- **Web app.** `PEHLI_WEB_DIR=../frontend/dist make run` serves the product site and the ward app from the API's own origin.

## Containers

`compose.yaml` starts the whole stack: a one-shot service downloads the speech models into a volume (each checked against a pinned SHA-256), then whisper.cpp (built from a pinned release), the Piper server and the API (a static binary on a distroless, non-root image) start in order with health checks.

```sh
cp deploy/env.example .env      # set PEHLI_API_TOKEN (openssl rand -hex 24)
docker compose up --build       # API on http://127.0.0.1:8787
```

CI (`.github/workflows/backend.yml`) runs gofmt and vet, race tests, the OpenAPI drift test and validator, `make train` reproducibility, govulncheck, and builds all three images, starting the API image until its health check passes.

## Free voice models

All engines below are free and run on the local machine; no audio leaves it. Each is optional: the server lists what is configured and reachable at `GET /api/v1/voice/providers`, fails over in preference order, and opens a circuit breaker for 30 s after three consecutive engine failures. Typed and manual input always work without any engine.

```sh
brew install whisper-cpp espeak-ng ffmpeg
mkdir -p models/piper
curl -L -o models/ggml-large-v3-turbo-q5_0.bin \
  https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-large-v3-turbo-q5_0.bin   # 574 MB
whisper-server -m models/ggml-large-v3-turbo-q5_0.bin --port 8178 --convert -l hi &

uv tool install "piper-tts[http]"
for v in hi/hi_IN/pratham/medium/hi_IN-pratham-medium en/en_US/lessac/medium/en_US-lessac-medium; do
  n=$(basename $v); for ext in onnx onnx.json; do
    curl -L -o models/piper/$n.$ext https://huggingface.co/rhasspy/piper-voices/resolve/main/$v.$ext; done; done
~/.local/share/uv/tools/piper-tts/bin/python -m piper.http_server -m hi_IN-pratham-medium --data-dir models/piper --port 5055 &

PEHLI_WHISPER_URL=http://127.0.0.1:8178 PEHLI_PIPER_URL=http://127.0.0.1:5055 make run
```

`POST /api/v1/voice/command?sessionId=s1&language=hi-IN` accepts raw audio (WAV up to 30 s, or webm/mp3/ogg/flac/m4a when whisper-server runs with `--convert`) and returns the transcription with its provider, confidence scope, attempts and latency, plus the same proposal or read-only answer as `/voice/interpret`. A retry with the same `Idempotency-Key` and audio replays the stored result without transcribing again.

Measured on this machine (Apple M4, synthetic Piper voice), recognition takes about 1.3 s per utterance. Two safety findings shaped the adapters: a prompt containing an example measurement made Whisper copy the prompt and drop the spoken bed number, so prompts never contain numbers; and Piper silently substitutes its default voice for a missing one, so the adapter verifies every configured voice before speaking.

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
| `internal/evaluation`, `cmd/speech-eval` | Scripted commands, safety-based scoring and the end-to-end speech evaluation harness |
| `internal/nlu`, `internal/nlu/corpus`, `cmd/train-intent` | Utterance classifier, its synthetic corpus and real-transcript evaluation set, and the trainer (`make train`) |
| `internal/speech/chain` | Ordered failover across engines with per-engine circuit breakers and metrics |
| `internal/speech/whisper` | whisper.cpp server and OpenAI-compatible (Groq free tier, speaches, LocalAI) recognisers |
| `internal/speech/piper`, `internal/speech/espeak` | Free offline neural (Piper) and formant (eSpeak NG) speech output |
| `internal/speech/sarvam` | Optional paid Sarvam transcription and synthesis |
| `internal/input`, `internal/fault` | Shared input validation and errors returned to clients |

The API calls the service, which coordinates ward rules and uses interfaces for SQLite and speech operations. SQLite commits the ward state, idempotency receipt, and any audio changes together. Unit tests live beside the domain, speech, and storage code. The HTTP integration suite exercises these packages through the public routes.

## API contract

The machine-readable contract is [docs/openapi.json](docs/openapi.json) (OpenAPI 3.1), also served at `GET /openapi.json`. It is generated from the router's own route table and the Go request types, and a test fails if the committed file is stale: run `make openapi` after changing a route or type.

Send `X-Device-ID: <device>` on requests from a recording device. Proposals and every audit row record it separately from the clinician; without the header the clinician's open shift supplies it.

### Continuous listening (WebSocket)

`GET /api/v1/voice/stream` upgrades to a WebSocket with subprotocol `pehli-saans.v1` (a browser sends its token as a second subprotocol, `bearer.<token>`). Send `{"type":"start","language":"hi-IN","sampleRate":16000,"sessionId":"s1","interpret":true}`, then binary 16-bit little-endian mono PCM frames, then `{"type":"stop"}`. The server detects speech itself (adaptive noise floor, 700 ms end-of-speech silence, 15 s cap, clicks under 300 ms dropped) and sends `speech_start`, `speech_end`, `partial` (display only, never acted on), `final`, `interpretation` (same result as `/voice/command`, idempotency key `<sessionId>-u<n>`), `error` and `stopped`. Sessions last at most 10 minutes, close after 30 s without audio, and each clinician may hold two.

```sh
go run ./cmd/stream-client -server ws://127.0.0.1:8787 recording.wav   # streams a WAV at real-time pace
```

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
| POST `/demo/clock` | `{"mode": "paused" \| "running" \| "real"}`. Real time is refused if it would move the clock backwards. |
| POST `/demo/reset`, `/demo/restore` | `{"confirm": "RESET"}` or `{"confirm": "RESTORE", "backupId": "…"}`. The current ward is backed up in the same transaction and pending proposals are cancelled. |
| GET `/demo/backups` | Stored backups, newest first. |
| GET `/config` | Active clinical profile: thresholds, schedules, repeat cadence, confirmation windows, clock mode. |
| GET `/encounters?status=active\|closed\|all` | Encounter list with current bed. |
| GET `/due?fields=all` | All due parameters; without `fields`, FHR tasks plus a spoken `answer` in Hindi and English. |
| GET `/handover/speech?language=hi-IN&bed=n` | Handover as one spoken chunk per bed, so a client can pause, repeat or skip. |
| POST `/handover/acknowledgements` | Record outgoing and incoming staff for a handover snapshot (`wardRevision`); a stale snapshot is flagged. |
| POST `/shifts`, `/shifts/{id}/pause\|resume\|end`; GET `/shifts/current` | Recorder shifts with device ID. Pausing or ending is refused while that recorder has an unconfirmed proposal. |
| POST `/alerts/{id}/events` with `type: "mute"` | Silence audio repeats for 1–30 `minutes`; the visual alert stays and the mute is audited. |
| GET `/export/backup`; POST `/import/preview` | Schema-versioned JSON backup (no audio); preview validates duplicates, references and bed overlaps without changing anything. |
| GET `/audit?encounterId=&actorId=&deviceId=&type=&from=&to=&limit=` | Filtered audit history, newest first. |
| GET `/metrics/pilot` | De-identified pilot metrics with their definitions: FHR slot completeness, entry delay, alert response, proposal outcomes, entries by source. |
| POST `/voice/command`, GET `/voice/providers` | See "Free voice models". |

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
| 2.7.0 | Fixes from the demo run: Indian voices in every language (macOS, Indian Piper voices, opt-in MMS), every prompt spoken in the nurse's language, phrases spoken, yes/no in any language confirms, the mic works without setup, Wispr Flow push-to-talk inside the app (API key set on the website), a local language model reads mothers' replies and answers their questions (only towards caution), calls let the mother choose her language, `make demo` starts the whole stack |
| 2.6.0 | ABDM exchange as a Health Information Provider: care-context linking, consent notifications, health-information requests answered with the Fidelius-encrypted DischargeSummaryRecord (byte-exact with the Fidelius CLI vectors), gateway-signed callbacks verified |
| 2.5.0 | FHIR export profiled as an ABDM DischargeSummaryRecord (NRCeS ndhm.in 6.5.0) on request, built to the published constraints and unit-tested; `make validate-fhir` runs the official HL7 validator (run pending) |
| 2.4.0 | Voice-call follow-up for mothers without WhatsApp: one call per check-in, questions spoken in her language (Twilio voices, or the server's own engine for the five languages Twilio cannot speak), 1/2 keypad answers, signed Twilio webhooks checked against Twilio's own test vectors, call simulator in the web app; language front-ends built lazily (start-up 474 ms faster) |
| 2.3.0 | The Labour Sentinel re-checks every chart in the background (time-based alerts raised unattended, at the right time), opt-in system notifications for a hidden dashboard, the ASHA messaged on WhatsApp in her language with an "I am going" acknowledgement |
| 2.2.0 | WhatsApp voice notes transcribed in the mother's language (a spoken "no" is re-asked), sentence replies classified, reduced-motion fix found by the WCAG test, receipt pruning (schema v4), finished proposals archived out of the snapshot |
| 2.1.0 | Care continuity: Labour Sentinel countdowns and second-stage review rule, referral packets, FHIR R4 document export with mother–newborn linking, ABHA linking, postpartum WhatsApp/simulator follow-up with ASHA tasks and a transactional outbox, same-origin web app serving |
| 2.0.0 | Thirteen languages (catalogues, CLDR front-ends, locally trained language ID, Indic engine servers), dictation and labelled translation, narration and earcons for blind users, postpartum and newborn charting with the WHO haemorrhage trigger, counselling, interpreter phrasebook, yes/no answers, referral summary |
| 1.6.0 | One-hour soak test with injected engine faults: no duplicate writes, bounded retries, breakers, no leak; snapshot growth measured |
| 1.5.0 | Container images (distroless API, whisper.cpp from a pinned release, Piper), compose stack with hash-checked model download, CI workflow, `--healthcheck`, vulnerable x/text upgraded |
| 1.4.0 | Frozen held-out human-recording set: manifest with consent and pseudonyms, hash lock with re-freeze history, `human-eval`, recording protocol, trainer refuses held-out transcripts |
| 1.3.0 | Marathi, Bengali and Tamil front-ends from CLDR numbers and closed vocabularies, release gate with two synthetic voices (all three fail it and stay disabled) |
| 1.2.0 | Continuous recognition over WebSocket with server-side voice-activity detection, partial and final transcripts, per-utterance idempotent interpretation, stream limits and metrics; `cmd/stream-client` |
| 1.1.0 | Device ID on every proposal and audit row (`X-Device-ID`), OpenAPI 3.1 contract generated from the route table with drift and routing tests |
| 1.0.0 | Workflow endpoints: shifts, clock modes, reset/restore with automatic backups, backup export and import preview, encounter list, all-parameter due list, spoken bed/due/handover answers, handover acknowledgements, alert mute, audit filters, de-identified pilot metrics |
| 0.11.0 | Speech evaluation harness (`make eval-speech`, `docs/SPEECH_EVAL.md`) and the fixes it found: longer confirmations, "hand over", leading BID, more bed spellings, split तापमान |
| 0.10.0 | Trained utterance classifier (pure Go, embedded, deterministic) deciding silence vs "please repeat" vs read-only answer when the grammar cannot parse; speculative-question and handover rules; see `docs/INTENT_MODEL.md` |
| 0.9.0 | Normalisation hardened against real Whisper output (danda, commas, bed spellings, fused numbers, बटा), "which bed?" instead of silence, ambiguity records with digit-by-digit read-back and identity cue |
| 0.8.0 | Free voice engines (whisper.cpp, OpenAI-compatible, Piper, eSpeak NG), failover chain with circuit breakers, `/voice/command`, `/voice/providers`, WAV validation |
| 0.7.0 | Typed configuration, structured logs, request IDs, panic recovery, `/ready`, `/metrics`, per-actor rate limiting, background proposal expiry, Makefile |

The scope is the backend for the synthetic demonstration. The voice adapter uses bounded REST clips and the live provider requires credentials. Provider request/response handling is tested with fixtures. The deployed acoustic performance, continuous browser capture, playback, printing, and browser-side persistence are separate from the backend tests. The interpretation grammar covers the documented Hindi and English command families. Marathi, Bengali, Tamil, and the full Labour Care Guide sections remain future work.

The review profile follows the published reference thresholds for supported fields. Clinical deployment and clinical evaluation are outside this prototype. [WHO Labour Care Guide chart](https://www.who.int/docs/default-source/reproductive-health/maternal-health/who-labour-care-guide.pdf)

Provider contracts were checked against the official documentation. [Sarvam speech-to-text](https://docs.sarvam.ai/api/api-guides-tutorials/speech-to-text/overview) · [Sarvam text-to-speech](https://docs.sarvam.ai/api/api-reference/text-to-speech/convert)
