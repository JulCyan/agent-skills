package syncer

import (
	"encoding/json"
	"testing"
)

func TestStrictJSONRejectsAmbiguity(t *testing.T) {
	for _, input := range []string{`{"schemaVersion":1,"schemaVersion":2}`, `{"schemaVersion":1,"unexpected":true}`,
		`{"schemaVersion":1,"metafields":[{"value":"A","Value":"B"}]}`,
		`{"SchemaVersion":1}`, `{"schemaVersion":1} {}`, `{"schemaVersion":1,"metafields":[{"value":{"x":1,"x":2}}]}`} {
		t.Run(input, func(t *testing.T) {
			var in Input
			if err := Decode([]byte(input), &in); err == nil {
				t.Fatal("ambiguous input accepted")
			}
		})
	}
}
func TestJSONFieldKeysKeepTheirCase(t *testing.T) {
	var in Input
	if err := Decode([]byte(`{"schemaVersion":1,"metafields":[{"value":{"a":1,"A":2}}]}`), &in); err != nil {
		t.Fatal(err)
	}
}
func TestTypedValuesKeepPrecisionAndRejectCoercion(t *testing.T) {
	cases := []struct {
		name, typ, raw, want string
		fail                 bool
	}{
		{"integer", "number_integer", "9007199254740991", "9007199254740991", false},
		{"integer overflow", "number_integer", "9007199254740993", "", true},
		{"decimal precision", "number_decimal", "9999999999999.999999999", "9999999999999.999999999", false},
		{"decimal overflow", "number_decimal", "10000000000000", "", true},
		{"decimal fractional overflow", "number_decimal", "0.1234567891", "", true},
		{"numeric list", "list.number_integer", "[10,20]", `["10","20"]`, false},
		{"time fraction", "date_time", `"2026-01-01T08:00:00.123+08:00"`, "2026-01-01T00:00:00.123Z", false},
		{"decimal", "number_decimal", "1.2500", "1.25", false},
		{"json", "json", `{"b":2,"a":9007199254740993}`, `{"a":9007199254740993,"b":2}`, false},
		{"boolean", "boolean", "true", "true", false},
		{"string boolean", "boolean", `"true"`, "", true},
		{"null", "single_line_text_field", "null", "", true},
		{"unknown", "file_reference", `"anything"`, "", true},
		{"line break", "single_line_text_field", `"a\nb"`, "", true},
		{"list order", "list.single_line_text_field", `["b","a"]`, `["b","a"]`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := EncodeValue(tc.typ, json.RawMessage(tc.raw))
			if (err != nil) != tc.fail {
				t.Fatalf("error=%v", err)
			}
			if !tc.fail && got != tc.want {
				t.Fatalf("got %s want %s", got, tc.want)
			}
		})
	}
}
