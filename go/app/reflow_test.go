package app_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLayoutStylesheet checks that the Go layout stylesheet (reflow and
// scroll-button gutter rules, internal/views/layout/layout.css) follows
// application.css in <head> on full and modal pages.
func TestLayoutStylesheet(t *testing.T) {
	h := localApp(t).Handler()
	for _, target := range []string{"/health/run_state", "/health/run_state?modal=true", "/system_unavailable"} {
		rec := do(t, h, "GET", target, nil)
		body := rec.Body.String()
		appCSS := strings.Index(body, `<link rel="stylesheet" href="/assets/application-`)
		style := strings.Index(body, `<style id="layout-css">`)
		head := strings.Index(body, `</head>`)
		if appCSS < 0 || style < 0 || style < appCSS || style > head {
			t.Errorf("%s: layout stylesheet missing or not after application.css (link %d, style %d, </head> %d)", target, appCSS, style, head)
			continue
		}
		for _, rule := range []string{"--scroll-gutter", ".notice-area.bottom", ".flash-messages.floating", ".form-fields .menu.multi > ul"} {
			if !strings.Contains(body[style:head], rule) {
				t.Errorf("%s: layout stylesheet lacks %q", target, rule)
			}
		}
	}
}

// TestReflow runs testdata/contract/reflow_check.js (header overlap, scroll
// button covering content or the focused element, horizontal scrolling at
// 100%, 200% and 400% zoom) on the slice 1 to 4 pages of a test server
// loaded with the Rails fixtures (searches answered by the fake index of
// search_test.go). It needs a browser, so it runs only with
// REFLOW_CHECK=true, DB_URL, CHROMEDRIVER and NODE_PATH (a node_modules
// directory with selenium-webdriver) set.
func TestReflow(t *testing.T) {
	if os.Getenv("REFLOW_CHECK") != "true" {
		t.Skip("REFLOW_CHECK not set to true")
	}
	if os.Getenv("CHROMEDRIVER") == "" || os.Getenv("NODE_PATH") == "" {
		t.Skip("CHROMEDRIVER or NODE_PATH not set")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found")
	}
	srv, _, _ := searchServer(t)
	script, err := filepath.Abs("../testdata/contract/reflow_check.js")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	//nolint:gosec // node and the script path are fixed; the URL is the test server
	cmd := exec.CommandContext(ctx, node, script, srv.URL,
		idOf("one"), idOf("edit_example"), idOf("delete_example"), idOf("test_dso_1"))
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("reflow check failed: %v", err)
	}
}

// TestAxe5 runs testdata/contract/axe_slice5.js (axe-core, WCAG 2.2 AA) on
// the slice 5 pages of a test server. It runs when AXE_CHECK=true and
// DB_URL, CHROMEDRIVER and NODE_PATH (selenium-webdriver and axe-core) are
// set.
func TestAxe5(t *testing.T) {
	if os.Getenv("AXE_CHECK") != "true" {
		t.Skip("AXE_CHECK not set to true")
	}
	if os.Getenv("CHROMEDRIVER") == "" || os.Getenv("NODE_PATH") == "" {
		t.Skip("CHROMEDRIVER or NODE_PATH not set")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found")
	}
	srv, _, _ := uploadServer(t)
	script, err := filepath.Abs("../testdata/contract/axe_slice5.js")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	//nolint:gosec // node and the script path are fixed; the URL is the test server
	cmd := exec.CommandContext(ctx, node, script, srv.URL,
		idOf("one"), idOf("edit_example"), idOf("delete_example"), idOf("test_dso_1"))
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("axe check failed: %v", err)
	}
}

// TestFlashKeyboard runs testdata/contract/flash_check.js (flash message
// roles, Tab to the close button and back, Escape from a form field and a
// grid cell editor, click elsewhere) against a test server with the lookup
// service enabled (the grid editor). It runs when FLASH_CHECK=true and
// DB_URL, CHROMEDRIVER and NODE_PATH (selenium-webdriver) are set.
func TestFlashKeyboard(t *testing.T) {
	if os.Getenv("FLASH_CHECK") != "true" {
		t.Skip("FLASH_CHECK not set to true")
	}
	if os.Getenv("CHROMEDRIVER") == "" || os.Getenv("NODE_PATH") == "" {
		t.Skip("CHROMEDRIVER or NODE_PATH not set")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found")
	}
	srv, _, _ := cableServer(t)
	script, err := filepath.Abs("../testdata/contract/flash_check.js")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	//nolint:gosec // node and the script path are fixed; the URL is the test server
	cmd := exec.CommandContext(ctx, node, script, srv.URL, "4b4387f3-0755-5de4-a5a6-ffd36b4a40f5")
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("flash check failed: %v", err)
	}
}
