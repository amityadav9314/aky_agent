package tools

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/aky/aky_agent/internal/agent/llm"
	_ "github.com/mattn/go-sqlite3"
)

// DatabaseTool handles all interactions with a SQLite database.
type DatabaseTool struct {
	mu     sync.RWMutex
	dbPath string // Absolute path to the sqlite file
}

func NewDatabaseTool(dbPath string) *DatabaseTool {
	return &DatabaseTool{dbPath: dbPath}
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

	t.mu.RLock()
	defer t.mu.RUnlock()

	switch req.Action {
	case "query":
		return t.handleQuery(ctx, req.Params)
	case "insert":
		return t.handleInsert(ctx, req.Params)
	case "schema":
		return t.handleSchema(ctx, req.Params)
	default:
		return "", fmt.Errorf("unknown database action requested: %s", req.Action)
	}
}

// openDB opens a connection pool against the configured SQLite file.
func (t *DatabaseTool) openDB() (*sql.DB, error) {
	db, err := sql.Open("sqlite3", t.dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database at %s: %w", t.dbPath, err)
	}
	return db, nil
}

func (t *DatabaseTool) handleQuery(ctx context.Context, params json.RawMessage) (string, error) {
	var query struct {
		SQL string `json:"sql"`
	}
	if err := json.Unmarshal(params, &query); err != nil {
		return "", fmt.Errorf("error parsing query parameters: %w", err)
	}

	db, err := t.openDB()
	if err != nil {
		return "", err
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, query.SQL)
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

	db, err := t.openDB()
	if err != nil {
		return "", err
	}
	defer db.Close()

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

	placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(columns)), ", ")
	stmtSQL := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", data.Table, strings.Join(columns, ", "), placeholders)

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

	db, err := t.openDB()
	if err != nil {
		return "", err
	}
	defer db.Close()

	if _, err := db.ExecContext(ctx, schema.Definition); err != nil {
		return "", fmt.Errorf("schema initialization failed: %w", err)
	}

	return fmt.Sprintf("Database schema successfully processed using DDL: %s.", schema.Definition), nil
}

func mustMarshal(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}