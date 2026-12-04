// Package static embeds the files the Go service serves as static assets:
//
//   - assets/: copies of the compiled bundle in app/assets/builds and of the
//     images in app/assets/images, served under /assets/.
//   - public/: a copy of the Rails public/ directory, served at the root.
//
// Refresh the copies with `make assets` after rebuilding the Rails assets.
package static

import "embed"

// Assets holds the files served under /assets/.
//
//go:embed all:assets
var Assets embed.FS

// Public holds the files served from the site root.
//
//go:embed all:public
var Public embed.FS
