# Pehli Saans · पहली साँस

> [!IMPORTANT]
> ### ▶️ [Watch the demo video](https://www.youtube.com/watch?v=zRuGxdKqJGc)
> ### 🌐 [Try it live: pehli-saans.onrender.com](https://pehli-saans.onrender.com)
> The live demo runs on a free server, so the first visit after a quiet spell can take about a minute to wake up. Use **Chrome or Edge** and **allow the microphone**. To run it yourself: `docker compose up --build`, then open http://localhost:3000.

**The labour chart that listens.** Pehli Saans ("first breath") is a voice-first charting assistant for nurses and ANMs in India's public labour rooms. The nurse speaks a reading in her own language, the app reads it back aloud, and it is saved only when she says *haan*. She can also ask the chart anything out loud and hear the answer. After the birth, the app follows the mother home on WhatsApp.

Built for the **Wispr Flow Hackathon**. The whole product is driven by voice, and **Wispr Flow** dictation works in every input.

> **Prototype with synthetic data only.** Not a medical device and not for clinical use. Every patient is fictional, and the doctor makes every clinical decision.

---

## Contents

1. [The problem](#the-problem)
2. [The solution](#the-solution)
3. [Try it in two minutes](#try-it-in-two-minutes)
4. [Features](#features)
5. [How voice works](#how-voice-works)
6. [Architecture](#architecture)
7. [Tech stack](#tech-stack)
8. [What it depends on, and what happens if a service fails](#what-it-depends-on-and-what-happens-if-a-service-fails)
9. [Run it](#run-it)
10. [Configuration](#configuration)
11. [Deploy your own live link (free)](#deploy-your-own-live-link-free)
12. [Tests and quality](#tests-and-quality)
13. [Repository layout](#repository-layout)
14. [Safety principles](#safety-principles)
15. [Further documentation](#further-documentation)
16. [Credits](#credits)

---

## The problem

- India has about **25 million births a year**, most of them in busy government labour wards. One nurse often watches several mothers in labour at once.
- The **WHO partograph** (now the *Labour Care Guide*) is the chart that catches a labour going wrong: a falling fetal heart rate, a stalled cervix, rising blood pressure. To work, it must be filled in **as things happen**.
- In practice the nurse's **hands are gloved and on the mother**, not on a keyboard or pen. So the chart is often filled in late, from memory, or not at all, and the warning signs it should show arrive too late.
- The nurse's working language is often **Hindi, Tamil, Bengali or another Indian language**, not the English of most clinical software.
- After discharge, **danger signs at home** in the first week, such as a baby not feeding, fever or heavy bleeding, often go unnoticed until it is too late.

## The solution

Pehli Saans turns what the nurse already says out loud into a complete, time-stamped chart.

| She says… | Pehli Saans… |
|---|---|
| "Bed 3, heart rate 140" | Finds Meena in bed 3, reads back "fetal heart rate 140, confirm?" aloud, and saves it on *haan* |
| "pulse 88, bed 2" | Understands any word order, and asks only for what is missing ("Which bed?") |
| "बेड दो, धड़कन एक सौ तीस" | Works in **15 Indian languages**, with read-backs spoken in the same language |
| "Who needs attention right now?" | Answers aloud from the live chart: who is overdue, who has an alert |
| "Pooja ka BP kab liya tha?" | Answers in Hindi. If a value is not on the chart it says so, and never invents a number |
| "Meena is on emergency" | Recognises an urgent situation, tells her to call the doctor, and offers to save her words as a note |

The chart then **speaks up** when a WHO limit is crossed, **counts down** to time-based reviews (the Labour Sentinel), hands over the shift by voice, and **follows the mother home** with danger-sign check-ins on WhatsApp in her language. Her local **ASHA** health worker is alerted when something sounds wrong.

---

## Try it in two minutes

Open the [live link](https://pehli-saans.onrender.com) (or http://localhost:3000 after `docker compose up --build`).

1. **Home page.** The opening explains the product. Click **Open the ward**.
2. **Ward.** Four mothers in beds 1–4. Bed 4 (Pooja) is red because she has an alert.
3. **Chart by voice.** Tap the big **mic**, say **"Bed 3, heart rate 140"**, then tap it again to stop. The read-back appears and is spoken. Say **"haan"** (or tap *Haan · save*), and it is saved and time-stamped.
4. **Ask anything.** Tap the mic and ask **"Who needs attention right now?"**. The answer is spoken back.
5. **Hindi.** Choose **हिन्दी** in the language menu at the top right. The whole app switches. Say **"बेड दो, धड़कन एक सौ तीस"**.
6. **Free speech.** Say **"Meena is on emergency"**. You get an urgent card, and the option to save the words as a note.
7. **Partograph.** Tap a bed to see its WHO partograph built from what you said.
8. **Follow-up.** Click **Follow-up** in the left menu. A phone simulator shows the mother's WhatsApp chat. Type **"baby doodh nahi pee raha"** as the mother. The hospital replies in Hindi, and an urgent task appears for her ASHA.

> Typing works everywhere too: every spoken command can be typed into the command box. **Reset** in the clock menu (top right) restores the demo ward.

---

## Features

### 🎙️ Voice charting with read-back
- **Speak a reading** ("Bed 3, heart rate 140"). It is transcribed, understood, **read back aloud**, and saved only after a spoken or tapped *yes*.
- **Any order, any phrasing.** "pulse 88, bed 2", "dhadkan ek sau chalis", or several readings in one sentence.
- **Asks only for what is missing.** "Which bed?" with bed buttons, then continues.
- **Cancel or undo** by voice ("nahi", "undo"). A misheard number never reaches the chart.
- **Safety step for unusual values.** An exceptional reading needs an explicit "I rechecked this" before it is saved.
- **Idempotent saves.** A retried request never double-charts.

### 🧠 Voice assistant for the whole app
- **Ask anything** about the ward: "Who is due?", "Status of bed 3", "What was Rukhsana's last heart rate?". Answers are **spoken** in the nurse's language.
- **Grounded in the chart.** The model sees only a summary of the live chart, and **every number it speaks is checked against the record**, including Indian-script digits. If the check fails, the app falls back to a template answer.
- **Understands free speech** that is not a command: notes, plans and emergencies ("Meena is on emergency") become an urgent alert or a saved note, not "I didn't understand".

### ✍️ Wispr Flow dictation
- Hold the **Wispr Flow** shortcut, speak naturally, and Flow types into the command box. Pehli Saans detects dictated text and **sends it by itself**, then reads it back as usual.
- A Wispr Flow API key can also be set in **System → Connections** for server-side dictation.

### 🌏 Fifteen languages
Hindi, English, Bengali, Marathi, Telugu, Tamil, Gujarati, Urdu, Kannada, Odia, Malayalam, Punjabi, Assamese, Nepali and Sindhi.
- **The whole interface** is translated on every page. A parity test fails if any language misses a key, and an end-to-end test checks that no English is left on translated pages.
- **Commands are understood in all fifteen**, with a grammar front-end per language (numbers from Unicode CLDR) and **language auto-detection**.
- **Read-backs, answers, alerts, handover and counselling are spoken** in every one.

### 🛏️ Ward board and bed detail
- **The ward.** A calm board of illustrated bed portraits showing who each mother is, her stage of labour and **only an emergency** when there is one. Everything else is one tap away.
- **Bed detail.** The **WHO Labour Care Guide partograph**: fetal heart rate, cervical dilatation with alert and action lines, contractions, maternal vitals and stage markers. It also has a table view, a "last recorded" side panel, alerts and notes.
- **Spoken alerts** when a WHO threshold is crossed. There are nine cited review rules, for example an abnormal fetal heart rate, hypertension, prolonged second stage and the haemorrhage trigger.

### ⏱️ Labour Sentinel
- **Deterministic countdowns** to each time-based WHO review threshold: cervical progress at the current dilatation, and second-stage duration.
- **A referral packet ready for the doctor** when progress stalls or an alert stays unresolved. It never recommends treatment itself.

### 🏠 Postpartum follow-up on WhatsApp
- **Check-ins.** Danger-sign check-ins at **24 h, 48 h, day 7 and week 6** in the mother's language.
- **Free chat.** The mother can chat freely ("I feel sick, what do I do?"). The assistant answers from **WHO 2022 postnatal care** and **MoHFW home-based newborn care** guidance, never diagnoses or names medicines, and tells her to come in or call **108** when anything sounds dangerous.
- **Urgent ASHA tasks** are created automatically. The nurse sees every message with an English translation underneath.
- **Channels:** a built-in **phone simulator** (default, no keys), **Meta WhatsApp Cloud API** or **Twilio WhatsApp**.

### 📋 More
- **Voice handover**, read aloud at the end of a shift.
- **FHIR R4 export** with LOINC codes and the newborn linked to the mother, plus **ABHA** linking (India's health ID).
- **Offline first.** Confirmed entries are queued in IndexedDB and synced with their idempotency keys.
- **Installable PWA**, night-shift mode, a 390 px phone layout, and **WCAG 2.1 AA** accessibility checked with axe.
- **Narration and earcons** for blind and low-vision users.
- **A simulated clock** (10:40 SIM) to move time forward and watch reminders fall due.

---

## How voice works

```mermaid
sequenceDiagram
    participant N as Nurse
    participant W as Web app
    participant S as Go server
    participant STT as Speech-to-text
    participant LLM as Language model
    N->>W: Taps mic, says "Bed 3, heart rate 140"
    W->>S: Audio (16 kHz PCM) or Wispr Flow / browser text
    S->>STT: Transcribe (Whisper)
    STT-->>S: "Bed 3, heart rate 140"
    S->>S: Grammar parses it (15 languages)
    S->>LLM: Only if the grammar is unsure: read the sentence (strict JSON)
    LLM-->>S: intent=record, bed=3, fhr=140
    S->>S: Keep only numbers she actually said
    S-->>W: Proposal + read-back text
    W->>N: Speaks "Bed 3, Meena, fetal heart rate 140. Confirm?"
    N->>W: "haan"
    W->>S: Confirm (idempotency key)
    S->>S: Save, run WHO rules, raise alerts
    S-->>W: Saved and time-stamped
```

- **The grammar comes first.** Clear commands are parsed deterministically in milliseconds, without any model.
- **The language model is the fallback**, for free speech, questions and unusual phrasing. Its output is **structured JSON** with a fixed schema. Readings it reports are kept **only if the nurse actually said those numbers**.
- **Nothing is saved without a read-back**, whichever path understood the sentence.

---

## Architecture

```mermaid
flowchart LR
    subgraph Browser
        Site["Product site (/)"]
        App["Ward app (/app)<br/>React 19 · PWA"]
        Flow["Wispr Flow<br/>desktop dictation"]
    end
    subgraph Server["Go server (one container)"]
        API["HTTP API /api/v1<br/>+ WebSocket voice stream"]
        Svc["Service layer<br/>proposals · read-back · assistant"]
        Ward["Ward domain<br/>WHO rules · Sentinel · follow-up"]
        DB[("SQLite")]
    end
    subgraph Optional["Optional engines"]
        LLM["LLM<br/>Groq gpt-oss-120b or local Gemma 3 12B"]
        STT["Speech-to-text<br/>Groq Whisper or local whisper.cpp"]
        TTS["Voices<br/>Piper · eSpeak · browser"]
        WA["WhatsApp<br/>Meta · Twilio · simulator"]
    end
    Flow --> App
    Site --- App
    App <--> API
    API --> Svc --> Ward --> DB
    Svc -.-> LLM
    Svc -.-> STT
    Svc -.-> TTS
    Ward -.-> WA
```

- **One container.** The Go server serves both the web app and the API from the same origin. SQLite stores the ward state, the idempotency receipts and the audit trail together, in one transaction.
- **Every engine is optional and fails over.** Engines are tried in order, a circuit breaker opens for 30 s after three failures, and typed input always works.

---

## Tech stack

| Layer | Technology |
|---|---|
| **Backend** | Go 1.25, `net/http`, SQLite (pure Go, no CGO), Prometheus-style metrics, OpenAPI 3 contract ([docs/openapi.json](backend/docs/openapi.json)) |
| **Frontend** | React 19, TypeScript, Vite, Tailwind CSS 4, Motion, TanStack Query, IndexedDB outbox, service worker (PWA) |
| **Voice input** | Wispr Flow (desktop dictation and API), Whisper large-v3-turbo (Groq or local whisper.cpp), browser speech recognition as fallback, on-device noise suppression via an audio worklet |
| **Language model** | Any OpenAI-compatible endpoint. Hosted: **Groq `openai/gpt-oss-120b`** (free tier). Local: **Gemma 3 12B** via llama.cpp. JSON-schema structured output |
| **Voice output** | Piper neural voices, macOS voices, eSpeak NG, the browser's speech synthesis |
| **Own small models** | A locally trained utterance classifier (`make train`) and a same-script language identifier (`make train-langid`), both deterministic and retrained in about a second |
| **Messaging** | WhatsApp Cloud API (Meta), Twilio WhatsApp, built-in simulator |
| **Standards** | WHO Labour Care Guide, HL7 FHIR R4 with LOINC, ABDM/ABHA |
| **Deploy** | Docker (distroless, non-root), Docker Compose, Render free plan |

**Size:** about 26,000 lines of Go, 9,500 lines of Go tests, and 9,800 lines of TypeScript, written during the hackathon. The API has 86 documented routes.

---

## What it depends on, and what happens if a service fails

| Dependency | Used for | If it is missing, costly or down |
|---|---|---|
| **Wispr Flow** | Fast, accurate dictation into the command box | The built-in mic (Whisper or the browser recogniser) and typing still work |
| **Groq API (free tier)** | Hosted LLM for the assistant, and hosted Whisper | Switch to the **local** Gemma 3 12B and whisper.cpp (`make demo`), or any other OpenAI-compatible provider by changing one URL. Without any LLM, the **deterministic grammar still charts every reading** in 15 languages. Only open questions and free speech fall back to template answers |
| **Browser speech recognition** | Fallback recogniser when no Whisper is configured | Typing and the quick-entry number pad always work |
| **WhatsApp (Meta or Twilio)** | Real messages to mothers | The in-app **simulator** runs the same follow-up logic |
| **Render (free plan)** | Public live link | `docker compose up` runs the identical image anywhere |

There are **no paid dependencies**. The app starts and shows its main screen **without any key**.

---

## Run it

### Option 1: Docker (one command, no keys)

```sh
git clone https://github.com/princeakanerd/PehliSaans.git
cd PehliSaans
docker compose up --build
```

Open **http://localhost:3000**. No `.env` file and no keys are needed: it runs the public synthetic demo with no sign-in. The first build takes about 2 minutes.

**Optional: turn on the voice assistant.** Get a free key at [console.groq.com/keys](https://console.groq.com/keys), create a `.env` file next to `docker-compose.yml`, and run the same command again:

```sh
GROQ_API_KEY=gsk_your_key_here
```

This single key turns on the spoken assistant (questions, free speech, the WhatsApp chat) and server-side Whisper.

### Option 2: Without Docker (Go 1.25+ and Node 22+)

```sh
cd backend
make web       # build the web app once (frontend/dist)
make run-web   # API + web app on http://127.0.0.1:8787
```

Open http://127.0.0.1:8787 for the site, or http://127.0.0.1:8787/app for the ward.

### Option 3: The full local stack (everything on one laptop, no cloud)

```sh
cd backend
make demo
```

This starts whatever local engines are installed: **whisper.cpp** for speech, **Piper** and macOS voices, **Gemma 3 12B** through llama.cpp for the assistant, and the MMS voices for Punjabi, Assamese and Odia. Engines that are not installed are skipped. See [backend/README.md](backend/README.md#free-voice-models) for the downloads.

### Frontend development

Run `make run` in `backend/` and `npm run dev` in `frontend/`. Then open http://localhost:5173; it proxies the API.

---

## Configuration

Everything is optional. See [`.env.example`](.env.example) for the full list with placeholders.

| Variable | Default | What it does |
|---|---|---|
| `GROQ_API_KEY` | — | One free key that turns on the hosted LLM and Whisper |
| `PEHLI_DEMO_OPEN` | `true` (Docker) | Public synthetic demo without sign-in |
| `PEHLI_LLM_URL`, `_MODEL`, `_KEY` | — | Any OpenAI-compatible chat endpoint (local llama.cpp, Groq, …) |
| `PEHLI_LLM_REASONING_EFFORT` | — | `low`, `medium` or `high` for hosted reasoning models |
| `PEHLI_OPENAI_STT_URL`, `_KEY`, `_MODEL` | — | OpenAI-compatible speech-to-text (e.g. Groq Whisper) |
| `PEHLI_WHISPER_URL` | — | Local whisper.cpp server |
| `PEHLI_PIPER_URL` | — | Local Piper voice server |
| `PEHLI_WISPR_API_KEY` | — | Wispr Flow API for server-side dictation |
| `PEHLI_FOLLOWUP_CHANNEL` | `simulator` | `simulator`, `whatsapp` (Meta) or `twilio-whatsapp` |
| `PEHLI_EMERGENCY_NUMBER` | `108` | The number mothers are told to call |
| `PEHLI_API_TOKEN` | — | Bearer token to require sign-in instead of the open demo |

---

## Deploy your own live link (free)

[`render.yaml`](render.yaml) deploys the same Docker image to **Render's free plan**, with HTTPS so the microphone works:

1. Sign in at [render.com](https://render.com) with GitHub.
2. Choose **New → Blueprint** and pick this repository.
3. Paste a free Groq key into `PEHLI_LLM_KEY` and `PEHLI_OPENAI_STT_KEY`. You can leave them empty to run without the assistant.
4. Click **Deploy Blueprint**. After about 5–8 minutes the service is **Live**.

Free instances sleep after 15 minutes without visitors. To keep the demo awake, ping `/health` every 10 minutes, for example with [cron-job.org](https://cron-job.org). The ward resets whenever the service restarts, which suits a synthetic demo.

---

## Tests and quality

| Where | Command | What it covers |
|---|---|---|
| `backend/` | `make lint test` | gofmt and vet; about 240 unit and HTTP integration tests covering WHO rules, the Sentinel, read-back, the assistant (with a fake model), FHIR, the follow-up outbox, WhatsApp and Twilio webhooks, configuration and web serving |
| `frontend/` | `npm run check` | Type-check, lint, unit tests (partograph model, offline outbox, i18n parity across 15 languages), production build |
| `frontend/` | `npm run e2e` | 35 Playwright tests against the real Go server: voice flows, languages, follow-up, phone layouts, and **WCAG 2.1 AA with axe** |

CI runs all of it on every push ([backend](.github/workflows/backend.yml), [frontend](.github/workflows/frontend.yml)). The evaluation reports for speech, languages, the intent model and a one-hour soak test are in [backend/docs](backend/docs).

---

## Repository layout

| Path | What it is |
|---|---|
| [`backend/`](backend/) | The Go server. [README](backend/README.md) · [functional requirements](backend/docs/FUNCTIONAL_REQUIREMENTS.md) |
| `backend/internal/ward` | Ward domain: beds, encounters, readings, proposals and read-back, WHO rules, alerts, Sentinel, follow-up |
| `backend/internal/service` | Voice workflows, the assistant, follow-up channels, settings |
| `backend/internal/assistant` | LLM prompts with strict JSON schemas: commands, chart questions, the mother's chat, and postnatal guidance |
| `backend/internal/speech` | 15-language grammar, recogniser and voice adapters with failover |
| `backend/internal/messaging` | WhatsApp Cloud API and Twilio adapters |
| `backend/internal/httpapi` | Routes, auth, rate limiting, webhooks, OpenAPI |
| [`frontend/`](frontend/) | The web. [README](frontend/README.md) |
| `frontend/src/site` | Product site: the opening, the problem, how it works, people, FAQ |
| `frontend/src/app` | Ward app: ward board, bed detail and partograph, voice dock, Wispr Flow mode, follow-up console, handover, system |
| `frontend/src/i18n` | Interface text in 15 languages |
| `frontend/e2e` | Playwright end-to-end tests |
| [`Dockerfile`](Dockerfile), [`docker-compose.yml`](docker-compose.yml), [`render.yaml`](render.yaml) | One image for the whole product, local and on Render |

---

## Safety principles

- **Nothing is saved without a read-back and a yes.** This applies to voice, typing, dictation and the number pad alike.
- **The model never invents a value.** Numbers in a model's reading must appear in what the nurse said. Numbers in a spoken answer must appear in the chart.
- **Clinical rules live in one place: the server.** They are deterministic and cited to WHO guidance, and the user interface never re-implements a threshold.
- **No diagnosis and no medicines.** The assistant and the mother's chat never diagnose or name a drug or dose. When anything sounds dangerous, they say: come to the hospital or call 108.
- **Synthetic data only**, with an audit trail of who recorded what, when and on which device.

---

## Further documentation

- [Backend README](backend/README.md): API, voice engines, containers, layout
- [Frontend README](frontend/README.md): structure and design decisions
- [Functional requirements](backend/docs/FUNCTIONAL_REQUIREMENTS.md)
- [Postpartum follow-up and WhatsApp setup](backend/docs/FOLLOW_UP.md)
- [Research behind the design](backend/docs/RESEARCH.md)
- [Speech evaluation](backend/docs/SPEECH_EVAL.md) · [Language evaluation](backend/docs/SPEECH_EVAL_LANGUAGES.md)
- [FHIR validation](backend/docs/FHIR_VALIDATION.md) · [ABDM integration](backend/docs/ABDM_INTEGRATION.md)
- [OpenAPI contract](backend/docs/openapi.json)

## Credits

- **Clinical guidance:** WHO Labour Care Guide (2020), WHO recommendations on intrapartum care (2018), WHO postnatal care recommendations (2022), MoHFW home-based newborn care.
- **Photographs:** Unsplash, credited in [frontend/public/photos/CREDITS.md](frontend/public/photos/CREDITS.md). The bed portraits are original line art drawn in code.
- **Models and engines:** Whisper (OpenAI, MIT), whisper.cpp, Piper, eSpeak NG, Gemma 3 (Google), gpt-oss (OpenAI) via Groq, Meta MMS (demonstrations only).
- **Voice:** [Wispr Flow](https://wisprflow.ai).

Built for the Wispr Flow Hackathon, 2026.
