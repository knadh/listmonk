# IMAP Sent copies

In **Settings → SMTP**, expand the server that sends the message and enable
**Save a copy in the IMAP Sent folder**. Leave this off if the provider already
stores outgoing mail. Its own copies may still contain live tracking URLs.

1. Enter the IMAP host, port, username, and password for this server. Use
   implicit TLS (usually 993) or STARTTLS (usually 143). Certificate verification
   is required. Use an app password if the provider requires one.
2. Enter the exact name of an existing writable folder, for example `Sent`,
   `INBOX.Sent` or `Отправленные`. The module does not create folders.
3. Use **Test connection** with a test recipient. This sends a real message and
   attempts to save it. Re-enter masked passwords for this test.
4. Save settings. Repeat for other SMTP servers. The mailbox follows the server
   actually selected, including named messengers and From-address routing.

The settings API stores an optional `imap_sent` object in each `smtp` entry.
Its fields are `enabled`, `host`, `port`, `tls_type` (`TLS` or `STARTTLS`),
`username`, `password` and `folder`. The existing settings table needs no
migration. Protect the database and backups as you would for SMTP passwords.

## Delivery and tracking

After SMTP acceptance the sending worker opens an IMAP session and issues one
`APPEND` with the `\Seen` flag. The copy keeps the original Message-ID, Date
and attachments. An IMAP failure is logged and leaves the SMTP result successful.
There is no background retry queue. Budget for an extra connection per message
and monitor mailbox quotas and login limits.

Only the copy uses preview URLs under the configured listmonk root. Both the
campaign and subscriber IDs become zero UUIDs. Click links retain the link ID
and redirect without recording a click. The pixel still returns a PNG.
Unsubscribe and preference links, including the List-Unsubscribe header, lose
their signed query and open an inert preview for GET and POST. The copy still
contains recipient data. Third-party tracking and attachments are not rewritten.

## Integration

The email messenger exposes one optional synchronous `SentCopy` callback.
`cmd/imap_sent.go` binds it to a mailbox, and this package handles MIME and IMAP.
Run `go test ./internal/imapsent ./cmd` to test with local SMTP and IMAP servers.
