package grok

import (
	"encoding/json"
	"testing"
)

func encoded(t *testing.T, value any) string {
	t.Helper()
	text, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encode %+v: %v", value, err)
	}
	return string(text)
}
