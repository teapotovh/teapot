package sendmail

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type smtpMessage struct {
	helo string
	from string
	to   string
	body string
}

func startTestSMTPServer(t *testing.T) (string, <-chan smtpMessage) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	messages := make(chan smtpMessage, 1)

	go func() {
		defer func() {
			_ = listener.Close()
		}()

		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() {
			_ = conn.Close()
		}()

		reader := bufio.NewReader(conn)
		writer := bufio.NewWriter(conn)

		write := func(response string) bool {
			if _, err := writer.WriteString(response); err != nil {
				return false
			}

			return writer.Flush() == nil
		}

		if !write("220 localhost ESMTP\r\n") {
			return
		}

		var message smtpMessage

		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}

			command := strings.TrimSpace(line)

			switch {
			case strings.HasPrefix(command, "EHLO"), strings.HasPrefix(command, "HELO"):
				if fields := strings.Fields(command); len(fields) > 1 {
					message.helo = fields[1]
				}

				if !write("250-localhost\r\n250-8BITMIME\r\n250 OK\r\n") {
					return
				}
			case strings.HasPrefix(command, "MAIL FROM:"):
				message.from = strings.TrimSpace(strings.TrimPrefix(command, "MAIL FROM:"))

				if !write("250 OK\r\n") {
					return
				}
			case strings.HasPrefix(command, "RCPT TO:"):
				message.to = strings.TrimSpace(strings.TrimPrefix(command, "RCPT TO:"))

				if !write("250 OK\r\n") {
					return
				}
			case command == "DATA":
				if !write("354 End data with <CR><LF>.<CR><LF>\r\n") {
					return
				}

				var body strings.Builder

				for {
					dataLine, err := reader.ReadString('\n')
					if err != nil {
						return
					}

					if dataLine == ".\r\n" {
						break
					}

					body.WriteString(dataLine)
				}

				message.body = body.String()

				if !write("250 OK\r\n") {
					return
				}
			case command == "QUIT":
				write("221 Bye\r\n")

				messages <- message

				return
			default:
				if !write("250 OK\r\n") {
					return
				}
			}
		}
	}()

	return listener.Addr().String(), messages
}

func TestSend(t *testing.T) {
	t.Parallel()

	address, messages := startTestSMTPServer(t)

	mailer, err := NewSendMail(SendMailConfig{
		Address: address,
		From:    "Sendmail <kontakte@example.com>",
		Timeout: 5 * time.Second,
	})
	require.NoError(t, err)

	body := "Hello Alice,\n\nOpen this link:\nhttps://example.com/recover/token\n"

	require.NoError(t, mailer.Send(context.Background(), "alice@example.com", "Password recovery", body))

	select {
	case message := <-messages:
		require.Equal(t, "example.com", message.helo)
		require.Contains(t, message.from, "kontakte@example.com")
		require.Contains(t, message.to, "alice@example.com")
		require.Regexp(t, `(?m)^From: "?Sendmail"? <kontakte@example\.com>\r?$`, message.body)
		require.Regexp(
			t,
			`(?m)^Message-ID: <[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}@example\.com>\r?$`,
			message.body,
		)
		require.Contains(t, message.body, "alice@example.com")
		require.Contains(t, message.body, "Subject: Password recovery")
		require.Contains(t, message.body, "Hello Alice,")
		require.Contains(t, message.body, "https://example.com/recover/token")
	case <-time.After(5 * time.Second):
		t.Fatal("SMTP server did not receive a message")
	}
}

func TestSendInvalidRecipient(t *testing.T) {
	t.Parallel()

	mailer, err := NewSendMail(SendMailConfig{
		Address: "127.0.0.1:1",
		From:    "kontakte@example.com",
		Timeout: time.Second,
	})
	require.NoError(t, err)

	require.Error(t, mailer.Send(context.Background(), "alice@example.com\nBcc: bob", "Subject", "body"))
}
