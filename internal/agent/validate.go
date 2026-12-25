package agent

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ValidateToolArguments checks the LLM-generated JSON arguments for a tool
// call against the JSON Schema declared in the tool's ToolDefinition().
//
// It validates the subset of JSON Schema used by this codebase's tools:
// type, required, properties, items, enum, additionalProperties, plus the
// basic string/number/array bounds (minLength, maxLength, minimum,
// maximum, exclusiveMinimum, exclusiveMaximum, minItems, maxItems).
// Unknown keywords are ignored so schemas served by external MCP servers
// do not break validation.
//
// An empty arguments string is treated as "{}". A tool with no schema
// (Parameters not a map) is not validated. The first violation found is
// returned as a descriptive error intended to be fed back to the LLM so it
// can self-correct, rather than executing the tool with bad arguments.
func ValidateToolArguments(tool Tool, arguments string) error {
	schema, ok := tool.ToolDefinition().Function.Parameters.(map[string]any)
	if !ok || schema == nil {
		return nil
	}

	trimmed := strings.TrimSpace(arguments)
	var args map[string]any
	if trimmed == "" {
		args = map[string]any{}
	} else {
		dec := json.NewDecoder(strings.NewReader(trimmed))
		dec.UseNumber()
		if err := dec.Decode(&args); err != nil {
			return fmt.Errorf("arguments are not valid JSON: %w", err)
		}
		if dec.More() {
			return fmt.Errorf("arguments must be a single JSON object")
		}
		if args == nil {
			return fmt.Errorf("arguments must be a JSON object, got null")
		}
	}

	return validateValue("$", args, schema)
}

func validateValue(path string, value any, schema map[string]any) error {
	if raw, ok := schema["type"]; ok {
		if !typeMatches(raw, value) {
			return fmt.Errorf("%s: expected type %s, got %s", path, jsonString(raw), typeName(value))
		}
	}

	if raw, ok := schema["enum"]; ok {
		if !enumContains(raw, value) {
			return fmt.Errorf("%s: value %s is not one of %s", path, jsonString(value), jsonString(raw))
		}
	}

	switch v := value.(type) {
	case map[string]any:
		return validateObject(path, v, schema)
	case []any:
		return validateArray(path, v, schema)
	case string:
		if min, ok := numberValue(schema["minLength"]); ok && utf8.RuneCountInString(v) < int(min) {
			return fmt.Errorf("%s: string length %d is below minLength %d", path, utf8.RuneCountInString(v), int(min))
		}
		if max, ok := numberValue(schema["maxLength"]); ok && utf8.RuneCountInString(v) > int(max) {
			return fmt.Errorf("%s: string length %d exceeds maxLength %d", path, utf8.RuneCountInString(v), int(max))
		}
	case json.Number:
		if err := validateNumber(path, v, schema); err != nil {
			return err
		}
	case float64:
		if err := validateNumber(path, json.Number(strconv.FormatFloat(v, 'f', -1, 64)), schema); err != nil {
			return err
		}
	}
	return nil
}

func validateObject(path string, obj map[string]any, schema map[string]any) error {
	for _, name := range stringList(schema["required"]) {
		if _, ok := obj[name]; !ok {
			return fmt.Errorf("%s: missing required parameter %q", path, name)
		}
	}

	properties, _ := schemaMap(schema["properties"])
	for name, propValue := range obj {
		if propSchema, ok := properties[name]; ok {
			if m, isMap := propSchema.(map[string]any); isMap {
				if err := validateValue(path+"."+name, propValue, m); err != nil {
					return err
				}
				continue
			}
		}
		if extra, isSchema := schema["additionalProperties"].(map[string]any); isSchema && properties[name] == nil {
			if err := validateValue(path+"."+name, propValue, extra); err != nil {
				return err
			}
		}
	}

	if forbidden, ok := schema["additionalProperties"].(bool); ok && !forbidden {
		for name := range obj {
			if _, ok := properties[name]; !ok {
				return fmt.Errorf("%s: unexpected parameter %q", path, name)
			}
		}
	}
	return nil
}

func validateArray(path string, arr []any, schema map[string]any) error {
	if min, ok := numberValue(schema["minItems"]); ok && len(arr) < int(min) {
		return fmt.Errorf("%s: array length %d is below minItems %d", path, len(arr), int(min))
	}
	if max, ok := numberValue(schema["maxItems"]); ok && len(arr) > int(max) {
		return fmt.Errorf("%s: array length %d exceeds maxItems %d", path, len(arr), int(max))
	}
	if itemSchema, ok := schemaMap(schema["items"]); ok {
		for i, item := range arr {
			if err := validateValue(fmt.Sprintf("%s[%d]", path, i), item, itemSchema); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateNumber(path string, num json.Number, schema map[string]any) error {
	f, err := num.Float64()
	if err != nil {
		return nil // Non-numeric values are already caught by the type check.
	}
	if min, ok := numberValue(schema["minimum"]); ok {
		exclusive := false
		if ex, ok := numberValue(schema["exclusiveMinimum"]); ok {
			min, exclusive = ex, true
		} else if flag, ok := schema["exclusiveMinimum"].(bool); ok && flag {
			exclusive = true
		}
		if exclusive && f <= min {
			return fmt.Errorf("%s: value %s must be greater than %v", path, num.String(), min)
		}
		if !exclusive && f < min {
			return fmt.Errorf("%s: value %s is below minimum %v", path, num.String(), min)
		}
	}
	if max, ok := numberValue(schema["maximum"]); ok {
		exclusive := false
		if ex, ok := numberValue(schema["exclusiveMaximum"]); ok {
			max, exclusive = ex, true
		} else if flag, ok := schema["exclusiveMaximum"].(bool); ok && flag {
			exclusive = true
		}
		if exclusive && f >= max {
			return fmt.Errorf("%s: value %s must be less than %v", path, num.String(), max)
		}
		if !exclusive && f > max {
			return fmt.Errorf("%s: value %s exceeds maximum %v", path, num.String(), max)
		}
	}
	return nil
}

func typeMatches(raw any, value any) bool {
	switch t := raw.(type) {
	case string:
		return matchesSingleType(t, value)
	case []any:
		for _, item := range t {
			if name, ok := item.(string); ok && matchesSingleType(name, value) {
				return true
			}
		}
		return false
	}
	return true // Unrecognised type declaration: do not reject on its account.
}

func matchesSingleType(name string, value any) bool {
	switch name {
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "null":
		return value == nil
	case "integer":
		switch n := value.(type) {
		case json.Number:
			_, err := strconv.ParseInt(n.String(), 10, 64)
			return err == nil
		case float64:
			return n == float64(int64(n))
		}
		return false
	case "number":
		switch value.(type) {
		case json.Number, float64, int, int64:
			return true
		}
		return false
	default:
		return true // Unknown type names are not enforced.
	}
}

func enumContains(raw any, value any) bool {
	// Enums in this codebase are declared as []string (built-in tools) or
	// []any (schemas decoded from JSON, e.g. MCP servers); handle both.
	list := reflect.ValueOf(raw)
	if list.Kind() != reflect.Slice && list.Kind() != reflect.Array {
		return reflect.DeepEqual(raw, value)
	}
	for i := 0; i < list.Len(); i++ {
		if jsonString(list.Index(i).Interface()) == jsonString(value) {
			return true
		}
	}
	return false
}

func typeName(value any) string {
	switch value.(type) {
	case string:
		return "string"
	case bool:
		return "boolean"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	case json.Number, float64, int, int64:
		return "number"
	case nil:
		return "null"
	default:
		return fmt.Sprintf("%T", value)
	}
}

func schemaMap(raw any) (map[string]any, bool) {
	m, ok := raw.(map[string]any)
	return m, ok
}

func stringList(raw any) []string {
	switch list := raw.(type) {
	case []string:
		return list
	case []any:
		names := make([]string, 0, len(list))
		for _, item := range list {
			if name, ok := item.(string); ok {
				names = append(names, name)
			}
		}
		return names
	}
	return nil
}

func numberValue(raw any) (float64, bool) {
	switch n := raw.(type) {
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	}
	return 0, false
}

func jsonString(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(data)
}
