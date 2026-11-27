package nlu

import (
	"bytes"
	"reflect"
	"testing"
)

func TestFeaturesIgnoreSpecificValues(t *testing.T) {
	// The classifier must not learn anything from a measurement's value.
	if !reflect.DeepEqual(Extract("bed 3 dhadkan 140", 1024), Extract("bed 5 dhadkan 104", 1024)) {
		t.Fatal("digits leaked into features")
	}
	if reflect.DeepEqual(Extract("bed 3 dhadkan 140", 1024), Extract("bed 3 ka haal", 1024)) {
		t.Fatal("different words produced identical features")
	}
	if len(Extract("", 1024)) != 0 {
		t.Fatal("empty text must have no features")
	}
}

func tiny() []Example {
	e := func(text, label string) Example { return Example{Text: text, Label: label, Family: label} }
	return []Example{
		e("bed 3 dhadkan 140", "command"), e("bed 2 pulse 90", "command"),
		e("dard ho raha hai", "ambient"), e("paani pilao", "ambient"),
		e("kiski dhadkan baaki hai", "query_due"), e("handover sunao", "handover"),
	}
}

func TestTrainIsDeterministicAndRoundTrips(t *testing.T) {
	cfg := TrainConfig{Buckets: 2048, Epochs: 20, LearningRate: 0.5, L2: 1e-6, Seed: 7, Version: "t"}
	a, b := Train(tiny(), cfg), Train(tiny(), cfg)
	wa, ma, err := a.Encode()
	if err != nil {
		t.Fatal(err)
	}
	wb, _, _ := b.Encode()
	if !bytes.Equal(wa, wb) {
		t.Fatal("training is not deterministic for a fixed seed")
	}
	back, err := Decode(wa, ma)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range tiny() {
		if got := back.Predict(e.Text).Label; got != e.Label {
			t.Errorf("%q: %s want %s", e.Text, got, e.Label)
		}
	}
	if _, err := Decode(wa[:100], ma); err == nil {
		t.Fatal("accepted truncated weights")
	}
}

func TestEvaluateSafetyRates(t *testing.T) {
	m := Train(tiny(), TrainConfig{Buckets: 2048, Epochs: 20, LearningRate: 0.5, Seed: 1})
	ev := Evaluate(m, tiny())
	if ev.Accuracy != 1 || ev.FalseActivation != 0 || ev.MissedCommand != 0 || ev.PerLabel["command"].Support != 2 {
		t.Fatalf("unexpected evaluation %+v", ev)
	}
}

func TestEmbeddedModel(t *testing.T) {
	m, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m.Labels, []string{"ambient", "command", "handover", "query_due"}) {
		t.Fatalf("unexpected labels %v", m.Labels)
	}
	cases := map[string]string{
		"kiski dhadkan baaki hai": "query_due", "दर्द बहुत हो रहा है": "ambient", "बेड तीन, धड़कन 140": "command",
		"handover sunao": "handover", "doctor ko bata diya": "command",
	}
	for text, want := range cases {
		if got := m.Predict(text); got.Label != want || got.ModelVersion == "" {
			t.Errorf("%q: %+v want %s", text, got, want)
		}
	}
}
