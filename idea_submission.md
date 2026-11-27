# BolRegister: speak the register, don't type it

The problem: An Anganwadi worker has to record every child's weight, height, ration and home visit twice: once by tapping through many small boxes in the Poshan Tracker app, and again by hand in paper registers. Workers interviewed by BehanBox describe sore fingers, boxes that need several taps, close to an hour of entry every day, and no easy way to look back at the data they have uploaded.

Who has it, where and how often: Workers at 13.98 lakh Anganwadi centres, almost all women in villages and urban slums, serving 8.98 crore registered mothers and children. It happens every working day and is worst on growth-monitoring days, when children are weighed one after another. Many of these workers studied in regional-language schools and use low-cost phones on patchy networks, and unions in several states have protested against the app.

The voice-first product: BolRegister lets the worker speak her records instead of typing them. Like Wispr Flow, it works inside the apps she already has, so there is no new app for her to learn.
1. Weighing-day mode: the phone stays in her pocket while she works. She says each child's name and reading as she goes ("Pari, 9 kilo 200, lambai 74... ab Raju, 11 kilo"), and the app turns this into a separate entry for each child.
2. Her register is the dictionary: the speech model, based on AI4Bharat's Indian-language models, is tuned to the names on her own centre's list and the fields the app expects, much as Wispr Flow learns a user's own words. A language model then fills in each field.
3. Checks for impossible values, such as a sudden weight jump or a name that is not on her list, trigger one short spoken question.
4. It reads the entry back ("Pari, 9.2 kilo. Sahi hai?"). Once she says "haan", it fills the Poshan Tracker form and drafts the matching register line and monthly report. With no network, it stores the audio and syncs later.
5. Ask the register: she can ask questions such as "Is hafte kiska teeka baaki hai?" or "Kiska wajan do mahine se nahi badha?" and get a spoken answer, so her data helps her plan her week.

Why voice comes first: On weighing day both her hands are busy with the child and the scale, and she already reports to supervisors by talking. A 2025 study of over 1,000 health workers in 15 developing countries, including India, found dictation about four times faster than typing. General speech models still make many mistakes on Indian health conversations, but research shows that giving a model a known list of names reduces name errors by about a quarter to a half. BolRegister is not an app with voice added on: if you take the voice away, there is no product left.
