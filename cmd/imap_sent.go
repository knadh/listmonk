package main

import (
	"errors"
	"strings"

	"github.com/knadh/koanf/v2"
	"github.com/knadh/listmonk/internal/imapsent"
	"github.com/knadh/listmonk/internal/messenger/email"
	"github.com/knadh/listmonk/models"
	"github.com/knadh/smtppool/v2"
)

func validateIMAPSent(cfg models.IMAPSent) error {
	if !cfg.Enabled {
		return nil
	}
	switch {
	case !settingsHost(cfg.Host):
		return errors.New("invalid IMAP host")
	case cfg.Port < 1 || cfg.Port > 65535:
		return errors.New("invalid IMAP port")
	case cfg.TLSType != "TLS" && cfg.TLSType != "STARTTLS":
		return errors.New("IMAP requires TLS or STARTTLS")
	case strings.TrimSpace(cfg.Username) == "" || cfg.Password == "" || strings.TrimSpace(cfg.Folder) == "":
		return errors.New("IMAP username, password and folder are required")
	case strings.ContainsAny(cfg.Username+cfg.Password+cfg.Folder, "\r\n\x00"):
		return errors.New("IMAP fields cannot contain line breaks or NUL")
	}
	return nil
}

// configureSentCopy binds a mailbox before the server is added to any SMTP pool.
func configureSentCopy(s *email.Server, item *koanf.Koanf, root string, onError func(error)) error {
	if !item.Bool("imap_sent.enabled") {
		return nil
	}
	var cfg models.IMAPSent
	if err := item.UnmarshalWithConf("imap_sent", &cfg, koanf.UnmarshalConf{Tag: "json"}); err != nil {
		return errors.New("invalid IMAP settings")
	}
	if err := validateIMAPSent(cfg); err != nil {
		return err
	}
	box := imapsent.New(cfg, root, dummyUUID)
	s.SentCopy = func(em smtppool.Email) {
		if err := box.Store(em); err != nil {
			onError(err)
		}
	}
	return nil
}
