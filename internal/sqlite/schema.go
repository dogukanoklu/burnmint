package sqlite

import (
	"regexp"
	"slices"
	"strings"
)

// tableColumns lists the columns of a table in storage order.
type tableColumns struct {
	names []string
	rowID int // position of an INTEGER PRIMARY KEY, or -1
}

func (c tableColumns) index(name string) int {
	return slices.IndexFunc(c.names, func(n string) bool { return equalName(n, name) })
}

func equalName(a, b string) bool { return strings.EqualFold(a, b) }

// parseColumns extracts the columns from a CREATE TABLE statement.
func parseColumns(sql string) tableColumns {
	columns := tableColumns{rowID: -1}
	_, body, _ := strings.Cut(stripComments(sql), "(")
	integers := make(map[string]int) // positions of columns that may alias the row ID
	key := ""                        // column of a separate PRIMARY KEY clause
	for _, definition := range splitDefinitions(body) {
		definition = strings.TrimSpace(definition)
		name, rest := cutName(definition)
		if name == "" {
			continue
		}
		if strings.HasPrefix(definition, name) { // not quoted
			switch strings.ToUpper(name) {
			case "CONSTRAINT", "PRIMARY", "UNIQUE", "CHECK", "FOREIGN":
				if at := primaryKey.FindStringIndex(definition); at != nil {
					_, list, _ := strings.Cut(definition[at[1]:], "(")
					if names := splitDefinitions(list); len(names) == 1 {
						key, _ = cutName(strings.TrimSpace(names[0]))
					}
				}
				continue
			}
		}
		if words := strings.Fields(rest); len(words) > 0 && strings.EqualFold(words[0], "INTEGER") {
			integers[strings.ToLower(name)] = len(columns.names)
			if primaryKey.MatchString(rest) {
				key = name
			}
		}
		columns.names = append(columns.names, name)
	}
	if position, ok := integers[strings.ToLower(key)]; ok {
		columns.rowID = position
	}
	return columns
}

var primaryKey = regexp.MustCompile(`(?i)\bPRIMARY\s+KEY\b`)

// quotedOrComment matches quoted names and texts, which may contain anything,
// and comments, which SQLite keeps in the statement.
var quotedOrComment = regexp.MustCompile("(?s)\"[^\"]*\"|'[^']*'|`[^`]*`|\\[[^\\]]*\\]|--[^\n]*|/\\*.*?(?:\\*/|$)")

// stripComments replaces comments, whose commas and quotes would mislead the
// parser, by spaces.
func stripComments(sql string) string {
	return quotedOrComment.ReplaceAllStringFunc(sql, func(s string) string {
		if strings.HasPrefix(s, "--") || strings.HasPrefix(s, "/*") {
			return " "
		}
		return s
	})
}

// splitDefinitions splits the body of a statement at its top-level commas and
// drops everything after the closing parenthesis.
func splitDefinitions(body string) []string {
	var parts []string
	depth, start := 0, 0
	quote := byte(0)
	for i := range len(body) {
		c := body[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'' || c == '`':
			quote = c
		case c == '[':
			quote = ']'
		case c == '(':
			depth++
		case c == ')' && depth > 0:
			depth--
		case c == ')':
			return append(parts, body[start:i])
		case c == ',' && depth == 0:
			parts, start = append(parts, body[start:i]), i+1
		}
	}
	return append(parts, body[start:])
}

// cutName splits a possibly quoted name from the start of a definition.
func cutName(s string) (name, rest string) {
	if s == "" {
		return "", ""
	}
	if i := strings.IndexByte("\"'`[", s[0]); i >= 0 {
		name, rest, _ = strings.Cut(s[1:], "\"'`]"[i:i+1])
		return name, rest
	}
	if i := strings.IndexAny(s, " \t\r\n("); i >= 0 {
		return s[:i], s[i:]
	}
	return s, ""
}
