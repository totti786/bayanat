// Package mail sends email over SMTP.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/totti786/bayanat/internal/config"
)

// File is an attachment.
type File struct {
	Name, Type string
	Data       []byte
}

// Message is an email with a plain and a rich version of the same text.
type Message struct {
	To, Subject string
	Text, HTML  string
	ReplyTo     string
	Files       []File
}

// Send delivers a message, encrypted whenever the server can.
func Send(ctx context.Context, c config.SMTP, m Message) error {
	from, err := mail.ParseAddress(c.From)
	if err != nil {
		return fmt.Errorf("SMTP_FROM: %w", err)
	}
	to, err := mail.ParseAddress(m.To)
	if err != nil {
		return fmt.Errorf("recipient: %w", err)
	}
	body, err := build(from, to, m)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(c.Host, c.Port))
	if err != nil {
		return err
	}
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	secure := &tls.Config{ServerName: c.Host}
	if c.TLS {
		conn = tls.Client(conn, secure)
	}
	s, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer s.Close()
	if ok, _ := s.Extension("STARTTLS"); ok && !c.TLS {
		if err := s.StartTLS(secure); err != nil {
			return err
		}
	}
	if c.User != "" {
		_, kinds := s.Extension("AUTH")
		var auth smtp.Auth = smtp.PlainAuth("", c.User, c.Pass, c.Host)
		if !strings.Contains(kinds, "PLAIN") && strings.Contains(kinds, "LOGIN") {
			auth = login{c.User, c.Pass}
		}
		if err := s.Auth(auth); err != nil {
			return err
		}
	}
	if err := s.Mail(from.Address); err != nil {
		return err
	}
	if err := s.Rcpt(to.Address); err != nil {
		return err
	}
	w, err := s.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(body); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return s.Quit()
}

// login is the AUTH LOGIN mechanism some servers insist on.
type login struct{ user, pass string }

func (l login) Start(info *smtp.ServerInfo) (string, []byte, error) {
	if !info.TLS {
		return "", nil, errors.New("refusing to send a password over an unencrypted connection")
	}
	return "LOGIN", nil, nil
}

func (l login) Next(prompt []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	if strings.HasPrefix(strings.ToLower(string(prompt)), "user") {
		return []byte(l.user), nil
	}
	return []byte(l.pass), nil
}

func build(from, to *mail.Address, m Message) ([]byte, error) {
	var b bytes.Buffer
	header := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	_, domain, _ := strings.Cut(from.Address, "@")
	header("From", from.String())
	header("To", to.String())
	if m.ReplyTo != "" {
		if a, err := mail.ParseAddress(m.ReplyTo); err == nil {
			header("Reply-To", a.String())
		}
	}
	header("Subject", mime.BEncoding.Encode("utf-8", strings.Join(strings.Fields(m.Subject), " ")))
	header("Date", time.Now().Format(time.RFC1123Z))
	header("Message-ID", "<"+strings.ToLower(rand.Text())+"@"+domain+">")
	header("MIME-Version", "1.0")

	outer, inner := "mixed-"+rand.Text(), "alt-"+rand.Text()
	part := func(kind string, data []byte, extra ...string) {
		header("Content-Type", kind)
		for _, e := range extra {
			b.WriteString(e + "\r\n")
		}
		header("Content-Transfer-Encoding", "base64")
		b.WriteString("\r\n")
		e := base64.StdEncoding.EncodeToString(data)
		for len(e) > 76 {
			b.WriteString(e[:76] + "\r\n")
			e = e[76:]
		}
		b.WriteString(e + "\r\n")
	}
	header("Content-Type", `multipart/mixed; boundary="`+outer+`"`)
	b.WriteString("\r\n--" + outer + "\r\n")
	header("Content-Type", `multipart/alternative; boundary="`+inner+`"`)
	b.WriteString("\r\n--" + inner + "\r\n")
	part("text/plain; charset=utf-8", []byte(m.Text))
	b.WriteString("--" + inner + "\r\n")
	part("text/html; charset=utf-8", []byte(m.HTML))
	b.WriteString("--" + inner + "--\r\n")
	for _, f := range m.Files {
		b.WriteString("--" + outer + "\r\n")
		part(f.Type, f.Data, "Content-Disposition: "+mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
	}
	b.WriteString("--" + outer + "--\r\n")
	return b.Bytes(), nil
}
