package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const usage = `chito — CHITO_URL (+ CHITO_API_KEY) or --share SHARE_URL
  login URL | logout | whoami
  list [--unprocessed] [--limit N] [--offset N] [--fields id,title,brief]
  search QUERY [--limit N] [--offset N] [--fields id,title,brief]
  show ID [--fields id,title,brief]
  grep ID QUERY
  link ID [--page N]
  text ID [--pages 3-5]
  tags
  add FILE.pdf [FILE.pdf ...]
  attach ID FILE.pdf
  create --json-file FILE|-
  update ID --json-file FILE|- [--revision N]  (partial JSON object)
  download ID -o FILE.pdf
  export -o FILE.zip [--ids 1,2]
Share URLs (https://.../share/<token>) are read-only and need no API key.
Output: JSON except text/link (plain), multi-add (JSON lines), download/export (file).
Files are never overwritten. Search: tag:HCI year:2020..2025 is:unread -has:doi.`

func main() {
	if err := execute(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func positive(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || strconv.Itoa(n) != s {
		return 0
	}
	return n
}
func parseSharePath(p string) (string, string, bool) {
	trimmed := strings.TrimRight(p, "/")
	i := strings.LastIndex(trimmed, "/share/")
	if i < 0 {
		return "", "", false
	}
	token := trimmed[i+len("/share/"):]
	if token == "" || strings.Contains(token, "/") {
		return "", "", false
	}
	return trimmed[:i], token, true
}
func isShareURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	_, _, ok := parseSharePath(u.Path)
	return ok
}
func run(args []string, base, key string, in io.Reader, out io.Writer) error {
	if len(args) > 0 && args[0] == "--share" {
		if len(args) < 3 {
			return errors.New(usage)
		}
		if !isShareURL(args[1]) {
			return errors.New("expected a share URL ending with /share/<token>")
		}
		return run(args[2:], args[1], "", in, out)
	}
	if len(args) == 0 || args[0] == "help" || args[len(args)-1] == "--help" {
		_, err := fmt.Fprintln(out, usage)
		return err
	}
	invalid := errors.New(usage)
	method, path, kind, dest := "GET", "/papers", "", ""
	var body io.Reader
	q := url.Values{}
	cmd := args[0]
	a := args[1:]
	var fields []string
	var revision string
	if cmd == "list" || cmd == "search" || cmd == "show" {
		var rest []string
		for i := 0; i < len(a); i++ {
			switch a[i] {
			case "--fields", "--limit", "--offset":
				option := a[i]
				i++
				if i >= len(a) {
					return invalid
				}
				if option == "--fields" {
					fields = strings.Split(a[i], ",")
				} else {
					if cmd == "show" || positive(a[i]) == 0 && !(option == "--offset" && a[i] == "0") {
						return invalid
					}
					q.Set(option[2:], a[i])
				}
			default:
				rest = append(rest, a[i])
			}
		}
		a = rest
	}
	switch cmd {
	case "whoami":
		if len(a) != 0 {
			return invalid
		}
		path = "/me"
	case "export":
		if len(a) == 4 && a[2] == "--ids" {
			for _, id := range strings.Split(a[3], ",") {
				if positive(id) == 0 {
					return invalid
				}
			}
			q.Set("ids", a[3])
			a = a[:2]
		}
		if len(a) != 2 || a[0] != "-o" || a[1] == "" {
			return invalid
		}
		path = "/export"
		dest = a[1]
	case "list":
		if len(a) == 1 && a[0] == "--unprocessed" {
			q.Set("processed", "false")
		} else if len(a) != 0 {
			return invalid
		}
	case "search":
		if len(a) != 1 || strings.TrimSpace(a[0]) == "" {
			return invalid
		}
		q.Set("q", a[0])
	case "tags":
		if len(a) != 0 {
			return invalid
		}
		path = "/tags"
	case "add", "attach":
		if cmd == "attach" {
			if len(a) != 2 || positive(a[0]) == 0 {
				return invalid
			}
			path += "/" + a[0] + "/pdf"
			a = a[1:]
		} else if len(a) > 1 {
			for _, f := range a {
				if err := run([]string{"add", f}, base, key, in, out); err != nil {
					return err
				}
				if _, err := fmt.Fprintln(out); err != nil {
					return err
				}
			}
			return nil
		}
		if len(a) != 1 {
			return invalid
		}
		f, err := os.Open(a[0])
		if err != nil {
			return err
		}
		defer f.Close()
		body = f
		method = "POST"
		kind = "application/pdf"
		q.Set("filename", filepath.Base(a[0]))
	case "show", "text", "download", "update", "create", "grep", "link":
		if cmd != "create" {
			if len(a) == 0 || positive(a[0]) == 0 {
				return invalid
			}
			path += "/" + a[0]
		}
		switch cmd {
		case "grep":
			if len(a) != 2 || a[1] == "" {
				return invalid
			}
			path += "/matches"
			q.Set("q", a[1])
		case "link":
			if len(a) == 3 && a[1] == "--page" && positive(a[2]) > 0 {
				q.Set("page", a[2])
			} else if len(a) != 1 {
				return invalid
			}
			q.Set("paper", a[0])
		case "show":
			if len(a) != 1 {
				return invalid
			}
		case "text":
			path += "/text"
			if len(a) == 3 && a[1] == "--pages" {
				lo, hi, ok := strings.Cut(a[2], "-")
				if !ok {
					hi = lo
				}
				if positive(lo) == 0 || positive(hi) < positive(lo) {
					return invalid
				}
				q.Set("pages", a[2])
			} else if len(a) != 1 {
				return invalid
			}
		case "download":
			if len(a) != 3 || a[1] != "-o" || a[2] == "" {
				return invalid
			}
			dest = a[2]
			path += "/pdf"
		case "update", "create":
			if cmd == "update" {
				a = a[1:]
				if len(a) == 4 && a[2] == "--revision" && positive(a[3]) > 0 {
					revision = a[3]
					a = a[:2]
				}
			}
			if len(a) != 2 || a[0] != "--json-file" {
				return invalid
			}
			if a[1] != "-" {
				f, err := os.Open(a[1])
				if err != nil {
					return err
				}
				defer f.Close()
				in = f
			}
			data, err := io.ReadAll(in)
			if err != nil {
				return err
			}
			var obj map[string]json.RawMessage
			if json.Unmarshal(data, &obj) != nil || len(obj) == 0 {
				return errors.New("expected non-empty JSON object")
			}
			body = bytes.NewReader(data)
			method = "PATCH"
			if cmd == "create" {
				method = "POST"
			}
			kind = "application/json"
		}
	default:
		return invalid
	}
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !(u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")) {
		return errors.New("set CHITO_URL to an HTTPS server (HTTP only on localhost)")
	}
	sharePrefix, shareToken, shared := parseSharePath(u.Path)
	if cmd == "link" {
		if shared {
			u.Path = sharePrefix + "/share/" + shareToken
		} else {
			u.Path = strings.TrimRight(u.Path, "/") + "/"
		}
		u.RawQuery = q.Encode()
		_, err = fmt.Fprintln(out, u.String())
		return err
	}
	if shared {
		if cmd == "whoami" {
			return errors.New("share link is read-only (no account session)")
		}
		if method != "GET" {
			return errors.New("share link is read-only")
		}
		u.Path = sharePrefix + "/api/v1/share/" + shareToken + path
	} else {
		if key == "" {
			return errors.New("set CHITO_API_KEY")
		}
		u.Path = strings.TrimRight(u.Path, "/") + "/api/v1" + path
	}
	u.RawQuery = q.Encode()
	req, err := http.NewRequest(method, u.String(), body)
	if err != nil {
		return err
	}
	if !shared {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	if revision != "" {
		req.Header.Set("If-Match", revision)
	}
	if f, ok := body.(*os.File); ok {
		stat, err := f.Stat()
		if err != nil {
			return err
		}
		if !stat.Mode().IsRegular() {
			return errors.New("expected a regular PDF file")
		}
		req.ContentLength = stat.Size()
	}
	if kind != "" {
		req.Header.Set("Content-Type", kind)
	}
	timeout := 3 * time.Minute
	if cmd == "export" {
		timeout = 2 * time.Hour
	}
	client := http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 1024))
		return fmt.Errorf("HTTP %d: %q", res.StatusCode, msg)
	}
	expected := "application/json"
	if cmd == "text" {
		expected = "text/plain"
	}
	if dest != "" {
		expected = "application/pdf"
		if cmd == "export" {
			expected = "application/zip"
		}
	}
	if strings.Split(res.Header.Get("Content-Type"), ";")[0] != expected {
		return fmt.Errorf("expected %s", expected)
	}
	if dest != "" {
		f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, res.Body)
		err = errors.Join(err, f.Close())
		if err != nil {
			os.Remove(dest)
		}
		return err
	}
	if fields != nil {
		return project(res.Body, out, fields, cmd == "show")
	}
	_, err = io.Copy(out, res.Body)
	return err
}
