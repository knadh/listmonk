package imapsent

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/knadh/listmonk/models"
	"github.com/knadh/smtppool/v2"
)

const (
	root  = "https://send.example.org/news"
	zero  = "00000000-0000-0000-0000-000000000000"
	camp  = "1b09c6be-3406-4556-b63c-c4a9d57f7a10"
	sub   = "aa306b24-bb25-43b0-949a-11552da2ed04"
	link  = root + "/link/87a45dce-f7d4-4a90-a76f-d675483588e6/"
	pixel = root + "/campaign/"
	unsub = root + "/subscription/"
	pair  = camp + "/" + sub
	dummy = zero + "/" + zero
)

func TestPreview(t *testing.T) {
	m := New(models.IMAPSent{}, root+"/", zero)
	for _, tc := range []struct{ in, want string }{
		{link + pair, link + dummy},
		{link + camp + "/" + zero + "?utm=one", link + dummy + "?utm=one"},
		{pixel + pair + "/px.png", pixel + dummy + "/px.png"},
		{unsub + pair, unsub + dummy},
		{unsub + pair + "?exp=0&sig=abc.", unsub + dummy + "."},
		{unsub + zero + "/" + sub + "?l=123&exp=0&sig=abcdef", unsub + dummy},
		{unsub + pair + "?exp=0&amp;manage=true&amp;sig=abcdef", unsub + dummy},
		{pixel + pair, pixel + pair},
		{"https://other.example.org/subscription/" + pair, "https://other.example.org/subscription/" + pair},
		{unsub + "optin/" + sub, unsub + "optin/" + sub},
		{link + dummy, link + dummy},
	} {
		got := string(m.preview([]byte(tc.in)))
		if got != tc.want {
			t.Errorf("preview(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMessage(t *testing.T) {
	m := New(models.IMAPSent{}, root, zero)
	const html = `<a href="` + link + pair + `">link</a><img src="` + pixel + pair + `/px.png"><a href="` + unsub + pair + `?exp=0&amp;sig=abc">unsubscribe</a>`
	const text = link + pair + " " + unsub + pair
	const header = "<" + unsub + pair + "?exp=0&sig=abc>"
	em := smtppool.Email{
		From: "sender@example.org", To: []string{"test@example.org"}, Subject: link + pair,
		Text: []byte(text), HTML: []byte(html),
		Headers: textproto.MIMEHeader{
			"Message-Id": {"<original@example.org>"}, "Date": {"Mon, 02 Jan 2006 15:04:05 +0000"},
			"List-Unsubscribe": {header}, "List-Unsubscribe-Post": {"List-Unsubscribe=One-Click"},
		},
	}
	if _, err := em.Attach(strings.NewReader(text), "attachment.bin", "application/octet-stream"); err != nil {
		t.Fatal(err)
	}
	raw, err := m.message(em)
	if err != nil {
		t.Fatal(err)
	}
	got, err := smtppool.NewEmailFromReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if string(em.HTML) != html || string(em.Text) != text || em.Headers.Get("List-Unsubscribe") != header {
		t.Fatal("original message was modified")
	}
	if got.Subject != link+dummy || string(got.Text) != strings.ReplaceAll(text, pair, dummy) ||
		string(got.HTML) != strings.ReplaceAll(strings.ReplaceAll(html, pair, dummy), "?exp=0&amp;sig=abc", "") ||
		got.Headers.Get("List-Unsubscribe") != "<"+unsub+dummy+">" {
		t.Fatalf("unexpected MIME copy: %s", raw)
	}
	for _, key := range []string{"Message-Id", "Date", "List-Unsubscribe-Post"} {
		if got.Headers.Get(key) != em.Headers.Get(key) {
			t.Errorf("changed %s", key)
		}
	}
	if len(got.Attachments) != 1 || string(got.Attachments[0].Content) != text {
		t.Fatal("attachment was modified")
	}
}

func TestAppend(t *testing.T) {
	// Use a trusted local certificate for both transports.
	fixture := httptest.NewTLSServer(nil)
	defer fixture.Close()
	roots := x509.NewCertPool()
	roots.AddCert(fixture.Certificate())
	for _, mode := range []string{"TLS", "STARTTLS"} {
		t.Run(mode, func(t *testing.T) {
			cfg := models.IMAPSent{Username: "test", Password: "test", Folder: "Отправленные", TLSType: mode}
			mem := imapmemserver.New()
			user := imapmemserver.NewUser(cfg.Username, cfg.Password)
			if err := user.Create(cfg.Folder, nil); err != nil {
				t.Fatal(err)
			}
			mem.AddUser(user)
			serverTLS := &tls.Config{Certificates: fixture.TLS.Certificates}
			server := imapserver.New(&imapserver.Options{
				TLSConfig: serverTLS,
				NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
					return mem.NewSession(), nil, nil
				},
			})
			defer server.Close()
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			if mode == "TLS" {
				ln = tls.NewListener(ln, serverTLS)
			}
			go server.Serve(ln)
			send := func(cfg models.IMAPSent) error {
				conn, err := net.Dial("tcp", ln.Addr().String())
				if err != nil {
					t.Fatal(err)
				}
				defer conn.Close()
				timer := time.AfterFunc(5*time.Second, func() { conn.Close() })
				defer timer.Stop()
				return New(cfg, root, zero).append(conn, &tls.Config{ServerName: "127.0.0.1", RootCAs: roots}, []byte("Subject: test\r\n\r\nhello"))
			}
			if err := send(cfg); err != nil {
				t.Fatal(err)
			}
			status, err := user.Status(cfg.Folder, &imap.StatusOptions{NumMessages: true, NumUnseen: true})
			if err != nil {
				t.Fatal(err)
			}
			if *status.NumMessages != 1 || *status.NumUnseen != 0 {
				t.Fatal("expected one seen message")
			}
			cfg.Folder = "missing"
			if err := send(cfg); err == nil {
				t.Fatal("missing folder accepted")
			}
		})
	}
}
