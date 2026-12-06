package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"hris/internal/leave/domain"
	"hris/internal/rbac"
)

// ExportCalendarICS mengekspor hari libur & jadwal cuti pada bulan terpilih ke format RFC 5545 (.ics)
// agar dapat langsung diimpor ke Google Calendar, Apple Calendar, atau Microsoft Outlook.
func (s *Service) ExportCalendarICS(ctx context.Context, scope rbac.ResolvedScope, year, month int, departmentID *uuid.UUID) (*ExportFile, error) {
	cal, err := s.Calendar(ctx, scope, year, month, departmentID)
	if err != nil {
		return nil, err
	}

	dtStamp := s.now().UTC().Format("20060102T150405Z")
	var b strings.Builder
	writeLine := func(line string) {
		b.WriteString(line)
		b.WriteString("\r\n")
	}

	writeLine("BEGIN:VCALENDAR")
	writeLine("VERSION:2.0")
	writeLine("PRODID:-//Ranah HRIS//Kalender Cuti & Libur//ID")
	writeLine("CALSCALE:GREGORIAN")
	writeLine("METHOD:PUBLISH")
	writeLine(fmt.Sprintf("X-WR-CALNAME:Kalender Cuti Ranah (%04d-%02d)", cal.Year, cal.Month))
	writeLine("X-WR-TIMEZONE:Asia/Jakarta")

	for _, hol := range cal.Holidays {
		start, err := time.Parse("2006-01-02", hol.HolidayDate)
		if err != nil {
			continue
		}
		end := start.AddDate(0, 0, 1)
		prefix := "[Libur Nasional]"
		desc := "Hari Libur Nasional"
		switch hol.HolidayType {
		case "JOINT_LEAVE":
			prefix = "[Cuti Bersama]"
			if hol.DeductsAnnualLeave {
				desc = "Cuti Bersama (memotong saldo cuti tahunan)"
			} else {
				desc = "Cuti Bersama"
			}
		case "COMPANY":
			prefix = "[Libur Perusahaan]"
			desc = "Hari Libur Internal Perusahaan"
		}
		writeLine("BEGIN:VEVENT")
		writeLine(fmt.Sprintf("UID:holiday-%s@ranah.hris", hol.ID.String()))
		writeLine("DTSTAMP:" + dtStamp)
		writeLine("DTSTART;VALUE=DATE:" + start.Format("20060102"))
		writeLine("DTEND;VALUE=DATE:" + end.Format("20060102"))
		writeLine("SUMMARY:" + escapeICSText(fmt.Sprintf("%s %s", prefix, hol.Name)))
		writeLine("DESCRIPTION:" + escapeICSText(desc))
		writeLine("CATEGORIES:HARI LIBUR")
		writeLine("TRANSP:TRANSPARENT")
		writeLine("STATUS:CONFIRMED")
		writeLine("END:VEVENT")
	}

	for _, ev := range cal.Events {
		start, err1 := time.Parse("2006-01-02", ev.StartDate)
		endInc, err2 := time.Parse("2006-01-02", ev.EndDate)
		if err1 != nil || err2 != nil {
			continue
		}
		// RFC 5545: DTEND untuk VALUE=DATE bersifat eksklusif (hari setelah tanggal selesai).
		endExc := endInc.AddDate(0, 0, 1)

		summary := fmt.Sprintf("%s - %s", ev.EmployeeName, ev.LeaveTypeName)
		status := "CONFIRMED"
		statusLabel := "Disetujui"
		if ev.Status != domain.StatusApproved {
			summary += " (Menunggu)"
			status = "TENTATIVE"
			statusLabel = "Menunggu Persetujuan"
		}

		descParts := []string{
			fmt.Sprintf("Karyawan: %s (%s)", ev.EmployeeName, ev.EmployeeCode),
		}
		if ev.DepartmentName != "" {
			descParts = append(descParts, "Departemen: "+ev.DepartmentName)
		}
		descParts = append(descParts,
			fmt.Sprintf("Jenis: %s", ev.LeaveTypeName),
			fmt.Sprintf("Durasi: %g hari kerja", ev.TotalWorkingDays),
			fmt.Sprintf("Status: %s", statusLabel),
		)

		writeLine("BEGIN:VEVENT")
		writeLine(fmt.Sprintf("UID:leave-%s@ranah.hris", ev.RequestID.String()))
		writeLine("DTSTAMP:" + dtStamp)
		writeLine("DTSTART;VALUE=DATE:" + start.Format("20060102"))
		writeLine("DTEND;VALUE=DATE:" + endExc.Format("20060102"))
		writeLine("SUMMARY:" + escapeICSText(summary))
		writeLine("DESCRIPTION:" + escapeICSText(strings.Join(descParts, "\n")))
		writeLine("CATEGORIES:CUTI")
		writeLine("STATUS:" + status)
		writeLine("END:VEVENT")
	}

	writeLine("END:VCALENDAR")

	return &ExportFile{
		Data:        []byte(b.String()),
		ContentType: "text/calendar; charset=utf-8",
		FileName:    fmt.Sprintf("kalender-cuti-%04d-%02d.ics", cal.Year, cal.Month),
	}, nil
}

func escapeICSText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, ";", `\;`)
	s = strings.ReplaceAll(s, ",", `\,`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	return s
}
