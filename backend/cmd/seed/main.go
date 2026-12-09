package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/config"
	"hris/internal/rbac"
	"hris/internal/security"
	"hris/internal/store"
	"hris/migrations"
)

const devFallbackPassword = "Password_123"

type officeSpec struct {
	Code, Name, Address, Timezone string
	Lat, Lng                      float64
	Radius                        int
}

var seededOffices = []officeSpec{
	{
		Code: "HQ-JKT", Name: "Kantor Pusat Jakarta",
		Address: "Jl. Jenderal Sudirman Kav. 52-53, SCBD, Jakarta Selatan",
		Lat: -6.224628, Lng: 106.809641, Radius: 150, Timezone: "Asia/Jakarta",
	},
	{
		Code: "BR-BDG", Name: "Kantor Cabang Bandung",
		Address: "Jl. Asia Afrika No. 65, Braga, Bandung",
		Lat: -6.921857, Lng: 107.609583, Radius: 120, Timezone: "Asia/Jakarta",
	},
	{
		Code: "BR-SBY", Name: "Kantor Cabang Surabaya",
		Address: "Jl. Tunjungan No. 88, Genteng, Surabaya",
		Lat: -7.257472, Lng: 112.737827, Radius: 120, Timezone: "Asia/Jakarta",
	},
}

func main() {
	allowNonDev := flag.Bool("allow-non-dev", false, "izinkan menjalankan seeder di luar APP_ENV=development/local")
	resetDB := flag.Bool("reset", false, "hapus seluruh schema public dan isi ulang dari awal (khusus development/local)")
	demoMode := flag.Bool("demo-mode", false, "nonaktifkan kewajiban 2FA pada role bawaan agar akun demo publik dapat langsung dicoba 1-klik (jangan dipakai di produksi nyata)")
	flag.Parse()
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))
	if err := run(*allowNonDev, *resetDB, *demoMode); err != nil {
		slog.Error("seeder gagal", "err", err)
		os.Exit(1)
	}
}

func run(allowNonDev, resetDB, demoMode bool) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.Env != "development" && cfg.Env != "local" && !allowNonDev {
		return fmt.Errorf("seeder ditolak pada APP_ENV=%s (hanya untuk development/local; gunakan --allow-non-dev jika benar-benar disengaja)", cfg.Env)
	}
	if resetDB && cfg.Env != "development" && cfg.Env != "local" {
		return fmt.Errorf("--reset hanya diizinkan pada APP_ENV=development/local (saat ini: %s)", cfg.Env)
	}
	seedPass := os.Getenv("SEED_PASSWORD")
	if seedPass == "" {
		if cfg.Env != "development" && cfg.Env != "local" {
			return fmt.Errorf("SEED_PASSWORD wajib diisi pada APP_ENV=%s", cfg.Env)
		}
		seedPass = devFallbackPassword
	}
	if err := security.ValidatePasswordPolicy(seedPass); err != nil {
		return fmt.Errorf("SEED_PASSWORD tidak memenuhi kebijakan password: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	slog.Info("menghubungkan ke database...")
	pool, err := store.ConnectWithPool(ctx, cfg.DatabaseURL, cfg.DBMinConns, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()

	if resetDB {
		slog.Info("mereset schema public database...")
		if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
			return fmt.Errorf("reset schema: %w", err)
		}
	}

	if err := store.Migrate(ctx, pool, migrations.FS); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if err := rbac.Seed(ctx, pool); err != nil {
		return fmt.Errorf("rbac seed: %w", err)
	}

	if demoMode {
		// Khusus lingkungan demo publik (mis. portfolio Vercel + Neon) agar reviewer tidak terblokir QR TOTP.
		if _, err := pool.Exec(ctx, `UPDATE roles SET requires_2fa = false, updated_at = NOW() WHERE is_system = true`); err != nil {
			return fmt.Errorf("demo-mode update roles: %w", err)
		}
		slog.Warn("DEMO MODE AKTIF: kewajiban 2FA pada role bawaan dinonaktifkan untuk kemudahan uji coba demo")
	}

	cipher, err := security.NewCipherWithBlindKey(cfg.EncryptionKeys, cfg.EncryptionCurrent, cfg.BlindIndexKey)
	if err != nil {
		return fmt.Errorf("init cipher: %w", err)
	}
	passwordHash, err := security.HashPassword(seedPass)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	// 1. Ambil map role_code -> role_id
	roles, err := loadRoles(ctx, pool)
	if err != nil {
		return err
	}

	// 2. Seed Master Organisasi (6 Departemen, 12 Jabatan, 3 Lokasi Kantor Indonesia)
	deptIDs, err := seedDepartments(ctx, pool)
	if err != nil {
		return err
	}
	posIDs, err := seedPositions(ctx, pool)
	if err != nil {
		return err
	}
	officeIDs, err := seedOffices(ctx, pool)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	twoMonthsAgo := now.AddDate(0, -2, 0).Format("2006-01-02")
	sixMonthsAgo := now.AddDate(0, -6, 0).Format("2006-01-02")
	pkwtNearExpiry := now.AddDate(0, 0, 45).Format("2006-01-02")
	pkwtNextYear := now.AddDate(0, 9, 0).Format("2006-01-02")

	// 3. Seed Pengguna & 15 Karyawan Realistis (PT Ranah Nusantara Teknologi)
	// Seluruh NIK 16 digit (format Dukcapil RI: perempuan DD+40), NPWP 15 digit murni,
	// rekening bank, PTKP selaras status pernikahan, dan nomor BPJS Kesehatan/TK valid terhadap validasi domain.
	type userEmpSeed struct {
		Email          string
		PersonalEmail  string
		FullName       string
		RoleCode       string
		EmpCode        string // kosong = akun sistem saja
		Status         string // default ACTIVE
		ResignDate     string
		NIK            string
		Phone          string
		Gender         string
		Marital        string
		BirthDate      string
		JoinDate       string
		DeptCode       string
		PosCode        string
		PrevPosCode    string // opsional: untuk riwayat promosi
		PromoteDate    string
		OfficeCode     string
		ManagerEmpCode string
		EmpType        string
		EndDate        string
		Address        string
		EmergencyName  string
		EmergencyPhone string
		BankName       string
		BankCode       string
		AccountNo      string
		NPWP           string
		PTKP           string
		TaxMethod      string
		BPJSKes        string
		BPJSKet        string
	}

	seeds := []userEmpSeed{
		// Akun Demo Super Admin (selalu ada agar login demo 1-klik konsisten)
		{
			Email:    "admin@ranah.id",
			FullName: "Administrator Ranah",
			RoleCode: "SUPER_ADMIN",
		},
		// 1. Direksi
		{
			Email:          "direktur@ranah.id",
			PersonalEmail:  "hendra.wijaya.id@gmail.com",
			FullName:       "Hendra Wijaya",
			RoleCode:       "DIRECTOR",
			EmpCode:        "EMP00001",
			NIK:            "3174011508800001", // L, 15-08-1980, Jakarta Selatan
			Phone:          "08111800101",
			Gender:         "MALE",
			Marital:        "MARRIED",
			BirthDate:      "1980-08-15",
			JoinDate:       "2021-01-04",
			DeptCode:       "EXEC",
			PosCode:        "DIR",
			OfficeCode:     "HQ-JKT",
			EmpType:        "PERMANENT",
			Address:        "Jl. Kemang Raya No. 12, Mampang Prapatan, Jakarta Selatan",
			EmergencyName:  "Ratna Wijaya",
			EmergencyPhone: "08111800199",
			BankName:       "Bank Central Asia (BCA)",
			BankCode:       "014",
			AccountNo:      "5410112233",
			NPWP:           "092541001001000",
			PTKP:           "K/2",
			TaxMethod:      "GROSS_UP",
			BPJSKes:        "0001800100001",
			BPJSKet:        "19018001001",
		},
		// 2. HR Manager
		{
			Email:          "hr@ranah.id",
			PersonalEmail:  "nadia.kusuma88@gmail.com",
			FullName:       "Nadia Kusuma",
			RoleCode:       "HR",
			EmpCode:        "EMP00002",
			NIK:            "3174026005880002", // P (20+40=60), 20-05-1988, Jakarta Selatan
			Phone:          "08121800102",
			Gender:         "FEMALE",
			Marital:        "MARRIED",
			BirthDate:      "1988-05-20",
			JoinDate:       "2021-03-01",
			DeptCode:       "HRD",
			PosCode:        "HRM",
			OfficeCode:     "HQ-JKT",
			ManagerEmpCode: "EMP00001",
			EmpType:        "PERMANENT",
			Address:        "Jl. Tebet Barat Dalam IV No. 28, Tebet, Jakarta Selatan",
			EmergencyName:  "Bima Kusuma",
			EmergencyPhone: "08121800198",
			BankName:       "Bank Mandiri",
			BankCode:       "008",
			AccountNo:      "1240008811223",
			NPWP:           "341122002407000",
			PTKP:           "K/1",
			TaxMethod:      "GROSS",
			BPJSKes:        "0001800100002",
			BPJSKet:        "19018001002",
		},
		// 3. Finance Manager
		{
			Email:          "finance@ranah.id",
			PersonalEmail:  "dimas.pratama.fin@gmail.com",
			FullName:       "Dimas Pratama",
			RoleCode:       "FINANCE",
			EmpCode:        "EMP00003",
			NIK:            "3174031109890003", // L, 11-09-1989
			Phone:          "08121800103",
			Gender:         "MALE",
			Marital:        "MARRIED",
			BirthDate:      "1989-09-11",
			JoinDate:       "2021-06-15",
			DeptCode:       "FIN",
			PosCode:        "FINM",
			OfficeCode:     "HQ-JKT",
			ManagerEmpCode: "EMP00001",
			EmpType:        "PERMANENT",
			Address:        "Jl. Bintaro Utama Sektor 5 No. 18, Tangerang Selatan",
			EmergencyName:  "Sari Pratama",
			EmergencyPhone: "08121800197",
			BankName:       "Bank Central Asia (BCA)",
			BankCode:       "014",
			AccountNo:      "5410223344",
			NPWP:           "412233003411000",
			PTKP:           "K/1",
			TaxMethod:      "GROSS",
			BPJSKes:        "0001800100003",
			BPJSKet:        "19018001003",
		},
		// 4. Engineering Manager
		{
			Email:          "manager@ranah.id",
			PersonalEmail:  "raka.mahendra90@gmail.com",
			FullName:       "Raka Mahendra",
			RoleCode:       "MANAGER",
			EmpCode:        "EMP00004",
			NIK:            "3174040504900004", // L, 05-04-1990
			Phone:          "08121800104",
			Gender:         "MALE",
			Marital:        "SINGLE",
			BirthDate:      "1990-04-05",
			JoinDate:       "2022-02-01",
			DeptCode:       "ENG",
			PosCode:        "EM",
			OfficeCode:     "HQ-JKT",
			ManagerEmpCode: "EMP00001",
			EmpType:        "PERMANENT",
			Address:        "Jl. Pejaten Barat II No. 19, Pasar Minggu, Jakarta Selatan",
			EmergencyName:  "Darto Mahendra",
			EmergencyPhone: "08121800196",
			BankName:       "Bank Negara Indonesia (BNI)",
			BankCode:       "009",
			AccountNo:      "0455889912",
			NPWP:           "523344004407000",
			PTKP:           "TK/0",
			TaxMethod:      "GROSS",
			BPJSKes:        "0001800100004",
			BPJSKet:        "19018001004",
		},
		// 5. Senior Software Engineer (dengan riwayat promosi SWE -> SSWE)
		{
			Email:          "budi@ranah.id",
			PersonalEmail:  "budi.santoso.dev@gmail.com",
			FullName:       "Budi Santoso",
			RoleCode:       "EMPLOYEE",
			EmpCode:        "EMP00005",
			NIK:            "3174051811950005", // L, 18-11-1995
			Phone:          "08131800105",
			Gender:         "MALE",
			Marital:        "SINGLE",
			BirthDate:      "1995-11-18",
			JoinDate:       "2023-07-03",
			DeptCode:       "ENG",
			PosCode:        "SSWE",
			PrevPosCode:    "SWE",
			PromoteDate:    "2025-07-01",
			OfficeCode:     "HQ-JKT",
			ManagerEmpCode: "EMP00004",
			EmpType:        "PERMANENT",
			Address:        "Jl. Pancoran Timur VIII No. 7, Pancoran, Jakarta Selatan",
			EmergencyName:  "Sri Santoso",
			EmergencyPhone: "08131800195",
			BankName:       "Bank Central Asia (BCA)",
			BankCode:       "014",
			AccountNo:      "5410982314",
			NPWP:           "092542943407000",
			PTKP:           "TK/0",
			TaxMethod:      "GROSS",
			BPJSKes:        "0001827364512",
			BPJSKet:        "19028374651",
		},
		// 6. HR Specialist Bandung (PKWT mendekati jatuh tempo 45 hari lagi)
		{
			Email:          "siti@ranah.id",
			PersonalEmail:  "siti.rahmawati97@gmail.com",
			FullName:       "Siti Rahmawati",
			RoleCode:       "EMPLOYEE",
			EmpCode:        "EMP00006",
			NIK:            "3273016203970006", // P (22+40=62), 22-03-1997, Bandung
			Phone:          "08131800106",
			Gender:         "FEMALE",
			Marital:        "MARRIED",
			BirthDate:      "1997-03-22",
			JoinDate:       "2024-09-02",
			DeptCode:       "HRD",
			PosCode:        "HRSP",
			OfficeCode:     "BR-BDG",
			ManagerEmpCode: "EMP00002",
			EmpType:        "PKWT",
			EndDate:        pkwtNearExpiry,
			Address:        "Jl. Dago Asri III No. 14, Coblong, Bandung",
			EmergencyName:  "Arif Rahman",
			EmergencyPhone: "08131800194",
			BankName:       "Bank Mandiri",
			BankCode:       "008",
			AccountNo:      "1300019283746",
			NPWP:           "418821049428000",
			PTKP:           "K/0",
			TaxMethod:      "GROSS_UP",
			BPJSKes:        "0002938475610",
			BPJSKet:        "21039485762",
		},
		// 7. Software Engineer (Tim Raka)
		{
			Email:          "fajar@ranah.id",
			PersonalEmail:  "fajar.nugroho94@gmail.com",
			FullName:       "Fajar Nugroho",
			RoleCode:       "EMPLOYEE",
			EmpCode:        "EMP00007",
			NIK:            "3174060902940007", // L, 09-02-1994
			Phone:          "08131800107",
			Gender:         "MALE",
			Marital:        "MARRIED",
			BirthDate:      "1994-02-09",
			JoinDate:       "2023-02-06",
			DeptCode:       "ENG",
			PosCode:        "SWE",
			OfficeCode:     "HQ-JKT",
			ManagerEmpCode: "EMP00004",
			EmpType:        "PERMANENT",
			Address:        "Jl. Kalibata Tengah No. 31, Pancoran, Jakarta Selatan",
			EmergencyName:  "Nita Nugroho",
			EmergencyPhone: "08131800193",
			BankName:       "Bank Central Asia (BCA)",
			BankCode:       "014",
			AccountNo:      "5410774422",
			NPWP:           "634455007407000",
			PTKP:           "K/1",
			TaxMethod:      "GROSS",
			BPJSKes:        "0001800100007",
			BPJSKet:        "19018001007",
		},
		// 8. Software Engineer (Status PROBATION — baru bergabung 2 bulan lalu)
		{
			Email:          "laras@ranah.id",
			PersonalEmail:  "larasati.putri00@gmail.com",
			FullName:       "Larasati Putri",
			RoleCode:       "EMPLOYEE",
			EmpCode:        "EMP00008",
			Status:         "PROBATION",
			NIK:            "3174075407000008", // P (14+40=54), 14-07-2000
			Phone:          "08151800108",
			Gender:         "FEMALE",
			Marital:        "SINGLE",
			BirthDate:      "2000-07-14",
			JoinDate:       twoMonthsAgo,
			DeptCode:       "ENG",
			PosCode:        "SWE",
			OfficeCode:     "HQ-JKT",
			ManagerEmpCode: "EMP00004",
			EmpType:        "PERMANENT",
			Address:        "Jl. Radio Dalam Raya No. 45, Kebayoran Baru, Jakarta Selatan",
			EmergencyName:  "Wibowo Santoso",
			EmergencyPhone: "08151800192",
			BankName:       "Bank Negara Indonesia (BNI)",
			BankCode:       "009",
			AccountNo:      "0887766551",
			NPWP:           "745566008407000",
			PTKP:           "TK/0",
			TaxMethod:      "GROSS",
			BPJSKes:        "0001800100008",
			BPJSKet:        "19018001008",
		},
		// 9. Product Manager (Metode Pajak NET)
		{
			Email:          "andi@ranah.id",
			PersonalEmail:  "andi.wibowo.pm@gmail.com",
			FullName:       "Andi Wibowo",
			RoleCode:       "MANAGER",
			EmpCode:        "EMP00009",
			NIK:            "3174082710870009", // L, 27-10-1987
			Phone:          "08121800109",
			Gender:         "MALE",
			Marital:        "MARRIED",
			BirthDate:      "1987-10-27",
			JoinDate:       "2022-05-09",
			DeptCode:       "PROD",
			PosCode:        "PM",
			OfficeCode:     "HQ-JKT",
			ManagerEmpCode: "EMP00001",
			EmpType:        "PERMANENT",
			Address:        "Jl. Cipete Selatan No. 9, Cilandak, Jakarta Selatan",
			EmergencyName:  "Dewi Wibowo",
			EmergencyPhone: "08121800191",
			BankName:       "Bank Mandiri",
			BankCode:       "008",
			AccountNo:      "1240005566778",
			NPWP:           "856677009407000",
			PTKP:           "K/2",
			TaxMethod:      "NET",
			BPJSKes:        "0001800100009",
			BPJSKet:        "19018001009",
		},
		// 10. UI/UX Designer Bandung (Tim Andi)
		{
			Email:          "citra@ranah.id",
			PersonalEmail:  "citra.lestari.ux@gmail.com",
			FullName:       "Citra Lestari",
			RoleCode:       "EMPLOYEE",
			EmpCode:        "EMP00010",
			NIK:            "3273024806960010", // P (08+40=48), 08-06-1996, Bandung
			Phone:          "08131800110",
			Gender:         "FEMALE",
			Marital:        "SINGLE",
			BirthDate:      "1996-06-08",
			JoinDate:       "2023-10-02",
			DeptCode:       "PROD",
			PosCode:        "UID",
			OfficeCode:     "BR-BDG",
			ManagerEmpCode: "EMP00009",
			EmpType:        "PERMANENT",
			Address:        "Jl. Ciumbuleuit No. 82, Cidadap, Bandung",
			EmergencyName:  "Hendra Lestari",
			EmergencyPhone: "08131800190",
			BankName:       "Bank Central Asia (BCA)",
			BankCode:       "014",
			AccountNo:      "7750443321",
			NPWP:           "967788010428000",
			PTKP:           "TK/0",
			TaxMethod:      "GROSS",
			BPJSKes:        "0002900100010",
			BPJSKet:        "21018001010",
		},
		// 11. Staff Finance & Accounting (Tim Dimas)
		{
			Email:          "bagus@ranah.id",
			PersonalEmail:  "bagus.setiawan93@gmail.com",
			FullName:       "Bagus Setiawan",
			RoleCode:       "EMPLOYEE",
			EmpCode:        "EMP00011",
			NIK:            "3174091904930011", // L, 19-04-1993
			Phone:          "08131800111",
			Gender:         "MALE",
			Marital:        "MARRIED",
			BirthDate:      "1993-04-19",
			JoinDate:       "2023-04-10",
			DeptCode:       "FIN",
			PosCode:        "FINA",
			OfficeCode:     "HQ-JKT",
			ManagerEmpCode: "EMP00003",
			EmpType:        "PERMANENT",
			Address:        "Jl. Raya Ragunan No. 24, Pasar Minggu, Jakarta Selatan",
			EmergencyName:  "Wulan Setiawan",
			EmergencyPhone: "08131800189",
			BankName:       "Bank Rakyat Indonesia (BRI)",
			BankCode:       "002",
			AccountNo:      "020601044558899",
			NPWP:           "178899011407000",
			PTKP:           "K/0",
			TaxMethod:      "GROSS",
			BPJSKes:        "0001800100011",
			BPJSKet:        "19018001011",
		},
		// 12. Operations Lead Surabaya
		{
			Email:          "teguh@ranah.id",
			PersonalEmail:  "teguh.prasetyo.ops@gmail.com",
			FullName:       "Teguh Prasetyo",
			RoleCode:       "MANAGER",
			EmpCode:        "EMP00012",
			NIK:            "3578012301860012", // L, 23-01-1986, Surabaya
			Phone:          "08123100112",
			Gender:         "MALE",
			Marital:        "MARRIED",
			BirthDate:      "1986-01-23",
			JoinDate:       "2022-08-01",
			DeptCode:       "OPS",
			PosCode:        "OPSL",
			OfficeCode:     "BR-SBY",
			ManagerEmpCode: "EMP00001",
			EmpType:        "PERMANENT",
			Address:        "Jl. Dharmahusada Indah Timur No. 17, Mulyorejo, Surabaya",
			EmergencyName:  "Endah Prasetyo",
			EmergencyPhone: "08123100188",
			BankName:       "Bank Mandiri",
			BankCode:       "008",
			AccountNo:      "1420007788991",
			NPWP:           "289900012606000",
			PTKP:           "K/3",
			TaxMethod:      "GROSS",
			BPJSKes:        "0003500100012",
			BPJSKet:        "22018001012",
		},
		// 13. Customer Success Specialist Surabaya (PKWT)
		{
			Email:          "maya@ranah.id",
			PersonalEmail:  "maya.kartika98@gmail.com",
			FullName:       "Maya Kartika",
			RoleCode:       "EMPLOYEE",
			EmpCode:        "EMP00013",
			NIK:            "3578025112980013", // P (11+40=51), 11-12-1998, Surabaya
			Phone:          "08133100113",
			Gender:         "FEMALE",
			Marital:        "SINGLE",
			BirthDate:      "1998-12-11",
			JoinDate:       "2025-01-06",
			DeptCode:       "OPS",
			PosCode:        "CS",
			OfficeCode:     "BR-SBY",
			ManagerEmpCode: "EMP00012",
			EmpType:        "PKWT",
			EndDate:        pkwtNextYear,
			Address:        "Jl. Raya Gubeng No. 54, Gubeng, Surabaya",
			EmergencyName:  "Surya Kartika",
			EmergencyPhone: "08133100187",
			BankName:       "Bank Rakyat Indonesia (BRI)",
			BankCode:       "002",
			AccountNo:      "009601033221144",
			NPWP:           "390011013606000",
			PTKP:           "TK/0",
			TaxMethod:      "GROSS",
			BPJSKes:        "0003500100013",
			BPJSKet:        "22018001013",
		},
		// 14. Software Engineer Surabaya (Tim Raka — Metode Pajak NET)
		{
			Email:          "reza@ranah.id",
			PersonalEmail:  "reza.pahlevi.eng@gmail.com",
			FullName:       "Reza Pahlevi",
			RoleCode:       "EMPLOYEE",
			EmpCode:        "EMP00014",
			NIK:            "3578030405920014", // L, 04-05-1992, Surabaya
			Phone:          "08133100114",
			Gender:         "MALE",
			Marital:        "MARRIED",
			BirthDate:      "1992-05-04",
			JoinDate:       "2023-11-01",
			DeptCode:       "ENG",
			PosCode:        "SWE",
			OfficeCode:     "BR-SBY",
			ManagerEmpCode: "EMP00004",
			EmpType:        "PERMANENT",
			Address:        "Jl. Manyar Kertoarjo V No. 11, Gubeng, Surabaya",
			EmergencyName:  "Ayu Pahlevi",
			EmergencyPhone: "08133100186",
			BankName:       "Bank Negara Indonesia (BNI)",
			BankCode:       "009",
			AccountNo:      "0611223344",
			NPWP:           "401122014606000",
			PTKP:           "K/1",
			TaxMethod:      "NET",
			BPJSKes:        "0003500100014",
			BPJSKet:        "22018001014",
		},
		// 15. Mantan Karyawan (RESIGNED — untuk metrik turnover /reports & uji Anonimisasi PII UU PDP)
		{
			Email:          "deni@ranah.id",
			PersonalEmail:  "deni.kurniawan91@gmail.com",
			FullName:       "Deni Kurniawan",
			RoleCode:       "EMPLOYEE",
			EmpCode:        "EMP00015",
			Status:         "RESIGNED",
			ResignDate:     sixMonthsAgo,
			NIK:            "3174101603910015", // L, 16-03-1991
			Phone:          "08131800115",
			Gender:         "MALE",
			Marital:        "SINGLE",
			BirthDate:      "1991-03-16",
			JoinDate:       "2022-04-04",
			DeptCode:       "ENG",
			PosCode:        "SWE",
			OfficeCode:     "HQ-JKT",
			ManagerEmpCode: "EMP00004",
			EmpType:        "PERMANENT",
			Address:        "Jl. Kemanggisan Ilir No. 30, Palmerah, Jakarta Barat",
			EmergencyName:  "Tono Kurniawan",
			EmergencyPhone: "08131800185",
			BankName:       "Bank Central Asia (BCA)",
			BankCode:       "014",
			AccountNo:      "5410665544",
			NPWP:           "512233015407000",
			PTKP:           "TK/0",
			TaxMethod:      "GROSS",
			BPJSKes:        "0001800100015",
			BPJSKet:        "19018001015",
		},
	}

	// Jika BOOTSTRAP_ADMIN_EMAIL diset berbeda dari admin@ranah.id, pastikan akun bootstrap dari .env ikut dibuat.
	if cfg.BootstrapEmail != "" && cfg.BootstrapEmail != "admin@ranah.id" && cfg.BootstrapPassword != "" {
		bHash, err := security.HashPassword(cfg.BootstrapPassword)
		if err != nil {
			return fmt.Errorf("hash bootstrap admin password: %w", err)
		}
		bName := cfg.BootstrapName
		if bName == "" {
			bName = "Super Admin"
		}
		if _, err := upsertUser(ctx, pool, roles["SUPER_ADMIN"], cfg.BootstrapEmail, bName, bHash, "ACTIVE"); err != nil {
			return fmt.Errorf("seed bootstrap admin %s: %w", cfg.BootstrapEmail, err)
		}
	}

	empIDByCode := map[string]uuid.UUID{}
	userIDByEmail := map[string]uuid.UUID{}
	empOfficeByCode := map[string]string{}
	activeEmpCodes := make([]string, 0, len(seeds))

	// Pass 1: Insert users & employees
	for _, s := range seeds {
		roleID, ok := roles[s.RoleCode]
		if !ok {
			return fmt.Errorf("role %s tidak ditemukan", s.RoleCode)
		}
		empStatus := s.Status
		if empStatus == "" {
			empStatus = "ACTIVE"
		}
		userStatus := "ACTIVE"
		if empStatus == "RESIGNED" || empStatus == "TERMINATED" || empStatus == "RETIRED" {
			userStatus = "DISABLED"
		}

		userID, err := upsertUser(ctx, pool, roleID, s.Email, s.FullName, passwordHash, userStatus)
		if err != nil {
			return fmt.Errorf("seed user %s: %w", s.Email, err)
		}
		userIDByEmail[s.Email] = userID
		if s.EmpCode == "" {
			continue
		}
		empID, err := upsertEmployee(
			ctx, pool, cipher, userID,
			s.EmpCode, s.FullName, s.NIK, s.PersonalEmail, s.Phone,
			s.Gender, s.Marital, s.BirthDate, s.JoinDate, s.ResignDate,
			empStatus, s.Address, s.EmergencyName, s.EmergencyPhone,
		)
		if err != nil {
			return fmt.Errorf("seed employee %s: %w", s.EmpCode, err)
		}
		empIDByCode[s.EmpCode] = empID
		empOfficeByCode[s.EmpCode] = s.OfficeCode
		if userStatus == "ACTIVE" {
			activeEmpCodes = append(activeEmpCodes, s.EmpCode)
		}
	}

	// Pass 2: Insert employment history (termasuk promosi Budi) + bank/tax profiles
	for _, s := range seeds {
		if s.EmpCode == "" {
			continue
		}
		empID := empIDByCode[s.EmpCode]
		var mgrID *uuid.UUID
		if s.ManagerEmpCode != "" {
			if mid, ok := empIDByCode[s.ManagerEmpCode]; ok {
				mgrID = &mid
			}
		}
		if s.PrevPosCode != "" && s.PromoteDate != "" {
			if err := ensurePromotedEmployment(
				ctx, pool, empID, deptIDs[s.DeptCode], posIDs[s.PrevPosCode], posIDs[s.PosCode],
				officeIDs[s.OfficeCode], mgrID, s.EmpType, s.JoinDate, s.PromoteDate,
			); err != nil {
				return fmt.Errorf("seed promoted employment %s: %w", s.EmpCode, err)
			}
		} else {
			endDate := s.EndDate
			if s.ResignDate != "" {
				endDate = s.ResignDate
			}
			if err := ensureEmployment(ctx, pool, empID, deptIDs[s.DeptCode], posIDs[s.PosCode], officeIDs[s.OfficeCode], mgrID, s.EmpType, s.JoinDate, endDate); err != nil {
				return fmt.Errorf("seed employment %s: %w", s.EmpCode, err)
			}
		}
		if s.BankName != "" && s.AccountNo != "" {
			if err := ensureBankTax(ctx, pool, cipher, empID, s.FullName, s.BankName, s.BankCode, s.AccountNo, s.NPWP, s.PTKP, s.TaxMethod, s.BPJSKes, s.BPJSKet); err != nil {
				return fmt.Errorf("seed bank/tax %s: %w", s.EmpCode, err)
			}
		}
	}

	// 4. Sinkronkan sequence employee_code_seq agar kode karyawan baru tidak bentrok
	if _, err := pool.Exec(ctx, `
		SELECT setval(
			'employee_code_seq',
			GREATEST(
				COALESCE((SELECT MAX(SUBSTRING(employee_code FROM '[0-9]+')::BIGINT) FROM employees), 0),
				1
			),
			true
		)`); err != nil {
		return fmt.Errorf("sync employee_code_seq: %w", err)
	}

	// 5. Seed hari libur nasional Indonesia & riwayat operasional 30 hari ke belakang
	slog.Info("mengisi hari libur, riwayat absensi, cuti, dan lembur...")
	if err := seedHolidays(ctx, pool); err != nil {
		return fmt.Errorf("seed holidays: %w", err)
	}
	histStats, err := seedOperationalHistory(ctx, pool, "admin@ranah.id", cfg.PrivacyNoticeVersion, userIDByEmail, empIDByCode, empOfficeByCode, officeIDs, activeEmpCodes)
	if err != nil {
		return fmt.Errorf("seed operational history: %w", err)
	}
	slog.Info("mengisi struktur gaji & menghitung 3 periode payroll...")
	payStats, err := seedPayrollDemo(ctx, pool, cipher, userIDByEmail, empIDByCode)
	if err != nil {
		return fmt.Errorf("seed payroll demo: %w", err)
	}

	fmt.Println("")
	fmt.Println("=== Ranah Data Seeder Selesai (PT Ranah Nusantara Teknologi) ===")
	fmt.Printf("Departemen : %d\n", len(deptIDs))
	fmt.Printf("Jabatan    : %d\n", len(posIDs))
	fmt.Printf("Kantor     : %d (Jakarta SCBD, Bandung, Surabaya)\n", len(officeIDs))
	fmt.Printf("Pengguna   : %d (Karyawan: %d — %d aktif/probation, 1 resigned)\n", len(seeds), len(empIDByCode), len(activeEmpCodes))
	fmt.Printf("Riwayat 30h: %d absensi, %d koreksi, %d lembur (SPL), %d cuti, %d audit log\n",
		histStats.attendanceCount, histStats.correctionCount, histStats.overtimeCount, histStats.leaveCount, histStats.auditCount)
	fmt.Printf("Payroll    : %d struktur gaji, %d periode (2 terkunci + 1 berjalan), %d slip gaji terbit, %d adjustment\n",
		payStats.structures, payStats.periods, payStats.payslips, payStats.adjustments)
	fmt.Println("Password akun demo: sesuai SEED_PASSWORD (default dev: Password_123)")
	if demoMode {
		fmt.Println("Mode 2FA   : DEMO MODE (2FA opsional agar akun demo dapat langsung login 1-klik)")
	}
	fmt.Println("")
	fmt.Println("Akun demo utama (6 peran RBAC):")
	for _, s := range seeds[:6] {
		fmt.Printf("  - %-20s | %-11s | %s\n", s.Email, s.RoleCode, s.FullName)
	}
	fmt.Println("")
	return nil
}

func loadRoles(ctx context.Context, pool *pgxpool.Pool) (map[string]uuid.UUID, error) {
	rows, err := pool.Query(ctx, `SELECT id, code FROM roles`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		var code string
		if err := rows.Scan(&id, &code); err != nil {
			return nil, err
		}
		out[code] = id
	}
	return out, rows.Err()
}

func seedDepartments(ctx context.Context, pool *pgxpool.Pool) (map[string]uuid.UUID, error) {
	items := []struct {
		Code       string
		Name       string
		ParentCode string
	}{
		{"EXEC", "Direksi", ""},
		{"HRD", "Human Resources", "EXEC"},
		{"FIN", "Finance & Accounting", "EXEC"},
		{"ENG", "Engineering", "EXEC"},
		{"PROD", "Product & Design", "EXEC"},
		{"OPS", "Operasional & Layanan", "EXEC"},
	}
	ids := map[string]uuid.UUID{}
	for _, d := range items {
		var parentID *uuid.UUID
		if d.ParentCode != "" {
			if pid, ok := ids[d.ParentCode]; ok {
				parentID = &pid
			}
		}
		newID, _ := uuid.NewV7()
		_, err := pool.Exec(ctx, `
			INSERT INTO departments (id, code, name, parent_department_id, is_active)
			VALUES ($1, $2, $3, $4, true)
			ON CONFLICT (code) DO NOTHING`, newID, d.Code, d.Name, parentID)
		if err != nil {
			return nil, err
		}
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT id FROM departments WHERE code = $1`, d.Code).Scan(&id); err != nil {
			return nil, err
		}
		ids[d.Code] = id
	}
	return ids, nil
}

func seedPositions(ctx context.Context, pool *pgxpool.Pool) (map[string]uuid.UUID, error) {
	items := []struct {
		Code, Title, Grade string
	}{
		{"DIR", "Direktur Utama", "E1"},
		{"HRM", "HR Manager", "M1"},
		{"FINM", "Finance Manager", "M1"},
		{"EM", "Engineering Manager", "M1"},
		{"PM", "Product Manager", "M1"},
		{"OPSL", "Operations Lead", "M1"},
		{"SSWE", "Senior Software Engineer", "IC4"},
		{"SWE", "Software Engineer", "IC3"},
		{"UID", "UI/UX Designer", "IC3"},
		{"HRSP", "HR & People Specialist", "IC2"},
		{"FINA", "Staff Finance & Accounting", "IC2"},
		{"CS", "Customer Success Specialist", "IC1"},
	}
	ids := map[string]uuid.UUID{}
	for _, p := range items {
		newID, _ := uuid.NewV7()
		_, err := pool.Exec(ctx, `
			INSERT INTO positions (id, code, title, grade_level, is_active)
			VALUES ($1, $2, $3, $4, true)
			ON CONFLICT (code) DO NOTHING`, newID, p.Code, p.Title, p.Grade)
		if err != nil {
			return nil, err
		}
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT id FROM positions WHERE code = $1`, p.Code).Scan(&id); err != nil {
			return nil, err
		}
		ids[p.Code] = id
	}
	return ids, nil
}

func seedOffices(ctx context.Context, pool *pgxpool.Pool) (map[string]uuid.UUID, error) {
	ids := map[string]uuid.UUID{}
	for _, o := range seededOffices {
		newID, _ := uuid.NewV7()
		_, err := pool.Exec(ctx, `
			INSERT INTO office_locations (id, code, name, address, latitude, longitude, geofence_radius_meters, timezone, is_active)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, true)
			ON CONFLICT (code) DO NOTHING`,
			newID, o.Code, o.Name, o.Address, o.Lat, o.Lng, o.Radius, o.Timezone)
		if err != nil {
			return nil, err
		}
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT id FROM office_locations WHERE code = $1`, o.Code).Scan(&id); err != nil {
			return nil, err
		}
		ids[o.Code] = id
	}
	return ids, nil
}

func upsertUser(ctx context.Context, pool *pgxpool.Pool, roleID uuid.UUID, email, fullName, passwordHash, status string) (uuid.UUID, error) {
	newID, _ := uuid.NewV7()
	_, err := pool.Exec(ctx, `
		INSERT INTO users (id, role_id, email, full_name, password_hash, status)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (email) DO NOTHING`,
		newID, roleID, email, fullName, passwordHash, status)
	if err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, email).Scan(&id); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

func upsertEmployee(
	ctx context.Context, pool *pgxpool.Pool, cipher *security.Cipher,
	userID uuid.UUID, empCode, fullName, nik, personalEmail, phone,
	gender, marital, birthDate, joinDate, resignDate, status, address, emergencyName, emergencyPhone string,
) (uuid.UUID, error) {
	var existing uuid.UUID
	err := pool.QueryRow(ctx, `SELECT id FROM employees WHERE user_id = $1 OR employee_code = $2 LIMIT 1`, userID, empCode).Scan(&existing)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, err
	}

	empID, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	var nikEnc []byte
	var nikHash *string
	if nik != "" {
		nikEnc, err = cipher.Encrypt([]byte(nik), security.AAD(empID, "national_id"))
		if err != nil {
			return uuid.Nil, err
		}
		h := cipher.BlindIndex(nik)
		nikHash = &h
	}
	var pEmail *string
	if personalEmail != "" {
		pEmail = &personalEmail
	}
	var resignPtr *string
	if resignDate != "" {
		resignPtr = &resignDate
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO employees (
			id, user_id, employee_code, full_name, national_id_enc, national_id_hash,
			personal_email, phone_number, birth_date, gender, marital_status, address,
			emergency_contact_name, emergency_contact_phone, join_date, resign_date, employment_status
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9::date, $10, $11, $12,
			$13, $14, $15::date, $16::date, $17
		)
		ON CONFLICT (employee_code) DO NOTHING`,
		empID, userID, empCode, fullName, nikEnc, nikHash,
		pEmail, phone, birthDate, gender, marital, address,
		emergencyName, emergencyPhone, joinDate, resignPtr, status)
	if err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM employees WHERE employee_code = $1`, empCode).Scan(&id); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

func ensureEmployment(
	ctx context.Context, pool *pgxpool.Pool,
	empID, deptID, posID, officeID uuid.UUID, mgrID *uuid.UUID, empType, startDate, endDate string,
) error {
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM employee_employments WHERE employee_id = $1 AND is_current)`, empID).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	emID, _ := uuid.NewV7()
	var endPtr *string
	if endDate != "" {
		endPtr = &endDate
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO employee_employments (
			id, employee_id, department_id, position_id, office_location_id, manager_id,
			employment_type, effective_start_date, effective_end_date, is_current, change_reason
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8::date, $9::date, true, 'ONBOARDING')`,
		emID, empID, deptID, posID, officeID, mgrID, empType, startDate, endPtr)
	return err
}

// ensurePromotedEmployment mencatat 2 riwayat kronologis (ONBOARDING -> PROMOTION) agar tab Riwayat Pekerjaan realistis.
func ensurePromotedEmployment(
	ctx context.Context, pool *pgxpool.Pool,
	empID, deptID, prevPosID, newPosID, officeID uuid.UUID, mgrID *uuid.UUID, empType, joinDate, promoteDate string,
) error {
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM employee_employments WHERE employee_id = $1)`, empID).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	pTime, err := time.Parse("2006-01-02", promoteDate)
	if err != nil {
		return err
	}
	prevEnd := pTime.AddDate(0, 0, -1).Format("2006-01-02")

	id1, _ := uuid.NewV7()
	id2, _ := uuid.NewV7()
	if _, err := pool.Exec(ctx, `
		INSERT INTO employee_employments (
			id, employee_id, department_id, position_id, office_location_id, manager_id,
			employment_type, effective_start_date, effective_end_date, is_current, change_reason
		) VALUES
			($1, $2, $3, $4, $5, $6, $7, $8::date, $9::date, false, 'ONBOARDING'),
			($10, $2, $3, $11, $5, $6, $7, $12::date, NULL, true, 'PROMOTION')`,
		id1, empID, deptID, prevPosID, officeID, mgrID, empType, joinDate, prevEnd,
		id2, newPosID, promoteDate); err != nil {
		return err
	}
	return nil
}

func ensureBankTax(
	ctx context.Context, pool *pgxpool.Pool, cipher *security.Cipher,
	empID uuid.UUID, holderName, bankName, bankCode, accountNo, npwp, ptkp, taxMethod, bpjsKes, bpjsKet string,
) error {
	accEnc, err := cipher.Encrypt([]byte(accountNo), security.AAD(empID, "bank_account"))
	if err != nil {
		return err
	}
	last4 := accountNo
	if len(accountNo) > 4 {
		last4 = accountNo[len(accountNo)-4:]
	}
	bankID, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO employee_bank_accounts (id, employee_id, bank_name, bank_code, account_number_enc, account_number_last4, account_holder_name)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (employee_id) DO NOTHING`,
		bankID, empID, bankName, bankCode, accEnc, last4, holderName); err != nil {
		return err
	}

	npwpEnc, err := cipher.Encrypt([]byte(npwp), security.AAD(empID, "npwp"))
	if err != nil {
		return err
	}
	kesEnc, err := cipher.Encrypt([]byte(bpjsKes), security.AAD(empID, "bpjs_kes"))
	if err != nil {
		return err
	}
	ketEnc, err := cipher.Encrypt([]byte(bpjsKet), security.AAD(empID, "bpjs_ket"))
	if err != nil {
		return err
	}
	taxID, err := uuid.NewV7()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO employee_tax_profiles (id, employee_id, npwp_enc, ptkp_status, tax_method, bpjs_kesehatan_no_enc, bpjs_ketenagakerjaan_no_enc)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (employee_id) DO NOTHING`,
		taxID, empID, npwpEnc, ptkp, taxMethod, kesEnc, ketEnc)
	return err
}

func seedHolidays(ctx context.Context, pool *pgxpool.Pool) error {
	year := time.Now().Year()
	holidays := []struct {
		date   string
		name   string
		hType  string
		deduct bool
	}{
		{fmt.Sprintf("%d-01-01", year), "Tahun Baru Masehi", "NATIONAL", false},
		{fmt.Sprintf("%d-01-27", year), "Isra Mikraj Nabi Muhammad SAW", "NATIONAL", false},
		{fmt.Sprintf("%d-01-29", year), "Tahun Baru Imlek", "NATIONAL", false},
		{fmt.Sprintf("%d-03-29", year), "Hari Suci Nyepi", "NATIONAL", false},
		{fmt.Sprintf("%d-03-31", year), "Hari Raya Idul Fitri (Hari 1)", "NATIONAL", false},
		{fmt.Sprintf("%d-04-01", year), "Hari Raya Idul Fitri (Hari 2)", "NATIONAL", false},
		{fmt.Sprintf("%d-04-02", year), "Cuti Bersama Idul Fitri", "JOINT_LEAVE", true},
		{fmt.Sprintf("%d-05-01", year), "Hari Buruh Internasional", "NATIONAL", false},
		{fmt.Sprintf("%d-06-01", year), "Hari Lahir Pancasila", "NATIONAL", false},
		{fmt.Sprintf("%d-08-17", year), "Hari Kemerdekaan Republik Indonesia", "NATIONAL", false},
		{fmt.Sprintf("%d-12-25", year), "Hari Raya Natal", "NATIONAL", false},
		{fmt.Sprintf("%d-12-26", year), "Cuti Bersama Natal", "JOINT_LEAVE", true},
	}
	batch := &pgx.Batch{}
	for _, h := range holidays {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		batch.Queue(`
			INSERT INTO holidays (id, holiday_date, name, holiday_type, deducts_annual_leave)
			VALUES ($1, $2::date, $3, $4, $5)
			ON CONFLICT (holiday_date) DO NOTHING`,
			id, h.date, h.name, h.hType, h.deduct)
	}
	br := pool.SendBatch(ctx, batch)
	defer br.Close()
	for range holidays {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}
