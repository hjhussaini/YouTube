package app

import "strings"

// Command is a parsed slash command.
type Command struct {
	Name string
	Args []string
	Raw  string
}

// ParseCommand parses a terminal line into a slash command.
func ParseCommand(line string) Command {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "/") {
		return Command{Args: strings.Fields(trimmed), Raw: trimmed}
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return Command{}
	}
	name := strings.ToLower(strings.TrimPrefix(fields[0], "/"))
	raw := strings.TrimSpace(strings.TrimPrefix(trimmed, fields[0]))
	return Command{Name: name, Args: strings.Fields(raw), Raw: raw}
}
