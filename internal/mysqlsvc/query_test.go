package mysqlsvc

import (
	"reflect"
	"strings"
	"testing"
)

func TestCompoundTableQuery(t *testing.T) {
	q := tableQuery{columns: map[string]bool{"id": true, "name": true, "amount": true}, primary: []string{"id"}}
	req := TableRowsRequest{Page: 3, PageSize: 25, Filter: &FilterNode{Logic: "AND", Children: []FilterNode{
		{Column: "amount", Op: "BETWEEN", Values: []string{"10", "20"}},
		{Logic: "OR", Children: []FilterNode{
			{Column: "name", Op: "IN", Values: []string{"O'Reilly", "测试"}},
			{Column: "name", Op: "IS NULL"},
		}},
	}}, Sorts: []SortRule{{"amount", "DESC"}, {"name", "ASC"}}}
	count, data, err := q.build("db", "items", req)
	if err != nil {
		t.Fatal(err)
	}
	from := " FROM `db`.`items`\nWHERE `amount` BETWEEN ? AND ? AND (`name` IN (?, ?) OR `name` IS NULL)"
	if count != "SELECT COUNT(*)"+from || data != "SELECT *"+from+"\nORDER BY `amount` DESC, `name` ASC, `id` ASC\nLIMIT 25 OFFSET 50" {
		t.Fatalf("count %q, data %q", count, data)
	}
	if !reflect.DeepEqual(q.args, []any{"10", "20", "O'Reilly", "测试"}) {
		t.Fatalf("args %v", q.args)
	}
	q.preview = true
	_, sql, err := q.build("db", "items", req)
	if err != nil || !strings.Contains(sql, "IN ('O''Reilly', '测试')") || len(q.args) != 0 {
		t.Fatalf("preview %q: %v", sql, err)
	}
}

func TestTableQueryRejectsInvalidRules(t *testing.T) {
	q := tableQuery{columns: map[string]bool{"name": true}}
	for _, req := range []TableRowsRequest{
		{Filter: &FilterNode{Logic: "OR"}},
		{Filter: &FilterNode{Logic: "XOR", Children: []FilterNode{{Column: "name", Op: "IS NULL"}}}},
		{Filter: &FilterNode{Column: "missing", Op: "IS NULL"}},
		{Filter: &FilterNode{Column: "name", Op: "NOT IN"}},
		{Filter: &FilterNode{Column: "name", Op: "BETWEEN", Values: []string{"a"}}},
		{Filter: &FilterNode{Column: "name", Op: "unknown", Values: []string{"a"}}},
		{Sorts: []SortRule{{"name", "ASC"}, {"name", "DESC"}}},
		{Sorts: []SortRule{{"name", "other"}}},
	} {
		if _, _, err := q.build("d", "t", req); err == nil {
			t.Fatalf("accepted invalid request %+v", req)
		}
	}
}

func TestLegacyTableQuery(t *testing.T) {
	q := tableQuery{columns: map[string]bool{"name": true}}
	_, sql, err := q.build("d", "t", TableRowsRequest{FilterCol: "name", FilterOp: "like", FilterVal: "a%", SortCol: "name", SortDir: "desc"})
	if err != nil || !strings.Contains(sql, "WHERE `name` LIKE ?\nORDER BY `name` DESC\nLIMIT 50 OFFSET 0") || !reflect.DeepEqual(q.args, []any{"a%"}) {
		t.Fatalf("%s %v %v", sql, q.args, err)
	}
}
