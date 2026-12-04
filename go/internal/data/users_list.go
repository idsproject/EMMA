package data

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// ErrInvalidQuery is returned for search terms or sort orders that do not
// name a users column (Rails raised a database or SortOrder error).
var ErrInvalidQuery = errors.New("invalid query")

// UserColumns are the users table columns in database order.
var UserColumns = []string{
	"id", "email", "encrypted_password", "reset_password_token", "reset_password_sent_at",
	"remember_created_at", "created_at", "updated_at", "first_name", "last_name",
	"access_token", "refresh_token", "sign_in_count", "current_sign_in_at",
	"last_sign_in_at", "current_sign_in_ip", "last_sign_in_ip", "effective_id",
	"provider", "preferred_email", "phone", "address", "status", "status_date",
	"org_id", "role",
}

// AccountMatchColumns are the columns searched for generic (:like) matches
// (AccountConcern::ACCT_MATCH_KEYS).
var AccountMatchColumns = []string{"email", "last_name", "first_name"}

// FieldTerm is one column/value search predicate.
type FieldTerm struct {
	Column string
	Value  string
}

// SortKey is one ORDER BY entry.
type SortKey struct {
	Column string
	Desc   bool
}

// UserQuery selects users as AccountConcern#get_accounts and
// User.make_relation do.
type UserQuery struct {
	// Like are generic search terms, each matched against every column of
	// AccountMatchColumns.
	Like []string
	// Fields are column-specific search terms.
	Fields []FieldTerm
	// OrgID and ID are equality constraints used when no search term is
	// given (the default listing scope of the current user).
	OrgID *int64
	ID    *int64
	// IDs, when non-nil, restricts the result to these record ids.
	IDs []int64
	// Sort is the ordering; empty means "users.id ASC".
	Sort []SortKey
}

var reNumeric = regexp.MustCompile(`^-?(\d+(\.\d*)?|\.\d+)$`)
var reComparison = regexp.MustCompile(`^(!=|=|<>|<=|<|>=|>)\s*(-?(\d+(\.\d*)?|\.\d+))$`)

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

type sqlBuilder struct {
	where []string
	args  []any
}

func (b *sqlBuilder) arg(v any) string {
	b.args = append(b.args, v)
	return "$" + strconv.Itoa(len(b.args))
}

// matchTerm is SqlMethods#sql_match_term for one column and value.
func (b *sqlBuilder) matchTerm(col, value string) {
	v := strings.TrimSpace(value)
	qc := "users." + col
	switch {
	case v == "nil" || v == "null" || v == "NULL":
		b.where = append(b.where, qc+" IS NULL")
	case v == "*" || v == "any" || v == "ANY":
		b.where = append(b.where, qc+" IS NOT NULL")
	case reNumeric.MatchString(v):
		b.where = append(b.where, "CAST("+qc+" AS TEXT) = "+b.arg(v))
	case reComparison.MatchString(v):
		m := reComparison.FindStringSubmatch(v)
		n, _ := strconv.ParseFloat(m[2], 64)
		b.where = append(b.where, qc+" "+m[1]+" "+b.arg(n))
	default:
		pattern := "%" + likeEscaper.Replace(strings.ToLower(v)) + "%"
		b.where = append(b.where, "CAST(lower("+qc+") AS TEXT) LIKE "+b.arg(pattern))
	}
}

// ParseSort parses a "sort" parameter value (SortOrder.parse): comma-separated
// keys, each optionally "key desc", "key asc", "key=desc" or "key_rev".
func ParseSort(value string) ([]SortKey, error) {
	var out []SortKey
	for key := range strings.SplitSeq(value, ",") {
		key = strings.ToLower(strings.TrimSpace(key))
		desc := false
		dir := ""
		if k, v, ok := strings.Cut(key, "="); ok {
			key, dir = strings.TrimSpace(k), strings.TrimSpace(v)
		}
		switch {
		case key == "" || key == "false":
			continue
		case strings.HasSuffix(key, " desc"):
			key, desc = strings.TrimSpace(strings.TrimSuffix(key, " desc")), true
		case strings.HasSuffix(key, " asc"):
			key = strings.TrimSpace(strings.TrimSuffix(key, " asc"))
		}
		switch {
		case dir == "":
		case prefixEither(dir, "desc"):
			desc = true
		case prefixEither(dir, "asc"):
			desc = false
		default:
			return nil, fmt.Errorf("%w: invalid sort direction: %q", ErrInvalidQuery, dir)
		}
		if k, ok := strings.CutSuffix(key, "_rev"); ok {
			key, desc = k, !desc
		}
		switch key {
		case "created", "updated":
			key += "_at"
		case "org", "user":
			key += "_id"
		case "upload":
			key = "upload_count"
		case "manifest":
			key = "manifest_count"
		}
		if key == "user_id" {
			key = "id"
		}
		if !slices.Contains(UserColumns, key) && key != "upload_count" && key != "manifest_count" {
			return nil, fmt.Errorf("%w: invalid sort column %q", ErrInvalidQuery, key)
		}
		out = append(out, SortKey{Column: key, Desc: desc})
	}
	return out, nil
}

// List returns the users selected by query.
func (m UserModel) List(ctx context.Context, query UserQuery) ([]User, error) {
	if m.DB == nil {
		return nil, ErrNoDatabase
	}
	b := &sqlBuilder{}
	if len(query.Like) > 0 || len(query.Fields) > 0 {
		// Every generic term must match every match column, joined by AND
		// (SqlMethods#merge_match_terms! with the default :and join).
		for _, t := range query.Like {
			if strings.TrimSpace(t) == "" {
				continue
			}
			for _, col := range AccountMatchColumns {
				b.matchTerm(col, t)
			}
		}
		for _, ft := range query.Fields {
			if !slices.Contains(UserColumns, ft.Column) {
				return nil, fmt.Errorf("%w: unknown column %q", ErrInvalidQuery, ft.Column)
			}
			b.matchTerm(ft.Column, ft.Value)
		}
	} else {
		if query.OrgID != nil {
			b.where = append(b.where, "users.org_id = "+b.arg(*query.OrgID))
		}
		if query.ID != nil {
			b.where = append(b.where, "users.id = "+b.arg(*query.ID))
		}
	}
	if query.IDs != nil {
		b.where = append(b.where, "users.id = ANY("+b.arg(query.IDs)+")")
	}
	sql := "SELECT users.* FROM users"
	group := false
	var order []string
	sortKeys := query.Sort
	if len(sortKeys) == 0 {
		sortKeys = []SortKey{{Column: "id"}}
	}
	for _, k := range sortKeys {
		dir := " ASC"
		if k.Desc {
			dir = " DESC"
		}
		switch k.Column {
		case "upload_count":
			sql += " LEFT OUTER JOIN uploads ON uploads.user_id = users.id"
			order = append(order, "COUNT(uploads.id)"+dir)
			group = true
		case "manifest_count":
			sql += " LEFT OUTER JOIN manifests ON manifests.user_id = users.id"
			order = append(order, "COUNT(manifests.id)"+dir)
			group = true
		default:
			order = append(order, "users."+k.Column+dir)
		}
	}
	if len(b.where) > 0 {
		sql += " WHERE (" + strings.Join(b.where, ") AND (") + ")"
	}
	if group {
		sql += " GROUP BY users.id"
	}
	sql += " ORDER BY " + strings.Join(order, ", ")

	rows, err := m.DB.Query(ctx, sql, b.args...)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[User])
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	return list, nil
}

// prefixEither reports whether a is a prefix of b or b of a.
func prefixEither(a, b string) bool {
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}
