package identity

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)

// Import limits (also documented in docs/m1-design.zh-CN.md D-7).
const (
	MaxImportBytes = 10 << 20
	MaxImportRows  = 2000
)

// parseXLSX extracts the first worksheet of an .xlsx workbook as a string table.
// It intentionally supports only what spreadsheets exported from Excel/WPS/LibreOffice
// need: shared strings, inline strings, numbers and booleans. Formulas are read as
// their cached values.
func parseXLSX(data []byte) ([][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, platform.Validation("XLSX 文件解析失败：不是有效的 Excel 工作簿")
	}
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[strings.TrimPrefix(strings.ToLower(f.Name), "/")] = f
	}
	read := func(name string) []byte {
		f, ok := files[strings.ToLower(name)]
		if !ok {
			return nil
		}
		rc, err := f.Open()
		if err != nil {
			return nil
		}
		defer rc.Close()
		b, _ := io.ReadAll(io.LimitReader(rc, MaxImportBytes+1))
		return b
	}

	// Resolve the first sheet's part name via workbook.xml + rels; fall back to sheet1.xml.
	sheetPath := "xl/worksheets/sheet1.xml"
	if wb := read("xl/workbook.xml"); len(wb) > 0 {
		var book struct {
			Sheets []struct {
				RID string `xml:"id,attr"`
			} `xml:"sheets>sheet"`
		}
		if xml.Unmarshal(wb, &book) == nil && len(book.Sheets) > 0 && book.Sheets[0].RID != "" {
			if relsRaw := read("xl/_rels/workbook.xml.rels"); len(relsRaw) > 0 {
				var rels struct {
					Items []struct {
						ID     string `xml:"Id,attr"`
						Target string `xml:"Target,attr"`
					} `xml:"Relationship"`
				}
				if xml.Unmarshal(relsRaw, &rels) == nil {
					for _, it := range rels.Items {
						if it.ID != book.Sheets[0].RID {
							continue
						}
						t := strings.TrimPrefix(it.Target, "/")
						if !strings.HasPrefix(t, "xl/") {
							t = "xl/" + t
						}
						sheetPath = t
					}
				}
			}
		}
	}
	sheetRaw := read(sheetPath)
	if len(sheetRaw) == 0 {
		return nil, platform.Validation("XLSX 文件中找不到工作表内容")
	}

	shared := []string{}
	if sstRaw := read("xl/sharedStrings.xml"); len(sstRaw) > 0 {
		var sst struct {
			SI []siText `xml:"si"`
		}
		if err := xml.Unmarshal(sstRaw, &sst); err != nil {
			return nil, platform.Validation("XLSX 共享字符串解析失败")
		}
		for _, si := range sst.SI {
			shared = append(shared, si.text())
		}
	}

	var sheet struct {
		Rows []struct {
			Cells []struct {
				Ref string `xml:"r,attr"`
				T   string `xml:"t,attr"`
				V   string `xml:"v"`
				Is  siText `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal(sheetRaw, &sheet); err != nil {
		return nil, platform.Validation("XLSX 工作表解析失败")
	}
	rows := make([][]string, 0, len(sheet.Rows))
	for _, r := range sheet.Rows {
		row := []string{}
		nextCol := 0
		for _, c := range r.Cells {
			col := nextCol
			if idx, ok := colIndexFromRef(c.Ref); ok {
				col = idx
			}
			nextCol = col + 1
			for len(row) <= col {
				row = append(row, "")
			}
			val := ""
			switch c.T {
			case "s":
				if n, err := strconv.Atoi(strings.TrimSpace(c.V)); err == nil && n >= 0 && n < len(shared) {
					val = shared[n]
				}
			case "inlineStr":
				val = c.Is.text()
			case "str", "b", "e", "":
				val = normalizeCellNumber(c.V)
			default:
				val = strings.TrimSpace(c.V)
			}
			row[col] = strings.TrimSpace(val)
		}
		rows = append(rows, trimTrailingEmpty(row))
	}
	// drop fully empty leading/trailing rows
	start := 0
	for start < len(rows) && len(rows[start]) == 0 {
		start++
	}
	rows = rows[start:]
	return rows, nil
}

type siText struct {
	T    string `xml:"t"`
	Runs []struct {
		T string `xml:"t"`
	} `xml:"r"`
}

func (s siText) text() string {
	if len(s.Runs) == 0 {
		return s.T
	}
	var b strings.Builder
	b.WriteString(s.T)
	for _, r := range s.Runs {
		b.WriteString(r.T)
	}
	return b.String()
}

func trimTrailingEmpty(row []string) []string {
	for len(row) > 0 && row[len(row)-1] == "" {
		row = row[:len(row)-1]
	}
	return row
}

// colIndexFromRef converts "AB12" to a zero-based column index (27).
func colIndexFromRef(ref string) (int, bool) {
	n := 0
	seen := false
	for _, ch := range ref {
		switch {
		case ch >= 'A' && ch <= 'Z':
			n = n*26 + int(ch-'A'+1)
			seen = true
		case ch >= 'a' && ch <= 'z':
			n = n*26 + int(ch-'a'+1)
			seen = true
		default:
			if !seen {
				return 0, false
			}
			return n - 1, true
		}
	}
	if !seen {
		return 0, false
	}
	return n - 1, true
}

// normalizeCellNumber turns integral floats like "2024001.0" back into "2024001",
// which matters for student/employee numbers stored as numbers by Excel.
func normalizeCellNumber(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || strings.ContainsAny(v, "eE") {
		return v
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f != math.Trunc(f) || math.Abs(f) > 1e15 {
		return v
	}
	return strconv.FormatInt(int64(f), 10)
}
