package mailer

import (
	"fmt"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

type Mailer struct {
	addr string
	from string
}

func New(addr, from string) *Mailer { return &Mailer{addr: addr, from: from} }

func sanitize(s string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(s)
}

// Send mengirim email teks via SMTP (Mailpit pada lokal). Untuk produksi tambahkan TLS/auth saat memilih provider.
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
	return smtp.SendMail(m.addr, nil, fromAddr.Address, []string{toAddr.Address}, []byte(msg))
}

func (m *Mailer) SendActivation(to, name, link string) error {
	return m.Send(to, "Aktivasi Akun HRIS Anda", fmt.Sprintf(
		"Halo %s,\n\nAkun HRIS Anda telah dibuat. Klik tautan berikut untuk mengatur password dan mengaktifkan akun (berlaku 48 jam, sekali pakai):\n\n%s\n\nJika Anda tidak merasa mendaftar, abaikan email ini.\n", name, link))
}
