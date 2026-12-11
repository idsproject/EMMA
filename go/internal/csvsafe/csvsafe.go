// Package csvsafe neutralizes spreadsheet formulas in CSV cells (CSV
// injection): a cell starting with "=", "+", "-" or "@" (or a tab or
// carriage return) is prefixed with a single quote so that a spreadsheet
// shows it as text.
//
// The manifest CSV export is produced in the browser
// (controllers/manifest-edit.js); this helper is for any CSV the server
// writes.
package csvsafe

// Cell returns the value safe to write as a CSV cell.
func Cell(v string) string {
	if v == "" {
		return v
	}
	switch v[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + v
	}
	return v
}

// Row applies Cell to each value of a CSV row.
func Row(values []string) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = Cell(v)
	}
	return out
}
