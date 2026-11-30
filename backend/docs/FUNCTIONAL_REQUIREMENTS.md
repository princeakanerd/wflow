# Pehli Saans backend — functional requirements

Scope: the Go backend only. The browser frontend is out of scope for this document; where a requirement needs a client, the backend contract it must expose is specified instead. Product-level requirement IDs in brackets refer to [requirements3.md](../../requirements3.md).

Status legend: **Done** = implemented and tested in the v0.6.1 draft · **Done vX** = implemented and tested in version X · **Partial** = present but incomplete, with the remaining part named.

All data is synthetic. Nothing here authorises use with real patients.

---

## 1. Platform and operations

| ID | Requirement | Status |
|---|---|---|
| BFR-PLT-01 | All configuration comes from environment variables parsed once at start-up into a typed, validated `config` struct. Invalid values stop start-up with a message naming the variable. No package reads `os.Getenv` directly except `config`. | Done v0.7 |
| BFR-PLT-02 | Structured JSON logging (`log/slog`) with level from `PEHLI_LOG_LEVEL`. Logs carry request ID, route pattern, status, latency and error code — never transcripts, patient names, notes or audio [SEC-007]. | Done v0.7 |
| BFR-PLT-03 | Every response carries `X-Request-ID`. An incoming valid ID is reused; otherwise one is generated. Errors include the request ID in the body. | Done v0.7 |
| BFR-PLT-04 | `GET /health` (liveness, no dependencies) and `GET /ready` (database reachable, schema version, each voice provider's configured/healthy state). | Done v0.7 |
| BFR-PLT-05 | `GET /metrics` in Prometheus text format: request counts and latency histograms by route and status, voice-stage latency and failures by provider, proposals created/confirmed/expired, alerts raised. No clinical payloads [MOD-012, NLP-009]. | Done v0.7 |
| BFR-PLT-06 | Panics inside a handler are recovered, logged with the request ID, and returned as `500 INTERNAL_ERROR`. | Done v0.7 |
| BFR-PLT-07 | Graceful shutdown on SIGINT/SIGTERM with a bounded drain; background workers stop through context cancellation. | Done v0.7 |
| BFR-PLT-08 | Request limits: JSON bodies ≤ 64 KiB, audio ≤ 2 MB, transcript ≤ 1,200 characters, sync batch ≤ 50 events, ≤ 4 concurrent voice calls [SEC-009]. | Done |
| BFR-PLT-09 | Per-actor token-bucket rate limit on mutating and voice routes; excess returns `429 RATE_LIMITED` with `Retry-After` [SEC-009, AC-114]. | Done v0.7 |
| BFR-PLT-10 | `--version` flag and version in `/health`, `/ready`, `/capabilities` and exports [SET-005, ASR-016]. | Done v0.7 |
| BFR-PLT-11 | Makefile targets: `build`, `test`, `race`, `vet`, `lint` (gofmt check), `run`, `train`, `eval-speech`, `cover`. | Done v0.7 |

## 2. Identity, roles, sessions and shifts

| ID | Requirement | Status |
|---|---|---|
| BFR-USR-01 | Bearer tokens (≥ 24 chars, distinct) map to synthetic actors: nurse (writer), reviewer (writer + resolve/amend others), observer (read-only). Loopback-only tokenless mode for local development [USR-001, USR-004, SEC-002]. | Done |
| BFR-USR-02 | Observer mutation attempts are rejected at the service boundary with `403 READ_ONLY` [AC-009]. | Done |
| BFR-USR-03 | Shift lifecycle: `POST /api/v1/shifts` start, `POST /shifts/{id}/pause|resume|end`, `GET /shifts/current`. Ending a shift never closes encounters, alerts or timers [USR-005, USR-006]. | Done v1.0 |
| BFR-USR-04 | A shift cannot end and an actor switch is refused while that actor has a pending, unexpired proposal (`409 CONFIRMATION_PENDING`) [USR-007, AC-008]. | Done v1.0 |
| BFR-USR-05 | Device/session ID is recorded separately from the clinician on every proposal and audit row [USR-002]. | Done v1.1 (see BFR-DEV-01–06) |

## 3. Ward configuration and the demo clock

| ID | Requirement | Status |
|---|---|---|
| BFR-SET-01 | `GET /api/v1/config` returns the active clinical profile (rule thresholds, reminder intervals, alert repeat cadence, confirmation window), its version, and the bed count [SET-003, SET-005]. | Done v1.0 |
| BFR-SET-02 | The demo clock starts at 10:40 IST, advances via `POST /demo/advance`, and can be paused/resumed or switched to real time via `POST /demo/clock` [DEM-007, TIM-013]. | Done v1.0 |
| BFR-SET-03 | `POST /demo/reset` restores the fixtures only with `{"confirm":"RESET"}`, writes a JSON backup of the current ward first, cancels pending proposals, and returns the backup ID [DEM-008, EXP-011, AC-110]. | Done v1.0 |
| BFR-SET-04 | Fixtures at 10:40: Bed 1 due, Bed 2 overdue by 20 min (FHR 50 min old), Bed 4 overdue by 5 min, Bed 3 not due; Bed 4 has documented 6 cm at 05:30, 08:00 and 10:40 [DEM-002–006, AC-082]. | Done |

## 4. Encounters and beds

| ID | Requirement | Status |
|---|---|---|
| BFR-PAT-01 | Admit (`POST /encounters`) with name, bed, optional age, parity, stage, registration ID, labour onset, membrane rupture and risk notes. Future timestamps rejected [PAT-001, PAT-002]. | Done |
| BFR-PAT-02 | One active encounter per bed at any instant (`409 BED_OCCUPIED`) [PAT-004, AC-005]. | Done |
| BFR-PAT-03 | Move bed with expected revision; history and alerts follow the encounter; the old assignment is closed [PAT-008, AC-006]. | Done |
| BFR-PAT-04 | Stage transitions (admission → first → second → pushing → birth/transfer/entered-in-error → closed) only through confirmed proposals, with effective time separate from entry time [PAT-010, PAT-011]. | Done |
| BFR-PAT-05 | `GET /encounters?status=active|closed` lists encounters with bed, stage and revision. | Done v1.0 |

## 5. Proposals, confirmation and atomic commits

| ID | Requirement | Status |
|---|---|---|
| BFR-REC-01 | Proposal kinds: record (1–6 beds × 1–10 fields), amend, void, stage. A proposal never writes clinical data [NLP-001, REC-002]. | Done |
| BFR-REC-02 | Read-back → `arm` (reply window opens only after playback) → `confirm` with the exact version. Any revision bumps the version and disarms [VAL-011, AUD-010]. | Done |
| BFR-REC-03 | One pending proposal per actor+session; a second is refused, not silently replaced [CMD-008]. | Done |
| BFR-REC-04 | Exceptional values (FHR outside 50–220, > 7 contractions, cervix lower than the previous value) require `verifiedExceptions:true` [VAL-003, VAL-004]. | Done |
| BFR-REC-05 | Commit is atomic: observations, encounter revision, audit, alert evaluation, audio retention and idempotency receipt in one SQLite transaction [REC-001, CLN-004]. | Done |
| BFR-REC-06 | Same `Idempotency-Key` + same payload replays the stored result; a different payload returns `409 IDEMPOTENCY_CONFLICT` [REC-013, AC-049]. | Done |
| BFR-REC-07 | Commit is rejected if the bed's assignment or the encounter revision changed after read-back [REC-016, AC-036]. | Done |
| BFR-REC-08 | Every proposal returns structured `ambiguities` (e.g. confusable numbers 104/140, 14/40, 60/16; field inferred from low-confidence speech) and `confirmationReasons`, so the client knows why confirmation is mandatory [ASR-010, VAL-009]. | Done v0.9 |
| BFR-REC-09 | Expired proposals are marked `expired` by a background sweeper (not only lazily), counted in metrics, and never treated as consent [VAL-015, CMD-007]. | Done v0.7 |

## 6. Rules, alerts and reminders

| ID | Requirement | Status |
|---|---|---|
| BFR-CLN-01 | Deterministic WHO LCG thresholds for FHR, pulse, BP (systolic/diastolic independently), temperature, contraction frequency and duration, liquor (blood, grade III meconium), and the timed cervical-lag rule with exact boundaries [RULE-001–009, CLN-002]. | Done |
| BFR-CLN-02 | Alert lifecycle: open → acknowledged / action documented / reassessment pending → resolved (reviewer only), plus invalidated-by-correction and no-longer-current [ALT-004, ALT-012, ALT-013]. | Done |
| BFR-CLN-03 | Delivery events per channel; audio repeats every 5 minutes until acknowledged [ALT-002, ALT-007]. | Done |
| BFR-CLN-04 | Temporary audio mute per alert: `POST /alerts/{id}/events {"type":"mute","minutes":1–30,"note"}` with expiry; the visual alert stays; mute is audited [ALT-011, AC-075]. | Done v1.0 |
| BFR-CLN-05 | Reminder schedule per parameter and stage (FHR 30/5 min, contractions 30/15 min, cervix 4 h first stage, maternal vitals 4 h), deferral with reason [TIM-001–011]. | Done |
| BFR-CLN-06 | `GET /due` returns all overdue/due parameters (not only FHR) when `?fields=all` is passed; FHR-only stays the default for the voice due-list [QRY-001]. | Done v1.0 |

## 7. Voice pipeline — speech-to-text and text-to-speech

| ID | Requirement | Status |
|---|---|---|
| BFR-ASR-01 | Provider adapter interface with separate STT and TTS capabilities, a name, a model ID, supported locales, and a health probe [ASR-001, SCP-008]. | Done v0.8 |
| BFR-ASR-02 | **Whisper (whisper.cpp server)** STT adapter — free, open-weights, runs fully offline; multipart upload to `/inference`; passes a clinical vocabulary prompt; returns transcript, detected language and per-segment `no_speech_prob`/average log-probability as confidence where available [MOD-003, ASR-012, OFF-006]. | Done v0.8 |
| BFR-ASR-03 | **OpenAI-compatible** STT adapter (`/v1/audio/transcriptions`) for Groq's free Whisper tier, speaches/faster-whisper-server, or LocalAI, configured by base URL, key and model [MOD-003]. | Done v0.8 |
| BFR-ASR-04 | **Piper** TTS adapter (HTTP server, free, offline, Hindi `hi_IN` and English voices) returning WAV [TTS-007]. | Done v0.8 |
| BFR-ASR-05 | **eSpeak NG** local TTS fallback (no network, always installable) invoked with fixed arguments and the text on stdin; returns WAV [TTS-007, ERR-007]. | Done v0.8 |
| BFR-ASR-06 | Sarvam (paid, key required) remains an optional adapter. | Done |
| BFR-ASR-07 | Ordered failover chain per capability (e.g. `whisper,openai,sarvam` for STT; `piper,espeak,sarvam` for TTS). Each provider has a circuit breaker (opens after 3 consecutive failures for 30 s). Failover never re-submits a transcript to interpretation twice; the transcription result records which provider produced it [NLP-010, MOD-011]. | Done v0.8 |
| BFR-ASR-08 | Language codes are normalised (`hi-IN` ↔ `hi`, `en-IN` ↔ `en`) per provider; unsupported locales return `422` rather than silently switching language [ASR-015, ERR-018]. | Done v0.8 |
| BFR-ASR-09 | WAV inputs are validated (RIFF header, ≤ 30 s duration computed from the header) before any provider call [AUD-007, SEC-009]. | Done v0.8 |
| BFR-ASR-10 | Per-stage timing returned with every transcription: `latencyMs`, `provider`, `model` and `attempts` (each with provider, outcome and latency); exported to metrics [NLP-009, AC-116]. | Done v0.8 |
| BFR-ASR-11 | `GET /voice/providers` lists every configured provider, capability, model, locales, breaker state and last error code. | Done v0.8 |
| BFR-ASR-12 | `POST /voice/command` — one call that transcribes uploaded audio and interprets it (same proposal path as typed input), returning both transcript and proposal; the transcript is never re-interpreted on retry thanks to the idempotency key [API-001, API-002]. | Done v0.8 |
| BFR-ASR-13 | Speech-evaluation harness (`cmd/speech-eval`): synthesises the scripted utterance set with a TTS provider, transcribes with each STT provider, interprets, and reports field-level exact match, critical numeric substitutions (104/140 etc.) and latency per provider — never only WER [MOD-004–008]. | Done v0.11 |

## 8. Interpretation

| ID | Requirement | Status |
|---|---|---|
| BFR-NLP-01 | Deterministic Hindi/English grammar: bed routing, FHR, pulse, BP pairs, cervix, contractions with window, duration, temperature (°C/°F), liquor, negation correction, relative times, multi-bed positional FHR, birth, second stage, undo, doctor informed, due query, bed query [ASR-004–008]. | Done |
| BFR-NLP-02 | Fuzzy lexical normalisation for misrecognised clinical keywords (bounded edit distance against a closed vocabulary: `dhadakn→dhadkan`, `contration→contraction`, `pulce→pulse`), applied only to keywords, never to numbers [ASR-012]. | Done v0.9 (see BFR-NLP-15) |
| BFR-NLP-03 | Confusable-number detector: when a spoken number belongs to a known acoustic pair (e.g. *chaar*/*chaalis*, *forty*/*fourteen*, *sixty*/*sixteen*, *chaudah*/*chaalis*) the proposal carries an ambiguity record and explicit confirmation is mandatory [ASR-010, AC-024]. | Done v0.9 (see BFR-REC-08) |
| BFR-NLP-04 | **Trained utterance classifier** (character n-gram multinomial logistic regression, trained in Go on a generated, labelled Hindi/English/Hinglish corpus) labelling an utterance as `command`, `query_due`, `handover` or `ambient` — one label per response the service can give. It is used only to decide between **silent ignore** (ambient chatter) and **ask to rephrase** (looks clinical but the grammar could not parse it). It can never create, change or confirm a clinical value [CMD-004, NLP-004, AC-021]. | Done v0.10 |
| BFR-NLP-05 | The classifier model is versioned, embedded in the binary, reproducible from `cmd/train-intent` with a fixed seed, and evaluated on a frozen held-out split; accuracy, per-class F1, safety rates and the end-to-end policy table are written to `docs/INTENT_MODEL.md` [MOD-007, MOD-008]. | Done v0.10 |
| BFR-NLP-06 | Prompt-injection style input ("ignore previous rules…") is treated as ordinary text and can only produce `other` [CMD-015, AC-028]. | Done (grammar has no instruction channel) |
| BFR-NLP-07 | Cervical-history voice query: "Bed chaar kab se 6 cm par hai?" returns the documented level, first-documented time, elapsed minutes and whether reassessment is due [QRY-003, AC-090]. | Done v1.0 |

## 8a. Requirements derived from real recogniser output (added in v0.9)

Measured by synthesising Hindi commands with Piper (`hi_IN-pratham-medium`) and transcribing them with whisper large-v3-turbo through the running API. Before v0.9, 0 of 4 utterances were interpreted; after v0.9, 2 of 4, with the other two failing safely.

| ID | Requirement | Status |
|---|---|---|
| BFR-NLP-08 | Strip sentence punctuation including the Devanagari danda (।, ॥); keep commas as number boundaries so "one forty, three" never becomes 143. | Done v0.9 |
| BFR-NLP-09 | Ignore a recogniser's comma between a keyword and its number ("बेड, तीन", "बीपी, 140"). | Done v0.9 |
| BFR-NLP-10 | Accept observed spellings of "bed" from an explicit list (बेड़, बेट, बेर, बीड). No fuzzy rule for "bed": बेटा (son) is one edit away. | Done v0.9 |
| BFR-NLP-11 | Split tokens fused from two known words (एकसो, सौचालीस, सौचार, बेरदो, बटानब्बे); accept Hindi "बटा" as "over" for BP. | Done v0.9 |
| BFR-NLP-12 | Accept documented number spelling variants (नब्वे, नबे → 90). Never fuzzily repair a number: "साचार", "तीम", "चह" stay unknown and lead to clarification. | Done v0.9 |
| BFR-NLP-13 | "सो" means hundred only directly after a number ("एक सो चार"); "सो रहा था" (was sleeping) keeps its meaning. | Done v0.9 |
| BFR-NLP-14 | A bed word without a usable number, or a measurement without a bed, returns `clarify BED_REQUIRED`; never silence and never an assumed bed. | Done v0.9 |
| BFR-NLP-15 | Fuzzy keyword repair (edit distance ≤ 1 on nukta-free skeletons, unique target, ≥ 4 letters) for field names; every repair is reported. | Done v0.9 |
| BFR-REC-08 | Proposals carry `ambiguities`: CONFUSABLE_NUMBER (with alternatives such as 104 ↔ 140, 40 ↔ 4/14), LOW_CONFIDENCE (< 0.6 on the recogniser's own scale), CONFIDENCE_UNKNOWN (speech without a score) and KEYWORD_REPAIRED. The read-back then spells digits ("एक शून्य चार, एक चार शून्य नहीं"), names the alternatives and adds a patient identity cue. Revising a value clears only that field's flag. | Done v0.9 |
| BFR-NLP-16 | Fuzzy matching of read-only queries ("बागी" for "बाकी") and command-versus-chatter detection by a trained classifier; inferred write intents only ever produce "please repeat". | Done v0.10 |
| BFR-NLP-17 | Speculative questions (अगर / agar / if / suppose / normal / dangerous / kitni honi …) are decided by the grammar as non-commands before any classifier runs, including when they contain a measurement [AC-022]. | Done v0.10 |
| BFR-NLP-18 | "Handover" in any phrasing (हैंडओवर, give me the handover) returns the read-only ward handover. | Done v0.10 |
| BFR-NLP-19 | "Please repeat" from the classifier requires probability ≥ 0.9, or ≥ 0.6 plus a lexical anchor (a clinical or command word, or a number word other than the everyday "do"/"ek"). Questions ending in "?" never trigger it. | Done v0.10 |

## 8b. Requirements derived from the speech evaluation (added in v0.11)

`make eval-speech` synthesises every scripted command with Piper at two speaking rates, with and without white noise at 15 dB SNR, transcribes it with whisper.cpp under each prompt mode, and scores the interpretation by clinical safety. See [SPEECH_EVAL.md](SPEECH_EVAL.md).

| ID | Requirement | Status |
|---|---|---|
| BFR-ASR-13 | The harness above, with outcomes exact / clarified / missed / incomplete / wrong intent / wrong value (hinted or not) / wrong bed / fabricated, STT latency p50/p95, and a JSON record per utterance [MOD-004–008]. | Done v0.11 |
| BFR-ASR-14 | The prompt-mode recommendation treats a difference of fewer than 3 critical outcomes as noise and then prefers more exact interpretations. | Done v0.11 |
| BFR-NLP-20 | Accept the audible confirmations "हाँ सही है", "जी हाँ सही है", "सही है" and the rejection "नहीं, गलत है". A bare "हाँ" was never transcribed correctly in 8 runs (heard हख, कर); its failure is safe because nothing is saved. | Done v0.11 |
| BFR-NLP-21 | Whole-phrase commands ignore recogniser commas. | Done v0.11 |
| BFR-NLP-22 | "BID <number>" at the very start of an utterance is a recognised spelling of bed (whisper writes "BID 4 BP …"); elsewhere BID keeps its meaning of twice daily. | Done v0.11 |
| BFR-NLP-23 | Rejoin split words ("ताप मान", "hand over"); add observed bed spellings बेद, बीट; accept छियानवे's aspiration variants; fuzzy-match डॉक्टर and हैंडओवर. | Done v0.11 |

## 9. Queries, handover, export and backup

| ID | Requirement | Status |
|---|---|---|
| BFR-QRY-01 | Ward view, due list, notifications, bed/ward handover, encounter report and CSV with formula-safe cells [QRY, HND, EXP-008]. | Done |
| BFR-QRY-02 | Spoken summaries: `GET /handover/speech?language=hi-IN&bed=n` returns ordered text chunks (one per bed) built from fixed templates, so a client can pause, repeat or skip [HND-002–004, TTS-001]. | Done v1.0 |
| BFR-QRY-03 | Handover acknowledgement: `POST /handover/acknowledgements` records outgoing and incoming staff and the snapshot revision [HND-006]. | Done v1.0 |
| BFR-EXP-01 | `GET /export/backup` returns a schema-versioned JSON backup of the ward (no audio) with generation time and server version [EXP-005, EXP-006]. | Done v1.0 |
| BFR-EXP-02 | `POST /import/preview` validates a backup (schema version, duplicate IDs, assignment overlaps) and returns counts and problems without changing anything [EXP-010, AC-107]. | Done v1.0 |
| BFR-EXP-03 | `GET /audit?encounterId=&actorId=&type=&from=&to=` filters audit history [COR-010]. | Done v1.0 |
| BFR-MET-01 | `GET /metrics/pilot` returns de-identified operational metrics: FHR completeness per active encounter (observed vs expected slots), median entry delay (recorded − observed), alert acknowledgement latency, clarification and cancellation rates [MET-001–006, MET-009]. | Done v1.0 |

## 10. Offline sync

| ID | Requirement | Status |
|---|---|---|
| BFR-OFF-01 | `POST /sync` processes 1–50 events, each idempotent with its own key, returning acknowledged / rejected / conflict per event; failures do not stop later events [OFF-009, OFF-010]. | Done |
| BFR-OFF-02 | Offline records carry client capture and confirmation times and are validated against assignment and revision; conflicts are never resolved by last-write-wins [OFF-011, OFF-012]. | Done |

## 11. Version plan

| Version | Theme | Requirements |
|---|---|---|
| 0.7.0 | Platform hardening | BFR-PLT-01–11, BFR-REC-09 |
| 0.8.0 | Free voice models and failover | BFR-ASR-01–12 |
| 0.9.0 | Robust normalisation from real recogniser output, ambiguity detection | BFR-NLP-02–03, BFR-NLP-08–15, BFR-REC-08 |
| 0.10.0 | Trained utterance classifier | BFR-NLP-04–05, BFR-NLP-16 |
| 0.11.0 | Speech evaluation harness and the fixes it found | BFR-ASR-13–14, BFR-NLP-20–23 |
| 1.0.0 | Remaining workflow endpoints | BFR-USR-03–05, BFR-SET-01–03, BFR-PAT-05, BFR-CLN-04, BFR-CLN-06, BFR-NLP-07, BFR-QRY-02–03, BFR-EXP-01–03, BFR-MET-01 |
| 1.1.0 | Device on every audit row; OpenAPI contract | BFR-DEV-01–06, BFR-DOC-01–06 |
| 1.2.0 | Streaming recognition | BFR-STR-01–06 |
| 1.3.0 | Marathi, Bengali, Tamil | BFR-LNG-01–05 |
| 1.4.0 | Human-recording evaluation | BFR-HRE-01–04 |
| 1.5.0 | Containers and CI | BFR-OPS-01–04 |
| 1.6.0 | Soak test | BFR-SOAK-01–04 |

Each version: implement → unit and HTTP tests (`go test -race`) → `go vet` and gofmt → manual smoke test against a running server → commit and annotated tag → review for gaps and extend this table.

## 12. Version 1.x iteration (gaps found in the v1.0 review)

The v1.0 review found seven gaps (BFR-NXT-01–07). Each is broken down below into testable requirements and assigned a version.

### 12.1 Device on every audit row — BFR-NXT-01 (v1.1)

| ID | Requirement | Status |
|---|---|---|
| BFR-DEV-01 | Any authenticated request may carry `X-Device-ID` (a stable identifier: letters, digits, `._:-`, at most 100 characters). An invalid value is refused with 422 `INVALID_DEVICE_ID`; CORS allows the header. | Done v1.1 |
| BFR-DEV-02 | Every audit row carries `deviceId` and `deviceSource`: `request` (the header), `shift` (the clinician's open shift when no header was sent), `server` (system and seed actions) or `none`. | Done v1.1 |
| BFR-DEV-03 | Every proposal stores the device it was created from, so a confirmation can be traced to the device that heard it. | Done v1.1 |
| BFR-DEV-04 | `POST /shifts` takes the device from the header when the body omits it; a body that names a different device than the header is refused with 422 `DEVICE_MISMATCH`. | Done v1.1 |
| BFR-DEV-05 | `GET /audit?deviceId=` filters by device. | Done v1.1 |
| BFR-DEV-06 | Ward reset and restore rows are written through the same audit path, so they too carry the device. | Done v1.1 |

### 12.2 Machine-readable contract — BFR-NXT-02 (v1.1)

| ID | Requirement | Status |
|---|---|---|
| BFR-DOC-01 | One route table drives both HTTP registration and documentation; a route cannot be served without being documented. | Done v1.1 |
| BFR-DOC-02 | Request schemas are generated by reflection from the Go types the handlers decode (`additionalProperties: false` where unknown fields are refused); response schemas from the domain types or by property example. Anonymous request structs were named for this. | Done v1.1 |
| BFR-DOC-03 | `GET /openapi.json` serves the OpenAPI 3.1 description without authentication. | Done v1.1 |
| BFR-DOC-04 | `docs/openapi.json` is committed; a test fails when it differs from the generated description (`make openapi` regenerates it). Another test calls every documented route and fails if the router answers with its not-found fallback. | Done v1.1 |
| BFR-DOC-05 | Every operation has a unique `operationId`, a `default` structured error response, bearer security unless public, and the `X-Device-ID` and (for writes) `Idempotency-Key` header parameters. | Done v1.1 |
| BFR-DOC-06 | The document passes `openapi-spec-validator`; CI runs it. | Done v1.1 (CI in v1.5) |

### 12.3 Streaming recognition — BFR-NXT-03 (v1.2)

| ID | Requirement | Status |
|---|---|---|
| BFR-STR-01 | `GET /api/v1/voice/stream` upgrades to a WebSocket. Browsers cannot set headers on a WebSocket, so the token may also be sent as the subprotocol `bearer.<token>` next to `pehli-saans.v1` (never in the URL, which is logged). The configured browser origin is enforced. | Done v1.2 |
| BFR-STR-02 | Protocol: the client sends a JSON `start` message (language, sample rate, session ID, optional bed assignments, whether to interpret), then binary frames of 16-bit little-endian mono PCM, then `stop`. The server answers `ready`, then events. | Done v1.2 |
| BFR-STR-03 | Server-side voice-activity detection on 20 ms frames: an adaptive noise floor, speech start after sustained energy above it, end after 700 ms of silence, 300 ms of pre-roll kept, segments shorter than 300 ms dropped as clicks, and a forced cut at 15 s. | Done v1.2 |
| BFR-STR-04 | Events: `speech_start`; `partial` (re-transcription of the growing segment at most every 1.5 s, labelled non-actionable and never interpreted); `final` (transcript, utterance number, timings); and, when requested, `interpretation` through the same idempotent path as `/voice/interpret` with key `<sessionId>-u<n>`. | Done v1.2 |
| BFR-STR-05 | Limits: binary frames ≤ 64 KB, sessions ≤ 10 min, 30 s idle timeout, one transcription in flight per stream (partials are skipped rather than queued), at most two streams per clinician. Violations close the stream with a JSON `error` event and a close code. | Done v1.2 |
| BFR-STR-06 | Metrics: active streams, utterances finalised, segments dropped as noise, partials skipped as busy. | Done v1.2 |

v1.2 verification: unit tests drive the VAD with synthetic quiet-room, 15 dB-noise, click and 32-second signals; session tests cover ordering, busy retries, partial staleness, bad starts and idle timeout; an HTTP test streams over a real WebSocket. A manual run streamed two Piper Hindi utterances at real-time pace through whisper.cpp: two segments, one non-actionable partial, a Bed 3 FHR 140 proposal with confusable-number hints, then the spoken due list, each final about 1.3 s after speech ended. `cmd/stream-client` is the reference client.

### 12.4 Marathi, Bengali and Tamil — BFR-NXT-04 (v1.3)

| ID | Requirement | Status |
|---|---|---|
| BFR-LNG-01 | Locales `mr-IN`, `bn-IN` and `ta-IN` are accepted by every endpoint that takes a language once enabled; read-backs and answers are spoken in Hindi (Marathi, Bengali) or English (Tamil), the languages with templates. | Done v1.3 (gated off, see BFR-LNG-05) |
| BFR-LNG-02 | Number words 0–999 come from Unicode CLDR spell-out rules (vendored, evaluated by a small RBNF evaluator checked against the hand-written Hindi lexicon), plus written variants (joined, split hundreds, Bengali শ/শো, Tamil -த்தி); native digits read as digits. All 1,000 numbers round-trip in each language. | Done v1.3 |
| BFR-LNG-03 | Each language has a closed vocabulary mapped onto the grammar's canonical tokens: bed, fields, units, confirm, cancel, due, status, handover, doctor informed, undo, speculative words, fillers and case endings. Every other native word becomes an inert placeholder, so the Hindi lexicon can never reinterpret it (Marathi "सौ" is an honorific). Keywords are spelling-corrected within one edit, never near a number word; keyword phrases may span commas, number phrases may not. "Okay"-only words (ঠিক আছে, சரி) do not confirm. Vocabulary needs review by native-speaking nurses. | Done v1.3 |
| BFR-LNG-04 | The utterance classifier, trained on Hindi and English, is not consulted for these locales. | Done v1.3 |
| BFR-LNG-05 | A language is enabled only when `make eval-languages` records zero critical outcomes across two synthetic voices (MMS-TTS neural, eSpeak NG formant) and four conditions and at least 50% exact; a test refuses an enabled language without a recorded pass. **Result: all three fail and stay disabled** — 0 critical in 672 runs, but 10–13% exact; 587 of 596 misses had a word the recogniser misspelt or hallucinated, so the bottleneck is recognition, not the front-end. | Done v1.3 (gate closed) |
| BFR-LNG-06 | Put an Indic-tuned recogniser (for example AI4Bharat IndicConformer or a Whisper model fine-tuned on Marathi, Bengali or Tamil) behind the failover chain for these locales and re-run the same gate. | Next |

### 12.5 Human-recording evaluation — BFR-NXT-05 (v1.4)

| ID | Requirement | Status |
|---|---|---|
| BFR-HRE-01 | A recording manifest (`evaldata/recordings/manifest.json`): clip file, SHA-256, language, scripted case, pseudonymous speaker (`spk-…`), consent record ID, scope (must include `evaluation`) and date, and room, noise and device. Unknown fields are refused, so no free-text field can carry a patient identifier; audio is never committed. | Done v1.4 |
| BFR-HRE-02 | A frozen held-out set: `human-eval freeze` writes a lock pinning the manifest hash; evaluation refuses a changed set until it is re-frozen with a reason, which the lock keeps. `make train` refuses any training example equal to a transcript the recogniser heard from a human clip (scripted command phrases are shared with the grammar by design; copying evaluation transcripts into the corpus is the leak). | Done v1.4 |
| BFR-HRE-03 | `human-eval run` (`make eval-human`) transcribes every clip, scores it with the same safety outcomes and writes `docs/HUMAN_EVAL.md` and `.json`, reporting synthetic fixture clips apart from human ones. | Done v1.4 |
| BFR-HRE-04 | `docs/RECORDING_PROTOCOL.md` covers consent wording, retention, withdrawal, rooms and devices, de-identification and freezing; `human-eval prompts -locale …` generates the reading sheet from the scripted cases. No human clips have been collected yet: that is fieldwork, not code. | Done v1.4 (collection pending) |

### 12.6 Containers and CI — BFR-NXT-06 (v1.5)

| ID | Requirement | Status |
|---|---|---|
| BFR-OPS-01 | A multi-stage API image: a static binary (pure-Go SQLite, no cgo) on a distroless base, running as non-root with a health check. | Done v1.5 |
| BFR-OPS-02 | Images for whisper.cpp (built from source) and the Piper HTTP server; models are fetched into a named volume by a one-shot init service and checked against SHA-256. | Done v1.5 |
| BFR-OPS-03 | `compose.yaml` starts the model fetcher, whisper, Piper and the API in dependency order with health checks; the API reads its engine URLs from the environment. | Done v1.5 |
| BFR-OPS-04 | A CI workflow runs gofmt and vet, race tests, the OpenAPI drift test and validator, `make train` reproducibility (`git diff --exit-code`), govulncheck, and image builds, and starts the API image until its health check passes. | Done v1.5 |
| BFR-OPS-05 | The binary has a `--healthcheck` mode, because distroless images have no shell or curl. | Done v1.5 |
| BFR-OPS-06 | Dependencies carry no known reachable vulnerability. govulncheck found GO-2026-5970 (an infinite loop in golang.org/x/text normalisation, reachable from transcripts through the classifier's feature extraction); x/text moved to v0.41.0 and x/sys to v0.44.0, the Go directive to 1.25, and the retrained model stayed byte-identical. | Done v1.5 |

v1.5 verification: `docker compose config` parses (the token guard refuses an empty `PEHLI_API_TOKEN`), actionlint passes on the workflow, `fetch.sh` passes `sh -n` and its pinned hashes match the models in use, and the Piper `http` extra exists in the pinned release. The images were not built locally because the Docker daemon was not running; CI builds all three.

### 12.7 Soak test — BFR-NXT-07 (v1.6)

| ID | Requirement | Status |
|---|---|---|
| BFR-SOAK-01 | `cmd/soak` runs the real handler and SQLite store for a set duration (one hour by default) with scripted command flows: interpret → arm → confirm, cancellations, revisions, queries, retries with the same idempotency key, and clients that abandon requests mid-flight. | Done v1.6 |
| BFR-SOAK-02 | Engine faults are injected behind the real failover chain: errors, timeouts and slow replies. | Done v1.6 |
| BFR-SOAK-03 | Checks: every committed observation matches exactly one confirmed proposal (no duplicate writes); engine calls are bounded by requests × engines (no runaway retries); open breakers stop calls; heap after GC and goroutine counts reach a plateau; no 500 responses. | Done v1.6 |
| BFR-SOAK-04 | A report (`docs/SOAK.md`) records duration, request mix, latencies and the result of each check. | Done v1.6 |

v1.6 result (docs/SOAK.md): one hour, 39,817 requests at about 11 per second, 7,122 confirmed proposals, all six checks passed. There were no server errors; no duplicate or lost writes despite 2,700 abandoned requests retried under the same key; 4,036 engine calls for 3,839 utterances; 48 calls reached the failed engine across 13 outages; live heap went from 6.0 MB to 7.1 MB; goroutines returned to baseline.

Two harness lessons: (1) one GC leaves pooled JSON buffers in sync.Pool's victim cache, so leak checks collect twice; (2) a flow interrupted by the end of the run must still finish, as a real client retries until it knows the outcome.

**Finding:** latency grows with history. The ward is one JSON snapshot decoded and re-encoded by every request, and it reached 16.3 MB: 54% terminal proposals, 27% observations, 19% audit rows. Interpret p95 rose from 0.4 s to 2.8 s over the hour. The hour held about seven shifts of data, so a real shift is unaffected, but a long-running ward would be. That is the next storage change (BFR-NXT-08).

## 13. Version 2: no language barrier, accessibility and wider use cases

The research in [RESEARCH.md](RESEARCH.md) drove this section. In Bengaluru, 48% of patients believed language had cost them a correct diagnosis, 76% lack health information in their own language, and 88% rely on informal interpreters. Phone screen readers are close to unusable in most Indian languages. Postpartum haemorrhage is detected late, and only 41.8% of newborns are breastfed within an hour. Version 2.0 addresses all of these, and the later 2.x versions extend them.

### 13.1 Every major Indian language (BFR-LNG-07–14)

| ID | Requirement | Status |
|---|---|---|
| BFR-LNG-07 | Thirteen locales: Hindi, English, Bengali, Marathi, Telugu, Tamil, Gujarati, Urdu, Kannada, Odia, Malayalam, Punjabi and Assamese (the twelve most spoken Indian languages in Census 2011, plus English). | Done v2.0 |
| BFR-LNG-08 | Grammar front-ends for Telugu, Gujarati, Kannada, Malayalam, Punjabi, Odia and Urdu, built like v1.3's: CLDR numbers 0–999 with written variants (for example the split Malayalam hundreds), a closed vocabulary, keyword correction that never touches numbers, and Arabic-script punctuation for Urdu. Assamese has no CLDR rules, so it reads native and Latin digits only. A collision check refuses any word that maps to two meanings (it caught Punjabi ਬਾਈ, both "by" and 22). All 1,000 numbers round-trip in every language. | Done v2.0 |
| BFR-LNG-09 | Every user-facing sentence lives in `internal/i18n`, as one embedded JSON catalogue per language that reviewers can edit without Go: read-backs, spoken answers, alerts, handover, narration, counselling. Tests require every key in every language, with the same fmt verbs as English (arguments may be reordered but not dropped). Digit words come from CLDR. Hindi and English output is byte-for-byte unchanged by the refactor. Non-English catalogues are marked unreviewed until a native-speaking clinician signs them off. | Done v2.0 |
| BFR-LNG-10 | Language identification (`language: "auto"`): the script decides outright; a letter rule separates Assamese (ৰ, ৱ) from Bengali; and a pure-Go model trained locally in about a second separates Hindi, Marathi and English (including romanised Hindi). The model learned from the catalogues, vocabularies, CLDR numbers and function words. On held-out clinical prose it commits on 83% of sentences and is right on 82% of those. Uncertain guesses keep the nurse's language. For audio, Whisper's own detection is preferred. Detection only ever selects an enabled language. | Done v2.0 |
| BFR-LNG-11 | Speech output in every language: eSpeak NG voices for all twelve Indian languages, Piper for Hindi and English, and the Indic Parler-TTS server when configured. Read-backs, answers, alerts and narration are spoken in the requested language even where its commands are not yet interpreted. | Done v2.0 |
| BFR-LNG-12 | A preferred language per encounter (the mother's), used for counselling, the interpreter phrasebook and the family explanation in referrals. | Done v2.0 |
| BFR-LNG-13 | The v1.3 release gate runs unchanged for every front-end language (`make eval-languages`); none is enabled before it passes. | Done v2.0 (gate closed for all) |
| BFR-LNG-14 | `GET /api/v1/languages` reports, for each locale, whether commands are interpreted, the grammar kind, the number source, the catalogue's review status, the read-back language, and which recognisers and voices cover it. | Done v2.0 |

### 13.2 Indic speech and translation engines (BFR-IND)

| ID | Requirement | Status |
|---|---|---|
| BFR-IND-01 | `tools/indic-asr`: AI4Bharat IndicConformer-600M (MIT, all 22 scheduled languages, ONNX on CPU) behind the OpenAI transcription API. It joins the chain as `indic` (`PEHLI_INDIC_ASR_URL`) ahead of Whisper for Indian languages. | Done v2.0 (needs a Hugging Face token; not run here) |
| BFR-IND-02 | `tools/indic-tts`: AI4Bharat Indic Parler-TTS (Apache-2.0) behind the Piper protocol, with voices named by locale (`PEHLI_INDIC_TTS_URL`). | Done v2.0 (needs a token; not run here) |
| BFR-IND-03 | `tools/indic-mt`: AI4Bharat IndicTrans2 distilled models (MIT), English to and from every language with Indic-to-Indic pivoting (`PEHLI_TRANSLATE_URL`). | Done v2.0 (needs a token; not run here) |
| BFR-IND-04 | Speaking rate is passed to engines that support it (Piper `length_scale`, eSpeak `-s`). | Done v2.0 |

### 13.3 Dictation (BFR-DIC)

| ID | Requirement | Status |
|---|---|---|
| BFR-DIC-01 | Free-text notes per encounter (`POST/GET /encounters/{id}/notes`), with kind (progress, handover, counselling, referral, other), language, source and device. Notes never become observations. Audit rows record that a note exists, never its text. | Done v2.0 |
| BFR-DIC-02 | `POST /voice/dictate` turns audio into a formatted draft without saving it. The stream's `mode: "dictation"` emits `dictation` events and never interprets. | Done v2.0 |
| BFR-DIC-03 | Spoken punctuation and edits: full stop, comma, question mark, new line, new paragraph and "scratch that", in English and Hindi as recognisers write them. "Period" is deliberately not a command, because it is a clinical word. | Done v2.0 |
| BFR-DIC-04 | Translation of notes for another reader, made outside the write transaction and replayed, not repeated, on a retry. Each translation is labelled machine-made and flagged when its numbers differ from the original. | Done v2.0 |

### 13.4 Accessibility for blind and low-vision users (BFR-ACC)

| ID | Requirement | Status |
|---|---|---|
| BFR-ACC-01 | Narration of the ward, a bed, the due list, alerts or handover as short spoken chunks in any language. The server holds the reading position (`POST /narration`, `/narration/{id}/next`, `previous`, `repeat`, `first`, `last`). Sessions belong to one clinician and lapse after 30 minutes. | Done v2.0 |
| BFR-ACC-02 | `/voice/speak` speaks a narration chunk at 0.6–1.6× rate. The server only ever speaks its own text, so read-backs cannot be spoofed through it. | Done v2.0 |
| BFR-ACC-03 | Voice navigation in all thirteen languages: next, previous, repeat, slower, faster, read alerts, read ward. | Done v2.0 |
| BFR-ACC-04 | Charts described in words: the range of each vital sign over the last four hours, and cervical progression ("Cervix from 4 to 6 cm over 5 h 10 min"). | Done v2.0 |
| BFR-ACC-05 | Earcons (`GET /earcons/{name}`): generated tones for confirmed, cancelled, alert, error and listening. | Done v2.0 |

### 13.5 Postpartum and newborn care (BFR-PPC)

| ID | Requirement | Status |
|---|---|---|
| BFR-PPC-01 | After birth the mother keeps her bed and chart until the chart is closed or she is transferred, the WHO fourth stage. New fields: blood loss (ml), uterine tone (firm or soft), APGAR at 1 and 5 minutes, birth weight (g), breastfeeding started, skin-to-skin started, and oxytocin dose (IU). | Done v2.0 |
| BFR-PPC-02 | A postpartum schedule (a demonstration profile, replaceable by facility protocol): pulse, BP, blood loss and uterine tone every 15 minutes for two hours. | Done v2.0 |
| BFR-PPC-03 | The WHO 2023 / E-MOTIVE trigger: blood loss of 500 ml or more, or 300 ml or more with pulse ≥ 100 or systolic < 100, raises an alert to start the first-response bundle. A soft uterus raises a massage-and-review alert. Both announcements state the action. | Done v2.0 |
| BFR-PPC-04 | Voice grammar for these fields in English, Hindi and all eleven front-end languages ("blood loss 350 ml and pulse 104", "बच्चेदानी नरम", "APGAR 8 and 9", "weight 2.8 kg"). An oxytocin dose is never assumed. | Done v2.0 |
| BFR-PPC-05 | A breastfeeding reminder falls due one hour after birth until breastfeeding is charted. | Done v2.0 |

### 13.6 Talking with mothers and families (BFR-PAT, BFR-INT, BFR-REF)

| ID | Requirement | Status |
|---|---|---|
| BFR-PAT-01 | Counselling scripts in all thirteen languages: danger signs after birth, newborn danger signs, breastfeeding, comfort in labour, a family update, and keeping the newborn warm (`GET /counselling`). `POST /encounters/{id}/counselling` records the delivery in the audit trail and returns the text in the mother's language. `/voice/speak` speaks it. Scripts are fixed catalogue text, marked unreviewed until signed off. | Done v2.0 |
| BFR-INT-01 | An interpreter phrasebook of ten bedside phrases ("push now", "do you have pain?", "we need to examine you, is that all right?"). The nurse says one, in English or Hindi short form or in any catalogue language's full text. It is matched exactly, never fuzzily, and returned in every language for playback in the mother's (`GET /phrasebook?from=&to=`). | Done v2.0 |
| BFR-INT-02 | The mother's reply, spoken or typed in her language, is classified as yes, no or unclear (`POST /answers`, `POST /voice/answer`). It never writes to the chart. | Done v2.0 |
| BFR-REF-01 | `GET /encounters/{id}/referral`: an English summary for the receiving team (the bed sentence, four-hour trends, the latest value of every field, open alerts with their actions, oxytocin doses, and referral and handover notes), plus a plain explanation for the family in the mother's language. It addresses the third of the three delays (receiving care). | Done v2.0 |

### 13.7 Version plan

| Version | Theme | Requirements |
|---|---|---|
| 2.0.0 | No language barrier, accessibility, postpartum care, communication | BFR-LNG-07–14, BFR-IND-01–04, BFR-DIC-01–04, BFR-ACC-01–05, BFR-PPC-01–05, BFR-PAT-01, BFR-INT-01–02, BFR-REF-01 |

### 13.8 Next iteration

| ID | Requirement | Why |
|---|---|---|
| BFR-NXT-08 | Split the ward snapshot into indexed tables (terminal proposals, observations, audit) so request cost stops growing with history. | The one-hour soak saw interpret p95 rise from 0.4 s to 2.8 s as the snapshot reached 16.3 MB, 54% of it terminal proposals. **Partial v2.2:** finished proposals are archived (15.3); observations and audit rows remain. |
| BFR-NXT-09 | Prune idempotency receipts after a retention period. | The receipts table grows without bound. **Done v2.2** (15.3). |
| BFR-NXT-10 | Run the AI4Bharat servers (once a Hugging Face token is available) and re-run the language gate with IndicConformer; enable each language that passes. | Whisper is the bottleneck for Indian languages (v1.3). |
| BFR-NXT-11 | Native-speaker clinical review of all twelve non-English catalogues, the vocabularies and the counselling scripts, recorded per catalogue. | Machine-authored wording is unreviewed. |
| BFR-NXT-12 | Collect the consented human recordings (docs/RECORDING_PROTOCOL.md) in every language. | Every accuracy number so far is synthetic. |
| BFR-NXT-13 | ABDM integration: FHIR export of the encounter and its observations, linked to an ABHA ID. | Interoperability with India's national health stack. |

BFR-NXT-13 is delivered in version 2.1 (section 14) as far as it can be without NHA registration: FHIR export and ABHA linking are done; the ABDM gateway exchange is designed in [ABDM_INTEGRATION.md](ABDM_INTEGRATION.md).

## 14. Version 2.1: care continuity beyond the labour room

Version 2.0 made the chart speak every language. Version 2.1 follows the mother: the chart looks ahead instead of only reacting, travels with her as a standard record, and keeps watching after she goes home. The browser app that drives all of it lives in `frontend/` (see its README); the backend serves it.

### 14.1 Labour Sentinel (BFR-SEN)

| ID | Requirement | Status |
|---|---|---|
| BFR-SEN-01 | A countdown per bed to each time-based review threshold, starting at 75% of it: cervical lag at the current dilatation (Labour Care Guide lag times) and second-stage duration. Each insight states elapsed time, time left, the threshold, its basis and its published source, in all thirteen languages. It reads the chart and writes nothing. | Done v2.1 |
| BFR-SEN-02 | Second-stage review alert `SECOND_STAGE_LONG` (rule RULE-013): 3 h for a first birth, 2 h otherwise (WHO 2018 intrapartum care guideline). The Labour Care Guide chart has no second-stage time alert, so this is a separately configured, cited policy (CLN-011). Unknown parity takes the shorter threshold. The alert's source is the stage event; after birth it becomes "no longer current", never "invalidated" (which is reserved for corrected data). | Done v2.1 |
| BFR-SEN-03 | A referral packet (referral summary plus FHIR record) is marked ready at once for stalled progress or a postpartum-haemorrhage trigger, and for any other review alert left unresolved for 15 minutes. It is phrased as readiness for the doctor's decision, never as a recommendation to refer (CLN-013). | Done v2.1 |
| BFR-SEN-04 | `GET /insights` (soonest threshold first) and `insights` on every bed of `GET /ward`. Countdown start (75%) and the 15-minute packet rule are product configuration and are disclosed in `GET /config`. | Done v2.1 |

### 14.2 Interoperability: FHIR and ABDM (BFR-FHR, BFR-ABD)

| ID | Requirement | Status |
|---|---|---|
| BFR-FHR-01 | `GET /encounters/{id}/fhir` returns an HL7 FHIR R4 document Bundle (`application/fhir+json`): Composition (LOINC 15508-5), mother, Encounter, facility, current observations, oxytocin as MedicationAdministration and review alerts as Flags. Every reference resolves inside the bundle; resource IDs are stable across exports. | Done v2.1 |
| BFR-FHR-02 | Codes were checked against the LOINC database: FHR 55283-6, cervical dilation 115641-3, measured blood loss 81661-1, Apgar 9272-6/9274-2, birth weight 8339-4, amniotic fluid appearance 1887-9, parity 11977-6, delivery time 93857-1, and the FHIR vital-signs codes for pulse, BP (85354-9 with 8480-6/8462-4) and temperature. Fields without a LOINC term use the product's own code system, never an invented LOINC code. Amended readings export as `amended`; voided ones are not exported. | Done v2.1 |
| BFR-FHR-03 | Mother and newborn are linked as the HL7 Longitudinal Maternal & Infant Health IG expects: the newborn is a Patient with birth date and time, a RelatedPerson (v3-RoleCode NMTH) names the mother, and the mother's `Patient.link` points to it. Newborn observations (Apgar, birth weight, skin-to-skin) have the newborn as subject. | Done v2.1 |
| BFR-ABD-01 | `POST /encounters/{id}/abha` links the mother's ABHA number (14 digits) and/or ABHA address (`name@abdm`, `@sbx` in the sandbox), or removes the link with a reason. The link is `self-declared` until gateway verification exists. Audit rows keep only the last four digits. The FHIR export carries it with the ABDM identifier system `https://healthid.ndhm.gov.in`. | Done v2.1 |
| BFR-ABD-02 | ABDM HIE-CM exchange (milestones M1 to M3: ABHA verification, care-context linking, consent-based health-information push). | Designed, not built: needs facility registration with the National Health Authority ([ABDM_INTEGRATION.md](ABDM_INTEGRATION.md)) |

### 14.3 Postpartum follow-up after discharge (BFR-FUP)

| ID | Requirement | Status |
|---|---|---|
| BFR-FUP-01 | `POST /encounters/{id}/followup` enrols a mother after a recorded birth, with her consent, an Indian mobile number and optionally her ASHA. Check-ins at 24 h, 48 h, day 7 and week 6 after discharge (WHO 2022 postnatal contacts). | Done v2.1 |
| BFR-FUP-02 | Each check-in asks four yes/no danger-sign questions in the mother's language (heavy bleeding; fever, severe headache, blurred vision, fits or breathlessness; baby not feeding; baby fever, cold, fast breathing or fits), with the wording of the existing danger-sign counselling. A "yes" immediately tells her to come in or call the configured emergency number and raises an urgent ASHA task; an all-clear ends with reassurance. Unclear replies are asked once more; silence brings one reminder at 6 h and a routine ASHA home-visit task at 12 h. Replies never write to the clinical chart. | Done v2.1 |
| BFR-FUP-03 | Channels behind one interface: the in-app simulator (default) and the WhatsApp Business Cloud API v27 (template opening for the business-initiated message, then interactive reply buttons; signed webhooks `GET/POST /webhooks/whatsapp` for replies and delivery receipts). Spoken replies: `POST /followups/{id}/replies/audio`. A voice-call (IVR) channel can implement the same interface. | Done v2.1 (WhatsApp tested against the documented contract; live use needs a Meta business account) |
| BFR-FUP-04 | Transactional outbox: messages are queued inside the ward transaction and sent by the background worker with a 2-minute lease, at most three attempts with back-off, one message in flight per mother so the order is kept, and a redelivered webhook is a no-op. A message that cannot be delivered ends the check-in and asks the ASHA to visit. | Done v2.1 |
| BFR-FUP-05 | ASHA tasks (`GET /followups`, `POST /community-tasks/{id}/events`): acknowledge, visited, referred, close (with a note), with optimistic versioning. Audit rows never hold phone numbers or reply text. | Done v2.1 |

### 14.4 Web app (BFR-WEB)

| ID | Requirement | Status |
|---|---|---|
| BFR-WEB-01 | `PEHLI_WEB_DIR` serves the built web app at `/`: client routes fall back to `index.html`, fingerprinted assets are cached for a year, HTML carries a strict Content-Security-Policy, and unknown `/api/` paths still answer JSON. | Done v2.1 |
| BFR-WEB-02 | Requests from the served app's own origin are not cross-origin and need no `PEHLI_ORIGIN`; any other browser origin is still refused, and the loopback-host and bearer-token checks are unchanged. | Done v2.1 |

### 14.5 Every language for commands (BFR-LNG-15, BFR-LNG-16)

| ID | Requirement | Status |
|---|---|---|
| BFR-LNG-15 | Commands are interpreted in all thirteen languages. Typed text in the eleven front-end languages is exact on all 28 scripted cases each, with no critical outcome (`internal/evaluation/typed_languages_test.go`); the release gate measures something else, the recogniser on audio. Language `auto` keeps every detected language with a grammar (Tamil script is Tamil, not silently Hindi) and falls back to the caller's `fallbackLanguage`. Evidence quotes the nurse's own words, so front-end proposals pass the evidence check. `GET /languages` serves each language's tested example commands. | Done v2.1 |
| BFR-LNG-16 | Spoken commands in a language that has not passed the recorded-speech gate (BFR-LNG-05) carry the `UNVALIDATED_LANGUAGE` ambiguity: every value is read back digit by digit with "verify every value" and must be confirmed. The gate report recorded zero critical outcomes for Marathi, Bengali and Tamil; they failed on exact rate (10–13% against 50%), almost entirely from recogniser misspellings. `spokenValidated` on `GET /languages` says which languages passed. | Done v2.1 |
| BFR-LNG-17 | Dictation apps. Text that a dictation app such as Wispr Flow types into the command box is read like a command: digits ("140", "140/90", "37.5", native-script digits, "4ের"), punctuation (danda, the Urdu full stop "۔", the Urdu decimal "٫"), Hinglish, and full sentences ("Bed No. 3: the FHR is 140 bpm", "बेड 3 की धड़कन 140 है", "Beds 1 and 4, FHR 138 and 144", "6 cm dilated", "each lasting 40 seconds", "Yes, that's correct"). The rules (`internal/speech/dictation.go`) only drop words that carry no value or spell a bed one way; they never change a number, and wording that still does not state a value plainly is asked again. Source kind `dictation` (provider `wispr-flow`) is read back as `CONFIDENCE_UNKNOWN` whatever confidence the client claims, with the confusable alternatives. Every scripted case is exact in 30 written forms (15 languages, Latin and native digits, Hinglish; `internal/evaluation/flow_test.go`). The web app's Flow mode sends what Flow typed once it stops typing, keeps the box focused for the dictated "haan", and never sends after a hand edit. Wispr's MCP server is not used: it reads meetings, not dictation, and is closed to HIPAA-covered accounts. | Done v2.1 |
| BFR-LNG-18 | Nepali and Sindhi, the two scheduled languages in Wispr Flow's language list that the product lacked (Census 2011: 29,26,168 and 27,72,264 speakers). Nepali reads CLDR number words; its "छ" is both six and "is", and is read as "is" only at the end of a clause after something that cannot take a number ("१४० छ" is 140, "बेड छ" is bed 6, "एक सय छ" is 106). Sindhi has no CLDR rules and reads digits, in either Arabic-Indic block; it is right-to-left. Both have full catalogues (machine-authored, unreviewed), 28/28 typed and 29/29 dictated cases exact, Indic Parler-TTS and eSpeak NG voices, and Whisper and IndicConformer recognition. Language `auto`: Sindhi and Urdu are told apart by letters only one of them writes; a model guess between languages that share a script never overrides the nurse's own language when it reads the text as a command (`internal/evaluation/autodetect_test.go`). Without that rule the model alone moved 17 of 51 Bengali commands to Assamese. | Done v2.1 |

Data sources checked for v2.1 (all public, none of it patient data; demo patients stay synthetic): NFHS-6 2023-24 (MoHFW press release, 29 May 2026: institutional births 90.6%, newborn postnatal check within two days 85.3%, breastfed within an hour 50.1%); Census of India 2011 first-language speakers for the fifteen languages (C-16 language abstract); UN IGME *Standing Up for Stillbirth* (2024: 46% of stillbirths are intrapartum); Chaturvedi et al., BMJ Open 2015 (partograph in 6% of 1,466 records, Madhya Pradesh); Sanghvi et al., Global Health: Science and Practice 2019 (electronic partogram, 56% lower likelihood of suboptimal fetal outcomes, Kenya); WHO Labour Care Guide and 2018/2022 guidelines; LOINC via the NLM Clinical Tables service.

### 14.6 Version plan

| Version | Theme | Requirements |
|---|---|---|
| 2.1.0 | Care continuity: Labour Sentinel, FHIR/ABHA, postpartum follow-up, web app | BFR-SEN-01–04, BFR-FHR-01–03, BFR-ABD-01, BFR-FUP-01–05, BFR-WEB-01–02 |

New catalogue keys (alert, sentinel and follow-up wording) exist in all thirteen languages and pass the key and format-verb test. They are machine-authored: Hindi, the one natively reviewed catalogue, lists them under `pendingReview` until a clinician signs them off (BFR-NXT-11). Adding them changed the language identifier's held-out set (541 to 566 sentences); the retrained model commits on 86% of sentences (was 83%) at 82.2% accuracy (was 82.4%).

## 15. Version 2.2: finishing the open parts

This version was a review of the whole project after the web app and care-continuity work (v2.1) landed: building and testing everything, then finishing what was left open.

### 15.1 Follow-up replies (BFR-FUP-06, BFR-FUP-07)

| ID | Requirement | Status |
|---|---|---|
| BFR-FUP-06 | WhatsApp voice notes are downloaded from the Cloud API (the media ID resolves to an https URL; both calls use the access token; at most 2 MB) and transcribed in the mother's language before the write transaction. A redelivered note is not transcribed twice. A spoken "yes" is accepted, because it escalates. A spoken "no", or anything unclear, is asked again with buttons, because a misheard "no" would hide a danger sign. Images and other attachments are still recorded as unclear. | Done v2.2 |
| BFR-FUP-07 | Replies in sentences are classified: a reply that opens with a yes or no word and contains no word of the opposite answer is that answer ("हाँ, बहुत खून आ रहा है" is yes, "नहीं, सब ठीक है" is no). Mixed replies and "पता नहीं" stay unclear. Before this, every reply longer than a bare yes or no was unclear. | Done v2.2 |

### 15.2 Web app accessibility (BFR-WEB-03)

| ID | Requirement | Status |
|---|---|---|
| BFR-WEB-03 | The product site honours reduced motion everywhere. MotionConfig's `reducedMotion="user"` stops movement but still fades, so the "How it works" phone cross-fade now swaps instantly for readers who ask for reduced motion. The end-to-end WCAG 2.1 AA check had caught text measured mid-fade. The static contrast of every pair was already AA (6.2:1 to 13.2:1). | Done v2.2 |

### 15.3 Storage growth (BFR-NXT-08 part, BFR-NXT-09)

| ID | Requirement | Status |
|---|---|---|
| BFR-STO-01 | Schema v4 gives idempotency receipts a creation time (existing rows count from the migration, so none is pruned early). The sweeper prunes receipts older than `PEHLI_RECEIPT_RETENTION_DAYS` (default 30; 0 keeps them) at most hourly. Retention must exceed the longest offline period, because a replayed event whose receipt is gone would write again. | Done v2.2 |
| BFR-STO-02 | Finished proposals (confirmed, cancelled, expired) whose reply window closed more than six hours ago move from the ward snapshot to `proposals_archive` in one transaction. Recent ones stay for "undo the last entry". Pilot metrics count archived proposals through running totals, so their numbers are unchanged. | Done v2.2 |
| BFR-STO-03 | Measured over two 10-minute soaks, archiving after 2 minutes versus not at all: 18% more requests served, the final snapshot 4.4 MB instead of 6.5 MB, and final interpret p95 527 ms instead of 829 ms. All six soak checks pass in both. Latency still rises, because observations and audit rows remain in the snapshot; moving audit rows to an indexed table is next. | Measured v2.2 |

## 16. Versions 2.3–2.7: finishing the care-continuity features

A review against five proposed extensions (ABDM and UHI, voice follow-up, the maternal-and-infant FHIR guide, a native app, a proactive partograph agent) found three partly built and two not started. This section finishes them, one version each, with tests at every step. Computer-vision blood-loss estimation was out of scope.

### 16.1 The Sentinel works unattended (BFR-SEN-05, BFR-SEN-06)

| ID | Requirement | Status |
|---|---|---|
| BFR-SEN-05 | The background sweeper (every `PEHLI_SWEEP_SECONDS`, default 5) re-evaluates every chart against the clock. Time-based findings (cervical lag, a long second stage, overdue postpartum checks) need no new reading to appear; before this they were detected only when someone next opened the ward, so on an unattended screen an alert was late, and so was its detection time. Metric `pehli_sentinel_alerts_raised_total`. | Done v2.3 |
| BFR-SEN-06 | Opt-in system notifications. While the ward tab is hidden (a reviewer's dashboard in the background), a new review alert or a prepared referral packet is also raised as an operating-system notification in the user's language, once, persistent until dismissed; tapping it brings the ward back. What is on screen when the app opens is not re-announced. The browser asks permission; nothing is sent off the device. | Done v2.3 |

The agent prepares; it does not recommend. A stalled labour gets the referral packet (summary in English and the family's language, plus the FHIR record) assembled at once, but the decision to refer stays with the doctor (CLN-013). "Drafting a referral recommendation" was deliberately not built.

### 16.2 The ASHA is told (BFR-FUP-08)

| ID | Requirement | Status |
|---|---|---|
| BFR-FUP-08 | When a community task is raised and the ASHA's mobile is on record, she is messaged in her language (her own, or the mother's): urgent for a danger sign, naming the signs and the mother's number; a home visit otherwise. It is a business-initiated template (`PEHLI_WHATSAPP_ASHA_URGENT_TEMPLATE`, `_ASHA_ROUTINE_TEMPLATE`) with one "I am going" button. Her tap, in the signed webhook, acknowledges the task in her name; only her number can, and a repeat is a no-op. The mother and the ASHA are separate conversations in the outbox, so neither blocks the other, and a message that cannot reach the ASHA leaves the mother's check-in untouched: the task stays open and shows "message failed: call her". One message per task. The web app's task card shows the message and its delivery state. | Done v2.3 |

### 16.3 Voice-call follow-up (BFR-FUP-09)

| ID | Requirement | Status |
|---|---|---|
| BFR-FUP-09 | A mother can be enrolled for calls instead of messages (`contact: call`), for a basic phone or a mother who cannot read. One call per check-in or reminder; once she answers, every question, advice and closing word is spoken on that call, recorded as said in the same transaction, so the outbox never calls twice. She presses 1 for yes, 2 for no; a spoken "yes" counts and a spoken "no" is asked again (as BFR-FUP-06). A question asked again carries a new sequence number, so its answer is not mistaken for a redelivered webhook. Silence is asked again once, then the call ends; unanswered calls are failed and the six-hour reminder calls again; twelve quiet hours hand her to the ASHA, who is messaged. Twilio voices speak ten of the fifteen languages; the other five are synthesized by the server and played from unguessable URLs that expire in 15 minutes. Every Twilio webhook is verified (HMAC-SHA1 over `PEHLI_PUBLIC_URL` plus path and sorted parameters, matching Twilio's own SDK test vectors); a call is never sent as text when calls are switched off. The web app's simulator shows the call with a keypad. | Done v2.4 (tested against Twilio's documented contract; live calls need a Twilio account and an approved Indian caller ID) |

Found while testing v2.4: every process spent 474 ms at start-up (6.0 s under the race detector) expanding 0–999 through the CLDR rules for eleven languages, which made an eSpeak test that re-executes the test binary time out. Front-ends are now built on first use, warmed in the background when the server starts, and all built and checked by `TestEveryFrontEndBuilds` (BFR-OPS-01, Done v2.4).

### 16.4 FHIR profiled for ABDM (BFR-FHR-04)

| ID | Requirement | Status |
|---|---|---|
| BFR-FHR-04 | `GET /encounters/{id}/fhir?profile=abdm` returns the record profiled as an ABDM DischargeSummaryRecord (NRCeS ndhm.in 6.5.0), claiming DocumentBundle, DischargeSummaryRecord, Patient, Organization and Observation profiles only where their published constraints are met ([FHIR_VALIDATION.md](FHIR_VALIDATION.md)). The plain export is unchanged. `PEHLI_HFR_ID` carries the facility's registry ID. `make validate-fhir` runs the official HL7 validator on examples from the demo ward. The web app downloads either form. | Built v2.5; validator run pending (needs approval to run the downloaded validator) |

### 16.5 ABDM exchange as a Health Information Provider (BFR-ABD-03..05)

| ID | Requirement | Status |
|---|---|---|
| BFR-ABD-03 | HIP-initiated linking of an encounter as a care context on the mother's ABHA (link token, then link), from the web app or `POST /encounters/{id}/abdm/link`, with every gateway call made by the sweeper. | Done v2.6 (documented v3 contract; live use needs NHA registration) |
| BFR-ABD-04 | Consent notifications and health-information requests answered on signed callbacks (RS256, gateway key set). A request is honoured only for a consent granted to this facility, within its dates, erase date and key expiry, for the care contexts it names; anything else is answered ERRORED and nothing is pushed. | Done v2.6 |
| BFR-ABD-05 | Fidelius encryption interoperable with ABDM's Java reference: reproduces the Fidelius CLI's published vectors byte for byte. Transfers push the encrypted DischargeSummaryRecord with an MD5 checksum and notify TRANSFERRED or FAILED. | Done v2.6 |
| BFR-ABD-06 | ABHA verification by OTP (M1), patient-initiated discovery, and acting as a Health Information User to fetch the mother's antenatal history (M3). | Not built |

### 16.6 Fixes from the demo run (v2.7)

A test of the demo script found these problems; each is fixed and tested.

| ID | Problem found | Fix | Status |
|---|---|---|---|
| BFR-OPS-02 | The mic said "Voice is not configured" with only a voice (text-to-speech) engine running. | The app checks for a speech-to-text engine; without one the mic uses the browser's recogniser at once (with a one-line disclosure). `make demo` starts Whisper, Piper and the app together. | Done v2.7 |
| BFR-ACC-07 | Read-backs sounded foreign: eSpeak, and an American English voice. | Indian voices first in every language: macOS voices (Rishi, Lekha, Vani, Geeta, Piya, Soumya), then Indian Piper voices (`make voices`: Gujarati, Marathi, Malayalam, Nepali, Urdu and more), eSpeak last; no American voice is used for English. The browser fallback only picks a voice of the same language. A round trip (voice → Whisper) scores 0.85–1.0 for hi, en, ta, kn, ur, bn, mr, te. | Done v2.7; Punjabi, Assamese, Sindhi and Odia still use eSpeak |
| BFR-ACC-08 | "Dhadkan 140" asked "Which bed?" only in writing. | Every question back, chart answer and "not on the chart" is also spoken, in the nurse's language, by the ward's voice (`/voice/speak` prompt). | Done v2.7 |
| BFR-INT-02 | "Please drink some water" was shown but not spoken. | The phrase is spoken in the selected language by the ward's voice. | Done v2.7 |
| BFR-LNG-20 | With English selected, "ha" did not confirm a read-back and was taken as a new command. | While a read-back waits, a bare yes or no in any of the fifteen languages (and romanised forms: ha, haan ji, theek hai, nahin…) confirms or cancels it. | Done v2.7 |
| BFR-LNG-19 | Wispr Flow only worked with the desktop app running; its tips sent the nurse to Flow's own settings. | Flow runs inside the app: hold Option (or Fn) or the mic, speak, let go. The clip goes to the Wispr Flow API (key set in System → Connections, stored on the server only) in the language chosen at the top, with the ward vocabulary as dictionary context; without a key the ward's own recogniser is used and the app says so. | Done v2.7 (the Flow API is invite-only; tested against its documented contract) |
| BFR-FUP-10 | The follow-up conversation looked hard-coded. | A language model (local Gemma 3 through llama.cpp, or any OpenAI-compatible endpoint) reads replies the rules cannot, and answers the mother's questions from the counselling text. It can only move towards caution. | Done v2.7 |
| BFR-LNG-21 | Voice charting only understood fixed phrasings: the bed had to come first, "heart rate 140, bed 3" or an aside ("out") made it ask again, and "Bed 3" alone offered bed buttons. | With the local model running, it reads every charting command in any language, order or mix, with filler and self-corrections, and asks only for what is missing ("Which bed?" with bed buttons, or "Which reading for bed 3?" without), remembering the rest for two minutes so her next words complete it. Every number must be in what she said (after number words become digits), the bed must be occupied, and the result is rewritten into the grammar's own wording and parsed by it, so validation, confusable-number warnings and the read-back and "haan" are unchanged. Without the model, or if it fails, the grammar decides. Live: 21 of 21 test turns in English, Hinglish, Hindi and Tamil, about 4 s each. | Done v2.7 |
| BFR-LNG-22 | Anything that was not a reading ("Meena is on emergency", "good morning") got the fixed reply "That is not on the chart. Start with the bed number." | The model also tells a remark about a mother (a "note": her condition, pain, bleeding, a plan) from anything else, finds her bed from her name, flags what needs a doctor now, and writes a short reply in the nurse's language, which is shown, spoken, and red when urgent ("call the doctor now"). A note is offered with "Save note for Meena (bed 3)", which saves her own words, never the model's, to the chart's Notes (shown on the bed page); nothing is saved without the tap. A reply not in the language's script is dropped. Grammar commands, phrasebook lines and the read-back still come first. Live: English, Hindi, Punjabi and Tamil remarks answered in their own language, about 5 s. | Done v2.8 |
| BFR-LNG-23 | A spoken "Yes, confirm." after a read-back was refused with "This proposal is no longer pending": the armed window was 15 s, too short for press-to-talk (press, answer, press, transcribe), and "Yes, confirm" was not a quick reply, so it waited 4 s for the model. | The window is 30 s after the read-back is heard. A yes or no with filler words ("yes, confirm", "haan save karo", "no, cancel it") is recognised at once; mixed or other words still go to the model. A read-back that has timed out is cleared with a spoken "nothing was saved, say it again", and a spoken yes to an unusual value asks for the bedside recheck tick, never saving without it. | Done v2.8 |
| BFR-FUP-12 | A WhatsApp follow-up was readable only in the mother's language (a Hindi conversation for an English-speaking nurse), and only a voice call could change her language. | The mother's language can be changed on every active follow-up from the chat header. Each message is shown in her language with the nurse's language underneath: messages to her in the catalogue's own wording (never a machine translation), her answers by their recorded meaning (yes or no); free text with no recorded meaning is not guessed. `GET /followups/{id}/translation?language=` | Done v2.8 |
| BFR-UI-09 | The bed page and partograph were cluttered: every card repeated "10:10 · 264 h 30 min ago", alerts listed every action with times, Sentinel cards repeated the English text, and after the follow-up clock moved 11 days a finished labour's partograph drew a grid line and label for each of 265 hours, with "Birth" printed over "Second stage". | Cards show the value only; when each was taken is in a separate "Last recorded" panel beside them. Durations of a day or more read "11 d". Alerts show the value and status, the time on the side. The partograph of a finished labour ends two hours after the birth, time labels are thinned to fit (dates once a step is a day), and stage labels that would overlap go on separate rows. | Done v2.8 |
| BFR-LNG-24 | Some pages kept English in other languages: the ward's spoken alerts (English repeated under each), dates ("27 Nov"), the clinical profile on System (raw rule JSON), and "Labour Care Guide" in six catalogues. | Fixed, and an end-to-end test now opens every app page in Hindi, Tamil, Bengali and Urdu and fails on any English sentence left (names, units, codes and product names aside). | Done v2.8 |
| BFR-FUP-13 | A mother's WhatsApp message outside a check-in was stored silently: nobody answered "can I bathe the baby?" or "my baby's palms are yellow" until staff happened to look. | The local model answers any message between check-ins from a reviewed postnatal guide (WHO 2022, MoHFW HBNC), in her language and script; a danger sign she describes tells her to come in and raises an urgent ASHA task naming it; she can switch language by asking; staff see each message in English. A reply in the wrong script is never sent; without the model she is thanked once with the emergency number. No model is trained: grounding is reviewable and safer. Live: 9 of 9 turns right in Hindi, Hinglish and Tamil (greeting, bathing, cord care, heavy bleeding, an off-topic question, a language switch, yellow palms, low mood), 4 to 10 s each. | Done v2.8 |
| BFR-FUP-14 | WhatsApp worked only through Meta's Cloud API; a new Meta business account was locked (error 131031) and nothing could be sent. | `PEHLI_FOLLOWUP_CHANNEL=twilio-whatsapp` carries the same check-ins, assistant and ASHA alerts through Twilio's WhatsApp sender or its sandbox: webhooks signed with X-Twilio-Signature, applied after the reply so the assistant's time never trips Twilio's 15 s limit, reply buttons sent as "1 = Yes   2 = No" in her language with 1 or 2 (in any Indian digits) read as the button, voice notes downloaded with the account's credentials, and delivery receipts. | Done v2.8 |
| BFR-LNG-25 | The mic answered only fixed questions ("how is bed 3", "whose readings are due") with long template sentences; anything else ("who needs attention?", "Pooja's last BP?", "how many beds are empty?") got "That is not on the chart". | Any spoken or typed question is answered aloud in the nurse's language by the local model from a chart brief built from the same views the screens show: every bed's latest confirmed readings with their age, what is due or overdue, open review alerts, Sentinel countdowns, the latest notes, and the mothers at home with check-ins and ASHA tasks. The bed lines are in her language with names in its script. Every number in an answer must appear in the brief (in any Indian digits); an answer that fails, or a wrong-script answer, is not spoken and the fixed summaries answer instead. "Thinking…" shows while it works. Live: 15 questions in English, Hinglish, Hindi and Tamil answered correctly, "blood sugar" answered "not on the chart", 9 to 14 s. | Done v2.8 |
| BFR-FUP-11 | A call could not change language. | Each call names its language; 9 lists all fifteen. | Done v2.7 |

### 16.6 Version plan

| Version | Theme | Requirements |
|---|---|---|
| 2.3.0 | Sentinel unattended; the ASHA messaged | BFR-SEN-05–06, BFR-FUP-08 |
| 2.4.0 | Voice-call follow-up | BFR-FUP-09 |
| 2.5.0 | FHIR profiled for ABDM | BFR-FHR-04 |
| 2.6.0 | ABDM exchange as HIP | BFR-ABD-03–05 |
| 2.7.0 | Fixes from the demo run | BFR-OPS-02, BFR-ACC-07–08, BFR-INT-02, BFR-LNG-19–20, BFR-FUP-10–11 |
