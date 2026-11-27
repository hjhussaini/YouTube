package app

import "testing"

func TestParseCommand(t *testing.T) {
	t.Parallel()

	tests := []struct {
		line  string
		name  string
		raw   string
		count int
	}{
		{line: "/HELP", name: "help", raw: "", count: 0},
		{line: "/approve abc123", name: "approve", raw: "abc123", count: 1},
		{line: "/edit make it darker", name: "edit", raw: "make it darker", count: 3},
		{line: "write the pilot", name: "", raw: "write the pilot", count: 3},
	}
	for _, test := range tests {
		got := ParseCommand(test.line)
		if got.Name != test.name {
			t.Fatalf("ParseCommand(%q).Name = %q, want %q", test.line, got.Name, test.name)
		}
		if got.Raw != test.raw {
			t.Fatalf("ParseCommand(%q).Raw = %q, want %q", test.line, got.Raw, test.raw)
		}
		if len(got.Args) != test.count {
			t.Fatalf("ParseCommand(%q) args = %d, want %d", test.line, len(got.Args), test.count)
		}
	}
}
