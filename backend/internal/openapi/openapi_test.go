package openapi

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

type stamp struct{ time.Time }

func (s stamp) MarshalJSON() ([]byte, error) { return json.Marshal(s.Format(time.RFC3339)) }

type Ref struct {
	Session string `json:"sessionId"`
}

type Thing struct {
	Ref
	Name   string         `json:"name"`
	Note   *string        `json:"note,omitempty"`
	At     stamp          `json:"at"`
	Beds   map[int]string `json:"beds"`
	Hidden string         `json:"-"`
	Self   *Thing         `json:"self,omitempty"`
}

func TestSchemas(t *testing.T) {
	doc := Document(Info{Title: "t", Version: "1"}, []Op{
		{Method: "POST", Path: "/things/{id}", ID: "make", Tag: "x", Body: Thing{}, Response: map[string]any{"thing": Thing{}}},
	})
	schemas := doc["components"].(map[string]any)["schemas"].(map[string]any)
	resp := schemas["Thing"].(map[string]any)
	req := schemas["ThingRequest"].(map[string]any)
	props := resp["properties"].(map[string]any)
	if _, ok := props["sessionId"]; !ok {
		t.Fatal("embedded fields must be flattened")
	}
	if _, ok := props["Hidden"]; ok {
		t.Fatal(`json:"-" must be skipped`)
	}
	if !reflect.DeepEqual(props["at"], map[string]any{"type": "string", "format": "date-time"}) {
		t.Fatalf("custom marshaler: %v", props["at"])
	}
	if !reflect.DeepEqual(props["note"], map[string]any{"type": []string{"string", "null"}}) {
		t.Fatalf("nullable pointer: %v", props["note"])
	}
	if !reflect.DeepEqual(resp["required"], []string{"at", "beds", "name", "sessionId"}) {
		t.Fatalf("response required: %v", resp["required"])
	}
	if req["additionalProperties"] != false || req["required"] != nil {
		t.Fatalf("request variant must be closed and all-optional: %v", req)
	}
	op := doc["paths"].(map[string]any)["/things/{id}"].(map[string]any)["post"].(map[string]any)
	names := []string{}
	for _, p := range op["parameters"].([]any) {
		names = append(names, p.(map[string]any)["name"].(string))
	}
	if !reflect.DeepEqual(names, []string{"id", "X-Device-ID", "Idempotency-Key"}) {
		t.Fatalf("parameters: %v", names)
	}
	if _, err := Marshal(doc); err != nil {
		t.Fatal(err)
	}
}
