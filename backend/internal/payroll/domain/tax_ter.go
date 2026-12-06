package domain

import (
	"fmt"
	"math"
	"math/big"
	"strings"
)

type terBracket struct {
	MaxGross int64   // 0 berarti tak terbatas (> batas sebelumnya)
	RatePct  float64 // dalam persen, mis. 0.25 = 0.25%, 5.0 = 5%
}

// Lampiran PP No. 58 Tahun 2023 / PMK 168/2023 — Tarif Efektif Bulanan (TER) Kategori A (TK/0, TK/1, K/0).
var terCatA = []terBracket{
	{5_400_000, 0.00},
	{5_650_000, 0.25},
	{5_950_000, 0.50},
	{6_300_000, 0.75},
	{6_750_000, 1.00},
	{7_500_000, 1.25},
	{8_550_000, 1.50},
	{9_650_000, 1.75},
	{10_050_000, 2.00},
	{10_350_000, 2.25},
	{10_700_000, 2.50},
	{11_050_000, 3.00},
	{11_600_000, 3.50},
	{12_500_000, 4.00},
	{13_750_000, 5.00},
	{15_100_000, 6.00},
	{16_950_000, 7.00},
	{19_750_000, 8.00},
	{24_150_000, 9.00},
	{26_450_000, 10.00},
	{28_000_000, 11.00},
	{30_050_000, 12.00},
	{32_400_000, 13.00},
	{35_400_000, 14.00},
	{39_100_000, 15.00},
	{43_850_000, 16.00},
	{47_800_000, 17.00},
	{51_400_000, 18.00},
	{56_300_000, 19.00},
	{62_200_000, 20.00},
	{68_600_000, 21.00},
	{77_500_000, 22.00},
	{89_000_000, 23.00},
	{103_000_000, 24.00},
	{125_000_000, 25.00},
	{157_000_000, 26.00},
	{206_000_000, 27.00},
	{337_000_000, 28.00},
	{454_000_000, 29.00},
	{550_000_000, 30.00},
	{695_000_000, 31.00},
	{910_000_000, 32.00},
	{1_400_000_000, 33.00},
	{0, 34.00},
}

// Lampiran PP No. 58 Tahun 2023 — TER Bulanan Kategori B (TK/2, TK/3, K/1, K/2).
var terCatB = []terBracket{
	{6_200_000, 0.00},
	{6_500_000, 0.25},
	{6_850_000, 0.50},
	{7_300_000, 0.75},
	{9_200_000, 1.00},
	{10_750_000, 1.50},
	{11_250_000, 2.00},
	{11_600_000, 2.50},
	{12_600_000, 3.00},
	{13_600_000, 4.00},
	{14_950_000, 5.00},
	{16_400_000, 6.00},
	{18_450_000, 7.00},
	{21_850_000, 8.00},
	{26_000_000, 9.00},
	{27_700_000, 10.00},
	{29_350_000, 11.00},
	{31_450_000, 12.00},
	{33_950_000, 13.00},
	{37_100_000, 14.00},
	{41_100_000, 15.00},
	{45_800_000, 16.00},
	{49_500_000, 17.00},
	{53_800_000, 18.00},
	{58_500_000, 19.00},
	{64_000_000, 20.00},
	{71_000_000, 21.00},
	{80_000_000, 22.00},
	{93_000_000, 23.00},
	{109_000_000, 24.00},
	{129_000_000, 25.00},
	{163_000_000, 26.00},
	{211_000_000, 27.00},
	{374_000_000, 28.00},
	{459_000_000, 29.00},
	{555_000_000, 30.00},
	{704_000_000, 31.00},
	{957_000_000, 32.00},
	{1_405_000_000, 33.00},
	{0, 34.00},
}

// Lampiran PP No. 58 Tahun 2023 — TER Bulanan Kategori C (K/3).
var terCatC = []terBracket{
	{6_600_000, 0.00},
	{6_950_000, 0.25},
	{7_350_000, 0.50},
	{7_800_000, 0.75},
	{8_850_000, 1.00},
	{9_800_000, 1.25},
	{10_950_000, 1.50},
	{11_200_000, 1.75},
	{12_050_000, 2.00},
	{12_950_000, 3.00},
	{14_150_000, 4.00},
	{15_550_000, 5.00},
	{17_050_000, 6.00},
	{19_500_000, 7.00},
	{22_700_000, 8.00},
	{26_600_000, 9.00},
	{28_100_000, 10.00},
	{30_100_000, 11.00},
	{32_600_000, 12.00},
	{35_400_000, 13.00},
	{38_900_000, 14.00},
	{43_000_000, 15.00},
	{47_400_000, 16.00},
	{51_200_000, 17.00},
	{55_800_000, 18.00},
	{60_400_000, 19.00},
	{66_700_000, 20.00},
	{74_500_000, 21.00},
	{83_200_000, 22.00},
	{95_600_000, 23.00},
	{110_000_000, 24.00},
	{134_000_000, 25.00},
	{169_000_000, 26.00},
	{221_000_000, 27.00},
	{390_000_000, 28.00},
	{463_000_000, 29.00},
	{561_000_000, 30.00},
	{709_000_000, 31.00},
	{965_000_000, 32.00},
	{1_419_000_000, 33.00},
	{0, 34.00},
}

// TERCategory memetakan status PTKP karyawan ke Kategori TER (A, B, atau C) sesuai PP 58/2023.
func TERCategory(ptkp string) string {
	switch strings.ToUpper(strings.TrimSpace(ptkp)) {
	case "TK/2", "TK/3", "K/1", "K/2", "HB/2", "HB/3":
		return "B"
	case "K/3":
		return "C"
	default:
		return "A" // TK/0, TK/1, K/0, HB/0, HB/1
	}
}

// PTKPAnnual mengembalikan nilai PTKP tahunan (Rupiah) sesuai PMK 101/2016 & UU HPP.
func PTKPAnnual(ptkp string) int64 {
	switch strings.ToUpper(strings.TrimSpace(ptkp)) {
	case "TK/1", "K/0", "HB/1":
		return 58_500_000
	case "TK/2", "K/1", "HB/2":
		return 63_000_000
	case "TK/3", "K/2", "HB/3":
		return 67_500_000
	case "K/3":
		return 72_000_000
	default:
		return 54_000_000 // TK/0, HB/0
	}
}

func terTableForCategory(cat string) []terBracket {
	switch cat {
	case "B":
		return terCatB
	case "C":
		return terCatC
	default:
		return terCatA
	}
}

// TERRatePct mengembalikan tarif efektif bulanan (%) berdasarkan status PTKP dan penghasilan bruto kena pajak.
func TERRatePct(ptkp string, taxableGross int64) (string, float64) {
	cat := TERCategory(ptkp)
	if taxableGross <= 0 {
		return cat, 0
	}
	tbl := terTableForCategory(cat)
	for _, b := range tbl {
		if b.MaxGross == 0 || taxableGross <= b.MaxGross {
			return cat, b.RatePct
		}
	}
	return cat, 34.0
}

// CalculateMonthlyTER menghitung PPh 21 bulanan (Jan-Nov) sesuai PP 58/2023.
func CalculateMonthlyTER(ptkp string, taxableGross int64) (tax int64, cat string, ratePct float64) {
	cat, ratePct = TERRatePct(ptkp, taxableGross)
	if taxableGross <= 0 || ratePct == 0 {
		return 0, cat, ratePct
	}
	return MulPercent(taxableGross, ratePct), cat, ratePct
}

// CalculatePasal17Annual menghitung PPh 21 terutang setahun sesuai Pasal 17 UU HPP (digunakan pada masa pajak Desember).
func CalculatePasal17Annual(ptkp string, annualGross, annualPensionEmp int64, monthsWorked int) int64 {
	if annualGross <= 0 {
		return 0
	}
	if monthsWorked <= 0 {
		monthsWorked = 1
	}
	if monthsWorked > 12 {
		monthsWorked = 12
	}
	// Biaya jabatan: 5% dari bruto setahun, maksimal Rp 500.000/bulan (Rp 6.000.000/tahun).
	biayaJabatan := MulPercent(annualGross, 5.0)
	maxBJ := int64(monthsWorked) * 500_000
	if biayaJabatan > maxBJ {
		biayaJabatan = maxBJ
	}
	netto := annualGross - biayaJabatan - annualPensionEmp
	pkp := netto - PTKPAnnual(ptkp)
	if pkp <= 0 {
		return 0
	}
	// PKP dibulatkan ke bawah ke ribuan penuh (UU PPh).
	pkp = (pkp / 1000) * 1000
	if pkp <= 0 {
		return 0
	}

	type tier struct {
		cap  int64
		rate float64
	}
	tiers := []tier{
		{60_000_000, 5.0},
		{190_000_000, 15.0},   // 60jt - 250jt
		{250_000_000, 25.0},   // 250jt - 500jt
		{4_500_000_000, 30.0}, // 500jt - 5M
		{0, 35.0},             // > 5M
	}
	rem := pkp
	var total int64
	for _, t := range tiers {
		if rem <= 0 {
			break
		}
		slice := rem
		if t.cap > 0 && slice > t.cap {
			slice = t.cap
		}
		total += MulPercent(slice, t.rate)
		rem -= slice
	}
	return total
}

// PriorYearTaxSummary merangkum data periode LOCKED Jan-Nov untuk hitung ulang Desember Pasal 17.
type PriorYearTaxSummary struct {
	LockedMonths     int
	TotalTaxable     int64
	TotalPensionEmp  int64 // JHT + JP karyawan Jan-Nov
	TotalPPh21Paid   int64
}

type PPh21Result struct {
	TaxAmount    int64
	TaxAllowance int64 // > 0 hanya pada metode GROSS_UP
	Note         string
}

// ComputePPh21 menghitung PPh 21 bulanan (TER Jan-Nov atau rekonsiliasi Pasal 17 masa pajak terakhir:
// Desember maupun bulan resign tengah tahun sesuai PMK 168/2023) untuk metode GROSS, GROSS_UP, dan NET.
// Nilai TaxAmount dapat negatif pada masa pajak terakhir jika terdapat Lebih Bayar PPh 21.
func ComputePPh21(ptkp, taxMethod string, baseTaxableGross, currentPensionEmp int64, isFinalPeriod bool, ytd PriorYearTaxSummary) PPh21Result {
	if baseTaxableGross < 0 {
		baseTaxableGross = 0
	}
	if baseTaxableGross == 0 && !(isFinalPeriod && ytd.TotalPPh21Paid > 0) {
		return PPh21Result{Note: "Penghasilan bruto kena pajak <= 0"}
	}

	calcRaw := func(gross int64) (int64, string) {
		if isFinalPeriod {
			annualGross := ytd.TotalTaxable + gross
			annualPension := ytd.TotalPensionEmp + currentPensionEmp
			months := ytd.LockedMonths + 1
			annualTax := CalculatePasal17Annual(ptkp, annualGross, annualPension, months)
			finalTax := annualTax - ytd.TotalPPh21Paid
			return finalTax, fmt.Sprintf("Rekonsiliasi Pasal 17 Masa Terakhir (%d bln, PTKP %s)", months, ptkp)
		}
		tax, cat, rate := CalculateMonthlyTER(ptkp, gross)
		return tax, fmt.Sprintf("TER Kat. %s (%.2f%%, PTKP %s)", cat, rate, ptkp)
	}

	switch strings.ToUpper(strings.TrimSpace(taxMethod)) {
	case TaxMethodGrossUp:
		if !isFinalPeriod {
			// Solver analitik eksak per lapisan TER: cari T terkecil sehingga CalculateMonthlyTER(ptkp, base + T) == T.
			cat := TERCategory(ptkp)
			tbl := terTableForCategory(cat)
			for _, b := range tbl {
				if b.RatePct == 0 {
					if t, c, r := CalculateMonthlyTER(ptkp, baseTaxableGross); t == 0 {
						return PPh21Result{
							TaxAmount:    0,
							TaxAllowance: 0,
							Note:         fmt.Sprintf("Gross-Up | TER Kat. %s (%.2f%%, PTKP %s)", c, r, ptkp),
						}
					}
					continue
				}
				scaledPct := int64(math.Round(b.RatePct * 10000.0))
				den := 1_000_000 - scaledPct
				if den <= 0 {
					continue
				}
				rat := new(big.Rat).Mul(big.NewRat(baseTaxableGross, 1), big.NewRat(scaledPct, den))
				tCand := RoundRatToRupiah(rat)
				for delta := int64(-2); delta <= 2; delta++ {
					tTry := tCand + delta
					if tTry < 0 {
						continue
					}
					if tax, c, r := CalculateMonthlyTER(ptkp, baseTaxableGross+tTry); tax == tTry {
						return PPh21Result{
							TaxAmount:    tax,
							TaxAllowance: tTry,
							Note:         fmt.Sprintf("Gross-Up | TER Kat. %s (%.2f%%, PTKP %s)", c, r, ptkp),
						}
					}
				}
			}
		}

		// Masa pajak terakhir (Pasal 17): binary search eksak (Discrete IVT menjamin f(T)=calcRaw(base+T)-T == 0).
		t0, note0 := calcRaw(baseTaxableGross)
		if t0 <= 0 {
			return PPh21Result{
				TaxAmount:    t0,
				TaxAllowance: 0,
				Note:         "Gross-Up | " + note0,
			}
		}
		lo := int64(0)
		hi := t0*2 + 10_000
		for {
			th, _ := calcRaw(baseTaxableGross + hi)
			if th-hi <= 0 {
				break
			}
			hi *= 2
		}
		for lo <= hi {
			mid := lo + (hi-lo)/2
			tm, nm := calcRaw(baseTaxableGross + mid)
			diff := tm - mid
			if diff == 0 {
				return PPh21Result{
					TaxAmount:    tm,
					TaxAllowance: mid,
					Note:         "Gross-Up | " + nm,
				}
			}
			if diff > 0 {
				lo = mid + 1
			} else {
				hi = mid - 1
			}
		}
		finalTax, finalNote := calcRaw(baseTaxableGross + lo)
		return PPh21Result{
			TaxAmount:    finalTax,
			TaxAllowance: finalTax,
			Note:         "Gross-Up | " + finalNote,
		}

	case TaxMethodNet:
		tax, note := calcRaw(baseTaxableGross)
		return PPh21Result{
			TaxAmount:    tax,
			TaxAllowance: 0,
			Note:         "Net (Ditanggung Perusahaan) | " + note,
		}

	default: // GROSS
		tax, note := calcRaw(baseTaxableGross)
		return PPh21Result{
			TaxAmount:    tax,
			TaxAllowance: 0,
			Note:         "Gross | " + note,
		}
	}
}
