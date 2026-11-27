package excel

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
	"google.golang.org/api/sheets/v4"
)

// toGoogleFormat converts a CellStyle into a Sheets CellFormat plus the field mask of the
// properties it sets, so a repeatCell request touches only those and keeps the rest.
func toGoogleFormat(s *CellStyle) (*sheets.CellFormat, []string) {
	f := &sheets.CellFormat{}
	var fields []string
	add := func(name string) { fields = append(fields, "userEnteredFormat."+name) }

	if s.Font != nil {
		tf := &sheets.TextFormat{}
		if s.Font.Bold != nil {
			tf.Bold = *s.Font.Bold
			add("textFormat.bold")
		}
		if s.Font.Italic != nil {
			tf.Italic = *s.Font.Italic
			add("textFormat.italic")
		}
		if s.Font.Strike != nil {
			tf.Strikethrough = *s.Font.Strike
			add("textFormat.strikethrough")
		}
		if s.Font.Underline != nil {
			tf.Underline = *s.Font.Underline != FontUnderlineNone // Sheets has a single underline style
			add("textFormat.underline")
		}
		if s.Font.Size != nil && *s.Font.Size > 0 {
			tf.FontSize = int64(*s.Font.Size)
			add("textFormat.fontSize")
		}
		if s.Font.Color != nil {
			if c := hexToColor(*s.Font.Color); c != nil {
				tf.ForegroundColorStyle = &sheets.ColorStyle{RgbColor: c}
				add("textFormat.foregroundColorStyle")
			}
		}
		f.TextFormat = tf
	}

	if s.Fill != nil {
		if s.Fill.Pattern == FillPatternNone {
			add("backgroundColorStyle") // in the mask without a value: clears the background
		} else if len(s.Fill.Color) > 0 {
			// Sheets has no patterns or gradients: the first colour becomes a solid background
			if c := hexToColor(s.Fill.Color[0]); c != nil {
				f.BackgroundColorStyle = &sheets.ColorStyle{RgbColor: c}
				add("backgroundColorStyle")
			}
		}
	}

	if len(s.Border) > 0 {
		b := &sheets.Borders{}
		for _, br := range s.Border {
			gb := &sheets.Border{Style: googleBorderStyle(br.Style)}
			if c := hexToColor(br.Color); c != nil {
				gb.ColorStyle = &sheets.ColorStyle{RgbColor: c}
			}
			switch br.Type {
			case BorderTypeLeft:
				b.Left = gb
				add("borders.left")
			case BorderTypeRight:
				b.Right = gb
				add("borders.right")
			case BorderTypeTop:
				b.Top = gb
				add("borders.top")
			case BorderTypeBottom:
				b.Bottom = gb
				add("borders.bottom")
			} // diagonal borders do not exist in Sheets
		}
		f.Borders = b
	}

	if s.NumFmt != nil && *s.NumFmt != "" {
		f.NumberFormat = &sheets.NumberFormat{Type: "NUMBER", Pattern: *s.NumFmt}
		add("numberFormat")
	} else if s.DecimalPlaces != nil {
		pattern := "0"
		if *s.DecimalPlaces > 0 {
			pattern += "." + strings.Repeat("0", *s.DecimalPlaces)
		}
		f.NumberFormat = &sheets.NumberFormat{Type: "NUMBER", Pattern: pattern}
		add("numberFormat")
	}
	return f, fields
}

// fromGoogleFormat converts a cell's userEnteredFormat back into a CellStyle.
func fromGoogleFormat(f *sheets.CellFormat) *CellStyle {
	s := &CellStyle{}
	if f == nil {
		return s
	}
	if tf := f.TextFormat; tf != nil {
		font := &FontStyle{}
		if tf.Bold {
			font.Bold = ptr(true)
		}
		if tf.Italic {
			font.Italic = ptr(true)
		}
		if tf.Strikethrough {
			font.Strike = ptr(true)
		}
		if tf.Underline {
			font.Underline = ptr(FontUnderlineSingle)
		}
		if tf.FontSize > 0 {
			font.Size = ptr(int(tf.FontSize))
		}
		if c := colorOf(tf.ForegroundColorStyle, tf.ForegroundColor); c != nil {
			font.Color = ptr(colorToHex(c))
		}
		if *font != (FontStyle{}) {
			s.Font = font
		}
	}
	if c := colorOf(f.BackgroundColorStyle, f.BackgroundColor); c != nil {
		s.Fill = &FillStyle{Type: FillTypePattern, Pattern: FillPatternSolid, Color: []string{colorToHex(c)}}
	}
	if b := f.Borders; b != nil {
		for _, side := range []struct {
			t BorderType
			b *sheets.Border
		}{{BorderTypeLeft, b.Left}, {BorderTypeRight, b.Right}, {BorderTypeTop, b.Top}, {BorderTypeBottom, b.Bottom}} {
			if side.b == nil || side.b.Style == "" || side.b.Style == "NONE" {
				continue
			}
			border := Border{Type: side.t, Style: excelBorderStyle(side.b.Style)}
			if c := colorOf(side.b.ColorStyle, side.b.Color); c != nil {
				border.Color = colorToHex(c)
			}
			s.Border = append(s.Border, border)
		}
	}
	if f.NumberFormat != nil && f.NumberFormat.Pattern != "" {
		s.NumFmt = ptr(f.NumberFormat.Pattern)
	}
	return s
}

func ptr[T any](v T) *T { return &v }

func googleBorderStyle(s BorderStyle) string {
	switch s {
	case BorderStyleNone:
		return "NONE"
	case BorderStyleDot:
		return "DOTTED"
	case BorderStyleDouble:
		return "DOUBLE"
	case BorderStyleDash, BorderStyleDashDot, BorderStyleDashDotDot, BorderStyleSlantDashDot,
		BorderStyleMediumDashDot, BorderStyleMediumDashDotDot:
		return "DASHED"
	default:
		return "SOLID"
	}
}

func excelBorderStyle(s string) BorderStyle {
	switch s {
	case "DOTTED":
		return BorderStyleDot
	case "DOUBLE":
		return BorderStyleDouble
	case "DASHED":
		return BorderStyleDash
	default:
		return BorderStyleContinuous
	}
}

func colorOf(style *sheets.ColorStyle, legacy *sheets.Color) *sheets.Color {
	if style != nil && style.RgbColor != nil {
		return style.RgbColor
	}
	return legacy
}

func hexToColor(hex string) *sheets.Color {
	h := strings.TrimPrefix(hex, "#")
	if len(h) != 6 {
		return nil
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return nil
	}
	return &sheets.Color{Red: float64(v>>16&0xFF) / 255, Green: float64(v>>8&0xFF) / 255, Blue: float64(v&0xFF) / 255}
}

func colorToHex(c *sheets.Color) string {
	b := func(f float64) int { return int(math.Round(f * 255)) }
	return fmt.Sprintf("#%02X%02X%02X", b(c.Red), b(c.Green), b(c.Blue))
}

// gridRange converts an A1 range like "A1:C10" into a 0-based, end-exclusive GridRange.
func gridRange(sheetID int64, a1 string) (*sheets.GridRange, error) {
	startCol, startRow, endCol, endRow, err := ParseRange(a1)
	if err != nil {
		return nil, err
	}
	return &sheets.GridRange{
		SheetId:          sheetID,
		StartRowIndex:    int64(startRow - 1),
		EndRowIndex:      int64(endRow),
		StartColumnIndex: int64(startCol - 1),
		EndColumnIndex:   int64(endCol),
		ForceSendFields:  []string{"SheetId", "StartRowIndex", "StartColumnIndex"}, // 0 is a valid value
	}, nil
}

func a1Range(g *sheets.GridRange) string {
	start, _ := excelize.CoordinatesToCellName(int(g.StartColumnIndex)+1, int(g.StartRowIndex)+1)
	end, _ := excelize.CoordinatesToCellName(int(g.EndColumnIndex), int(g.EndRowIndex))
	return start + ":" + end
}
