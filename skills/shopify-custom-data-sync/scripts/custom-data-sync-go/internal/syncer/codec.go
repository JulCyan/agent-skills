package syncer

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxDocument = 16 << 20

func Decode(raw []byte, value any) error {
	if len(raw) > maxDocument {
		return fmt.Errorf("document exceeds 16 MiB")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := uniqueJSON(d, 0, reflect.TypeOf(value)); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("expected one JSON document")
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	d.DisallowUnknownFields()
	if err := d.Decode(value); err != nil {
		return fmt.Errorf("invalid document schema: %w", err)
	}
	return nil
}
func uniqueJSON(d *json.Decoder, depth int, typ reflect.Type) error {
	if depth > 64 {
		return fmt.Errorf("JSON nesting exceeds 64")
	}
	token, err := d.Token()
	if err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	// encoding/json accepts case-insensitive aliases for struct keys. Match our
	// schema exactly, while leaving map keys and arbitrary JSON values untouched.
	var elem reflect.Type
	if typ != nil && typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ != nil && (typ.Kind() == reflect.Map || typ.Kind() == reflect.Slice) {
		elem = typ.Elem()
	}
	switch delimiter {
	case '{':
		var fields map[string]reflect.Type
		if typ != nil && typ.Kind() == reflect.Struct {
			fields = make(map[string]reflect.Type)
			for _, field := range reflect.VisibleFields(typ) {
				name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
				if name != "" {
					fields[name] = field.Type
				}
			}
		}
		keys := map[string]bool{}
		for d.More() {
			token, err = d.Token()
			if err != nil {
				return err
			}
			key, ok := token.(string)
			if !ok || keys[key] {
				return fmt.Errorf("duplicate or invalid JSON key")
			}
			keys[key] = true
			if fields != nil {
				elem = fields[key]
				if elem == nil {
					return fmt.Errorf("unknown JSON field %q (case-sensitive)", key)
				}
			}
			if err = uniqueJSON(d, depth+1, elem); err != nil {
				return err
			}
		}
	case '[':
		for d.More() {
			if err = uniqueJSON(d, depth+1, elem); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unexpected JSON delimiter")
	}
	_, err = d.Token()
	return err
}
func hash(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func equal(a, b any) bool { return hash(a) == hash(b) }

var namePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,254}$`)
var storePattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var envPattern = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)
var gidPattern = regexp.MustCompile(`^gid://shopify/(Shop|Product|ProductVariant|Collection|Page|Metaobject)/[1-9][0-9]*$`)
var numberPattern = regexp.MustCompile(`^(-?)([0-9]+)(?:\.([0-9]+))?(?:[eE]([+-]?[0-9]+))?$`)

func merchantName(s string) bool {
	lower := strings.ToLower(s)
	return namePattern.MatchString(s) && lower != "app" && lower != "shopify" && !strings.HasPrefix(lower, "app--") && !strings.HasPrefix(lower, "shopify--")
}
func normalizeNumber(s string) (string, error) {
	m := numberPattern.FindStringSubmatch(s)
	if m == nil || len(s) > 1024 {
		return "", fmt.Errorf("invalid number")
	}
	exponent := 0
	var err error
	if m[4] != "" {
		exponent, err = strconv.Atoi(m[4])
		if err != nil || exponent > 1000 || exponent < -1000 {
			return "", fmt.Errorf("number exponent out of range")
		}
	}
	digits := m[2] + m[3]
	point := len(m[2]) + exponent
	if point <= 0 {
		digits = "0." + strings.Repeat("0", -point) + digits
	} else if point >= len(digits) {
		digits += strings.Repeat("0", point-len(digits))
	} else {
		digits = digits[:point] + "." + digits[point:]
	}
	parts := strings.SplitN(digits, ".", 2)
	parts[0] = strings.TrimLeft(parts[0], "0")
	if parts[0] == "" {
		parts[0] = "0"
	}
	s = parts[0]
	if len(parts) == 2 {
		fraction := strings.TrimRight(parts[1], "0")
		if fraction != "" {
			s += "." + fraction
		}
	}
	if m[1] == "-" && s != "0" {
		s = "-" + s
	}
	return s, nil
}
func isReference(t string) bool {
	switch strings.TrimPrefix(t, "list.") {
	case "product_reference", "variant_reference", "collection_reference", "page_reference", "metaobject_reference":
		return true
	}
	return false
}
func referenceKind(t string) string {
	switch strings.TrimPrefix(t, "list.") {
	case "product_reference":
		return "product"
	case "variant_reference":
		return "variant"
	case "collection_reference":
		return "collection"
	case "page_reference":
		return "page"
	case "metaobject_reference":
		return "metaobject"
	}
	return ""
}
func supportedType(t string) bool {
	if isReference(t) {
		return true
	}
	base := strings.TrimPrefix(t, "list.")
	if strings.HasPrefix(t, "list.") && (base == "json" || base == "multi_line_text_field" || base == "boolean") {
		return false
	}
	switch base {
	case "single_line_text_field", "multi_line_text_field", "url", "boolean", "number_integer", "number_decimal", "date", "date_time", "color", "json":
		return true
	}
	return false
}
func EncodeValue(typ string, raw json.RawMessage) (string, error) {
	if !supportedType(typ) || isReference(typ) {
		return "", fmt.Errorf("unsupported scalar type %q", typ)
	}
	var value any
	if err := Decode(raw, &value); err != nil {
		return "", err
	}
	if value == nil {
		return "", fmt.Errorf("null is not a value or deletion")
	}
	if strings.HasPrefix(typ, "list.") {
		values, ok := value.([]any)
		if !ok {
			return "", fmt.Errorf("list value must be an array")
		}
		encoded := make([]any, 0, len(values))
		base := strings.TrimPrefix(typ, "list.")
		for _, v := range values {
			b, err := json.Marshal(v)
			if err != nil {
				return "", err
			}
			wire, err := EncodeValue(base, b)
			if err != nil {
				return "", err
			}
			encoded = append(encoded, wire)
		}
		b, err := json.Marshal(encoded)
		return string(b), err
	}
	switch typ {
	case "json":
		value, err := normalizeJSONNumbers(value)
		if err != nil {
			return "", err
		}
		b, err := json.Marshal(value)
		return string(b), err
	case "boolean":
		b, ok := value.(bool)
		if !ok {
			return "", fmt.Errorf("boolean requires a JSON boolean")
		}
		return strconv.FormatBool(b), nil
	case "number_integer", "number_decimal":
		number, ok := value.(json.Number)
		if !ok {
			return "", fmt.Errorf("number requires a JSON number")
		}
		s, err := normalizeNumber(number.String())
		if err != nil {
			return "", err
		}
		if typ == "number_integer" {
			if strings.Contains(s, ".") {
				return "", fmt.Errorf("integer requires a whole number")
			}
			integer, parseErr := strconv.ParseInt(s, 10, 64)
			if parseErr != nil || integer < -9007199254740991 || integer > 9007199254740991 {
				return "", fmt.Errorf("integer exceeds Shopify supported range")
			}
		} else {
			parts := strings.SplitN(strings.TrimPrefix(s, "-"), ".", 2)
			if len(parts[0]) > 13 || (len(parts) == 2 && len(parts[1]) > 9) {
				return "", fmt.Errorf("decimal exceeds Shopify range or 9 fractional digits")
			}
		}
		return s, nil
	}
	s, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("text value requires a JSON string")
	}
	switch typ {
	case "single_line_text_field":
		if strings.ContainsAny(s, "\r\n") {
			return "", fmt.Errorf("single line text contains newline")
		}
	case "url":
		u, err := url.Parse(s)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
			return "", fmt.Errorf("invalid HTTP(S) URL")
		}
	case "date":
		if _, err := time.Parse("2006-01-02", s); err != nil {
			return "", fmt.Errorf("invalid date")
		}
	case "date_time":
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return "", fmt.Errorf("invalid date_time")
		}
		s = v.UTC().Format(time.RFC3339Nano)
	case "color":
		if !regexp.MustCompile(`^#[0-9a-fA-F]{6}$`).MatchString(s) {
			return "", fmt.Errorf("color must be #RRGGBB")
		}
		s = strings.ToLower(s)
	}
	return s, nil
}
func wireRaw(f Field) (json.RawMessage, error) {
	if isReference(f.Type) {
		return nil, fmt.Errorf("reference needs target-store resolution")
	}
	if f.Type == "list.number_integer" || f.Type == "list.number_decimal" {
		var values []any
		if err := Decode([]byte(f.Value), &values); err != nil {
			return nil, err
		}
		for i, v := range values {
			if s, ok := v.(string); ok {
				normalized, err := normalizeNumber(s)
				if err != nil {
					return nil, err
				}
				values[i] = json.Number(normalized)
			}
		}
		return json.Marshal(values)
	}
	if strings.HasPrefix(f.Type, "list.") || f.Type == "json" || f.Type == "boolean" || strings.HasPrefix(f.Type, "number_") {
		return json.RawMessage(f.Value), nil
	}
	b, err := json.Marshal(f.Value)
	return b, err
}
func canonicalField(f Field) (Field, error) {
	if isReference(f.Type) {
		if strings.HasPrefix(f.Type, "list.") {
			var ids []string
			if err := Decode([]byte(f.Value), &ids); err != nil {
				return f, err
			}
			for _, id := range ids {
				if !validGID(referenceKind(f.Type), id) {
					return f, fmt.Errorf("invalid reference ID")
				}
			}
			b, err := json.Marshal(ids)
			f.Value = string(b)
			return f, err
		}
		if !validGID(referenceKind(f.Type), f.Value) {
			return f, fmt.Errorf("invalid reference ID")
		}
		return f, nil
	}
	raw, err := wireRaw(f)
	if err != nil {
		return f, err
	}
	f.Value, err = EncodeValue(f.Type, raw)
	return f, err
}
func validateField(f Field, definition DefinitionField) error {
	if f.Type != definition.Type {
		return fmt.Errorf("field type differs from definition")
	}
	if definition.Required && f.Value == "" {
		return fmt.Errorf("required field is empty")
	}
	for _, rule := range definition.Validations {
		if strings.HasPrefix(f.Type, "list.") && !strings.HasPrefix(rule.Name, "list.") && !isReference(f.Type) {
			var items []string
			if err := Decode([]byte(f.Value), &items); err != nil {
				return err
			}
			for _, item := range items {
				if err := validateField(Field{Type: strings.TrimPrefix(f.Type, "list."), Value: item}, DefinitionField{Type: strings.TrimPrefix(f.Type, "list."), Validations: []Validation{rule}}); err != nil {
					return err
				}
			}
			continue
		}
		switch rule.Name {
		case "max_precision":
			precision, err := strconv.Atoi(rule.Value)
			parts := strings.SplitN(f.Value, ".", 2)
			if err != nil || precision < 0 || f.Type != "number_decimal" || (len(parts) == 2 && len(parts[1]) > precision) {
				return fmt.Errorf("decimal precision validation failed")
			}
		case "metaobject_definition_id":
			if !strings.Contains(f.Type, "metaobject_reference") {
				return fmt.Errorf("unexpected reference validation")
			}
		case "regex":
			r, err := regexp.Compile(rule.Value)
			if err != nil || !r.MatchString(f.Value) {
				return fmt.Errorf("definition regex validation failed")
			}
		case "choices":
			var choices []string
			if err := Decode([]byte(rule.Value), &choices); err != nil {
				return fmt.Errorf("invalid choices definition")
			}
			found := false
			for _, v := range choices {
				if v == f.Value {
					found = true
				}
			}
			if !found {
				return fmt.Errorf("value is not a definition choice")
			}
		case "min", "max", "list.min", "list.max":
			var measure *big.Rat
			if strings.HasPrefix(rule.Name, "list.") {
				var values []json.RawMessage
				if err := Decode([]byte(f.Value), &values); err != nil {
					return fmt.Errorf("invalid list validation")
				}
				measure = new(big.Rat).SetInt64(int64(len(values)))
			} else if strings.HasPrefix(f.Type, "number_") {
				measure = new(big.Rat)
				if _, ok := measure.SetString(f.Value); !ok {
					return fmt.Errorf("invalid numeric validation")
				}
			} else if f.Type == "single_line_text_field" || f.Type == "multi_line_text_field" {
				measure = new(big.Rat).SetInt64(int64(utf8.RuneCountInString(f.Value)))
			} else {
				return fmt.Errorf("unsupported min/max validation for %s", f.Type)
			}
			bound, ok := new(big.Rat).SetString(rule.Value)
			if !ok {
				return fmt.Errorf("invalid definition bound")
			}
			c := measure.Cmp(bound)
			if strings.HasSuffix(rule.Name, "min") && c < 0 || strings.HasSuffix(rule.Name, "max") && c > 0 {
				return fmt.Errorf("definition bound failed")
			}
		default:
			return fmt.Errorf("unsupported definition validation %q", rule.Name)
		}
	}
	return nil
}

func normalizeJSONNumbers(v any) (any, error) {
	switch value := v.(type) {
	case json.Number:
		s, err := normalizeNumber(value.String())
		return json.Number(s), err
	case []any:
		for i, item := range value {
			normalized, err := normalizeJSONNumbers(item)
			if err != nil {
				return nil, err
			}
			value[i] = normalized
		}
	case map[string]any:
		for k, item := range value {
			normalized, err := normalizeJSONNumbers(item)
			if err != nil {
				return nil, err
			}
			value[k] = normalized
		}
	}
	return v, nil
}
