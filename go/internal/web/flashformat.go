package web

import (
	"html"
	"strings"
)

// FlashLines renders messages the way FlashHelper#flash_format does for a
// controller (HTML mode): each message becomes an escaped
// `<div class="line"><div class="part col-1 first last">...</div></div>`
// ("line single" when there is exactly one), joined by newlines.
func FlashLines(msgs ...string) string {
	var parts []string
	for _, m := range msgs {
		if strings.TrimSpace(m) != "" {
			parts = append(parts, m)
		}
	}
	cls := "line"
	if len(parts) == 1 {
		cls = "line single"
	}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, `<div class="`+cls+`"><div class="part col-1 first last">`+html.EscapeString(p)+`</div></div>`)
	}
	return strings.Join(out, "\n")
}

// FlashText renders a single plain message as flash HTML without the line
// wrapper (Devise set_flash_message, which stores the translated text).
func FlashText(msg string) string {
	return html.EscapeString(msg)
}
