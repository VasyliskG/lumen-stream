package testenv

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/textproto"
	"strings"
	"sync"
	"testing"
)

// Letter is a message that Mailbox has received.
type Letter struct {
	To      string
	Subject string
	ID      string
	Text    string
	HTML    string
}

// Mailbox is a mail server that keeps the letters in memory.
type Mailbox struct {
	Addr string

	mu       sync.Mutex
	letters  []Letter
	failures map[string]string
}

// NewMailbox starts a mail server without encryption.
func NewMailbox(t *testing.T) *Mailbox {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	box := &Mailbox{Addr: listener.Addr().String(), failures: map[string]string{}}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				if err := box.serve(conn); err != nil {
					t.Errorf("mailbox: %v", err)
				}
			}()
		}
	}()
	return box
}

// Fail makes the server answer the command, for example RCPT, with this line. An
// empty line repairs it.
func (b *Mailbox) Fail(command, answer string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures[command] = answer
}

// Take returns the received letters and forgets them.
func (b *Mailbox) Take() []Letter {
	b.mu.Lock()
	defer b.mu.Unlock()
	letters := b.letters
	b.letters = nil
	return letters
}

func (b *Mailbox) serve(conn net.Conn) error {
	reader := textproto.NewReader(bufio.NewReader(conn))
	say := func(line string) { _, _ = fmt.Fprintf(conn, "%s\r\n", line) }
	say("220 mailbox")
	to := ""
	for {
		line, err := reader.ReadLine()
		if err != nil {
			return nil // the client has gone
		}
		command, _, _ := strings.Cut(line, " ")
		b.mu.Lock()
		failure := b.failures[command]
		b.mu.Unlock()
		if failure != "" {
			say(failure)
			continue
		}
		switch command {
		case "RCPT":
			to = strings.Trim(strings.TrimPrefix(line, "RCPT TO:"), "<>")
			say("250 ok")
		case "DATA":
			say("354 go on")
			letter, err := parseLetter(reader.DotReader())
			if err != nil {
				return err
			}
			letter.To = to
			b.mu.Lock()
			b.letters = append(b.letters, letter)
			b.mu.Unlock()
			say("250 ok")
		case "QUIT":
			say("221 bye")
			return nil
		default:
			say("250 ok")
		}
	}
}

func parseLetter(raw io.Reader) (Letter, error) {
	message, err := mail.ReadMessage(raw)
	if err != nil {
		return Letter{}, err
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
	if err != nil {
		return Letter{}, err
	}
	letter := Letter{Subject: subject, ID: message.Header.Get("Message-ID")}
	_, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil {
		return Letter{}, err
	}
	parts := multipart.NewReader(message.Body, params["boundary"])
	for {
		part, err := parts.NextRawPart()
		if errors.Is(err, io.EOF) {
			return letter, nil
		}
		if err != nil {
			return Letter{}, err
		}
		content, err := io.ReadAll(quotedprintable.NewReader(part))
		if err != nil {
			return Letter{}, err
		}
		if strings.HasPrefix(part.Header.Get("Content-Type"), "text/html") {
			letter.HTML = string(content)
		} else {
			letter.Text = string(content)
		}
	}
}
