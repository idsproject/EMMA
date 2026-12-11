package data

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/idsproject/emma/internal/data/dbgen"
	"github.com/idsproject/emma/internal/records/manifest"
)

// Manifest is a row of the "manifests" table (app/models/manifest.rb).
type Manifest = dbgen.Manifest

// ManifestCounts are the item counts of Manifest::ItemMethods.
type ManifestCounts = dbgen.ManifestItemCountsRow

// ManifestModel wraps the manifests table.
type ManifestModel struct {
	DB *pgxpool.Pool
	// Items is the manifest_items model (Manifest has_many manifest_items).
	Items *ManifestItemModel
	// Now returns the current time (tests); nil is time.Now.
	Now func() time.Time
	// MinFileSize is FILE_UPLOAD_MIN_SIZE: save_changes! validates the
	// uploaded files (Record::Uploadable#attached_file_valid?).
	MinFileSize int64
}

// FileTooSmallError is the validation failure of an uploaded file below
// the minimum size.
type FileTooSmallError struct{}

func (FileTooSmallError) Error() string {
	return "Validation failed: File too small to be a valid file"
}

func (m ManifestModel) q() (*dbgen.Queries, error) {
	if m.DB == nil {
		return nil, ErrNoDatabase
	}
	return dbgen.New(m.DB), nil
}

func (m ManifestModel) now() time.Time {
	if m.Now != nil {
		return m.Now().UTC()
	}
	return time.Now().UTC()
}

// ManifestID returns the text id of a manifest.
func ManifestID(mf *Manifest) string { return UUIDString(mf.ID) }

// ManifestLabel is Manifest#label (the name).
func ManifestLabel(mf *Manifest) string { return str(mf.Name) }

// DefaultManifestName is Manifest.default_name:
// "Started <Month> <DD>, <YYYY> at <h>:<mm> <am|pm>".
func DefaultManifestName(t time.Time) string {
	s := t.Format("Started January 02, 2006 at 3:04 pm")
	return strings.Join(strings.Fields(s), " ")
}

// Get returns the manifest with the given id (ErrRecordNotFound for an
// invalid id).
func (m ManifestModel) Get(ctx context.Context, id string) (*Manifest, error) {
	u, ok := ParseUUID(id)
	if !ok {
		return nil, ErrRecordNotFound
	}
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	mf, err := q.GetManifest(ctx, u)
	if err != nil {
		return nil, fmt.Errorf("get manifest %s: %w", id, notFound(err))
	}
	return &mf, nil
}

// Create inserts a manifest.
func (m ManifestModel) Create(ctx context.Context, name string, userID *int64) (*Manifest, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	now := m.now()
	mf, err := q.CreateManifest(ctx, dbgen.CreateManifestParams{Name: ptr(name), UserID: userID, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		return nil, fmt.Errorf("insert manifest: %w", err)
	}
	return &mf, nil
}

// Update writes the name and owner of a manifest; touch sets updated_at.
func (m ManifestModel) Update(ctx context.Context, mf *Manifest, touch bool) (*Manifest, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	if touch {
		mf.UpdatedAt = m.now()
	}
	out, err := q.UpdateManifest(ctx, dbgen.UpdateManifestParams{ID: mf.ID, Name: mf.Name, UserID: mf.UserID, UpdatedAt: mf.UpdatedAt})
	if err != nil {
		return nil, fmt.Errorf("update manifest: %w", notFound(err))
	}
	return &out, nil
}

// Delete removes a manifest and its items (dependent: :destroy).
func (m ManifestModel) Delete(ctx context.Context, mf *Manifest) error {
	if m.DB == nil {
		return ErrNoDatabase
	}
	return pgx.BeginFunc(ctx, m.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM manifest_items WHERE manifest_id = $1`, mf.ID); err != nil {
			return fmt.Errorf("delete manifest items: %w", err)
		}
		n, err := dbgen.New(tx).DeleteManifest(ctx, mf.ID)
		if err != nil {
			return fmt.Errorf("delete manifest: %w", err)
		}
		if n == 0 {
			return ErrRecordNotFound
		}
		return nil
	})
}

// Counts returns the item counts of a manifest.
func (m ManifestModel) Counts(ctx context.Context, mf *Manifest) (ManifestCounts, error) {
	q, err := m.q()
	if err != nil {
		return ManifestCounts{}, err
	}
	c, err := q.ManifestItemCounts(ctx, mf.ID)
	if err != nil {
		return ManifestCounts{}, fmt.Errorf("manifest item counts: %w", err)
	}
	return c, nil
}

// ManifestQuery selects manifests (Manifest.for_user / for_org with the
// pagination of the list pages).
type ManifestQuery struct {
	// User restricts to manifests owned by a user.
	User *int64
	// OrgID restricts to manifests of users of an organization.
	OrgID *int64
	// IDs restricts to the given manifest ids.
	IDs   []string
	Limit int
	// Offset is the number of records to skip.
	Offset int
}

func (q *ManifestQuery) where(args *[]any) string {
	var cond []string
	if q.User != nil {
		*args = append(*args, *q.User)
		cond = append(cond, "manifests.user_id = $"+strconv.Itoa(len(*args)))
	}
	if q.OrgID != nil {
		*args = append(*args, *q.OrgID)
		cond = append(cond, "users.org_id = $"+strconv.Itoa(len(*args)))
	}
	if q.IDs != nil {
		var ids []pgtype.UUID
		for _, s := range q.IDs {
			if u, ok := ParseUUID(s); ok {
				ids = append(ids, u)
			}
		}
		*args = append(*args, ids)
		cond = append(cond, "manifests.id = ANY($"+strconv.Itoa(len(*args))+")")
	}
	if len(cond) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(cond, " AND ")
}

const manifestFrom = " FROM manifests LEFT OUTER JOIN users ON users.id = manifests.user_id"

// List returns the matching manifests (default sort updated_at DESC).
func (m ManifestModel) List(ctx context.Context, mq ManifestQuery) ([]Manifest, error) {
	if m.DB == nil {
		return nil, ErrNoDatabase
	}
	var args []any
	sql := "SELECT manifests.id, manifests.name, manifests.user_id, manifests.created_at, manifests.updated_at" +
		manifestFrom + mq.where(&args) + " ORDER BY manifests.updated_at DESC, manifests.id"
	if mq.Limit > 0 {
		sql += " LIMIT " + strconv.Itoa(mq.Limit)
	}
	if mq.Offset > 0 {
		sql += " OFFSET " + strconv.Itoa(mq.Offset)
	}
	rows, err := m.DB.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list manifests: %w", err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Manifest])
	if err != nil {
		return nil, fmt.Errorf("list manifests: %w", err)
	}
	return list, nil
}

// Count returns the number of matching manifests.
func (m ManifestModel) Count(ctx context.Context, mq ManifestQuery) (int, error) {
	if m.DB == nil {
		return 0, ErrNoDatabase
	}
	var args []any
	var n int
	if err := m.DB.QueryRow(ctx, "SELECT count(*)"+manifestFrom+mq.where(&args), args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("count manifests: %w", err)
	}
	return n, nil
}

// SaveChanges is Manifest#save_changes!: items marked for deletion are
// removed, the others (in row order) get last_saved = updated_at = now,
// row numbers from 1 and delta 0, and are revalidated.
func (m ManifestModel) SaveChanges(ctx context.Context, mf *Manifest) error {
	if m.DB == nil {
		return ErrNoDatabase
	}
	now := m.now()
	return pgx.BeginFunc(ctx, m.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM manifest_items WHERE manifest_id = $1 AND deleting = true`, mf.ID); err != nil {
			return fmt.Errorf("save manifest: %w", err)
		}
		items, err := m.Items.list(ctx, tx, ItemQuery{Manifest: mf.ID})
		if err != nil {
			return err
		}
		for i := range items {
			it := &items[i]
			row := int32(i + 1) //nolint:gosec // row number
			delta := int32(0)
			it.Row, it.Delta = &row, &delta
			it.LastSaved = &now
			it.UpdatedAt = now
			if it.Deleting != nil && *it.Deleting {
				f := false
				it.Deleting = &f
			}
			if it.Editing != nil && *it.Editing {
				f := false
				it.Editing = &f
			}
			if it.Backup != nil {
				it.Backup = nil
			}
			if fd := manifest.FileUploadData(ItemFileData(it)); fd != nil && m.MinFileSize > 0 {
				if md, ok := fd["metadata"].(map[string]any); ok {
					if sz, ok := md["size"].(float64); ok && int64(sz) < m.MinFileSize {
						return FileTooSmallError{}
					}
				}
			}
			m.Items.Revalidate(it, manifest.AllStatus)
			if err := m.Items.write(ctx, tx, it); err != nil {
				return err
			}
		}
		mf.UpdatedAt = m.now()
		_, err = dbgen.New(tx).UpdateManifest(ctx, dbgen.UpdateManifestParams{ID: mf.ID, Name: mf.Name, UserID: mf.UserID, UpdatedAt: mf.UpdatedAt})
		if err != nil {
			return fmt.Errorf("save manifest: %w", err)
		}
		return nil
	})
}

// CancelChanges is Manifest#cancel_changes!: never-saved items are
// removed; if none remain the manifest itself is removed (deleted true);
// otherwise each item is restored from its backup.
func (m ManifestModel) CancelChanges(ctx context.Context, mf *Manifest) (deleted bool, err error) {
	if m.DB == nil {
		return false, ErrNoDatabase
	}
	err = pgx.BeginFunc(ctx, m.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM manifest_items WHERE manifest_id = $1 AND last_saved IS NULL`, mf.ID); err != nil {
			return fmt.Errorf("cancel manifest: %w", err)
		}
		items, err := m.Items.list(ctx, tx, ItemQuery{Manifest: mf.ID})
		if err != nil {
			return err
		}
		if len(items) == 0 {
			deleted = true
			if _, err := dbgen.New(tx).DeleteManifest(ctx, mf.ID); err != nil {
				return fmt.Errorf("cancel manifest: %w", err)
			}
			return nil
		}
		for i := range items {
			it := &items[i]
			changed, err := m.Items.cancelChanges(it, m.now())
			if err != nil {
				return err
			}
			if !changed {
				continue
			}
			if err := m.Items.write(ctx, tx, it); err != nil {
				return err
			}
		}
		return nil
	})
	return deleted, err
}

// OwnerOf returns the owner of a manifest (nil if none).
func (m ManifestModel) OwnerOf(ctx context.Context, users UserModel, mf *Manifest) (*User, error) {
	if mf.UserID == nil {
		return nil, nil //nolint:nilnil // no owner
	}
	u, err := users.Get(ctx, *mf.UserID)
	if errors.Is(err, ErrRecordNotFound) {
		return nil, nil //nolint:nilnil // owner removed
	}
	return u, err
}
