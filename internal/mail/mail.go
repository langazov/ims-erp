// Package mail sends email through the configured SMTP server.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"mime"
	"net/mail"
	"net/smtp"
	"strings"

	"github.com/ims-erp/system/internal/config"
)

// Message is an email with plain text.
type Message struct {
	To, Subject, Text string
	ReplyTo           string // optional
	Attachment        *Attachment
}

// Attachment is a file sent with an email.
type Attachment struct {
	Name, ContentType string
	Data              []byte
}

// Sender sends email.
type Sender struct{ config config.SMTPConfig }

// NewSender returns nil if no SMTP host is configured.
func NewSender(cfg config.SMTPConfig) *Sender {
	if cfg.Host == "" {
		return nil
	}
	return &Sender{cfg}
}

// Send hands a message to the SMTP server.
func (s *Sender) Send(_ context.Context, m Message) error {
	for _, address := range []string{m.To, m.ReplyTo} {
		if strings.ContainsAny(address, "\r\n") {
			return fmt.Errorf("invalid email address")
		}
	}
	from := s.config.From
	if parsed, err := mail.ParseAddress(from); err == nil {
		from = parsed.Address
	}
	var credentials smtp.Auth
	if s.config.Username != "" {
		credentials = smtp.PlainAuth("", s.config.Username, s.config.Password, s.config.Host)
	}
	if err := smtp.SendMail(fmt.Sprintf("%s:%d", s.config.Host, s.config.Port), credentials, from, []string{m.To}, m.encode(s.config.From)); err != nil {
		return fmt.Errorf("failed to send mail: %w", err)
	}
	return nil
}

func (m Message) encode(from string) []byte {
	var out bytes.Buffer
	header := func(name, value string) { out.WriteString(name + ": " + value + "\r\n") }
	header("From", from)
	header("To", m.To)
	if m.ReplyTo != "" {
		header("Reply-To", m.ReplyTo)
	}
	header("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	header("MIME-Version", "1.0")
	text := strings.ReplaceAll(strings.ReplaceAll(m.Text, "\r\n", "\n"), "\n", "\r\n") + "\r\n"
	if m.Attachment == nil {
		header("Content-Type", "text/plain; charset=utf-8")
		header("Content-Transfer-Encoding", "8bit")
		out.WriteString("\r\n" + text)
		return out.Bytes()
	}
	random := make([]byte, 16)
	_, _ = rand.Read(random)
	boundary := hex.EncodeToString(random)
	header("Content-Type", `multipart/mixed; boundary="`+boundary+`"`)
	out.WriteString("\r\n--" + boundary + "\r\n")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "8bit")
	out.WriteString("\r\n" + text + "--" + boundary + "\r\n")
	header("Content-Type", m.Attachment.ContentType)
	header("Content-Transfer-Encoding", "base64")
	header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": m.Attachment.Name}))
	out.WriteString("\r\n")
	encoded := base64.StdEncoding.EncodeToString(m.Attachment.Data)
	for len(encoded) > 76 {
		out.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}
	out.WriteString(encoded + "\r\n--" + boundary + "--\r\n")
	return out.Bytes()
}
