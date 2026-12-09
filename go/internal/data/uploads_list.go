package data

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// UploadQuery selects uploads as Upload.get_relation / make_relation do
// (Upload::SearchMethods).
type UploadQuery struct {
	// IDs and SIDs restrict the result to records by id or submission id
	// (OR-ed when both are given).
	IDs  []int64
	SIDs []string
	// User matches user_id or edit_user (filter_by_user! sets both).
	User *int64
	// OrgID restricts to records of users of an organization
	// ("users.org_id").
	OrgID *int64
	// States / EditStates are the :state / :edit_state filters.
	States     []string
	EditStates []string
	// Repository is an equality constraint.
	Repository string
	// After, Before, StartDate and EndDate bound updated_at (day, month
	// or year strings).
	After, Before, StartDate, EndDate string
	// Sort is the ordering; nil means the default (updated_at DESC); an
	// empty non-nil slice means no ordering.
	Sort   []SortKey
	Limit  int
	Offset int
}

// abortedStates are the edit states for which the primary state applies
// (Upload::SearchMethods#make_relation).
var abortedStates = []string{"suspended", "failed", "canceled"}

func sqlList(args *[]any, vals []string) string {
	parts := make([]string, 0, len(vals))
	for _, v := range vals {
		*args = append(*args, v)
		parts = append(parts, "$"+strconv.Itoa(len(*args)))
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

var (
	reYear  = regexp.MustCompile(`^\d{4}$`)
	reMonth = regexp.MustCompile(`^(\d{4})(\D?)(\d{2})$`)
)

// dayString is Record::Searchable#day_string.
func dayString(v string) (day string, month, year bool) {
	v = strings.TrimSpace(v)
	switch {
	case v == "":
		return "", false, false
	case reYear.MatchString(v):
		return v + "-01-01", false, true
	case reMonth.MatchString(v):
		m := reMonth.FindStringSubmatch(v)
		sep := m[2]
		if sep == "" {
			return m[1] + m[3] + "01", true, false
		}
		return m[1] + sep + m[3] + sep + "01", true, false
	}
	return v, false, false
}

func parseDay(s string) (time.Time, bool) {
	for _, layout := range []string{"2006-01-02", "20060102", "2006/01/02", "2006.01.02", time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func (q *UploadQuery) where(args *[]any) []string {
	var terms []string
	if len(q.IDs) > 0 && len(q.SIDs) > 0 {
		*args = append(*args, q.IDs, q.SIDs)
		terms = append(terms, fmt.Sprintf("(uploads.id = ANY($%d) OR uploads.submission_id = ANY($%d))", len(*args)-1, len(*args)))
	} else if len(q.IDs) > 0 {
		*args = append(*args, q.IDs)
		terms = append(terms, fmt.Sprintf("uploads.id = ANY($%d)", len(*args)))
	} else if len(q.SIDs) > 0 {
		*args = append(*args, q.SIDs)
		terms = append(terms, fmt.Sprintf("uploads.submission_id = ANY($%d)", len(*args)))
	}
	if q.User != nil {
		*args = append(*args, *q.User, strconv.FormatInt(*q.User, 10))
		terms = append(terms, fmt.Sprintf("(uploads.user_id = $%d OR uploads.edit_user = $%d)", len(*args)-1, len(*args)))
	}
	if q.OrgID != nil {
		*args = append(*args, *q.OrgID)
		terms = append(terms, fmt.Sprintf("users.org_id = $%d", len(*args)))
	}
	if q.Repository != "" {
		*args = append(*args, q.Repository)
		terms = append(terms, fmt.Sprintf("uploads.repository = $%d", len(*args)))
	}
	cStates, eStates := q.States, q.EditStates
	if len(cStates) > 0 || len(eStates) > 0 {
		if len(cStates) > 0 {
			if len(eStates) == 0 {
				eStates = cStates
			}
			eStates = slices.DeleteFunc(slices.Clone(eStates), func(s string) bool { return slices.Contains(abortedStates, s) })
		}
		var parts []string
		if len(eStates) > 0 {
			parts = append(parts, "((phase = 'edit') AND (edit_state IN "+sqlList(args, eStates)+"))")
		}
		if len(cStates) > 0 {
			aborted := sqlList(args, abortedStates)
			parts = append(parts, "(((phase != 'edit') OR (edit_state IN "+aborted+")) AND (state IN "+sqlList(args, cStates)+"))")
		}
		terms = append(terms, "("+strings.Join(parts, " OR ")+")")
	}
	// Update time lower bound.
	exclusive, inclusive := q.After, q.StartDate
	lower := exclusive
	if lower == "" {
		lower = inclusive
	}
	if day, month, year := dayString(lower); day != "" {
		if t, ok := parseDay(day); ok {
			excl := q.After != ""
			if excl && month {
				t = t.AddDate(0, 1, 0)
			}
			if excl && year {
				t = t.AddDate(1, 0, 0)
			}
			op := ">="
			if excl && !month && !year {
				op = ">"
			}
			*args = append(*args, t.Format("2006-01-02"))
			terms = append(terms, fmt.Sprintf("uploads.updated_at %s $%d::date", op, len(*args)))
		}
	}
	// Update time upper bound.
	exclusive, inclusive = q.Before, q.EndDate
	upper := exclusive
	if upper == "" {
		upper = inclusive
	}
	if day, month, year := dayString(upper); day != "" {
		if t, ok := parseDay(day); ok {
			incl := q.Before == ""
			if incl && month {
				t = t.AddDate(0, 1, -1)
			}
			if incl && year {
				t = t.AddDate(1, 0, -1)
			}
			op := "<="
			if !incl {
				op = "<"
			}
			*args = append(*args, t.Format("2006-01-02"))
			terms = append(terms, fmt.Sprintf("uploads.updated_at %s $%d::date", op, len(*args)))
		}
	}
	return terms
}

func (q *UploadQuery) from() string {
	if q.OrgID != nil {
		return "uploads INNER JOIN users ON users.id = uploads.user_id"
	}
	return "uploads"
}

// uploadSortColumns are the columns a sort parameter may name.
var uploadSortColumns = UploadColumns

func (q *UploadQuery) order() (string, error) {
	if q.Sort == nil {
		return " ORDER BY uploads.updated_at DESC", nil
	}
	if len(q.Sort) == 0 {
		return "", nil
	}
	var parts []string
	for _, k := range q.Sort {
		if !slices.Contains(uploadSortColumns, k.Column) {
			return "", fmt.Errorf("%w: sort %q", ErrInvalidQuery, k.Column)
		}
		dir := "ASC"
		if k.Desc {
			dir = "DESC"
		}
		parts = append(parts, "uploads."+k.Column+" "+dir)
	}
	return " ORDER BY " + strings.Join(parts, ", "), nil
}

func (q *UploadQuery) sql(sel string) (string, []any, error) {
	var args []any
	s := "SELECT " + sel + " FROM " + q.from()
	if terms := q.where(&args); len(terms) > 0 {
		s += " WHERE " + strings.Join(terms, " AND ")
	}
	return s, args, nil
}

// List returns the matching records.
func (m UploadModel) List(ctx context.Context, q UploadQuery) ([]Upload, error) {
	if m.DB == nil {
		return nil, ErrNoDatabase
	}
	s, args, err := q.sql("uploads.*")
	if err != nil {
		return nil, err
	}
	ord, err := q.order()
	if err != nil {
		return nil, err
	}
	s += ord
	if q.Limit > 0 {
		args = append(args, q.Limit)
		s += " LIMIT $" + strconv.Itoa(len(args))
	}
	if q.Offset > 0 {
		args = append(args, q.Offset)
		s += " OFFSET $" + strconv.Itoa(len(args))
	}
	rows, err := m.DB.Query(ctx, s, args...)
	if err != nil {
		return nil, fmt.Errorf("list uploads: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Upload])
	if err != nil {
		return nil, fmt.Errorf("list uploads: %w", err)
	}
	return out, nil
}

// Count returns the number of matching records.
func (m UploadModel) Count(ctx context.Context, q UploadQuery) (int, error) {
	if m.DB == nil {
		return 0, ErrNoDatabase
	}
	s, args, err := q.sql("count(*)")
	if err != nil {
		return 0, err
	}
	var n int
	if err := m.DB.QueryRow(ctx, s, args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("count uploads: %w", err)
	}
	return n, nil
}

// GroupCounts is Upload::SearchMethods#group_counts: the number of matching
// records in each state group (the edit state while editing, unless
// canceled), plus "all".
func (m UploadModel) GroupCounts(ctx context.Context, q UploadQuery) (map[string]int, error) {
	if m.DB == nil {
		return nil, ErrNoDatabase
	}
	s, args, err := q.sql("uploads.phase, uploads.state, uploads.edit_state")
	if err != nil {
		return nil, err
	}
	rows, err := m.DB.Query(ctx, s, args...)
	if err != nil {
		return nil, fmt.Errorf("group counts: %w", err)
	}
	defer rows.Close()
	out := map[string]int{}
	total := 0
	for rows.Next() {
		var phase, state, edit *string
		if err := rows.Scan(&phase, &state, &edit); err != nil {
			return nil, err
		}
		st := str(state)
		if str(phase) == "edit" && str(edit) != "" && str(edit) != "canceled" {
			st = str(edit)
		}
		if st == "" {
			continue
		}
		out[m.Groups.StateGroup(st)]++
		total++
	}
	out["all"] = total
	return out, rows.Err()
}
