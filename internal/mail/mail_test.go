package mail

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"strings"
	"testing"

	"github.com/totti786/bayanat/internal/config"
)

// server accepts one message and returns it.
func server(t *testing.T) (config.SMTP, <-chan []byte) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan []byte, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		say := func(s string) { io.WriteString(c, s+"\r\n") }
		say("220 test")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			switch cmd := strings.ToUpper(strings.TrimSpace(line)); {
			case strings.HasPrefix(cmd, "EHLO"):
				say("250 test")
			case cmd == "DATA":
				say("354 go")
				var b bytes.Buffer
				for {
					l, err := r.ReadString('\n')
					if err != nil || l == ".\r\n" {
						break
					}
					b.WriteString(l)
				}
				got <- b.Bytes()
				say("250 ok")
			case cmd == "QUIT":
				say("221 bye")
				return
			default:
				say("250 ok")
			}
		}
	}()
	t.Cleanup(func() { l.Close() })
	host, port, _ := net.SplitHostPort(l.Addr().String())
	return config.SMTP{Host: host, Port: port, From: "شركة النور <billing@noor.example>"}, got
}

func TestSend(t *testing.T) {
	c, got := server(t)
	pdf := bytes.Repeat([]byte("%PDF"), 100)
	err := Send(context.Background(), c, Message{To: "ap@skyline.example", Subject: "فاتورة INV-001\r\nBcc: evil@example.com", Text: "مرحباً", HTML: "<p>مرحباً</p>",
		Files: []File{{Name: "INV-001.pdf", Type: "application/pdf", Data: pdf}}})
	if err != nil {
		t.Fatal(err)
	}
	m, err := mail.ReadMessage(bytes.NewReader(<-got))
	if err != nil {
		t.Fatal(err)
	}
	subject, _ := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
	if subject != "فاتورة INV-001 Bcc: evil@example.com" || m.Header.Get("Bcc") != "" {
		t.Errorf("subject %q", subject)
	}
	if from, err := m.Header.AddressList("From"); err != nil || from[0].Name != "شركة النور" {
		t.Errorf("from %v %v", from, err)
	}
	_, p, _ := mime.ParseMediaType(m.Header.Get("Content-Type"))
	mr := multipart.NewReader(m.Body, p["boundary"])
	alt, err := mr.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	_, ap, _ := mime.ParseMediaType(alt.Header.Get("Content-Type"))
	ar := multipart.NewReader(alt, ap["boundary"])
	for _, want := range []string{"مرحباً", "<p>مرحباً</p>"} {
		part, err := ar.NextPart()
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := io.ReadAll(base64.NewDecoder(base64.StdEncoding, part)); string(b) != want {
			t.Errorf("part %q, want %q", b, want)
		}
	}
	file, err := mr.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(base64.NewDecoder(base64.StdEncoding, file)); !bytes.Equal(b, pdf) || file.FileName() != "INV-001.pdf" {
		t.Errorf("attachment %s, %d bytes", file.FileName(), len(b))
	}
	if _, err := mr.NextPart(); err != io.EOF {
		t.Error("trailing parts")
	}
}

func TestBadRecipient(t *testing.T) {
	c, _ := server(t)
	if err := Send(context.Background(), c, Message{To: "a@b.example\r\nRCPT TO:<x@y>"}); err == nil {
		t.Error("accepted an address with a line break")
	}
}
