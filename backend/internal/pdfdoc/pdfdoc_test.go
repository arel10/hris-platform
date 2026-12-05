package pdfdoc_test

import (
	"bytes"
	"testing"
	"time"

	"hris/internal/pdfdoc"
)

func TestRenderLandscapeWithLogoKPIsAndMultiPage(t *testing.T) {
	rows := make([][]pdfdoc.Cell, 0, 35)
	for i := 0; i < 35; i++ {
		rows = append(rows, []pdfdoc.Cell{
			{Text: "EMP00001", Bold: true},
			{Text: "Budi Santoso Pratama dengan nama panjang untuk uji pemotongan elipsis"},
			{Text: "Engineering"},
			{Text: "Aktif", Tone: pdfdoc.ToneSuccess, Badge: true},
			{Text: "3.50x", Bold: true, Tone: pdfdoc.ToneBrand},
		})
	}
	data, err := pdfdoc.RenderLandscape(pdfdoc.Report{
		Category:  "LAPORAN PENGUJIAN",
		Title:     "Laporan Uji Ranah",
		Subtitle:  "Validasi logo tertanam, kartu KPI, pill status, dan pagination otomatis.",
		MetaRight: "Periode: 01 Jan 2026 - 31 Jan 2026",
		PrintedAt: time.Date(2026, 5, 10, 14, 30, 0, 0, time.UTC),
		KPIs: []pdfdoc.KPI{
			{Label: "Total Data", Value: "35", Hint: "Baris uji", Tone: pdfdoc.ToneNeutral},
			{Label: "Status Aktif", Value: "35", Hint: "100% aktif", Tone: pdfdoc.ToneSuccess},
		},
		Columns: []pdfdoc.Column{
			{Header: "Kode", Weight: 1.0, Align: "L"},
			{Header: "Nama Lengkap", Weight: 2.5, Align: "L"},
			{Header: "Departemen", Weight: 1.6, Align: "L"},
			{Header: "Status", Weight: 1.1, Align: "C"},
			{Header: "Pengali", Weight: 1.0, Align: "R"},
		},
		Rows: rows,
		TotalsRow: []pdfdoc.Cell{
			{Text: "TOTAL"},
			{Text: "35 karyawan"},
			{Text: ""},
			{Text: ""},
			{Text: "122.50x", Tone: pdfdoc.ToneBrand},
		},
	})
	if err != nil {
		t.Fatalf("RenderLandscape gagal: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("output bukan PDF valid")
	}
	if len(data) < 3000 {
		t.Fatalf("ukuran PDF terlalu kecil (kemungkinan logo/konten tidak ter-render): %d bytes", len(data))
	}
}
