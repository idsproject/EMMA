package app

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/idsproject/emma/handler"
	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/fileformat"
	recupload "github.com/idsproject/emma/internal/records/upload"
	"github.com/idsproject/emma/internal/services/awss3"
	"github.com/idsproject/emma/internal/services/ingest"
	"github.com/idsproject/emma/internal/storage"
	"github.com/idsproject/emma/internal/views/model"
	uploadview "github.com/idsproject/emma/internal/views/upload"
	wf "github.com/idsproject/emma/internal/workflow/upload"
)

// newUploadDeps builds the Uploads slice dependencies: the uploads model
// configuration, Shrine-compatible storage (S3 when cloud storage is on,
// the local file system otherwise), the Ingest API client, the S3 bucket
// listing and the upload page builders.
func (app *Application) newUploadDeps(ctx context.Context) (*handler.UploadDeps, error) {
	cfg := app.Config
	uc := cfg.Upload
	store := app.Store
	m := &app.Models.Uploads
	m.Cfg = recupload.LoadConfig(store)
	m.Groups = recupload.LoadGroups(store)
	m.Naming = fileformat.Load(store)
	m.SIDs = &recupload.SIDGenerator{}
	m.BaseURL = cfg.ProductionURL

	var st *storage.Storage
	var aws *awss3.Service
	if uc.CloudStorage {
		client, err := awss3.NewClient(ctx, awss3.Options{Region: uc.AWSRegion, AccessKey: uc.AWSAccessKeyID, SecretKey: uc.AWSSecretKey})
		if err != nil {
			return nil, fmt.Errorf("s3 client: %w", err)
		}
		if uc.AWSBucket == "" {
			app.Logger.Warn("SHRINE_CLOUD_STORAGE is on but AWS_BUCKET is not set: uploads fail")
		}
		st = storage.NewS3(client, uc.AWSBucket, cfg.Deployed)
		aws = &awss3.Service{Client: client, Buckets: map[string]string{"emma": uc.AWSBucket}}
	} else {
		dir, err := filepath.Abs(uc.StorageDir)
		if err != nil {
			return nil, fmt.Errorf("storage dir: %w", err)
		}
		if st, err = storage.NewFileSystem(dir); err != nil {
			return nil, err
		}
	}
	m.Storage = st
	app.Models.Uploads = *m

	// TODO(Q1)/TODO(Q2): emma-index is called server to server with
	// X-API-Key and X-Gateway-Auth.
	client := ingest.New(cfg.EmmaIndexURL, cfg.IngestAPIKey, cfg.GatewaySharedSecret, store, uc.IngestMaxSize)
	client.Disabled = uc.DisableIndexUpdate
	formats := app.Search.Search.Enums.Values("DublinCoreFormat")
	deps := &wf.Deps{
		Uploads: *m, Storage: st, Ingest: client, Store: store, Logger: app.Logger, Formats: formats,
		Deployed: cfg.Deployed, MinSize: uc.MinSize, Strict: uc.StrictFormats,
		MissingTitle: store.ConfigTerm(nil, "ingest", "missing_title"),
	}
	views := &uploadview.Builder{
		Store: store, Cfg: m.Cfg, Groups: m.Groups, Layout: app.layoutBuilder(), Search: app.Search.Search,
		LogoURL: app.Assets.Path("EMMA-300x100-center.png"),
	}
	pages := &model.Builder{Config: model.LoadConfig(store, "upload"), Model: authz.Upload, Layout: app.layoutBuilder()}
	return &handler.UploadDeps{Views: views, Pages: pages, Workflow: deps, AWS: aws, Test: cfg.EmmaTestSignIn}, nil
}
