package itemedit

import (
	"encoding/json"
	"strings"
	"testing"
)

// allTypesDynamo is an item covering all 10 types incl. nested M-in-L, L-in-M,
// binary and the three sets.
var allTypesDynamo = map[string]any{
	"id":     map[string]any{TypeS: "1"},
	"age":    map[string]any{TypeN: "35"},
	"bin":    map[string]any{TypeB: "AQIDBA=="},
	"flag":   map[string]any{TypeBOOL: true},
	"empty":  map[string]any{TypeNULL: true},
	"tags":   map[string]any{TypeSS: []any{"a", "b"}},
	"scores": map[string]any{TypeNS: []any{"1.5", "2"}},
	"blobs":  map[string]any{TypeBS: []any{"AQ==", "Ag=="}},
	"list": map[string]any{TypeL: []any{
		map[string]any{TypeS: "x"},
		map[string]any{TypeN: "1"},
		map[string]any{TypeM: map[string]any{
			"inner": map[string]any{TypeS: "in-map-in-list"},
		}},
	}},
	"doc": map[string]any{TypeM: map[string]any{
		"name": map[string]any{TypeS: "Joe"},
		"nums": map[string]any{TypeL: []any{
			map[string]any{TypeN: "1"},
			map[string]any{TypeN: "2"},
		}},
	}},
	"big": map[string]any{TypeN: "123456789012345678901234567890"},
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestThreeModeRoundTrip covers M3 acceptance: the form model is lossless
// (explicit types), so dynamo -> form -> dynamo must be exact for an item
// with all 10 types; the typed (SDK) path must also round-trip exactly.
// Plain JSON is inherently lossy for B/BS/SS/NS and >2^53 numbers (documented
// inference rules), so only the plain-expressible subset is checked there.
func TestThreeModeRoundTrip(t *testing.T) {
	start := allTypesDynamo

	// dynamo -> form -> dynamo (exact)
	form, err := ToForm(start)
	if err != nil {
		t.Fatalf("ToForm: %v", err)
	}
	viaForm, err := FormToDynamo(form)
	if err != nil {
		t.Fatalf("FormToDynamo: %v", err)
	}
	if mustJSON(t, viaForm) != mustJSON(t, start) {
		t.Fatalf("form round trip mismatch:\n got: %s\nwant: %s", mustJSON(t, viaForm), mustJSON(t, start))
	}

	// dynamo -> typed -> wire (exact)
	typed, err := ToTyped(start)
	if err != nil {
		t.Fatalf("ToTyped: %v", err)
	}
	if mustJSON(t, FromTyped(typed)) != mustJSON(t, start) {
		t.Fatalf("typed round trip mismatch")
	}

	// plain-expressible subset round-trips exactly
	subset := map[string]any{
		"id":   map[string]any{TypeS: "1"},
		"age":  map[string]any{TypeN: "35"},
		"flag": map[string]any{TypeBOOL: true},
		"list": map[string]any{TypeL: []any{
			map[string]any{TypeS: "x"},
			map[string]any{TypeM: map[string]any{"inner": map[string]any{TypeS: "y"}}},
		}},
	}
	plainText, err := DynamoToPlainText(subset)
	if err != nil {
		t.Fatal(err)
	}
	viaPlain, err := PlainTextToDynamoItem(plainText)
	if err != nil {
		t.Fatalf("PlainTextToDynamoItem: %v", err)
	}
	if mustJSON(t, viaPlain) != mustJSON(t, subset) {
		t.Fatalf("plain round trip mismatch:\n got: %s\nwant: %s", mustJSON(t, viaPlain), mustJSON(t, subset))
	}
}

// TestNTypePreservation covers M3 acceptance: {"N":"35"} renders as 35 in
// plain JSON and the form shows type N with value 35.
func TestNTypePreservation(t *testing.T) {
	item := map[string]any{"age": map[string]any{TypeN: "35"}}

	plain, err := DynamoToPlainText(item)
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != "{\n  \"age\": 35\n}" {
		t.Fatalf("plain text = %s", plain)
	}

	form, err := ToForm(item)
	if err != nil {
		t.Fatal(err)
	}
	if form[0].Name != "age" || form[0].Type != TypeN || form[0].Value != "35" {
		t.Fatalf("form = %+v", form[0])
	}

	back, err := FormToDynamo(form)
	if err != nil {
		t.Fatal(err)
	}
	if mustJSON(t, back) != `{"age":{"N":"35"}}` {
		t.Fatalf("back = %s", mustJSON(t, back))
	}
}

func TestBigNStaysString(t *testing.T) {
	item := map[string]any{"big": map[string]any{TypeN: "123456789012345678901234567890"}}
	plain, err := DynamoToPlainText(item)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(plain), `"123456789012345678901234567890"`) {
		t.Fatalf("expected string-preserved N, got %s", plain)
	}
	// plain -> dynamo must still be S... no: a quoted value becomes S. Verify
	// the guard works by checking a 19-digit int within int64 but > 2^53.
	item2 := map[string]any{"v": map[string]any{TypeN: "9007199254740993"}} // 2^53+1
	plain2, _ := DynamoToPlainText(item2)
	if !strings.Contains(string(plain2), `"9007199254740993"`) {
		t.Fatalf("2^53+1 should stay string, got %s", plain2)
	}
}

func TestValidationErrors(t *testing.T) {
	cases := []struct {
		name  string
		attr  map[string]any
		chain string
	}{
		{"N with string chars", map[string]any{TypeN: "abc"}, "not a valid number"},
		{"B with bad base64", map[string]any{TypeB: "!!!"}, "base64"},
		{"BOOL with string", map[string]any{TypeBOOL: "yes"}, "BOOL"},
		{"two tags", map[string]any{TypeS: "x", TypeN: "1"}, "exactly one type tag"},
		{"unknown tag", map[string]any{"X": 1}, "unknown type tag"},
	}
	for _, tc := range cases {
		item := map[string]any{"a": tc.attr}
		if err := ValidateItem(item, "", ""); err == nil {
			t.Fatalf("%s: expected error", tc.name)
		} else if !strings.Contains(err.Error(), tc.chain) {
			t.Fatalf("%s: got %v", tc.name, err)
		}
	}
	// NS with mixed values
	item := map[string]any{"s": map[string]any{TypeNS: []any{"1", "x"}}}
	if err := ValidateItem(item, "", ""); err == nil || !strings.Contains(err.Error(), "valid number") {
		t.Fatalf("mixed NS: %v", err)
	}
}

func TestMissingKeys(t *testing.T) {
	item := map[string]any{"other": map[string]any{TypeS: "x"}}
	if err := ValidateItem(item, "id", ""); err == nil || !strings.Contains(err.Error(), "partition key") {
		t.Fatalf("missing hash key: %v", err)
	}
	item["id"] = map[string]any{TypeS: "1"}
	if err := ValidateItem(item, "id", "ts"); err == nil || !strings.Contains(err.Error(), "sort key") {
		t.Fatalf("missing range key: %v", err)
	}
	if err := ValidateItem(item, "id", ""); err != nil {
		t.Fatalf("unexpected: %v", err)
	}
}

func TestFormPathErrors(t *testing.T) {
	attrs := []FormAttr{
		{Name: "doc", Type: TypeM, Children: []FormAttr{
			{Name: "age", Type: TypeN, Value: "abc"},
		}},
	}
	_, err := FormToDynamo(attrs)
	if err == nil || err.Error() != "doc.age: \"abc\" is not a valid number" {
		t.Fatalf("pathed error = %v", err)
	}
}

func TestSetVsListRoundTrip(t *testing.T) {
	// sets survive dynamo->form->dynamo untouched
	item := map[string]any{
		"tags": map[string]any{TypeSS: []any{"a", "b"}},
	}
	form, err := ToForm(item)
	if err != nil {
		t.Fatal(err)
	}
	if form[0].Type != TypeSS {
		t.Fatalf("form type = %s", form[0].Type)
	}
	back, err := FormToDynamo(form)
	if err != nil {
		t.Fatal(err)
	}
	if mustJSON(t, back) != `{"tags":{"SS":["a","b"]}}` {
		t.Fatalf("back = %s", mustJSON(t, back))
	}

	// plain JSON arrays become L by default
	plainItem, err := PlainTextToDynamoItem([]byte(`{"tags":["a","b"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if mustJSON(t, plainItem) != `{"tags":{"L":[{"S":"a"},{"S":"b"}]}}` {
		t.Fatalf("plain item = %s", mustJSON(t, plainItem))
	}
}

func TestTypedConversions(t *testing.T) {
	typed, err := ToTyped(allTypesDynamo)
	if err != nil {
		t.Fatal(err)
	}
	if len(typed) != len(allTypesDynamo) {
		t.Fatalf("len = %d", len(typed))
	}
	back := FromTyped(typed)
	if mustJSON(t, back) != mustJSON(t, allTypesDynamo) {
		t.Fatalf("typed round trip mismatch:\n got: %s\nwant: %s", mustJSON(t, back), mustJSON(t, allTypesDynamo))
	}
}

func TestParseItemLines(t *testing.T) {
	text := `
{"id":{"S":"1"},"v":{"N":"1"}}
{"id": "2", "v": 2}

{"id":{"S":"3"},"bad":{"N":"oops"}}
`
	items, err := ParseItemLines(text)
	if err == nil {
		t.Fatal("expected error for bad line")
	}
	if len(items) != 2 {
		t.Fatalf("items = %d", len(items))
	}
	if !strings.Contains(err.Error(), "line 5") {
		t.Fatalf("error = %v", err)
	}
}

func TestParseDynamoToleratesNumericN(t *testing.T) {
	// {"N": 35} (number not string) is auto-normalised to {"N": "35"}
	item, err := ParseDynamoItem([]byte(`{"age":{"N":35}}`))
	if err != nil {
		t.Fatal(err)
	}
	if mustJSON(t, item) != `{"age":{"N":"35"}}` {
		t.Fatalf("normalised = %s", mustJSON(t, item))
	}
}

func TestDuplicateFormName(t *testing.T) {
	attrs := []FormAttr{
		{Name: "a", Type: TypeS, Value: "1"},
		{Name: "a", Type: TypeS, Value: "2"},
	}
	if _, err := FormToDynamo(attrs); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate: %v", err)
	}
}

func TestEmptyAndNilChildren(t *testing.T) {
	// empty L and empty M
	item := map[string]any{
		"l": map[string]any{TypeL: []any{}},
		"m": map[string]any{TypeM: map[string]any{}},
	}
	form, err := ToForm(item)
	if err != nil {
		t.Fatal(err)
	}
	back, err := FormToDynamo(form)
	if err != nil {
		t.Fatal(err)
	}
	if mustJSON(t, back) != `{"l":{"L":[]},"m":{"M":{}}}` {
		t.Fatalf("back = %s", mustJSON(t, back))
	}
}
