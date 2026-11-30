# Postpartum follow-up after discharge

Postpartum haemorrhage, sepsis and pre-eclampsia can start days after birth, at home. Pehli Saans keeps watching after discharge: it asks the mother four yes/no danger-sign questions in her own language at fixed check-ins, and turns a "yes", or silence, into work for her ASHA (accredited social health activist). Requirements: BFR-FUP-01 to 05 in [FUNCTIONAL_REQUIREMENTS.md](FUNCTIONAL_REQUIREMENTS.md).

## Flow

```
birth charted ──► enrol (consent, mobile, ASHA) ──► check-ins at 24 h · 48 h · day 7 · week 6
                                                        │
                              opening message: greeting + Q1, Yes/No buttons
                                                        │
                ┌───────────── reply "no" ──────────────┼──── reply "yes" ─────────────┐
                ▼                                        │                              ▼
          next question                                  │       "come to hospital / call 108" to the mother
          … after Q4: reassurance                        │       urgent ASHA task (signs listed)
                                                         │
                         unclear reply ──► asked once more, then recorded as unclear (routine visit)
                         no reply 6 h  ──► one reminder
                         no reply 12 h ──► check-in ends "unreachable", routine home-visit task
```

The schedule follows WHO's 2022 postnatal care recommendation 44 (contacts at 48–72 hours, 7–14 days and week six, after at least 24 hours in the facility). Replies are the mother's report: they never write to the clinical chart.

## Questions

Every "yes" is a danger sign. Wording matches the existing danger-sign counselling scripts in each language (`followup` in `internal/i18n/locales/*.json`).

| Key | English |
|---|---|
| bleeding | Are you bleeding heavily? |
| mother | Do you have fever, a severe headache, blurred vision, fits or difficulty breathing? |
| feeding | Is your baby not feeding well? |
| baby | Does your baby have a fever, feel cold, breathe fast or have fits? |

The danger advice names the emergency number from `PEHLI_EMERGENCY_NUMBER` (108 by default).

## Channels

| `PEHLI_FOLLOWUP_CHANNEL` | Use |
|---|---|
| `simulator` (default) | Demonstrations and tests. Messages are "delivered" at once; the web app shows them on a simulated phone and posts the mother's taps, typed or spoken replies to `POST /followups/{id}/replies` and `/replies/audio`. |
| `whatsapp` | WhatsApp Business Cloud API (Graph API v27.0). |

### Voice calls

A mother without WhatsApp, or who would rather listen, can be enrolled for calls (`"contact": "call"`). `PEHLI_CALL_CHANNEL` is `simulator` (the default with the simulator channel; the web app shows the spoken prompts and a 1/2 keypad), `twilio`, or `off`.

How a call runs:

1. The outbox places one call per check-in or reminder (Twilio Calls API), never one per question.
2. When she answers, `POST /webhooks/voice/answer` returns TwiML with the greeting, the first question and "press 1 for yes, 2 for no".
3. Each key press arrives at `POST /webhooks/voice/gather`. The reply is applied, and whatever it queued (danger advice, the next question, a closing word) is spoken on the same call, in the same transaction that records it as said, so the outbox cannot also call for it.
4. A key press is unambiguous in every language. A spoken answer (Twilio's own recognition, in the ten languages it speaks) follows the voice-note rule: "yes" counts, "no" is asked again.
5. Silence is asked again once, then the call ends with "we will call again later"; the check-in's reminder calls back after six quiet hours, and twelve hours of silence hand her to the ASHA, who is messaged, not called.
6. `POST /webhooks/voice/status` marks the call delivered, or failed when it was busy, unanswered or failed.

Twilio speaks Bengali, English, Gujarati, Hindi, Kannada, Malayalam, Marathi, Punjabi, Tamil and Telugu (its Google voices). For Assamese, Nepali, Odia, Sindhi and Urdu, prompts are synthesized by the server's own engine and played from `GET /webhooks/voice/audio/{id}`, an unguessable URL that expires in 15 minutes; those calls take keys only. Every webhook must carry a valid `X-Twilio-Signature`, computed over `PEHLI_PUBLIC_URL` plus the requested path, never the Host header.

```sh
PEHLI_CALL_CHANNEL=twilio
PEHLI_TWILIO_ACCOUNT_SID=AC…
PEHLI_TWILIO_AUTH_TOKEN=<auth token>   # also verifies webhook signatures
PEHLI_TWILIO_FROM=+91…                 # a voice-capable number on the account
PEHLI_PUBLIC_URL=https://<host>        # how Twilio reaches this server
```

Calls in India need an Indian caller ID and Twilio's regulatory approval for it. Plivo and Exotel, common Indian providers, have the same shape (an answer URL returning XML, a digits callback) and could implement the same webhooks.

### WhatsApp setup

1. Create a Meta business app with the WhatsApp product and a phone number; note its **phone number ID** and a **system-user token**.
2. Submit a **utility template** per language (for example `postnatal_checkin`) whose body is the greeting followed by the first question, with two parameters and two quick-reply buttons:

   ```
   Namaste {{1}}. {{2}} is checking on you and your baby. Please answer with Yes or No.

   Are you bleeding heavily?
   [Yes] [No]
   ```

   `{{1}}` is the mother's name, `{{2}}` the facility. Use the `intro` and `bleeding` texts of each catalogue for the other languages; the template language code is the locale's first part (`hi`, `bn`, `ta`…).
3. Set the webhook URL to `https://<host>/webhooks/whatsapp` with a verify token, and subscribe to `messages`.
4. Configure the server:

   ```sh
   PEHLI_FOLLOWUP_CHANNEL=whatsapp
   PEHLI_WHATSAPP_PHONE_ID=<phone number ID>
   PEHLI_WHATSAPP_TOKEN=<access token>
   PEHLI_WHATSAPP_TEMPLATE=postnatal_checkin
   PEHLI_WHATSAPP_APP_SECRET=<app secret>      # verifies X-Hub-Signature-256
   PEHLI_WHATSAPP_VERIFY_TOKEN=<verify token>  # answers the subscription challenge
   ```

5. For ASHA alerts, submit two more utility templates per language, each with one quick-reply button (the catalogue's `ashaAck`, "I am going"):

   ```
   asha_urgent_visit:  {{1}}, urgent: {{2}} reported a danger sign after birth: {{3}}. Please visit her now and help her reach {{5}}. Her number is {{4}}.
   asha_home_visit:    {{1}}, {{2}} could not complete her check-in from {{4}} after birth. Please visit her at home. Her number is {{3}}.
   ```

   The texts per language are the catalogues' `ashaUrgent` and `ashaRoutine`. Set `PEHLI_WHATSAPP_ASHA_URGENT_TEMPLATE` and `PEHLI_WHATSAPP_ASHA_ROUTINE_TEMPLATE` to their names. Without them (sandbox testing) the alert is sent as an interactive message, which WhatsApp only delivers inside a 24-hour session.

### WhatsApp through Twilio (sandbox or sender)

When the Meta Cloud API is not available (a new business account can be locked, error 131031), Twilio carries the same conversation [BFR-FUP-14]:

```sh
PEHLI_FOLLOWUP_CHANNEL=twilio-whatsapp
PEHLI_TWILIO_ACCOUNT_SID=AC...
PEHLI_TWILIO_AUTH_TOKEN=...
PEHLI_PUBLIC_URL=https://<tunnel or host>        # webhook signatures are computed over it
PEHLI_TWILIO_WHATSAPP_FROM=+14155238886          # the sandbox number (default) or your Twilio WhatsApp sender
```

In the Twilio console (Messaging → Try it out → Send a WhatsApp message → Sandbox settings) set **When a message comes in** to `https://<host>/webhooks/twilio/whatsapp` (POST). Join the sandbox from the phone by sending its "join <code>" message. Twilio's plain messages have no reply buttons: a question ends with "1 = Yes   2 = No" in her language, and a reply of 1 or 2 counts as the button. The sandbox only reaches phones that joined it, and only within 24 hours of their last message.

### The ASHA's messages

When a task is raised and the ASHA's mobile is on record, she is messaged in her language (set at enrolment, else the mother's). An urgent alert names the danger signs and the mother's number, so she can act from the message alone. Her "I am going" tap acknowledges the task in the app; only her number can acknowledge it. Her conversation is separate from the mother's: neither waits for the other, and a message that cannot reach her leaves the mother's check-in untouched, with the task showing that she must be called instead.

Why a template: WhatsApp delivers a business-initiated message only as a pre-approved template; free-form and interactive messages are allowed for 24 hours after the user last wrote. So a check-in (and its reminder, if she has not replied yet) opens with the template; once she replies, the remaining questions go as interactive reply-button messages. Button IDs (`<checkIn>:<question>:yes|no`) come back in the webhook, so a tap is unambiguous; typed replies are classified with the catalogue's Yes/No words and the speech grammar, including sentences that open with the answer ("हाँ, बहुत खून आ रहा है"); a reply mixing both answers stays unclear. Voice notes are downloaded from the Cloud API (only https media URLs, at most 2 MB) and transcribed in the mother's language before the write transaction, and a redelivered note is not transcribed twice. A spoken "yes" is accepted, because it escalates. A spoken "no", or anything unclear, is asked again with buttons, because a misheard "no" would hide a danger sign.

## Reliability

The ward transaction only **queues** messages (a transactional outbox). The background worker, every `PEHLI_SWEEP_SECONDS`:

1. starts due check-ins and applies the reminder and unreachable rules (ward clock, so `POST /demo/advance` can fast-forward a demonstration);
2. leases the oldest unsent message of each mother for two minutes (wall clock) and sends it outside the transaction;
3. records the result in a short transaction: sent, or back to the queue after 30 s and then 2 min; after three failures the check-in ends and the ASHA is asked to visit.

One message per mother is in flight at a time, so a question can never overtake its greeting. Delivery is at-least-once: a crash between sending and recording can resend one message. Webhook replies carry the provider's message ID, so a redelivered webhook changes nothing; delivery receipts only move a message forward (sent → delivered → read).

## Privacy

Follow-up needs the mother's recorded consent. Audit rows hold IDs, question keys and yes/no answers, never phone numbers or reply text. Error messages from WhatsApp keep its error code and drop the recipient and text. Stopping a follow-up (`POST /followups/{id}/stop`, for example on readmission or withdrawn consent) cancels every unsent message.

## How a reply is decided

The check-in asks four questions in order: heavy bleeding; the mother's fever, headache, blurred vision, fits or breathlessness; the baby not feeding; the baby's fever, cold, fast breathing or fits. Every "yes" is a danger sign.

| She replies | Decided by | What happens next |
|---|---|---|
| Taps a button, or presses 1 or 2 on a call | Rules | Recorded exactly. |
| A bare yes or no in any of the fifteen languages ("haan", "nahi", "ஆம்"…) | Rules | Recorded exactly. A spoken "no" (voice note, call) is asked again with buttons or keys, because a misheard "no" would hide a danger sign. |
| A sentence that starts with yes or no ("हाँ, बहुत खून आ रहा है") | Rules | Recorded, unless the sentence also contains the opposite answer. |
| Anything else: a sentence, a question, a worry ("bleeding is less but I feel dizzy", "can I eat rice?") | The assistant (a language model), when one is set up | It may read the reply as **yes** (a danger sign), and anything it judges urgent (dizziness, fainting, severe pain, a limp or yellow baby) also counts as a danger sign; it may read an unclear typed reply as **no** only if she asked nothing ("can I bathe?" is not a no). It can never turn a yes into a no, and a spoken no is still asked again. If she asked something, it answers in one or two sentences in her language, only from the hospital's counselling text, and the same question is asked again. Without an assistant, the question is asked again and after a second unclear reply the answer is recorded as unclear and her ASHA visits. |

Example, "haan, nahi, haan" to the first three questions:

1. **Bleeding: haan.** She is told at once to come to the hospital or call 108 and that her ASHA has been told. An urgent ASHA task is raised, and the ASHA is messaged in her own language with the danger sign and the mother's number. Then the second question.
2. **Fever: nahi.** The third question.
3. **Baby not feeding: haan.** The danger sign is added to the same urgent task (no second message to the ASHA, no repeated advice). Then the fourth question.
4. After the fourth answer the check-in closes with outcome "danger". The next check-in (48 hours) still happens.

The assistant runs on any OpenAI-compatible chat endpoint. The default is a local model through llama.cpp (Gemma 3 12B instruct, offline, about 7 GB):

```sh
llama-server -hf ggml-org/gemma-3-12b-it-GGUF:Q4_K_M --port 8081 --jinja
```

Tested on ten replies in seven languages (Hindi, Tamil, Telugu, Bengali, Gujarati, English, Marathi): all ten read correctly, about 3 seconds each on an M4 Pro. A reply that is not in her script is dropped. Its wording is machine-written and can be stiff; it never decides on its own.

Then set it in the app (System → Connections → Follow-up assistant: `http://127.0.0.1:8081/v1/chat/completions`), or with `PEHLI_LLM_URL`, `PEHLI_LLM_MODEL` and `PEHLI_LLM_KEY`. The audit log records for every answer whether the rules or the assistant decided it.

## Answering at any time: the WhatsApp assistant

A mother does not only answer check-ins: she writes when she is worried ("can I bathe the baby?", "my stitches hurt", "Tamil please"). A message that arrives when no check-in is waiting is answered by the local language model [BFR-FUP-13]:

- **Grounded.** It answers only from the postnatal guide in `internal/assistant/knowledge.go` (WHO postnatal care recommendations, 2022, and MoHFW Home-Based Newborn Care, in plain words, no medicine doses). A question the guide does not cover is "passed to the hospital team; your ASHA will help". The guide is a demonstration text: a hospital's clinicians must review it before real use.
- **Danger signs escalate.** If she describes a danger sign (heavy bleeding, fever, fits, a baby not feeding, yellow palms, low mood with thoughts of harm…) she is told to come in now or call the emergency number, and her ASHA gets an urgent task naming the sign, exactly as a "yes" in a check-in does. The model can only raise an alarm; nothing it says clears one.
- **Her language.** The reply is in her language and script; a reply in any other script is never sent. She can switch language by asking ("Tamil please"), and the follow-up continues in it.
- **Staff read it.** Each message and reply keeps an English rendering, shown under the conversation for an English-speaking nurse.
- **Without the model** (or if it fails) she is thanked once in her language and given the emergency number; staff read her messages on the Follow-up page.

No model is trained or fine-tuned: grounding a general multilingual model in a short, reviewable guide is safer for clinical advice than training one on unreviewed data, and the guide can be corrected without retraining. Replies take about 4 to 10 s on the demo laptop (Gemma 3 12B), well within WhatsApp expectations.

### Trying it on a real phone

WhatsApp needs to reach the webhook over HTTPS. For a demo, expose the local server with a tunnel and register its address in the Meta app:

```sh
cloudflared tunnel --url http://127.0.0.1:8787      # prints https://<random>.trycloudflare.com
# Meta app → WhatsApp → Configuration → Callback URL: https://<random>.trycloudflare.com/webhooks/whatsapp
```

Then start the demo with the WhatsApp variables above. The free Meta test number can message up to five verified phone numbers.

## The language on a call

Every call opens by naming its language: "This call is in हिन्दी. Press 1 to continue, or 9 to choose another language." Pressing 9 lists all fifteen languages, each named in its own voice ("हिंदी के लिए 1 दबाएँ", "தமிழுக்கு 6 ஐ அழுத்தவும்"…), in order of the number of speakers; she enters one or two keys. The question waiting to be asked is re-worded in the chosen language, and every later message and call uses it. In the web app's call simulator the same choice is the language selector on the simulated phone.
