package layout

import _ "embed"

// layoutCSS is the Go layout stylesheet (layout.css), emitted in <head> after
// application.css. It corrects the compiled Rails layout styles for reflow at
// high zoom levels (WCAG 2.2 1.4.10) and keeps the scroll-to-top button clear
// of page content (2.4.11 Focus Not Obscured).
//
//go:embed layout.css
var layoutCSS string
