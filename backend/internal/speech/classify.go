package speech

import (
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"

	"pehli-saans/backend/internal/nlu"
	"pehli-saans/backend/internal/ward"
)

// Thresholds for acting on the classifier. Read-only answers need high
// certainty because they speak to the room; asking to repeat is cheap.
const (
	readOnlyThreshold = 0.85
	repeatThreshold   = 0.6
	// confidentRepeat lets the model ask to repeat without a lexical anchor.
	confidentRepeat = 0.9
)

// anchorWords are clinical or command words. Asking a nurse to repeat needs
// lexical evidence that she addressed the system, not only a model score:
// unseen chatter otherwise draws needless prompts.
var anchorWords = map[string]bool{
	"bed": true, "fhr": true, "dhadkan": true, "heartbeat": true, "pulse": true, "bp": true, "temperature": true,
	"temp": true, "os": true, "cervix": true, "munh": true, "contraction": true, "contractions": true, "second": true,
	"liquor": true, "haan": true, "nahi": true, "sahi": true, "yes": true, "no": true, "cancel": true,
	"doctor": true, "hatao": true, "undo": true, "entry": true, "confirm": true, "galat": true,
}

// everydayNumberWords double as common words: "do" (give, 2) and "ek" (a, 1).
// Alone they are not evidence that a measurement was spoken.
var everydayNumberWords = map[string]bool{"do": true, "दो": true, "ek": true, "एक": true}

func hasAnchor(raw, normalized string) bool {
	for _, t := range strings.Fields(normalized) {
		if anchorWords[t] {
			return true
		}
	}
	for _, t := range speechTokens.FindAllString(norm.NFKC.String(strings.ToLower(raw)), -1) {
		if _, isNumber := wordNumber(t); isNumber && !everydayNumberWords[t] {
			return true
		}
	}
	return false
}

// rxSpeculative marks questions about hypothetical values. Such utterances
// are never commands, whatever the classifier thinks [AC-022, QRY-009].
var rxSpeculative = regexp.MustCompile(`(?:^|\s)(?:agar|अगर|if|maybe|perhaps|shayad|शायद|suppose|maan lo|मान लो|` +
	`dangerous|खतरनाक|normal|नॉर्मल|kitni honi|कितनी होनी|kitna hota|कितना होता|ho toh|ho to|हो तो)(?:\s|$)`)

// classify decides how to respond to an utterance the grammar could not
// parse. It can return a read-only intent, a request to repeat, or leave it
// as ignored chatter. It never returns a write intent.
func classify(raw, normalized string, model *nlu.Model) Command {
	if rxSpeculative.MatchString(normalized) || rxSpeculative.MatchString(raw) || model == nil {
		return Command{Intent: "other"}
	}
	p := model.Predict(raw)
	cmd := Command{Intent: "other", Classifier: &p}
	switch {
	case p.Label == "query_due" && p.Probability >= readOnlyThreshold:
		cmd.Intent = "due"
	case p.Label == "handover" && p.Probability >= readOnlyThreshold:
		cmd.Intent = "handover"
	case p.Label == "command" && !strings.HasSuffix(strings.TrimSpace(raw), "?") &&
		(p.Probability >= confidentRepeat || p.Probability >= repeatThreshold && hasAnchor(raw, normalized)):
		cmd.Intent, cmd.Code = "clarify", "REPEAT_COMMAND"
	}
	return cmd
}

func defaultModel() *nlu.Model {
	m, err := nlu.Default()
	if err != nil {
		return nil
	}
	return m
}

// InterpretUsing is InterpretWith with an explicit classifier model, used by
// the trainer to evaluate a freshly trained model through the full policy.
func InterpretUsing(raw string, captured ward.Instant, opts Options, model *nlu.Model) Command {
	return interpret(raw, captured, opts, model)
}
