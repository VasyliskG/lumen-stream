package letter

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"
)

const (
	// sendTimeout bounds one letter. It is shorter than the minute after which
	// another process may take the letter.
	sendTimeout = 20 * time.Second
	// tlsPort is the port where the connection is encrypted from the first byte.
	tlsPort = "465"
)

// errRefused means that the mail server will never take this letter.
var errRefused = errors.New("the mail server refuses the recipient")

// SMTP is the mail server and the sender of the letters.
type SMTP struct {
	// Addr is host:port. Without it the platform sends no letters.
	Addr     string
	Username string
	Password string
	From     mail.Address
	// RequireTLS refuses a server without encryption: the letters have secret links.
	RequireTLS bool
}

// send delivers a message. Its errors never contain the recipient or the text.
func (s SMTP) send(ctx context.Context, to string, message []byte) error {
	host, port, err := net.SplitHostPort(s.Addr)
	if err != nil {
		return fmt.Errorf("address of the mail server: %w", err)
	}
	// A stop of the process does not cut a letter in the middle: nobody would know
	// whether it has gone.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendTimeout)
	defer cancel()
	settings := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}

	var conn net.Conn
	if port == tlsPort {
		conn, err = (&tls.Dialer{Config: settings}).DialContext(ctx, "tcp", s.Addr)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", s.Addr)
	}
	if err != nil {
		return fmt.Errorf("connect to the mail server: %w", err)
	}
	defer func() { _ = conn.Close() }()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return fmt.Errorf("connect to the mail server: %w", err)
	}

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return step("greeting", err)
	}
	if err := client.Hello(s.domain()); err != nil {
		return step("EHLO", err)
	}
	if port != tlsPort {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(settings); err != nil {
				return step("STARTTLS", err)
			}
		} else if s.RequireTLS {
			return errors.New("the mail server has no encryption")
		}
	}
	if s.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.Username, s.Password, host)); err != nil {
			return step("AUTH", err)
		}
	}
	if err := client.Mail(s.From.Address); err != nil {
		return step("MAIL", err)
	}
	if err := client.Rcpt(to); err != nil {
		var answer *textproto.Error
		if errors.As(err, &answer) && answer.Code >= 500 {
			return fmt.Errorf("%w: code %d", errRefused, answer.Code)
		}
		return step("RCPT", err)
	}
	body, err := client.Data()
	if err != nil {
		return step("DATA", err)
	}
	if _, err := body.Write(message); err != nil {
		return step("DATA", err)
	}
	if err := body.Close(); err != nil {
		return step("DATA", err)
	}
	// The letter is accepted, so a failure of the farewell changes nothing.
	_ = client.Quit()
	return nil
}

// step hides the words of the server, because they often repeat the recipient.
func step(name string, err error) error {
	var answer *textproto.Error
	if errors.As(err, &answer) {
		return fmt.Errorf("%s: the mail server answers %d", name, answer.Code)
	}
	return fmt.Errorf("%s: %w", name, err)
}

func (s SMTP) domain() string {
	_, domain, _ := strings.Cut(s.From.Address, "@")
	return domain
}
