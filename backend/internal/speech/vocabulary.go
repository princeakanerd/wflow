package speech

// vocabularyPrompts bias Whisper-family recognisers toward labour-room terms
// and spellings [ASR-012].
//
// The prompts deliberately contain no numbers or example sentences. Measured
// on whisper large-v3-turbo, a prompt that contained the phrase
// "बेड तीन, धड़कन एक सौ चालीस" made the model copy the prompt's numbers and
// drop the spoken bed number. A prompt must never be able to supply a value.
var vocabularyPrompts = map[string]string{
	"hi": "बेड, धड़कन, एफएचआर, कॉन्ट्रैक्शन, सेकंड, सर्विक्स, सेंटीमीटर, बीपी, नाड़ी, तापमान, पानी साफ़, हरा पानी, डॉक्टर को बता दिया, हाँ, नहीं, पिछला हटाओ।",
	"en": "Bed, FHR, fetal heart rate, contractions, seconds, cervix, os, centimetres, BP, pulse, temperature, liquor clear, meconium, doctor informed, yes, no, undo last entry.",
}

// VocabularyPrompt returns the numbers-free biasing prompt for a locale.
func VocabularyPrompt(locale string) string { return vocabularyPrompts[ISOLanguage(locale)] }

// Prompt modes for Whisper-family engines. The default is chosen from the
// speech evaluation harness (cmd/speech-eval), not by assumption.
const (
	PromptNone       = "none"
	PromptVocabulary = "vocabulary"
)

// PromptFor returns the prompt to send for a mode and locale.
func PromptFor(mode, locale string) string {
	if mode == PromptVocabulary {
		return VocabularyPrompt(locale)
	}
	return ""
}
