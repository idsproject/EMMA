// Package locales embeds the EMMA locale files, copied verbatim from the
// Rails application's config/locales/ directory.
//
// Refresh the copy with `make locales` after changing config/locales.
package locales

import "embed"

// FS holds every locale YAML file, at the same relative paths as under
// config/locales/.
//
//go:embed *.yml all:format all:record all:type
var FS embed.FS
