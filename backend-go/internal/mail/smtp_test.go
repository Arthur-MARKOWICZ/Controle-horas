package mail_test

import (
	"bufio"
	"context"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"strings"
	"testing"
	"time"

	"controle-horas/backend-go/internal/auth"
	"controle-horas/backend-go/internal/mail"
)

var _ auth.PasswordResetEmailSender = (*mail.SMTPPasswordResetSender)(nil)

const resetURL = "https://app.example.com/reset-password?token=abc_DEF-123"

func TestPasswordResetMessage(t *testing.T) {
	raw := mail.PasswordResetMessage("Controle <no-reply@example.com>", "ana@example.com", resetURL, time.Date(2026, 7, 14, 15, 0, 0, 0, time.UTC))
	message, err := netmail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
	if err != nil || subject != "Redefinição de senha — Controle de horas" {
		t.Fatalf("subject %q %v", subject, err)
	}
	if message.Header.Get("From") != "Controle <no-reply@example.com>" || message.Header.Get("To") != "ana@example.com" ||
		!strings.HasPrefix(message.Header.Get("Content-Type"), "text/plain; charset=utf-8") {
		t.Fatalf("headers %v", message.Header)
	}
	body, err := io.ReadAll(quotedprintable.NewReader(message.Body))
	if err != nil {
		t.Fatal(err)
	}
	want := "Recebemos uma solicitação para redefinir sua senha. Use este link em até 30 minutos:\n" + resetURL +
		"\n\nSe não foi você, ignore este e-mail."
	if strings.ReplaceAll(string(body), "\r\n", "\n") != want {
		t.Fatalf("body %q", body)
	}
}

func TestNewSender_RejectsInvalidConfiguration(t *testing.T) {
	for _, smtpURL := range []string{"http://mail.example.com", "smtp://", "::"} {
		if _, err := mail.NewSMTPPasswordResetSender(smtpURL, "a@b.co"); err == nil {
			t.Errorf("%q accepted", smtpURL)
		}
	}
	if _, err := mail.NewSMTPPasswordResetSender("smtp://mail.example.com", "not an address"); err == nil {
		t.Error("invalid from accepted")
	}
}

func TestNewSender_AcceptsAppPasswordWithSpaces(t *testing.T) {
	// Gmail-style app passwords are often pasted with spaces; nodemailer accepts them.
	sender, err := mail.NewSMTPPasswordResetSender(
		"smtp://user%40example.com:abcd efgh ijkl mnop@smtp.example.com:587",
		"noreply@example.com",
	)
	if err != nil {
		t.Fatal(err)
	}
	if sender == nil {
		t.Fatal("expected sender")
	}
}

func TestNewSender_AcceptsDisplayNameWithoutAngles(t *testing.T) {
	// Nodemailer accepts "Name email@host"; Go's net/mail needs "Name <email@host>".
	for _, from := range []string{
		"Controle de Horas noreply@example.com",
		`"Controle de Horas noreply@example.com"`,
		`"Controle de Horas <noreply@example.com>"`,
	} {
		sender, err := mail.NewSMTPPasswordResetSender("smtp://mail.example.com:587", from)
		if err != nil {
			t.Fatalf("%q: %v", from, err)
		}
		if sender == nil {
			t.Fatalf("%q: expected sender", from)
		}
	}
}

func TestSender_DeliversThroughSMTP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	received := make(chan []string, 1)
	go serveOnce(t, listener, received)

	sender, err := mail.NewSMTPPasswordResetSender("smtp://"+listener.Addr().String(), "Controle <no-reply@example.com>")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sender.SendPasswordReset(ctx, "ana@example.com", resetURL); err != nil {
		t.Fatal(err)
	}
	commands := <-received
	joined := strings.Join(commands, "\n")
	if !strings.Contains(joined, "MAIL FROM:<no-reply@example.com>") || !strings.Contains(joined, "RCPT TO:<ana@example.com>") ||
		!strings.Contains(joined, "abc_DEF-123") {
		t.Fatalf("session:\n%s", joined)
	}
}

// serveOnce is a minimal SMTP server: no extensions, accepts one message.
func serveOnce(t *testing.T, listener net.Listener, received chan<- []string) {
	connection, err := listener.Accept()
	if err != nil {
		return
	}
	defer connection.Close()
	reader := bufio.NewReader(connection)
	write := func(line string) { _, _ = connection.Write([]byte(line + "\r\n")) }
	var lines []string
	write("220 localhost ESMTP test")
	inData := false
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			received <- lines
			return
		}
		line = strings.TrimRight(line, "\r\n")
		lines = append(lines, line)
		if inData {
			if line == "." {
				inData = false
				write("250 OK queued")
			}
			continue
		}
		switch command := strings.ToUpper(strings.SplitN(line, " ", 2)[0]); command {
		case "EHLO", "HELO":
			write("250 localhost")
		case "MAIL", "RCPT", "RSET", "NOOP":
			write("250 OK")
		case "DATA":
			inData = true
			write("354 End data with <CR><LF>.<CR><LF>")
		case "QUIT":
			write("221 Bye")
			received <- lines
			return
		default:
			write("502 not implemented")
		}
	}
}
