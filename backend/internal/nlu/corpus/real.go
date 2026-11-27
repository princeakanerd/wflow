package corpus

import "pehli-saans/backend/internal/nlu"

// Real returns transcripts produced by whisper large-v3-turbo from Piper's
// hi_IN-pratham-medium voice (27 Nov 2026), labelled by what was spoken.
// They are never used for training: they measure out-of-distribution
// behaviour on genuine recogniser errors [MOD-007].
func Real() []nlu.Example {
	rows := []struct{ text, label string }{
		{"बेड, तीन, धड़कन, एकसो चालीस", Record},
		{"बेड तीम, धरकन 140.", Record},
		{"बेड़ चार, धड़कन 104.", Record},
		{"बेड़ चार, धड़कन, एक सौचार.", Record},
		{"बेड़ चार, धड़कन, एक साचार.", Record},
		{"बेड एक, बीपी, एक सौचालीस बटा नब्बे।", Record},
		{"बेट एक, बीपी 140 बटा नब्वे", Record},
		{"बेरदो, धरकन 132.", Record},
		{"बेर दो, धड़कन 132।", Record},
		{"बेड, धड़कन, 140", Record},
		{"B5, नारी नबे", Record},
		{"बेर चह तापमान 27.5", Record},
		{"BID 1 BP 14092", Record},
		{"बेर तीन, धड़कन 140.", Record},
		{"बेड़ चार धरकन एक सो चार.", Record},
		{"बेड़ दो, तीन कॉन्ट्रैक्शन, दस मिनिट में, शाली सिकंड,", Record},
		{"बेड़ो, धड़कन, 132.", Record},
		{"बीप पाँच, नाड़ी नबे", Record},
		{"किसकी धड़कन बाकी है।", QueryDue},
		{"किसकी धड़कन बागी है।", QueryDue},
	}
	out := make([]nlu.Example, len(rows))
	for i, r := range rows {
		out[i] = nlu.Example{Text: r.text, Label: Coarse(r.label), Family: "real", Kind: r.label}
	}
	return out
}
