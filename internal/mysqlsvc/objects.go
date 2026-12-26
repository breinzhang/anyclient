package mysqlsvc

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
)

// RoutineSummary describes a stored procedure or function.
type RoutineSummary struct {
	Name       string `json:"name"`
	Type       string `json:"type"` // PROCEDURE | FUNCTION
	ReturnType string `json:"returnType,omitempty"`
	Comment    string `json:"comment,omitempty"`
}

// TriggerSummary describes a table trigger.
type TriggerSummary struct {
	Name   string `json:"name"`
	Table  string `json:"table"`
	Timing string `json:"timing"` // BEFORE | AFTER
	Event  string `json:"event"`  // INSERT | UPDATE | DELETE
}

// ColumnBrief is a lightweight column descriptor used in the explorer tree,
// SQL autocomplete, and ER diagram.
type ColumnBrief struct {
	Name       string `json:"name"`
	ColumnType string `json:"columnType"`
	Key        string `json:"key,omitempty"`
	Nullable   bool   `json:"nullable"`
}

// DatabaseObjects holds all navigable objects inside one database.
type DatabaseObjects struct {
	Database     string                   `json:"database"`
	Tables       []TableSummary           `json:"tables"`
	Views        []TableSummary           `json:"views"`
	Procedures   []RoutineSummary         `json:"procedures"`
	Functions    []RoutineSummary         `json:"functions"`
	Triggers     []TriggerSummary         `json:"triggers"`
	TableColumns map[string][]ColumnBrief `json:"tableColumns"`
}

// ERTable represents one table box in an ER diagram.
type ERTable struct {
	Name    string        `json:"name"`
	Comment string        `json:"comment,omitempty"`
	Columns []ColumnBrief `json:"columns"`
}

// ERRelation represents a foreign-key edge between two tables.
type ERRelation struct {
	ConstraintName string `json:"constraintName"`
	FromTable      string `json:"fromTable"`
	FromColumn     string `json:"fromColumn"`
	ToTable        string `json:"toTable"`
	ToColumn       string `json:"toColumn"`
}

// ERDiagram holds the complete entity-relationship graph of one database.
type ERDiagram struct {
	Database  string       `json:"database"`
	Tables    []ERTable    `json:"tables"`
	Relations []ERRelation `json:"relations"`
}

// CellEdit represents one inline cell modification for BatchUpdateCells.
type CellEdit struct {
	Keys   map[string]CellInput `json:"keys"`
	Column string               `json:"column"`
	Value  CellInput            `json:"value"`
}

// AddColumnSpec defines a new column to append via ALTER TABLE.
type AddColumnSpec struct {
	Name     string `json:"name"`
	DataType string `json:"dataType"`
	Nullable bool   `json:"nullable"`
	Default  string `json:"default,omitempty"`
	Comment  string `json:"comment,omitempty"`
	After    string `json:"after,omitempty"`
}

// ExportResult holds the generated export text and suggested filename.
type ExportResult struct {
	Filename string `json:"filename"`
	Format   string `json:"format"`
	Content  string `json:"content"`
	RowCount int    `json:"rowCount"`
}

// MockColumnRule defines how to synthesize test values for a column.
type MockColumnRule struct {
	Column string `json:"column"`
	Kind   string `json:"kind"` // skip | null | int | decimal | uuid | name | email | phone | company | text | bool | date | datetime | enum
	Values string `json:"values,omitempty"`
}

// ListDatabaseObjects loads tables, views, procedures, functions, triggers,
// and column summaries for a database in one round-trip batch.
func (s *Service) ListDatabaseObjects(connName, database string) (DatabaseObjects, error) {
	if database == "" {
		return DatabaseObjects{}, errors.New("database is required")
	}
	db, _, _, err := s.pool(connName)
	if err != nil {
		return DatabaseObjects{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	out := DatabaseObjects{
		Database:     database,
		Tables:       []TableSummary{},
		Views:        []TableSummary{},
		Procedures:   []RoutineSummary{},
		Functions:    []RoutineSummary{},
		Triggers:     []TriggerSummary{},
		TableColumns: make(map[string][]ColumnBrief),
	}

	allTables, err := s.ListTables(connName, database)
	if err != nil {
		return DatabaseObjects{}, err
	}
	for _, t := range allTables {
		if strings.EqualFold(t.Type, "VIEW") {
			out.Views = append(out.Views, t)
		} else {
			out.Tables = append(out.Tables, t)
		}
	}

	// Columns for tree preview and full-database SQL autocomplete.
	if colRows, err := db.QueryContext(ctx, `
		SELECT TABLE_NAME, COLUMN_NAME, COLUMN_TYPE, COALESCE(COLUMN_KEY, ''), IS_NULLABLE
		FROM INFORMATION_SCHEMA.COLUMNS
		WHERE TABLE_SCHEMA = ?
		ORDER BY TABLE_NAME ASC, ORDINAL_POSITION ASC
	`, database); err == nil {
		defer func() { _ = colRows.Close() }()
		for colRows.Next() {
			var tbl, name, colType, key, nullable string
			if colRows.Scan(&tbl, &name, &colType, &key, &nullable) == nil {
				out.TableColumns[tbl] = append(out.TableColumns[tbl], ColumnBrief{
					Name:       name,
					ColumnType: colType,
					Key:        key,
					Nullable:   strings.EqualFold(nullable, "YES"),
				})
			}
		}
	}

	// Routines (procedures & functions).
	if rRows, err := db.QueryContext(ctx, `
		SELECT ROUTINE_NAME, ROUTINE_TYPE, COALESCE(DTD_IDENTIFIER, ''), COALESCE(ROUTINE_COMMENT, '')
		FROM INFORMATION_SCHEMA.ROUTINES
		WHERE ROUTINE_SCHEMA = ?
		ORDER BY ROUTINE_NAME ASC
	`, database); err == nil {
		defer func() { _ = rRows.Close() }()
		for rRows.Next() {
			var r RoutineSummary
			if rRows.Scan(&r.Name, &r.Type, &r.ReturnType, &r.Comment) == nil {
				if strings.EqualFold(r.Type, "FUNCTION") {
					out.Functions = append(out.Functions, r)
				} else {
					out.Procedures = append(out.Procedures, r)
				}
			}
		}
	}

	// Triggers.
	if tRows, err := db.QueryContext(ctx, `
		SELECT TRIGGER_NAME, EVENT_OBJECT_TABLE, ACTION_TIMING, EVENT_MANIPULATION
		FROM INFORMATION_SCHEMA.TRIGGERS
		WHERE TRIGGER_SCHEMA = ?
		ORDER BY TRIGGER_NAME ASC
	`, database); err == nil {
		defer func() { _ = tRows.Close() }()
		for tRows.Next() {
			var tr TriggerSummary
			if tRows.Scan(&tr.Name, &tr.Table, &tr.Timing, &tr.Event) == nil {
				out.Triggers = append(out.Triggers, tr)
			}
		}
	}

	return out, nil
}

// GetObjectDDL returns the SHOW CREATE statement for a table, view, procedure,
// function, or trigger.
func (s *Service) GetObjectDDL(connName, database, kind, name string) (string, error) {
	if database == "" || name == "" {
		return "", errors.New("database and object name are required")
	}
	db, _, _, err := s.pool(connName)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	var q string
	var ddlCol int
	switch strings.ToUpper(kind) {
	case "TABLE", "VIEW":
		q = fmt.Sprintf("SHOW CREATE TABLE %s.%s", quoteIdent(database), quoteIdent(name))
		ddlCol = 1
	case "PROCEDURE":
		q = fmt.Sprintf("SHOW CREATE PROCEDURE %s.%s", quoteIdent(database), quoteIdent(name))
		ddlCol = 2
	case "FUNCTION":
		q = fmt.Sprintf("SHOW CREATE FUNCTION %s.%s", quoteIdent(database), quoteIdent(name))
		ddlCol = 2
	case "TRIGGER":
		q = fmt.Sprintf("SHOW CREATE TRIGGER %s.%s", quoteIdent(database), quoteIdent(name))
		ddlCol = 2
	default:
		return "", fmt.Errorf("unsupported object kind %q", kind)
	}

	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return "", fmt.Errorf("load DDL for %s %s.%s: %w", kind, database, name, err)
	}
	defer func() { _ = rows.Close() }()
	cols, err := rows.Columns()
	if err != nil {
		return "", err
	}
	if !rows.Next() {
		return "", fmt.Errorf("object %s.%s not found", database, name)
	}
	raw := make([]sql.RawBytes, len(cols))
	ptrs := make([]any, len(cols))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return "", err
	}
	if ddlCol >= len(raw) {
		return "", errors.New("unexpected SHOW CREATE result shape")
	}
	return string(raw[ddlCol]), nil
}

// GetERDiagram returns tables, columns, and foreign-key relationships in a database.
func (s *Service) GetERDiagram(connName, database string) (ERDiagram, error) {
	if database == "" {
		return ERDiagram{}, errors.New("database is required")
	}
	db, _, _, err := s.pool(connName)
	if err != nil {
		return ERDiagram{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	objs, err := s.ListDatabaseObjects(connName, database)
	if err != nil {
		return ERDiagram{}, err
	}

	diagram := ERDiagram{
		Database:  database,
		Tables:    make([]ERTable, 0, len(objs.Tables)),
		Relations: []ERRelation{},
	}
	for _, t := range objs.Tables {
		diagram.Tables = append(diagram.Tables, ERTable{
			Name:    t.Name,
			Comment: t.Comment,
			Columns: objs.TableColumns[t.Name],
		})
	}

	rows, err := db.QueryContext(ctx, `
		SELECT CONSTRAINT_NAME, TABLE_NAME, COLUMN_NAME, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME
		FROM INFORMATION_SCHEMA.KEY_COLUMN_USAGE
		WHERE TABLE_SCHEMA = ? AND REFERENCED_TABLE_NAME IS NOT NULL
		ORDER BY TABLE_NAME ASC, CONSTRAINT_NAME ASC, ORDINAL_POSITION ASC
	`, database)
	if err == nil {
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var rel ERRelation
			if rows.Scan(&rel.ConstraintName, &rel.FromTable, &rel.FromColumn, &rel.ToTable, &rel.ToColumn) == nil {
				diagram.Relations = append(diagram.Relations, rel)
			}
		}
	}

	return diagram, nil
}

// BatchUpdateCells commits multiple inline cell edits atomically in one transaction.
func (s *Service) BatchUpdateCells(connName, database, table string, edits []CellEdit) (int, error) {
	if database == "" || table == "" {
		return 0, errors.New("database and table are required")
	}
	if len(edits) == 0 {
		return 0, nil
	}
	db, c, useReader, err := s.pool(connName)
	if err != nil {
		return 0, err
	}
	if err := s.ensureWritable(c, useReader); err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	fqTable := quoteIdent(database) + "." + quoteIdent(table)
	applied := 0
	for _, edit := range edits {
		if len(edit.Keys) == 0 || edit.Column == "" {
			return 0, errors.New("edit requires row key and column name")
		}
		whereClause, whereArgs := buildKeyWhere(edit.Keys)
		var valArg any
		if !edit.Value.IsNull {
			valArg = edit.Value.Value
		}
		args := append([]any{valArg}, whereArgs...)
		q := fmt.Sprintf("UPDATE %s SET %s = ? WHERE %s LIMIT 1", fqTable, quoteIdent(edit.Column), whereClause)
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return 0, fmt.Errorf("update column %q: %w", edit.Column, err)
		}
		applied++
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit edits: %w", err)
	}
	return applied, nil
}

// TruncateTable removes all rows from a table via TRUNCATE TABLE.
func (s *Service) TruncateTable(connName, database, table string) error {
	if database == "" || table == "" {
		return errors.New("database and table are required")
	}
	db, c, useReader, err := s.pool(connName)
	if err != nil {
		return err
	}
	if err := s.ensureWritable(c, useReader); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	if _, err := db.ExecContext(ctx, fmt.Sprintf("TRUNCATE TABLE %s.%s", quoteIdent(database), quoteIdent(table))); err != nil {
		return fmt.Errorf("truncate %s.%s: %w", database, table, err)
	}
	return nil
}

// AddColumn adds a new column to an existing table via ALTER TABLE.
func (s *Service) AddColumn(connName, database, table string, spec AddColumnSpec) error {
	if database == "" || table == "" {
		return errors.New("database and table are required")
	}
	name := strings.TrimSpace(spec.Name)
	dataType := strings.TrimSpace(spec.DataType)
	if name == "" || dataType == "" {
		return errors.New("column name and data type are required")
	}
	if strings.ContainsAny(dataType, ";\n\r") {
		return errors.New("invalid data type")
	}
	db, c, useReader, err := s.pool(connName)
	if err != nil {
		return err
	}
	if err := s.ensureWritable(c, useReader); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	var sb strings.Builder
	fmt.Fprintf(&sb, "ALTER TABLE %s.%s ADD COLUMN %s %s", quoteIdent(database), quoteIdent(table), quoteIdent(name), dataType)
	if spec.Nullable {
		sb.WriteString(" NULL")
	} else {
		sb.WriteString(" NOT NULL")
	}
	if def := strings.TrimSpace(spec.Default); def != "" {
		upper := strings.ToUpper(def)
		if upper == "NULL" || upper == "CURRENT_TIMESTAMP" || upper == "CURRENT_TIMESTAMP()" {
			sb.WriteString(" DEFAULT " + upper)
		} else {
			sb.WriteString(" DEFAULT " + quoteSQLString(def))
		}
	}
	if comment := strings.TrimSpace(spec.Comment); comment != "" {
		sb.WriteString(" COMMENT " + quoteSQLString(comment))
	}
	if after := strings.TrimSpace(spec.After); after != "" {
		sb.WriteString(" AFTER " + quoteIdent(after))
	}
	if _, err := db.ExecContext(ctx, sb.String()); err != nil {
		return fmt.Errorf("add column %q: %w", name, err)
	}
	return nil
}

// DropColumn removes a column from an existing table via ALTER TABLE.
func (s *Service) DropColumn(connName, database, table, column string) error {
	if database == "" || table == "" || column == "" {
		return errors.New("database, table, and column are required")
	}
	db, c, useReader, err := s.pool(connName)
	if err != nil {
		return err
	}
	if err := s.ensureWritable(c, useReader); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	q := fmt.Sprintf("ALTER TABLE %s.%s DROP COLUMN %s", quoteIdent(database), quoteIdent(table), quoteIdent(column))
	if _, err := db.ExecContext(ctx, q); err != nil {
		return fmt.Errorf("drop column %q: %w", column, err)
	}
	return nil
}

// ExportData exports a table (or entire database in SQL format) as SQL, CSV, or JSON.
func (s *Service) ExportData(connName, database, table, format string, includeData bool, maxRows int) (ExportResult, error) {
	if database == "" {
		return ExportResult{}, errors.New("database is required")
	}
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "sql"
	}
	if maxRows <= 0 {
		maxRows = 5000
	}
	if maxRows > 20000 {
		maxRows = 20000
	}

	db, _, _, err := s.pool(connName)
	if err != nil {
		return ExportResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if format == "sql" {
		return s.exportSQL(ctx, db, connName, database, table, includeData, maxRows)
	}
	if table == "" {
		return ExportResult{}, fmt.Errorf("%s export requires a table", strings.ToUpper(format))
	}

	rows, err := db.QueryContext(ctx, fmt.Sprintf("SELECT * FROM %s.%s LIMIT ?", quoteIdent(database), quoteIdent(table)), maxRows)
	if err != nil {
		return ExportResult{}, fmt.Errorf("query %s.%s: %w", database, table, err)
	}
	defer func() { _ = rows.Close() }()

	cols, data, _, err := scanRows(rows, maxRows)
	if err != nil {
		return ExportResult{}, err
	}

	switch format {
	case "csv":
		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		header := make([]string, len(cols))
		for i, c := range cols {
			header[i] = c.Name
		}
		_ = w.Write(header)
		for _, r := range data {
			rec := make([]string, len(cols))
			for i, cell := range r {
				if !cell.IsNull {
					rec[i] = cell.Value
				}
			}
			_ = w.Write(rec)
		}
		w.Flush()
		return ExportResult{
			Filename: fmt.Sprintf("%s_%s.csv", database, table),
			Format:   "csv",
			Content:  buf.String(),
			RowCount: len(data),
		}, nil

	case "json":
		items := make([]map[string]any, 0, len(data))
		for _, r := range data {
			obj := make(map[string]any, len(cols))
			for i, c := range cols {
				if r[i].IsNull {
					obj[c.Name] = nil
				} else {
					obj[c.Name] = r[i].Value
				}
			}
			items = append(items, obj)
		}
		encoded, err := json.MarshalIndent(items, "", "  ")
		if err != nil {
			return ExportResult{}, err
		}
		return ExportResult{
			Filename: fmt.Sprintf("%s_%s.json", database, table),
			Format:   "json",
			Content:  string(encoded),
			RowCount: len(data),
		}, nil

	default:
		return ExportResult{}, fmt.Errorf("unsupported export format %q", format)
	}
}

func (s *Service) exportSQL(ctx context.Context, db *sql.DB, connName, database, table string, includeData bool, maxRows int) (ExportResult, error) {
	var targetTables []string
	if table != "" {
		targetTables = []string{table}
	} else {
		summaries, err := s.ListTables(connName, database)
		if err != nil {
			return ExportResult{}, err
		}
		for _, t := range summaries {
			if !strings.EqualFold(t.Type, "VIEW") {
				targetTables = append(targetTables, t.Name)
			}
		}
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "-- anyclient SQL Dump\n-- Database: %s\n-- Generated: %s\n\n", database, time.Now().Format(time.RFC3339))
	sb.WriteString("SET NAMES utf8mb4;\nSET FOREIGN_KEY_CHECKS = 0;\n\n")

	totalRows := 0
	for _, tbl := range targetTables {
		ddl, err := s.GetObjectDDL(connName, database, "TABLE", tbl)
		if err != nil {
			return ExportResult{}, err
		}
		fmt.Fprintf(&sb, "-- Table structure for %s\nDROP TABLE IF EXISTS %s;\n%s;\n\n", tbl, quoteIdent(tbl), ddl)

		if !includeData {
			continue
		}
		rows, err := db.QueryContext(ctx, fmt.Sprintf("SELECT * FROM %s.%s LIMIT ?", quoteIdent(database), quoteIdent(tbl)), maxRows)
		if err != nil {
			return ExportResult{}, fmt.Errorf("export rows of %s: %w", tbl, err)
		}
		cols, data, _, scanErr := scanRows(rows, maxRows)
		_ = rows.Close()
		if scanErr != nil {
			return ExportResult{}, scanErr
		}
		if len(data) == 0 {
			continue
		}
		colNames := make([]string, len(cols))
		for i, c := range cols {
			colNames[i] = quoteIdent(c.Name)
		}
		fmt.Fprintf(&sb, "-- Records of %s (%d rows)\n", tbl, len(data))
		for _, r := range data {
			vals := make([]string, len(cols))
			for i, cell := range r {
				if cell.IsNull {
					vals[i] = "NULL"
				} else if cell.IsBinary {
					vals[i] = cell.Value
				} else {
					vals[i] = quoteSQLString(cell.Value)
				}
			}
			fmt.Fprintf(&sb, "INSERT INTO %s (%s) VALUES (%s);\n", quoteIdent(tbl), strings.Join(colNames, ", "), strings.Join(vals, ", "))
			totalRows++
		}
		sb.WriteString("\n")
	}
	sb.WriteString("SET FOREIGN_KEY_CHECKS = 1;\n")

	filename := database + ".sql"
	if table != "" {
		filename = fmt.Sprintf("%s_%s.sql", database, table)
	}
	return ExportResult{
		Filename: filename,
		Format:   "sql",
		Content:  sb.String(),
		RowCount: totalRows,
	}, nil
}

func quoteSQLString(s string) string {
	var sb strings.Builder
	sb.Grow(len(s) + 2)
	sb.WriteByte('\'')
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			sb.WriteString(`\\`)
		case '\'':
			sb.WriteString(`''`)
		case '\n':
			sb.WriteString(`\n`)
		case '\r':
			sb.WriteString(`\r`)
		case '\x00':
			sb.WriteString(`\0`)
		default:
			sb.WriteByte(s[i])
		}
	}
	sb.WriteByte('\'')
	return sb.String()
}

// GenerateMockData synthesizes and inserts realistic mock rows into a table.
func (s *Service) GenerateMockData(connName, database, table string, count int, rules []MockColumnRule) (int, error) {
	if database == "" || table == "" {
		return 0, errors.New("database and table are required")
	}
	if count <= 0 {
		count = 10
	}
	if count > 1000 {
		count = 1000
	}
	db, c, useReader, err := s.pool(connName)
	if err != nil {
		return 0, err
	}
	if err := s.ensureWritable(c, useReader); err != nil {
		return 0, err
	}

	var activeRules []MockColumnRule
	for _, r := range rules {
		if r.Column != "" && r.Kind != "" && r.Kind != "skip" {
			activeRules = append(activeRules, r)
		}
	}
	if len(activeRules) == 0 {
		return 0, errors.New("至少保留一个要生成的列")
	}
	sort.Slice(activeRules, func(i, j int) bool { return activeRules[i].Column < activeRules[j].Column })

	quotedCols := make([]string, len(activeRules))
	placeholders := make([]string, len(activeRules))
	for i, r := range activeRules {
		quotedCols[i] = quoteIdent(r.Column)
		placeholders[i] = "?"
	}
	insertSQL := fmt.Sprintf("INSERT INTO %s.%s (%s) VALUES (%s)",
		quoteIdent(database), quoteIdent(table),
		strings.Join(quotedCols, ", "),
		strings.Join(placeholders, ", "),
	)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin mock insert tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, insertSQL)
	if err != nil {
		return 0, fmt.Errorf("prepare mock insert: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	for rowIdx := 0; rowIdx < count; rowIdx++ {
		args := make([]any, len(activeRules))
		for i, r := range activeRules {
			args[i] = synthesizeMockValue(r, rowIdx)
		}
		if _, err := stmt.ExecContext(ctx, args...); err != nil {
			return 0, fmt.Errorf("insert mock row %d: %w", rowIdx+1, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit mock data: %w", err)
	}
	return count, nil
}

var (
	mockFirstNames = []string{"Alice", "Bob", "Carol", "David", "Emma", "Frank", "Grace", "Henry", "Ivy", "Jack", "Kate", "Liam", "Mia", "Noah", "Olivia", "Paul"}
	mockLastNames  = []string{"Chen", "Wang", "Zhang", "Li", "Smith", "Miller", "Wilson", "Taylor", "Brown", "Davis", "Clark", "Lewis"}
	mockCompanies  = []string{"CloudScale Labs", "Aurora Data Inc", "Northstar Tech", "PeakFlow Systems", "Vanguard Cloud", "BlueRidge IO"}
	mockWords      = []string{"alpha", "beta", "aurora", "cluster", "replica", "service", "order", "event", "metric", "ledger", "stream", "node"}
)

func randInt(max int) int {
	if max <= 1 {
		return 0
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0
	}
	return int(n.Int64())
}

func randomUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	hx := hex.EncodeToString(b[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s", hx[0:8], hx[8:12], hx[12:16], hx[16:20], hx[20:32])
}

func synthesizeMockValue(rule MockColumnRule, idx int) any {
	switch rule.Kind {
	case "null":
		return nil
	case "int":
		return 1 + randInt(10000)
	case "decimal":
		return fmt.Sprintf("%.2f", float64(100+randInt(99900))/100.0)
	case "bool":
		return randInt(2)
	case "uuid":
		return randomUUID()
	case "name":
		return mockFirstNames[randInt(len(mockFirstNames))] + " " + mockLastNames[randInt(len(mockLastNames))]
	case "email":
		first := strings.ToLower(mockFirstNames[randInt(len(mockFirstNames))])
		last := strings.ToLower(mockLastNames[randInt(len(mockLastNames))])
		return fmt.Sprintf("%s.%s%d@example.com", first, last, 100+randInt(899)+idx)
	case "phone":
		return fmt.Sprintf("+1-415-555-%04d", 1000+randInt(8999))
	case "company":
		return mockCompanies[randInt(len(mockCompanies))]
	case "date":
		daysAgo := randInt(365)
		return time.Now().AddDate(0, 0, -daysAgo).Format("2006-01-02")
	case "datetime":
		minsAgo := randInt(60 * 24 * 90)
		return time.Now().Add(-time.Duration(minsAgo) * time.Minute).Format("2006-01-02 15:04:05")
	case "enum":
		parts := strings.Split(rule.Values, ",")
		var cleaned []string
		for _, p := range parts {
			if s := strings.TrimSpace(p); s != "" {
				cleaned = append(cleaned, s)
			}
		}
		if len(cleaned) == 0 {
			return "active"
		}
		return cleaned[randInt(len(cleaned))]
	default:
		w1 := mockWords[randInt(len(mockWords))]
		w2 := mockWords[randInt(len(mockWords))]
		return fmt.Sprintf("%s-%s-%d", w1, w2, 100+idx)
	}
}
