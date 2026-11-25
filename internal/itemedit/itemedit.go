// Package itemedit converts between the three item representations used by
// the editor: plain JSON, DynamoDB JSON (typed) and the AWS-console-like form
// model. The canonical interchange format is DynamoDB JSON:
//
//	{ "id": {"S": "1"}, "age": {"N": "35"} }
//
// B / BS values are transported as base64 strings, matching the AWS JSON
// convention.
package itemedit

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// DynamoDB attribute type tags.
const (
	TypeS    = "S"
	TypeN    = "N"
	TypeB    = "B"
	TypeBOOL = "BOOL"
	TypeNULL = "NULL"
	TypeL    = "L"
	TypeM    = "M"
	TypeSS   = "SS"
	TypeNS   = "NS"
	TypeBS   = "BS"
)

// maxSafeInteger is the largest integer JavaScript can represent exactly.
const maxSafeInteger = int64(1) << 53

var validTypes = map[string]bool{
	TypeS: true, TypeN: true, TypeB: true, TypeBOOL: true, TypeNULL: true,
	TypeL: true, TypeM: true, TypeSS: true, TypeNS: true, TypeBS: true,
}

// FormAttr is one node of the form model (AWS-console-like editor).
// Value carries scalars (S/N/B as string, BOOL as bool, NULL as nil) and sets
// ([]string); Children carries nested M/L entries. L children ignore Name.
type FormAttr struct {
	Name     string     `json:"name"`
	Type     string     `json:"type"`
	Value    any        `json:"value"`
	Children []FormAttr `json:"children,omitempty"`
}

// ---------------------------------------------------------------- validation

func isNumericString(s string) bool {
	if s == "" {
		return false
	}
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

func isBase64(s string) bool {
	if s == "" {
		return false
	}
	_, err := base64.StdEncoding.DecodeString(s)
	return err == nil
}

// validateAttr checks a single DynamoDB JSON attribute, returning a pathed
// error for the first problem found.
func validateAttr(attr map[string]any, path string) error {
	if len(attr) != 1 {
		return fmt.Errorf("%s: attribute must have exactly one type tag", path)
	}
	tag, val := attrPair(attr)
	switch tag {
	case TypeS, TypeN:
		s, ok := val.(string)
		if !ok {
			return fmt.Errorf("%s: %s value must be a string", path, tag)
		}
		if tag == TypeN && !isNumericString(s) {
			return fmt.Errorf("%s: %q is not a valid number", path, s)
		}
	case TypeB:
		s, ok := val.(string)
		if !ok {
			return fmt.Errorf("%s: B value must be a base64 string", path)
		}
		if !isBase64(s) {
			return fmt.Errorf("%s: invalid base64 value", path)
		}
	case TypeBOOL:
		if _, ok := val.(bool); !ok {
			return fmt.Errorf("%s: BOOL value must be true/false", path)
		}
	case TypeNULL:
		// value accepted as-is (true / nil)
	case TypeSS, TypeBS:
		if !isStringSlice(val) {
			return fmt.Errorf("%s: %s value must be a string array", path, tag)
		}
		if tag == TypeBS {
			for _, v := range val.([]any) {
				if !isBase64(v.(string)) {
					return fmt.Errorf("%s: invalid base64 element", path)
				}
			}
		}
	case TypeNS:
		if !isStringSlice(val) {
			return fmt.Errorf("%s: NS value must be a string array", path)
		}
		for _, v := range val.([]any) {
			if !isNumericString(v.(string)) {
				return fmt.Errorf("%s: %q is not a valid number", path, v)
			}
		}
	case TypeL:
		items, ok := val.([]any)
		if !ok {
			return fmt.Errorf("%s: L value must be an array", path)
		}
		for i, it := range items {
			child, ok := it.(map[string]any)
			if !ok {
				return fmt.Errorf("%s[%d]: attribute must be an object", path, i)
			}
			if err := validateAttr(child, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	case TypeM:
		members, ok := val.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: M value must be an object", path)
		}
		for name, mv := range members {
			child, ok := mv.(map[string]any)
			if !ok {
				return fmt.Errorf("%s.%s: attribute must be an object", path, name)
			}
			if err := validateAttr(child, path+"."+name); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("%s: unknown type tag %q", path, tag)
	}
	return nil
}

func attrPair(attr map[string]any) (string, any) {
	for k, v := range attr {
		return k, v
	}
	return "", nil
}

func isStringSlice(v any) bool {
	arr, ok := v.([]any)
	if !ok {
		return false
	}
	for _, it := range arr {
		if _, ok := it.(string); !ok {
			return false
		}
	}
	return true
}

// ValidateItem checks every attribute of a DynamoDB JSON item and that the
// required primary key attributes are present.
func ValidateItem(d map[string]any, hashKey, rangeKey string) error {
	for name, v := range d {
		attr, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: attribute must be an object", name)
		}
		if err := validateAttr(attr, name); err != nil {
			return err
		}
	}
	if hashKey != "" {
		if _, ok := d[hashKey]; !ok {
			return fmt.Errorf("missing partition key %q", hashKey)
		}
	}
	if rangeKey != "" {
		if _, ok := d[rangeKey]; !ok {
			return fmt.Errorf("missing sort key %q", rangeKey)
		}
	}
	return nil
}

// --------------------------------------------------------- DynamoDB -> plain

// DynamoToPlainValue converts a DynamoDB JSON item to a plain JSON value tree.
// N values that exceed JavaScript's safe integer range stay strings so no
// precision is lost on the frontend.
func DynamoToPlainValue(d map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(d))
	for name, v := range d {
		attr, ok := v.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s: attribute must be an object", name)
		}
		pv, err := attrToPlain(attr, name)
		if err != nil {
			return nil, err
		}
		out[name] = pv
	}
	return out, nil
}

func attrToPlain(attr map[string]any, path string) (any, error) {
	if err := validateAttr(attr, path); err != nil {
		return nil, err
	}
	tag, val := attrPair(attr)
	switch tag {
	case TypeS:
		return val, nil
	case TypeN:
		s := val.(string)
		return numberForJSON(s), nil
	case TypeB:
		return val, nil // base64 string
	case TypeBOOL:
		return val, nil
	case TypeNULL:
		return nil, nil
	case TypeSS, TypeNS, TypeBS:
		return val, nil
	case TypeL:
		out := make([]any, 0)
		for i, it := range val.([]any) {
			pv, err := attrToPlain(it.(map[string]any), fmt.Sprintf("%s[%d]", path, i))
			if err != nil {
				return nil, err
			}
			out = append(out, pv)
		}
		return out, nil
	case TypeM:
		members := val.(map[string]any)
		out := make(map[string]any, len(members))
		for name, mv := range members {
			pv, err := attrToPlain(mv.(map[string]any), path+"."+name)
			if err != nil {
				return nil, err
			}
			out[name] = pv
		}
		return out, nil
	}
	return nil, fmt.Errorf("%s: unknown type tag %q", path, tag)
}

// numberForJSON renders an N value as a JSON-safe value: a raw number when it
// fits JavaScript's exact range, otherwise the original string.
func numberForJSON(s string) any {
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		if i <= maxSafeInteger && i >= -maxSafeInteger {
			return i
		}
		return s
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		if math.Abs(f) < math.MaxFloat64 && math.Abs(f) <= float64(maxSafeInteger) {
			return f
		}
	}
	return s
}

// DynamoToPlainText renders a DynamoDB JSON item as pretty JSON.
func DynamoToPlainText(d map[string]any) ([]byte, error) {
	plain, err := DynamoToPlainValue(d)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(plain); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// --------------------------------------------------------- plain -> DynamoDB

// PlainToDynamoItem converts a decoded plain JSON object (numbers must be
// json.Number) into a DynamoDB JSON item.
func PlainToDynamoItem(v any) (map[string]any, error) {
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("item must be a JSON object")
	}
	out := make(map[string]any, len(obj))
	for name, val := range obj {
		pv, err := plainToAttr(val, name)
		if err != nil {
			return nil, err
		}
		out[name] = pv
	}
	return out, nil
}

func plainToAttr(v any, path string) (map[string]any, error) {
	switch t := v.(type) {
	case string:
		return map[string]any{TypeS: t}, nil
	case json.Number:
		if !isNumericString(t.String()) {
			return nil, fmt.Errorf("%s: %q is not a valid number", path, t.String())
		}
		return map[string]any{TypeN: t.String()}, nil
	case bool:
		return map[string]any{TypeBOOL: t}, nil
	case nil:
		return map[string]any{TypeNULL: true}, nil
	case []any:
		items := make([]any, 0, len(t))
		for i, it := range t {
			child, err := plainToAttr(it, fmt.Sprintf("%s[%d]", path, i))
			if err != nil {
				return nil, err
			}
			items = append(items, child)
		}
		return map[string]any{TypeL: items}, nil
	case map[string]any:
		members := make(map[string]any, len(t))
		for name, mv := range t {
			child, err := plainToAttr(mv, path+"."+name)
			if err != nil {
				return nil, err
			}
			members[name] = child
		}
		return map[string]any{TypeM: members}, nil
	default:
		return nil, fmt.Errorf("%s: unsupported value %v", path, v)
	}
}

// PlainTextToDynamoItem parses plain JSON text (numbers preserved as strings
// internally) into a DynamoDB JSON item.
func PlainTextToDynamoItem(text []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(text))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	return PlainToDynamoItem(v)
}

// ---------------------------------------------------- DynamoDB JSON parsing

// ParseDynamoItem parses and validates DynamoDB JSON text into an item map.
func ParseDynamoItem(text []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(text))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	// json.Number inside type tags is tolerated (e.g. {"N": 35}) but the SDK
	// requires strings; normalise to strings here.
	normalised, err := normaliseNumbers(v, "$")
	if err != nil {
		return nil, err
	}
	obj, ok := normalised.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("item must be a JSON object")
	}
	for name, av := range obj {
		attr, ok := av.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s: attribute must be an object", name)
		}
		if err := validateAttr(attr, name); err != nil {
			return nil, err
		}
	}
	return obj, nil
}

// normaliseNumbers converts json.Number values into strings (DynamoDB JSON
// requires N values to be strings) and drops other numbers.
func normaliseNumbers(v any, path string) (any, error) {
	switch t := v.(type) {
	case json.Number:
		return t.String(), nil
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64), nil
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, mv := range t {
			nv, err := normaliseNumbers(mv, path+"."+k)
			if err != nil {
				return nil, err
			}
			out[k] = nv
		}
		return out, nil
	case []any:
		out := make([]any, 0, len(t))
		for i, iv := range t {
			nv, err := normaliseNumbers(iv, fmt.Sprintf("%s[%d]", path, i))
			if err != nil {
				return nil, err
			}
			out = append(out, nv)
		}
		return out, nil
	default:
		return v, nil
	}
}

// ------------------------------------------------------------ typed <-> wire

// ToTyped converts a DynamoDB JSON item into SDK attribute values.
// Attributes are validated first (for pathed error messages), then the
// conversion is delegated to the official attributevalue subpackage.
func ToTyped(d map[string]any) (map[string]types.AttributeValue, error) {
	for name, v := range d {
		attr, ok := v.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s: attribute must be an object", name)
		}
		if err := validateAttr(attr, name); err != nil {
			return nil, err
		}
	}
	wire, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	return attributevalue.UnmarshalMapJSON(wire)
}

// FromTyped converts SDK attribute values into a DynamoDB JSON item via the
// official attributevalue subpackage (B / BS come back as base64 strings).
func FromTyped(m map[string]types.AttributeValue) map[string]any {
	if m == nil {
		return nil
	}
	b, err := attributevalue.MarshalMapJSON(m)
	if err != nil {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	return out
}

func toStrings(v any) []string {
	arr := v.([]any)
	out := make([]string, 0, len(arr))
	for _, s := range arr {
		out = append(out, s.(string))
	}
	return out
}

// ------------------------------------------------------------------- form

// ToForm converts a DynamoDB JSON item into the form model.
// Top-level attributes are sorted alphabetically for a stable UI order.
func ToForm(d map[string]any) ([]FormAttr, error) {
	names := make([]string, 0, len(d))
	for name := range d {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]FormAttr, 0, len(names))
	for _, name := range names {
		attr, ok := d[name].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s: attribute must be an object", name)
		}
		fa, err := attrToForm(name, attr, name)
		if err != nil {
			return nil, err
		}
		out = append(out, fa)
	}
	return out, nil
}

func attrToForm(name string, attr map[string]any, path string) (FormAttr, error) {
	if err := validateAttr(attr, path); err != nil {
		return FormAttr{}, err
	}
	tag, val := attrPair(attr)
	fa := FormAttr{Name: name, Type: tag}
	switch tag {
	case TypeS, TypeN, TypeB:
		fa.Value = val.(string)
	case TypeBOOL:
		fa.Value = val.(bool)
	case TypeNULL:
		fa.Value = nil
	case TypeSS, TypeNS, TypeBS:
		fa.Value = toStrings(val)
	case TypeL:
		arr := val.([]any)
		children := make([]FormAttr, 0, len(arr))
		for i, v := range arr {
			child, err := attrToForm("", v.(map[string]any), fmt.Sprintf("%s[%d]", path, i))
			if err != nil {
				return FormAttr{}, err
			}
			children = append(children, child)
		}
		fa.Children = children
	case TypeM:
		members := val.(map[string]any)
		names := make([]string, 0, len(members))
		for k := range members {
			names = append(names, k)
		}
		sort.Strings(names)
		children := make([]FormAttr, 0, len(names))
		for _, k := range names {
			child, err := attrToForm(k, members[k].(map[string]any), path+"."+k)
			if err != nil {
				return FormAttr{}, err
			}
			children = append(children, child)
		}
		fa.Children = children
	}
	return fa, nil
}

// FormToDynamo converts the form model back into a DynamoDB JSON item.
// Returned errors carry the offending attribute path so the UI can highlight
// the exact field.
func FormToDynamo(attrs []FormAttr) (map[string]any, error) {
	out := make(map[string]any, len(attrs))
	for _, fa := range attrs {
		if strings.TrimSpace(fa.Name) == "" {
			return nil, fmt.Errorf("attribute name cannot be empty")
		}
		if out[fa.Name] != nil {
			return nil, fmt.Errorf("duplicate attribute name %q", fa.Name)
		}
		attr, err := formToAttr(fa, fa.Name)
		if err != nil {
			return nil, err
		}
		out[fa.Name] = attr
	}
	return out, nil
}

func formToAttr(fa FormAttr, path string) (map[string]any, error) {
	switch fa.Type {
	case TypeS:
		s, ok := fa.Value.(string)
		if !ok {
			return nil, fmt.Errorf("%s: S value must be a string", path)
		}
		return map[string]any{TypeS: s}, nil
	case TypeN:
		s, ok := fa.Value.(string)
		if !ok || !isNumericString(s) {
			return nil, fmt.Errorf("%s: %q is not a valid number", path, fmt.Sprint(fa.Value))
		}
		return map[string]any{TypeN: s}, nil
	case TypeB:
		s, ok := fa.Value.(string)
		if !ok || !isBase64(s) {
			return nil, fmt.Errorf("%s: invalid base64 value", path)
		}
		return map[string]any{TypeB: s}, nil
	case TypeBOOL:
		b, ok := fa.Value.(bool)
		if !ok {
			return nil, fmt.Errorf("%s: BOOL value must be true/false", path)
		}
		return map[string]any{TypeBOOL: b}, nil
	case TypeNULL:
		return map[string]any{TypeNULL: true}, nil
	case TypeSS:
		arr, err := formStringList(fa.Value, path, fa.Type, func(string) bool { return true })
		if err != nil {
			return nil, err
		}
		return map[string]any{TypeSS: arr}, nil
	case TypeBS:
		arr, err := formStringList(fa.Value, path, fa.Type, isBase64)
		if err != nil {
			return nil, err
		}
		return map[string]any{TypeBS: arr}, nil
	case TypeNS:
		arr, err := formStringList(fa.Value, path, fa.Type, isNumericString)
		if err != nil {
			return nil, err
		}
		return map[string]any{TypeNS: arr}, nil
	case TypeL:
		items := make([]any, 0, len(fa.Children))
		for i, child := range fa.Children {
			attr, err := formToAttr(child, fmt.Sprintf("%s[%d]", path, i))
			if err != nil {
				return nil, err
			}
			items = append(items, attr)
		}
		return map[string]any{TypeL: items}, nil
	case TypeM:
		members := make(map[string]any, len(fa.Children))
		for _, child := range fa.Children {
			if strings.TrimSpace(child.Name) == "" {
				return nil, fmt.Errorf("%s: nested attribute name cannot be empty", path)
			}
			attr, err := formToAttr(child, path+"."+child.Name)
			if err != nil {
				return nil, err
			}
			members[child.Name] = attr
		}
		return map[string]any{TypeM: members}, nil
	default:
		return nil, fmt.Errorf("%s: unknown type %q", path, fa.Type)
	}
}

func formStringList(value any, path, tag string, check func(string) bool) ([]any, error) {
	// Accept both []string (direct Go callers) and []any (JSON-decoded values).
	var raw []any
	switch t := value.(type) {
	case []any:
		raw = t
	case []string:
		raw = make([]any, 0, len(t))
		for _, s := range t {
			raw = append(raw, s)
		}
	default:
		return nil, fmt.Errorf("%s: %s value must be a string array", path, tag)
	}
	out := make([]any, 0, len(raw))
	for _, v := range raw {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%s: %s value must be a string array", path, tag)
		}
		if !check(s) {
			return nil, fmt.Errorf("%s: %q is not valid for %s", path, s, tag)
		}
		out = append(out, s)
	}
	return out, nil
}

// ------------------------------------------------------------- item lines

// looksLikeDynamo reports whether a decoded JSON object is shaped like
// DynamoDB JSON: every value is a single-key object whose key is a type tag.
func looksLikeDynamo(v any) bool {
	obj, ok := v.(map[string]any)
	if !ok || len(obj) == 0 {
		return false
	}
	for _, av := range obj {
		attr, ok := av.(map[string]any)
		if !ok || len(attr) != 1 {
			return false
		}
		for k := range attr {
			if !validTypes[k] {
				return false
			}
		}
	}
	return true
}

// ParseItemLines parses JSON Lines for batch import. Each line may be either
// plain JSON or DynamoDB JSON; detection is automatic (lines shaped like
// DynamoDB JSON are validated strictly as such). Returns the parsed items
// together with one error listing every bad line number.
func ParseItemLines(text string) ([]map[string]any, error) {
	var (
		items []map[string]any
		errs  []string
	)
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		dec := json.NewDecoder(strings.NewReader(line))
		dec.UseNumber()
		var raw any
		if err := dec.Decode(&raw); err != nil {
			errs = append(errs, fmt.Sprintf("line %d: invalid JSON: %v", i+1, err))
			continue
		}
		if looksLikeDynamo(raw) {
			item, err := ParseDynamoItem([]byte(line))
			if err != nil {
				errs = append(errs, fmt.Sprintf("line %d: %v", i+1, err))
				continue
			}
			items = append(items, item)
			continue
		}
		item, err := PlainTextToDynamoItem([]byte(line))
		if err != nil {
			errs = append(errs, fmt.Sprintf("line %d: %v", i+1, err))
			continue
		}
		items = append(items, item)
	}
	if len(errs) > 0 {
		return items, fmt.Errorf("%s", strings.Join(errs, "\n"))
	}
	return items, nil
}
