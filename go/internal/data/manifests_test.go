package data_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/records/manifest"
	"github.com/idsproject/emma/internal/testdb"
	"github.com/idsproject/emma/internal/views/search"
	"github.com/idsproject/emma/locales"
)

func manifestModels(t *testing.T) data.Models {
	t.Helper()
	pool := testdb.Open(t)
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	m := data.NewModels(pool)
	m.ManifestItems.Norm = &manifest.Normalizer{
		Cfg: manifest.LoadConfig(store), Enums: search.LoadEnums(store, [][2]string{{"emma", "EMMA"}}),
		Columns: data.ItemColumnInfo,
	}
	return m
}

// TestManifestValid translates test/models/manifest_test.rb and
// manifest_item_test.rb: the fixtures are valid records (a manifest item
// belongs to an existing manifest).
func TestManifestValid(t *testing.T) {
	m := manifestModels(t)
	ctx := context.Background()
	mf, err := m.Manifests.Get(ctx, testdb.IdentifyUUID("example"))
	if err != nil {
		t.Fatal(err)
	}
	if data.ManifestLabel(mf) != "Example manifest" {
		t.Errorf("label %q", data.ManifestLabel(mf))
	}
	for _, label := range []string{"example", "one", "two"} {
		it, err := m.ManifestItems.Get(ctx, testdb.Identify(label))
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		if err := m.ManifestItems.Validate(ctx, it); err != nil {
			t.Errorf("%s: %v", label, err)
		}
	}
	jr, err := m.JobResults.Column(ctx, pgtype.UUID{Valid: true}, "output")
	if err == nil || jr != nil {
		t.Errorf("job result without job: %s %v", jr, err)
	}
}

// TestManifestCounts checks Manifest::ItemMethods counts on the fixtures.
func TestManifestCounts(t *testing.T) {
	m := manifestModels(t)
	ctx := context.Background()
	mf, err := m.Manifests.Get(ctx, testdb.IdentifyUUID("dso_1_A"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := m.Manifests.Counts(ctx, mf)
	if err != nil {
		t.Fatal(err)
	}
	if c.Active != 3 || c.Saved != 3 || c.Pending != 0 || c.NeverSaved != 0 {
		t.Errorf("counts %+v", c)
	}
	mf, err = m.Manifests.Get(ctx, testdb.IdentifyUUID("csv"))
	if err != nil {
		t.Fatal(err)
	}
	if c, err = m.Manifests.Counts(ctx, mf); err != nil || c.Active != 3 || c.NeverSaved != 3 || c.Pending != 3 {
		t.Errorf("csv counts %+v %v", c, err)
	}
}

// TestManifestSaveCancel exercises Manifest#save_changes! and
// cancel_changes!.
func TestManifestSaveCancel(t *testing.T) {
	m := manifestModels(t)
	ctx := context.Background()
	mf, err := m.Manifests.Get(ctx, testdb.IdentifyUUID("csv"))
	if err != nil {
		t.Fatal(err)
	}
	items, err := m.ManifestItems.List(ctx, data.ItemQuery{Manifest: mf.ID})
	if err != nil || len(items) != 3 {
		t.Fatalf("items %d %v", len(items), err)
	}
	// Mark the last item for deletion; save renumbers the others.
	if err := m.ManifestItems.MarkDeleting(ctx, mf.ID, []int64{items[2].ID}); err != nil {
		t.Fatal(err)
	}
	if err := m.Manifests.SaveChanges(ctx, mf); err != nil {
		t.Fatal(err)
	}
	items, err = m.ManifestItems.List(ctx, data.ItemQuery{Manifest: mf.ID})
	if err != nil || len(items) != 2 {
		t.Fatalf("after save %d %v", len(items), err)
	}
	for i, it := range items {
		if *it.Row != int32(i+1) || *it.Delta != 0 || it.LastSaved == nil || !it.LastSaved.Equal(it.UpdatedAt) {
			t.Errorf("item %d: row %v delta %v saved %v updated %v", it.ID, *it.Row, *it.Delta, it.LastSaved, it.UpdatedAt)
		}
		if it.FileStatus == nil || *it.FileStatus != "missing" || *it.ReadyStatus != "missing" {
			t.Errorf("item %d statuses %v %v", it.ID, it.FileStatus, it.ReadyStatus)
		}
	}
	// Edit one item with a backup, then cancel: the backup is restored.
	it := &items[0]
	before := it.DcTitle
	it.Backup = data.ItemGetBackup(it)
	title := "Changed"
	it.DcTitle = &title
	it.UpdatedAt = time.Now().UTC()
	if err := m.ManifestItems.Write(ctx, it); err != nil {
		t.Fatal(err)
	}
	deleted, err := m.Manifests.CancelChanges(ctx, mf)
	if err != nil || deleted {
		t.Fatalf("cancel %v %v", deleted, err)
	}
	got, err := m.ManifestItems.Get(ctx, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if (before == nil) != (got.DcTitle == nil) || (before != nil && *before != *got.DcTitle) || got.Backup != nil {
		t.Errorf("restored %v backup %s", got.DcTitle, got.Backup)
	}
	// A manifest with only never-saved items is removed by cancel.
	mf2, err := m.Manifests.Get(ctx, testdb.IdentifyUUID("json"))
	if err != nil {
		t.Fatal(err)
	}
	if deleted, err := m.Manifests.CancelChanges(ctx, mf2); err != nil || !deleted {
		t.Errorf("cancel json %v %v", deleted, err)
	}
}

// TestManifestItemAssign checks assign_attributes with revalidation.
func TestManifestItemAssign(t *testing.T) {
	m := manifestModels(t)
	ctx := context.Background()
	it, err := m.ManifestItems.Get(ctx, testdb.Identify("example"))
	if err != nil {
		t.Fatal(err)
	}
	attr := manifest.NewValues().Set("dc_title", "  A Title ").Set("dc_language", "English; fre").
		Set("file_data", "file.pdf").Set("bogus", "x")
	if err := m.ManifestItems.Assign(it, attr, data.AssignOptions{Revalidate: true, Status: manifest.AllStatus}); err != nil {
		t.Fatal(err)
	}
	if *it.DcTitle != "A Title" || len(it.DcLanguage) != 2 || it.DcLanguage[0] != "eng" || *it.Repository != "emma" {
		t.Errorf("assigned %v %v %v", *it.DcTitle, it.DcLanguage, *it.Repository)
	}
	var fd map[string]any
	if err := json.Unmarshal(it.FileData, &fd); err != nil || fd["name"] != "file.pdf" {
		t.Errorf("file_data %s", it.FileData)
	}
	if *it.FileStatus != "name_only" || *it.DataStatus != "no_rem" || *it.ReadyStatus != "missing" {
		t.Errorf("statuses %s %s %s", *it.FileStatus, *it.DataStatus, *it.ReadyStatus)
	}
}
