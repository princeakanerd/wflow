# Pehli Saans — Idea 3 acceptance scenarios

Companion to [requirements3.md](requirements3.md), version 1.0, 27 November 2026.

These are requirements-level acceptance examples, not a claim that tests have been implemented or passed. Use synthetic data. Run applicable P0 cases against every advertised input mode and device/browser; repeat language-dependent cases for each language declared supported. P1/P2 scenarios are marked explicitly. Record pass/fail, actual result, device, language, model/configuration version, and evidence.

## 1. Setup, identity, and display

| Scenario | Given / action | Required result | Requirement groups |
|---|---|---|---|
| AC-001 | Fresh installation; microphone not granted | Setup and manual mode work; no claim of listening | USR, AUD, UI |
| AC-002 | Nurse deliberately enables the mic and grants permission | Correct session/user/ward displayed; actual capture indicator appears | USR, AUD |
| AC-003 | Permission is denied or remains unanswered | Clear recovery/cancel/manual choice; no endless spinner or repeated permission requests | AUD, ERR |
| AC-004 | No microphone, busy device, or track ends | Specific recoverable failure; no save success | AUD, ERR |
| AC-005 | Two encounters attempt to occupy one bed | Conflict shown; no overlapping active assignment | PAT |
| AC-006 | Encounter moves from Bed 3 to Bed 5 | Same encounter/history/alerts; assignment history retained | PAT, CMD |
| AC-007 | Bed 3 is reused by a different person while old speech is processing | Old proposal cannot write into the new encounter | PAT, REC |
| AC-008 | User changes during pending confirmation | Pending transaction must be completed/cancelled; old reply context cannot migrate | USR, CMD |
| AC-009 | Observer attempts a clinical mutation | Rejected at the authoritative permission boundary | USR, SEC |
| AC-010 | View at 390 px, high zoom, and tablet width | No clipped essential controls; readable chart/table; large accessible controls | UI, CHT |
| AC-011 | Encounter has no recorded FHR | "Initial observation required"; never a green/fresh default | UI, TIM |
| AC-012 | Chart has only the core subset | Full-LCG/audit-compliance claims absent; unimplemented sections identified | SCP, OBS, EXP |

## 2. Capture, routing, recognition, and interpretation

| Scenario | Given / action | Required result | Requirement groups |
|---|---|---|---|
| AC-013 | "Labour room shuru" after permission is granted | Starts/announces the actual foreground session and computed due summary | AUD, CMD, DEM |
| AC-014 | "Bed teen, dhadkan ek sau chalis, teen contraction das minute mein, chaalis second" | Pending Bed 3 proposal: FHR 140, contractions 3/10 min, duration 40 s; labelled read-back | ASR, NLP, VAL |
| AC-015 | Same intended values as digits, English, Hindi script, and Roman Hindi | Equivalent normalized proposal and source transcript retained | ASR, NLP |
| AC-016 | "Bed 3, os six centimetres" | Cervix 6 cm proposal; no FHR or pulse inferred | ASR, OBS |
| AC-017 | "Bed 3, BP one forty over ninety, temperature thirty-seven point five" | Paired BP 140/90 and 37.5 °C if units resolved; full read-back | ASR, VAL |
| AC-018 | "Bed 3, 140" | Ask which parameter; no value saved | CMD, VAL |
| AC-019 | "Dhadkan 140" with Bed 3 selected visually | Ask which bed; no implicit write to Bed 3 | CMD |
| AC-020 | Bed number refers to an empty/unknown bed | Identify routing problem; no substitute patient | PAT, CMD |
| AC-021 | Mother cries; room chatter; unrelated announcement | No observation or unnecessary repeated spoken error | AUD, CMD |
| AC-022 | "Bed 3 ka FHR agar 104 ho toh?" | A hypothetical/query, not an FHR recording | ASR, NLP, QRY |
| AC-023 | "Bed 3, FHR 104 nahi, 140" | One proposal with 140; negated 104 not committed | ASR, NLP |
| AC-024 | STT offers 104/140 alternatives or no number confidence | Explicit clarification/confirmation; no plausibility-based guess | ASR, VAL |
| AC-025 | Two speakers overlap or numeric audio is clipped | Retry/clarification or manual fallback; no forced final value | AUD, ASR |
| AC-026 | App reads a bed/FHR aloud or plays source audio | TTS/replay cannot become an observation or "haan" | AUD, TTS, COR |
| AC-027 | Browser returns revised partial/final events or repeats its final result | At most one pending interpretation for the spoken turn | ASR, REC |
| AC-028 | Malformed JSON, missing evidence, fabricated number, or prompt-injection transcript | Schema/evidence validation rejects unsafe proposal; bounded fallback | NLP, SEC |
| AC-029 | Provider times out, refuses, rate-limits, or fails authentication | Clear unsaved state and retry/manual route; no duplicate request commit | NLP, MOD, ERR |
| AC-030 | External dictation or typed text is submitted | Same validation/confirmation pipeline; no fictional audio provenance | NLP, AUD |
| AC-031 | Input language changes during pending confirmation | Context preserved or explicitly cancelled; no orphan confirmation | ASR, CMD, TTS |
| AC-032 | A language is selectable but not actually supported on that device | Experimental/unavailable label and tested alternative | ASR, MOD |

## 3. Confirmation, numeric validation, and atomic commits

| Scenario | Given / action | Required result | Requirement groups |
|---|---|---|---|
| AC-033 | Normal multi-field proposal; nurse says "haan" | Exact read-back version saved once; acknowledgement after durable local commit | VAL, REC |
| AC-034 | No response to a normal proposal in default mode | Expires unsaved; no reading or reminder reset | VAL, CMD |
| AC-035 | Unqualified "haan" with no active prompt | No mutation | CMD |
| AC-036 | Bed is reassigned after read-back but before "haan" | Confirmation invalidated; identity must be reviewed again | PAT, CMD, REC |
| AC-037 | Mic is paused or TTS fails during optional auto-save flow | No automatic save; return to explicit confirmation | AUD, VAL |
| AC-038 | Optional auto-save enabled; complete, reliable, low-risk normal proposal | Three-second cancel window starts only once read-back finishes and listening resumes | VAL |
| AC-039 | Optional auto-save enabled; near-boundary, low-confidence, unusual, or multi-bed proposal | Explicit confirmation still required | VAL |
| AC-040 | Two clarification failures on the same field | Field-specific large manual controls plus voice retry | VAL, UI |
| AC-041 | FHR 14, FHR 240, or contractions 8/10 min | Cannot silently repair to 140 or discard; repeat-and-confirm exception path as configured | VAL |
| AC-042 | Cervix 14 cm or negative contraction count | Hard field validation fails; no committed invalid field | VAL |
| AC-043 | Cervix lower than the prior documented value | Recheck/clarification and explicit exception/amendment flow; no upward coercion | VAL, COR |
| AC-044 | BP systolic/diastolic appear transposed or only one was spoken | Clarify; do not swap or invent missing component | VAL, OBS |
| AC-045 | "Two contractions in five minutes" | Preserve the reported interval/clarify; do not automatically chart four per ten | VAL |
| AC-046 | "Bed ek aur chaar, dhadkan 138 aur 144" | Two correctly routed read-backs; one explicitly confirmed atomic transaction | REC |
| AC-047 | Two beds, one value without explicit same-value wording | Mapping clarification; zero implicit broadcast writes | REC |
| AC-048 | Two beds, one invalid/unresolved field or empty bed | No partial commit unless user explicitly splits the transaction | REC |
| AC-049 | Double-click, stream retry, failover, reload replay, or duplicate HTTP response | Same transaction ID produces one committed result | REC, NLP, OFF |
| AC-050 | Same FHR legitimately measured again ten minutes later | Separate observation with new effective time | REC |
| AC-051 | Storage write fails after confirmation | No "saved" announcement; pending/error recovery | REC, OFF |

## 4. Corrections, effective times, and charts

| Scenario | Given / action | Required result | Requirement groups |
|---|---|---|---|
| AC-052 | Pending 140; "Nahi, ek sau chaudah" | Proposal becomes 114; fresh read-back/confirmation | COR |
| AC-053 | Saved 140; explicit correction to 114 | New revision; original/source/audit retained; dependent state recomputed | COR, CHT |
| AC-054 | "Pichhla hatao" after a multi-bed/multi-field entry | Preview exact scope; clarify if needed; confirmed void only | COR |
| AC-055 | Another clinician has made a more recent record | Unqualified undo cannot erase that record | COR, USR |
| AC-056 | Correction changes an abnormal FHR to a verified normal value | Old alert invalidated by correction; historical event retained | COR, ALT |
| AC-057 | Normal FHR follows a genuinely abnormal one | Reassessment recorded; earlier finding/action history remains | COR, ALT |
| AC-058 | "Bed 3, FHR 140, 20 minutes ago" | Observed time backdated; entry time current; read-back includes time | REC |
| AC-059 | Backdated value arrives after a newer reading | Timeline inserts by observation time; latest value remains the actual latest | REC, CHT |
| AC-060 | Spoken 10:52 birth while demo clock is 10:40 | Time clarification/rejection; do not manufacture a future birth | REC, END |
| AC-061 | Relative time crosses midnight or AM/PM is ambiguous | Correct date context or explicit clarification; no impossible elapsed time | REC, TIM |
| AC-062 | Missing measurements for a long period | Visible gap/overdue state, not interpolated normal readings | CHT, TIM |
| AC-063 | Corrected/voided/pending point on chart | Correct distinct display and accessible audit/source details | CHT, COR |
| AC-064 | Same-time conflicting values from different authors | Both retained for review; no average or overwrite | CHT, OFF |
| AC-065 | Labour history exceeds 12 hours | No data loss; chart remains navigable; continuation export when implemented | CHT, EXP |

## 5. Clinical rules and alert lifecycle

Each enabled rule must pass the boundary matrix in section 10 in addition to these workflows.

| Scenario | Given / action | Required result | Requirement groups |
|---|---|---|---|
| AC-066 | FHR 104 is proposed, not confirmed | Unconfirmed warning/verification request; no confirmed point or false safe state | VAL, CLN |
| AC-067 | FHR 104 confirmed and durably saved | Correct bed review flag, audible/visual notification, attributable rule event | CLN, ALT |
| AC-068 | Nurse says "Doctor ko bata diya" for a unique alert | Communication/action logged; clinical resolution not fabricated | CMD, ALT |
| AC-069 | Several beds/conditions have alerts; unqualified action statement | Ask which bed/alert; no blanket acknowledgement | CMD, ALT |
| AC-070 | No acknowledgement/action for configured five-minute demo period | Repeat once per cadence; visible history/delivery status; no render-triggered storm | ALT |
| AC-071 | An alert is acknowledged but reassessment remains due | Repeat policy and follow-up obey configuration; unresolved state visible | ALT, TIM |
| AC-072 | Several new findings occur across beds | Prioritized, nonoverlapping speech; all conditions remain visible | ALT, TTS |
| AC-073 | Alert interrupts a confirmation or handover | Pending context preserved; subsequent "haan" cannot change targets | CMD, ALT, HND |
| AC-074 | Later normal reading but no clinician resolution | Condition can become no longer current; no invented review/resolution | ALT |
| AC-075 | Temporary audio mute or output failure | Persistent visual alert plus channel failure/mute expiry; no successful-audio claim | ALT, TTS |
| AC-076 | "Paani hara" without a meconium grade | Description stored; no inferred grade III threshold result | OBS, CLN |
| AC-077 | 6 cm documented at 05:30, repeated at 08:00 and 10:40 | Lag age 5 h 10 min; repeats do not restart timer; reference review flag | CLN |
| AC-078 | Only a 05:30 cervix observation, nothing current | State last documented finding and missing reassessment; do not assert continuous physiological arrest | CLN, QRY |
| AC-079 | Higher cervix observed after a lag flag | New observed level/time; no inference of intermediate-level timestamps | CLN |
| AC-080 | Backdated correction changes when lag threshold would have crossed | Recompute and label retrospective discovery; never fake an earlier delivered alert | CLN, COR |
| AC-081 | Second stage or transfer/birth confirmed | Appropriate applicability/task changes; historical alerts remain | PAT, CLN, ALT |

## 6. Due tasks, clock, queries, and handover

| Scenario | Given / action | Required result | Requirement groups |
|---|---|---|---|
| AC-082 | Load coherent 10:40 demo fixtures | Bed 1 due; Bed 2 20 min overdue; Bed 4 5 min overdue; Bed 3 not due | DEM, TIM |
| AC-083 | "Kiski dhadkan baaki hai?" | Computed ward list, including correct due/overdue distinctions | QRY, TIM |
| AC-084 | Bed 2 FHR at 09:50, now 10:40 | "50 min since reading" and "20 min overdue" not confused | QRY, DEM |
| AC-085 | Record only Bed 2 BP or an unconfirmed FHR | FHR task remains overdue | TIM |
| AC-086 | Backdated confirmed FHR is already older than its interval | FHR still due/overdue according to observed time | REC, TIM |
| AC-087 | Stage changes while FHR is already overdue | Five-minute-stage policy does not erase pre-existing overdue status | TIM, PAT |
| AC-088 | Refresh/background return after several due boundaries | Recomputed accurate due state; no duplicate reminder queue | TIM, OFF |
| AC-089 | Device clock jumps backward/forward | Visible clock uncertainty; no negative ages or falsely current data | TIM |
| AC-090 | "Bed chaar ka haal?" or "Kab se 6 cm par hai?" | Confirmed snapshot, exact documented duration, freshness and unknowns | QRY |
| AC-091 | Query asks about an unrecorded value or requests treatment | Chart-scope response; no generated fact/treatment and no mutation | QRY, CLN |
| AC-092 | Handover generated with unresolved alerts and unsynced entries | Both included with measurement times/next tasks; versioned snapshot | HND |
| AC-093 | Handover pause/repeat/skip/stop or data changes mid-handover | Controlled output; no duplicated write/acknowledgement; stale snapshot identified | HND, TTS |
| AC-094 | Shift ends and new clinician takes over | Encounters/alerts/due tasks preserved; handover receipt explicit if recorded | USR, HND |
| AC-095 | Birth recorded at valid 10:52; confirmed closure | Correct outcome observations, intrapartum task stop, history retained, postpartum scope explicit | END |
| AC-096 | Transfer, entered-in-error closure, or reopening | Appropriate reason/status/version/audit checks; no data deletion | END, PAT, COR |

## 7. Offline, persistence, recovery, and export

| Scenario | Given / action | Required result | Requirement groups |
|---|---|---|---|
| AC-097 | True network disconnect after app setup | Existing charts/rules/reminders/manual entry remain available locally | OFF |
| AC-098 | Cloud STT unavailable and no installed local recognizer | Honest speech-unavailable state; queued audio or manual mode, not fake instant charting | OFF, MOD |
| AC-099 | Queued old audio processed after reconnect | Original capture time, fresh identity/review/confirmation, no auto-backlog write | OFF, REC |
| AC-100 | Confirmed manual/local entry saved offline, page reloaded | Entry persists with queued sync state | OFF, REC |
| AC-101 | Reconnect with a partially successful outbox sync | Each event acknowledged once; failed events retained/retried | OFF |
| AC-102 | Concurrent edit, server close, or bed reassignment conflicts with local event | Explicit review; no clinical last-write-wins overwrite | OFF, PAT |
| AC-103 | Two browser tabs open | One audible writer or declared read-only secondary; no duplicate saves/alarms | OFF |
| AC-104 | Storage full/corrupt or schema migration fails | Existing data protected; explicit save failure/recovery; fixtures not loaded over it | OFF, ERR |
| AC-105 | Export chart with pending and unsynced records | Confirmed snapshot, explicit omissions/sync state, correct identity/times | EXP |
| AC-106 | Print/save flow blocked or cancelled | Data unchanged; actual failure/cancel state; supported manual action offered | EXP |
| AC-107 | JSON backup restored; duplicate IDs or wrong schema | Validated preview and explicit replace/merge policy; no silent destructive load | EXP |
| AC-108 | Export note begins with spreadsheet formula syntax or contains markup | Safe CSV/rendering without altering the clinical source record | SEC, EXP |
| AC-109 | Audio expired/not retained; clinician opens source | Honest unavailable marker; no broken pretend playback | SEC, COR |
| AC-110 | Demo reset with existing work/pending transaction | Explicit scope confirmation, pending cancellation, backup/recovery policy | DEM, EXP |

## 8. Privacy, provider limits, and measurement

| Scenario | Given / action | Required result | Requirement groups |
|---|---|---|---|
| AC-111 | Inspect browser bundle/network errors/export | No server secret or API key leakage | SEC |
| AC-112 | Unrelated room conversation captured in transient VAD segments | Not retained as all-shift audio or generic analytics content | AUD, SEC |
| AC-113 | Access another ward/encounter through API or export path | Authorization denial where backend security is enabled | SEC, USR |
| AC-114 | Provider cost/rate limit or audio length exceeded | Bounded request and useful fallback; no runaway reconnect/charge loop | MOD, SEC |
| AC-115 | Soak session with repeated speech/TTS, interruptions and reconnects | No runaway listeners, memory growth, lost commits, or duplicate alerts | AUD, NFR |
| AC-116 | Measure a demonstration entry's latency | End-of-speech, final transcript, preview, confirmation, save, and audio times reported distinctly | NFR, MET |
| AC-117 | Audit accuracy against audio | Field/bed/unit agreement, numeric substitutions, missing audio/manual inputs reported separately | MOD, MET |
| AC-118 | Product displays impact/outcome metrics | Explicit denominators and hypotheses; no claim that a timestamp proves bedside care or prototype saved lives | MET |

## 9. P1/P2 coverage scenarios retained for later stages

| Scenario | Scope | Required result |
|---|---|---|
| AC-119 | P1 full LCG fields | All OBS groups and categorical values can be entered, corrected, rendered, queried, and exported with unknown/declined distinctions. |
| AC-120 | P1 additional languages | Marathi/Bengali/Tamil pass routing, critical numbers, read-back, correction, TTS, noise, and fallback cases before their status becomes supported. |
| AC-121 | P1 multiple fetuses | FHR explicitly routed per fetus; no cross-fetus chart overwrite or misleading singleton summary. |
| AC-122 | P1 full-duplex/barge-in | App speech cannot confirm itself; interruption preserves the exact transaction and output state. |
| AC-123 | P1 maternal/supportive/categorical schedules | Profile-specific intervals and event-triggered tasks respect stage, declined, not assessed, and clinician plan states. |
| AC-124 | P1 medication documentation | Dose/concentration/rate/unit source is explicit; no calculated dose or treatment instruction. |
| AC-125 | P1 full chart/continuation export | All sections, long encounters, scripts, initials, stage markers, and omissions remain readable. |
| AC-126 | P1 multi-device edits | Concurrent amendments, assignment changes, and closure resolve without data loss or last-write-wins clinical corruption. |
| AC-127 | P2 institutional authentication and retention | Facility-approved identity, permissions, access logs, retention/deletion, backup, and recovery validated. |
| AC-128 | P2 dependable background operation | Declared platform actually delivers capture/alarms under lock/background; browser-only limitations remain explicit until then. |
| AC-129 | P2 clinical pilot | Nurse/obstetric workflow validation, approved clinical profile, operational responsibilities, data handling, and evaluation protocol established. |

## 10. Rule boundary matrix

Test the deterministic engine independently from speech recognition first. Then run critical spoken examples through the entire pipeline. "No flag" below means this particular criterion does not fire, not that the patient is clinically safe. Other active findings still apply.

| Rule | Below / no-flag edge | Triggering edge / cases |
|---|---|---|
| RULE-001 FHR | 110, 159 | 109, 160; plus explicit 104-versus-140 speech pair |
| RULE-002 pulse | 60, 119 | 59, 120 |
| RULE-003 systolic | 80, 139 | 79, 140; normal diastolic does not suppress systolic flag |
| RULE-003 diastolic | 89 | 90; normal systolic does not suppress diastolic flag |
| RULE-004 temperature | 35.0, 37.4 | 34.9, 37.5; deterministic Fahrenheit conversion preserves boundary |
| RULE-005 contraction frequency | 3, 5 | 2, 6 in an actual ten-minute observation window |
| RULE-006 contraction duration | 20, 60 seconds | 19, 61 seconds |
| RULE-007 5 cm | 5 h 59 min | Exactly 6 h |
| RULE-007 6 cm | 4 h 59 min | Exactly 5 h |
| RULE-007 7 cm | 2 h 59 min | Exactly 3 h |
| RULE-007 8 cm | 2 h 29 min | Exactly 2 h 30 min |
| RULE-007 9 cm | 1 h 59 min | Exactly 2 h |
| RULE-007 temporal edge cases | Repeated same value, missing current reassessment, higher/lower revision, late insert | No timer reset from identical repeat; missing-data wording; explicit recomputation; never invented earlier alert delivery |
| RULE-008 deceleration (P1) | None/early/unknown do not become late | Explicit confirmed late; unknown remains unknown |
| RULE-009 liquor | Clear; green/unspecified meconium remains grade-unknown | Explicit grade III meconium or blood |
| RULE-010 position/caput/moulding (P1) | Distinguish unknown from anterior/low grade | Explicit posterior/transverse or grade III categories |
| RULE-011 urine (P1) | Negative, trace, + | ++ and greater, separately for protein and acetone |
| RULE-012 supportive care (P1) | Distinguish offered/accepted/declined/unknown | Correct supportive-care review marker; no emergency-style alarm or forced consent |
| All rules | Missing, pending, invalid, voided, stale, wrong-stage data | No false-normal result or use of inapplicable input; appropriate missing/reassessment status |

## 11. Suggested demonstration sequence

1. Load the synthetic 10:40 ward and inspect computed due states.
2. Start the microphone session; record Bed 3 FHR/contractions; confirm; inspect the actual source and chart.
3. Record two beds in one phrase; verify positional assignment and atomic confirmation.
4. Propose 104; reject/correct to 140 to demonstrate the ambiguity path. Separately confirm a genuine synthetic 104 and show its alert.
5. Log "doctor informed" and show why acknowledgement differs from resolution; advance the clock to demonstrate configured follow-up/repeat behaviour.
6. Ask the due-list and cervical-history queries; show missing-data wording when appropriate.
7. Disconnect the real provider/network; save a manual entry locally, refresh, reconnect, and show the outbox acknowledgement.
8. Correct and void an entry; inspect preserved source/revision/alert history.
9. Demonstrate second-stage timing on an explicitly confirmed stage transition. Advance the clock beyond 10:52 before using the source birth example.
10. Record birth, confirm closure, produce a handover for remaining active beds, and prepare/print/export the actual snapshot.

Do not fast-forward a real-patient clock, use a staged voice recording without a label, or display pass/accuracy claims from this scenario list without executing and recording the relevant checks.
