package domain

import (
	"math"
	"math/big"
)

// RoundRatToRupiah membulatkan bilangan rasional eksak ke satuan Rupiah bulat (round half-up).
// Menghindari seluruh galat pembulatan IEEE-754 float64 pada kalkulasi payroll.
func RoundRatToRupiah(r *big.Rat) int64 {
	if r == nil || r.Sign() == 0 {
		return 0
	}
	neg := r.Sign() < 0
	abs := new(big.Rat).Abs(r)
	num := new(big.Int).Set(abs.Num())
	den := new(big.Int).Set(abs.Denom())
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	// half-up: 2*rem >= den
	rem2 := new(big.Int).Lsh(rem, 1)
	if rem2.Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	v := q.Int64()
	if neg {
		return -v
	}
	return v
}

// Decimal4ToRat mengonversi nilai persentase/tarif hingga 4 angka desimal (NUMERIC(15,4)) ke big.Rat eksak.
func Decimal4ToRat(v float64) *big.Rat {
	scaled := int64(math.Round(v * 10000.0))
	return big.NewRat(scaled, 10000)
}

// MulPercent menghitung RoundHalfUp(base * pct / 100) secara eksak.
// Contoh: MulPercent(10_000_000, 3.7) == 370_000.
func MulPercent(base int64, pct float64) int64 {
	if base == 0 || pct == 0 {
		return 0
	}
	scaledPct := int64(math.Round(pct * 10000.0))
	r := new(big.Rat).Mul(big.NewRat(base, 1), big.NewRat(scaledPct, 1000000))
	return RoundRatToRupiah(r)
}

// MulRatio menghitung RoundHalfUp(base * num / den) secara eksak (untuk prorata hari kerja).
func MulRatio(base, num, den int64) int64 {
	if base == 0 || num == 0 || den <= 0 {
		return 0
	}
	r := new(big.Rat).Mul(big.NewRat(base, 1), big.NewRat(num, den))
	return RoundRatToRupiah(r)
}

// MulDecimal2 menghitung RoundHalfUp(base * factor) untuk faktor 2 desimal (mis. unpaidLeaveDays = 1.50).
func MulDecimal2(base int64, factor float64) int64 {
	if base == 0 || factor == 0 {
		return 0
	}
	scaled := int64(math.Round(factor * 100.0))
	r := new(big.Rat).Mul(big.NewRat(base, 1), big.NewRat(scaled, 100))
	return RoundRatToRupiah(r)
}

// OvertimePP35Rupiah menghitung upah lembur resmi PP No. 35 Tahun 2021:
// RoundHalfUp((fixedWage / 173) * multiplierHours).
func OvertimePP35Rupiah(fixedWage int64, multiplierHours float64) int64 {
	if fixedWage <= 0 || multiplierHours <= 0 {
		return 0
	}
	scaledHrs := int64(math.Round(multiplierHours * 100.0))
	// (fixedWage * scaledHrs) / (173 * 100)
	r := new(big.Rat).Mul(big.NewRat(fixedWage, 173), big.NewRat(scaledHrs, 100))
	return RoundRatToRupiah(r)
}

// ProrataDeduction menghitung potongan prorata untuk unpaid/alpa:
// RoundHalfUp(fixedWage * days / workingDays).
func ProrataDeduction(fixedWage int64, days float64, workingDays int) int64 {
	if fixedWage <= 0 || days <= 0 || workingDays <= 0 {
		return 0
	}
	scaledDays := int64(math.Round(days * 100.0))
	r := new(big.Rat).Mul(big.NewRat(fixedWage, int64(workingDays)), big.NewRat(scaledDays, 100))
	return RoundRatToRupiah(r)
}
