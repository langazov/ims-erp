package mail

import (
	"context"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"

	"github.com/ims-erp/system/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncodeAttachment(t *testing.T) {
	data := []byte(strings.Repeat("%PDF фактура ", 50))
	raw := Message{To: "ann@example.com", ReplyTo: "office@example.com", Subject: "Фактура 1", Text: "Първи\nвтори",
		Attachment: &Attachment{Name: "Фактура.pdf", ContentType: "application/pdf", Data: data}}.encode("ERP <erp@example.com>")
	message, err := mail.ReadMessage(strings.NewReader(string(raw)))
	require.NoError(t, err)
	assert.Equal(t, "office@example.com", message.Header.Get("Reply-To"))
	subject, err := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
	require.NoError(t, err)
	assert.Equal(t, "Фактура 1", subject)
	_, parameters, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	require.NoError(t, err)
	parts := multipart.NewReader(message.Body, parameters["boundary"])
	text, err := parts.NextPart()
	require.NoError(t, err)
	body, _ := io.ReadAll(text)
	assert.Equal(t, "Първи\r\nвтори", strings.TrimSpace(string(body)))
	file, err := parts.NextPart()
	require.NoError(t, err)
	assert.Equal(t, "Фактура.pdf", file.FileName())
	got, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, file))
	require.NoError(t, err)
	assert.Equal(t, data, got)
	_, err = parts.NextPart()
	assert.Equal(t, io.EOF, err)
}

func TestSend(t *testing.T) {
	assert.Nil(t, NewSender(config.SMTPConfig{}))
	sender := NewSender(config.SMTPConfig{Host: "127.0.0.1", Port: 1, From: "erp@example.com"})
	assert.ErrorContains(t, sender.Send(context.Background(), Message{To: "a@example.com\r\nBcc: b@example.com"}), "invalid")
	assert.ErrorContains(t, sender.Send(context.Background(), Message{To: "a@example.com", ReplyTo: "x\nBcc: y"}), "invalid")
	assert.ErrorContains(t, sender.Send(context.Background(), Message{To: "a@example.com"}), "failed to send mail")
}
