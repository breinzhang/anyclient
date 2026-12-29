package mysqlsvc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type FilterNode struct {
	Logic    string       `json:"logic,omitempty"`
	Children []FilterNode `json:"children,omitempty"`
	Column   string       `json:"column,omitempty"`
	Op       string       `json:"op,omitempty"`
	Values   []string     `json:"values,omitempty"`
}

type SortRule struct {
	Column    string `json:"column"`
	Direction string `json:"direction"`
}

type tableQuery struct {
	columns map[string]bool
	primary []string
	args    []any
	preview bool
}

func inspectQuery(ctx context.Context, db *sql.DB, database, table string) (*tableQuery, error) {
	rows, err := db.QueryContext(ctx, `SELECT COLUMN_NAME, COLUMN_KEY FROM INFORMATION_SCHEMA.COLUMNS
		WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? ORDER BY ORDINAL_POSITION`, database, table)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	q := &tableQuery{columns: make(map[string]bool)}
	for rows.Next() {
		var name, key string
		if err := rows.Scan(&name, &key); err != nil {
			return nil, err
		}
		q.columns[name] = true
		if key == "PRI" {
			q.primary = append(q.primary, name)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(q.columns) == 0 {
		return nil, errors.New("无法读取表字段，请刷新数据库对象")
	}
	return q, nil
}

func (q *tableQuery) bind(value string) string {
	if !q.preview {
		q.args = append(q.args, value)
		return "?"
	}
	// Avoid SQL-mode-dependent backslash escapes in editable SQL.
	if strings.ContainsAny(value, "\\\x00\x1a\n\r") {
		return fmt.Sprintf("CONVERT(X'%X' USING utf8mb4)", value)
	}
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func (q *tableQuery) condition(n FilterNode, depth int) (string, error) {
	if depth > 16 {
		return "", errors.New("筛选分组最多嵌套 16 层")
	}
	if n.Logic != "" || len(n.Children) > 0 {
		if (n.Logic != "AND" && n.Logic != "OR") || len(n.Children) == 0 || n.Column != "" || n.Op != "" || len(n.Values) > 0 {
			return "", errors.New("无效的筛选分组")
		}
		parts := make([]string, 0, len(n.Children))
		for _, child := range n.Children {
			part, err := q.condition(child, depth+1)
			if err != nil {
				return "", err
			}
			parts = append(parts, part)
		}
		expr := strings.Join(parts, " "+n.Logic+" ")
		if depth > 0 {
			return "(" + expr + ")", nil
		}
		return expr, nil
	}
	if !q.columns[n.Column] {
		return "", fmt.Errorf("筛选列不存在：%s", n.Column)
	}
	col := quoteIdent(n.Column)
	op := strings.ToUpper(strings.TrimSpace(n.Op))
	values := n.Values
	switch op {
	case "IS NULL", "IS NOT NULL":
		if len(values) == 0 {
			return col + " " + op, nil
		}
	case "IN", "NOT IN":
		if len(values) > 0 {
			params := make([]string, len(values))
			for i, v := range values {
				params[i] = q.bind(v)
			}
			return col + " " + op + " (" + strings.Join(params, ", ") + ")", nil
		}
	case "BETWEEN", "NOT BETWEEN":
		if len(values) == 2 {
			return col + " " + op + " " + q.bind(values[0]) + " AND " + q.bind(values[1]), nil
		}
	case "CONTAINS", "STARTS WITH", "ENDS WITH":
		if len(values) == 1 {
			v := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(values[0])
			if op != "STARTS WITH" {
				v = "%" + v
			}
			if op != "ENDS WITH" {
				v += "%"
			}
			return col + " LIKE " + q.bind(v) + " ESCAPE '!'", nil
		}
	case "=", "!=", ">", "<", ">=", "<=", "LIKE", "NOT LIKE":
		if len(values) == 1 {
			return col + " " + op + " " + q.bind(values[0]), nil
		}
	default:
		return "", fmt.Errorf("不支持的比较符：%s", op)
	}
	return "", fmt.Errorf("%s 的 %s 条件值数量不正确", n.Column, op)
}

func (req TableRowsRequest) pagination() (page, size, offset int) {
	page = max(req.Page, 1)
	size = min(req.PageSize, 500)
	if size <= 0 {
		size = 50
	}
	return page, size, (page - 1) * size
}

func (q *tableQuery) build(database, table string, req TableRowsRequest) (string, string, error) {
	q.args = nil
	filter := req.Filter
	if filter == nil && req.FilterCol != "" && req.FilterOp != "" {
		op := strings.ToUpper(strings.TrimSpace(req.FilterOp))
		filter = &FilterNode{Column: req.FilterCol, Op: op}
		if op != "IS NULL" && op != "IS NOT NULL" {
			filter.Values = []string{req.FilterVal}
		}
	}
	from := " FROM " + quoteIdent(database) + "." + quoteIdent(table)
	if filter != nil {
		where, err := q.condition(*filter, 0)
		if err != nil {
			return "", "", err
		}
		from += "\nWHERE " + where
	}
	sorts := req.Sorts
	if len(sorts) == 0 && req.SortCol != "" {
		dir := "ASC"
		if strings.EqualFold(req.SortDir, "desc") {
			dir = "DESC"
		}
		sorts = []SortRule{{req.SortCol, dir}}
	}
	seen := make(map[string]bool)
	var order []string
	for _, s := range sorts {
		dir := strings.ToUpper(s.Direction)
		if !q.columns[s.Column] || seen[s.Column] || (dir != "ASC" && dir != "DESC") {
			return "", "", fmt.Errorf("无效或重复的排序列：%s", s.Column)
		}
		seen[s.Column] = true
		order = append(order, quoteIdent(s.Column)+" "+dir)
	}
	// Break ties across pages when multiple rows have the same sort values.
	for _, pk := range q.primary {
		if !seen[pk] {
			order = append(order, quoteIdent(pk)+" ASC")
		}
	}
	query := "SELECT *" + from
	if len(order) > 0 {
		query += "\nORDER BY " + strings.Join(order, ", ")
	}
	_, size, offset := req.pagination()
	return "SELECT COUNT(*)" + from, query + fmt.Sprintf("\nLIMIT %d OFFSET %d", size, offset), nil
}

func (s *Service) PreviewTableSQL(connName, database, table string, req TableRowsRequest) (string, error) {
	db, _, _, err := s.pool(connName)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()
	q, err := inspectQuery(ctx, db, database, table)
	if err != nil {
		return "", err
	}
	q.preview = true
	_, query, err := q.build(database, table, req)
	if err != nil {
		return "", err
	}
	return query + ";", nil
}
