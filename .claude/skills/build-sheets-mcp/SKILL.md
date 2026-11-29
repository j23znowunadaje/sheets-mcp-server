---
name: build-sheets-mcp
description: Build, test and release sheets-mcp-server (Go fork of negokaz/excel-mcp-server with a Google Sheets backend). Use when asked to build, rebuild, test, run, register or release this MCP server, or when a change to internal/excel or internal/tools needs checking.
---

# Build and test sheets-mcp-server

Read `DESIGN.md` first if the change touches a backend. Go is **not** installed on the laptop: every Go
command runs in the official Docker image. Run commands from the repo root
(`C:\Users\jaros\IdeaProjects\sheets-mcp-server`), PowerShell.

Common Docker prefix (module and build caches live in named volumes, so rebuilds are fast):

```
docker run --rm -v "${PWD}:/src" -v gomodcache:/go/pkg/mod -v gobuildcache:/root/.cache/go-build -w /src golang:1.26 <command>
```

## 1. Check and unit-test

```
<prefix> sh -c "go vet ./... && go test ./internal/..."
```

Unit tests (`internal/excel/excel_gsheets_test.go`) cover URL detection, A1/grid conversion, style
mapping and write buffering. They need no network.

## 2. Build the Windows binary

```
<prefix> sh -c "GOOS=windows GOARCH=amd64 go build -ldflags '-s -w' -o dist-local/sheets-mcp-server.exe ./cmd/excel-mcp-server"
```

## 2b. Docker image (what Claude Code and Claude Desktop currently run)

```
$v = git describe --always --dirty
docker build -f Dockerfile.local --build-arg VERSION=$v -t sheets-mcp-server -t sheets-mcp-server:$v .
```

The version (git hash, `-dirty` if uncommitted) is in the image tag/label (`docker image inspect sheets-mcp-server --format "{{.Config.Labels}}"`); commit before building so the hash is clean.

Registered as `sheets`: `docker run -i --rm -v <APPDATA>\excel-mcp-server:/config/excel-mcp-server sheets-mcp-server`.
Rebuild the image after code changes; restart Claude Desktop from the tray to pick it up.
Docker mode sees Google Sheets only (no local files mounted) and cannot do the browser sign-in;
sign in once with a Windows build or `go run` on the host when the token is missing or expired.

**Avast:** every rebuild is a new unknown file. Even with the folder exception, CyberCapture may hold it
("Permission denied" / `uv_spawn` error) until its cloud check finishes or the user allows it.
Do not wait in a loop: test in Docker (step 3) and tell the user to release the file in Avast.

## 3. Live test without touching Windows (Docker, Linux)

Mounts the saved Google token, so no browser sign-in is needed:

```
docker run -i --rm -v "${PWD}:/src" -v gomodcache:/go/pkg/mod -v gobuildcache:/root/.cache/go-build `
  -v "$env:APPDATA\excel-mcp-server:/root/.config/excel-mcp-server" -w /src golang:1.26 go run ./cmd/excel-mcp-server
```

Feed it JSON-RPC lines on stdin: `initialize`, `notifications/initialized`, then `tools/call`.
Wait for one call to finish before sending the next (the server handles requests concurrently).
Build request lines with a heredoc file, not nested shell quoting; quoting mistakes show up as
`Parse error` from the server, not as a server bug.

Test spreadsheet: any Google Sheet the signed-in account can edit; pass its full URL as `fileAbsolutePath`.
Check in the browser that changes appear live.

## 4. Google OAuth setup (already done, for reference)

* Cloud project `gsheets-mcp-516007`, consent screen External in **Testing**: only listed test users
  can sign in, and their sign-in expires every 7 days.
* Desktop OAuth client JSON: `%APPDATA%\excel-mcp-server\client_secret.json`. Token: `google-token.json` there.
* Never commit either file or paste their contents into chat.

## 5. Release (not set up in CI yet)

`.goreleaser.yaml` builds linux/windows/darwin and bakes the OAuth client in from env vars:

```
docker run --rm -v "${PWD}:/src" -w /src -e GOOGLE_OAUTH_CLIENT_ID -e GOOGLE_OAUTH_CLIENT_SECRET goreleaser/goreleaser release --snapshot --clean
```

Then: npm package (`launcher.js` picks the binary per OS/arch, as upstream does) and a `.mcpb` bundle.
Open items before public release: code signing, Google app verification, release workflow in GitHub Actions.
