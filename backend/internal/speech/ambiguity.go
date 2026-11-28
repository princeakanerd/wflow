package speech

import (
	"strings"

	"golang.org/x/text/unicode/norm"

	"pehli-saans/backend/internal/ward"
)

// LowConfidence is a provisional threshold on a recogniser's own confidence
// scale. It only adds a read-back warning; it is not an accuracy guarantee
// and is not compared across providers [ASR-011].
const LowConfidence = 0.6

// Options describe how a transcript was produced.
type Options struct {
	// Speech is true when the text came from a recogniser rather than typing.
	Speech bool
	// Confidence is the recogniser's own score, if any. Missing confidence is
	// treated as unknown, never as high [MOD-009].
	Confidence *float64
	// Unvalidated marks speech in a language that has not passed the
	// recorded-speech release gate: every value is treated as low
	// confidence, so it is read back digit by digit and must be verified
	// [BFR-LNG-16].
	Unvalidated bool
}

// confusableWords are number words whose spoken forms are commonly confused
// (चार/चालीस, four/forty/fourteen …). Their presence in the transcript means
// the recogniser had to choose between close-sounding values.
var confusableWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`चार चालीस चौदह तीन तीस तेरह पाँच पचास पंद्रह छह साठ सोलह सात सत्तर सत्रह
		आठ अस्सी अठारह नौ नब्बे उन्नीस chaar char chalis chaalis chaudah teen tees terah paanch pachas pandrah
		chhah saath solah saat sattar satrah aath assi atharah nau nabbe unnees four forty fourteen three thirty
		thirteen five fifty fifteen six sixty sixteen seven seventy seventeen eight eighty eighteen nine ninety nineteen`) {
		confusableWords[norm.NFKC.String(w)] = true
	}
}

func spokeConfusableWord(raw string) bool {
	for _, t := range speechTokens.FindAllString(norm.NFKC.String(strings.ToLower(raw)), -1) {
		if confusableWords[t] {
			return true
		}
	}
	return false
}

var confusableFields = map[string]bool{"fhr": true, "pulse": true}

// annotate adds ambiguity records to a record command.
func annotate(cmd *Command, raw string, repairs []Repair, opts Options) {
	if cmd.Intent != "record" {
		return
	}
	lowConfidence := opts.Speech && (opts.Unvalidated || opts.Confidence == nil || *opts.Confidence < LowConfidence)
	confusable := spokeConfusableWord(raw) || lowConfidence
	for _, e := range cmd.Entries {
		if lowConfidence {
			code := "LOW_CONFIDENCE"
			switch {
			case opts.Unvalidated:
				code = "UNVALIDATED_LANGUAGE"
			case opts.Confidence == nil:
				code = "CONFIDENCE_UNKNOWN"
			}
			cmd.Ambiguities = append(cmd.Ambiguities, ward.Ambiguity{Bed: e.Bed, Code: code})
		}
		for _, o := range e.Observations {
			v, ok := o.Value.(float64)
			if !ok || !confusableFields[o.Field] || !confusable {
				continue
			}
			if alts := ward.ConfusableAlternatives(v); len(alts) > 0 {
				cmd.Ambiguities = append(cmd.Ambiguities, ward.Ambiguity{Bed: e.Bed, Field: o.Field,
					Code: "CONFUSABLE_NUMBER", Alternatives: alts})
			}
		}
		for _, r := range repairs {
			if r.Kind == "keyword" && len(cmd.Ambiguities) < 20 {
				cmd.Ambiguities = append(cmd.Ambiguities, ward.Ambiguity{Bed: e.Bed, Code: "KEYWORD_REPAIRED",
					Heard: truncate(r.Heard, 60)})
			}
		}
	}
	if len(cmd.Ambiguities) > 20 {
		cmd.Ambiguities = cmd.Ambiguities[:20]
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
