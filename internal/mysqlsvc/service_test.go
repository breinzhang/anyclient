package mysqlsvc

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/brein/awstool/internal/profile"
)

func TestSplitStatements(t *testing.T) {
	script := `
		-- leading comment; with semicolon
		SELECT 'a;b' AS s, "c;d" AS d, ` + "`e;f`" + ` FROM dual;
		/* block; comment */
		INSERT INTO t VALUES ('it''s; ok');
		# hash comment;
		SELECT 1;
		-- trailing comment only
	`
	stmts := splitStatements(script)
	if len(stmts) != 3 {
		t.Fatalf("got %d statements, want 3: %#v", len(stmts), stmts)
	}
	if !isQueryStatement(stmts[0]) || isMutatingStatement(stmts[0]) {
		t.Fatalf("stmt[0] classification wrong: %q", stmts[0])
	}
	if isQueryStatement(stmts[1]) || !isMutatingStatement(stmts[1]) {
		t.Fatalf("stmt[1] classification wrong: %q", stmts[1])
	}
	if !isQueryStatement(stmts[2]) {
		t.Fatalf("stmt[2] should be query: %q", stmts[2])
	}
}

func TestQuoteIdent(t *testing.T) {
	if got := quoteIdent("users"); got != "`users`" {
		t.Fatalf("quoteIdent(users) = %q", got)
	}
	if got := quoteIdent("a`b"); got != "`a``b`" {
		t.Fatalf("quoteIdent(a`b) = %q", got)
	}
}

func TestResolveTLSConfig(t *testing.T) {
	cases := []struct {
		name string
		conn profile.MySQLConn
		want string
	}{
		{
			name: "standard mysql default",
			conn: profile.MySQLConn{Host: "127.0.0.1", Username: "root"},
			want: "preferred",
		},
		{
			name: "aurora default uses aws-rds bundle",
			conn: profile.MySQLConn{Host: "c.cluster-x.us-east-1.rds.amazonaws.com", Username: "admin", IsAurora: true},
			want: awsRDSTLSConfigName,
		},
		{
			name: "iam auth overrides false tls to aws-rds",
			conn: profile.MySQLConn{Host: "c.cluster-x.us-east-1.rds.amazonaws.com", Username: "iam_user", IsAurora: true, AuthMode: "iam", TLSMode: "false"},
			want: awsRDSTLSConfigName,
		},
		{
			name: "explicit skip-verify preserved for iam",
			conn: profile.MySQLConn{Host: "c.cluster-x.us-east-1.rds.amazonaws.com", Username: "iam_user", IsAurora: true, AuthMode: "iam", TLSMode: "skip-verify"},
			want: "skip-verify",
		},
		{
			name: "disabled tls on standard mysql",
			conn: profile.MySQLConn{Host: "127.0.0.1", Username: "root", TLSMode: "false"},
			want: "false",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveTLSConfig(tc.conn)
			if err != nil {
				t.Fatalf("resolveTLSConfig error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("resolveTLSConfig = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBuildAuroraIAMToken(t *testing.T) {
	c := profile.MySQLConn{
		Name:            "aurora-iam",
		Host:            "prod.cluster-abc123.us-east-1.rds.amazonaws.com",
		Port:            3306,
		Username:        "iam_app",
		IsAurora:        true,
		AuthMode:        "iam",
		Region:          "us-east-1",
		AccessKeyID:     "AKIAIOSFODNN7EXAMPLE",
		SecretAccessKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
	}
	token, err := buildAuroraIAMToken(context.Background(), c, c.Host, c.Port)
	if err != nil {
		t.Fatalf("buildAuroraIAMToken failed: %v", err)
	}
	if !strings.HasPrefix(token, "prod.cluster-abc123.us-east-1.rds.amazonaws.com:3306?") {
		t.Fatalf("unexpected token prefix: %q", token)
	}
	for _, wantPart := range []string{"Action=connect", "DBUser=iam_app", "X-Amz-Signature="} {
		if !strings.Contains(token, wantPart) {
			t.Fatalf("token missing %q: %q", wantPart, token)
		}
	}
}

func TestMySQLIntegration(t *testing.T) {
	host := os.Getenv("AWSTOOL_TEST_MYSQL_HOST")
	if host == "" {
		t.Skip("set AWSTOOL_TEST_MYSQL_HOST to run real MySQL integration tests")
	}
	port := 3306
	if p := os.Getenv("AWSTOOL_TEST_MYSQL_PORT"); p != "" {
		if parsed, err := strconv.Atoi(p); err == nil {
			port = parsed
		}
	}
	user := os.Getenv("AWSTOOL_TEST_MYSQL_USER")
	if user == "" {
		user = "root"
	}
	pass := os.Getenv("AWSTOOL_TEST_MYSQL_PASS")

	store := profile.NewStoreAt(filepath.Join(t.TempDir(), "config.json"))
	conn := profile.MySQLConn{
		Name:     "local-mysql",
		Host:     host,
		Port:     port,
		Username: user,
		Password: pass,
		TLSMode:  "false",
	}
	if err := store.SaveMySQL(conn); err != nil {
		t.Fatalf("save conn: %v", err)
	}

	svc := NewService(store)
	defer svc.Close()

	probe, err := svc.TestConn(conn)
	if err != nil {
		t.Fatalf("TestConn: %v", err)
	}
	if probe.Version == "" || probe.Databases == 0 {
		t.Fatalf("unexpected probe: %+v", probe)
	}

	const testDB = "anyclient_test_db"
	_, _ = svc.ExecSQL(conn.Name, "", "DROP DATABASE IF EXISTS "+quoteIdent(testDB), 100)
	if err := svc.CreateDatabase(conn.Name, testDB, "utf8mb4", "utf8mb4_unicode_ci"); err != nil {
		t.Fatalf("CreateDatabase: %v", err)
	}
	defer func() {
		_, _ = svc.ExecSQL(conn.Name, "", "DROP DATABASE IF EXISTS "+quoteIdent(testDB), 100)
	}()

	dbs, err := svc.ListDatabases(conn.Name)
	if err != nil {
		t.Fatalf("ListDatabases: %v", err)
	}
	foundDB := false
	for _, d := range dbs {
		if d.Name == testDB {
			foundDB = true
		}
	}
	if !foundDB {
		t.Fatalf("created database %q not in ListDatabases", testDB)
	}

	res, err := svc.ExecSQL(conn.Name, testDB, `
		CREATE TABLE items (
			id INT AUTO_INCREMENT PRIMARY KEY,
			name VARCHAR(120) NOT NULL,
			note VARCHAR(255) NULL
		);
		INSERT INTO items (name, note) VALUES ('alpha', 'first'), ('beta', NULL);
	`, 100)
	if err != nil || !res.Mutated || len(res.Statements) != 2 {
		t.Fatalf("ExecSQL create+insert = %+v, %v", res, err)
	}

	tables, err := svc.ListTables(conn.Name, testDB)
	if err != nil || len(tables) != 1 || tables[0].Name != "items" {
		t.Fatalf("ListTables = %+v, %v", tables, err)
	}

	schema, err := svc.DescribeTable(conn.Name, testDB, "items")
	if err != nil || len(schema.Columns) != 3 || len(schema.PrimaryKey) != 1 || schema.PrimaryKey[0] != "id" || schema.CreateDDL == "" {
		t.Fatalf("DescribeTable = %+v, %v", schema, err)
	}

	page, err := svc.QueryTableRows(conn.Name, testDB, "items", TableRowsRequest{Page: 1, PageSize: 10, SortCol: "id", SortDir: "asc"})
	if err != nil || page.Total != 2 || len(page.Rows) != 2 {
		t.Fatalf("QueryTableRows = %+v, %v", page, err)
	}
	if !page.Rows[1][2].IsNull {
		t.Fatalf("expected second row note to be NULL, got %+v", page.Rows[1][2])
	}

	if err := svc.InsertRow(conn.Name, testDB, "items", map[string]CellInput{
		"name": {Value: "gamma"},
		"note": {Value: "third"},
	}); err != nil {
		t.Fatalf("InsertRow: %v", err)
	}
	if err := svc.UpdateRow(conn.Name, testDB, "items",
		map[string]CellInput{"id": {Value: "1"}},
		map[string]CellInput{"note": {IsNull: true}},
	); err != nil {
		t.Fatalf("UpdateRow: %v", err)
	}
	deleted, err := svc.DeleteRows(conn.Name, testDB, "items", []map[string]CellInput{
		{"id": {Value: "2"}},
	})
	if err != nil || deleted != 1 {
		t.Fatalf("DeleteRows = %d, %v", deleted, err)
	}

	filtered, err := svc.QueryTableRows(conn.Name, testDB, "items", TableRowsRequest{
		Page:      1,
		PageSize:  10,
		FilterCol: "note",
		FilterOp:  "IS NULL",
	})
	if err != nil || filtered.Total != 1 || filtered.Rows[0][1].Value != "alpha" {
		t.Fatalf("filtered rows = %+v, %v", filtered, err)
	}

	if err := svc.DropTable(conn.Name, testDB, "items"); err != nil {
		t.Fatalf("DropTable: %v", err)
	}

	// Verify objects explorer, ER diagram, inline batch cell edits, export, mock data, and table design.
	_, err = svc.ExecSQL(conn.Name, testDB, `
		CREATE TABLE customers (
			id INT AUTO_INCREMENT PRIMARY KEY,
			full_name VARCHAR(120) NOT NULL,
			email VARCHAR(160) NOT NULL,
			status ENUM('active','paused') NOT NULL DEFAULT 'active'
		);
		CREATE TABLE orders (
			id INT AUTO_INCREMENT PRIMARY KEY,
			customer_id INT NOT NULL,
			amount DECIMAL(10,2) NOT NULL,
			CONSTRAINT fk_orders_customer FOREIGN KEY (customer_id) REFERENCES customers(id)
		);
		CREATE VIEW active_customers AS SELECT id, full_name, email FROM customers WHERE status = 'active';
	`, 100)
	if err != nil {
		t.Fatalf("ExecSQL schema for objects/ER: %v", err)
	}

	objs, err := svc.ListDatabaseObjects(conn.Name, testDB)
	if err != nil || len(objs.Tables) != 2 || len(objs.Views) != 1 || len(objs.TableColumns["orders"]) != 3 {
		t.Fatalf("ListDatabaseObjects = %+v, %v", objs, err)
	}

	er, err := svc.GetERDiagram(conn.Name, testDB)
	if err != nil || len(er.Tables) != 2 || len(er.Relations) != 1 || er.Relations[0].ToTable != "customers" {
		t.Fatalf("GetERDiagram = %+v, %v", er, err)
	}

	inserted, err := svc.GenerateMockData(conn.Name, testDB, "customers", 5, []MockColumnRule{
		{Column: "full_name", Kind: "name"},
		{Column: "email", Kind: "email"},
		{Column: "status", Kind: "enum", Values: "active, paused"},
	})
	if err != nil || inserted != 5 {
		t.Fatalf("GenerateMockData = %d, %v", inserted, err)
	}

	edited, err := svc.BatchUpdateCells(conn.Name, testDB, "customers", []CellEdit{
		{
			Keys:   map[string]CellInput{"id": {Value: "1"}},
			Column: "full_name",
			Value:  CellInput{Value: "Updated Customer"},
		},
	})
	if err != nil || edited != 1 {
		t.Fatalf("BatchUpdateCells = %d, %v", edited, err)
	}

	if err := svc.AddColumn(conn.Name, testDB, "customers", AddColumnSpec{
		Name:     "tier",
		DataType: "VARCHAR(32)",
		Nullable: true,
		Default:  "standard",
	}); err != nil {
		t.Fatalf("AddColumn: %v", err)
	}
	if err := svc.DropColumn(conn.Name, testDB, "customers", "tier"); err != nil {
		t.Fatalf("DropColumn: %v", err)
	}

	sqlDump, err := svc.ExportData(conn.Name, testDB, "customers", "sql", true, 100)
	if err != nil || sqlDump.RowCount != 5 || !strings.Contains(sqlDump.Content, "CREATE TABLE") || !strings.Contains(sqlDump.Content, "INSERT INTO") {
		t.Fatalf("ExportData(sql) = %+v, %v", sqlDump, err)
	}
	csvDump, err := svc.ExportData(conn.Name, testDB, "customers", "csv", true, 100)
	if err != nil || csvDump.RowCount != 5 || !strings.Contains(csvDump.Content, "Updated Customer") {
		t.Fatalf("ExportData(csv) = %+v, %v", csvDump, err)
	}
	jsonDump, err := svc.ExportData(conn.Name, testDB, "customers", "json", true, 100)
	if err != nil || jsonDump.RowCount != 5 || !strings.Contains(jsonDump.Content, "Updated Customer") {
		t.Fatalf("ExportData(json) = %+v, %v", jsonDump, err)
	}

	if err := svc.TruncateTable(conn.Name, testDB, "orders"); err != nil {
		t.Fatalf("TruncateTable: %v", err)
	}
}
