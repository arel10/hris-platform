package pdfdoc

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

type PayslipItem struct {
	Name   string
	Note   string
	Amount int64 // dalam satuan Rupiah penuh
}

type Payslip struct {
	CompanyName     string
	CompanyAddress  string
	PayslipNumber   string
	PeriodLabel     string // mis. "Desember 2026"
	PeriodCode      string // mis. "2026-12"
	CutoffRange     string // mis. "21 Nov 2026 - 20 Des 2026"
	PaymentDate     string // mis. "25 Des 2026"
	EmployeeName    string
	EmployeeCode    string
	DepartmentName  string
	PositionTitle   string
	EmploymentType  string
	PTKPStatus      string
	TaxMethod       string // GROSS | GROSS_UP | NET
	BankMasked      string // mis. "BCA •••• 4821"
	WorkingDays     int
	PresentDays     int
	PaidLeaveDays   float64
	UnpaidLeaveDays float64
	AbsentDays      int
	OvertimeHours   float64 // jam pengali PP 35/2021
	Earnings        []PayslipItem
	Deductions      []PayslipItem
	CompanyItems    []PayslipItem // Iuran ditanggung perusahaan (informasional)
	TotalEarnings   int64
	TotalDeductions int64
	NetTakeHomePay  int64
	VerificationRef string // 12-char prefix SHA-256 / nomor bukti
	PrintedAt       time.Time
}

// FormatIDR memformat nominal Rupiah bulat menjadi "Rp 9.244.104" (mendukung nilai negatif).
func FormatIDR(amount int64) string {
	neg := amount < 0
	if neg {
		amount = -amount
	}
	s := fmt.Sprintf("%d", amount)
	var b strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		if len(s) > rem {
			b.WriteByte('.')
		}
	}
	for i := rem; i < len(s); i += 3 {
		b.WriteString(s[i : i+3])
		if i+3 < len(s) {
			b.WriteByte('.')
		}
	}
	if neg {
		return "-Rp " + b.String()
	}
	return "Rp " + b.String()
}

// TerbilangRupiah mengonversi angka Rupiah bulat ke teks terbilang Bahasa Indonesia baku.
func TerbilangRupiah(n int64) string {
	if n == 0 {
		return "Nol Rupiah"
	}
	prefix := ""
	if n < 0 {
		prefix = "Minus "
		n = -n
	}
	words := strings.TrimSpace(terbilangCore(n))
	if words == "" {
		return "Nol Rupiah"
	}
	// Kapitalisasi huruf awal setiap kata agar rapi pada slip gaji.
	parts := strings.Fields(words)
	for i, w := range parts {
		if len(w) > 0 {
			parts[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return prefix + strings.Join(parts, " ") + " Rupiah"
}

func terbilangCore(n int64) string {
	dasar := [...]string{"", "satu", "dua", "tiga", "empat", "lima", "enam", "tujuh", "delapan", "sembilan", "sepuluh", "sebelas"}
	switch {
	case n < 12:
		return dasar[n]
	case n < 20:
		return terbilangCore(n-10) + " belas"
	case n < 100:
		return strings.TrimSpace(terbilangCore(n/10) + " puluh " + terbilangCore(n%10))
	case n < 200:
		return strings.TrimSpace("seratus " + terbilangCore(n-100))
	case n < 1000:
		return strings.TrimSpace(terbilangCore(n/100) + " ratus " + terbilangCore(n%100))
	case n < 2000:
		return strings.TrimSpace("seribu " + terbilangCore(n-1000))
	case n < 1_000_000:
		return strings.TrimSpace(terbilangCore(n/1000) + " ribu " + terbilangCore(n%1000))
	case n < 1_000_000_000:
		return strings.TrimSpace(terbilangCore(n/1_000_000) + " juta " + terbilangCore(n%1_000_000))
	case n < 1_000_000_000_000:
		return strings.TrimSpace(terbilangCore(n/1_000_000_000) + " miliar " + terbilangCore(n%1_000_000_000))
	default:
		return strings.TrimSpace(terbilangCore(n/1_000_000_000_000) + " triliun " + terbilangCore(n%1_000_000_000_000))
	}
}

// RenderPayslip menghasilkan PDF Slip Gaji A4 Portrait (margin 16mm) sesuai UI/UX Spec §6.
func RenderPayslip(p Payslip) ([]byte, error) {
	const (
		marginL = 16.0
		marginR = 16.0
		marginT = 14.0
		marginB = 16.0
	)

	if strings.TrimSpace(p.CompanyName) == "" {
		p.CompanyName = "PT Ranah Teknologi Indonesia"
	}
	if strings.TrimSpace(p.CompanyAddress) == "" {
		p.CompanyAddress = "Jakarta, Indonesia"
	}

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(marginL, marginT, marginR)
	pdf.SetAutoPageBreak(true, marginB)
	pdf.SetTitle(cleanText("Slip Gaji - "+p.EmployeeName+" ("+p.PeriodCode+")"), true)
	pdf.SetAuthor("Ranah HRIS", true)
	pdf.SetCreator("Ranah — Sistem Manajemen SDM", true)
	pdf.SetCatalogSort(true)
	if !p.PrintedAt.IsZero() {
		pdf.SetCreationDate(p.PrintedAt)
		pdf.SetModificationDate(p.PrintedAt)
	}

	tr := pdf.UnicodeTranslatorFromDescriptor("")
	enc := func(s string) string {
		s = strings.ReplaceAll(s, "•", "*")
		return tr(cleanText(s))
	}

	hasLogo := false
	if len(ranahLogoPNG) > 0 {
		opt := fpdf.ImageOptions{ImageType: "PNG", ReadDpi: false}
		if pdf.RegisterImageOptionsReader("ranah-logo-payslip", opt, bytes.NewReader(ranahLogoPNG)) != nil {
			hasLogo = true
		}
	}

	pageW, pageH := pdf.GetPageSize()
	usableW := pageW - marginL - marginR
	bottomLimit := pageH - marginB

	pdf.AddPage()

	drawTopBar := func() {
		pdf.SetFillColor(colorEmerald[0], colorEmerald[1], colorEmerald[2])
		pdf.Rect(0, 0, pageW, 2.2, "F")
	}
	drawTopBar()

	// Header perusahaan & judul slip gaji
	y := marginT
	logoOffset := 0.0
	if hasLogo {
		pdf.ImageOptions("ranah-logo-payslip", marginL, y, 12.5, 12.5, false, fpdf.ImageOptions{ImageType: "PNG"}, 0, "")
		logoOffset = 15.5
	}

	pdf.SetXY(marginL+logoOffset, y)
	pdf.SetFont("Helvetica", "B", 12)
	pdf.SetTextColor(colorObsidian[0], colorObsidian[1], colorObsidian[2])
	pdf.CellFormat(usableW*0.56-logoOffset, 5.5, enc(p.CompanyName), "", 1, "L", false, 0, "")
	pdf.SetX(marginL + logoOffset)
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetTextColor(colorMuted[0], colorMuted[1], colorMuted[2])
	pdf.CellFormat(usableW*0.56-logoOffset, 4.5, enc(p.CompanyAddress), "", 0, "L", false, 0, "")

	pdf.SetXY(marginL+usableW*0.56, y)
	pdf.SetFont("Helvetica", "B", 12)
	pdf.SetTextColor(colorEmeraldDark[0], colorEmeraldDark[1], colorEmeraldDark[2])
	pdf.CellFormat(usableW*0.44, 5.5, enc("SLIP GAJI KARYAWAN"), "", 1, "R", false, 0, "")
	pdf.SetX(marginL + usableW*0.56)
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetTextColor(colorMuted[0], colorMuted[1], colorMuted[2])
	pdf.CellFormat(usableW*0.44, 4.2, enc("Periode: "+p.PeriodLabel), "", 1, "R", false, 0, "")
	pdf.SetX(marginL + usableW*0.56)
	pdf.SetFont("Courier", "", 8)
	pdf.CellFormat(usableW*0.44, 4.0, enc("No: "+p.PayslipNumber), "", 1, "R", false, 0, "")

	y = pdf.GetY() + 3.5
	pdf.SetDrawColor(colorObsidian[0], colorObsidian[1], colorObsidian[2])
	pdf.SetLineWidth(0.5)
	pdf.Line(marginL, y, pageW-marginR, y)
	y += 4.5

	// Blok Identitas Karyawan (2 kolom)
	taxLabel := p.TaxMethod
	switch p.TaxMethod {
	case "GROSS_UP":
		taxLabel = "Gross-Up (Tunjangan Pajak)"
	case "NET":
		taxLabel = "Net (Ditanggung Perusahaan)"
	case "GROSS":
		taxLabel = "Gross"
	}
	empTypeLabel := p.EmploymentType
	if empTypeLabel == "PERMANENT" {
		empTypeLabel = "Tetap"
	}

	leftMeta := [][2]string{
		{"Nama", p.EmployeeName},
		{"NIK / Kode", p.EmployeeCode},
		{"Status / PTKP", fmt.Sprintf("%s / %s", empTypeLabel, p.PTKPStatus)},
		{"Tgl Pembayaran", p.PaymentDate},
	}
	rightMeta := [][2]string{
		{"Departemen", p.DepartmentName},
		{"Jabatan", p.PositionTitle},
		{"Metode PPh 21", taxLabel},
		{"Rekening", p.BankMasked},
	}

	colW := usableW / 2.0
	for i := range leftMeta {
		pdf.SetXY(marginL, y)
		pdf.SetFont("Helvetica", "", 8.2)
		pdf.SetTextColor(colorMuted[0], colorMuted[1], colorMuted[2])
		pdf.CellFormat(26, 5.0, enc(leftMeta[i][0]), "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "B", 8.5)
		pdf.SetTextColor(colorObsidian[0], colorObsidian[1], colorObsidian[2])
		pdf.CellFormat(colW-28, 5.0, enc(": "+leftMeta[i][1]), "", 0, "L", false, 0, "")

		pdf.SetXY(marginL+colW+2, y)
		pdf.SetFont("Helvetica", "", 8.2)
		pdf.SetTextColor(colorMuted[0], colorMuted[1], colorMuted[2])
		pdf.CellFormat(26, 5.0, enc(rightMeta[i][0]), "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "B", 8.5)
		pdf.SetTextColor(colorObsidian[0], colorObsidian[1], colorObsidian[2])
		pdf.CellFormat(colW-28, 5.0, enc(": "+rightMeta[i][1]), "", 0, "L", false, 0, "")
		y += 5.2
	}

	y += 2.5
	// Strip Ringkasan Kehadiran Cut-off
	pdf.SetFillColor(colorSubtle[0], colorSubtle[1], colorSubtle[2])
	pdf.SetDrawColor(colorLine[0], colorLine[1], colorLine[2])
	pdf.SetLineWidth(0.25)
	pdf.Rect(marginL, y, usableW, 11.5, "DF")

	pdf.SetXY(marginL+3, y+1.5)
	pdf.SetFont("Helvetica", "B", 7.5)
	pdf.SetTextColor(colorMuted[0], colorMuted[1], colorMuted[2])
	pdf.CellFormat(usableW-6, 4.0, enc("RINGKASAN KEHADIRAN (Cut-off: "+p.CutoffRange+")"), "", 1, "L", false, 0, "")
	pdf.SetX(marginL + 3)
	pdf.SetFont("Helvetica", "", 8.2)
	pdf.SetTextColor(colorObsidian[0], colorObsidian[1], colorObsidian[2])
	attSummary := fmt.Sprintf("Hari Kerja: %d  |  Hadir: %d  |  Cuti/Sakit: %g  |  Unpaid: %g  |  Alpa: %d  |  Lembur: %.2f jam pengali",
		p.WorkingDays, p.PresentDays, p.PaidLeaveDays, p.UnpaidLeaveDays, p.AbsentDays, p.OvertimeHours)
	pdf.CellFormat(usableW-6, 4.5, enc(attSummary), "", 1, "L", false, 0, "")

	y += 15.0

	// Tabel 2 Kolom: PENDAPATAN vs POTONGAN
	gap := 5.0
	halfW := (usableW - gap) / 2.0
	rightX := marginL + halfW + gap

	ensureSpace := func(need float64) bool {
		if y+need <= bottomLimit {
			return false
		}
		pdf.AddPage()
		drawTopBar()
		y = marginT
		return true
	}

	drawItemsHeader := func() {
		pdf.SetFillColor(colorObsidian[0], colorObsidian[1], colorObsidian[2])
		pdf.SetTextColor(colorWhite[0], colorWhite[1], colorWhite[2])
		pdf.SetFont("Helvetica", "B", 8.2)
		pdf.SetXY(marginL, y)
		pdf.CellFormat(halfW, 7.0, enc("  PENDAPATAN (EARNINGS)"), "", 0, "L", true, 0, "")
		pdf.SetXY(rightX, y)
		pdf.CellFormat(halfW, 7.0, enc("  POTONGAN (DEDUCTIONS)"), "", 0, "L", true, 0, "")
		y += 7.5
	}

	drawItemsHeader()

	maxRows := max(len(p.Earnings), len(p.Deductions), 1)

	pdf.SetDrawColor(colorLine[0], colorLine[1], colorLine[2])
	pdf.SetLineWidth(0.2)
	for i := range maxRows {
		rowH := 6.2
		if ensureSpace(rowH + 8.0) {
			drawItemsHeader()
			pdf.SetDrawColor(colorLine[0], colorLine[1], colorLine[2])
			pdf.SetLineWidth(0.2)
		}
		if i%2 == 1 {
			pdf.SetFillColor(colorZebra[0], colorZebra[1], colorZebra[2])
			pdf.Rect(marginL, y, halfW, rowH, "F")
			pdf.Rect(rightX, y, halfW, rowH, "F")
		}
		if i < len(p.Earnings) {
			it := p.Earnings[i]
			pdf.SetXY(marginL+2, y+0.6)
			pdf.SetFont("Helvetica", "", 8.3)
			pdf.SetTextColor(colorObsidian[0], colorObsidian[1], colorObsidian[2])
			pdf.CellFormat(halfW-30, 5.0, enc(truncatePDF(it.Name, 34)), "", 0, "L", false, 0, "")
			pdf.SetFont("Courier", "", 8.3)
			pdf.CellFormat(26, 5.0, enc(FormatIDR(it.Amount)), "", 0, "R", false, 0, "")
		}
		if i < len(p.Deductions) {
			it := p.Deductions[i]
			pdf.SetXY(rightX+2, y+0.6)
			pdf.SetFont("Helvetica", "", 8.3)
			pdf.SetTextColor(colorObsidian[0], colorObsidian[1], colorObsidian[2])
			pdf.CellFormat(halfW-30, 5.0, enc(truncatePDF(it.Name, 34)), "", 0, "L", false, 0, "")
			pdf.SetFont("Courier", "", 8.3)
			pdf.CellFormat(26, 5.0, enc(FormatIDR(it.Amount)), "", 0, "R", false, 0, "")
		}
		y += rowH
		pdf.Line(marginL, y, marginL+halfW, y)
		pdf.Line(rightX, y, rightX+halfW, y)
	}

	// Baris Total Pendapatan & Total Potongan
	ensureSpace(10.0)
	y += 1.0
	pdf.SetFillColor(colorTotalBg[0], colorTotalBg[1], colorTotalBg[2])
	pdf.Rect(marginL, y, halfW, 7.2, "F")
	pdf.Rect(rightX, y, halfW, 7.2, "F")

	pdf.SetXY(marginL+2, y+1.1)
	pdf.SetFont("Helvetica", "B", 8.5)
	pdf.SetTextColor(colorObsidian[0], colorObsidian[1], colorObsidian[2])
	pdf.CellFormat(halfW-32, 5.0, enc("TOTAL PENDAPATAN"), "", 0, "L", false, 0, "")
	pdf.SetFont("Courier", "B", 8.6)
	pdf.CellFormat(28, 5.0, enc(FormatIDR(p.TotalEarnings)), "", 0, "R", false, 0, "")

	pdf.SetXY(rightX+2, y+1.1)
	pdf.SetFont("Helvetica", "B", 8.5)
	pdf.CellFormat(halfW-32, 5.0, enc("TOTAL POTONGAN"), "", 0, "L", false, 0, "")
	pdf.SetFont("Courier", "B", 8.6)
	pdf.CellFormat(28, 5.0, enc(FormatIDR(p.TotalDeductions)), "", 0, "R", false, 0, "")
	y += 11.0

	// Kotak Take Home Pay + Terbilang (tinggi dinamis agar teks panjang tidak meluap keluar kotak)
	terbilangText := enc("Terbilang: " + TerbilangRupiah(p.NetTakeHomePay))
	pdf.SetFont("Helvetica", "I", 8.0)
	tbLines := pdf.SplitLines([]byte(terbilangText), usableW-8)
	thpBoxH := max(18.0, 12.5+float64(max(len(tbLines), 1))*4.0)
	ensureSpace(thpBoxH + 4.0)

	pdf.SetFillColor(colorEmeraldSoft[0], colorEmeraldSoft[1], colorEmeraldSoft[2])
	pdf.SetDrawColor(colorEmeraldLine[0], colorEmeraldLine[1], colorEmeraldLine[2])
	pdf.SetLineWidth(0.45)
	pdf.Rect(marginL, y, usableW, thpBoxH, "DF")

	pdf.SetXY(marginL+4, y+3.0)
	pdf.SetFont("Helvetica", "B", 9.5)
	pdf.SetTextColor(colorEmeraldDark[0], colorEmeraldDark[1], colorEmeraldDark[2])
	pdf.CellFormat(usableW*0.58, 6.0, enc("GAJI BERSIH DITERIMA (TAKE HOME PAY)"), "", 0, "L", false, 0, "")
	pdf.SetFont("Courier", "B", 13.0)
	pdf.CellFormat(usableW*0.42-8, 6.0, enc(FormatIDR(p.NetTakeHomePay)), "", 1, "R", false, 0, "")

	pdf.SetXY(marginL+4, y+10.5)
	pdf.SetFont("Helvetica", "I", 8.0)
	pdf.SetTextColor(colorMuted[0], colorMuted[1], colorMuted[2])
	pdf.MultiCell(usableW-8, 4.0, terbilangText, "", "L", false)
	y += thpBoxH + 4.0

	// Blok Informasional: Iuran Ditanggung Perusahaan (tidak memotong THP)
	if len(p.CompanyItems) > 0 {
		ensureSpace(12.0)
		pdf.SetXY(marginL, y)
		pdf.SetFont("Helvetica", "B", 7.8)
		pdf.SetTextColor(colorMuted[0], colorMuted[1], colorMuted[2])
		pdf.CellFormat(usableW, 4.8, enc("MANFAAT & IURAN DITANGGUNG PERUSAHAAN (TIDAK MEMOTONG TAKE HOME PAY)"), "", 1, "L", false, 0, "")
		y = pdf.GetY() + 0.5
		pdf.SetDrawColor(colorLine[0], colorLine[1], colorLine[2])
		pdf.SetLineWidth(0.2)
		for _, ci := range p.CompanyItems {
			ensureSpace(6.0)
			pdf.SetXY(marginL+2, y)
			pdf.SetFont("Helvetica", "", 7.8)
			pdf.SetTextColor(colorMuted[0], colorMuted[1], colorMuted[2])
			pdf.CellFormat(usableW-36, 4.8, enc(ci.Name), "", 0, "L", false, 0, "")
			pdf.SetFont("Courier", "", 7.8)
			pdf.CellFormat(32, 4.8, enc(FormatIDR(ci.Amount)), "", 1, "R", false, 0, "")
			y = pdf.GetY()
		}
		y += 4.0
	}

	// Footer Kerahasiaan & Verification Hash
	ensureSpace(18.0)
	pdf.SetDrawColor(colorLine[0], colorLine[1], colorLine[2])
	pdf.SetLineWidth(0.3)
	pdf.Line(marginL, y, pageW-marginR, y)
	y += 3.0

	pdf.SetXY(marginL, y)
	pdf.SetFont("Helvetica", "", 7.4)
	pdf.SetTextColor(colorFaint[0], colorFaint[1], colorFaint[2])
	note := "Dokumen ini diterbitkan secara elektronik oleh sistem Ranah HRIS dan bersifat RAHASIA (CONFIDENTIAL — UU No. 27/2022 UU PDP). Tidak memerlukan tanda tangan basah."
	pdf.MultiCell(usableW, 3.8, enc(note), "", "L", false)
	pdf.SetX(marginL)
	pdf.SetFont("Courier", "", 7.2)
	ref := p.VerificationRef
	if ref == "" {
		ref = p.PayslipNumber
	}
	pdf.CellFormat(usableW, 4.2, enc(fmt.Sprintf("Ref Verifikasi: %s  |  Dicetak: %s", ref, formatWIB(p.PrintedAt))), "", 1, "L", false, 0, "")

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func truncatePDF(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-3]) + "..."
}
