package mailer

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

const (
	smtpDialTimeout = 10 * time.Second
	smtpOpTimeout   = 15 * time.Second
)

type Mailer struct {
	addr    string
	from    string
	user    string
	pass    string
	tlsMode string // required | opportunistic | none
}

func New(addr, from string) *Mailer {
	return &Mailer{addr: addr, from: from, tlsMode: "opportunistic"}
}

func NewWithOptions(addr, from, user, pass, tlsMode string) *Mailer {
	if tlsMode == "" {
		tlsMode = "opportunistic"
	}
	return &Mailer{addr: addr, from: from, user: user, pass: pass, tlsMode: strings.ToLower(tlsMode)}
}

func sanitize(s string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(s)
}

// Send mengirim email teks via SMTP dengan batas waktu koneksi & operasi agar tidak menggantung worker HTTP.
func (m *Mailer) Send(to, subject, body string) error {
	fromAddr, err := mail.ParseAddress(m.from)
	if err != nil {
		return err
	}
	toAddr, err := mail.ParseAddress(to)
	if err != nil {
		return err
	}
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n",
		sanitize(m.from), sanitize(toAddr.Address), sanitize(subject), time.Now().Format(time.RFC1123Z), body)

	host, _, err := net.SplitHostPort(m.addr)
	if err != nil {
		return err
	}
	conn, err := net.DialTimeout("tcp", m.addr, smtpDialTimeout)
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(smtpOpTimeout))

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer client.Close()

	if m.tlsMode != "none" {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
				return err
			}
		} else if m.tlsMode == "required" {
			return errors.New("server SMTP tidak mendukung STARTTLS sedangkan SMTP_TLS_MODE=required")
		}
	}
	if m.user != "" {
		auth := smtp.PlainAuth("", m.user, m.pass, host)
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	if err := client.Mail(fromAddr.Address); err != nil {
		return err
	}
	if err := client.Rcpt(toAddr.Address); err != nil {
		return err
	}
	wc, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := wc.Write([]byte(msg)); err != nil {
		_ = wc.Close()
		return err
	}
	if err := wc.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func (m *Mailer) SendActivation(to, name, link string) error {
	return m.Send(to, "Aktivasi Akun HRIS Anda", fmt.Sprintf(
		"Halo %s,\n\nAkun HRIS Anda telah dibuat. Klik tautan berikut untuk mengatur password dan mengaktifkan akun (berlaku 48 jam, sekali pakai):\n\n%s\n\nJika Anda tidak merasa mendaftar, abaikan email ini.\n", name, link))
}
