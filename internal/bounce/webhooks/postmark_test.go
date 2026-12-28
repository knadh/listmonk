package webhooks

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v5"
)

func newPostmarkEchoContext(t *testing.T, user, pass string) *echo.Context {
	t.Helper()
	e := echo.New()
	req := httptest.NewRequest(http.MethodPost, "/webhooks/service/postmark", nil)
	if user != "" || pass != "" {
		token := base64.StdEncoding.EncodeToString([]byte(user + ":" + pass))
		req.Header.Set("Authorization", "Basic "+token)
	}
	rec := httptest.NewRecorder()
	return e.NewContext(req, rec)
}

func TestPostmarkProcessBounce(t *testing.T) {
	p := NewPostmark("user", "pass")

	tests := []struct {
		name     string
		payload  string
		wantLen  int
		wantType string
		wantErr  bool
	}{
		{
			name:     "hard bounce",
			payload:  `{"RecordType":"Bounce","Type":"HardBounce","Email":"User@Example.com","Metadata":{"X-Listmonk-Campaign":"camp-1"}}`,
			wantLen:  1,
			wantType: models.BounceTypeHard,
		},
		{
			name:     "soft bounce",
			payload:  `{"RecordType":"Bounce","Type":"SoftBounce","Email":"user@example.com"}`,
			wantLen:  1,
			wantType: models.BounceTypeSoft,
		},
		{
			name:     "blocked bounce treated as soft",
			payload:  `{"RecordType":"Bounce","Type":"Blocked","Email":"user@example.com"}`,
			wantLen:  1,
			wantType: models.BounceTypeSoft,
		},
		{
			name:     "spam complaint",
			payload:  `{"RecordType":"SpamComplaint","Type":"SpamComplaint","Email":"user@example.com"}`,
			wantLen:  1,
			wantType: models.BounceTypeComplaint,
		},
		{
			name:    "auto responder ignored",
			payload: `{"RecordType":"Bounce","Type":"AutoResponder","Email":"user@example.com"}`,
			wantLen: 0,
		},
		{
			name:    "address change ignored",
			payload: `{"RecordType":"Bounce","Type":"AddressChange","Email":"user@example.com"}`,
			wantLen: 0,
		},
		{
			name:    "unknown bounce type ignored",
			payload: `{"RecordType":"Bounce","Type":"Unknown","Email":"user@example.com"}`,
			wantLen: 0,
		},
		{
			name:    "non-bounce record ignored",
			payload: `{"RecordType":"Delivery","Email":"user@example.com"}`,
			wantLen: 0,
		},
		{
			name:    "invalid json returns error",
			payload: `{bad-json`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := newPostmarkEchoContext(t, "user", "pass")
			bounces, err := p.ProcessBounce([]byte(tc.payload), c)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ProcessBounce() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if len(bounces) != tc.wantLen {
				t.Fatalf("ProcessBounce() got %d bounces, want %d", len(bounces), tc.wantLen)
			}
			if tc.wantLen > 0 && bounces[0].Type != tc.wantType {
				t.Fatalf("ProcessBounce() type = %q, want %q", bounces[0].Type, tc.wantType)
			}
		})
	}
}
