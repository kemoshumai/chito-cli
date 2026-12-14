package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProjection(t *testing.T) {
	var output bytes.Buffer
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("limit") != "2" || r.URL.Query().Get("processed") != "false" {
			t.Error(r.URL)
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		io.WriteString(w, `[{"id":9,"title":"題名","notes":"private"}]`)
	}))
	defer s.Close()
	err := run([]string{"list", "--unprocessed", "--fields", "id,title", "--limit", "2"}, s.URL, "token", nil, &output)
	if err != nil || strings.TrimSpace(output.String()) != `[{"id":9,"title":"題名"}]` {
		t.Fatal(err, output.String())
	}
}
func TestSafeTransport(t *testing.T) {
	for _, base := range []string{"http://papers.example.org", "https://user@papers.example.org", "https://papers.example.org/?key=test"} {
		if run([]string{"whoami"}, base, "secret", nil, io.Discard) == nil {
			t.Fatal(base)
		}
	}
	var output bytes.Buffer
	err := run([]string{"link", "5", "--page", "2"}, "https://example.org", "secret", nil, &output)
	if err != nil || strings.TrimSpace(output.String()) != "https://example.org/?page=2&paper=5" {
		t.Fatal(err, output.String())
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/me" {
			t.Error("redirect followed")
		}
		http.Redirect(w, r, "/target", http.StatusFound)
	}))
	defer s.Close()
	if err := run([]string{"whoami"}, s.URL, "secret", nil, io.Discard); err == nil || !strings.Contains(err.Error(), "302") {
		t.Fatal(err)
	}
}
