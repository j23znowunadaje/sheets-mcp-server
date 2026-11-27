# TODO

Open points and remarks on the Google Sheets fork. See [DESIGN.md](DESIGN.md) for the architecture.

## Naming
- [ ] Tools are still named `excel_*` and their descriptions say "Excel". Kept for upstream compatibility; rename (or add `sheets_*` aliases) if the fork diverges.
- [ ] Config folder is still `excel-mcp-server` (token and `client_secret.json`). Odd for the fork; changing it needs a migration so existing tokens keep working.
- [ ] `package.json` is still `@negokaz/excel-mcp-server`. Rename before any NPM publish.

## Tests
- [ ] The Google API calls in `internal/excel/excel_gsheets.go` are untested; only the pure helpers (URL, A1 ranges, style mapping, write buffering) have unit tests. Add a fake `sheets.Service` (httptest) or a live test against a throwaway sheet.
- [ ] `internal/tools` has no tests (also true upstream).

## Google Sheets limits
- [ ] `excel_screen_capture` is not supported (returns a clear error).
- [ ] Pivot tables are not listed; font vertical alignment (super/subscript) is ignored.
- [ ] Phase 2 from DESIGN.md: SharePoint / OneDrive for Business URLs through Microsoft Graph.

## Release
- [ ] CI does not build or publish the fork yet: `.github/workflows/publish.yml` is still upstream's (NPM token, upstream package). Decide the distribution (GitHub release binaries, Docker image, NPM, `.mcpb`).
- [ ] OAuth consent screen is in Testing, so the token expires every 7 days. Publish the app (or verify it) before sharing builds.
- [ ] Release builds bake in the OAuth client via goreleaser env vars `GOOGLE_OAUTH_CLIENT_ID` / `GOOGLE_OAUTH_CLIENT_SECRET`; set them in CI secrets.

## Housekeeping
- [ ] `gofmt -l .` flags `internal/server/server.go` and `internal/tools/config.go` (upstream files, probably line endings).
- [ ] README install section was not tested from a fresh clone.
- [ ] Avast CyberCapture holds every new unsigned Windows build; code signing would avoid it (see the laptop notes).
