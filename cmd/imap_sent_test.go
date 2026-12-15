package main

import (
	"encoding/json"
	"net"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"
	"time"

	koanfjson "github.com/knadh/koanf/parsers/json"
	"github.com/knadh/koanf/providers/rawbytes"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/listmonk/internal/messenger/email"
	"github.com/knadh/listmonk/models"
	"github.com/knadh/smtppool/v2"
)

func TestIMAPSettings(t *testing.T) {
	cur := defaultSettings(t)
	cur.SMTP[0].UUID = "acbd1234-1111-4111-8111-111111111111"
	cur.SMTP[0].IMAPSent = models.IMAPSent{
		Enabled: true, Host: "imap.example.org", Port: 993, TLSType: "TLS",
		Username: "user", Password: "private", Folder: "Sent",
	}
	s := defaultSettings(t)
	s.SMTP[0] = cur.SMTP[0]
	maskSettings(&s)
	if s.SMTP[0].IMAPSent.Password != strings.Repeat(pwdMask, 7) {
		t.Fatal("IMAP password not masked")
	}
	s.SMTP[0].IMAPSent.Password = ""
	s.SMTP[0].IMAPSent.Folder = "INBOX.Sent"
	app := settingsTestApp(t)
	if err := app.prepareSettings(&s, cur); err != nil {
		t.Fatal(err)
	}
	if s.SMTP[0].IMAPSent.Password != "private" {
		t.Fatal("IMAP password not preserved")
	}
	if err := validateSettings(s); err != nil {
		t.Fatal(err)
	}

	// The same nested JSON is loaded for the default and named messengers.
	b, err := json.Marshal(s.SMTP[0])
	if err != nil {
		t.Fatal(err)
	}
	k := koanf.New(".")
	if err := k.Load(rawbytes.Provider(b), koanfjson.Parser()); err != nil {
		t.Fatal(err)
	}
	var srv email.Server
	if err := configureSentCopy(&srv, k, "https://example.org", nil); err != nil || srv.SentCopy == nil {
		t.Fatalf("IMAP copy not configured: %v", err)
	}
	s.SMTP[0].IMAPSent.Password = ""
	s.SMTP[0].IMAPSent.Host = "other.example.org"
	if err := app.prepareSettings(&s, cur); err != nil {
		t.Fatal(err)
	}
	if s.SMTP[0].IMAPSent.Password != "" || validateSettings(s) == nil {
		t.Fatal("host change must require an explicit password")
	}
}

func TestSentCopyAfterSMTP(t *testing.T) {
	for _, accepted := range []bool{true, false} {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		wire := make(chan mail.Header, 1)
		go func() {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close()
			c.SetDeadline(time.Now().Add(5 * time.Second))
			p := textproto.NewConn(c)
			p.PrintfLine("220 localhost ESMTP")
			for {
				line, err := p.ReadLine()
				if err != nil {
					return
				}
				switch line {
				case "DATA":
					p.PrintfLine("354 send message")
					msg, err := mail.ReadMessage(p.DotReader())
					if err != nil {
						t.Error(err)
						return
					}
					wire <- msg.Header
					if !accepted {
						p.PrintfLine("550 rejected")
						return
					}
					p.PrintfLine("250 accepted")
				case "QUIT":
					p.PrintfLine("221 bye")
					return
				default:
					p.PrintfLine("250 OK")
				}
			}
		}()

		s := email.Server{FromAddresses: []string{"example.org"}, TLSType: "none"}
		s.Host, s.Port, s.MaxConns = "127.0.0.1", ln.Addr().(*net.TCPAddr).Port, 2
		s.IdleTimeout = time.Second
		var copies int
		s.SentCopy = func(em smtppool.Email) {
			copies++
			h := <-wire
			for _, k := range []string{"Date", "Message-Id"} {
				if h.Get(k) == "" || h.Get(k) != em.Headers.Get(k) {
					t.Errorf("wrong %s", k)
				}
			}
		}
		other := s
		other.FromAddresses = []string{"other.org"}
		other.SentCopy = func(smtppool.Email) { t.Error("wrong SMTP mailbox") }
		msgr, err := email.New("email", other, s)
		if err != nil {
			t.Fatal(err)
		}
		err = msgr.Push(models.Message{From: "a@example.org", To: []string{"b@example.org"}, Body: []byte("body")})
		msgr.Close()
		if accepted && (err != nil || copies != 1) || !accepted && (err == nil || copies != 0) {
			t.Fatalf("accepted=%v, copies=%d, error=%v", accepted, copies, err)
		}
	}
}
