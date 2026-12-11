package layout

import _ "embed"

// layoutCSS is the Go layout stylesheet (layout.css), emitted in <head> after
// application.css. It corrects the compiled Rails layout styles for reflow at
// high zoom levels (WCAG 2.2 1.4.10) and keeps the scroll-to-top button clear
// of page content (2.4.11 Focus Not Obscured).
//
//go:embed layout.css
var layoutCSS string

// flashJS is the Go layout script for flash messages (flash.js), emitted in
// <head> after the application bundle: roles by message type, a named close
// button reachable with Tab, and Escape or a press outside a message closing
// it wherever focus is.
//
//go:embed flash.js
var flashJS string
