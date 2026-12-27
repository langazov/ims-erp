package auth

import (
	"bufio"
	"context"
	"io"
	"mime"
	"net"
	"net/mail"
	"strings"
	"testing"

	"github.com/ims-erp/system/internal/config"
	"github.com/ims-erp/system/internal/lang"
	"github.com/ims-erp/system/pkg/logger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// receiveMail accepts one mail over SMTP and returns the port and a channel with its text.
func receiveMail(t *testing.T) (int, <-chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	received := make(chan string, 1)
	go func() {
		defer close(received)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = io.WriteString(conn, "220 test\r\n")
		var body strings.Builder
		inData := false
		for lines := bufio.NewScanner(conn); lines.Scan(); {
			line := lines.Text()
			answer := "250 ok\r\n"
			switch {
			case inData && line == ".":
				inData = false
				received <- body.String()
			case inData:
				body.WriteString(line + "\r\n")
				continue
			case line == "DATA":
				inData, answer = true, "354 go on\r\n"
			case line == "QUIT":
				answer = "221 bye\r\n"
			}
			_, _ = io.WriteString(conn, answer)
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port, received
}

func TestSendPasswordLink_Languages(t *testing.T) {
	log, err := logger.New(logger.Config{Level: "error", Format: "console", ServiceName: "test"})
	require.NoError(t, err)
	tests := []struct {
		language      lang.Language
		subject, text string
	}{
		{lang.English, "Set your password", "Open this link to choose your password:"},
		{lang.Bulgarian, "Задайте паролата си", "Отворете тази връзка, за да изберете паролата си:"},
	}
	for _, tt := range tests {
		t.Run(string(tt.language), func(t *testing.T) {
			port, received := receiveMail(t)
			mailer := NewSMTPMailer(config.SMTPConfig{Host: "127.0.0.1", Port: port, From: "erp@example.com"}, "https://erp.example.com/", log)
			require.NoError(t, mailer.SendPasswordLink(lang.With(context.Background(), tt.language), "ana@example.com", "a+b"))

			raw := <-received
			message, err := mail.ReadMessage(strings.NewReader(raw))
			require.NoError(t, err)
			subject, err := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
			require.NoError(t, err)
			assert.Equal(t, tt.subject, subject)
			headers, _, _ := strings.Cut(raw, "\r\n\r\n")
			assert.NotRegexp(t, `[^\x00-\x7F]`, headers, "headers may only hold ASCII")
			body, err := io.ReadAll(message.Body)
			require.NoError(t, err)
			assert.Contains(t, string(body), tt.text)
			assert.Contains(t, string(body), "https://erp.example.com/reset-password?token=a%2Bb")
		})
	}
}

func TestSendPasswordLink_RefusesHeaderInjection(t *testing.T) {
	mailer := NewSMTPMailer(config.SMTPConfig{Host: "127.0.0.1", Port: 1}, "", nil)
	assert.Error(t, mailer.SendPasswordLink(context.Background(), "a@example.com\r\nBcc: b@example.com", "x"))
}
