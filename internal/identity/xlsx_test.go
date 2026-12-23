package identity

import (
	"archive/zip"
	"bytes"
	"testing"
)

func xlsxFixture(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const (
	testContentTypes = `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/></Types>`
	testRootRels     = `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`
	testWorkbook     = `<?xml version="1.0" encoding="UTF-8"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="名单" sheetId="1" r:id="rId1"/></sheets></workbook>`
	testWbRels       = `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`
)

func TestParseXLSXInlineAndNumeric(t *testing.T) {
	sheet := `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>
<row r="1"><c r="A1" t="inlineStr"><is><t>username</t></is></c><c r="B1" t="inlineStr"><is><t>姓名</t></is></c><c r="C1" t="inlineStr"><is><t>学号</t></is></c></row>
<row r="2"><c r="A2" t="inlineStr"><is><t>stu001</t></is></c><c r="B2" t="inlineStr"><is><t>张三</t></is></c><c r="C2"><v>2024001</v></c></row>
<row r="3"><c r="A3" t="inlineStr"><is><t>stu002</t></is></c><c r="B3" t="inlineStr"><is><r><t>李</t></r><r><t>四</t></r></is></c><c r="C3"><v>2023002.0</v></c></row>
<row r="4"></row>
</sheetData></worksheet>`
	data := xlsxFixture(t, map[string]string{
		"[Content_Types].xml":         testContentTypes,
		"_rels/.rels":                 testRootRels,
		"xl/workbook.xml":             testWorkbook,
		"xl/_rels/workbook.xml.rels":  testWbRels,
		"xl/worksheets/sheet1.xml":    sheet,
	})
	rows, err := parseXLSX(data)
	if err != nil {
		t.Fatalf("parseXLSX: %v", err)
	}
	if len(rows) < 3 {
		t.Fatalf("expected >=3 rows, got %d: %#v", len(rows), rows)
	}
	if got := rows[0]; len(got) != 3 || got[0] != "username" || got[1] != "姓名" || got[2] != "学号" {
		t.Errorf("header mismatch: %#v", got)
	}
	if got := rows[1]; len(got) != 3 || got[0] != "stu001" || got[1] != "张三" || got[2] != "2024001" {
		t.Errorf("row 2 mismatch: %#v", got)
	}
	if got := rows[2]; len(got) != 3 || got[1] != "李四" || got[2] != "2023002" {
		t.Errorf("row 3 mismatch (rich text / numeric normalization): %#v", got)
	}
}

func TestParseXLSXSharedStringsAndSparseCells(t *testing.T) {
	sheet := `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>
<row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="s"><v>1</v></c></row>
<row r="2"><c r="A2" t="s"><v>2</v></c><c r="C2" t="inlineStr"><is><t>note</t></is></c></row>
</sheetData></worksheet>`
	sst := `<?xml version="1.0" encoding="UTF-8"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="3" uniqueCount="3"><si><t>username</t></si><si><t>dept</t></si><si><t>staff01</t></si></sst>`
	data := xlsxFixture(t, map[string]string{
		"[Content_Types].xml":         testContentTypes,
		"_rels/.rels":                 testRootRels,
		"xl/workbook.xml":             testWorkbook,
		"xl/_rels/workbook.xml.rels":  testWbRels,
		"xl/sharedStrings.xml":        sst,
		"xl/worksheets/sheet1.xml":    sheet,
	})
	rows, err := parseXLSX(data)
	if err != nil {
		t.Fatalf("parseXLSX: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d: %#v", len(rows), rows)
	}
	// B column missing -> empty placeholder kept so columns stay aligned
	if len(rows[0]) != 3 || rows[0][0] != "username" || rows[0][1] != "" || rows[0][2] != "dept" {
		t.Errorf("shared strings / sparse row mismatch: %#v", rows[0])
	}
	if len(rows[1]) != 3 || rows[1][0] != "staff01" || rows[1][2] != "note" {
		t.Errorf("sparse second row mismatch: %#v", rows[1])
	}
}

func TestParseXLSXInvalid(t *testing.T) {
	if _, err := parseXLSX([]byte("not a zip")); err == nil {
		t.Fatal("expected error for non-zip input")
	}
	empty := xlsxFixture(t, map[string]string{"xl/workbook.xml": testWorkbook})
	if _, err := parseXLSX(empty); err == nil {
		t.Fatal("expected error when worksheet is missing")
	}
}

func TestColIndexFromRef(t *testing.T) {
	cases := map[string]int{"A1": 0, "B2": 1, "Z9": 25, "AA1": 26, "AB10": 27}
	for ref, want := range cases {
		got, ok := colIndexFromRef(ref)
		if !ok || got != want {
			t.Errorf("colIndexFromRef(%q) = %d, %v; want %d", ref, got, ok, want)
		}
	}
	if _, ok := colIndexFromRef("12"); ok {
		t.Error("expected numeric-only ref to be invalid")
	}
}

func TestNormalizeCellNumber(t *testing.T) {
	cases := map[string]string{
		"2024001.0": "2024001",
		"2024001":   "2024001",
		"3.14":      "3.14",
		"1e3":       "1e3",
		"":          "",
		"abc":       "abc",
	}
	for in, want := range cases {
		if got := normalizeCellNumber(in); got != want {
			t.Errorf("normalizeCellNumber(%q) = %q, want %q", in, got, want)
		}
	}
}
