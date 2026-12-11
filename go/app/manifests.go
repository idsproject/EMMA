package app

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/idsproject/emma/handler"
	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/cable"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/jobs"
	recmanifest "github.com/idsproject/emma/internal/records/manifest"
	"github.com/idsproject/emma/internal/services/lookup"
	"github.com/idsproject/emma/internal/services/submission"
	"github.com/idsproject/emma/internal/services/transport"
	manifestview "github.com/idsproject/emma/internal/views/manifest"
	"github.com/idsproject/emma/internal/views/model"
)

// newManifestDeps builds the slice 6 dependencies: the ManifestItem
// normalizer, the lookup services (each behind its flag), the submission
// service, the job queue workers' dependencies, the ActionCable endpoint
// and the manifest page builders.
func (app *Application) newManifestDeps() *handler.ManifestDeps {
	cfg, store := app.Config, app.Store
	enums := app.Search.Search.Enums
	norm := &recmanifest.Normalizer{Cfg: recmanifest.LoadConfig(store), Enums: enums, Columns: data.ItemColumnInfo}
	app.Models.ManifestItems.Norm = norm
	app.Models.Manifests.MinFileSize = cfg.Upload.MinSize

	// TODO(Q5): which lookup services IDS Network enables, and their keys.
	reg := lookup.Load(store, lookup.Options{
		WorldCat: cfg.WorldcatEnabled, GoogleBooks: cfg.GoogleEnabled, Crossref: cfg.CrossrefEnabled,
		Keys: map[string]string{
			"world_cat":    cfg.Env.EnvString("WORLDCAT_API_KEY"),
			"google_books": cfg.Env.EnvString("GOOGLE_API_KEY"),
			"crossref":     cfg.Env.EnvString("CROSSREF_API_KEY"),
		},
		Mailto: cfg.ContactEmail,
		HTTP:   transport.New(lookup.DefaultTimeout, nil),
	})

	wfd := app.Uploads.Workflow
	sub := &submission.Service{
		Items: app.Models.ManifestItems, Manifests: app.Models.Manifests, Uploads: app.Models.Uploads,
		Storage: wfd.Storage, Ingest: wfd.Ingest, Cfg: app.Models.Uploads.Cfg, Naming: app.Models.Uploads.Naming,
		SIDs: app.Models.Uploads.SIDs, MissingTitle: wfd.MissingTitle, Logger: app.Logger,
	}

	hub := cable.NewHub()
	var bc cable.Broadcaster = cable.LocalBroadcaster{Hub: hub}
	if app.Models.DB != nil {
		pg := &cable.PGBroadcaster{Pool: app.Models.DB, Hub: hub, Logger: app.Logger}
		app.cableListener = pg
		bc = pg
	}
	bulk := app.bulk
	bulk.Broadcast, bulk.Lookup, bulk.Submission, bulk.Results = bc, reg, sub, app.Models.JobResults
	bulk.Batch = submission.DefaultBatch

	srv := &cable.Server{
		Logger: app.Logger, Hub: hub, Debug: cfg.Manifest.DebugCable,
		Channels: map[string]cable.Channel{
			"LookupChannel": jobs.LookupChannel{Deps: bulk},
			"SubmitChannel": jobs.SubmitChannel{Deps: bulk, Authorized: app.submitAuthorized},
		},
		Identify:    app.cableUser,
		AllowOrigin: cableOrigin,
	}

	views := &manifestview.Builder{
		Store: store, Layout: app.layoutBuilder(),
		Manifest: model.LoadConfig(store, "manifest"), Item: model.LoadConfig(store, "manifest_item"),
		ItemCfg: norm.Cfg, Search: app.Search.Search, Lookup: reg.Enabled(), Test: cfg.EmmaTestSignIn,
	}
	return &handler.ManifestDeps{
		Views:     views,
		Pages:     &model.Builder{Config: views.Manifest, Model: authz.Manifest, Layout: app.layoutBuilder()},
		ItemPages: &model.Builder{Config: views.Item, Model: authz.ManifestItem, Layout: app.layoutBuilder()},
		Norm:      norm, Bulk: bulk, Cable: srv,
		ImportMaxSize: cfg.Manifest.ImportMaxSize, ImportMaxRows: cfg.Manifest.ImportMaxRows,
		Test: cfg.EmmaTestSignIn,
	}
}

// cableOrigin is ActionCable's request origin check: the allowed origins
// (allowed_request_origins) or the same origin as the request host
// (allow_same_origin_as_host).
func cableOrigin(r *http.Request, origin string) bool {
	if allowedOrigin(origin) {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	base, err := url.Parse(gateway.BaseURL(r))
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Scheme, base.Scheme) && strings.EqualFold(u.Host, base.Host)
}

// cableUser is ApplicationCable::Connection#connect: the signed-in user of
// the session (the remember-me cookie applies as for any request).
func (app *Application) cableUser(r *http.Request) *cable.User {
	id := auth.IdentityOf(r)
	if id == nil || id.User == nil {
		return nil
	}
	token := app.Sessions.Token(r.Context())
	uid := id.ID()
	return &cable.User{
		ID: uid, Label: id.Account(),
		Can: func(action, model string) bool {
			if action == "administrator" {
				return id.Administrator()
			}
			return id.Can(action, authz.ModelSubject(model))
		},
		Valid: func(ctx context.Context) bool {
			if token == "" {
				return true
			}
			b, found, err := app.Sessions.Store.Find(token)
			if err != nil {
				return true
			}
			return found && len(b) > 0
		},
	}
}

// submitAuthorized reports whether a cable user may submit the items of a
// manifest (owner, a member of the owner's organization, administrator).
func (app *Application) submitAuthorized(ctx context.Context, u cable.User, manifestID string) bool {
	mf, err := app.Models.Manifests.Get(ctx, manifestID)
	if err != nil {
		return false
	}
	if mf.UserID != nil && *mf.UserID == u.ID {
		return true
	}
	viewer, err := app.Models.Users.Get(ctx, u.ID)
	if err != nil {
		return false
	}
	if u.Can != nil && u.Can("administrator", "") {
		return true
	}
	if mf.UserID == nil || viewer.OrgID == nil {
		return false
	}
	owner, err := app.Models.Users.Get(ctx, *mf.UserID)
	return err == nil && owner.OrgID != nil && *owner.OrgID == *viewer.OrgID
}

// StartBackground starts the job queue workers and the cable notification
// listener (until ctx is done; River is stopped separately).
func (app *Application) StartBackground(ctx context.Context) error {
	if app.River != nil {
		if err := app.River.Start(ctx); err != nil {
			return fmt.Errorf("start job queue: %w", err)
		}
	}
	if app.cableListener != nil {
		go app.cableListener.Listen(ctx)
	}
	return nil
}
