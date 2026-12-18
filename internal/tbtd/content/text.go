// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"fmt"
	"sort"
	"strings"
)

// TextEntry is an addressable text layer or player-advanced dialogue unit.
// Reference identifies campaign content; Speaker is an uppercase actor identity.
type TextEntry struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Reference string `json:"ref,omitempty"`
	Speaker   string `json:"speaker,omitempty"`
}

type textDocument struct {
	SchemaVersion int         `json:"schema_version"`
	Entries       []TextEntry `json:"entries"`
}

// textFields parses complete ASCII field names. It is measured by catalogue
// loading or rendering, rather than once per substituted field.
func textFields(text string) ([]string, error) {
	fields := make(map[string]bool)
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '}':
			return nil, fmt.Errorf("unmatched closing brace")
		case '{':
			end := strings.IndexByte(text[i+1:], '}')
			if end < 0 {
				return nil, fmt.Errorf("unclosed named field")
			}
			end += i + 1
			name := text[i+1 : end]
			if name == "" {
				return nil, fmt.Errorf("empty named field")
			}
			for _, char := range name {
				if (char < 'a' || char > 'z') && char != '_' {
					return nil, fmt.Errorf("invalid named field %q", name)
				}
			}
			fields[name] = true
			i = end
		}
	}
	result := make([]string, 0, len(fields))
	for field := range fields {
		result = append(result, field)
	}
	sort.Strings(result)
	return result, nil
}
