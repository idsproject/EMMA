package layout

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// TestFlashMarkup checks the flash container: notices are role="status",
// errors role="alert", the close-button name is on the container, and the
// flash script (flash.js) follows the application bundle on full and modal
// pages.
func TestFlashMarkup(t *testing.T) {
	p := &Page{
		Lang: "en",
		Head: Head{AppJS: "/assets/application.js", AppCSS: "/assets/application.css"},
		Flash: FlashView{
			Classes:     "flash-messages",
			CloserLabel: "Close",
			Messages: []FlashMessage{
				{Type: "alert", Text: "Something failed"},
				{Type: "notice", Text: "No fields changed"},
			},
		},
	}
	for _, modal := range []bool{false, true} {
		var buf bytes.Buffer
		var err error
		if modal {
			err = Modal(p).Render(context.Background(), &buf)
		} else {
			err = Application(p).Render(context.Background(), &buf)
		}
		if err != nil {
			t.Fatal(err)
		}
		body := buf.String()
		for _, want := range []string{
			`data-closer-label="Close"`,
			`<div class="flash alert" role="alert">Something failed</div>`,
			`<div class="flash notice" role="status">No fields changed</div>`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("modal=%v: missing %s", modal, want)
			}
		}
		app := strings.Index(body, `<script src="/assets/application.js"`)
		js := strings.Index(body, `<script type="text/javascript" id="layout-js">`)
		head := strings.Index(body, `</head>`)
		if app < 0 || js < app || js > head {
			t.Errorf("modal=%v: flash script missing or not after the bundle (bundle %d, script %d, </head> %d)", modal, app, js, head)
		}
		for _, hook := range []string{`"keydown", onKeyDown, true`, `"mousedown", onMouseDown, true`, `"Escape"`, `"Tab"`} {
			if !strings.Contains(body, hook) {
				t.Errorf("modal=%v: flash script lacks %s", modal, hook)
			}
		}
	}
}
