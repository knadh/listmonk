// Package imapsent stores a preview-safe copy of an SMTP message in an IMAP mailbox.
package imapsent

import (
	"bytes"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/textproto"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/knadh/listmonk/models"
	"github.com/knadh/smtppool/v2"
)

// Mailbox is shared by the default and named messengers for one SMTP server.
type Mailbox struct {
	cfg           models.IMAPSent
	base          string
	links         *regexp.Regexp
	pixels        *regexp.Regexp
	subscriptions *regexp.Regexp
	pair          string
}

// New limits replacements to native listmonk URLs, including any deployment prefix.
func New(cfg models.IMAPSent, root, dummyUUID string) *Mailbox {
	const id = "[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}"
	const ids = id + "/" + id
	// Signed unsubscribe and preference URLs can include exp, sig, manage, auth
	// and repeated list IDs. Discard these along with the subscriber identity.
	const query = `(\?([a-zA-Z0-9_%=-]|&amp;|&)*)?`
	root = strings.TrimSuffix(root, "/")
	base := regexp.QuoteMeta(root)
	return &Mailbox{
		cfg:           cfg,
		base:          root + "/",
		links:         regexp.MustCompile("(" + base + "/link/" + id + "/)" + ids + `\b`),
		pixels:        regexp.MustCompile("(" + base + "/campaign/)" + ids + `/px\.png\b`),
		subscriptions: regexp.MustCompile("(" + base + "/subscription/)" + ids + `\b` + query),
		pair:          dummyUUID + "/" + dummyUUID,
	}
}

func (m *Mailbox) preview(body []byte) []byte {
	if !bytes.Contains(body, []byte(m.base)) {
		return body
	}
	repl := "${1}" + m.pair
	body = m.links.ReplaceAll(body, []byte(repl))
	body = m.pixels.ReplaceAll(body, []byte(repl+"/px.png"))
	return m.subscriptions.ReplaceAll(body, []byte(repl))
}

// message rewrites the copy before MIME encoding, leaving attachments and the
// recipient's original buffers alone. SMTP has already accepted the original.
func (m *Mailbox) message(em smtppool.Email) ([]byte, error) {
	em.HTML = m.preview(em.HTML)
	em.Text = m.preview(em.Text)
	// Subjects and custom headers can also contain template-generated URLs.
	if strings.Contains(em.Subject, m.base) {
		em.Subject = string(m.preview([]byte(em.Subject)))
	}
	em.Headers = textproto.MIMEHeader(http.Header(em.Headers).Clone())
	for _, values := range em.Headers {
		for i, value := range values {
			if strings.Contains(value, m.base) {
				values[i] = string(m.preview([]byte(value)))
			}
		}
	}
	return em.Bytes()
}

// Store makes one bounded attempt. Retrying an ambiguous APPEND could duplicate
// the copy, and a failure here must never trigger another SMTP delivery.
func (m *Mailbox) Store(em smtppool.Email) error {
	raw, err := m.message(em)
	if err != nil {
		return fmt.Errorf("compose IMAP copy: %w", err)
	}

	addr := net.JoinHostPort(m.cfg.Host, strconv.Itoa(m.cfg.Port))
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	// The IMAP client manages its own read/write deadlines. Bound the complete
	// exchange too, including a stalled greeting, TLS handshake or literal.
	timer := time.AfterFunc(20*time.Second, func() { conn.Close() })
	defer timer.Stop()

	return m.append(conn, &tls.Config{ServerName: m.cfg.Host, MinVersion: tls.VersionTLS12}, raw)
}

func (m *Mailbox) append(conn net.Conn, config *tls.Config, raw []byte) error {
	var client *imapclient.Client
	switch m.cfg.TLSType {
	case "TLS":
		secure := tls.Client(conn, config)
		if err := secure.Handshake(); err != nil {
			return fmt.Errorf("IMAP TLS: %w", err)
		}
		client = imapclient.New(secure, nil)
	case "STARTTLS":
		c, err := imapclient.NewStartTLS(conn, &imapclient.Options{TLSConfig: config})
		if err != nil {
			return fmt.Errorf("IMAP STARTTLS: %w", err)
		}
		client = c
	default:
		return errors.New("IMAP requires TLS or STARTTLS")
	}
	defer client.Close()
	if err := client.WaitGreeting(); err != nil {
		return fmt.Errorf("IMAP greeting: %w", err)
	}
	if err := client.Login(m.cfg.Username, m.cfg.Password).Wait(); err != nil {
		// Avoid logging arbitrary authentication responses containing credentials.
		return errors.New("IMAP login failed")
	}

	cmd := client.Append(m.cfg.Folder, int64(len(raw)), &imap.AppendOptions{Flags: []imap.Flag{imap.FlagSeen}})
	_, writeErr := cmd.Write(raw)
	closeErr := cmd.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return fmt.Errorf("IMAP APPEND write: %w", err)
	}
	if _, err := cmd.Wait(); err != nil {
		return fmt.Errorf("IMAP APPEND: %w", err)
	}
	client.Logout().Wait()
	return nil
}
