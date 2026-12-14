package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkflow(t *testing.T) {
	pdf := "%PDF-1.7\n\x00\xff"
	patch := `{"summary":"日本語","processed":true}`
	dir := t.TempDir()
	src := filepath.Join(dir, "論文.pdf")
	dest := filepath.Join(dir, "out.pdf")
	if err := os.WriteFile(src, []byte(pdf), 0600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args                                      []string
		method, path, query, body, mime, response string
	}{
		{[]string{"add", src}, "POST", "papers", "filename=論文.pdf", pdf, "application/json", "{}"},
		{[]string{"list", "--unprocessed"}, "GET", "papers", "processed=false", "", "application/json", "[]"},
		{[]string{"search", "負荷 & HCI"}, "GET", "papers", "q=負荷 & HCI", "", "application/json", "[]"},
		{[]string{"text", "42", "--pages", "1-2"}, "GET", "papers/42/text", "pages=1-2", "", "text/plain", "原文"},
		{[]string{"update", "42", "--json-file", "-"}, "PATCH", "papers/42", "", patch, "application/json", "{}"},
		{[]string{"download", "42", "-o", dest}, "GET", "papers/42/pdf", "", "", "application/pdf", pdf},
	} {
		t.Run(c.args[0], func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				k, v, _ := strings.Cut(c.query, "=")
				b, _ := io.ReadAll(r.Body)
				if r.Header.Get("Authorization") != "Bearer test" || r.Method != c.method || r.URL.Path != "/api/v1/"+c.path || r.URL.Query().Get(k) != v || string(b) != c.body {
					t.Error("wrong request", r.Method, r.URL, string(b))
				}
				w.Header().Set("Content-Type", c.mime)
				io.WriteString(w, c.response)
			}))
			defer s.Close()
			var out bytes.Buffer
			call := func() error { return run(c.args, s.URL, "test", strings.NewReader(patch), &out) }
			if err := call(); err != nil {
				t.Fatal(err)
			}
			if c.mime == "application/pdf" {
				if call() == nil {
					t.Fatal("overwrote file")
				}
				b, err := os.ReadFile(dest)
				if err != nil || string(b) != pdf {
					t.Fatal("PDF mismatch")
				}
			} else if out.String() != c.response {
				t.Fatal(out.String())
			}
		})
	}
}
func TestReject(t *testing.T) {
	for _, a := range [][]string{{"show", "../1"}, {"text", "1", "--pages", "4-2"}, {"update", "1", "--json-file", "-"}} {
		want := usage
		if a[0] == "update" {
			want = "expected non-empty JSON object"
		}
		if err := run(a, "", "", strings.NewReader("[]"), io.Discard); err == nil || err.Error() != want {
			t.Fatal(a, err)
		}
	}
}
