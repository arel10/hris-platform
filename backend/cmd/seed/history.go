package main

import (
	"context"
	"encoding/json"
	"time"
	_ "time/tzdata"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/attendance/domain"
)

type historyStats struct {
	attendanceCount int
	correctionCount int
	overtimeCount   int
	leaveCount      int
	auditCount      int
}

// seedOperationalHistory mengisi data operasional realistis ~30 hari ke belakang
// (absensi harian, 1 anomali pending review, 1 incomplete, 3 koreksi, 4 SPL lembur, dan 10 audit log)
// sementara hari ini dibiarkan kosong agar seluruh akun dapat langsung mencoba Check-in/Check-out.
func seedOperationalHistory(
	ctx context.Context,
	pool *pgxpool.Pool,
	adminEmail string,
	userIDByEmail map[string]uuid.UUID,
	empIDByCode map[string]uuid.UUID,
	empOfficeByCode map[string]string,
	officeIDs map[string]uuid.UUID,
) (historyStats, error) {
	var stats historyStats

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)

	// 1. Update last_login_at yang realistis untuk akun demo
	loginOffsets := map[string]time.Duration{
		adminEmail:          -4 * time.Hour,
		"direktur@ranah.id": -18 * time.Hour,
		"hr@ranah.id":       -6 * time.Hour,
		"finance@ranah.id":  -26 * time.Hour,
		"manager@ranah.id":  -12 * time.Hour,
		"budi@ranah.id":     -20 * time.Hour,
		"siti@ranah.id":     -22 * time.Hour,
	}
	for email, offset := range loginOffsets {
		if uid, ok := userIDByEmail[email]; ok {
			_, _ = pool.Exec(ctx, `UPDATE users SET last_login_at = COALESCE(last_login_at, $2) WHERE id = $1`, uid, now.Add(offset).UTC())
		}
	}

	// 2. Ambil jadwal kerja default & daftar hari libur 35 hari terakhir
	var schedID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM work_schedules WHERE is_default = TRUE LIMIT 1`).Scan(&schedID); err != nil {
		return stats, err
	}
	holRows, err := pool.Query(ctx, `SELECT to_char(holiday_date, 'YYYY-MM-DD') FROM holidays WHERE holiday_date >= $1::date`, today.AddDate(0, 0, -35).Format("2006-01-02"))
	if err != nil {
		return stats, err
	}
	holidays := map[string]bool{}
	for holRows.Next() {
		var d string
		if err := holRows.Scan(&d); err != nil {
			holRows.Close()
			return stats, err
		}
		holidays[d] = true
	}
	holRows.Close()

	// Kumpulkan hari kerja (Senin–Jumat, non-libur) selama 30 hari ke belakang s.d. kemarin.
	var workdays []time.Time
	for i := 30; i >= 1; i-- {
		d := today.AddDate(0, 0, -i)
		wd := d.Weekday()
		if wd == time.Saturday || wd == time.Sunday {
			continue
		}
		if holidays[d.Format("2006-01-02")] {
			continue
		}
		workdays = append(workdays, d)
	}
	if len(workdays) == 0 {
		return stats, nil
	}

	officeCoords := map[string][2]float64{
		"HQ-JKT": {-6.208800, 106.845600},
		"BR-BDG": {-6.921857, 107.609583},
	}
	empOrder := []string{"EMP00001", "EMP00002", "EMP00003", "EMP00004", "EMP00005", "EMP00006"}

	hrUID := userIDByEmail["hr@ranah.id"]
	mgrUID := userIDByEmail["manager@ranah.id"]
	adminUID := userIDByEmail[adminEmail]

	// 3. Seed attendance_records deterministik & realistis
	var budiIncompleteRecID *uuid.UUID
	var budiIncompleteDate string

	for empIdx, code := range empOrder {
		empID, ok := empIDByCode[code]
		if !ok {
			continue
		}
		offCode := empOfficeByCode[code]
		offID := officeIDs[offCode]
		baseCoord := officeCoords[offCode]

		for dayIdx, d := range workdays {
			dateStr := d.Format("2006-01-02")

			// Biarkan 1 hari kosong (alpa / izin belum dicatat) di awal periode untuk variasi realistis pada EMP00005
			if code == "EMP00005" && dayIdx == 3 {
				continue
			}

			// Default: hadir tepat waktu di kantor
			mode := domain.WorkModeOffice
			inHour, inMin := 7, 48+((empIdx*7+dayIdx*5)%24) // 07:48..08:11
			if inMin >= 60 {
				inHour++
				inMin -= 60
			}
			outHour, outMin := 17, 5+((empIdx*11+dayIdx*7)%35) // 17:05..17:39
			lat := baseCoord[0] + float64((dayIdx%5)-2)*0.00015
			lng := baseCoord[1] + float64((empIdx%3)-1)*0.00015
			distM := domain.HaversineMeters(lat, lng, baseCoord[0], baseCoord[1])
			outside := false
			requiresReview := false
			var reviewedBy *uuid.UUID
			var reviewedAt *time.Time
			reviewNotes := ""
			inNotes := ""
			outNotes := ""
			status := domain.StatusPresent
			lateMin := 0

			// Variasi WFH & FIELD secukupnya
			if code == "EMP00004" && (dayIdx == 4 || dayIdx == 12) {
				mode = domain.WorkModeWFH
				inNotes = "WFH — koordinasi rilis & review arsitektur"
				distM = 4200
			} else if code == "EMP00005" && dayIdx == 7 {
				mode = domain.WorkModeField
				inNotes = "Kunjungan implementasi di lokasi klien"
				distM = 3100
			} else if code == "EMP00006" && dayIdx == 9 {
				mode = domain.WorkModeWFH
				inNotes = "WFH — rekap dokumen administrasi HR"
				distM = 2800
			}

			// Variasi keterlambatan realistis (3 kejadian total across tim)
			if (code == "EMP00005" && dayIdx == 5) || (code == "EMP00006" && dayIdx == 11) || (code == "EMP00003" && dayIdx == 8) {
				inHour, inMin = 8, 24+(empIdx*3) // 08:24..08:39 -> terlambat 24..39 menit
				lateMin = (inHour-8)*60 + inMin
				status = domain.StatusLate
				inNotes = "Kemacetan lalu lintas pagi"
			}

			// 2 anomali luar geofence mode OFFICE:
			// - EMP00004 (6 hari kerja lalu): sudah ditinjau HR
			// - EMP00006 (kemarin / hari kerja terakhir): masih menunggu tinjauan HR
			if code == "EMP00004" && len(workdays) > 6 && dayIdx == len(workdays)-6 {
				lat = baseCoord[0] + 0.0045
				distM = domain.HaversineMeters(lat, lng, baseCoord[0], baseCoord[1])
				outside = true
				requiresReview = false
				reviewedBy = &hrUID
				tRev := d.Add(12 * time.Hour).UTC()
				reviewedAt = &tRev
				reviewNotes = "Dikonfirmasi meeting eksternal di area sekitar kantor"
				inNotes = "Meeting pagi dekat kantor sebelum masuk ruangan"
			}
			if code == "EMP00006" && dayIdx == len(workdays)-1 {
				lat = baseCoord[0] + 0.0038
				distM = domain.HaversineMeters(lat, lng, baseCoord[0], baseCoord[1])
				outside = true
				requiresReview = true
				inNotes = "Check-in dari area parkir luar gedung cabang"
			}

			checkInAt := time.Date(d.Year(), d.Month(), d.Day(), inHour, inMin, 0, 0, loc).UTC()
			var checkOutAt *time.Time
			var outLat, outLng *float64
			workDur := 0

			// 1 kasus INCOMPLETE (lupa check-out 2 hari kerja lalu pada Budi -> berpasangan dengan koreksi PENDING)
			isBudiIncomplete := code == "EMP00005" && len(workdays) >= 2 && dayIdx == len(workdays)-2
			if isBudiIncomplete {
				status = domain.StatusIncomplete
				requiresReview = true
				budiIncompleteDate = dateStr
			} else {
				co := time.Date(d.Year(), d.Month(), d.Day(), outHour, outMin, 0, 0, loc).UTC()
				checkOutAt = &co
				ol, og := lat, lng
				outLat, outLng = &ol, &og
				rawMin := int(co.Sub(checkInAt).Minutes())
				if rawMin >= 300 {
					rawMin -= 60
				}
				if rawMin > 0 {
					workDur = rawMin
				}
			}

			recID, err := uuid.NewV7()
			if err != nil {
				return stats, err
			}
			tag, err := pool.Exec(ctx, `
				INSERT INTO attendance_records (
					id, employee_id, attendance_date, work_schedule_id, work_mode,
					check_in_at, check_in_lat, check_in_lng, check_in_accuracy_m, check_in_notes,
					check_out_at, check_out_lat, check_out_lng, check_out_accuracy_m, check_out_notes,
					office_location_id, distance_meters, is_outside_geofence, requires_review,
					reviewed_by, reviewed_at, review_notes,
					late_minutes, work_duration_minutes, status, client_ip, user_agent,
					created_at, updated_at
				) VALUES (
					$1,$2,$3::date,$4,$5,
					$6,$7,$8,14.5,$9,
					$10,$11,$12,15.0,$13,
					$14,$15,$16,$17,
					$18,$19,$20,
					$21,$22,$23,'127.0.0.1'::inet,'Mozilla/5.0 (Ranah Seed)',
					$6,$6
				) ON CONFLICT (employee_id, attendance_date) DO NOTHING`,
				recID, empID, dateStr, schedID, mode,
				checkInAt, lat, lng, inNotes,
				checkOutAt, outLat, outLng, outNotes,
				offID, distM, outside, requiresReview,
				reviewedBy, reviewedAt, reviewNotes,
				lateMin, workDur, status)
			if err != nil {
				return stats, err
			}
			if tag.RowsAffected() > 0 {
				stats.attendanceCount++
				if isBudiIncomplete {
					idCopy := recID
					budiIncompleteRecID = &idCopy
				}
			}
		}
	}

	// 4. Seed 3 Koreksi Absensi (hanya jika tabel masih kosong agar idempoten)
	var existingCorr int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM attendance_corrections`).Scan(&existingCorr); err != nil {
		return stats, err
	}
	if existingCorr == 0 && len(workdays) >= 10 {
		budiID := empIDByCode["EMP00005"]
		sitiID := empIDByCode["EMP00006"]

		dApp := workdays[len(workdays)-9]
		dRej := workdays[len(workdays)-12]
		dPen := workdays[len(workdays)-2]
		if budiIncompleteDate != "" {
			if t, err := time.ParseInLocation("2006-01-02", budiIncompleteDate, loc); err == nil {
				dPen = t
			}
		}

		type corrSeed struct {
			empID      uuid.UUID
			recID      *uuid.UUID
			date       time.Time
			reqIn      time.Time
			reqOut     time.Time
			reason     string
			status     string
			decidedBy  *uuid.UUID
			decNotes   string
			decidedAt  *time.Time
		}
		tDecApp := dApp.Add(26 * time.Hour).UTC()
		tDecRej := dRej.Add(28 * time.Hour).UTC()
		corrs := []corrSeed{
			{
				empID: sitiID, date: dApp,
				reqIn: time.Date(dApp.Year(), dApp.Month(), dApp.Day(), 7, 55, 0, 0, loc).UTC(),
				reqOut: time.Date(dApp.Year(), dApp.Month(), dApp.Day(), 17, 10, 0, 0, loc).UTC(),
				reason: "Koneksi internet sempat terputus saat tiba di kantor cabang Bandung",
				status: domain.ReqApproved, decidedBy: &hrUID, decNotes: "Sesuai log akses gedung cabang", decidedAt: &tDecApp,
			},
			{
				empID: budiID, date: dRej,
				reqIn: time.Date(dRej.Year(), dRej.Month(), dRej.Day(), 8, 0, 0, 0, loc).UTC(),
				reqOut: time.Date(dRej.Year(), dRej.Month(), dRej.Day(), 17, 0, 0, 0, loc).UTC(),
				reason: "Salah tekan jam masuk",
				status: domain.ReqRejected, decidedBy: &mgrUID, decNotes: "Mohon sertakan keterangan & bukti kehadiran lebih jelas", decidedAt: &tDecRej,
			},
			{
				empID: budiID, recID: budiIncompleteRecID, date: dPen,
				reqIn: time.Date(dPen.Year(), dPen.Month(), dPen.Day(), 8, 2, 0, 0, loc).UTC(),
				reqOut: time.Date(dPen.Year(), dPen.Month(), dPen.Day(), 17, 25, 0, 0, loc).UTC(),
				reason: "Lupa tekan check-out sebelum pulang karena ponsel kehabisan baterai",
				status: domain.ReqPending,
			},
		}
		for _, c := range corrs {
			id, err := uuid.NewV7()
			if err != nil {
				return stats, err
			}
			_, err = pool.Exec(ctx, `
				INSERT INTO attendance_corrections (
					id, employee_id, attendance_record_id, attendance_date,
					requested_check_in, requested_check_out, reason, status,
					decided_by, decision_notes, decided_at, created_at, updated_at
				) VALUES ($1,$2,$3,$4::date,$5,$6,$7,$8,$9,$10,$11,$12,$12)`,
				id, c.empID, c.recID, c.date.Format("2006-01-02"),
				c.reqIn, c.reqOut, c.reason, c.status,
				c.decidedBy, c.decNotes, c.decidedAt, c.date.Add(19*time.Hour).UTC())
			if err != nil {
				return stats, err
			}
			stats.correctionCount++
		}
	}

	// 5. Seed 4 Pengajuan Lembur / SPL PP 35/2021 (idempoten jika masih kosong)
	var existingOT int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM overtime_requests`).Scan(&existingOT); err != nil {
		return stats, err
	}
	if existingOT == 0 && len(workdays) >= 8 {
		budiID := empIDByCode["EMP00005"]
		rakaID := empIDByCode["EMP00004"]
		sitiID := empIDByCode["EMP00006"]

		d1 := workdays[len(workdays)-7]
		d2 := workdays[len(workdays)-4]
		d3 := workdays[len(workdays)-1]
		// Cari hari Sabtu terakhir dalam 14 hari terakhir untuk contoh lembur REST_OR_HOLIDAY
		sat := today.AddDate(0, 0, -1)
		for sat.Weekday() != time.Saturday {
			sat = sat.AddDate(0, 0, -1)
		}

		type otSeed struct {
			empID     uuid.UUID
			date      time.Time
			dayType   string
			startH    int
			startM    int
			endH      int
			endM      int
			reason    string
			status    string
			decidedBy *uuid.UUID
			decNotes  string
		}
		ots := []otSeed{
			{
				empID: budiID, date: d1, dayType: domain.DayTypeWorkday, startH: 17, startM: 30, endH: 19, endM: 30,
				reason: "Deployment patch keamanan & pemantauan pasca-rilis modul HRIS",
				status: domain.ReqApproved, decidedBy: &mgrUID, decNotes: "Disetujui sesuai jadwal rilis",
			},
			{
				empID: rakaID, date: d2, dayType: domain.DayTypeWorkday, startH: 17, startM: 30, endH: 20, endM: 30,
				reason: "Review performa database & persiapan cut-off laporan bulanan",
				status: domain.ReqApproved, decidedBy: &hrUID, decNotes: "Disetujui 3 jam",
			},
			{
				empID: sitiID, date: sat, dayType: domain.DayTypeRestOrHoliday, startH: 9, startM: 0, endH: 13, endM: 0,
				reason: "Pendampingan orientasi & verifikasi berkas karyawan baru batch cabang Bandung",
				status: domain.ReqApproved, decidedBy: &hrUID, decNotes: "Disetujui lembur akhir pekan",
			},
			{
				empID: budiID, date: d3, dayType: domain.DayTypeWorkday, startH: 17, startM: 30, endH: 20, endM: 0,
				reason: "Penyelesaian integrasi export laporan absensi sebelum cut-off",
				status: domain.ReqPending,
			},
		}
		for _, o := range ots {
			id, err := uuid.NewV7()
			if err != nil {
				return stats, err
			}
			st := time.Date(o.date.Year(), o.date.Month(), o.date.Day(), o.startH, o.startM, 0, 0, loc).UTC()
			en := time.Date(o.date.Year(), o.date.Month(), o.date.Day(), o.endH, o.endM, 0, 0, loc).UTC()
			plannedMin := int(en.Sub(st).Minutes())
			appMin := 0
			if o.status == domain.ReqApproved {
				appMin = plannedMin
			}
			mult := domain.CalculatePP35Multiplier(o.dayType, plannedMin)
			var decAt *time.Time
			if o.decidedBy != nil {
				t := st.Add(4 * time.Hour)
				decAt = &t
			}
			_, err = pool.Exec(ctx, `
				INSERT INTO overtime_requests (
					id, employee_id, overtime_date, day_type,
					planned_start_at, planned_end_at, planned_minutes,
					approved_minutes, calculated_multiplier_hours,
					exceeds_daily_limit, exceeds_weekly_limit,
					reason, status, decided_by, decision_notes, decided_at,
					created_at, updated_at
				) VALUES ($1,$2,$3::date,$4,$5,$6,$7,$8,$9,$10,FALSE,$11,$12,$13,$14,$15,$16,$16)`,
				id, o.empID, o.date.Format("2006-01-02"), o.dayType,
				st, en, plannedMin, appMin, mult,
				plannedMin > domain.OvertimeDailyLimitMinutes,
				o.reason, o.status, o.decidedBy, o.decNotes, decAt,
				st.Add(-2*time.Hour))
			if err != nil {
				return stats, err
			}
			stats.overtimeCount++
		}
	}

	// 6. Seed Saldo Cuti Tahunan, 3 Pengajuan Cuti realistis, & 1 Delegasi Approval (idempoten)
	var annualTypeID, sickTypeID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM leave_types WHERE code = 'ANNUAL'`).Scan(&annualTypeID); err == nil {
		_ = pool.QueryRow(ctx, `SELECT id FROM leave_types WHERE code = 'SICK'`).Scan(&sickTypeID)
		curYear := today.Year()

		balByCode := map[string]uuid.UUID{}
		for _, code := range empOrder {
			empID, ok := empIDByCode[code]
			if !ok {
				continue
			}
			balID, _ := uuid.NewV7()
			var insertedID uuid.UUID
			err := pool.QueryRow(ctx, `
				INSERT INTO leave_balances (id, employee_id, leave_type_id, year, entitled_days)
				VALUES ($1, $2, $3, $4, 12.00)
				ON CONFLICT (employee_id, leave_type_id, year) DO NOTHING
				RETURNING id`, balID, empID, annualTypeID, curYear).Scan(&insertedID)
			if err == nil {
				ledID, _ := uuid.NewV7()
				_, _ = pool.Exec(ctx, `
					INSERT INTO leave_balance_ledger (id, leave_balance_id, entry_type, delta_days, notes, created_by, created_at)
					VALUES ($1,$2,'ACCRUAL',12.00,'Akrual hak cuti tahunan awal tahun',$3,$4)`,
					ledID, insertedID, hrUID, time.Date(curYear, 1, 2, 8, 0, 0, 0, loc).UTC())
				balByCode[code] = insertedID
			} else {
				var existingID uuid.UUID
				if pool.QueryRow(ctx, `SELECT id FROM leave_balances WHERE employee_id=$1 AND leave_type_id=$2 AND year=$3`, empID, annualTypeID, curYear).Scan(&existingID) == nil {
					balByCode[code] = existingID
				}
			}
		}

		var existingLeaves int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM leave_requests`).Scan(&existingLeaves); err == nil && existingLeaves == 0 {
			// Helper cari hari kerja berikutnya mulai offset hari ke depan
			nextWorkday := func(from time.Time, skip int) time.Time {
				d := from
				found := 0
				for {
					d = d.AddDate(0, 0, 1)
					if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
						continue
					}
					found++
					if found >= skip {
						return d
					}
				}
			}

			// A. Dimas (EMP00003) — Cuti Tahunan 2 hari disetujui (minggu lalu) + sinkron ke attendance_records
			if len(workdays) >= 8 {
				d1 := workdays[len(workdays)-8].Format("2006-01-02")
				d2 := workdays[len(workdays)-7].Format("2006-01-02")
				reqID, _ := uuid.NewV7()
				_, err = pool.Exec(ctx, `
					INSERT INTO leave_requests (id, employee_id, leave_type_id, start_date, end_date, day_portion, total_working_days, reason, status, created_at, updated_at)
					VALUES ($1,$2,$3,$4::date,$5::date,'FULL',2.00,'Cuti keluarga menghadiri wisuda adik','APPROVED',$6,$6)`,
					reqID, empIDByCode["EMP00003"], annualTypeID, d1, d2, now.AddDate(0, 0, -14).UTC())
				if err == nil {
					dirUID := userIDByEmail["direktur@ranah.id"]
					s1, _ := uuid.NewV7()
					s2, _ := uuid.NewV7()
					_, _ = pool.Exec(ctx, `
						INSERT INTO approval_steps (id, request_type, request_id, step_order, approver_role, assigned_approver_id, original_approver_id, acted_by_user_id, decision, notes, acted_at)
						VALUES ($1,'LEAVE',$2,1,'MANAGER',$3,$3,$3,'APPROVED','Disetujui',$5),
						       ($4,'LEAVE',$2,2,'HR',NULL,NULL,$6,'APPROVED','Saldo & jadwal terverifikasi',$5)`,
						s1, reqID, dirUID, s2, now.AddDate(0, 0, -12).UTC(), hrUID)
					if bID, ok := balByCode["EMP00003"]; ok {
						_, _ = pool.Exec(ctx, `UPDATE leave_balances SET used_days = used_days + 2.00, updated_at = NOW() WHERE id = $1`, bID)
						lID, _ := uuid.NewV7()
						_, _ = pool.Exec(ctx, `
							INSERT INTO leave_balance_ledger (id, leave_balance_id, leave_request_id, entry_type, delta_days, notes, created_by, created_at)
							VALUES ($1,$2,$3,'DEDUCTION',-2.00,'Pemakaian Cuti Tahunan',$4,$5)`,
							lID, bID, reqID, hrUID, now.AddDate(0, 0, -12).UTC())
					}
					for _, ds := range []string{d1, d2} {
						_, _ = pool.Exec(ctx, `
							UPDATE attendance_records SET status = 'LEAVE', check_in_at = NULL, check_out_at = NULL, work_duration_minutes = 0, late_minutes = 0, review_notes = 'Sinkronisasi otomatis: Cuti Tahunan'
							WHERE employee_id = $1 AND attendance_date = $2::date`, empIDByCode["EMP00003"], ds)
					}
					stats.leaveCount++
				}
			}

			// B. Budi (EMP00005) — Cuti Tahunan 2 hari minggu depan (PENDING_MANAGER menunggu Raka)
			fw1 := nextWorkday(today, 3)
			fw2 := nextWorkday(fw1, 1)
			reqBudi, _ := uuid.NewV7()
			_, err = pool.Exec(ctx, `
				INSERT INTO leave_requests (id, employee_id, leave_type_id, start_date, end_date, day_portion, total_working_days, reason, status, created_at, updated_at)
				VALUES ($1,$2,$3,$4::date,$5::date,'FULL',2.00,'Rencana pulang kampung & acara keluarga','PENDING_MANAGER',$6,$6)`,
				reqBudi, empIDByCode["EMP00005"], annualTypeID, fw1.Format("2006-01-02"), fw2.Format("2006-01-02"), now.Add(-6*time.Hour).UTC())
			if err == nil {
				s1, _ := uuid.NewV7()
				s2, _ := uuid.NewV7()
				sla := nextWorkday(today, 2).Add(17 * time.Hour).UTC()
				_, _ = pool.Exec(ctx, `
					INSERT INTO approval_steps (id, request_type, request_id, step_order, approver_role, assigned_approver_id, original_approver_id, decision, sla_due_at)
					VALUES ($1,'LEAVE',$2,1,'MANAGER',$3,$3,'PENDING',$4),
					       ($5,'LEAVE',$2,2,'HR',NULL,NULL,'PENDING',NULL)`,
					s1, reqBudi, mgrUID, sla, s2)
				if bID, ok := balByCode["EMP00005"]; ok {
					_, _ = pool.Exec(ctx, `UPDATE leave_balances SET pending_days = pending_days + 2.00, updated_at = NOW() WHERE id = $1`, bID)
				}
				stats.leaveCount++
			}

			// C. Siti (EMP00006) — Cuti Sakit 1 hari (PENDING_HR menunggu Nadia HR setelah disetujui Raka)
			if sickTypeID != uuid.Nil {
				fwS := nextWorkday(today, 2)
				reqSiti, _ := uuid.NewV7()
				_, err = pool.Exec(ctx, `
					INSERT INTO leave_requests (id, employee_id, leave_type_id, start_date, end_date, day_portion, total_working_days, reason, status, created_at, updated_at)
					VALUES ($1,$2,$3,$4::date,$4::date,'FULL',1.00,'Kontrol rutin dokter gigi','PENDING_HR',$5,$5)`,
					reqSiti, empIDByCode["EMP00006"], sickTypeID, fwS.Format("2006-01-02"), now.Add(-14*time.Hour).UTC())
				if err == nil {
					s1, _ := uuid.NewV7()
					s2, _ := uuid.NewV7()
					_, _ = pool.Exec(ctx, `
						INSERT INTO approval_steps (id, request_type, request_id, step_order, approver_role, assigned_approver_id, original_approver_id, acted_by_user_id, decision, notes, acted_at)
						VALUES ($1,'LEAVE',$2,1,'MANAGER',$3,$3,$3,'APPROVED','Silakan istirahat',$5),
						       ($4,'LEAVE',$2,2,'HR',NULL,NULL,NULL,'PENDING','',NULL)`,
						s1, reqSiti, mgrUID, s2, now.Add(-10*time.Hour).UTC())
					stats.leaveCount++
				}
			}

			// D. 1 contoh delegasi approval terjadwal bulan depan dari Raka Manager ke Nadia HR
			delID, _ := uuid.NewV7()
			delStart := today.AddDate(0, 0, 14).Format("2006-01-02")
			delEnd := today.AddDate(0, 0, 18).Format("2006-01-02")
			_, _ = pool.Exec(ctx, `
				INSERT INTO approval_delegations (id, delegator_employee_id, delegatee_employee_id, start_date, end_date, reason, is_active, created_by)
				VALUES ($1,$2,$3,$4::date,$5::date,'Kunjungan kerja luar kota cabang Surabaya',TRUE,$6)`,
				delID, empIDByCode["EMP00004"], empIDByCode["EMP00002"], delStart, delEnd, mgrUID)
		}
	}

	// 7. Seed 8 entri audit_logs realistis sepanjang 30 hari terakhir (hanya jika tabel masih kosong)
	var existingAudit int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM audit_logs`).Scan(&existingAudit); err != nil {
		return stats, err
	}
	if existingAudit == 0 {
		type auditSeed struct {
			actor    uuid.UUID
			action   string
			entity   string
			severity string
			payload  map[string]any
			daysAgo  int
		}
		entries := []auditSeed{
			{adminUID, "SUPER_ADMIN_BOOTSTRAPPED", "USER", "HIGH", map[string]any{"email": adminEmail}, 30},
			{adminUID, "OFFICE_LOCATION_UPDATED", "OFFICE_LOCATION", "INFO", map[string]any{"code": "HQ-JKT", "geofence_radius_meters": 100}, 28},
			{hrUID, "EMPLOYEE_CREATED", "EMPLOYEE", "INFO", map[string]any{"employee_code": "EMP00006", "full_name": "Siti Rahmawati"}, 25},
			{hrUID, "HOLIDAY_CREATED", "HOLIDAY", "INFO", map[string]any{"name": "Hari Kemerdekaan Republik Indonesia"}, 21},
			{mgrUID, "LOGIN_SUCCESS", "AUTH", "INFO", map[string]any{"method": "password"}, 14},
			{hrUID, "ATTENDANCE_CORRECTION_APPROVED", "ATTENDANCE_CORRECTION", "INFO", map[string]any{"employee_code": "EMP00006", "decision": "APPROVED"}, 10},
			{mgrUID, "OVERTIME_REQUEST_APPROVED", "OVERTIME", "INFO", map[string]any{"employee_code": "EMP00005", "approved_minutes": 120, "calculated_multiplier_hours": 3.5}, 7},
			{hrUID, "ATTENDANCE_EXPORTED", "ATTENDANCE", "HIGH", map[string]any{"format": "xlsx", "rows": 6}, 2},
		}
		for _, a := range entries {
			id, err := uuid.NewV7()
			if err != nil {
				return stats, err
			}
			raw, _ := json.Marshal(a.payload)
			ts := now.AddDate(0, 0, -a.daysAgo).UTC()
			_, err = pool.Exec(ctx, `
				INSERT INTO audit_logs (id, actor_user_id, action, entity_type, severity, new_values, ip_address, user_agent, created_at)
				VALUES ($1,$2,$3,$4,$5,$6::jsonb,'127.0.0.1'::inet,'Mozilla/5.0 (Ranah Seed)',$7)`,
				id, a.actor, a.action, a.entity, a.severity, string(raw), ts)
			if err != nil {
				return stats, err
			}
			stats.auditCount++
		}
	}

	return stats, nil
}
