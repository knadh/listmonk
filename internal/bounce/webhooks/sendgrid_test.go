package webhooks

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"testing"

	"github.com/knadh/listmonk/models"
)

func TestSendgridBounceType(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSendgrid(base64.StdEncoding.EncodeToString(pub))
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name, typ, classification, exp string
	}{
		{"bounce", "bounce", "Invalid Address", models.BounceTypeHard},
		{"unclassified", "bounce", "Unclassified", models.BounceTypeHard},
		{"no type or classification", "", "", models.BounceTypeHard},
		{"blocked", "blocked", "Invalid Address", models.BounceTypeSoft},
		{"technical", "bounce", "Technical", models.BounceTypeSoft},
		{"content", "bounce", "Content", models.BounceTypeSoft},
		{"lowercase", "bounce", "technical", models.BounceTypeSoft},
	} {
		t.Run(c.name, func(t *testing.T) {
			const ts = "1600112492"
			b := []byte(`[{"email":"user@example.com","timestamp":1600112492,"event":"bounce","type":"` +
				c.typ + `","bounce_classification":"` + c.classification + `"}]`)

			hash := sha256.Sum256(append([]byte(ts), b...))
			sig, err := ecdsa.SignASN1(rand.Reader, key, hash[:])
			if err != nil {
				t.Fatal(err)
			}

			out, err := s.ProcessBounce(base64.StdEncoding.EncodeToString(sig), ts, b)
			if err != nil {
				t.Fatal(err)
			}
			if len(out) != 1 {
				t.Fatalf("got %d bounces, want 1", len(out))
			}
			if out[0].Type != c.exp {
				t.Errorf("got %q bounce, want %q", out[0].Type, c.exp)
			}
		})
	}
}
