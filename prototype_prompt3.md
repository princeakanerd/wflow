Build a mobile web prototype called Pehli Saans ("first breath"): a hands-free voice layer that lets a nurse in an Indian government labour room fill the WHO Labour Care Guide chart by speaking while her gloved hands are with the mother. One screen, one job: keep every labour chart complete and raise alarms on time.

Your users and their languages:
Staff nurses and ANMs in district hospitals and CHCs, each watching 3 to 6 women at once. They speak Hindi, Marathi, Bengali or Tamil mixed with English clinical words ("FHR", "os", "liquor", "meconium"). The room is loud. Her hands are gloved, so everything works by voice; touch is a fallback.

Screen and data (390px wide; 10:40 am, District Hospital Sitapur):
- Top: four bed tiles (name, cm, minutes since last heartbeat, status colour).
- Middle: the selected bed's chart (heartbeat line with 110–160 band, cervix dots, contraction bars, pulse/BP, liquor).
- Bottom: listening light, transcript, language picker, Network on/off toggle.
- Beds: 1 Sunita, 24, second baby, 5 cm at 08:00, heartbeat 136 at 10:10; 2 Rukhsana, 19, first baby, 5 cm at 09:50, heartbeat due; 3 Meena, 28, third baby, 7 cm at 09:30, heartbeat 142 at 10:20; 4 Pooja, 22, first baby, 6 cm since 05:30, heartbeat 138 at 10:05.

The voice flow, step by step:
1. Nurse says "Labour room shuru". App: "Chaar bed. Bed 2 ki dhadkan baaki." Listening stays on all shift.
2. Only speech starting with a bed number is acted on: "Bed teen, dhadkan ek sau chalis, teen contraction das minute mein, chaalis second." Chart updates; app says softly: "Bed 3: 140, teen, chaalis." Normal readings save after 3 seconds unless she says "nahi".
3. Several beds at once: "Bed ek aur chaar, dhadkan 138 aur 144" saves two entries.
4. Alert values need her "haan": "Bed teen, dhadkan ek sau chaar" gets "Bed 3: 104? Sahi?" On "haan", the tile turns red and a tone plays: "Bed 3, dhadkan 110 se kam. Doctor ko abhi bulaiye." "Doctor ko bata diya" logs the action. No action in 5 minutes: repeat the alert.
5. Corrections: "Nahi, ek sau chaudah" replaces that bed's last value and reads back. "Pichhla hatao" deletes the last entry.
6. Reminders: heartbeat 30 minutes old: "Bed 2, dhadkan ka samay." Cervix stuck beyond the guide's limit: "Bed 4, 6 cm par 5 ghante se zyada. Doctor ko dikhaiye."
7. Questions, answered only from chart data: "Kiski dhadkan baaki hai?" gets "Bed 2, 50 minute." "Bed chaar ka haal?" gets "6 cm, 5 ghante 10 minute, dhadkan 138." Anything else: "Yeh chart mein nahi hai."
8. Birth and handover: "Bed ek, baby hua, 10:52, ladka, roya" closes the chart. "Handover" speaks two lines per bed and shows a printable chart.

What the product says or shows back:
Fixed templates (max 12 words; Hindi, Marathi, Bengali, Tamil, English) in one phrases file, spoken softly by text-to-speech and shown under the transcript. Alerts are louder and red. Amber = awaiting "haan"; green tick = saved. It never diagnoses or orders treatment; it only states what the WHO guide flags.

Noise, accents, mixed languages and misheard input:
- Echo: pause the mic while the app speaks.
- Chatter: ignore speech without a bed number plus a reading or command.
- Numbers: accept "ek sau chalis", "one forty" or "140"; "chaar das mein" means 4 contractions in 10 minutes. Word map: dhadkan/FHR = heartbeat; munh/os/cervix = dilatation; paani saaf/hara/khoon wala = liquor clear/meconium/blood.
- Impossible values (heartbeat outside 50–220, cervix above 10 or below its last reading, over 7 contractions in 10 minutes): "Bed 3, 14? Phir boliye."
- Number confidence below 0.6: always ask "Sahi?" before saving.
- Two failures on one value: big number pad.
- No bed number but a measurement: "Kaunsa bed?" plus bed buttons.
- Mic blocked: "Mic nahi mil raha", tap screen.
- Network off: save locally, sync later.

Build details:
React and Tailwind, single page, state in localStorage. Speech-to-text: browser Web Speech API (continuous, interim results; hi-IN, mr-IN, bn-IN, ta-IN, en-IN), auto-restarted. A "type instead" box feeds the same pipeline. One LLM call per final utterance (temperature 0) returns only JSON: intent (record, confirm, reject, correct, undo, action_taken, query, birth, handover, other) and entries [{bed, fhr, dilatation_cm, contractions_per_10, contraction_sec, liquor, pulse, bp_sys, bp_dia, temp_c}]. Plain code does validation, saving, timers, replies and alert rules: heartbeat below 110 or 160+; contractions 2 or fewer, or over 5, per 10 minutes; pulse below 60 or 120+; BP 140/90+; temperature 37.5+; thick meconium or blood in liquor; cervix unchanged 6 h at 5 cm, 5 h at 6, 3 h at 7, 2.5 h at 8, 2 h at 9. High contrast, text 18px+, touch targets 56px+.
