// Package pdfdoc menyediakan generator PDF laporan eksekutif seragam untuk Ranah
// dengan identitas visual Obsidian Charcoal + Signature Emerald, logo tertanam, kartu KPI,
// tabel modern ber-zebra striping, status pill berwarna, dan footer penomoran halaman otomatis.
package pdfdoc

import (
	"bytes"
	_ "embed"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/go-pdf/fpdf"
)

//go:embed ranah-logo.png
var ranahLogoPNG []byte

type RGB [3]int

var (
	colorObsidian     = RGB{24, 24, 27}    // #18181B
	colorMuted        = RGB{82, 82, 91}    // #52525B
	colorFaint        = RGB{113, 113, 122} // #71717A
	colorLine         = RGB{228, 228, 231} // #E4E4E7
	colorSubtle       = RGB{249, 250, 251} // #F9FAFB
	colorZebra        = RGB{250, 250, 250} // #FAFAFA
	colorTotalBg      = RGB{244, 244, 245} // #F4F4F5
	colorWhite        = RGB{255, 255, 255}
	colorEmerald      = RGB{5, 150, 105}   // #059669
	colorEmeraldDark  = RGB{4, 120, 87}    // #047857
	colorEmeraldSoft  = RGB{236, 253, 245} // #ECFDF5
	colorEmeraldLine  = RGB{167, 243, 208} // #A7F3D0
	colorAmber        = RGB{180, 83, 9}    // #B45309
	colorAmberSoft    = RGB{255, 251, 235} // #FFFBEB
	colorAmberLine    = RGB{253, 230, 138} // #FDE68A
	colorDanger       = RGB{185, 28, 28}   // #B91C1C
	colorDangerSoft   = RGB{254, 242, 242} // #FEF2F2
	colorDangerLine   = RGB{254, 202, 202} // #FECACA
	colorTeal         = RGB{15, 118, 110}  // #0F766E
	colorTealSoft     = RGB{240, 253, 250} // #F0FDFA
	colorTealLine     = RGB{153, 246, 228} // #99F6E4
)

type Tone string

const (
	ToneNeutral Tone = "neutral"
	ToneBrand   Tone = "brand"
	ToneSuccess Tone = "success"
	ToneWarning Tone = "warning"
	ToneDanger  Tone = "danger"
	ToneInfo    Tone = "info"
)

type KPI struct {
	Label string
	Value string
	Hint  string
	Tone  Tone
}

type Column struct {
	Header string
	Weight float64 // bobot proporsional lebar kolom
	Align  string  // "L", "R", atau "C"
}

type Cell struct {
	Text  string
	Bold  bool
	Tone  Tone // opsional: mewarnai teks atau pill badge
	Badge bool // jika true, dirender sebagai pill badge berwarna
}

type Report struct {
	Category   string   // mis. "DIREKTORI KARYAWAN"
	Title      string   // mis. "Daftar Karyawan"
	Subtitle   string   // keterangan filter / periode
	MetaRight  string   // mis. "Periode: 21 Nov 2026 - 20 Des 2026"
	FooterNote string   // default: catatan kerahasiaan UU PDP
	KPIs       []KPI    // opsional (maks 4 kartu sejajar)
	Columns    []Column
	Rows       [][]Cell
	TotalsRow  []Cell   // opsional: baris total di bawah tabel
	EmptyText  string   // teks bila Rows kosong
	PrintedAt  time.Time
}

func toneColors(t Tone) (fg, bg, border RGB) {
	switch t {
	case ToneSuccess, ToneBrand:
		return colorEmeraldDark, colorEmeraldSoft, colorEmeraldLine
	case ToneWarning:
		return colorAmber, colorAmberSoft, colorAmberLine
	case ToneDanger:
		return colorDanger, colorDangerSoft, colorDangerLine
	case ToneInfo:
		return colorTeal, colorTealSoft, colorTealLine
	default:
		return colorObsidian, colorTotalBg, colorLine
	}
}

func toneAccent(t Tone) RGB {
	switch t {
	case ToneSuccess, ToneBrand:
		return colorEmerald
	case ToneWarning:
		return colorAmber
	case ToneDanger:
		return colorDanger
	case ToneInfo:
		return colorTeal
	default:
		return colorObsidian
	}
}

func cleanText(s string) string {
	r := strings.NewReplacer(
		"–", "-",
		"—", "-",
		"·", "|",
		"→", "->",
		"“", "\"",
		"”", "\"",
		"‘", "'",
		"’", "'",
		"×", "x",
		"…", "...",
	)
	return r.Replace(s)
}

func formatWIB(t time.Time) string {
	if t.IsZero() {
		t = time.Now()
	}
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	w := t.In(loc)
	months := [...]string{"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	return fmt.Sprintf("%02d %s %d, %02d:%02d WIB", w.Day(), months[w.Month()], w.Year(), w.Hour(), w.Minute())
}

// RenderLandscape menghasilkan dokumen PDF A4 Landscape bergaya eksekutif Ranah.
func RenderLandscape(rep Report) ([]byte, error) {
	const (
		marginL = 12.0
		marginR = 12.0
		marginT = 12.0
		marginB = 15.0
	)

	pdf := fpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(marginL, marginT, marginR)
	pdf.SetAutoPageBreak(false, marginB)
	pdf.AliasNbPages("{nb}")
	pdf.SetTitle(cleanText(rep.Title), true)
	pdf.SetAuthor("Ranah HRIS", true)
	pdf.SetCreator("Ranah — Sistem Manajemen SDM", true)

	tr := pdf.UnicodeTranslatorFromDescriptor("")
	enc := func(s string) string { return tr(cleanText(s)) }

	// Daftarkan logo PNG tertanam sekali per dokumen.
	hasLogo := false
	if len(ranahLogoPNG) > 0 {
		opt := fpdf.ImageOptions{ImageType: "PNG", ReadDpi: false}
		if pdf.RegisterImageOptionsReader("ranah-logo", opt, bytes.NewReader(ranahLogoPNG)) != nil {
			hasLogo = true
		}
	}

	pageW, pageH := pdf.GetPageSize()
	usableW := pageW - marginL - marginR

	footerNote := rep.FooterNote
	if footerNote == "" {
		footerNote = "Ranah - Sistem Manajemen SDM  |  Dokumen Internal Rahasia (UU PDP)"
	}

	// Footer otomatis di setiap halaman.
	pdf.SetFooterFunc(func() {
		y := pageH - 11.0
		pdf.SetDrawColor(colorLine[0], colorLine[1], colorLine[2])
		pdf.SetLineWidth(0.25)
		pdf.Line(marginL, y, pageW-marginR, y)

		pdf.SetY(y + 1.8)
		pdf.SetFont("Helvetica", "", 7.5)
		pdf.SetTextColor(colorFaint[0], colorFaint[1], colorFaint[2])
		pdf.CellFormat(usableW*0.72, 4.5, enc(footerNote), "", 0, "L", false, 0, "")
		pdf.CellFormat(usableW*0.28, 4.5, enc(fmt.Sprintf("Halaman %d dari {nb}", pdf.PageNo())), "", 0, "R", false, 0, "")
	})

	// Hitung lebar tiap kolom berdasarkan bobot.
	colWidths := make([]float64, len(rep.Columns))
	totalWeight := 0.0
	for _, c := range rep.Columns {
		w := c.Weight
		if w <= 0 {
			w = 1
		}
		totalWeight += w
	}
	for i, c := range rep.Columns {
		w := c.Weight
		if w <= 0 {
			w = 1
		}
		colWidths[i] = usableW * (w / totalWeight)
	}

	fitText := func(text string, maxW float64) string {
		s := enc(text)
		if pdf.GetStringWidth(s) <= maxW {
			return s
		}
		ell := "..."
		ellW := pdf.GetStringWidth(ell)
		runes := []rune(cleanText(text))
		for len(runes) > 1 {
			runes = runes[:len(runes)-1]
			cand := tr(string(runes))
			if pdf.GetStringWidth(cand)+ellW <= maxW {
				return cand + ell
			}
		}
		return ell
	}

	drawTopBar := func() {
		pdf.SetFillColor(colorEmerald[0], colorEmerald[1], colorEmerald[2])
		pdf.Rect(0, 0, pageW, 1.8, "F")
	}

	drawFullHeader := func() {
		drawTopBar()
		topY := 9.5

		// Kiri: Logo + Identitas Ranah
		brandX := marginL
		if hasLogo {
			pdf.SetFillColor(colorWhite[0], colorWhite[1], colorWhite[2])
			pdf.SetDrawColor(colorLine[0], colorLine[1], colorLine[2])
			pdf.SetLineWidth(0.25)
			pdf.RoundedRect(brandX, topY, 10.5, 10.5, 2.2, "1234", "FD")
			pdf.ImageOptions("ranah-logo", brandX+1.25, topY+1.25, 8.0, 8.0, false, fpdf.ImageOptions{ImageType: "PNG"}, 0, "")
			brandX += 13.0
		}
		pdf.SetXY(brandX, topY+0.6)
		pdf.SetFont("Helvetica", "B", 12.5)
		pdf.SetTextColor(colorObsidian[0], colorObsidian[1], colorObsidian[2])
		pdf.CellFormat(60, 5.2, enc("Ranah"), "", 2, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 7.8)
		pdf.SetTextColor(colorFaint[0], colorFaint[1], colorFaint[2])
		pdf.CellFormat(60, 4.0, enc("Sistem Manajemen SDM"), "", 0, "L", false, 0, "")

		// Kanan: Pill kategori + stempel waktu cetak WIB
		if rep.Category != "" {
			catText := enc(strings.ToUpper(rep.Category))
			pdf.SetFont("Helvetica", "B", 7.2)
			pillW := pdf.GetStringWidth(catText) + 7.5
			pillX := pageW - marginR - pillW
			pdf.SetFillColor(colorEmeraldSoft[0], colorEmeraldSoft[1], colorEmeraldSoft[2])
			pdf.SetDrawColor(colorEmeraldLine[0], colorEmeraldLine[1], colorEmeraldLine[2])
			pdf.SetLineWidth(0.25)
			pdf.RoundedRect(pillX, topY, pillW, 5.5, 2.5, "1234", "FD")
			pdf.SetTextColor(colorEmeraldDark[0], colorEmeraldDark[1], colorEmeraldDark[2])
			pdf.SetXY(pillX, topY)
			pdf.CellFormat(pillW, 5.5, catText, "", 0, "C", false, 0, "")
		}
		pdf.SetFont("Helvetica", "", 7.5)
		pdf.SetTextColor(colorFaint[0], colorFaint[1], colorFaint[2])
		pdf.SetXY(pageW-marginR-110, topY+6.6)
		metaLine := "Dicetak: " + formatWIB(rep.PrintedAt)
		if rep.MetaRight != "" {
			metaLine = rep.MetaRight + "  |  " + metaLine
		}
		pdf.CellFormat(110, 4.0, enc(metaLine), "", 0, "R", false, 0, "")

		// Judul utama laporan
		pdf.SetXY(marginL, topY+14.0)
		pdf.SetFont("Helvetica", "B", 15.5)
		pdf.SetTextColor(colorObsidian[0], colorObsidian[1], colorObsidian[2])
		pdf.CellFormat(usableW, 7.0, enc(rep.Title), "", 1, "L", false, 0, "")
		if rep.Subtitle != "" {
			pdf.SetFont("Helvetica", "", 8.5)
			pdf.SetTextColor(colorMuted[0], colorMuted[1], colorMuted[2])
			pdf.CellFormat(usableW, 4.8, enc(rep.Subtitle), "", 1, "L", false, 0, "")
		}

		yLine := pdf.GetY() + 2.2
		pdf.SetDrawColor(colorLine[0], colorLine[1], colorLine[2])
		pdf.SetLineWidth(0.3)
		pdf.Line(marginL, yLine, pageW-marginR, yLine)
		pdf.SetY(yLine + 4.0)
	}

	drawContinuationHeader := func() {
		drawTopBar()
		pdf.SetXY(marginL, 7.0)
		pdf.SetFont("Helvetica", "B", 9.0)
		pdf.SetTextColor(colorObsidian[0], colorObsidian[1], colorObsidian[2])
		pdf.CellFormat(usableW*0.65, 5.0, enc("Ranah  |  "+rep.Title), "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 7.5)
		pdf.SetTextColor(colorFaint[0], colorFaint[1], colorFaint[2])
		pdf.CellFormat(usableW*0.35, 5.0, enc(rep.MetaRight), "", 1, "R", false, 0, "")
		pdf.SetY(14.0)
	}

	drawKPIs := func() {
		if len(rep.KPIs) == 0 {
			return
		}
		n := len(rep.KPIs)
		gap := 3.5
		cardW := (usableW - gap*float64(n-1)) / float64(n)
		cardH := 17.5
		startY := pdf.GetY()

		for i, k := range rep.KPIs {
			x := marginL + float64(i)*(cardW+gap)
			// Latar kartu
			pdf.SetFillColor(colorSubtle[0], colorSubtle[1], colorSubtle[2])
			pdf.SetDrawColor(colorLine[0], colorLine[1], colorLine[2])
			pdf.SetLineWidth(0.25)
			pdf.RoundedRect(x, startY, cardW, cardH, 2.2, "1234", "FD")

			// Strip aksen vertikal kiri
			acc := toneAccent(k.Tone)
			pdf.SetFillColor(acc[0], acc[1], acc[2])
			pdf.RoundedRect(x, startY, 1.3, cardH, 0.8, "14", "F")

			// Label
			pdf.SetXY(x+3.5, startY+2.0)
			pdf.SetFont("Helvetica", "B", 6.8)
			pdf.SetTextColor(colorFaint[0], colorFaint[1], colorFaint[2])
			pdf.CellFormat(cardW-5.5, 3.6, fitText(strings.ToUpper(k.Label), cardW-5.5), "", 2, "L", false, 0, "")

			// Nilai utama
			pdf.SetFont("Helvetica", "B", 12.0)
			pdf.SetTextColor(colorObsidian[0], colorObsidian[1], colorObsidian[2])
			pdf.CellFormat(cardW-5.5, 6.2, fitText(k.Value, cardW-5.5), "", 2, "L", false, 0, "")

			// Keterangan singkat
			if k.Hint != "" {
				pdf.SetFont("Helvetica", "", 6.8)
				pdf.SetTextColor(colorMuted[0], colorMuted[1], colorMuted[2])
				pdf.CellFormat(cardW-5.5, 3.5, fitText(k.Hint, cardW-5.5), "", 0, "L", false, 0, "")
			}
		}
		pdf.SetY(startY + cardH + 5.0)
	}

	drawTableHeader := func() {
		y := pdf.GetY()
		headerH := 8.2
		pdf.SetFillColor(colorObsidian[0], colorObsidian[1], colorObsidian[2])
		pdf.RoundedRect(marginL, y, usableW, headerH, 1.8, "12", "F")

		pdf.SetFont("Helvetica", "B", 7.4)
		pdf.SetTextColor(colorWhite[0], colorWhite[1], colorWhite[2])
		x := marginL
		for i, col := range rep.Columns {
			align := col.Align
			if align == "" {
				align = "L"
			}
			pdf.SetXY(x+2.0, y)
			pdf.CellFormat(colWidths[i]-4.0, headerH, fitText(strings.ToUpper(col.Header), colWidths[i]-4.0), "", 0, align, false, 0, "")
			x += colWidths[i]
		}
		pdf.SetY(y + headerH)
	}

	drawRow := func(cells []Cell, rowH float64, bg RGB, isTotal bool) {
		y := pdf.GetY()
		pdf.SetFillColor(bg[0], bg[1], bg[2])
		pdf.Rect(marginL, y, usableW, rowH, "F")

		if isTotal {
			pdf.SetDrawColor(colorObsidian[0], colorObsidian[1], colorObsidian[2])
			pdf.SetLineWidth(0.45)
			pdf.Line(marginL, y, pageW-marginR, y)
		}

		x := marginL
		for i, col := range rep.Columns {
			var cell Cell
			if i < len(cells) {
				cell = cells[i]
			}
			align := col.Align
			if align == "" {
				align = "L"
			}
			style := ""
			if cell.Bold || isTotal {
				style = "B"
			}
			fontSize := 7.6
			if isTotal {
				fontSize = 7.8
			}

			if cell.Badge && strings.TrimSpace(cell.Text) != "" {
				pdf.SetFont("Helvetica", "B", 6.8)
				fg, pbg, pbd := toneColors(cell.Tone)
				txt := fitText(cell.Text, colWidths[i]-6.5)
				pw := pdf.GetStringWidth(txt) + 4.4
				if pw > colWidths[i]-3.0 {
					pw = colWidths[i] - 3.0
				}
				ph := 4.8
				py := y + (rowH-ph)/2
				px := x + 2.0
				if align == "R" {
					px = x + colWidths[i] - pw - 2.0
				} else if align == "C" {
					px = x + (colWidths[i]-pw)/2
				}
				pdf.SetFillColor(pbg[0], pbg[1], pbg[2])
				pdf.SetDrawColor(pbd[0], pbd[1], pbd[2])
				pdf.SetLineWidth(0.2)
				pdf.RoundedRect(px, py, pw, ph, 2.0, "1234", "FD")
				pdf.SetTextColor(fg[0], fg[1], fg[2])
				pdf.SetXY(px, py)
				pdf.CellFormat(pw, ph, txt, "", 0, "C", false, 0, "")
			} else {
				pdf.SetFont("Helvetica", style, fontSize)
				if cell.Tone != "" && cell.Tone != ToneNeutral {
					fg, _, _ := toneColors(cell.Tone)
					pdf.SetTextColor(fg[0], fg[1], fg[2])
				} else if cell.Text == "-" || cell.Text == "0" {
					pdf.SetTextColor(colorFaint[0], colorFaint[1], colorFaint[2])
				} else {
					pdf.SetTextColor(colorObsidian[0], colorObsidian[1], colorObsidian[2])
				}
				pdf.SetXY(x+2.0, y)
				pdf.CellFormat(colWidths[i]-4.0, rowH, fitText(cell.Text, colWidths[i]-4.0), "", 0, align, false, 0, "")
			}
			x += colWidths[i]
		}

		// Garis pemisah horizontal tipis di bawah baris
		pdf.SetDrawColor(colorLine[0], colorLine[1], colorLine[2])
		pdf.SetLineWidth(0.2)
		pdf.Line(marginL, y+rowH, pageW-marginR, y+rowH)
		pdf.SetY(y + rowH)
	}

	// Render halaman pertama
	pdf.AddPage()
	drawFullHeader()
	drawKPIs()
	drawTableHeader()

	const rowH = 7.4
	maxY := pageH - marginB - 2.0

	if len(rep.Rows) == 0 {
		emptyMsg := rep.EmptyText
		if emptyMsg == "" {
			emptyMsg = "Tidak ada data yang sesuai dengan filter."
		}
		y := pdf.GetY()
		pdf.SetFillColor(colorSubtle[0], colorSubtle[1], colorSubtle[2])
		pdf.Rect(marginL, y, usableW, 14, "F")
		pdf.SetDrawColor(colorLine[0], colorLine[1], colorLine[2])
		pdf.Line(marginL, y+14, pageW-marginR, y+14)
		pdf.SetFont("Helvetica", "", 8.5)
		pdf.SetTextColor(colorMuted[0], colorMuted[1], colorMuted[2])
		pdf.SetXY(marginL, y)
		pdf.CellFormat(usableW, 14, enc(emptyMsg), "", 1, "C", false, 0, "")
	} else {
		for idx, r := range rep.Rows {
			if pdf.GetY()+rowH > maxY {
				pdf.AddPage()
				drawContinuationHeader()
				drawTableHeader()
			}
			bg := colorWhite
			if idx%2 == 1 {
				bg = colorZebra
			}
			drawRow(r, rowH, bg, false)
		}
		if len(rep.TotalsRow) > 0 {
			if pdf.GetY()+8.4 > maxY {
				pdf.AddPage()
				drawContinuationHeader()
				drawTableHeader()
			}
			drawRow(rep.TotalsRow, 8.4, colorTotalBg, true)
		}
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
