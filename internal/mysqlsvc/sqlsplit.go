package mysqlsvc

import (
	"strings"
	"unicode"
)

// quoteIdent escapes a MySQL database, table, or column identifier with backticks.
func quoteIdent(ident string) string {
	return "`" + strings.ReplaceAll(ident, "`", "``") + "`"
}

// splitStatements splits a SQL script on top-level semicolons while preserving
// quoted strings, backtick identifiers, and SQL comments.
func splitStatements(input string) []string {
	var out []string
	var buf strings.Builder

	inSingle := false
	inDouble := false
	inBacktick := false
	inLineComment := false
	inBlockComment := false

	n := len(input)
	for i := 0; i < n; i++ {
		ch := input[i]
		next := byte(0)
		if i+1 < n {
			next = input[i+1]
		}

		if inLineComment {
			buf.WriteByte(ch)
			if ch == '\n' {
				inLineComment = false
			}
			continue
		}
		if inBlockComment {
			buf.WriteByte(ch)
			if ch == '*' && next == '/' {
				buf.WriteByte(next)
				i++
				inBlockComment = false
			}
			continue
		}
		if inSingle {
			buf.WriteByte(ch)
			if ch == '\\' && i+1 < n {
				buf.WriteByte(next)
				i++
			} else if ch == '\'' {
				if next == '\'' {
					buf.WriteByte(next)
					i++
				} else {
					inSingle = false
				}
			}
			continue
		}
		if inDouble {
			buf.WriteByte(ch)
			if ch == '\\' && i+1 < n {
				buf.WriteByte(next)
				i++
			} else if ch == '"' {
				if next == '"' {
					buf.WriteByte(next)
					i++
				} else {
					inDouble = false
				}
			}
			continue
		}
		if inBacktick {
			buf.WriteByte(ch)
			if ch == '`' {
				if next == '`' {
					buf.WriteByte(next)
					i++
				} else {
					inBacktick = false
				}
			}
			continue
		}

		if ch == '-' && next == '-' && (i+2 >= n || input[i+2] == ' ' || input[i+2] == '\t' || input[i+2] == '\r' || input[i+2] == '\n') {
			inLineComment = true
			buf.WriteByte(ch)
			buf.WriteByte(next)
			i++
			continue
		}
		if ch == '#' {
			inLineComment = true
			buf.WriteByte(ch)
			continue
		}
		if ch == '/' && next == '*' {
			inBlockComment = true
			buf.WriteByte(ch)
			buf.WriteByte(next)
			i++
			continue
		}
		switch ch {
		case '\'':
			inSingle = true
			buf.WriteByte(ch)
		case '"':
			inDouble = true
			buf.WriteByte(ch)
		case '`':
			inBacktick = true
			buf.WriteByte(ch)
		case ';':
			stmt := strings.TrimSpace(buf.String())
			if hasExecutableSQL(stmt) {
				out = append(out, stmt)
			}
			buf.Reset()
		default:
			buf.WriteByte(ch)
		}
	}

	if stmt := strings.TrimSpace(buf.String()); hasExecutableSQL(stmt) {
		out = append(out, stmt)
	}
	return out
}

func firstKeyword(stmt string) string {
	s := stripLeadingCommentsAndSpace(stmt)
	for strings.HasPrefix(s, "(") {
		s = stripLeadingCommentsAndSpace(s[1:])
	}
	end := 0
	for end < len(s) && (unicode.IsLetter(rune(s[end])) || s[end] == '_') {
		end++
	}
	return strings.ToUpper(s[:end])
}

func hasExecutableSQL(stmt string) bool {
	return stripLeadingCommentsAndSpace(stmt) != ""
}

func stripLeadingCommentsAndSpace(s string) string {
	for {
		s = strings.TrimSpace(s)
		switch {
		case strings.HasPrefix(s, "--"):
			if nl := strings.IndexByte(s, '\n'); nl >= 0 {
				s = s[nl+1:]
			} else {
				return ""
			}
		case strings.HasPrefix(s, "#"):
			if nl := strings.IndexByte(s, '\n'); nl >= 0 {
				s = s[nl+1:]
			} else {
				return ""
			}
		case strings.HasPrefix(s, "/*"):
			// Preserve MySQL conditional comments /*! ... */ as executable.
			if len(s) > 2 && s[2] == '!' {
				return s
			}
			if end := strings.Index(s[2:], "*/"); end >= 0 {
				s = s[end+4:]
			} else {
				return ""
			}
		default:
			return s
		}
	}
}

func isQueryStatement(stmt string) bool {
	switch firstKeyword(stmt) {
	case "SELECT", "SHOW", "DESC", "DESCRIBE", "EXPLAIN", "WITH", "TABLE", "VALUES", "CHECK", "ANALYZE", "OPTIMIZE", "REPAIR", "HELP":
		return true
	default:
		return false
	}
}

func isMutatingStatement(stmt string) bool {
	switch firstKeyword(stmt) {
	case "INSERT", "UPDATE", "DELETE", "REPLACE", "CREATE", "ALTER", "DROP", "TRUNCATE", "RENAME", "GRANT", "REVOKE", "LOAD", "CALL":
		return true
	default:
		return false
	}
}
