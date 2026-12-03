package tool

import (
	"testing"
)

func TestContainsJSONValue_NumberForms(t *testing.T) {
	t.Parallel()
	enum := []any{float64(1)}
	if !containsJSONValue(enum, float64(1)) {
		t.Fatal("float64 1 must match enum 1")
	}
	if !containsJSONValue(enum, 1) {
		t.Fatal("int 1 must match enum 1.0")
	}
	if containsJSONValue(enum, 2) {
		t.Fatal("2 must not match enum 1")
	}
}
