package excel

import (
	"strings"
	"testing"
)

func TestIsGoogleSheetsURL(t *testing.T) {
	for url, want := range map[string]bool{
		"https://docs.google.com/spreadsheets/d/1AbC_d-9/edit#gid=0": true,
		"https://docs.google.com/document/d/1AbC/edit":               false,
		`C:\data\book.xlsx`:                                          false,
	} {
		if got := IsGoogleSheetsURL(url); got != want {
			t.Errorf("IsGoogleSheetsURL(%q) = %v, want %v", url, got, want)
		}
	}
}

func TestQuoteSheetName(t *testing.T) {
	if got := quoteSheetName("Bob's data"); got != "'Bob''s data'" {
		t.Errorf("got %s", got)
	}
}

func TestGridDimensionAndCellText(t *testing.T) {
	grid := [][]any{{"Item", "Qty"}, {"apple", 3, "=B2*2"}}
	if got := gridDimension(grid); got != "A1:C2" {
		t.Errorf("gridDimension = %s", got)
	}
	if got := gridDimension(nil); got != "A1:A1" {
		t.Errorf("empty gridDimension = %s", got)
	}
	for cell, want := range map[string]string{"B2": "3", "C2": "=B2*2", "C1": "", "Z99": ""} {
		if got, err := cellText(grid, cell); err != nil || got != want {
			t.Errorf("cellText(%s) = %q, %v; want %q", cell, got, err, want)
		}
	}
}

func TestStyleRoundTrip(t *testing.T) {
	in := &CellStyle{
		Font:   &FontStyle{Bold: ptr(true), Size: ptr(14), Color: ptr("#FF0000")},
		Fill:   &FillStyle{Type: FillTypePattern, Pattern: FillPatternSolid, Color: []string{"#FFFF00"}},
		Border: []Border{{Type: BorderTypeBottom, Style: BorderStyleDouble, Color: "#0000FF"}},
		NumFmt: ptr("#,##0.00"),
	}
	format, fields := toGoogleFormat(in)
	want := "userEnteredFormat.textFormat.bold,userEnteredFormat.textFormat.fontSize,userEnteredFormat.textFormat.foregroundColorStyle," +
		"userEnteredFormat.backgroundColorStyle,userEnteredFormat.borders.bottom,userEnteredFormat.numberFormat"
	if got := strings.Join(fields, ","); got != want {
		t.Errorf("fields = %s", got)
	}
	out := fromGoogleFormat(format)
	if !*out.Font.Bold || *out.Font.Size != 14 || *out.Font.Color != "#FF0000" {
		t.Errorf("font = %+v", out.Font)
	}
	if out.Fill.Color[0] != "#FFFF00" || out.Border[0].Style != BorderStyleDouble || out.Border[0].Color != "#0000FF" || *out.NumFmt != "#,##0.00" {
		t.Errorf("style = %+v", out)
	}
}

func TestDecimalPlacesAndClearFill(t *testing.T) {
	f, fields := toGoogleFormat(&CellStyle{DecimalPlaces: ptr(2), Fill: &FillStyle{Pattern: FillPatternNone}})
	if f.NumberFormat.Pattern != "0.00" || f.BackgroundColorStyle != nil || len(fields) != 2 {
		t.Errorf("format = %+v, fields = %v", f, fields)
	}
}

func TestGridRange(t *testing.T) {
	g, err := gridRange(7, "B2:D5")
	if err != nil || g.StartRowIndex != 1 || g.EndRowIndex != 5 || g.StartColumnIndex != 1 || g.EndColumnIndex != 4 {
		t.Fatalf("gridRange = %+v, %v", g, err)
	}
	if got := a1Range(g); got != "B2:D5" {
		t.Errorf("a1Range = %s", got)
	}
}

func TestBufferedWritesReadBack(t *testing.T) {
	w := (&GoogleSheetsExcel{worksheets: map[string]*GoogleWorksheet{}}).worksheet("Data")
	w.SetValue("A1", "x")
	w.SetFormula("A1", "B1*2") // formula replaces the pending value
	if f, _ := w.GetFormula("A1"); f != "=B1*2" {
		t.Errorf("GetFormula = %s", f)
	}
	if _, ok := w.pendingValues["A1"]; ok {
		t.Error("pending value should be dropped when a formula is set")
	}
}
