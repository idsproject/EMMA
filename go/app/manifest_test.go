package app_test

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

const golden6 = "../testdata/golden/6/"

// TestStatusMatrix6 replays the status codes and redirects recorded from
// Rails for the slice-6 GET routes (testdata/golden/6/status_matrix.tsv).
func TestStatusMatrix6(t *testing.T) {
	srv, _, _ := uploadServer(t)
	clients := map[string]*client{}
	for _, row := range readTSV6(t, "status_matrix.tsv") {
		user, path, status := row[0], row[2], row[3]
		loc := ""
		if len(row) > 4 {
			loc = row[4]
		}
		if deliberate6(user, path, status) {
			continue
		}
		c := clients[user]
		if c == nil {
			c = newClient(t, srv)
			if user != "anonymous" {
				c.signInAs(users5(user))
			}
			clients[user] = c
		}
		s, l, _, _ := c.do(http.MethodGet, path, nil, "Accept", "text/html")
		if fmtInt(int64(s)) != status || l != loc {
			t.Errorf("%s %s = %d %q; want %s %q", user, path, s, l, status, loc)
		}
	}
}

// otherManifest is "Manifest A by test_dso_2" (another organization).
const otherManifest = "f71dca7b-5f4f-52ba-a812-8a4d926e2d2a"

// deliberate6 are the recorded Rails responses that Go deliberately does
// not reproduce (TRANSLATION_PROGRESS slice 6): job results are given only
// to the user who started the job (Rails answered "null" with 200 for any
// job id), and the item list and removal page of another organization's
// manifest are not shown (Rails had no record check there).
func deliberate6(user, path, status string) bool {
	switch {
	case strings.HasPrefix(path, "/manifest/get_job_result/") && status == "200":
		return true
	case strings.HasPrefix(path, "/manifest_item/"+otherManifest) && status == "200":
		return true
	case strings.HasPrefix(path, "/manifest/delete/"+otherManifest) && status == "200":
		return true
	}
	return false
}

func readTSV6(t *testing.T, name string) [][]string {
	t.Helper()
	return readTSVPath(t, golden6+name)
}

func readTSVPath(t *testing.T, name string) [][]string {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out [][]string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if line := sc.Text(); line != "" {
			out = append(out, strings.Split(line, "\t"))
		}
	}
	return out
}

const (
	ownManifest = "4b4387f3-0755-5de4-a5a6-ffd36b4a40f5" // Manifest A by test_dso_1
	ownItem     = "1017031995"
)

var (
	reURL6       = regexp.MustCompile(`https?://[^/"<]+/`)
	reTimestamp6 = regexp.MustCompile(`<timestamp>[^<]*</timestamp>`)
	reManifest6  = regexp.MustCompile(`(?s)<manifest id=.*?</manifest>`)
)

// normJSON6 normalizes a JSON body: timestamps and hosts replaced and
// lists (the manifest list order of equal updated_at values is not
// defined) sorted.
func normJSON6(t *testing.T, s string) string {
	t.Helper()
	s = reURL6.ReplaceAllString(s, "<HOST>/")
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("json: %v: %.200s", err, s)
	}
	if l, ok := v.([]any); ok {
		sort.Slice(l, func(i, j int) bool {
			a, _ := json.Marshal(l[i])
			b, _ := json.Marshal(l[j])
			return string(a) < string(b)
		})
	}
	b, _ := json.Marshal(v)
	return reTimes5.ReplaceAllString(string(b), "<T>")
}

func normXML6(s string) string {
	s = reTimestamp6.ReplaceAllString(strings.TrimSpace(s), "<timestamp/>")
	blocks := reManifest6.FindAllString(s, -1)
	sort.Strings(blocks)
	s = reManifest6.ReplaceAllString(s, "<M/>") + strings.Join(blocks, "\n")
	return reTimes5.ReplaceAllString(s, "<T>")
}

// TestGoldenManifests compares the manifest and manifest item JSON/XML
// with the Rails recordings for each fixture user.
func TestGoldenManifests(t *testing.T) {
	srv, _, _ := uploadServer(t)
	paths := map[string]string{
		"list_all": "/manifest/list_all", "list_org": "/manifest/list_org", "list_own": "/manifest/list_own",
		"show": "/manifest/show/" + ownManifest, "items": "/manifest_item/" + ownManifest,
		"item": "/manifest_item/" + ownManifest + "/" + ownItem,
	}
	compared := 0
	for _, user := range []string{"anonymous", "test_guest_1", "test_staff_1", "test_dso_1", "test_man_1", "test_adm"} {
		c := newClient(t, srv)
		if user != "anonymous" {
			c.signInAs(users5(user))
		}
		for name, p := range paths {
			for _, ext := range []string{"json", "xml"} {
				want, err := os.ReadFile(golden6 + user + "_" + name + "." + ext)
				if err != nil {
					t.Fatal(err)
				}
				s, _, body, _ := c.do(http.MethodGet, p+"."+ext, nil, "Accept", "*/*")
				if s != http.StatusOK {
					if !strings.Contains(string(want), "error") {
						t.Errorf("%s %s.%s: status %d", user, p, ext, s)
					}
					continue
				}
				if user == "test_adm" && name == "items" {
					// For an administrator Rails listed the items of every
					// manifest (22) under any manifest id; Go lists the
					// manifest's own items (deliberate).
					continue
				}
				compared++
				if ext == "json" {
					if g, w := normJSON6(t, body), normJSON6(t, string(want)); g != w {
						t.Errorf("%s %s.json:\n got %.900s\nwant %.900s", user, p, g, w)
					}
				} else if g, w := normXML6(body), normXML6(string(want)); g != w {
					t.Errorf("%s %s.xml:\n got %.900s\nwant %.900s", user, p, g, w)
				}
			}
		}
	}
	if compared < 40 {
		t.Errorf("only %d responses compared", compared)
	}
}
