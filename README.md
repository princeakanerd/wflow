# Pehli Saans · पहली साँस

> [!IMPORTANT]
> ### ▶️ [Watch the demo video](https://www.youtube.com/watch?v=zRuGxdKqJGc)
> ### 🌐 [Try it live: pehli-saans.onrender.com](https://pehli-saans.onrender.com)
> The live demo runs on a free server: the first visit after a quiet spell can take about a minute to wake up. Use Chrome or Edge and allow the microphone. To run it yourself: `docker compose up --build`, then open http://localhost:3000.

**The labour chart that listens.** A voice-first layer for the WHO Labour Care Guide, built for nurses and ANMs in India's public labour rooms. Their hands are gloved and on the mother, so they chart by speaking, in their own language. Every value is read back before it is saved, and the chart speaks up when a WHO limit is crossed. Then it looks ahead, and follows the mother home.

> Prototype with **synthetic data only**. Not a medical device and not for clinical use. The doctor makes every clinical decision.

## What is in this repository

| Path | What it is |
|---|---|
| [`backend/`](backend/) | Go 1.25 API with SQLite: encounters, voice proposals with read-back, WHO review rules and alerts, the Labour Sentinel, FHIR R4 export, ABHA linking, postpartum follow-up (simulator or WhatsApp), and 15-language speech and text, including what Wispr Flow dictates. [README](backend/README.md) · [requirements](backend/docs/FUNCTIONAL_REQUIREMENTS.md) |
| [`frontend/`](frontend/) | The web: a product site (`/`) that explains the product, then the ward app (`/app`): bed board, partograph, voice charting, follow-up console with ASHA tasks, handover. React 19, TypeScript, Tailwind 4, installable PWA. [README](frontend/README.md) |
| `*.md` at the root | The original idea, impact and prototype briefs, and the product requirements ([requirements3.md](requirements3.md)). |

## Run it

**One command (Docker):**

```sh
docker compose up --build
```

Then open http://localhost:3000. No keys and no `.env` are needed; it runs the public synthetic demo (no sign-in). [`.env.example`](.env.example) lists the optional settings. Voice uses the browser's speech recognition in Chrome or Edge; typing works everywhere.

**Live link:** [`render.yaml`](render.yaml) deploys the same image to Render's free plan (New → Blueprint → this repository), with HTTPS so the microphone works.

**Without Docker** (Go 1.25+ and Node 22+):

```sh
cd backend
make web       # build the web app once (frontend/dist)
make run-web   # API + web app on http://127.0.0.1:8787
```

Open http://127.0.0.1:8787 for the site, or http://127.0.0.1:8787/app for the ward. The demonstration ward starts at 10:40 IST with four mothers. Use the clock button to move time forward and watch reminders fall due, the Sentinel count down and follow-up check-ins begin.

For frontend development with hot reload, run `make run` in `backend/` and `npm run dev` in `frontend/` (http://localhost:5173 proxies the API).

With Docker, `docker compose up --build` in `backend/` runs the whole stack, including the local speech engines. It needs tokens in `.env`; see [backend/README.md](backend/README.md#containers).

## Test it

| Where | Command | What it covers |
|---|---|---|
| `backend/` | `make lint test` | gofmt and vet; unit and HTTP integration tests for every package (rules, Sentinel, FHIR, follow-up outbox, WhatsApp adapter, webhooks, web serving) |
| `frontend/` | `npm run check` | Type-check, lint, unit tests (partograph model, offline outbox), production build |
| `frontend/` | `npm run e2e` | The real product in a browser: the Go API serving the built app, with WCAG 2.1 AA checks (axe) and 390 px phone layouts |

CI runs all of it on every push ([backend](.github/workflows/backend.yml), [frontend](.github/workflows/frontend.yml)).

## Version 2.1 at a glance

- **Labour Sentinel.** Deterministic countdowns to each WHO time-based review threshold, a cited second-stage review rule, and a referral packet ready for the doctor's decision. [Details](backend/README.md#care-continuity-v21)
- **FHIR R4 and ABHA.** The chart exports as an HL7 FHIR document with verified LOINC codes and the newborn linked to the mother, under her ABHA. The ABDM gateway exchange is designed; it needs NHA registration. [ABDM](backend/docs/ABDM_INTEGRATION.md)
- **Postpartum follow-up.** Danger-sign check-ins at 24 h, 48 h, day 7 and week 6 in the mother's language over WhatsApp (or the in-app simulator), with urgent and routine tasks for her ASHA. [Design](backend/docs/FOLLOW_UP.md)
- **The web.** A product site and a full ward app: offline outbox, on-device noise suppression for the microphone, night-shift mode, 15 languages, and a Wispr Flow dictation mode.
