package finance

import (
	"encoding/json"
	"fmt"
	"strings"
)

// SanitizeCell neutralizes CSV formula-injection characters matching App\Support\CsvCellSanitizer.
func SanitizeCell(value any) string {
	if value == nil {
		return ""
	}

	var cell string
	switch v := value.(type) {
	case bool:
		if v {
			return "Yes"
		}
		return "No"
	case string:
		cell = v
	case fmt.Stringer:
		cell = v.String()
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		cell = fmt.Sprint(v)
	default:
		b, err := json.Marshal(v)
		if err != nil {
			cell = fmt.Sprint(v)
		} else {
			cell = string(b)
		}
	}

	if cell != "" {
		switch cell[0] {
		case '=', '+', '-', '@', '\t', '\r':
			return "'" + cell
		}
	}
	return cell
}

// SanitizeRow applies SanitizeCell to every element in a CSV row.
func SanitizeRow(values []any) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = SanitizeCell(v)
	}
	return out
}

// NormalizeSearchTerm trims and lowercases a search term for SQL LIKE queries.
func NormalizeSearchTerm(s string) string {
	return "%" + strings.ToLower(strings.TrimSpace(s)) + "%"
}
