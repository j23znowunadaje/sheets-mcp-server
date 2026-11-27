# sheets-mcp-server: design

One MCP server that edits spreadsheets **wherever they live** through one set of tools:
a local `.xlsx`, a workbook open in desktop Excel, or a Google Sheet. It runs locally (stdio),
so a user's data goes straight from their machine to Google; no server of ours is involved.

Fork of [negokaz/excel-mcp-server](https://github.com/negokaz/excel-mcp-server) (MIT). The fork adds the
Google Sheets backend; the tools and the `Excel` / `Worksheet` interface are upstream's.

> Diagrams are Mermaid: they render on GitHub and in the IntelliJ Markdown preview.

## 1. Big picture

```mermaid
flowchart LR
    C[Claude Desktop / Claude Code] -- "stdio (MCP JSON-RPC)" --> T[MCP tools<br/>excel_read_sheet, excel_write_to_sheet,<br/>excel_format_range, excel_create_table,<br/>excel_copy_sheet, excel_describe_sheets,<br/>excel_screen_capture]
    T --> R{"excel.OpenFile(location)"}
    R -- "docs.google.com/spreadsheets/..." --> G[GoogleSheetsExcel]
    R -- "file open in Excel (Windows)" --> O[OleExcel]
    R -- "other file path" --> X[ExcelizeExcel]
    G -- "HTTPS, Sheets API v4" --> GS[(Google Sheets<br/>live for all viewers)]
    O -- "COM" --> EX[(Running Excel<br/>live; co-authors via AutoSave)]
    X -- "read/write file" --> F[(.xlsx on disk)]
    R -. "phase 2: SharePoint / OneDrive for Business URL" .-> M[GraphExcel - planned]
    M -.-> EO[(Excel Online)]
```

The **location string decides the backend**. Tools never know which backend runs; they only call the interface.

## 2. The common interface

```mermaid
classDiagram
    class Excel {
        <<interface>>
        GetBackendName() string
        GetSheets() []Worksheet
        FindSheet(name) Worksheet
        CreateNewSheet(name)
        CopySheet(src, dst)
        Save()
    }
    class Worksheet {
        <<interface>>
        Name() string
        GetValue(cell) string
        GetFormula(cell) string
        SetValue(cell, value)
        SetFormula(cell, formula)
        GetCellStyle(cell) CellStyle
        SetCellStyle(cell, style)
        GetDimention() string
        GetPagingStrategy(pageSize)
        GetTables() / AddTable(range, name)
        GetPivotTables()
        CapturePicture(range)
        Release()
    }
    Excel <|.. ExcelizeExcel : local file
    Excel <|.. OleExcel : desktop Excel, Windows
    Excel <|.. GoogleSheetsExcel : Google Sheets (fork)
    Worksheet <|.. ExcelizeWorksheet
    Worksheet <|.. OleWorksheet
    Worksheet <|.. GoogleWorksheet
    Excel --> Worksheet : returns
```

The interface works **cell by cell**. That is fine for a file, but over the network it would mean one
HTTP call per cell. So the Google backend **buffers**:

* reads: the first `GetValue` / `GetFormula` loads the whole tab once (formatted values + formulas),
  the first `GetCellStyle` loads all cell formats once;
* writes: `SetValue` / `SetFormula` / `SetCellStyle` only fill in-memory maps;
* `Save()` sends everything, then drops the cache so the next read shows what Google calculated.

## 3. A write, step by step (Google backend)

```mermaid
sequenceDiagram
    participant C as Claude
    participant T as excel_write_to_sheet
    participant G as GoogleSheetsExcel / GoogleWorksheet
    participant API as Sheets API
    C->>T: write A1:C2 values (some start with "=")
    T->>G: OpenFile(url) / FindSheet("Data")
    G->>API: spreadsheets.get (tab titles)
    loop every cell
        T->>G: SetValue / SetFormula (buffered)
    end
    T->>G: Save()
    G->>API: values.batchUpdate RAW (plain values, text stays text)
    G->>API: values.batchUpdate USER_ENTERED (formulas, Google evaluates)
    G->>API: batchUpdate repeatCell (pending formats, if any)
    T->>G: GetFormula(...) for the result table
    G->>API: values.get FORMATTED_VALUE + FORMULA (reload)
    T-->>C: HTML table of what is now in the sheet
    Note over API: everyone with the sheet open sees the change within seconds
```

Why two value requests: `RAW` keeps `007` or `1/2` as text (same as the xlsx backend), while formulas
need `USER_ENTERED` so Google parses and calculates them.

## 4. Google sign-in (first use only)

```mermaid
sequenceDiagram
    participant S as sheets-mcp-server
    participant B as User's browser
    participant A as accounts.google.com
    S->>S: no google-token.json yet
    S->>S: listen on 127.0.0.1:random port, make PKCE verifier + state
    S->>B: open consent URL (rundll32 / open / xdg-open)
    B->>A: user signs in, allows Sheets access
    A->>B: redirect to http://127.0.0.1:port/?code&state
    B->>S: GET /?code=...&state=...
    S->>A: exchange code + PKCE verifier
    A-->>S: access + refresh token
    S->>S: save google-token.json (0600); refreshed tokens are saved too
```

* Scope: `https://www.googleapis.com/auth/spreadsheets` only (sensitive, not restricted; no Drive listing).
* Times out after 3 minutes and returns the URL so the user can open it by hand.
* An expired or revoked refresh token (`invalid_grant`) deletes the token file; the next call signs in again.
* OAuth client, first match wins: env `GOOGLE_OAUTH_CLIENT_ID` + `GOOGLE_OAUTH_CLIENT_SECRET`,
  then `client_secret.json` in the config dir, then the client baked into release builds (`-ldflags -X`).

Files (config dir = `%APPDATA%\excel-mcp-server`, `~/Library/Application Support/excel-mcp-server`,
`~/.config/excel-mcp-server`): `client_secret.json` (optional), `google-token.json`.

## 5. Style mapping (CellStyle to Google)

| CellStyle | Google `userEnteredFormat` | Notes |
|---|---|---|
| font bold / italic / strike / size / color | `textFormat.*` | |
| font underline | `textFormat.underline` | any underline type becomes the single Sheets underline |
| font vertAlign | none | Sheets has no superscript, ignored |
| fill (pattern or gradient) | `backgroundColorStyle` | first colour as solid background; pattern `none` clears it |
| border left/right/top/bottom | `borders.*` | dash variants become DASHED; diagonals ignored |
| numFmt | `numberFormat {type: NUMBER, pattern}` | |
| decimalPlaces | `numberFormat` pattern `0.00…` | only when no numFmt is given |

Each format is sent as `repeatCell` with a **field mask of only the properties given**, so formatting not
mentioned in the call stays as it was.

## 6. Support matrix

| Tool | xlsx file | desktop Excel (Win) | Google Sheets |
|---|---|---|---|
| describe / read / write / copy sheet | ✅ | ✅ | ✅ |
| format_range | ✅ | ✅ | ✅ (mapping above) |
| create_table | ✅ | ✅ | ✅ (Sheets tables) |
| pivot tables (read) | ✅ | ✅ | empty list |
| screen_capture | ❌ | ✅ | ❌ |
| create a new file | ❌ | ❌ | ❌ (create the sheet in Drive first) |

## 7. Next

* **Phase 2: `GraphExcel`** for Excel Online files on SharePoint / OneDrive for Business through
  Microsoft Graph (`/workbook/worksheets/{name}/range(address=...)`), same buffering idea as Google.
  Graph's workbook API does not support personal OneDrive; personal users get live editing through
  desktop Excel + AutoSave (OLE backend). Needs an Entra app registration in a business tenant.
* Release: goreleaser binaries for all platforms, npm package for `npx`, `.mcpb` for Claude Desktop.
* Before >100 Google users: Google app verification; code signing for Windows/macOS binaries.
