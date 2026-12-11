package handler

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/idsproject/emma/internal/paths"
)

// TestManifestRoutes checks that every slice 6 route in config/routes.rb is
// registered with the Rails methods, and that each named helper in paths
// resolves to that route.
func TestManifestRoutes(t *testing.T) {
	r := chi.NewRouter()
	page := func(string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler { return next }
	}
	(&ManifestHandler{}).Routes(r, page)
	(&ManifestHandler{}).ToolRoutes(r, page)
	(&ManifestItemHandler{}).Routes(r, page)

	const (
		get   = http.MethodGet
		put   = http.MethodPut
		patch = http.MethodPatch
		post  = http.MethodPost
		del   = http.MethodDelete
	)
	viaCreate := []string{put, patch, post}
	viaUpdate := []string{put, patch}
	m, id := "M1", "7"

	tests := []struct {
		methods []string
		path    string
		pattern string
	}{
		{[]string{get}, paths.ManifestIndex(), "/manifest"},
		{[]string{get}, "/manifest/index", "/manifest/index"},
		{[]string{get}, paths.ListAllManifest(), "/manifest/list_all"},
		{[]string{get}, paths.ListOrgManifest(), "/manifest/list_org"},
		{[]string{get}, paths.ListOwnManifest(), "/manifest/list_own"},
		{[]string{get}, paths.NewManifest(), "/manifest/new"},
		{viaCreate, paths.CreateManifest(), "/manifest/create"},
		{[]string{get}, paths.EditSelectManifest(), "/manifest/edit_select"},
		{[]string{get}, paths.EditManifest(m), "/manifest/edit/{id}"},
		{viaUpdate, paths.UpdateManifest(m), "/manifest/update/{id}"},
		{[]string{get}, paths.DeleteSelectManifest(), "/manifest/delete_select"},
		{[]string{get}, paths.DeleteManifest(m), "/manifest/delete/{id}"},
		{[]string{del}, paths.DestroyManifest(m), "/manifest/destroy/{id}"},
		{viaCreate, paths.SaveManifest(m), "/manifest/save/{id}"},
		{viaCreate, paths.CancelManifest(m), "/manifest/cancel/{id}"},
		{[]string{get}, paths.RemitSelectManifest(), "/manifest/remit_select"},
		{[]string{get}, paths.RemitManifest(m), "/manifest/remit/{id}"},
		{[]string{get}, "/manifest/get_job_result/J", "/manifest/get_job_result/{job_id}"},
		{[]string{get}, "/manifest/get_job_result/J/a/b", "/manifest/get_job_result/{job_id}/*"},
		{[]string{get}, "/tool/get_job_result/J", "/tool/get_job_result/{job_id}"},
		{[]string{get}, "/tool/get_job_result/J/a", "/tool/get_job_result/{job_id}/*"},
		{[]string{get}, paths.ShowSelectManifest(), "/manifest/show_select"},
		{[]string{get}, paths.ShowManifest(m), "/manifest/show/{id}"},
		{[]string{get}, "/manifest/" + m, "/manifest/{id}"},

		{[]string{get}, paths.NewManifestItem(m), "/manifest_item/new/{manifest}"},
		{viaCreate, paths.CreateManifestItem(m), "/manifest_item/create/{manifest}"},
		{[]string{get}, paths.EditManifestItem(m, id), "/manifest_item/edit/{manifest}/{id}"},
		{viaUpdate, paths.UpdateManifestItem(m, id), "/manifest_item/update/{manifest}/{id}"},
		{[]string{get}, paths.DeleteManifestItem(m, id), "/manifest_item/delete/{manifest}/{id}"},
		{[]string{del}, paths.DestroyManifestItem(m, id), "/manifest_item/destroy/{manifest}/{id}"},
		{[]string{post}, "/manifest_item/start_edit/" + id, "/manifest_item/start_edit/{id}"},
		{[]string{post}, "/manifest_item/finish_edit/" + id, "/manifest_item/finish_edit/{id}"},
		{[]string{post}, "/manifest_item/row_update/" + id, "/manifest_item/row_update/{id}"},
		{[]string{post}, paths.ManifestItemUpload(), "/manifest_item/upload"},
		{[]string{get}, paths.BulkNewManifestItem(m), "/manifest_item/bulk/new/{manifest}"},
		{viaCreate, paths.BulkCreateManifestItem(m), "/manifest_item/bulk/create/{manifest}"},
		{[]string{get}, paths.BulkEditManifestItem(m), "/manifest_item/bulk/edit/{manifest}"},
		// Rails VIA_UPDATE; Go also accepts POST (deliberate difference 3).
		{viaCreate, paths.BulkUpdateManifestItem(m), "/manifest_item/bulk/update/{manifest}"},
		{viaUpdate, paths.BulkFieldsManifestItem(m), "/manifest_item/bulk/fields/{manifest}"},
		{[]string{get}, paths.BulkDeleteManifestItem(m), "/manifest_item/bulk/delete/{manifest}"},
		{[]string{del}, paths.BulkDestroyManifestItem(m), "/manifest_item/bulk/destroy/{manifest}"},
		{[]string{get}, "/manifest_item/show/" + m + "/" + id, "/manifest_item/show/{manifest}/{id}"},
		{[]string{get}, paths.ShowManifestItem(m, id), "/manifest_item/{manifest}/{id}"},
		{[]string{get}, paths.ManifestItemIndex(m), "/manifest_item/{manifest}"},
	}
	for _, tt := range tests {
		for _, method := range tt.methods {
			rctx := chi.NewRouteContext()
			if !r.Match(rctx, method, tt.path) {
				t.Errorf("%s %s: no route", method, tt.path)
				continue
			}
			if got := rctx.RoutePattern(); got != tt.pattern {
				t.Errorf("%s %s: route %q, want %q", method, tt.path, got, tt.pattern)
			}
		}
	}

	// Methods Rails does not route must not match.
	for _, tt := range []struct{ method, path string }{
		{get, paths.SaveManifest(m)},
		{get, paths.CancelManifest(m)},
		{post, paths.UpdateManifest(m)},
		{post, paths.UpdateManifestItem(m, id)},
		{post, paths.BulkFieldsManifestItem(m)},
		{get, paths.DestroyManifest(m)},
	} {
		if r.Match(chi.NewRouteContext(), tt.method, tt.path) {
			t.Errorf("%s %s: unexpected route", tt.method, tt.path)
		}
	}
}
