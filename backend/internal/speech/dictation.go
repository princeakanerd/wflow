package speech

import (
	"regexp"
	"strings"
)

// Dictation apps (Wispr Flow, the phone keyboard's microphone) and nurses
// who type write full sentences: "Bed No. 3: the FHR is 140 bpm", "बेड 3 की
// धड़कन 140 है", "Beds 1 and 4, FHR 138 and 144". The grammar reads short
// commands. The rules here bridge the two by dropping words that carry no
// value and by spelling one designation one way. They never touch a
// number: each rule removes or renames a word next to a number, so a value
// can only come from what was written, and the read-back still shows it
// before anything is saved [BFR-LNG-17].

// apostrophes straightens the curly apostrophes a dictation app writes.
var apostrophes = strings.NewReplacer("’", "'", "‘", "'")

// contraction expands English contractions before tokenising, so "that's
// correct" and "that is correct" are the same command.
var contraction = strings.NewReplacer(
	"that's", "that is", "it's", "it is", "who's", "who is", "what's", "what is",
	"isn't", "is not", "wasn't", "was not", "don't", "do not", "doesn't", "does not",
)

var (
	// "bed number 3", "bed no. 3", "bed # 3", "beds 1 and 4" → "bed 3".
	rxBedDesignation = regexp.MustCompile(`\bbeds? (?:(?:number|no|nambar|#) )?(\d)`)
	// "bed 3 : fhr 140": a colon after the bed is a comma; "10 : 30" stays.
	rxBedColon = regexp.MustCompile(`^(bed \d+(?: (?:aur|and) (?:bed )?\d+)*) :( \D|$)`)
	// "fhr is 140", "bp was 120/80", "dhadkan = 140" → "fhr 140".
	rxFieldCopula = regexp.MustCompile(`\b(fhr|fetal heart rate|heartbeat|dhadkan|pulse|bp|blood pressure|temperature|temp|cervix|os|dilation|dilatation|munh|duration|blood loss|weight|apgar) (?:is|was|are|of|=|:) (\d)`)
)

// expandContractions straightens apostrophes, then expands contractions.
func expandContractions(text string) string {
	return contraction.Replace(apostrophes.Replace(text))
}

// tidyDictation applies the designation and copula rules to normalised
// text.
func tidyDictation(text string) string {
	text = rxBedDesignation.ReplaceAllString(text, "bed $1")
	text = rxBedColon.ReplaceAllString(text, "$1 ,$2")
	text = rxFieldCopula.ReplaceAllString(text, "$1 $2")
	return strings.TrimSpace(text)
}

// readingFillers may stand before or after a reading without changing it:
// separators, conjunctions, Hindi postpositions after the bed ("bed 3 ki
// dhadkan") and the copula at the end ("… 140 hai"), and English articles.
var readingFillers = []string{",", "aur", "and", "ka", "ki", "ke", "hai", "hain", "the", "its", "her", "also"}
