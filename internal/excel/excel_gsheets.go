package excel

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/xuri/excelize/v2"
	"google.golang.org/api/option"
	"google.golang.org/api/sheets/v4"
)

var googleSheetsURL = regexp.MustCompile(`^https://docs\.google\.com/spreadsheets/d/([A-Za-z0-9_-]+)`)

// IsGoogleSheetsURL reports whether location is a Google Sheets URL instead of a file path.
func IsGoogleSheetsURL(location string) bool {
	return googleSheetsURL.MatchString(location)
}

// GoogleSheetsExcel edits a Google Sheets spreadsheet through the Sheets API.
// Cell writes are buffered and sent in one request on Save, so everyone who has
// the spreadsheet open sees them at once.
type GoogleSheetsExcel struct {
	svc        *sheets.Service
	id         string
	worksheets map[string]*GoogleWorksheet
}

func NewGoogleSheetsExcel(url string) (*GoogleSheetsExcel, error) {
	m := googleSheetsURL.FindStringSubmatch(url)
	if m == nil {
		return nil, fmt.Errorf("not a Google Sheets URL: %s", url)
	}
	ctx := context.Background()
	client, err := googleHTTPClient(ctx)
	if err != nil {
		return nil, err
	}
	svc, err := sheets.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return nil, err
	}
	return &GoogleSheetsExcel{svc: svc, id: m[1], worksheets: map[string]*GoogleWorksheet{}}, nil
}

func (g *GoogleSheetsExcel) GetBackendName() string {
	return "google-sheets"
}

func (g *GoogleSheetsExcel) sheetProps() ([]*sheets.SheetProperties, error) {
	ss, err := g.svc.Spreadsheets.Get(g.id).Fields("sheets.properties(sheetId,title,index)").Do()
	if err != nil {
		return nil, err
	}
	props := make([]*sheets.SheetProperties, len(ss.Sheets))
	for i, s := range ss.Sheets {
		props[i] = s.Properties
	}
	return props, nil
}

func (g *GoogleSheetsExcel) worksheet(name string) *GoogleWorksheet {
	if w, ok := g.worksheets[name]; ok {
		return w
	}
	w := &GoogleWorksheet{book: g, name: name, pendingValues: map[string]any{}, pendingFormulas: map[string]string{}, pendingStyles: map[string]*CellStyle{}}
	g.worksheets[name] = w
	return w
}

func (g *GoogleSheetsExcel) GetSheets() ([]Worksheet, error) {
	props, err := g.sheetProps()
	if err != nil {
		return nil, err
	}
	result := make([]Worksheet, len(props))
	for i, p := range props {
		result[i] = g.worksheet(p.Title)
	}
	return result, nil
}

func (g *GoogleSheetsExcel) FindSheet(sheetName string) (Worksheet, error) {
	props, err := g.sheetProps()
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(props, func(p *sheets.SheetProperties) bool { return p.Title == sheetName }) {
		return nil, fmt.Errorf("sheet not found: %s", sheetName)
	}
	return g.worksheet(sheetName), nil
}

func (g *GoogleSheetsExcel) CreateNewSheet(sheetName string) error {
	return g.batchUpdate(&sheets.Request{AddSheet: &sheets.AddSheetRequest{
		Properties: &sheets.SheetProperties{Title: sheetName},
	}})
}

func (g *GoogleSheetsExcel) CopySheet(srcSheetName, destSheetName string) error {
	props, err := g.sheetProps()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(props, func(p *sheets.SheetProperties) bool { return p.Title == srcSheetName })
	if i < 0 {
		return fmt.Errorf("source sheet not found: %s", srcSheetName)
	}
	return g.batchUpdate(&sheets.Request{DuplicateSheet: &sheets.DuplicateSheetRequest{
		SourceSheetId:    props[i].SheetId,
		NewSheetName:     destSheetName,
		InsertSheetIndex: props[i].Index + 1,
	}})
}

func (g *GoogleSheetsExcel) sheetID(name string) (int64, error) {
	props, err := g.sheetProps()
	if err != nil {
		return 0, err
	}
	for _, p := range props {
		if p.Title == name {
			return p.SheetId, nil
		}
	}
	return 0, fmt.Errorf("sheet not found: %s", name)
}

func (g *GoogleSheetsExcel) batchUpdate(requests ...*sheets.Request) error {
	_, err := g.svc.Spreadsheets.BatchUpdate(g.id, &sheets.BatchUpdateSpreadsheetRequest{Requests: requests}).Do()
	return err
}

// Save sends all buffered cell writes: plain values as RAW (text stays text, like excelize),
// formulas as USER_ENTERED so Google evaluates them, then formats in one batchUpdate.
func (g *GoogleSheetsExcel) Save() error {
	if err := g.saveValues(); err != nil {
		return err
	}
	if err := g.saveStyles(); err != nil {
		return err
	}
	for _, w := range g.worksheets {
		w.loaded, w.stylesLoaded = false, false // re-read so callers see what Google computed
	}
	return nil
}

func (g *GoogleSheetsExcel) saveStyles() error {
	var requests []*sheets.Request
	for _, w := range g.worksheets {
		if len(w.pendingStyles) == 0 {
			continue
		}
		id, err := g.sheetID(w.name)
		if err != nil {
			return err
		}
		for cell, style := range w.pendingStyles {
			format, fields := toGoogleFormat(style)
			if len(fields) == 0 {
				continue
			}
			gr, err := gridRange(id, cell)
			if err != nil {
				return err
			}
			requests = append(requests, &sheets.Request{RepeatCell: &sheets.RepeatCellRequest{
				Range: gr, Cell: &sheets.CellData{UserEnteredFormat: format}, Fields: strings.Join(fields, ","),
			}})
		}
		clear(w.pendingStyles)
	}
	if len(requests) == 0 {
		return nil
	}
	return g.batchUpdate(requests...)
}

func (g *GoogleSheetsExcel) saveValues() error {
	var raw, entered []*sheets.ValueRange
	for _, w := range g.worksheets {
		for cell, v := range w.pendingValues {
			if v == nil {
				v = "" // null would mean "leave unchanged" in the Sheets API
			}
			raw = append(raw, &sheets.ValueRange{Range: quoteSheetName(w.name) + "!" + cell, Values: [][]any{{v}}})
		}
		for cell, f := range w.pendingFormulas {
			entered = append(entered, &sheets.ValueRange{Range: quoteSheetName(w.name) + "!" + cell, Values: [][]any{{f}}})
		}
	}
	for option, data := range map[string][]*sheets.ValueRange{"RAW": raw, "USER_ENTERED": entered} {
		if len(data) == 0 {
			continue
		}
		req := &sheets.BatchUpdateValuesRequest{ValueInputOption: option, Data: data}
		if _, err := g.svc.Spreadsheets.Values.BatchUpdate(g.id, req).Do(); err != nil {
			return err
		}
	}
	for _, w := range g.worksheets {
		clear(w.pendingValues)
		clear(w.pendingFormulas)
	}
	return nil
}

func quoteSheetName(name string) string {
	return "'" + strings.ReplaceAll(name, "'", "''") + "'"
}

type GoogleWorksheet struct {
	book            *GoogleSheetsExcel
	name            string
	loaded          bool
	values          [][]any // formatted values, starting at A1
	formulas        [][]any // formulas (or values for non-formula cells), starting at A1
	pendingValues   map[string]any
	pendingFormulas map[string]string
	pendingStyles   map[string]*CellStyle
	stylesLoaded    bool
	styleData       *sheets.GridData // userEnteredFormat of the whole sheet
}

func (w *GoogleWorksheet) load() error {
	if w.loaded {
		return nil
	}
	get := func(render string) ([][]any, error) {
		vr, err := w.book.svc.Spreadsheets.Values.Get(w.book.id, quoteSheetName(w.name)).ValueRenderOption(render).Do()
		if err != nil {
			return nil, err
		}
		return vr.Values, nil
	}
	var err error
	if w.values, err = get("FORMATTED_VALUE"); err != nil {
		return err
	}
	if w.formulas, err = get("FORMULA"); err != nil {
		return err
	}
	w.loaded = true
	return nil
}

func cellText(grid [][]any, cell string) (string, error) {
	col, row, err := excelize.CellNameToCoordinates(cell)
	if err != nil {
		return "", err
	}
	if row > len(grid) || col > len(grid[row-1]) {
		return "", nil
	}
	return fmt.Sprint(grid[row-1][col-1]), nil
}

func (w *GoogleWorksheet) Release() {}

func (w *GoogleWorksheet) Name() (string, error) {
	return w.name, nil
}

func (w *GoogleWorksheet) GetTables() ([]Table, error) {
	ss, err := w.book.svc.Spreadsheets.Get(w.book.id).Fields("sheets(properties.title,tables(name,range))").Do()
	if err != nil {
		return nil, err
	}
	tables := []Table{}
	for _, s := range ss.Sheets {
		if s.Properties.Title != w.name {
			continue
		}
		for _, t := range s.Tables {
			tables = append(tables, Table{Name: t.Name, Range: a1Range(t.Range)})
		}
	}
	return tables, nil
}

func (w *GoogleWorksheet) GetPivotTables() ([]PivotTable, error) {
	return []PivotTable{}, nil
}

func (w *GoogleWorksheet) SetValue(cell string, value any) error {
	delete(w.pendingFormulas, cell)
	w.pendingValues[cell] = value
	return nil
}

func (w *GoogleWorksheet) SetFormula(cell string, formula string) error {
	if !strings.HasPrefix(formula, "=") {
		formula = "=" + formula
	}
	delete(w.pendingValues, cell)
	w.pendingFormulas[cell] = formula
	return nil
}

func (w *GoogleWorksheet) GetValue(cell string) (string, error) {
	if v, ok := w.pendingValues[cell]; ok {
		return fmt.Sprint(v), nil
	}
	if err := w.load(); err != nil {
		return "", err
	}
	return cellText(w.values, cell)
}

func (w *GoogleWorksheet) GetFormula(cell string) (string, error) {
	if f, ok := w.pendingFormulas[cell]; ok {
		return f, nil
	}
	if v, ok := w.pendingValues[cell]; ok {
		return fmt.Sprint(v), nil
	}
	if err := w.load(); err != nil {
		return "", err
	}
	return cellText(w.formulas, cell)
}

func (w *GoogleWorksheet) GetDimention() (string, error) {
	if err := w.load(); err != nil {
		return "", err
	}
	return gridDimension(w.formulas), nil
}

// gridDimension returns the used range of a grid that starts at A1.
func gridDimension(grid [][]any) string {
	cols := 1
	for _, row := range grid {
		cols = max(cols, len(row))
	}
	end, _ := excelize.CoordinatesToCellName(cols, max(1, len(grid)))
	return "A1:" + end
}

func (w *GoogleWorksheet) GetPagingStrategy(pageSize int) (PagingStrategy, error) {
	return NewExcelizeFixedSizePagingStrategy(pageSize, w)
}

func (w *GoogleWorksheet) CapturePicture(captureRange string) (string, error) {
	return "", fmt.Errorf("CapturePicture is not supported for Google Sheets")
}

func (w *GoogleWorksheet) AddTable(tableRange, tableName string) error {
	id, err := w.book.sheetID(w.name)
	if err != nil {
		return err
	}
	gr, err := gridRange(id, tableRange)
	if err != nil {
		return err
	}
	return w.book.batchUpdate(&sheets.Request{AddTable: &sheets.AddTableRequest{Table: &sheets.Table{Name: tableName, Range: gr}}})
}

func (w *GoogleWorksheet) GetCellStyle(cell string) (*CellStyle, error) {
	if s, ok := w.pendingStyles[cell]; ok {
		return s, nil
	}
	if !w.stylesLoaded {
		ss, err := w.book.svc.Spreadsheets.Get(w.book.id).Ranges(quoteSheetName(w.name)).IncludeGridData(true).
			Fields("sheets(data(startRow,startColumn,rowData(values(userEnteredFormat))))").Do()
		if err != nil {
			return nil, err
		}
		w.styleData = nil
		if len(ss.Sheets) > 0 && len(ss.Sheets[0].Data) > 0 {
			w.styleData = ss.Sheets[0].Data[0]
		}
		w.stylesLoaded = true
	}
	col, row, err := excelize.CellNameToCoordinates(cell)
	if err != nil {
		return nil, err
	}
	d := w.styleData
	if d == nil {
		return nil, nil
	}
	r, c := row-1-int(d.StartRow), col-1-int(d.StartColumn)
	if r < 0 || r >= len(d.RowData) || c < 0 || c >= len(d.RowData[r].Values) {
		return nil, nil
	}
	return fromGoogleFormat(d.RowData[r].Values[c].UserEnteredFormat), nil
}

func (w *GoogleWorksheet) SetCellStyle(cell string, style *CellStyle) error {
	w.pendingStyles[cell] = style
	return nil
}
