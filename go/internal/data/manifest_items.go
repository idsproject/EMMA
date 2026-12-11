package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/idsproject/emma/internal/data/dbgen"
	"github.com/idsproject/emma/internal/records/manifest"
	rec "github.com/idsproject/emma/internal/records/search"
)

// ManifestItemModel wraps the manifest_items table.
type ManifestItemModel struct {
	DB *pgxpool.Pool
	// Norm normalizes attribute values (ManifestItem::Assignable).
	Norm *manifest.Normalizer
	// Now returns the current time (tests); nil is time.Now.
	Now func() time.Time
}

func (m *ManifestItemModel) now() time.Time {
	if m.Now != nil {
		return m.Now().UTC()
	}
	return time.Now().UTC()
}

func (m *ManifestItemModel) q() (*dbgen.Queries, error) {
	if m == nil || m.DB == nil {
		return nil, ErrNoDatabase
	}
	return dbgen.New(m.DB), nil
}

// Get returns the item with the given id.
func (m *ManifestItemModel) Get(ctx context.Context, id int64) (*ManifestItem, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	it, err := q.GetManifestItem(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get manifest item %d: %w", id, notFound(err))
	}
	return &it, nil
}

// ItemQuery selects the items of a manifest.
type ItemQuery struct {
	Manifest pgtype.UUID
	// Active excludes items marked for deletion.
	Active bool
	// Pending selects active items changed since the last save.
	Pending bool
	// IDs restricts to the given item ids.
	IDs []int64
	// Limit and Offset page the result (0: no limit).
	Limit, Offset int
}

func (iq ItemQuery) sql(sel string) (string, []any) {
	args := []any{iq.Manifest}
	cond := []string{"manifest_id = $1"}
	if iq.Active || iq.Pending {
		cond = append(cond, "deleting IS NOT TRUE")
	}
	if iq.Pending {
		cond = append(cond, "(last_saved IS NULL OR last_saved < updated_at)")
	}
	if iq.IDs != nil {
		args = append(args, iq.IDs)
		cond = append(cond, "id = ANY($"+strconv.Itoa(len(args))+")")
	}
	s := "SELECT " + sel + " FROM manifest_items WHERE " + strings.Join(cond, " AND ")
	if sel == "*" {
		s += ` ORDER BY "row", delta, id`
		if iq.Limit > 0 {
			s += " LIMIT " + strconv.Itoa(iq.Limit)
		}
		if iq.Offset > 0 {
			s += " OFFSET " + strconv.Itoa(iq.Offset)
		}
	}
	return s, args
}

func (m *ManifestItemModel) list(ctx context.Context, db dbgen.DBTX, iq ItemQuery) ([]ManifestItem, error) {
	s, args := iq.sql("*")
	rows, err := db.Query(ctx, s, args...)
	if err != nil {
		return nil, fmt.Errorf("list manifest items: %w", err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ManifestItem])
	if err != nil {
		return nil, fmt.Errorf("list manifest items: %w", err)
	}
	return list, nil
}

// List returns the matching items in row order (row, delta, id).
func (m *ManifestItemModel) List(ctx context.Context, iq ItemQuery) ([]ManifestItem, error) {
	if m == nil || m.DB == nil {
		return nil, ErrNoDatabase
	}
	return m.list(ctx, m.DB, iq)
}

// Count returns the number of matching items.
func (m *ManifestItemModel) Count(ctx context.Context, iq ItemQuery) (int, error) {
	if m == nil || m.DB == nil {
		return 0, ErrNoDatabase
	}
	s, args := iq.sql("count(*)")
	var n int
	if err := m.DB.QueryRow(ctx, s, args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("count manifest items: %w", err)
	}
	return n, nil
}

// LastRow is the row of the last item of a manifest (0 if none).
func (m *ManifestItemModel) LastRow(ctx context.Context, manifestID pgtype.UUID) (int32, error) {
	q, err := m.q()
	if err != nil {
		return 0, err
	}
	n, err := q.LastManifestItemRow(ctx, manifestID)
	if err != nil {
		return 0, fmt.Errorf("last manifest item row: %w", err)
	}
	return n, nil
}

func (m *ManifestItemModel) insert(ctx context.Context, db dbgen.DBTX, it *ManifestItem) error {
	now := m.now()
	if it.CreatedAt.IsZero() {
		it.CreatedAt = now
	}
	if it.UpdatedAt.IsZero() {
		it.UpdatedAt = it.CreatedAt
	}
	var p dbgen.CreateManifestItemParams
	copyItemParams(&p, it)
	out, err := dbgen.New(db).CreateManifestItem(ctx, p)
	if err != nil {
		return fmt.Errorf("insert manifest item: %w", err)
	}
	*it = out
	return nil
}

// Insert adds an item (created_at/updated_at default to now).
func (m *ManifestItemModel) Insert(ctx context.Context, it *ManifestItem) error {
	if m == nil || m.DB == nil {
		return ErrNoDatabase
	}
	return m.insert(ctx, m.DB, it)
}

// InsertAll adds items in one transaction (ManifestItem.insert_all).
func (m *ManifestItemModel) InsertAll(ctx context.Context, items []*ManifestItem) error {
	if m == nil || m.DB == nil {
		return ErrNoDatabase
	}
	return pgx.BeginFunc(ctx, m.DB, func(tx pgx.Tx) error {
		for _, it := range items {
			if err := m.insert(ctx, tx, it); err != nil {
				return err
			}
		}
		return nil
	})
}

// UpsertAll inserts items without an id and replaces the stored values of
// items with an id of the same manifest (ManifestItem.upsert_all).
func (m *ManifestItemModel) UpsertAll(ctx context.Context, items []*ManifestItem) error {
	if m == nil || m.DB == nil {
		return ErrNoDatabase
	}
	return pgx.BeginFunc(ctx, m.DB, func(tx pgx.Tx) error {
		for _, it := range items {
			if it.ID == 0 {
				if err := m.insert(ctx, tx, it); err != nil {
					return err
				}
				continue
			}
			cur, err := dbgen.New(tx).GetManifestItem(ctx, it.ID)
			if err != nil || cur.ManifestID != it.ManifestID {
				it.ID = 0
				if err := m.insert(ctx, tx, it); err != nil {
					return err
				}
				continue
			}
			it.CreatedAt = cur.CreatedAt
			if it.UpdatedAt.IsZero() {
				it.UpdatedAt = m.now()
			}
			if err := m.write(ctx, tx, it); err != nil {
				return err
			}
		}
		return nil
	})
}

func (m *ManifestItemModel) write(ctx context.Context, db dbgen.DBTX, it *ManifestItem) error {
	p := dbgen.UpdateManifestItemParams(*it)
	out, err := dbgen.New(db).UpdateManifestItem(ctx, p)
	if err != nil {
		return fmt.Errorf("update manifest item %d: %w", it.ID, notFound(err))
	}
	*it = out
	return nil
}

// Write stores every column of an item as it is.
func (m *ManifestItemModel) Write(ctx context.Context, it *ManifestItem) error {
	if m == nil || m.DB == nil {
		return ErrNoDatabase
	}
	return m.write(ctx, m.DB, it)
}

// Delete removes an item.
func (m *ManifestItemModel) Delete(ctx context.Context, id int64) error {
	q, err := m.q()
	if err != nil {
		return err
	}
	n, err := q.DeleteManifestItem(ctx, id)
	if err != nil {
		return fmt.Errorf("delete manifest item: %w", err)
	}
	if n == 0 {
		return ErrRecordNotFound
	}
	return nil
}

// DeleteIDs removes the given items of a manifest (delete_by).
func (m *ManifestItemModel) DeleteIDs(ctx context.Context, manifestID pgtype.UUID, ids []int64) error {
	if m == nil || m.DB == nil {
		return ErrNoDatabase
	}
	if _, err := m.DB.Exec(ctx, `DELETE FROM manifest_items WHERE manifest_id = $1 AND id = ANY($2)`, manifestID, ids); err != nil {
		return fmt.Errorf("delete manifest items: %w", err)
	}
	return nil
}

// MarkDeleting sets deleting on the given items of a manifest
// (update_all(deleting: true): no callbacks, no timestamps).
func (m *ManifestItemModel) MarkDeleting(ctx context.Context, manifestID pgtype.UUID, ids []int64) error {
	if m == nil || m.DB == nil {
		return ErrNoDatabase
	}
	if _, err := m.DB.Exec(ctx, `UPDATE manifest_items SET deleting = true WHERE manifest_id = $1 AND id = ANY($2)`, manifestID, ids); err != nil {
		return fmt.Errorf("mark manifest items: %w", err)
	}
	return nil
}

// Fields returns the field hash of an item with plain values
// (ManifestItem#fields).
func Fields(it *ManifestItem) *manifest.Values {
	v := manifest.NewValues()
	for _, c := range itemColumns {
		v.Set(c.name, ItemValue(it, c.name))
	}
	return v
}

// ItemGetBackup is ManifestItem#get_backup: the fields except
// NON_BACKUP_COLS, as a JSON object.
func ItemGetBackup(it *ManifestItem) []byte {
	m := rec.NewMap()
	for _, c := range itemColumns {
		if slices.Contains(ItemNonBackupCols, c.name) {
			continue
		}
		m.Set(c.name, jsonValue(ItemValue(it, c.name)))
	}
	b, _ := json.Marshal(m)
	return b
}

// AssignOptions are the assign_attributes options (attr_opt).
type AssignOptions struct {
	// Revalidate clears field_error and recomputes the statuses.
	Revalidate bool
	// Status are the update_status! options.
	Status manifest.StatusOptions
}

// Assign is ManifestItem#assign_attributes: attr is normalized
// (normalize_attributes, without validation) and assigned; with
// Revalidate the statuses are recomputed.
func (m *ManifestItemModel) Assign(it *ManifestItem, attr *manifest.Values, opt AssignOptions) error {
	norm := m.Norm.Normalize(attr, manifest.Options{})
	for _, k := range norm.Keys() {
		v, _ := norm.Get(k)
		if err := SetItemValue(it, k, storable(v)); err != nil {
			if !errors.Is(err, ErrInvalidValue) {
				return err
			}
			// A value the column cannot hold (an unparseable date) is
			// assigned as nil, as ActiveRecord type casting does.
			if err := SetItemValue(it, k, nil); err != nil {
				return err
			}
		}
	}
	if opt.Revalidate {
		m.Revalidate(it, opt.Status)
	}
	return nil
}

// storable converts a normalized value for SetItemValue.
func storable(v any) any {
	switch x := v.(type) {
	case *manifest.Values:
		b, _ := json.Marshal(x)
		return json.RawMessage(b)
	case map[string]any, []any:
		b, _ := json.Marshal(x)
		return json.RawMessage(b)
	}
	return v
}

// Revalidate is the revalidate step of ManifestItem#assign_attributes:
// field_error cleared and update_status! with the given options.
func (m *ManifestItemModel) Revalidate(it *ManifestItem, opt manifest.StatusOptions) {
	it.FieldError = nil
	f := Fields(it)
	m.Norm.UpdateStatus(f, opt, nil)
	for _, c := range manifest.StatusColumns {
		v, _ := f.Get(c)
		_ = SetItemValue(it, c, v)
	}
}

// cancelChanges is ManifestItem#cancel_changes! without the save: deleting
// and editing cleared and the backed-up values restored. It reports
// whether anything changed.
func (m *ManifestItemModel) cancelChanges(it *ManifestItem, now time.Time) (bool, error) {
	changed := false
	if it.Deleting != nil && *it.Deleting {
		f := false
		it.Deleting, changed = &f, true
	}
	if it.Editing != nil && *it.Editing {
		f := false
		it.Editing, changed = &f, true
	}
	backup := it.Backup
	if len(backup) > 0 && string(backup) != "null" {
		it.Backup = nil
		changed = true
		var b map[string]any
		if err := json.Unmarshal(backup, &b); err != nil {
			return false, fmt.Errorf("manifest item %d backup: %w", it.ID, err)
		}
		keepTime := false
		for _, c := range itemColumns {
			v, ok := b[c.name]
			if !ok {
				continue
			}
			if c.name == "updated_at" {
				keepTime = true
			}
			if err := SetItemValue(it, c.name, fromJSON(c.kind, v)); err != nil {
				return false, err
			}
		}
		if !keepTime {
			it.UpdatedAt = now
		}
		return true, nil
	}
	if changed {
		it.UpdatedAt = now
	}
	return changed, nil
}

// fromJSON converts a decoded JSON value for a column of the given kind.
func fromJSON(kind ColumnKind, v any) any {
	switch kind {
	case KindStrings:
		l, ok := v.([]any)
		if !ok {
			return v
		}
		out := make([]string, 0, len(l))
		for _, e := range l {
			out = append(out, fmt.Sprint(e))
		}
		return out
	case KindJSON:
		if v == nil {
			return nil
		}
		b, _ := json.Marshal(v)
		return json.RawMessage(b)
	case KindInt, KindID:
		if f, ok := v.(float64); ok {
			return int64(f)
		}
	}
	return v
}

// PendingItemsHash is Manifest#pending_items_hash: id => file_status,
// data_status, ready_status, last_saved, updated_at for the pending items.
func (m *ManifestItemModel) PendingItemsHash(ctx context.Context, manifestID pgtype.UUID) (*rec.Map, error) {
	items, err := m.List(ctx, ItemQuery{Manifest: manifestID, Pending: true})
	if err != nil {
		return nil, err
	}
	return ItemsHash(items, PendingItemCols), nil
}

// PendingItemCols is Manifest::ItemMethods::PENDING_ITEM_COLS.
var PendingItemCols = []string{"file_status", "data_status", "ready_status", "last_saved", "updated_at"}

// ItemSaveCols is ManifestController::ITEM_SAVE_COLS.
var ItemSaveCols = []string{"row", "ready_status", "last_saved", "updated_at", "field_error"}

// ItemsHash is Manifest#items_hash(columns:): id => {column => value},
// plus the columns named by field_error keys.
func ItemsHash(items []ManifestItem, cols []string) *rec.Map {
	out := rec.NewMap()
	for i := range items {
		it := &items[i]
		attrs := rec.NewMap()
		for _, c := range cols {
			attrs.Set(c, jsonValue(ItemValue(it, c)))
		}
		if slices.Contains(cols, "field_error") {
			for k := range ItemFieldError(it) {
				if !slices.Contains(cols, k) {
					if _, ok := ItemColumnKind(k); ok {
						attrs.Set(k, jsonValue(ItemValue(it, k)))
					}
				}
			}
		}
		out.Set(strconv.FormatInt(it.ID, 10), attrs)
	}
	return out
}

// Validate is ManifestItem#valid? (belongs_to :manifest: the manifest must
// exist).
func (m *ManifestItemModel) Validate(ctx context.Context, it *ManifestItem) error {
	if !it.ManifestID.Valid {
		return ValidationErrors{"manifest": {"Manifest must exist"}}
	}
	if m == nil || m.DB == nil {
		return ErrNoDatabase
	}
	var n int
	if err := m.DB.QueryRow(ctx, `SELECT count(*) FROM manifests WHERE id = $1`, it.ManifestID).Scan(&n); err != nil {
		return fmt.Errorf("validate manifest item: %w", err)
	}
	if n == 0 {
		return ValidationErrors{"manifest": {"Manifest must exist"}}
	}
	return nil
}

// AssignNormalized assigns values that are normalized already (the result
// of Normalizer.Normalize, field_error included).
func (m *ManifestItemModel) AssignNormalized(it *ManifestItem, norm *manifest.Values) error {
	for _, k := range norm.Keys() {
		v, _ := norm.Get(k)
		if err := SetItemValue(it, k, storable(v)); err != nil {
			if !errors.Is(err, ErrInvalidValue) {
				return err
			}
			if err := SetItemValue(it, k, nil); err != nil {
				return err
			}
		}
	}
	return nil
}
