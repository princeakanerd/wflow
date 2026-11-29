# Pehli Saans web

The product site (`/`) and the ward app (`/app`) for [Pehli Saans](../README.md). The site comes first: what the product is, the problem, how it works, the Sentinel, follow-up, interoperability, safety, architecture, the pilot plan and FAQ. The ward app is the product itself.

## Run

```sh
npm ci
npm run dev        # http://localhost:5173, proxies /api to the Go API on :8787
```

Start the API first (`make run` in `../backend`). The dev proxy drops the browser's `Origin` header, so the API treats the dev server like the app it serves and needs no `PEHLI_ORIGIN` or tokens. In production the API serves `dist/` itself (`PEHLI_WEB_DIR`, or `make run-web`).

| Script | Does |
|---|---|
| `npm run build` | Type-check and build to `dist/` |
| `npm run check` | Type-check, lint, unit tests, build |
| `npm test` | Vitest unit tests |
| `npm run e2e` | Playwright end-to-end and accessibility tests. Builds nothing: run `npm run build` first. Starts the Go API on port 8790 with a fresh database, serving `dist/`. Uses the installed Edge (Windows) or Chrome; `PW_CHANNEL` overrides. Runs silently: Chrome starts with `--mute-audio`, and `e2e/fixtures.ts` replaces speech synthesis with a recorder that tests read through `spoken(page)`. On macOS, browser speech otherwise reaches the speakers even when headless. |

## Structure

| Path | Contents |
|---|---|
| `src/site/` | The product site: hero with a live partograph demo, the scroll-driven “How it works”, feature bento, spotlights, FAQ. Motion respects `prefers-reduced-motion`. |
| `src/app/` | The ward app: bed board, bed detail with the partograph, Sentinel insights, alerts and stage changes, voice dock, quick entry, care panel (ABHA, FHIR, referral, follow-up enrolment), follow-up console with a phone simulator and ASHA task board, handover, system. Code-split from the site. |
| `src/lib/` | Typed API client (idempotency keys, device ID, bearer token), domain types, formatting, partograph data model, offline outbox (IndexedDB), voice capture and spoken output. |
| `public/` | PWA manifest and icons, service worker, the audio worklet that downsamples the microphone to 16 kHz PCM. |
| `e2e/` | Playwright tests against the real stack. |

## Decisions worth knowing

- **Clinical rules have one home: the server.** The partograph marks a reading abnormal only when the server alerted on it; the UI never re-implements a WHO threshold.
- **Every write is read back.** Voice, quick entry and stage changes all go through the server's proposal → read-back → arm → confirm flow. Exceptional values need an explicit “I rechecked this” before saving.
- **Offline first.** Confirmed entries are kept in IndexedDB when the server is unreachable and replayed through `/sync` with their idempotency keys. Queued, synced, conflicted and failed are shown separately; a green tick only ever means the server has it. The service worker caches the app shell and never caches API data.
- **Voice.** The microphone uses the browser's echo cancellation, noise suppression and gain control, and streams 16 kHz PCM to the ward's own recogniser over WebSocket. Without one, the browser's speech recognition can stand in, after a disclosure that it may send audio to the browser vendor. Typing always works.
- **Chart colours are computed, not chosen by eye.** The series and status colours pass the dataviz palette checks (lightness band, chroma, colour-vision-deficiency separation, contrast) against both the paper and the night-shift surfaces. Abnormal readings also change shape (a diamond) and are labelled, so colour is never the only signal. Every chart has a table view.
- **Accessibility.** WCAG 2.1 AA is checked with axe in the end-to-end suite; 56 px touch targets and 18 px text in the clinical workspace; the app fits a 390 px phone without horizontal scrolling.
