# chito-cli

Standalone Go client and Pi skill for the chito paper library REST API v1. No server source tree is required.

## Build

Go 1.24 or later:

```sh
go test ./...
go vet ./...
go build -trimpath -o chito .
```

On Windows use `go build -trimpath -o chito.exe .`. Put the executable on PATH. For cross builds set GOOS and GOARCH, e.g. `GOOS=linux GOARCH=amd64 go build -o dist/chito-linux-amd64 .`.

## Credentials

Create a personal token in the web Settings. Use read-only for research or read/add/edit for organization. No delete scope is needed. Run:

```sh
chito login https://papers.example.org
chito whoami
```

Login prompts for the token without echo, validates it and stores one connection in the OS keyring. Use Windows Credential Manager, macOS Keychain, or Linux Secret Service. `chito logout` removes the local credential, **not** the server token. Revoke it in Settings.

Headless agents can provide both `CHITO_URL` and `CHITO_API_KEY` as environment variables instead. If either is present, the keyring is not consulted. Never put the secret into command arguments, prompts or the repository. HTTPS is required except on loopback. Redirects are rejected.

### Share URLs (read-only)

You can also point `chito` at a share link (`https://papers.example.org/share/<token>`) without an API key. Read-only commands (`list`, `search`, `show`, `text`, `grep`, `link`, `tags`, `download`, `export`) work; write commands and `whoami` are rejected:

```sh
chito --share https://papers.example.org/share/<token> list --limit 10
chito login https://papers.example.org/share/<token>
CHITO_URL=https://papers.example.org/share/<token> chito search 'HCI'
```

## Commands

```sh
chito add paper.pdf another.pdf
chito create --json-file reference.json
chito attach 42 original.pdf
chito list --unprocessed --limit 10 --offset 0 --fields id,title,filename,extraction
chito search 'tag:HCI year:2020..2025 -has:doi'
chito search '"visual latency" OR 遅延' --fields id,title,brief,matchPage
chito show 42
chito text 42 --pages 1-3
chito grep 42 'latency'
chito link 42 --page 3
chito tags
chito update 42 --json-file patch.json --revision 1
chito download 42 -o original-copy.pdf
chito export -o selected.zip --ids 42,43
chito export -o library.zip
```

By default results are JSON; multi-file add emits one JSON record per line. Text and links use plain stdout. Downloads and exports stream to new files only. Errors go to stderr and exit nonzero. Multi-file uploads stop on the first error; retrying identical PDFs returns existing records. Paths with spaces must be quoted. Bare file globs require expansion by a shell.

For create/update, use `--json-file -` to read a JSON object from standard input. For example:

```json
{"brief":"一言要約","summary":"## 結果\n\n結果の根拠 [p.3]","tags":["HCI"],"processed":true}
```

Updates replace only supplied fields; arrays are replaced in full. Use the revision from `show`. On HTTP 412 reread the paper and reconcile instead of overwriting concurrent edits. Page numbers are physical PDF pages, starting at 1. Wait for extraction status `ready` before reading text. For scans or extraction failures use the original.

## Pi

Copy `skills/chito` to `~/.pi/agent/skills/chito` or the appropriate project skills directory. Start a session with the executable on PATH and credentials configured. The skill describes how to review unprocessed papers, cite pages, preserve manual notes and reuse existing tags. No model or background scheduler is bundled.

License: MIT.
