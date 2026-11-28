package ddb

import (
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

func TestBuildFilterExpression(t *testing.T) {
	names := map[string]string{}
	values := map[string]types.AttributeValue{}

	filters := []FilterCondition{
		{Attr: "   ", Type: "S", Op: "=", Value: "ignored"},
		{Attr: "status", Type: "S", Op: "=", Value: "active"},
		{Attr: "meta.count", Type: "N", Op: "between", Value: "10", Value2: "20"},
		{Attr: "enabled", Type: "BOOL", Op: "=", Value: "true"},
		{Attr: "deletedAt", Type: "NULL", Op: "not_exists"},
		{Attr: "tags", Type: "S", Op: "not_contains", Value: "draft"},
		{Attr: "name", Type: "S", Op: "begins_with", Value: "prod-"},
		{Attr: "note", Type: "S", Op: "contains", Value: "ok"},
		{Attr: "owner", Type: "S", Op: "exists"},
	}

	expr, err := buildFilterExpression(filters, names, values)
	if err != nil {
		t.Fatalf("buildFilterExpression unexpected error: %v", err)
	}

	wantSubstrings := []string{
		"#flt1_0 = :fltVal1",
		"#flt2_0.#flt2_1 BETWEEN :fltVal2a AND :fltVal2b",
		"#flt3_0 = :fltVal3",
		"attribute_not_exists(#flt4_0)",
		"NOT contains(#flt5_0, :fltVal5)",
		"begins_with(#flt6_0, :fltVal6)",
		"contains(#flt7_0, :fltVal7)",
		"attribute_exists(#flt8_0)",
	}
	for _, s := range wantSubstrings {
		if !strings.Contains(expr, s) {
			t.Errorf("expr %q missing %q", expr, s)
		}
	}

	if names["#flt1_0"] != "status" {
		t.Errorf("names[#flt1_0] = %q, want status", names["#flt1_0"])
	}
	if names["#flt2_0"] != "meta" || names["#flt2_1"] != "count" {
		t.Errorf("nested names = %v", names)
	}
	if b, ok := values[":fltVal3"].(*types.AttributeValueMemberBOOL); !ok || !b.Value {
		t.Errorf("expected BOOL true, got %#v", values[":fltVal3"])
	}
	if n, ok := values[":fltVal2a"].(*types.AttributeValueMemberN); !ok || n.Value != "10" {
		t.Errorf("expected N 10, got %#v", values[":fltVal2a"])
	}
}

func TestBuildFilterExpressionErrors(t *testing.T) {
	cases := []struct {
		name string
		cond FilterCondition
	}{
		{"missing eq value", FilterCondition{Attr: "a", Type: "S", Op: "=", Value: ""}},
		{"missing between value2", FilterCondition{Attr: "a", Type: "N", Op: "between", Value: "1", Value2: ""}},
		{"missing contains value", FilterCondition{Attr: "a", Type: "S", Op: "contains", Value: ""}},
		{"missing not_contains value", FilterCondition{Attr: "a", Type: "S", Op: "not_contains", Value: ""}},
		{"missing begins_with value", FilterCondition{Attr: "a", Type: "S", Op: "begins_with", Value: ""}},
		{"unsupported op", FilterCondition{Attr: "a", Type: "S", Op: "like", Value: "x"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := buildFilterExpression([]FilterCondition{tc.cond}, map[string]string{}, map[string]types.AttributeValue{})
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestBuildFilterExpressionExistsOnlyHasNoValues(t *testing.T) {
	names := map[string]string{}
	values := map[string]types.AttributeValue{}
	expr, err := buildFilterExpression([]FilterCondition{{Attr: "type", Type: "S", Op: "exists"}}, names, values)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if expr != "attribute_exists(#flt0_0)" {
		t.Fatalf("expr = %q", expr)
	}
	if len(values) != 0 {
		t.Fatalf("expected empty values map, got %v", values)
	}
}
