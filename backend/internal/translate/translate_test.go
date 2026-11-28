package translate

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTranslateLabelsAndChecksNumbers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]string
		_ = json.NewDecoder(r.Body).Decode(&in)
		out := map[string]string{"hi-IN": "बेड 3 पर दर्द 140", "ta-IN": "பெட் 3 வலி 104"}[in["target"]]
		_ = json.NewEncoder(w).Encode(map[string]string{"translation": out})
	}))
	defer srv.Close()
	c := NewHTTP(srv.URL, 0)
	ok, err := Do(context.Background(), c, "Bed 3 pain, FHR 140", "en-IN", "hi-IN")
	if err != nil || !ok.MachineTranslated || !ok.NumbersPreserved {
		t.Fatalf("hindi: %+v %v", ok, err)
	}
	bad, _ := Do(context.Background(), c, "Bed 3 pain, FHR 140", "en-IN", "ta-IN")
	if bad.NumbersPreserved {
		t.Fatal("a translation that changes 140 to 104 must be flagged")
	}
	same, _ := Do(context.Background(), c, "x", "hi-IN", "hi-IN")
	if same.MachineTranslated || same.Engine != "identity" {
		t.Fatal("same-language is not a translation")
	}
	if _, err := Do(context.Background(), nil, "x", "en-IN", "hi-IN"); err == nil {
		t.Fatal("no translator must be an error")
	}
}
