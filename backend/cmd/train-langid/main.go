// Command train-langid trains the same-script language identifier used by
// internal/langid [BFR-LNG-10]. The corpus is generated from text the
// project already owns (i18n catalogues, grammar vocabularies, CLDR number
// words, scripted cases), so training is local, deterministic and takes
// seconds on one CPU core.
package main

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"pehli-saans/backend/internal/evaluation"
	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/langid"
	"pehli-saans/backend/internal/nlu"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/speech/lang"
)

// Labels are the languages that share a script with another.
var labels = []string{"hi-IN", "mr-IN", "ne-IN", "bn-IN", "as-IN", "ur-IN", "sd-IN", "en-IN"}

var verbs = regexp.MustCompile(`%(\[\d+\])?[a-z]`)

func catalogueText(locale string, rng *rand.Rand) []string {
	c := i18n.Get(locale)
	var out []string
	add := func(m map[string]string) {
		for _, v := range m {
			v = verbs.ReplaceAllStringFunc(v, func(string) string { return fmt.Sprint(rng.Intn(150)) })
			if strings.TrimSpace(v) != "" {
				out = append(out, v)
			}
		}
	}
	for _, m := range []map[string]string{c.Messages, c.Labels, c.Alerts, c.Stages, c.StageShort, c.Fields, c.Liquor} {
		add(m)
	}
	return out
}

// functionWords are each language's most frequent grammatical words, so the
// model learns grammar, not only clinical vocabulary, and copes with prose.
var functionWords = map[string]string{
	"hi-IN": "है हैं था थी थे नहीं और का की के में से को पर यह वह भी तो कि जो कर रहा रही गया गई हुआ होता होती बहुत अब फिर लेकिन क्योंकि",
	"mr-IN": "आहे आहेत होते होता होती नाही आणि चा ची चे ला मध्ये ने हे ते पण की जे करत गेला गेली झाले झाला खूप आता नंतर परंतु कारण",
	"bn-IN": "এবং হয় হয়েছে ছিল না এই সেই যে কি করে থেকে জন্য সঙ্গে তার এর কিন্তু কারণ খুব এখন পরে আর ও",
	"as-IN": "আৰু হয় হৈছে আছিল নহয় এই সেই যে কি কৰি পৰা বাবে সৈতে তাৰ ইয়াৰ কিন্তু কাৰণ বহুত এতিয়া পিছত",
	"en-IN": "the is are was were and of to in for with on this that it be has have not but because very now then after",
	"ne-IN": "छ छन् थियो थिए होइन र मा ले लाई बाट यो त्यो पनि त जुन गर्दै गरेको भयो भएको धेरै फेरि तर किनभने हुन्छ गर्नुहोस् तपाईं हामी",
	"ur-IN": "ہے ہیں تھا تھی تھے نہیں اور کا کی کے میں سے کو پر یہ وہ بھی تو کہ جو کر رہا رہی گیا ہوا بہت اب پھر لیکن کیونکہ",
	"sd-IN": "آهي آهن هو هئي هئا نه ۽ جو جي جا ۾ کان کي تي هي اهو به ته جيڪو ڪري رهيو رهي ويو ٿيو تمام هاڻي وري پر ڇاڪاڻ",
}

var romanHindiFunction = strings.Fields("hai hain tha thi nahi aur ka ki ke mein se ko par yeh woh bhi toh ki jo kar raha rahi gaya hua bahut ab phir lekin kyunki")

// generated returns command-like utterances built from vocabulary and numbers.
func generated(locale string, rng *rand.Rand, n int) []string {
	var words, nums []string
	switch locale {
	case "en-IN":
		words = strings.Fields("bed fhr heartbeat pulse bp temperature cervix centimetres contractions minutes seconds liquor clear yes correct no wrong who is due handover doctor informed undo last entry status point over")
		nums = strings.Fields("one two three four five six seven eight nine ten forty ninety hundred one-forty thirty-seven twenty")
	case "hi-IN":
		for i := 0; i < 100; i++ {
			dev, roman := speech.NumberWords(i)
			nums = append(nums, dev, roman, "ek sau "+roman, "एक सौ "+dev)
		}
		words = strings.Fields("बेड धड़कन नाड़ी बीपी तापमान सर्विक्स सेंटीमीटर संकुचन मिनट सेकंड पानी साफ़ हाँ सही है नहीं गलत किसकी बाकी हैंडओवर डॉक्टर को बता दिया पिछला हटाओ हाल दशमलव बटा और में " +
			"bed dhadkan naadi bp taapmaan cervix contraction minute mein paani saaf haan sahi hai nahi galat kiski baaki handover doctor ko bata diya pichhla hatao ka haal bata aur")
	default:
		l := lang.Get(locale)
		for _, p := range l.KeywordPhrases() {
			words = append(words, p)
		}
		for i := 0; i < 200; i++ {
			nums = append(nums, l.Number(rng.Intn(200)))
		}
	}
	fw := strings.Fields(functionWords[locale])
	if locale == "hi-IN" {
		// Romanised Hindi shares the Latin script with English.
		fw = append(fw, romanHindiFunction...)
	}
	out := make([]string, 0, n)
	for range n {
		k := 2 + rng.Intn(5)
		parts := make([]string, k)
		for i := range parts {
			switch rng.Intn(4) {
			case 0:
				parts[i] = nums[rng.Intn(len(nums))]
			case 1:
				parts[i] = fw[rng.Intn(len(fw))]
			default:
				parts[i] = words[rng.Intn(len(words))]
			}
		}
		out = append(out, strings.Join(parts, " "))
	}
	return out
}

func casesText(locale string) []string {
	var out []string
	cases := evaluation.LanguageCases(locale)
	if locale == "hi-IN" || locale == "en-IN" {
		cases = evaluation.Cases()
	}
	for _, c := range cases {
		if c.Locale == locale {
			out = append(out, c.Text)
		}
	}
	return out
}

func main() {
	seed := flag.Int64("seed", 20261128, "random seed")
	perLabel := flag.Int("generated", 1500, "generated utterances per language")
	out := flag.String("out", "internal/langid/model", "model directory")
	report := flag.String("report", "docs/LANGID_MODEL.md", "report")
	flag.Parse()
	started := time.Now()
	rng := rand.New(rand.NewSource(*seed))
	var train, test []nlu.Example
	for _, l := range labels {
		for _, t := range generated(l, rng, *perLabel) {
			train = append(train, nlu.Example{Text: t, Label: l, Family: "generated"})
		}
		for _, t := range casesText(l) {
			train = append(train, nlu.Example{Text: t, Label: l, Family: "cases"})
		}
		// Catalogue sentences are natural clinical prose the generator never
		// produced: they are the held-out test of generalisation.
		for _, t := range catalogueText(l, rng) {
			test = append(test, nlu.Example{Text: t, Label: l, Family: "catalogue"})
		}
	}
	rng.Shuffle(len(train), func(i, j int) { train[i], train[j] = train[j], train[i] })
	cfg := nlu.TrainConfig{Buckets: 1 << 14, Epochs: 10, LearningRate: 0.5, L2: 1e-6, Seed: *seed, Version: "langid-1"}
	model := nlu.Train(train, cfg)
	ev := nlu.Evaluate(model, test)
	model.Metrics = map[string]any{"train": len(train), "heldOut": len(test), "heldOutAccuracy": ev.Accuracy}
	w, m, err := model.Encode()
	if err == nil {
		err = os.MkdirAll(*out, 0o755)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(*out, "langid.bin"), w, 0o644)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(*out, "langid.json"), m, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "train-langid:", err)
		os.Exit(1)
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	var b strings.Builder
	fmt.Fprintf(&b, "# Language identification model\n\nGenerated by `make train-langid`. The script of a transcript decides its language outright for Telugu, Gujarati, Kannada, Malayalam, Punjabi, Odia, Tamil and Urdu. This model separates only the languages that share a script: %s. It is the same pure-Go logistic regression over character and word n-grams as the utterance classifier, %d hashed features.\n\n",
		strings.Join(labels, ", "), cfg.Buckets)
	fmt.Fprintf(&b, "Training used %d generated utterances and scripted cases. The held-out test is %d catalogue sentences: natural clinical prose the generator never produced. Bare-model held-out accuracy: %.1f%%.\n\n| Language | Precision | Recall | F1 | Held-out sentences |\n|---|---|---|---|---|\n",
		len(train), len(test), 100*ev.Accuracy)
	ls := append([]string(nil), labels...)
	sort.Strings(ls)
	for _, l := range ls {
		s := ev.PerLabel[l]
		fmt.Fprintf(&b, "| %s | %.2f | %.2f | %.2f | %d |\n", l, s.Precision, s.Recall, s.F1, s.Support)
	}
	// The deployed pipeline adds script and letter rules and abstains when
	// unsure; score that, not the bare model.
	type tally struct{ n, committed, right int }
	per := map[string]*tally{}
	all := &tally{}
	for _, e := range test {
		t := per[e.Label]
		if t == nil {
			t = &tally{}
			per[e.Label] = t
		}
		r := langid.DetectWith(model, e.Text)
		for _, x := range []*tally{t, all} {
			x.n++
			if !r.Uncertain {
				x.committed++
				if r.Locale == e.Label {
					x.right++
				}
			}
		}
	}
	fmt.Fprintf(&b, "\n**Deployed pipeline** (script and letter rules, abstaining below %.0f%%): it commits on %.0f%% of held-out sentences and is right on **%.1f%%** of those; the rest keep the nurse's chosen language.\n\n| Language | Committed | Right when committed |\n|---|---|---|\n",
		100*langid.MinConfidence, 100*float64(all.committed)/float64(all.n), 100*float64(all.right)/float64(max(all.committed, 1)))
	for _, l := range ls {
		t := per[l]
		fmt.Fprintf(&b, "| %s | %d/%d | %.0f%% |\n", l, t.committed, t.n, 100*float64(t.right)/float64(max(t.committed, 1)))
	}
	model.Metrics.(map[string]any)["pipelineCommitted"] = float64(all.committed) / float64(all.n)
	model.Metrics.(map[string]any)["pipelinePrecision"] = float64(all.right) / float64(max(all.committed, 1))
	b.WriteString("\nShort phrases can be valid in two languages (\"बेड चार\" is Hindi and Marathi), so `langid.Detect` marks a same-script guess below 75% confidence as uncertain and the service then keeps the nurse's chosen language.\n\n## Examples\n\n| Text | Detected | Confidence | Method |\n|---|---|---|---|\n")
	for _, t := range []string{"बेड तीन, धड़कन एक सौ चालीस", "बेड तीन, बाळाचे ठोके एकशे चाळीस", "চার নম্বর বেড, হৃদস্পন্দন একশো চল্লিশ",
		"কেঁচুৱাৰ হৃদস্পন্দন ১৪০", "bed teen dhadkan ek sau chaar", "Bed three, FHR one forty", "బెడ్ మూడు, గుండె చప్పుడు నూట నలభై",
		"ਬੈੱਡ ਤਿੰਨ, ਧੜਕਣ ਇੱਕ ਸੌ ਚਾਲੀ", "بیڈ تین، دھڑکن ایک سو چالیس", "बेड चार"} {
		r := langid.DetectWith(model, t) // the model just trained, not the embedded one
		fmt.Fprintf(&b, "| %s | %s | %.2f | %s |\n", t, r.Locale, r.Confidence, r.Method)
	}
	fmt.Fprintf(&b, "\n## Training resources\n\n%.1f s wall time, single-threaded, %.0f MB obtained from the OS, no GPU or network. `make train-langid` reproduces the embedded model byte for byte.\n",
		time.Since(started).Seconds(), float64(mem.Sys)/(1<<20))
	w, m, err = model.Encode()
	if err == nil {
		err = os.WriteFile(filepath.Join(*out, "langid.json"), m, 0o644)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(*out, "langid.bin"), w, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "train-langid:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*report, []byte(b.String()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "train-langid:", err)
		os.Exit(1)
	}
	fmt.Printf("train %d, held-out %d: accuracy %.3f\n", len(train), len(test), ev.Accuracy)
}
