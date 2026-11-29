# Sheets MCP Server

A Model Context Protocol (MCP) server that reads and writes spreadsheets: **Google Sheets**, local Excel files, and (Windows) workbooks open in Excel.

Fork of [negokaz/excel-mcp-server](https://github.com/negokaz/excel-mcp-server) (MIT) that adds a Google Sheets backend. The tools are upstream's, so their names still start with `excel_`. See [DESIGN.md](DESIGN.md) for the architecture.

## Features

- Read/Write text values and formulas
- Format cells, create tables, copy and create sheets
- **Google Sheets:** edits appear live for everyone who has the sheet open
- **Windows only:** live editing of a workbook open in Excel, and screen capture of a sheet

The location you pass as `fileAbsolutePath` picks the backend: a `https://docs.google.com/spreadsheets/...` URL uses Google Sheets, a file open in Excel uses Excel (Windows), any other path edits the file on disk.

Google Sheets limits: `excel_screen_capture` is not supported, pivot tables are not listed, and font vertical alignment (superscript/subscript) is ignored.

## Supported file formats (local files)

xlsx, xlsm, xltx, xltm

## Installation

The fork is not published to NPM (`@negokaz/excel-mcp-server` is the upstream package and has no Google Sheets support), so build it from source.

### Option A: Docker (recommended)

```bash
git clone https://github.com/j23znowunadaje/sheets-mcp-server.git
cd sheets-mcp-server
docker build -f Dockerfile.local --build-arg VERSION=$(git describe --always --dirty) -t sheets-mcp-server .
```

Add to your MCP servers configuration (adjust the config folder for your OS):

```json
{
    "mcpServers": {
        "sheets": {
            "command": "docker",
            "args": ["run", "-i", "--rm",
                "-v", "C:\\Users\\<you>\\AppData\\Roaming\\excel-mcp-server:/config/excel-mcp-server",
                "sheets-mcp-server"],
            "env": {}
        }
    }
}
```

The container only sees Google Sheets (no local files are mounted) and cannot open a browser, so sign in once on the host first (see [Google sign-in](#google-sign-in)).

### Option B: native binary (local files, Excel live editing, Google sign-in)

Requires Go 1.24+.

```bash
go build -o sheets-mcp-server ./cmd/excel-mcp-server
```

```json
{
    "mcpServers": {
        "sheets": {
            "command": "/absolute/path/to/sheets-mcp-server",
            "env": { "EXCEL_MCP_PAGING_CELLS_LIMIT": "4000" }
        }
    }
}
```

<h2 id="google-sign-in">Google sign-in</h2>

1. Create a Google Cloud project, enable the **Google Sheets API**, and create an OAuth client of type **Desktop app**.
2. Save its JSON as `client_secret.json` in the config folder (`%APPDATA%\excel-mcp-server` on Windows, `~/.config/excel-mcp-server` on Linux, `~/Library/Application Support/excel-mcp-server` on macOS). Alternatively set `GOOGLE_OAUTH_CLIENT_ID` and `GOOGLE_OAUTH_CLIENT_SECRET`.
3. The first call on a Google Sheet opens a browser for sign-in (scope: `spreadsheets` only). The token is saved as `google-token.json` in the same folder. Never commit either file.

While the OAuth consent screen is in *Testing*, Google expires the token every 7 days.

<h2 id="tools">Tools</h2>

### `excel_describe_sheets`

List all sheet information of the specified spreadsheet.

**Arguments:**
- `fileAbsolutePath`
    - Absolute path to the spreadsheet file, or the full URL of a Google Sheet

### `excel_read_sheet`

Read values from sheet with pagination.

**Arguments:**
- `fileAbsolutePath`
    - Absolute path to the spreadsheet file, or the full URL of a Google Sheet
- `sheetName`
    - Sheet name in the spreadsheet
- `range`
    - Range of cells to read in the sheet (e.g., "A1:C10"). [default: first paging range]
- `showFormula`
    - Show formula instead of value [default: false]
- `showStyle`
    - Show style information for cells [default: false]

### `excel_screen_capture`

**[Windows only, not Google Sheets]** Take a screenshot of the sheet with pagination.

**Arguments:**
- `fileAbsolutePath`
    - Absolute path to the spreadsheet file, or the full URL of a Google Sheet
- `sheetName`
    - Sheet name in the spreadsheet
- `range`
    - Range of cells to read in the sheet (e.g., "A1:C10"). [default: first paging range]

### `excel_write_to_sheet`

Write values to the sheet.

**Arguments:**
- `fileAbsolutePath`
    - Absolute path to the spreadsheet file, or the full URL of a Google Sheet
- `sheetName`
    - Sheet name in the spreadsheet
- `newSheet`
    - Create a new sheet if true, otherwise write to the existing sheet
- `range`
    - Range of cells to read in the sheet (e.g., "A1:C10").
- `values`
    - Values to write to the sheet. If the value is a formula, it should start with "="

### `excel_create_table`

Create a table in the sheet

**Arguments:**
- `fileAbsolutePath`
    - Absolute path to the spreadsheet file, or the full URL of a Google Sheet
- `sheetName`
    - Sheet name where the table is created
- `range`
    - Range to be a table (e.g., "A1:C10")
- `tableName`
    - Table name to be created

### `excel_copy_sheet`

Copy an existing sheet to a new sheet

**Arguments:**
- `fileAbsolutePath`
    - Absolute path to the spreadsheet file, or the full URL of a Google Sheet
- `srcSheetName`
    - Source sheet name in the spreadsheet
- `dstSheetName`
    - Sheet name to be copied

### `excel_format_range`

Format cells in the sheet with style information

**Arguments:**
- `fileAbsolutePath`
    - Absolute path to the spreadsheet file, or the full URL of a Google Sheet
- `sheetName`
    - Sheet name in the spreadsheet
- `range`
    - Range of cells in the sheet (e.g., "A1:C3")
- `styles`
    - 2D array of style objects for each cell. If a cell does not change style, use null. The number of items of the array must match the range size.
    - Style object properties:
        - `border`: Array of border styles (type, color, style)
        - `font`: Font styling (bold, italic, underline, size, strike, color, vertAlign)
        - `fill`: Fill/background styling (type, pattern, color, shading)
        - `numFmt`: Custom number format string
        - `decimalPlaces`: Number of decimal places (0-30)

<h2 id="configuration">Configuration</h2>

You can change the MCP Server behaviors by the following environment variables:

### `EXCEL_MCP_PAGING_CELLS_LIMIT`

The maximum number of cells to read in a single paging operation.  
[default: 4000]

## License

Copyright (c) 2025 Kazuki Negoro (upstream excel-mcp-server)

sheets-mcp-server is released under the [MIT License](LICENSE)