// Package openapi builds an OpenAPI 3.1 description from the same route table
// and Go types the HTTP handlers use, so the contract cannot drift from the
// code [BFR-NXT-02].
package openapi

import (
	"encoding"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"sort"
	"strings"
)

// Param is a query, path or header parameter.
type Param struct {
	Name        string
	In          string // query, path or header
	Description string
	Required    bool
	Schema      map[string]any // defaults to {"type": "string"}
}

// Op documents one route.
type Op struct {
	Method, Path string
	ID, Summary  string
	Tag          string
	Description  string
	// Public routes need no bearer token.
	Public bool
	// Body is a zero value of the JSON request type; nil means no body.
	Body any
	// LenientBody documents Body with the response-style (open) schema,
	// for bodies decoded without rejecting unknown fields.
	LenientBody bool
	// BodyMedia overrides the request media type (for example audio/wav).
	BodyMedia string
	Query     []Param
	// Status is the success status; zero means 200.
	Status int
	// Response is a zero value of the success type, or a map[string]any whose
	// values are zero values of each property's type. nil means an object
	// whose shape is described in Description.
	Response      any
	ResponseMedia string
	// NoBody marks a success response without content (e.g. 101).
	NoBody bool
}

// Info is the document header.
type Info struct {
	Title, Version, Description string
}

// Document returns the OpenAPI document for ops.
func Document(info Info, ops []Op) map[string]any {
	g := &generator{components: map[string]any{}, names: map[variant]string{}}
	g.components["Error"] = map[string]any{
		"type": "object", "required": []string{"error"},
		"properties": map[string]any{
			"error": map[string]any{"type": "object", "required": []string{"code", "message"},
				"properties": map[string]any{
					"code":    map[string]any{"type": "string", "description": "Stable machine-readable code."},
					"message": map[string]any{"type": "string", "description": "Plain-language explanation."},
				}},
			"requestId": map[string]any{"type": "string"},
		},
	}
	paths := map[string]any{}
	for _, op := range ops {
		item, _ := paths[op.Path].(map[string]any)
		if item == nil {
			item = map[string]any{}
			paths[op.Path] = item
		}
		item[strings.ToLower(op.Method)] = g.operation(op)
	}
	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{"title": info.Title, "version": info.Version, "description": info.Description,
			"license": map[string]any{"name": "Proprietary (hackathon prototype)"}},
		"servers": []any{map[string]any{"url": "http://127.0.0.1:8787", "description": "Local demo"}},
		"paths":   paths,
		"components": map[string]any{
			"schemas": g.components,
			"securitySchemes": map[string]any{"bearer": map[string]any{"type": "http", "scheme": "bearer",
				"description": "Per-clinician token from PEHLI_*_TOKEN. Loopback demo mode needs none."}},
		},
		"security": []any{map[string]any{"bearer": []string{}}},
		"tags":     tags(ops),
	}
}

// Marshal renders a document with stable key order and a trailing newline.
func Marshal(doc map[string]any) ([]byte, error) {
	out, err := json.MarshalIndent(doc, "", "  ")
	return append(out, '\n'), err
}

var pathParam = regexp.MustCompile(`\{([^}]+)\}`)

func tags(ops []Op) []any {
	seen := map[string]bool{}
	var names []string
	for _, op := range ops {
		if !seen[op.Tag] {
			seen[op.Tag] = true
			names = append(names, op.Tag)
		}
	}
	sort.Strings(names)
	out := []any{}
	for _, n := range names {
		out = append(out, map[string]any{"name": n})
	}
	return out
}

type generator struct {
	components map[string]any
	names      map[variant]string
}

// variant separates a type's request schema (closed, all optional) from its
// response schema (open, non-omitempty fields required).
type variant struct {
	t       reflect.Type
	request bool
}

func (g *generator) operation(op Op) map[string]any {
	o := map[string]any{"operationId": op.ID, "summary": op.Summary, "tags": []string{op.Tag}}
	if op.Description != "" {
		o["description"] = op.Description
	}
	if op.Public {
		o["security"] = []any{}
	}
	params := []any{}
	for _, m := range pathParam.FindAllStringSubmatch(op.Path, -1) {
		params = append(params, map[string]any{"name": m[1], "in": "path", "required": true,
			"schema": map[string]any{"type": "string", "pattern": idPattern}})
	}
	for _, p := range op.Query {
		in := p.In
		if in == "" {
			in = "query"
		}
		schema := p.Schema
		if schema == nil {
			schema = map[string]any{"type": "string"}
		}
		param := map[string]any{"name": p.Name, "in": in, "required": p.Required, "schema": schema}
		if p.Description != "" {
			param["description"] = p.Description
		}
		params = append(params, param)
	}
	if !op.Public {
		params = append(params, map[string]any{"name": "X-Device-ID", "in": "header", "required": false,
			"description": "Recording device or session; recorded on proposals and audit rows separately from the clinician.",
			"schema":      map[string]any{"type": "string", "pattern": idPattern}})
	}
	if op.Method == "POST" && !op.Public {
		params = append(params, map[string]any{"name": "Idempotency-Key", "in": "header", "required": false,
			"description": "Retrying with the same key returns the first response instead of repeating a write.",
			"schema":      map[string]any{"type": "string", "pattern": idPattern}})
	}
	if len(params) > 0 {
		o["parameters"] = params
	}
	switch {
	case op.BodyMedia != "":
		o["requestBody"] = map[string]any{"required": true, "content": map[string]any{
			op.BodyMedia: map[string]any{"schema": map[string]any{"type": "string", "contentMediaType": op.BodyMedia}}}}
	case op.Body != nil:
		schema := g.value(reflect.ValueOf(op.Body), !op.LenientBody)
		o["requestBody"] = map[string]any{"required": true,
			"content": map[string]any{"application/json": map[string]any{"schema": schema}}}
	}
	status := op.Status
	if status == 0 {
		status = 200
	}
	media := op.ResponseMedia
	if media == "" {
		media = "application/json"
	}
	var schema map[string]any
	switch {
	case media != "application/json":
		schema = map[string]any{"type": "string", "contentMediaType": media}
	case op.Response == nil:
		schema = map[string]any{"type": "object"}
	default:
		schema = g.value(reflect.ValueOf(op.Response), false)
	}
	success := map[string]any{"description": "Success.", "content": map[string]any{media: map[string]any{"schema": schema}}}
	if op.NoBody {
		success = map[string]any{"description": http.StatusText(status) + "."}
	}
	o["responses"] = map[string]any{
		fmt.Sprint(status): success,
		"default": map[string]any{"description": "A structured error.", "content": map[string]any{
			"application/json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/Error"}}}},
	}
	return o
}

const idPattern = `^[A-Za-z0-9][A-Za-z0-9._:-]{0,99}$`

// value describes a Go value. A map[string]any lists properties by example;
// anything else is described by its type.
func (g *generator) value(v reflect.Value, request bool) map[string]any {
	if v.IsValid() && v.Kind() == reflect.Map && v.Type().Key().Kind() == reflect.String &&
		v.Type().Elem().Kind() == reflect.Interface && v.Len() > 0 {
		props := map[string]any{}
		var required []string
		for _, k := range v.MapKeys() {
			props[k.String()] = g.value(v.MapIndex(k).Elem(), request)
			required = append(required, k.String())
		}
		sort.Strings(required)
		return map[string]any{"type": "object", "properties": props, "required": required}
	}
	if !v.IsValid() {
		return map[string]any{}
	}
	return g.schema(v.Type(), request)
}

var (
	jsonMarshaler = reflect.TypeFor[json.Marshaler]()
	textMarshaler = reflect.TypeFor[encoding.TextMarshaler]()
	rawMessage    = reflect.TypeFor[json.RawMessage]()
)

func (g *generator) schema(t reflect.Type, request bool) map[string]any {
	if t == rawMessage {
		return map[string]any{"description": "Any JSON value."}
	}
	if t.Implements(jsonMarshaler) || t.Implements(textMarshaler) {
		// Custom encodings in this module are timestamps.
		return map[string]any{"type": "string", "format": "date-time"}
	}
	switch t.Kind() {
	case reflect.Pointer:
		s := g.schema(t.Elem(), request)
		if ref, ok := s["$ref"]; ok {
			return map[string]any{"oneOf": []any{map[string]any{"$ref": ref}, map[string]any{"type": "null"}}}
		}
		out := map[string]any{}
		for k, v := range s {
			out[k] = v
		}
		if typ, ok := s["type"].(string); ok {
			out["type"] = []string{typ, "null"}
		}
		return out
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return map[string]any{"type": "integer"}
	case reflect.Float32, reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Interface:
		return map[string]any{}
	case reflect.Slice, reflect.Array:
		if t.Elem().Kind() == reflect.Uint8 {
			return map[string]any{"type": "string", "contentEncoding": "base64"}
		}
		return map[string]any{"type": "array", "items": g.schema(t.Elem(), request)}
	case reflect.Map:
		s := map[string]any{"type": "object", "additionalProperties": g.schema(t.Elem(), request)}
		if k := t.Key().Kind(); k >= reflect.Int && k <= reflect.Uint64 {
			s["propertyNames"] = map[string]any{"pattern": "^[0-9]+$"}
		}
		return s
	case reflect.Struct:
		return g.object(t, request)
	}
	return map[string]any{}
}

// object registers a named struct as a component and returns a reference.
// Request and response variants differ only in additionalProperties, so a
// request type gets its own component.
func (g *generator) object(t reflect.Type, request bool) map[string]any {
	if t.Name() == "" {
		return g.inline(t, request)
	}
	key := variant{t, request}
	name, ok := g.names[key]
	if !ok {
		name = componentName(key, g.names)
		g.names[key] = name
		g.components[name] = map[string]any{} // placeholder for recursion
		g.components[name] = g.inline(t, request)
	}
	return map[string]any{"$ref": "#/components/schemas/" + name}
}

func componentName(v variant, taken map[variant]string) string {
	name := v.t.Name()
	if v.request && !strings.HasSuffix(name, "Input") {
		name += "Request"
	}
	for other, n := range taken {
		if n == name && other != v {
			pkg := v.t.PkgPath()
			pkg = pkg[strings.LastIndex(pkg, "/")+1:]
			return strings.ToUpper(pkg[:1]) + pkg[1:] + name
		}
	}
	return name
}

func (g *generator) inline(t reflect.Type, request bool) map[string]any {
	props := map[string]any{}
	var required []string
	g.fields(t, request, props, &required)
	s := map[string]any{"type": "object", "properties": props}
	if request {
		// input.Decode rejects unknown fields.
		s["additionalProperties"] = false
	}
	if len(required) > 0 {
		sort.Strings(required)
		s["required"] = required
	}
	return s
}

func (g *generator) fields(t reflect.Type, request bool, props map[string]any, required *[]string) {
	for i := range t.NumField() {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		if tag == "-" || !f.IsExported() && !f.Anonymous {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		if f.Anonymous && name == "" {
			et := f.Type
			if et.Kind() == reflect.Pointer {
				et = et.Elem()
			}
			if et.Kind() == reflect.Struct {
				g.fields(et, request, props, required)
				continue
			}
		}
		if name == "" {
			name = f.Name
		}
		props[name] = g.schema(f.Type, request)
		omit := strings.Contains(opts, "omitempty") || strings.Contains(opts, "omitzero")
		// Responses always carry non-omitempty fields; requests treat every
		// field as optional because missing fields decode to zero values
		// that the domain then validates.
		if !request && !omit {
			*required = append(*required, name)
		}
	}
}
