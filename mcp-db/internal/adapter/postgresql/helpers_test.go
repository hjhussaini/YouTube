package postgresql

import (
	"fmt"
	"testing"
	"time"
)

type stringerValue struct{}

func (stringerValue) String() string { return "stringer" }

func TestNormalizeValue(t *testing.T) {
	stamp := time.Date(2026, time.November, 25, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		input any
		want  any
	}{
		{input: []byte("bytes"), want: "bytes"},
		{input: stamp, want: stamp.Format(time.RFC3339Nano)},
		{input: stringerValue{}, want: "stringer"},
		{input: 42, want: 42},
		{input: nil, want: nil},
	}
	for _, test := range cases {
		if got := normalizeValue(test.input); fmt.Sprint(got) != fmt.Sprint(test.want) {
			t.Fatalf("normalizeValue(%v) = %v, want %v", test.input, got, test.want)
		}
	}
}

func TestPageCursorRoundTrip(t *testing.T) {
	limit, offset, err := page(map[string]any{"limit": 5})
	if err != nil || limit != 5 || offset != 0 {
		t.Fatalf("unexpected page: %d %d %v", limit, offset, err)
	}
	cursor := nextCursor(offset, limit, limit)
	_, nextOffset, err := page(map[string]any{"limit": 5, "cursor": cursor})
	if err != nil || nextOffset != 5 {
		t.Fatalf("unexpected cursor page: %d %v", nextOffset, err)
	}
}

func TestEnumValidatesValues(t *testing.T) {
	value, err := enum(map[string]any{"status": "Pending_Confirmation"}, "status", "draft",
		"draft", "pending_confirmation", "approved")
	if err != nil || value != "pending_confirmation" {
		t.Fatalf("unexpected enum result: %q %v", value, err)
	}
	if _, err := enum(map[string]any{"status": "unknown"}, "status", "draft", "draft"); err == nil {
		t.Fatal("expected enum error")
	}
}

func TestMutatingAction(t *testing.T) {
	if mutatingAction("get") || mutatingAction("list_versions") {
		t.Fatal("read actions must not be mutating")
	}
	if !mutatingAction("create") || !mutatingAction("update_status") {
		t.Fatal("write actions must be mutating")
	}
}
