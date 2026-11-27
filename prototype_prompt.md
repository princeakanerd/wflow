Build a mobile web prototype called BolRegister: a floating voice bar over a mock government app that lets an Anganwadi worker in India record children's growth by speaking, not typing. One screen, one job: weighing day.

Your users and their languages:
Anganwadi workers: women aged 25 to 55 in villages who use WhatsApp but find typing and English forms hard. They speak Hindi, Marathi or Bengali with regional accents, mixing in English words. The centre is noisy and her hands are busy, so everything works by voice; tapping is a fallback.

Screen and data (390px wide; today is Monday):
- Top: a mock "Poshan Tracker – Growth Monitoring" form (Anganwadi Centre Rampur-2), one row per child: name, age, last weight, today's weight, height, ration tick, status chip.
- Bottom: a fixed BolRegister bar: 72px mic button, live transcript, language picker (Hindi, Marathi, Bengali, English) and a Network on/off toggle.
- Children (age in months, last weight): Pari 18, 9.0 kg; Parul 20, 9.6 kg; Raju 30, 11.4 kg; Sneha 26, 10.2 kg; Imran 14, 8.1 kg; Kavya 9, 7.4 kg, measles vaccine due Wednesday; Mohit 36, 12.0 kg, vitamin A due Friday; Fatima 24, 10.1 kg, unchanged for two months.

The voice flow, step by step:
1. She taps the mic or says "shuru karo". App: "Weighing shuru. Naam aur wajan boliye." Listening continues until she says "bas".
2. She: "Pari, nau kilo do sau, lambai chauhattar." Pari's row fills (9.2 kg, 74 cm) and turns amber. App: "Pari, 9.2 kilo, 74 centimetre. Sahi?"
3. She: "haan". The row turns green and a chime plays. App: "Theek. Agla." Yes words: haan, sahi, theek, ho, hoy, hyan, yes. No words: nahi, nako, na, no. A yes confirms all amber rows from the last question. If she stays silent, rows stay amber; she can confirm later ("Pari sahi").
4. Two children at once: "Raju gyarah kilo, Sneha saadhe das." Fill both, ask once: "Raju 11 kilo, Sneha 10.5 kilo. Dono sahi?"
5. Corrections: "Nahi" alone gets "Kya badlun?" "Nahi, Sneha das kilo" fixes only Sneha's value and asks again. "Pichhla hatao" removes the last saved entry.
6. Ration: "Pari ko ration diya" ticks her ration box. App: "Pari, ration diya."
7. Ask the register (two questions only): "Is hafte kiska teeka hai?" App: "Kavya ka khasra teeka Budhvaar, Mohit ka Vitamin A Shukravaar." "Kiska wajan nahi badha?" App: "Fatima, do mahine se 10.1 kilo." Also show answers as a card, using only app data. Anything else: "Yeh abhi nahi bata sakti."
8. "Bas, ho gaya". App: "Aaj {saved} bachchon ka wajan hua. Baaki: {names}. Bhej doon?" On yes: "Poshan Tracker mein bhej diya." Network off: say "Network aate hi bhejungi" and send when it returns.

What the product says or shows back:
Replies are fixed templates of at most 12 words in one phrases file (Hindi, Marathi, Bengali, English), spoken by browser text-to-speech in the chosen language and shown under the transcript. Amber means awaiting her yes; green with a tick means saved.

Noise, accents, mixed languages and misheard input:
- Echo: pause the mic while the app speaks.
- Numbers: accept digits or number words in all four languages, and fractions: sawa = +0.25, saadhe = +0.5, paune = −0.25. "nau kilo do sau" = 9.2 kg. A number after "lambai" or "height" is height in cm.
- Names: speech may arrive in Devanagari or Bengali script. Romanise, then fuzzy-match against the roster (phonetic match, edit distance up to 2). Two close matches: "Pari ya Parul?" No match: "Yeh naam list mein nahi hai," plus roster chips to tap.
- Missing field: ask only for it: "Pari ki lambai?"
- Impossible value: weight outside 2–25 kg, height outside 45–120 cm, or a change over 1.5 kg from last month: "Pichhle mahine 9 kilo tha. 12 sahi hai?"
- Chatter: ignore anything without a roster name, number or command word.
- Noise: if the transcript is empty or confidence is below 0.5, say "Shor zyada hai, phone paas laaiye." After two failures on one field, show a large number keypad for it.
- Mic blocked or unsupported: show "Mic nahi mil raha" and open the type box.
- Never save anything without a yes.

Build details:
React and Tailwind, single page, state in localStorage. Speech-to-text: browser Web Speech API (continuous, interim results), language from the picker (hi-IN, mr-IN, bn-IN, en-IN), auto-restarted if it stops mid-session. A "type instead" box feeds the same pipeline. One LLM call per final utterance (temperature 0) returns only JSON: intent (entry, confirm, reject, correct, undo, ration, query, finish, other) and entries [{name_heard in Latin script, weight_kg, height_cm}], using the number rules above. Plain code then does name matching, range checks, saving and replies. High contrast, text 18px+, touch targets 56px+.
