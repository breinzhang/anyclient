// Package mysqlsvc implements the MySQL and Amazon Aurora MySQL Wails service:
// database/table exploration, schema & DDL inspection, paginated row browsing
// and CRUD, ad-hoc SQL execution, AWS RDS IAM auth, and Aurora cluster discovery.
package mysqlsvc

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"

	"github.com/brein/awstool/internal/profile"
)

const (
	defaultTimeout = 15 * time.Second
	maxSQLRowsCap  = 5000
	defaultSQLRows = 500
)

var systemDatabases = map[string]bool{
	"information_schema": true,
	"mysql":              true,
	"performance_schema": true,
	"sys":                true,
}

// ConnTestResult reports a successful TestConn probe.
type ConnTestResult struct {
	Host           string `json:"host"`
	Port           int    `json:"port"`
	Version        string `json:"version"`
	VersionComment string `json:"versionComment,omitempty"`
	AuroraVersion  string `json:"auroraVersion,omitempty"`
	IsAurora       bool   `json:"isAurora"`
	ReadOnly       bool   `json:"readOnly"`
	CurrentDB      string `json:"currentDb,omitempty"`
	Databases      int    `json:"databases"`
	ElapsedMs      int64  `json:"elapsedMs"`
}

// ServerInfo is the overview panel and Aurora topology data of the active connection.
type ServerInfo struct {
	Version         string           `json:"version"`
	VersionComment  string           `json:"versionComment,omitempty"`
	AuroraVersion   string           `json:"auroraVersion,omitempty"`
	IsAurora        bool             `json:"isAurora"`
	ReadOnly        bool             `json:"readOnly"`
	ActiveHost      string           `json:"activeHost"`
	WriterHost      string           `json:"writerHost"`
	ReaderHost      string           `json:"readerHost,omitempty"`
	HasReader       bool             `json:"hasReader"`
	UsingReader     bool             `json:"usingReader"`
	CurrentDB       string           `json:"currentDb,omitempty"`
	TLSMode         string           `json:"tlsMode"`
	AuthMode        string           `json:"authMode"`
	AuroraInstances []AuroraInstance `json:"auroraInstances,omitempty"`
}

// DatabaseInfo describes one MySQL schema / database.
type DatabaseInfo struct {
	Name       string `json:"name"`
	IsSystem   bool   `json:"isSystem"`
	TableCount int    `json:"tableCount"`
}

// TableSummary describes one table or view in a database.
type TableSummary struct {
	Name        string `json:"name"`
	Type        string `json:"type"` // BASE TABLE | VIEW
	Engine      string `json:"engine,omitempty"`
	Rows        int64  `json:"rows"`
	DataLength  int64  `json:"dataLength"`
	IndexLength int64  `json:"indexLength"`
	Comment     string `json:"comment,omitempty"`
	CreateTime  string `json:"createTime,omitempty"`
}

// ColumnInfo describes one column of a table.
type ColumnInfo struct {
	Name       string `json:"name"`
	DataType   string `json:"dataType"`
	ColumnType string `json:"columnType"`
	Nullable   bool   `json:"nullable"`
	Key        string `json:"key,omitempty"` // PRI | UNI | MUL
	Default    string `json:"default,omitempty"`
	HasDefault bool   `json:"hasDefault"`
	Extra      string `json:"extra,omitempty"`
	Comment    string `json:"comment,omitempty"`
	Charset    string `json:"charset,omitempty"`
	Collation  string `json:"collation,omitempty"`
}

// IndexInfo describes one table index.
type IndexInfo struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
	Unique  bool     `json:"unique"`
	Primary bool     `json:"primary"`
	Type    string   `json:"type,omitempty"`
}

// TableSchema holds columns, indexes, primary keys, and DDL for one table.
type TableSchema struct {
	Database   string       `json:"database"`
	Table      string       `json:"table"`
	Engine     string       `json:"engine,omitempty"`
	Comment    string       `json:"comment,omitempty"`
	CreateDDL  string       `json:"createDdl"`
	PrimaryKey []string     `json:"primaryKey"`
	Columns    []ColumnInfo `json:"columns"`
	Indexes    []IndexInfo  `json:"indexes"`
}

// ColumnMeta describes one result-set column.
type ColumnMeta struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// Cell represents one scalar result value, explicitly distinguishing SQL NULL.
type Cell struct {
	Value    string `json:"value"`
	IsNull   bool   `json:"isNull"`
	IsBinary bool   `json:"isBinary,omitempty"`
}

// CellInput is one column value supplied by the frontend for row writes.
type CellInput struct {
	Value  string `json:"value"`
	IsNull bool   `json:"isNull"`
}

// TableRowsRequest specifies pagination, sorting, and filtering for table data.
type TableRowsRequest struct {
	Page      int    `json:"page"`
	PageSize  int    `json:"pageSize"`
	SortCol   string `json:"sortCol,omitempty"`
	SortDir   string `json:"sortDir,omitempty"` // asc | desc
	FilterCol string `json:"filterCol,omitempty"`
	FilterOp  string `json:"filterOp,omitempty"` // = | != | LIKE | > | < | >= | <= | IS NULL | IS NOT NULL
	FilterVal string `json:"filterVal,omitempty"`
}

// TableRowsResult is one page of table rows.
type TableRowsResult struct {
	Columns    []ColumnMeta `json:"columns"`
	Rows       [][]Cell     `json:"rows"`
	Total      int64        `json:"total"`
	Page       int          `json:"page"`
	PageSize   int          `json:"pageSize"`
	HasMore    bool         `json:"hasMore"`
	ElapsedMs  int64        `json:"elapsedMs"`
	PrimaryKey []string     `json:"primaryKey"`
}

// StatementResult holds the outcome of one executed SQL statement.
type StatementResult struct {
	SQL          string       `json:"sql"`
	IsQuery      bool         `json:"isQuery"`
	Columns      []ColumnMeta `json:"columns,omitempty"`
	Rows         [][]Cell     `json:"rows,omitempty"`
	Truncated    bool         `json:"truncated,omitempty"`
	RowsAffected int64        `json:"rowsAffected"`
	LastInsertID int64        `json:"lastInsertId,omitempty"`
	ElapsedMs    int64        `json:"elapsedMs"`
	Mutated      bool         `json:"mutated"`
}

// SQLResult aggregates results from one ExecSQL call.
type SQLResult struct {
	Statements     []StatementResult `json:"statements"`
	TotalElapsedMs int64             `json:"totalElapsedMs"`
	Mutated        bool              `json:"mutated"`
}

type cachedPool struct {
	fingerprint string
	db          *sql.DB
}

// Service is the Wails service for MySQL and Amazon Aurora operations.
type Service struct {
	store     *profile.Store
	mu        sync.Mutex
	pools     map[string]*cachedPool
	useReader map[string]bool
}

// NewService wires the service to the profile store.
func NewService(store *profile.Store) *Service {
	return &Service{
		store:     store,
		pools:     make(map[string]*cachedPool),
		useReader: make(map[string]bool),
	}
}

// Close closes all cached database connection pools.
func (s *Service) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, p := range s.pools {
		_ = p.db.Close()
		delete(s.pools, k)
	}
}

func (s *Service) isUsingReader(c profile.MySQLConn) bool {
	if c.ReaderHost == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.useReader[c.Name]; ok {
		return v
	}
	return c.ReadOnly
}

// SetUseReader switches an Aurora connection between its writer and reader endpoints.
func (s *Service) SetUseReader(connName string, useReader bool) error {
	c, err := s.store.GetMySQL(connName)
	if err != nil {
		return err
	}
	if useReader && c.ReaderHost == "" {
		return errors.New("connection has no reader endpoint configured")
	}
	s.mu.Lock()
	s.useReader[connName] = useReader
	s.mu.Unlock()
	return nil
}

func effectiveHost(c profile.MySQLConn, useReader bool) string {
	if useReader && c.ReaderHost != "" {
		return c.ReaderHost
	}
	return c.Host
}

func effectivePort(c profile.MySQLConn) int {
	if c.Port <= 0 {
		return 3306
	}
	return c.Port
}

func openDB(c profile.MySQLConn, host string) (*sql.DB, error) {
	if host == "" {
		return nil, errors.New("host is required")
	}
	if c.Username == "" {
		return nil, errors.New("username is required")
	}
	port := effectivePort(c)
	tlsCfg, err := resolveTLSConfig(c)
	if err != nil {
		return nil, err
	}

	netName := "tcp"
	if c.SSHEnabled {
		dialName, err := registerSSHDialer(c)
		if err != nil {
			return nil, err
		}
		netName = dialName
	}

	mc := mysql.NewConfig()
	mc.User = c.Username
	mc.Passwd = c.Password
	mc.Net = netName
	mc.Addr = net.JoinHostPort(host, strconv.Itoa(port))
	mc.DBName = c.Database
	mc.TLSConfig = tlsCfg
	mc.Timeout = 10 * time.Second
	mc.ReadTimeout = 30 * time.Second
	mc.WriteTimeout = 30 * time.Second
	mc.InterpolateParams = true
	mc.AllowNativePasswords = true

	if c.AuthMode == "iam" {
		mc.AllowCleartextPasswords = true
		mc.Passwd = ""
		if err := mc.Apply(mysql.BeforeConnect(func(ctx context.Context, cfg *mysql.Config) error {
			token, err := buildAuroraIAMToken(ctx, c, host, port)
			if err != nil {
				return err
			}
			cfg.Passwd = token
			return nil
		})); err != nil {
			return nil, fmt.Errorf("configure IAM auth hook: %w", err)
		}
	}

	connector, err := mysql.NewConnector(mc)
	if err != nil {
		return nil, fmt.Errorf("create MySQL connector: %w", err)
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(6)
	db.SetMaxIdleConns(2)
	// Keep lifetime below AWS Aurora's 15-minute IAM token expiration.
	db.SetConnMaxLifetime(10 * time.Minute)
	db.SetConnMaxIdleTime(2 * time.Minute)
	return db, nil
}

func connFingerprint(c profile.MySQLConn, host string) string {
	b, _ := json.Marshal(struct {
		Conn profile.MySQLConn
		Host string
	}{Conn: c, Host: host})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (s *Service) pool(connName string) (*sql.DB, profile.MySQLConn, bool, error) {
	c, err := s.store.GetMySQL(connName)
	if err != nil {
		return nil, profile.MySQLConn{}, false, err
	}
	useReader := s.isUsingReader(c)
	host := effectiveHost(c, useReader)
	fp := connFingerprint(c, host)
	key := connName + "\x00" + host

	s.mu.Lock()
	if existing, ok := s.pools[key]; ok && existing.fingerprint == fp {
		db := existing.db
		s.mu.Unlock()
		return db, c, useReader, nil
	}
	s.mu.Unlock()

	db, err := openDB(c, host)
	if err != nil {
		return nil, profile.MySQLConn{}, false, err
	}

	s.mu.Lock()
	if old, ok := s.pools[key]; ok {
		_ = old.db.Close()
	}
	s.pools[key] = &cachedPool{fingerprint: fp, db: db}
	s.mu.Unlock()
	return db, c, useReader, nil
}

func (s *Service) ensureWritable(c profile.MySQLConn, useReader bool) error {
	if useReader {
		return errors.New("当前处于 Aurora Reader 只读节点，无法执行写操作")
	}
	if c.ReadOnly {
		return errors.New("当前连接已开启只读保护，无法执行写操作")
	}
	return nil
}

// TestConn verifies connectivity and reports MySQL / Aurora version metadata.
func (s *Service) TestConn(c profile.MySQLConn) (ConnTestResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	host := effectiveHost(c, c.ReadOnly && c.ReaderHost != "")
	port := effectivePort(c)
	db, err := openDB(c, host)
	if err != nil {
		return ConnTestResult{}, err
	}
	defer func() { _ = db.Close() }()

	start := time.Now()
	if err := db.PingContext(ctx); err != nil {
		return ConnTestResult{}, fmt.Errorf("connect %s:%d: %w", host, port, err)
	}

	var version, comment string
	var currentDB sql.NullString
	var readOnly int
	if err := db.QueryRowContext(ctx, "SELECT VERSION(), @@version_comment, DATABASE(), @@read_only").Scan(
		&version, &comment, &currentDB, &readOnly,
	); err != nil {
		return ConnTestResult{}, fmt.Errorf("query server info: %w", err)
	}

	auroraVer := detectAuroraVersion(ctx, db)
	dbCount := 0
	if rows, err := db.QueryContext(ctx, "SHOW DATABASES"); err == nil {
		for rows.Next() {
			var name string
			if rows.Scan(&name) == nil {
				dbCount++
			}
		}
		_ = rows.Close()
	}

	return ConnTestResult{
		Host:           host,
		Port:           port,
		Version:        version,
		VersionComment: comment,
		AuroraVersion:  auroraVer,
		IsAurora:       auroraVer != "" || c.IsAurora,
		ReadOnly:       readOnly != 0 || c.ReadOnly,
		CurrentDB:      currentDB.String,
		Databases:      dbCount,
		ElapsedMs:      time.Since(start).Milliseconds(),
	}, nil
}

// ServerInfo returns version, endpoint role, and Aurora cluster topology.
func (s *Service) ServerInfo(connName string) (ServerInfo, error) {
	db, c, useReader, err := s.pool(connName)
	if err != nil {
		return ServerInfo{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	var version, comment string
	var currentDB sql.NullString
	var readOnly int
	if err := db.QueryRowContext(ctx, "SELECT VERSION(), @@version_comment, DATABASE(), @@read_only").Scan(
		&version, &comment, &currentDB, &readOnly,
	); err != nil {
		return ServerInfo{}, fmt.Errorf("query server info: %w", err)
	}

	auroraVer := detectAuroraVersion(ctx, db)
	isAurora := auroraVer != "" || c.IsAurora
	var instances []AuroraInstance
	if isAurora {
		instances = queryAuroraTopology(ctx, db)
	}

	authMode := c.AuthMode
	if authMode == "" {
		authMode = "password"
	}
	tlsMode := c.TLSMode
	if tlsMode == "" {
		if isAurora || authMode == "iam" {
			tlsMode = "aws-rds"
		} else {
			tlsMode = "preferred"
		}
	}

	return ServerInfo{
		Version:         version,
		VersionComment:  comment,
		AuroraVersion:   auroraVer,
		IsAurora:        isAurora,
		ReadOnly:        readOnly != 0 || c.ReadOnly || useReader,
		ActiveHost:      effectiveHost(c, useReader),
		WriterHost:      c.Host,
		ReaderHost:      c.ReaderHost,
		HasReader:       c.ReaderHost != "",
		UsingReader:     useReader,
		CurrentDB:       currentDB.String,
		TLSMode:         tlsMode,
		AuthMode:        authMode,
		AuroraInstances: instances,
	}, nil
}

// ListDatabases returns all visible databases with table counts.
func (s *Service) ListDatabases(connName string) ([]DatabaseInfo, error) {
	db, _, _, err := s.pool(connName)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	rows, err := db.QueryContext(ctx, "SHOW DATABASES")
	if err != nil {
		return nil, fmt.Errorf("list databases: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	counts := make(map[string]int)
	if cRows, err := db.QueryContext(ctx, "SELECT TABLE_SCHEMA, COUNT(*) FROM INFORMATION_SCHEMA.TABLES GROUP BY TABLE_SCHEMA"); err == nil {
		for cRows.Next() {
			var schema string
			var cnt int
			if cRows.Scan(&schema, &cnt) == nil {
				counts[schema] = cnt
			}
		}
		_ = cRows.Close()
	}

	out := make([]DatabaseInfo, 0, len(names))
	for _, name := range names {
		out = append(out, DatabaseInfo{
			Name:       name,
			IsSystem:   systemDatabases[strings.ToLower(name)],
			TableCount: counts[name],
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsSystem != out[j].IsSystem {
			return !out[i].IsSystem
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// CreateDatabase creates a new database with optional charset and collation.
func (s *Service) CreateDatabase(connName, name, charset, collation string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("database name is required")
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
	sb.WriteString("CREATE DATABASE ")
	sb.WriteString(quoteIdent(name))
	if cs := strings.TrimSpace(charset); cs != "" {
		if !isSafeCharsetToken(cs) {
			return fmt.Errorf("invalid charset %q", cs)
		}
		sb.WriteString(" CHARACTER SET ")
		sb.WriteString(cs)
	}
	if col := strings.TrimSpace(collation); col != "" {
		if !isSafeCharsetToken(col) {
			return fmt.Errorf("invalid collation %q", col)
		}
		sb.WriteString(" COLLATE ")
		sb.WriteString(col)
	}
	if _, err := db.ExecContext(ctx, sb.String()); err != nil {
		return fmt.Errorf("create database %q: %w", name, err)
	}
	return nil
}

func isSafeCharsetToken(v string) bool {
	for _, r := range v {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' {
			return false
		}
	}
	return v != ""
}

// ListTables returns all tables and views in a database.
func (s *Service) ListTables(connName, database string) ([]TableSummary, error) {
	if database == "" {
		return nil, errors.New("database is required")
	}
	db, _, _, err := s.pool(connName)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	rows, err := db.QueryContext(ctx, `
		SELECT
			TABLE_NAME,
			TABLE_TYPE,
			COALESCE(ENGINE, ''),
			COALESCE(TABLE_ROWS, 0),
			COALESCE(DATA_LENGTH, 0),
			COALESCE(INDEX_LENGTH, 0),
			COALESCE(TABLE_COMMENT, ''),
			COALESCE(DATE_FORMAT(CREATE_TIME, '%Y-%m-%d %H:%i:%s'), '')
		FROM INFORMATION_SCHEMA.TABLES
		WHERE TABLE_SCHEMA = ?
		ORDER BY TABLE_TYPE ASC, TABLE_NAME ASC
	`, database)
	if err != nil {
		return nil, fmt.Errorf("list tables in %q: %w", database, err)
	}
	defer func() { _ = rows.Close() }()

	out := []TableSummary{}
	for rows.Next() {
		var t TableSummary
		if err := rows.Scan(&t.Name, &t.Type, &t.Engine, &t.Rows, &t.DataLength, &t.IndexLength, &t.Comment, &t.CreateTime); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// DescribeTable returns columns, indexes, primary keys, and CREATE TABLE DDL.
func (s *Service) DescribeTable(connName, database, table string) (TableSchema, error) {
	if database == "" || table == "" {
		return TableSchema{}, errors.New("database and table are required")
	}
	db, _, _, err := s.pool(connName)
	if err != nil {
		return TableSchema{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	schema := TableSchema{
		Database:   database,
		Table:      table,
		PrimaryKey: []string{},
		Columns:    []ColumnInfo{},
		Indexes:    []IndexInfo{},
	}

	_ = db.QueryRowContext(ctx, `
		SELECT COALESCE(ENGINE, ''), COALESCE(TABLE_COMMENT, '')
		FROM INFORMATION_SCHEMA.TABLES
		WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
	`, database, table).Scan(&schema.Engine, &schema.Comment)

	colRows, err := db.QueryContext(ctx, `
		SELECT
			COLUMN_NAME,
			DATA_TYPE,
			COLUMN_TYPE,
			IS_NULLABLE,
			COALESCE(COLUMN_KEY, ''),
			COLUMN_DEFAULT,
			COALESCE(EXTRA, ''),
			COALESCE(COLUMN_COMMENT, ''),
			COALESCE(CHARACTER_SET_NAME, ''),
			COALESCE(COLLATION_NAME, '')
		FROM INFORMATION_SCHEMA.COLUMNS
		WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
		ORDER BY ORDINAL_POSITION ASC
	`, database, table)
	if err != nil {
		return TableSchema{}, fmt.Errorf("describe columns of %s.%s: %w", database, table, err)
	}
	defer func() { _ = colRows.Close() }()

	for colRows.Next() {
		var col ColumnInfo
		var nullable string
		var def sql.NullString
		if err := colRows.Scan(
			&col.Name, &col.DataType, &col.ColumnType, &nullable,
			&col.Key, &def, &col.Extra, &col.Comment, &col.Charset, &col.Collation,
		); err != nil {
			return TableSchema{}, err
		}
		col.Nullable = strings.EqualFold(nullable, "YES")
		col.HasDefault = def.Valid
		if def.Valid {
			col.Default = def.String
		}
		if col.Key == "PRI" {
			schema.PrimaryKey = append(schema.PrimaryKey, col.Name)
		}
		schema.Columns = append(schema.Columns, col)
	}
	if err := colRows.Err(); err != nil {
		return TableSchema{}, err
	}

	idxRows, err := db.QueryContext(ctx, `
		SELECT INDEX_NAME, COLUMN_NAME, NON_UNIQUE, COALESCE(INDEX_TYPE, '')
		FROM INFORMATION_SCHEMA.STATISTICS
		WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
		ORDER BY INDEX_NAME ASC, SEQ_IN_INDEX ASC
	`, database, table)
	if err == nil {
		defer func() { _ = idxRows.Close() }()
		idxMap := make(map[string]*IndexInfo)
		var order []string
		for idxRows.Next() {
			var idxName, colName, idxType string
			var nonUnique int
			if err := idxRows.Scan(&idxName, &colName, &nonUnique, &idxType); err != nil {
				continue
			}
			entry, ok := idxMap[idxName]
			if !ok {
				entry = &IndexInfo{
					Name:    idxName,
					Unique:  nonUnique == 0,
					Primary: idxName == "PRIMARY",
					Type:    idxType,
				}
				idxMap[idxName] = entry
				order = append(order, idxName)
			}
			entry.Columns = append(entry.Columns, colName)
		}
		sort.Slice(order, func(i, j int) bool {
			if order[i] == "PRIMARY" {
				return true
			}
			if order[j] == "PRIMARY" {
				return false
			}
			return order[i] < order[j]
		})
		for _, name := range order {
			schema.Indexes = append(schema.Indexes, *idxMap[name])
		}
	}

	// SHOW CREATE TABLE returns 2 columns for tables and 4 columns for views.
	if ddlRows, err := db.QueryContext(ctx, fmt.Sprintf("SHOW CREATE TABLE %s.%s", quoteIdent(database), quoteIdent(table))); err == nil {
		defer func() { _ = ddlRows.Close() }()
		if cols, err := ddlRows.Columns(); err == nil && len(cols) >= 2 && ddlRows.Next() {
			dest := make([]sql.RawBytes, len(cols))
			ptrs := make([]any, len(cols))
			for i := range dest {
				ptrs[i] = &dest[i]
			}
			if ddlRows.Scan(ptrs...) == nil {
				schema.CreateDDL = string(dest[1])
			}
		}
	}

	return schema, nil
}

// DropTable drops a table or view from the given database.
func (s *Service) DropTable(connName, database, table string) error {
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

	var tableType string
	_ = db.QueryRowContext(ctx, "SELECT TABLE_TYPE FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?", database, table).Scan(&tableType)

	stmt := "DROP TABLE "
	if strings.EqualFold(tableType, "VIEW") {
		stmt = "DROP VIEW "
	}
	if _, err := db.ExecContext(ctx, stmt+quoteIdent(database)+"."+quoteIdent(table)); err != nil {
		return fmt.Errorf("drop %s.%s: %w", database, table, err)
	}
	return nil
}

var allowedFilterOps = map[string]bool{
	"=":           true,
	"!=":          true,
	"LIKE":        true,
	">":           true,
	"<":           true,
	">=":          true,
	"<=":          true,
	"IS NULL":     true,
	"IS NOT NULL": true,
}

// QueryTableRows fetches one page of rows with optional filtering and sorting.
func (s *Service) QueryTableRows(connName, database, table string, req TableRowsRequest) (TableRowsResult, error) {
	if database == "" || table == "" {
		return TableRowsResult{}, errors.New("database and table are required")
	}
	db, _, _, err := s.pool(connName)
	if err != nil {
		return TableRowsResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	page := req.Page
	if page < 1 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 500 {
		pageSize = 500
	}

	// Load valid column names and primary keys to prevent arbitrary identifier injection.
	colSet := make(map[string]bool)
	var pkCols []string
	colRows, err := db.QueryContext(ctx, `
		SELECT COLUMN_NAME, COALESCE(COLUMN_KEY, '')
		FROM INFORMATION_SCHEMA.COLUMNS
		WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
		ORDER BY ORDINAL_POSITION ASC
	`, database, table)
	if err != nil {
		return TableRowsResult{}, fmt.Errorf("inspect columns of %s.%s: %w", database, table, err)
	}
	for colRows.Next() {
		var name, key string
		if err := colRows.Scan(&name, &key); err == nil {
			colSet[name] = true
			if key == "PRI" {
				pkCols = append(pkCols, name)
			}
		}
	}
	_ = colRows.Close()

	var whereSQL string
	var args []any
	if req.FilterCol != "" && req.FilterOp != "" {
		if !colSet[req.FilterCol] {
			return TableRowsResult{}, fmt.Errorf("unknown filter column %q", req.FilterCol)
		}
		op := strings.ToUpper(strings.TrimSpace(req.FilterOp))
		if !allowedFilterOps[op] {
			return TableRowsResult{}, fmt.Errorf("unsupported filter operator %q", req.FilterOp)
		}
		if op == "IS NULL" || op == "IS NOT NULL" {
			whereSQL = fmt.Sprintf(" WHERE %s %s", quoteIdent(req.FilterCol), op)
		} else {
			whereSQL = fmt.Sprintf(" WHERE %s %s ?", quoteIdent(req.FilterCol), op)
			args = append(args, req.FilterVal)
		}
	}

	var orderSQL string
	if req.SortCol != "" {
		if !colSet[req.SortCol] {
			return TableRowsResult{}, fmt.Errorf("unknown sort column %q", req.SortCol)
		}
		dir := "ASC"
		if strings.EqualFold(req.SortDir, "desc") {
			dir = "DESC"
		}
		orderSQL = fmt.Sprintf(" ORDER BY %s %s", quoteIdent(req.SortCol), dir)
	}

	fqTable := quoteIdent(database) + "." + quoteIdent(table)
	start := time.Now()

	var total int64
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+fqTable+whereSQL, args...).Scan(&total); err != nil {
		return TableRowsResult{}, fmt.Errorf("count rows: %w", err)
	}

	offset := (page - 1) * pageSize
	dataArgs := append(append([]any{}, args...), pageSize, offset)
	rows, err := db.QueryContext(ctx, fmt.Sprintf("SELECT * FROM %s%s%s LIMIT ? OFFSET ?", fqTable, whereSQL, orderSQL), dataArgs...)
	if err != nil {
		return TableRowsResult{}, fmt.Errorf("query rows: %w", err)
	}
	defer func() { _ = rows.Close() }()

	cols, data, _, err := scanRows(rows, pageSize)
	if err != nil {
		return TableRowsResult{}, err
	}

	return TableRowsResult{
		Columns:    cols,
		Rows:       data,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		HasMore:    int64(offset+len(data)) < total,
		ElapsedMs:  time.Since(start).Milliseconds(),
		PrimaryKey: pkCols,
	}, nil
}

// InsertRow inserts a new row into database.table.
func (s *Service) InsertRow(connName, database, table string, values map[string]CellInput) error {
	if database == "" || table == "" {
		return errors.New("database and table are required")
	}
	if len(values) == 0 {
		return errors.New("at least one column value is required")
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

	colNames := make([]string, 0, len(values))
	for k := range values {
		colNames = append(colNames, k)
	}
	sort.Strings(colNames)

	quotedCols := make([]string, len(colNames))
	placeholders := make([]string, len(colNames))
	args := make([]any, len(colNames))
	for i, col := range colNames {
		quotedCols[i] = quoteIdent(col)
		placeholders[i] = "?"
		v := values[col]
		if v.IsNull {
			args[i] = nil
		} else {
			args[i] = v.Value
		}
	}

	q := fmt.Sprintf("INSERT INTO %s.%s (%s) VALUES (%s)",
		quoteIdent(database), quoteIdent(table),
		strings.Join(quotedCols, ", "),
		strings.Join(placeholders, ", "),
	)
	if _, err := db.ExecContext(ctx, q, args...); err != nil {
		return fmt.Errorf("insert row: %w", err)
	}
	return nil
}

// UpdateRow updates one row identified by keys.
func (s *Service) UpdateRow(connName, database, table string, keys map[string]CellInput, updates map[string]CellInput) error {
	if database == "" || table == "" {
		return errors.New("database and table are required")
	}
	if len(keys) == 0 {
		return errors.New("row key is required for update")
	}
	if len(updates) == 0 {
		return errors.New("no columns to update")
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

	setCols := make([]string, 0, len(updates))
	for k := range updates {
		setCols = append(setCols, k)
	}
	sort.Strings(setCols)

	var setParts []string
	var args []any
	for _, col := range setCols {
		setParts = append(setParts, quoteIdent(col)+" = ?")
		v := updates[col]
		if v.IsNull {
			args = append(args, nil)
		} else {
			args = append(args, v.Value)
		}
	}

	whereClause, whereArgs := buildKeyWhere(keys)
	args = append(args, whereArgs...)

	q := fmt.Sprintf("UPDATE %s.%s SET %s WHERE %s LIMIT 1",
		quoteIdent(database), quoteIdent(table),
		strings.Join(setParts, ", "),
		whereClause,
	)
	if _, err := db.ExecContext(ctx, q, args...); err != nil {
		return fmt.Errorf("update row: %w", err)
	}
	return nil
}

// DeleteRows deletes one or more rows identified by their key maps.
func (s *Service) DeleteRows(connName, database, table string, keyRows []map[string]CellInput) (int64, error) {
	if database == "" || table == "" {
		return 0, errors.New("database and table are required")
	}
	if len(keyRows) == 0 {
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

	var totalDeleted int64
	fqTable := quoteIdent(database) + "." + quoteIdent(table)
	for _, keys := range keyRows {
		if len(keys) == 0 {
			return totalDeleted, errors.New("empty row key in delete request")
		}
		whereClause, args := buildKeyWhere(keys)
		res, err := db.ExecContext(ctx, fmt.Sprintf("DELETE FROM %s WHERE %s LIMIT 1", fqTable, whereClause), args...)
		if err != nil {
			return totalDeleted, fmt.Errorf("delete row: %w", err)
		}
		if n, err := res.RowsAffected(); err == nil {
			totalDeleted += n
		}
	}
	return totalDeleted, nil
}

func buildKeyWhere(keys map[string]CellInput) (string, []any) {
	cols := make([]string, 0, len(keys))
	for k := range keys {
		cols = append(cols, k)
	}
	sort.Strings(cols)
	parts := make([]string, 0, len(cols))
	args := make([]any, 0, len(cols))
	for _, col := range cols {
		v := keys[col]
		if v.IsNull {
			parts = append(parts, quoteIdent(col)+" IS NULL")
		} else {
			parts = append(parts, quoteIdent(col)+" = ?")
			args = append(args, v.Value)
		}
	}
	return strings.Join(parts, " AND "), args
}

// ExecSQL runs one or more SQL statements against the active connection and
// optional database context.
func (s *Service) ExecSQL(connName, database, query string, maxRows int) (SQLResult, error) {
	stmts := splitStatements(query)
	if len(stmts) == 0 {
		return SQLResult{}, errors.New("SQL 语句为空")
	}
	if maxRows <= 0 {
		maxRows = defaultSQLRows
	}
	if maxRows > maxSQLRowsCap {
		maxRows = maxSQLRowsCap
	}

	db, c, useReader, err := s.pool(connName)
	if err != nil {
		return SQLResult{}, err
	}
	readOnly := useReader || c.ReadOnly
	if readOnly {
		for _, stmt := range stmts {
			if isMutatingStatement(stmt) {
				return SQLResult{}, s.ensureWritable(c, useReader)
			}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	conn, err := db.Conn(ctx)
	if err != nil {
		return SQLResult{}, fmt.Errorf("acquire connection: %w", err)
	}
	defer func() { _ = conn.Close() }()

	if database != "" {
		if _, err := conn.ExecContext(ctx, "USE "+quoteIdent(database)); err != nil {
			return SQLResult{}, fmt.Errorf("select database %q: %w", database, err)
		}
	}
	if readOnly {
		if _, err := conn.ExecContext(ctx, "SET SESSION TRANSACTION READ ONLY"); err == nil {
			defer func() {
				resetCtx, resetCancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer resetCancel()
				_, _ = conn.ExecContext(resetCtx, "SET SESSION TRANSACTION READ WRITE")
			}()
		}
	}

	totalStart := time.Now()
	result := SQLResult{Statements: make([]StatementResult, 0, len(stmts))}

	for _, stmt := range stmts {
		stStart := time.Now()
		if isQueryStatement(stmt) {
			rows, err := conn.QueryContext(ctx, stmt)
			if err != nil {
				return SQLResult{}, err
			}
			cols, data, truncated, scanErr := scanRows(rows, maxRows)
			_ = rows.Close()
			if scanErr != nil {
				return SQLResult{}, scanErr
			}
			result.Statements = append(result.Statements, StatementResult{
				SQL:       stmt,
				IsQuery:   true,
				Columns:   cols,
				Rows:      data,
				Truncated: truncated,
				ElapsedMs: time.Since(stStart).Milliseconds(),
			})
		} else {
			execRes, err := conn.ExecContext(ctx, stmt)
			if err != nil {
				return SQLResult{}, err
			}
			affected, _ := execRes.RowsAffected()
			lastID, _ := execRes.LastInsertId()
			mutated := isMutatingStatement(stmt)
			if mutated {
				result.Mutated = true
			}
			result.Statements = append(result.Statements, StatementResult{
				SQL:          stmt,
				IsQuery:      false,
				RowsAffected: affected,
				LastInsertID: lastID,
				ElapsedMs:    time.Since(stStart).Milliseconds(),
				Mutated:      mutated,
			})
		}
	}

	result.TotalElapsedMs = time.Since(totalStart).Milliseconds()
	return result, nil
}

func scanRows(rows *sql.Rows, maxRows int) ([]ColumnMeta, [][]Cell, bool, error) {
	colTypes, err := rows.ColumnTypes()
	if err != nil {
		return nil, nil, false, err
	}
	cols := make([]ColumnMeta, len(colTypes))
	for i, ct := range colTypes {
		cols[i] = ColumnMeta{
			Name: ct.Name(),
			Type: ct.DatabaseTypeName(),
		}
	}

	raw := make([]sql.RawBytes, len(cols))
	dest := make([]any, len(cols))
	for i := range raw {
		dest[i] = &raw[i]
	}

	data := make([][]Cell, 0)
	truncated := false
	for rows.Next() {
		if maxRows > 0 && len(data) >= maxRows {
			truncated = true
			break
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, nil, false, err
		}
		row := make([]Cell, len(cols))
		for i, b := range raw {
			if b == nil {
				row[i] = Cell{IsNull: true}
				continue
			}
			if isBinaryColumn(cols[i].Type) || !utf8.Valid(b) {
				row[i] = Cell{
					Value:    "0x" + hex.EncodeToString(b),
					IsBinary: true,
				}
				continue
			}
			row[i] = Cell{Value: string(b)}
		}
		data = append(data, row)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, false, err
	}
	return cols, data, truncated, nil
}

func isBinaryColumn(dbType string) bool {
	t := strings.ToUpper(dbType)
	return strings.Contains(t, "BLOB") || strings.Contains(t, "BINARY") || t == "BIT" || t == "GEOMETRY"
}
