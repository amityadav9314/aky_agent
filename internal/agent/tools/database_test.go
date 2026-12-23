package tools

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

const testSchemaDDL = `CREATE TABLE IF NOT EXISTS users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    age INTEGER,
    role TEXT DEFAULT 'user'
)`

// runAction builds the JSON request Run expects and executes it.
func runAction(t *testing.T, tool *DatabaseTool, action string, params map[string]any) (string, error) {
	t.Helper()

	paramsJSON, err := json.Marshal(params)
	if err != nil {
		t.Fatalf("failed to marshal params: %v", err)
	}
	reqJSON, err := json.Marshal(struct {
		Action string          `json:"action"`
		Params json.RawMessage `json:"params"`
	}{Action: action, Params: paramsJSON})
	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	return tool.Run(t.Context(), string(reqJSON))
}

func TestDatabaseTool(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.sqlite")
	tool := NewDatabaseTool(dbPath)

	// 1. Schema action: create the users table and seed one row via DDL+insert path.
	if _, err := runAction(t, tool, "schema", map[string]any{"schemaDefinition": testSchemaDDL}); err != nil {
		t.Fatalf("schema setup failed: %v", err)
	}

	seedRecords := []map[string]any{
		{"name": "Alice", "age": 25, "role": "admin"},
	}
	if _, err := runAction(t, tool, "insert", map[string]any{
		"tableName": "users",
		"records":   seedRecords,
	}); err != nil {
		t.Fatalf("seed insert failed: %v", err)
	}

	// 2. Query action: only Alice should match age > 20.
	resultsJSON, err := runAction(t, tool, "query", map[string]any{
		"sql": "SELECT name, age FROM users WHERE age > 20",
	})
	if err != nil {
		t.Fatalf("query failed: %v", err)
	}

	var results []map[string]any
	if err := json.Unmarshal([]byte(resultsJSON), &results); err != nil {
		t.Fatalf("failed to unmarshal query results: %v (raw: %s)", err, resultsJSON)
	}
	if len(results) != 1 {
		t.Errorf("expected 1 result, got %d (%s)", len(results), resultsJSON)
	} else if name, ok := results[0]["name"].(string); !ok || name != "Alice" {
		t.Errorf("expected user 'Alice', got %v", results[0])
	}

	// 3. Insert action: add two more records, then verify total count is 3.
	newRecords := []map[string]any{
		{"name": "Charlie", "age": 30},
		{"name": "Dana", "age": 25},
	}
	if _, err := runAction(t, tool, "insert", map[string]any{
		"tableName": "users",
		"records":   newRecords,
	}); err != nil {
		t.Fatalf("multi-record insert failed: %v", err)
	}

	countJSON, err := runAction(t, tool, "query", map[string]any{"sql": "SELECT COUNT(*) AS total FROM users"})
	if err != nil {
		t.Fatalf("count query failed: %v", err)
	}

	var counts []map[string]any
	if err := json.Unmarshal([]byte(countJSON), &counts); err != nil {
		t.Fatalf("failed to unmarshal count result: %v (raw: %s)", err, countJSON)
	}
	if len(counts) != 1 {
		t.Fatalf("expected 1 count row, got %d", len(counts))
	}

	total := counts[0]["total"]
	switch v := total.(type) {
	case int64:
		if v != 3 {
			t.Errorf("expected total user count 3, got %v", v)
		}
	case float64:
		if v != 3 {
			t.Errorf("expected total user count 3, got %v", v)
		}
	default:
		t.Errorf("unexpected count type %T (value %v)", total, total)
	}
}

func TestDatabaseToolUnknownAction(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.sqlite")
	tool := NewDatabaseTool(dbPath)

	if _, err := runAction(t, tool, "delete", map[string]any{}); err == nil {
		t.Errorf("expected error for unknown action 'delete', got nil")
	}
}