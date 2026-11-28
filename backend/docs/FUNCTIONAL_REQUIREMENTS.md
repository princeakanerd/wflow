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
