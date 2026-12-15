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

func TestShareURL(t *testing.T) {
	pdf := "%PDF-1.7\nbody"
	zipData := "PK\x03\x04zip"
	dir := t.TempDir()
	pdfDest := filepath.Join(dir, "shared.pdf")
	zipDest := filepath.Join(dir, "shared.zip")

	for _, c := range []struct {
		name                                string
		args                                []string
		path, query, mime, response, output string
	}{
		{"list", []string{"list", "--limit", "5"}, "/api/v1/share/tok123/papers", "limit=5", "application/json", "[]", "[]"},
		{"search", []string{"search", "HCI"}, "/api/v1/share/tok123/papers", "q=HCI", "application/json", "[]", "[]"},
		{"show", []string{"show", "42"}, "/api/v1/share/tok123/papers/42", "", "application/json", `{"id":42}`, `{"id":42}`},
		{"grep", []string{"grep", "42", "latency"}, "/api/v1/share/tok123/papers/42/matches", "q=latency", "application/json", "[]", "[]"},
		{"text", []string{"text", "42", "--pages", "1-2"}, "/api/v1/share/tok123/papers/42/text", "pages=1-2", "text/plain", "page1", "page1"},
		{"tags", []string{"tags"}, "/api/v1/share/tok123/tags", "", "application/json", `["HCI"]`, `["HCI"]`},
		{"download", []string{"download", "42", "-o", pdfDest}, "/api/v1/share/tok123/papers/42/pdf", "", "application/pdf", pdf, ""},
		{"export", []string{"export", "-o", zipDest, "--ids", "42"}, "/api/v1/share/tok123/export", "ids=42", "application/zip", zipData, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "" {
					t.Error("unexpected Authorization header on share request")
				}
				k, v, _ := strings.Cut(c.query, "=")
				if r.Method != "GET" || r.URL.Path != c.path || (k != "" && r.URL.Query().Get(k) != v) {
					t.Error("wrong request", r.Method, r.URL)
				}
				w.Header().Set("Content-Type", c.mime)
				io.WriteString(w, c.response)
			}))
			defer s.Close()
			var out bytes.Buffer
			if err := run(c.args, s.URL+"/share/tok123", "ignored-key", nil, &out); err != nil {
				t.Fatal(err)
			}
			if c.output != "" && out.String() != c.output {
				t.Fatalf("got %q, want %q", out.String(), c.output)
			}
		})
	}

	b, err := os.ReadFile(pdfDest)
	if err != nil || string(b) != pdf {
		t.Fatal("downloaded PDF mismatch", err)
	}
	z, err := os.ReadFile(zipDest)
	if err != nil || string(z) != zipData {
		t.Fatal("exported zip mismatch", err)
	}
}

func TestShareFlagAndLink(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("unexpected Authorization header")
		}
		if r.URL.Path != "/sub/api/v1/share/abc_123/tags" {
			t.Error("wrong path", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `["ml"]`)
	}))
	defer s.Close()

	var out bytes.Buffer
	err := run([]string{"--share", s.URL + "/sub/share/abc_123/", "tags"}, "https://other.example", "secret", nil, &out)
	if err != nil || out.String() != `["ml"]` {
		t.Fatal(err, out.String())
	}

	out.Reset()
	err = run([]string{"link", "7", "--page", "3"}, "https://papers.example.org/share/abc_123/", "", nil, &out)
	if err != nil || strings.TrimSpace(out.String()) != "https://papers.example.org/share/abc_123?page=3&paper=7" {
		t.Fatal(err, out.String())
	}
}

func TestShareRejectsWritesAndBadFlag(t *testing.T) {
	shareURL := "https://papers.example.org/share/tok123"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"whoami"}, "share link is read-only (no account session)"},
		{[]string{"update", "1", "--json-file", "-"}, "share link is read-only"},
		{[]string{"create", "--json-file", "-"}, "share link is read-only"},
	} {
		err := run(tc.args, shareURL, "", strings.NewReader(`{"title":"x"}`), io.Discard)
		if err == nil || err.Error() != tc.want {
			t.Fatalf("%v: got %v, want %q", tc.args, err, tc.want)
		}
	}
	if err := run([]string{"--share", "https://papers.example.org", "list"}, "", "", nil, io.Discard); err == nil {
		t.Fatal("expected error for non-share URL")
	}
	if err := run([]string{"--share", shareURL}, "", "", nil, io.Discard); err == nil || err.Error() != usage {
		t.Fatal("expected usage for missing command", err)
	}
}
