// Package s3fake is an in-memory S3 server for tests (path-style requests:
// PutObject, GetObject, HeadObject, DeleteObject, CopyObject and
// ListObjectsV2). It is used only by Go tests.
package s3fake

import (
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// Object is one stored object.
type Object struct {
	Body        []byte
	ContentType string
	Modified    time.Time
}

// Server is the fake S3 service.
type Server struct {
	*httptest.Server
	mu      sync.Mutex
	Objects map[string]*Object // "bucket/key"
	// Requests records "METHOD /bucket/key" for each request.
	Requests []string
}

// New starts a fake S3 server.
func New() *Server {
	s := &Server{Objects: map[string]*Object{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Keys returns the stored "bucket/key" names, sorted.
func (s *Server) Keys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.Objects))
	for k := range s.Objects {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

type listResult struct {
	XMLName  xml.Name `xml:"ListBucketResult"`
	Name     string   `xml:"Name"`
	KeyCount int      `xml:"KeyCount"`
	Contents []struct {
		Key          string `xml:"Key"`
		Size         int    `xml:"Size"`
		LastModified string `xml:"LastModified"`
	} `xml:"Contents"`
	IsTruncated bool `xml:"IsTruncated"`
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/")
	bucket, key, _ := strings.Cut(p, "/")
	key, _ = url.PathUnescape(key)
	full := bucket + "/" + key
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Requests = append(s.Requests, r.Method+" /"+full)
	switch {
	case r.Method == http.MethodGet && key == "" && r.URL.Query().Get("list-type") == "2":
		res := listResult{Name: bucket}
		keys := make([]string, 0)
		for k := range s.Objects {
			if strings.HasPrefix(k, bucket+"/") {
				keys = append(keys, strings.TrimPrefix(k, bucket+"/"))
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			o := s.Objects[bucket+"/"+k]
			res.Contents = append(res.Contents, struct {
				Key          string `xml:"Key"`
				Size         int    `xml:"Size"`
				LastModified string `xml:"LastModified"`
			}{k, len(o.Body), o.Modified.UTC().Format(time.RFC3339)})
		}
		res.KeyCount = len(res.Contents)
		w.Header().Set("Content-Type", "application/xml")
		_ = xml.NewEncoder(w).Encode(res)
	case r.Method == http.MethodPut && r.Header.Get("X-Amz-Copy-Source") != "":
		src, _ := url.PathUnescape(strings.TrimPrefix(r.Header.Get("X-Amz-Copy-Source"), "/"))
		o, ok := s.Objects[src]
		if !ok {
			noSuchKey(w)
			return
		}
		cp := *o
		cp.Modified = time.Now()
		s.Objects[full] = &cp
		w.Header().Set("Content-Type", "application/xml")
		_, _ = io.WriteString(w, `<CopyObjectResult><ETag>"x"</ETag></CopyObjectResult>`)
	case r.Method == http.MethodPut:
		b, _ := io.ReadAll(r.Body)
		s.Objects[full] = &Object{Body: b, ContentType: r.Header.Get("Content-Type"), Modified: time.Now()}
		w.Header().Set("ETag", `"x"`)
	case r.Method == http.MethodGet || r.Method == http.MethodHead:
		o, ok := s.Objects[full]
		if !ok {
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			noSuchKey(w)
			return
		}
		w.Header().Set("Content-Type", o.ContentType)
		w.Header().Set("Last-Modified", o.Modified.UTC().Format(http.TimeFormat))
		if r.Method == http.MethodGet {
			_, _ = w.Write(o.Body)
		}
	case r.Method == http.MethodDelete:
		delete(s.Objects, full)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotImplemented)
	}
}

func noSuchKey(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusNotFound)
	_, _ = io.WriteString(w, `<Error><Code>NoSuchKey</Code><Message>The specified key does not exist.</Message></Error>`)
}
