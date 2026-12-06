package domain

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// DefaultIndonesiaHolidayICSURL adalah feed publik resmi Google Calendar untuk Hari Libur Nasional & Cuti Bersama Indonesia (SKB 3 Menteri).
	DefaultIndonesiaHolidayICSURL = "https://calendar.google.com/calendar/ical/id.indonesian%23holiday%40group.v.calendar.google.com/public/basic.ics"
	HolidaySyncSourceGoogle       = "Google Calendar (Hari Libur Indonesia)"
	MaxHolidayICSBytes            = 2 << 20 // 2 MB
)

type SyncHolidaysRequest struct {
	Year              int  `json:"year"`
	OverwriteExisting bool `json:"overwrite_existing"`
}

type SyncHolidaysResult struct {
	Year     int       `json:"year"`
	Source   string    `json:"source"`
	Fetched  int       `json:"fetched"`
	Created  int       `json:"created"`
	Updated  int       `json:"updated"`
	Skipped  int       `json:"skipped"`
	Holidays []Holiday `json:"holidays"`
}

// ParseGoogleIndonesiaICS mem-parse berkas RFC 5545 (.ics) dari kalender hari libur Indonesia Google Calendar.
// Hanya hari libur resmi nasional & cuti bersama yang diambil; perayaan non-libur (seperti "Perayaan" / "Observance") disaring keluar.
func ParseGoogleIndonesiaICS(icsContent []byte, year int) ([]HolidayInput, error) {
	if !bytes.Contains(icsContent, []byte("BEGIN:VCALENDAR")) {
		return nil, errors.New("format berkas kalender (.ics) tidak valid")
	}

	lines := unfoldICSLines(string(icsContent))
	byDate := make(map[string]HolidayInput)

	inEvent := false
	var dtStart, dtEnd, summary, description string

	flush := func() {
		if dtStart == "" || summary == "" {
			return
		}
		if !isOfficialPublicHoliday(description, summary) {
			return
		}
		start, err := parseICSDate(dtStart)
		if err != nil {
			return
		}
		end := start.AddDate(0, 0, 1)
		if dtEnd != "" {
			if parsedEnd, err := parseICSDate(dtEnd); err == nil && parsedEnd.After(start) {
				end = parsedEnd
			}
		}
		// Batasi rentang maksimal 14 hari per event sebagai pengaman data anomali.
		if maxEnd := start.AddDate(0, 0, 14); end.After(maxEnd) {
			end = maxEnd
		}

		cleanName := truncateRunes(strings.TrimSpace(unescapeICSText(summary)), 150)
		if utf8.RuneCountInString(cleanName) < 2 {
			return
		}

		holType := HolidayNational
		deducts := false
		if isJointLeave(cleanName, description) {
			holType = HolidayJointLeave
			deducts = true
		}

		for cur := start; cur.Before(end); cur = cur.AddDate(0, 0, 1) {
			if year > 0 && cur.Year() != year {
				continue
			}
			iso := cur.Format("2006-01-02")
			cand := HolidayInput{
				HolidayDate:        iso,
				Name:               cleanName,
				HolidayType:        holType,
				DeductsAnnualLeave: deducts,
			}
			// Bila ada dua event resmi di tanggal yang sama, prioritaskan Libur Nasional dibanding Cuti Bersama.
			if prev, exists := byDate[iso]; !exists || (prev.HolidayType == HolidayJointLeave && cand.HolidayType == HolidayNational) {
				byDate[iso] = cand
			}
		}
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch trimmed {
		case "BEGIN:VEVENT":
			inEvent = true
			dtStart, dtEnd, summary, description = "", "", "", ""
			continue
		case "END:VEVENT":
			if inEvent {
				flush()
			}
			inEvent = false
			continue
		}
		if !inEvent {
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		prop := strings.ToUpper(line[:colon])
		val := strings.TrimSpace(line[colon+1:])
		if semi := strings.IndexByte(prop, ';'); semi >= 0 {
			prop = prop[:semi]
		}
		switch prop {
		case "DTSTART":
			dtStart = val
		case "DTEND":
			dtEnd = val
		case "SUMMARY":
			summary = val
		case "DESCRIPTION":
			description = val
		}
	}

	out := make([]HolidayInput, 0, len(byDate))
	for _, h := range byDate {
		out = append(out, h)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].HolidayDate < out[j].HolidayDate
	})
	return out, nil
}

func unfoldICSLines(raw string) []string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	rawLines := strings.Split(raw, "\n")
	out := make([]string, 0, len(rawLines))
	for _, l := range rawLines {
		if (strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t")) && len(out) > 0 {
			out[len(out)-1] += l[1:]
		} else {
			out = append(out, l)
		}
	}
	return out
}

func isOfficialPublicHoliday(description, summary string) bool {
	desc := strings.ToLower(strings.TrimSpace(unescapeICSText(description)))
	// Google Calendar Indonesia menandai hari non-libur dengan "Perayaan" / "Peringatan" / "Observance".
	if strings.Contains(desc, "perayaan") ||
		strings.Contains(desc, "peringatan") ||
		strings.Contains(desc, "observance") {
		return false
	}
	if desc == "" {
		return true
	}
	if strings.Contains(desc, "hari libur") ||
		strings.Contains(desc, "public holiday") ||
		strings.Contains(desc, "national holiday") ||
		strings.Contains(desc, "cuti bersama") ||
		strings.Contains(desc, "joint holiday") ||
		strings.Contains(desc, "joint leave") {
		return true
	}
	sum := strings.ToLower(unescapeICSText(summary))
	return strings.Contains(sum, "cuti bersama")
}

func isJointLeave(summary, description string) bool {
	s := strings.ToLower(summary)
	d := strings.ToLower(unescapeICSText(description))
	return strings.Contains(s, "cuti bersama") ||
		strings.Contains(s, "joint leave") ||
		strings.Contains(s, "joint holiday") ||
		strings.Contains(d, "cuti bersama")
}

func parseICSDate(v string) (time.Time, error) {
	v = strings.TrimSpace(v)
	if len(v) >= 8 {
		if t, err := time.Parse("20060102", v[:8]); err == nil {
			return t, nil
		}
	}
	if len(v) >= 10 {
		if t, err := time.Parse("2006-01-02", v[:10]); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("tanggal ICS tidak valid: %s", v)
}

func unescapeICSText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n', 'N':
				b.WriteByte(' ')
			case ',', ';', '\\':
				b.WriteByte(s[i])
			default:
				b.WriteByte(s[i])
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}
