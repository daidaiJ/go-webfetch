package parse

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// buildTestPDF 生成 n 页的最小合法 PDF，每页内容为 "Page <i> content"（ASCII）。
func buildTestPDF(t *testing.T, n int) string {
	t.Helper()

	var buf bytes.Buffer
	offsets := map[int]int{}

	writeObj := func(id int, body string) {
		offsets[id] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", id, body)
	}

	buf.WriteString("%PDF-1.4\n")

	// 1: catalog
	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")

	// 2: pages（页对象 id = n+3+i，字体 id = 2n+4）
	kids := make([]string, n)
	for i := 1; i <= n; i++ {
		kids[i-1] = fmt.Sprintf("%d 0 R", n+3+i)
	}
	writeObj(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), n))

	// 3..n+3: 内容流
	for i := 1; i <= n; i++ {
		stream := fmt.Sprintf("BT /F1 12 Tf 72 720 Td (Page %d content) Tj ET", i)
		writeObj(2+i, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))
	}

	// n+4..2n+3: 页对象
	for i := 1; i <= n; i++ {
		writeObj(n+3+i, fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>",
			2*n+4, 2+i))
	}

	// 2n+4: 字体
	writeObj(2*n+4, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")

	// xref
	xrefStart := buf.Len()
	maxID := 2*n + 4
	fmt.Fprintf(&buf, "xref\n0 %d\n", maxID+1)
	buf.WriteString("0000000000 65535 f \n")
	for id := 1; id <= maxID; id++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[id])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", maxID+1, xrefStart)

	return buf.String()
}

func writeTestPDF(t *testing.T, n int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), fmt.Sprintf("test-%d.pdf", n))
	if err := os.WriteFile(path, []byte(buildTestPDF(t, n)), 0o644); err != nil {
		t.Fatalf("write pdf: %v", err)
	}
	return path
}

func TestSelectPages(t *testing.T) {
	tests := []struct {
		name      string
		pageCount int
		opts      PDFOptions
		want      []int
	}{
		{"no options", 5, PDFOptions{}, []int{1, 2, 3, 4, 5}},
		{"max pages truncates head", 5, PDFOptions{MaxPages: 2}, []int{1, 2}},
		{"max pages over count", 3, PDFOptions{MaxPages: 10}, []int{1, 2, 3}},
		{"explicit pages sorted deduped", 5, PDFOptions{Pages: []int{4, 2, 4}}, []int{2, 4}},
		{"explicit pages filters out-of-range", 5, PDFOptions{Pages: []int{1, 9}}, []int{1}},
		{"explicit pages overrides max", 5, PDFOptions{MaxPages: 1, Pages: []int{3}}, []int{3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := selectPages(tt.pageCount, tt.opts)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("selectPages(%d, %+v) = %v, want %v", tt.pageCount, tt.opts, got, tt.want)
			}
		})
	}
}

func TestParsePDFFile_PagesSelection(t *testing.T) {
	path := writeTestPDF(t, 5)

	res, err := ParsePDFFile(context.Background(), path, PDFOptions{Pages: []int{2, 4}})
	if err != nil {
		t.Fatalf("ParsePDFFile: %v", err)
	}
	if res.PageCount != 5 {
		t.Errorf("PageCount = %d, want 5 (total, unaffected by selection)", res.PageCount)
	}
	if !reflect.DeepEqual(res.Pages, []int{2, 4}) {
		t.Errorf("Pages = %v, want [2 4]", res.Pages)
	}
	for _, want := range []string{"Page 2 content", "Page 4 content"} {
		if !strings.Contains(res.Markdown, want) {
			t.Errorf("markdown missing %q:\n%s", want, res.Markdown)
		}
	}
	for _, unwanted := range []string{"Page 1 content", "Page 3 content", "Page 5 content"} {
		if strings.Contains(res.Markdown, unwanted) {
			t.Errorf("markdown should not contain %q:\n%s", unwanted, res.Markdown)
		}
	}
}

func TestParsePDFFile_MaxPagesTruncation(t *testing.T) {
	path := writeTestPDF(t, 5)

	res, err := ParsePDFFile(context.Background(), path, PDFOptions{MaxPages: 2})
	if err != nil {
		t.Fatalf("ParsePDFFile: %v", err)
	}
	if res.PageCount != 5 {
		t.Errorf("PageCount = %d, want 5", res.PageCount)
	}
	if !strings.Contains(res.Markdown, "Page 1 content") || !strings.Contains(res.Markdown, "Page 2 content") {
		t.Errorf("markdown should contain pages 1-2:\n%s", res.Markdown)
	}
	if strings.Contains(res.Markdown, "Page 3 content") {
		t.Errorf("markdown should not contain page 3:\n%s", res.Markdown)
	}
}

func TestParsePDFFile_AllPagesOutOfRange(t *testing.T) {
	path := writeTestPDF(t, 3)

	_, err := ParsePDFFile(context.Background(), path, PDFOptions{Pages: []int{4, 5}})
	if err == nil {
		t.Fatal("expected error when all requested pages are out of range")
	}
	if !strings.Contains(err.Error(), "no valid pages") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestParsePDFBytes_PagesSelection(t *testing.T) {
	data := []byte(buildTestPDF(t, 4))

	res, err := ParsePDFBytes(context.Background(), data, "test.pdf", PDFOptions{Pages: []int{3}})
	if err != nil {
		t.Fatalf("ParsePDFBytes: %v", err)
	}
	if !strings.Contains(res.Markdown, "Page 3 content") || strings.Contains(res.Markdown, "Page 1 content") {
		t.Errorf("unexpected markdown:\n%s", res.Markdown)
	}
}
