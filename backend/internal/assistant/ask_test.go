package assistant

import "testing"

func TestAnswersRepeatOnlyTheChartsNumbers(t *testing.T) {
	chart := "Bed 3, Meena. FHR 140, 20 min ago. BP 120/80 at 10:20."
	for answer, ok := range map[string]bool{
		"Meena in bed 3: heart rate 140, 20 minutes ago.": true,
		"BP 120/80 at 10:20.":                             true,
		"Her BP was 120.":                                 true, // part of 120/80
		"Heart rate 144.":                                 false,
		"मीना, बेड ३, धड़कन १४०।":                         true,  // Devanagari digits are checked too
		"मीना, बेड ३, धड़कन १४४।":                         false, // and caught
		"Last checked at 10:25.":                          false,
	} {
		if got := NumbersFrom(answer, chart); got != ok {
			t.Errorf("%q: %v, want %v", answer, got, ok)
		}
	}
}
