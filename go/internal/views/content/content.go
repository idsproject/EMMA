// Package content holds the page and email content that the Rails
// application fetched at runtime from UVA's project website
// (https://emma.uvacreate.virginia.edu), plus the local email templates
// translated from app/views/*_mailer/** (transformation-definition section
// 4f). The Go service never fetches page or email content from a remote URL
// at request time: everything here is embedded in the binary.
package content

import "embed"

// FS holds the content templates (mail/*.html).
//
//go:embed mail/*.html
var FS embed.FS
