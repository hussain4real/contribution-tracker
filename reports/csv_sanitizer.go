package reports

import (
	"fmt"
	"strings"
)

// SanitizeCSVCell neutralizes spreadsheet formula injection (CWE-1236) by
// prefixing dangerous leading characters (even after leading whitespace) with a single quote.
func SanitizeCSVCell(value any) string {
	if value == nil {
		return ""
	}
	s := fmt.Sprint(value)
	if s == "" {
		return ""
	}

	trimmed := strings.TrimLeft(s, " \t\r\n")
	if trimmed != "" {
		switch trimmed[0] {
		case '=', '+', '-', '@':
			return "'" + s
		}
	}
	switch s[0] {
	case '\t', '\r':
		return "'" + s
	}

	return s
}
