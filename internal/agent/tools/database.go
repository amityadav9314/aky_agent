package tools

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/aky/aky_agent/internal/agent/llm"
	_ "github.com/mattn/go-sqlite3"
)

var (
	validIdentifierRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	allowedDDLRe      = regexp.MustCompile(`(?is)^CREATE\s+(TABLE|INDEX|UNIQUE\s+INDEX|VIEW)\b`)
	mutatingKeywordRe = regexp.MustCompile(`(?i)\b(INSERT|UPDATE|DELETE|REPLACE|DROP|ALTER|CREATE|ATTACH|DETACH|PRAGMA|VACUUM)\b`)
)

// DatabaseTool handles all interactions with a SQLite database.
type DatabaseTool struct {
	mu     sync.RWMutex
	dbMu   sync.Mutex
	db     *sql.DB
	dbPath string // Absolute path to the sqlite file
}

func NewDatabaseTool(dbPath string) *DatabaseTool {
	return &DatabaseTool{dbPath: dbPath}
}

// Close closes the underlying SQLite connection pool if it has been opened.
func (t *DatabaseTool) Close() error {
	t.dbMu.Lock()
	defer t.dbMu.Unlock()

	if t.db == nil {
		return nil
	}
	err := t.db.Close()
	t.db = nil
	return err
}

func (t *DatabaseTool) Name() string {
	return "database_manager"
}

// ToolDefinition provides the structure and usage hints for the LLM.
func (t *DatabaseTool) ToolDefinition() llm.Tool {
	return llm.Tool{
		Type: "function",
		Function: llm.FunctionDescription{
			Name:        t.Name(),
			Description: "A tool to query and modify structured data stored in a local SQLite database file. Use this for business logic that requires transactional ACID properties, such as fetching user records or logging events.\n\nAVAILABLE ACTIONS (set 'action' accordingly):\n1. action='query': provide params.sql with a full SELECT statement; results are returned as a JSON array of row objects.\n2. action='insert': provide params.tableName and params.records (an array of objects); columns are derived from the record keys.\n3. action='schema': provide params.schemaDefinition with a DDL statement (CREATE TABLE, CREATE INDEX, etc.).",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action": map[string]any{
						"type":        "string",
						"description": "The database operation to perform (query, insert, schema).",
						"enum":        []string{"query", "insert", "schema"},
					},
					"params": map[string]any{
						"type":        "object",
						"description": "Parameters required for the chosen action: 'sql' for query; 'tableName' + 'records' for insert; 'schemaDefinition' for schema.",
					},
				},
				"required": []string{"action", "params"},
			},
		},
	}
}

// Run executes the database operation based on the LLM-provided structured input JSON.
func (t *DatabaseTool) Run(ctx context.Context, input string) (string, error) {
	var req struct {
		Action string          `json:"action"`
		Params json.RawMessage `json:"params"`
	}

	if err := json.Unmarshal([]byte(input), &req); err != nil {
		return "", fmt.Errorf("invalid arguments for database tool: %w", err)
	}

	switch req.Action {
	case "query":
		t.mu.RLock()
		defer t.mu.RUnlock()
		return t.handleQuery(ctx, req.Params)
	case "insert":
		t.mu.Lock()
		defer t.mu.Unlock()
		return t.handleInsert(ctx, req.Params)
	case "schema":
		t.mu.Lock()
		defer t.mu.Unlock()
		return t.handleSchema(ctx, req.Params)
	default:
		return "", fmt.Errorf("unknown database action requested: %s", req.Action)
	}
}

// getDB lazily opens and reuses a single connection pool against the configured SQLite file.
func (t *DatabaseTool) getDB() (*sql.DB, error) {
	t.dbMu.Lock()
	defer t.dbMu.Unlock()

	if t.db != nil {
		return t.db, nil
	}

	db, err := sql.Open("sqlite3", t.dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database at %s: %w", t.dbPath, err)
	}
	db.SetMaxOpenConns(1)

	if _, err := db.Exec("PRAGMA busy_timeout = 5000;"); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to configure sqlite busy_timeout: %w", err)
	}

	t.db = db
	return t.db, nil
}

func (t *DatabaseTool) handleQuery(ctx context.Context, params json.RawMessage) (string, error) {
	var query struct {
		SQL string `json:"sql"`
	}
	if err := json.Unmarshal(params, &query); err != nil {
		return "", fmt.Errorf("error parsing query parameters: %w", err)
	}

	cleanSQL, err := validateReadOnlyQuery(query.SQL)
	if err != nil {
		return "", err
	}

	db, err := t.getDB()
	if err != nil {
		return "", err
	}

	rows, err := db.QueryContext(ctx, cleanSQL)
	if err != nil {
		return "", fmt.Errorf("sql query failed: %w", err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return "", fmt.Errorf("failed to read result columns: %w", err)
	}

	results := []map[string]any{}
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}

		if err := rows.Scan(pointers...); err != nil {
			return "", fmt.Errorf("failed to scan row: %w", err)
		}

		rowMap := make(map[string]any)
		for i, colName := range columns {
			val := values[i]
			if b, ok := val.([]byte); ok {
				rowMap[colName] = string(b)
			} else {
				rowMap[colName] = val
			}
		}
		results = append(results, rowMap)
	}

	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("row iteration failed: %w", err)
	}

	return mustMarshal(results), nil
}

func (t *DatabaseTool) handleInsert(ctx context.Context, params json.RawMessage) (string, error) {
	var data struct {
		Table   string           `json:"tableName"`
		Records []map[string]any `json:"records"`
	}
	if err := json.Unmarshal(params, &data); err != nil {
		return "", fmt.Errorf("error parsing insert parameters: %w", err)
	}
	if len(data.Records) == 0 {
		return "", fmt.Errorf("no records provided for insertion")
	}

	quotedTable, err := quoteIdentifier(data.Table)
	if err != nil {
		return "", fmt.Errorf("invalid table name: %w", err)
	}

	db, err := t.getDB()
	if err != nil {
		return "", err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("failed to start transaction: %w", err)
	}
	defer tx.Rollback()

	// Derive columns from the union of record keys (sorted for deterministic ordering).
	colSet := make(map[string]bool)
	for _, rec := range data.Records {
		for k := range rec {
			colSet[k] = true
		}
	}
	columns := make([]string, 0, len(colSet))
	for k := range colSet {
		columns = append(columns, k)
	}
	sort.Strings(columns)

	quotedColumns := make([]string, len(columns))
	for i, col := range columns {
		quoted, err := quoteIdentifier(col)
		if err != nil {
			return "", fmt.Errorf("invalid column name: %w", err)
		}
		quotedColumns[i] = quoted
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(columns)), ", ")
	stmtSQL := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", quotedTable, strings.Join(quotedColumns, ", "), placeholders)

	stmt, err := tx.PrepareContext(ctx, stmtSQL)
	if err != nil {
		return "", fmt.Errorf("failed to prepare insert statement: %w", err)
	}
	defer stmt.Close()

	for i, record := range data.Records {
		values := make([]any, len(columns))
		for j, col := range columns {
			if v, ok := record[col]; ok {
				values[j] = v
			}
		}
		if _, err := stmt.ExecContext(ctx, values...); err != nil {
			return "", fmt.Errorf("failed to insert record %d: %w", i+1, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("transaction commit failed: %w", err)
	}

	return fmt.Sprintf("Successfully inserted %d records into table '%s'.", len(data.Records), data.Table), nil
}

func (t *DatabaseTool) handleSchema(ctx context.Context, params json.RawMessage) (string, error) {
	var schema struct {
		Definition string `json:"schemaDefinition"`
	}
	if err := json.Unmarshal(params, &schema); err != nil {
		return "", fmt.Errorf("error parsing schema parameters: %w", err)
	}

	cleanDDL, err := validateSchemaDDL(schema.Definition)
	if err != nil {
		return "", err
	}

	db, err := t.getDB()
	if err != nil {
		return "", err
	}

	if _, err := db.ExecContext(ctx, cleanDDL); err != nil {
		return "", fmt.Errorf("schema initialization failed: %w", err)
	}

	return fmt.Sprintf("Database schema successfully processed using DDL: %s.", cleanDDL), nil
}

func quoteIdentifier(name string) (string, error) {
	if !validIdentifierRe.MatchString(name) {
		return "", fmt.Errorf("%q must contain only letters, digits, and underscores, and cannot start with a digit", name)
	}
	return `"` + name + `"`, nil
}

func normalizeSingleStatement(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("sql statement cannot be empty")
	}
	s = strings.TrimSpace(strings.TrimSuffix(s, ";"))
	if s == "" {
		return "", fmt.Errorf("sql statement cannot be empty")
	}
	if containsUnquotedSemicolon(s) {
		return "", fmt.Errorf("multiple SQL statements are not allowed")
	}
	return s, nil
}

func validateReadOnlyQuery(raw string) (string, error) {
	s, err := normalizeSingleStatement(raw)
	if err != nil {
		return "", err
	}

	unquoted := stripStringLiterals(s)
	trimmed := strings.TrimSpace(unquoted)
	upper := strings.ToUpper(trimmed)

	if !strings.HasPrefix(upper, "SELECT ") && !strings.HasPrefix(upper, "SELECT\t") && !strings.HasPrefix(upper, "SELECT\n") &&
		!strings.HasPrefix(upper, "WITH ") && !strings.HasPrefix(upper, "WITH\t") && !strings.HasPrefix(upper, "WITH\n") {
		return "", fmt.Errorf("query action only allows read-only SELECT statements")
	}

	if mutatingKeywordRe.MatchString(unquoted) {
		return "", fmt.Errorf("query action cannot contain data-modifying or DDL statements")
	}

	return s, nil
}

func validateSchemaDDL(raw string) (string, error) {
	s, err := normalizeSingleStatement(raw)
	if err != nil {
		return "", err
	}
	if !allowedDDLRe.MatchString(stripStringLiterals(s)) {
		return "", fmt.Errorf("schema action only allows CREATE TABLE, CREATE INDEX, CREATE UNIQUE INDEX, or CREATE VIEW statements")
	}
	return s, nil
}

// containsUnquotedSemicolon reports whether s contains a semicolon outside single/double-quoted literals.
func containsUnquotedSemicolon(s string) bool {
	var quote byte
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if ch == quote {
				if i+1 < len(s) && s[i+1] == quote {
					i++ // skip escaped quote
				} else {
					quote = 0
				}
			}
			continue
		}
		if ch == '\'' || ch == '"' {
			quote = ch
		} else if ch == ';' {
			return true
		}
	}
	return false
}

// stripStringLiterals replaces single-quoted SQL string literal contents with spaces
// so keyword checks do not falsely trigger on literal values.
func stripStringLiterals(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inString := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inString {
			if ch == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					i++ // skip escaped single quote
					continue
				}
				inString = false
				b.WriteByte('\'')
			}
			continue
		}
		if ch == '\'' {
			inString = true
			b.WriteByte('\'')
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}

func mustMarshal(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}