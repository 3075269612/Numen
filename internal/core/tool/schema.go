package tool

import (
	"encoding/json"
	"fmt"
	"reflect"
)

var allowedSchemaKeys = map[string]bool{
	"type":        true,
	"properties":  true,
	"required":    true,
	"items":       true,
	"enum":        true,
	"minimum":     true,
	"maximum":     true,
	"minLength":   true,
	"maxLength":   true,
	"description": true,
}

var allowedTypes = map[string]bool{
	"object": true, "string": true, "number": true, "integer": true,
	"boolean": true, "array": true, "null": true,
}

// ValidateSchema checks that a schema only uses the supported minimal subset.
func ValidateSchema(schema map[string]any) error {
	if schema == nil {
		return fmt.Errorf("input schema required")
	}
	return validateSchemaNode(schema, "#")
}

func validateSchemaNode(s map[string]any, path string) error {
	typ, _ := s["type"].(string)
	if !allowedTypes[typ] {
		return fmt.Errorf("%s: unsupported type %q", path, typ)
	}
	for k := range s {
		if !allowedSchemaKeys[k] {
			return fmt.Errorf("%s: unsupported schema keyword %q", path, k)
		}
	}
	switch typ {
	case "object":
		props, _ := s["properties"].(map[string]any)
		req, err := stringSlice(s["required"])
		if err != nil {
			return fmt.Errorf("%s: required must be a string array", path)
		}
		for _, name := range req {
			if props != nil {
				if _, ok := props[name]; !ok {
					return fmt.Errorf("%s: required property %q missing from properties", path, name)
				}
			}
		}
		for name, pv := range props {
			p, ok := pv.(map[string]any)
			if !ok {
				return fmt.Errorf("%s.%s: property schema must be an object", path, name)
			}
			if err := validateSchemaNode(p, path+"."+name); err != nil {
				return err
			}
		}
	case "array":
		items, ok := s["items"].(map[string]any)
		if !ok {
			return fmt.Errorf("%s: items schema required for array", path)
		}
		if err := validateSchemaNode(items, path+".items"); err != nil {
			return err
		}
	case "string", "number", "integer", "boolean", "null":
		if _, ok := s["enum"]; ok {
			if _, ok := s["enum"].([]any); !ok {
				if _, ok := s["enum"].([]string); !ok {
					return fmt.Errorf("%s: enum must be an array", path)
				}
			}
		}
	}
	return nil
}

// ValidateInput checks input against the tool's input schema.
func ValidateInput(schema map[string]any, input map[string]any) error {
	if err := ValidateSchema(schema); err != nil {
		return err
	}
	return validateValue(schema, input, "$")
}

func validateValue(s map[string]any, v any, path string) error {
	typ, _ := s["type"].(string)
	if v == nil {
		if typ == "null" {
			return nil
		}
		return fmt.Errorf("%s: expected %s, got null", path, typ)
	}
	if err := checkEnum(s, v, path); err != nil {
		return err
	}
	switch typ {
	case "object":
		m, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: expected object, got %s", path, typeName(v))
		}
		req, _ := stringSlice(s["required"])
		for _, name := range req {
			if _, ok := m[name]; !ok {
				return fmt.Errorf("%s: missing required property %q", path, name)
			}
		}
		props, _ := s["properties"].(map[string]any)
		for name, pv := range props {
			val, ok := m[name]
			if !ok {
				continue
			}
			sub, ok := pv.(map[string]any)
			if !ok {
				continue
			}
			if err := validateValue(sub, val, path+"."+name); err != nil {
				return err
			}
		}
	case "array":
		arr, ok := v.([]any)
		if !ok {
			return fmt.Errorf("%s: expected array, got %s", path, typeName(v))
		}
		items, ok := s["items"].(map[string]any)
		if !ok {
			return fmt.Errorf("%s: items schema missing", path)
		}
		for i, item := range arr {
			if err := validateValue(items, item, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	case "string":
		str, ok := v.(string)
		if !ok {
			return fmt.Errorf("%s: expected string, got %s", path, typeName(v))
		}
		if n, ok := numberValue(s["minLength"]); ok {
			if int64(len([]rune(str))) < int64(n) {
				return fmt.Errorf("%s: shorter than minLength %d", path, int64(n))
			}
		}
		if n, ok := numberValue(s["maxLength"]); ok {
			if int64(len([]rune(str))) > int64(n) {
				return fmt.Errorf("%s: longer than maxLength %d", path, int64(n))
			}
		}
	case "number", "integer":
		f, ok := toFloat(v)
		if !ok {
			return fmt.Errorf("%s: expected %s, got %s", path, typ, typeName(v))
		}
		if typ == "integer" && f != float64(int64(f)) {
			return fmt.Errorf("%s: expected integer", path)
		}
		if n, ok := numberValue(s["minimum"]); ok {
			if f < n {
				return fmt.Errorf("%s: below minimum %v", path, n)
			}
		}
		if n, ok := numberValue(s["maximum"]); ok {
			if f > n {
				return fmt.Errorf("%s: above maximum %v", path, n)
			}
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return fmt.Errorf("%s: expected boolean, got %s", path, typeName(v))
		}
	}
	return nil
}

func checkEnum(s map[string]any, v any, path string) error {
	raw, ok := s["enum"]
	if !ok {
		return nil
	}
	var values []any
	if arr, ok := raw.([]any); ok {
		values = arr
	} else if arr, ok := raw.([]string); ok {
		values = make([]any, len(arr))
		for i, x := range arr {
			values[i] = x
		}
	}
	for _, x := range values {
		if reflect.DeepEqual(x, v) {
			return nil
		}
	}
	return fmt.Errorf("%s: value not in enum", path)
}

func stringSlice(v any) ([]string, error) {
	switch t := v.(type) {
	case nil:
		return nil, nil
	case []string:
		return t, nil
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			s, ok := x.(string)
			if !ok {
				return nil, fmt.Errorf("not a string")
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("expected string array")
	}
}

func numberValue(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case float32:
		return float64(t), true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	default:
		return 0, false
	}
}

func toFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case float32:
		return float64(t), true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func typeName(v any) string {
	switch v.(type) {
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case bool:
		return "boolean"
	case float64, int, int64:
		return "number"
	default:
		return fmt.Sprintf("%T", v)
	}
}
