package main

import (
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/knadh/listmonk/internal/bounce"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v5"
)

func TestBounceWebhookStatus(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		code int
	}{
		"saved":  {nil, http.StatusOK},
		"failed": {errors.New("database unavailable"), http.StatusInternalServerError},
	} {
		t.Run(name, func(t *testing.T) {
			a := settingsTestApp(t)
			a.log = log.New(io.Discard, "", 0)

			calls := 0
			var err error
			a.bounce, err = bounce.New(bounce.Opt{RecordBounceCB: func(b models.Bounce) error {
				calls++
				if b.CreatedAt.IsZero() {
					t.Error("bounce has no created_at")
				}
				return tc.err
			}}, nil, a.log)
			if err != nil {
				t.Fatal(err)
			}

			e := echo.New()
			e.POST("/webhooks/bounce", a.BounceWebhook)

			body := `{"subscriber_uuid": "11111111-1111-4111-8111-111111111111", "type": "complaint", "source": "api"}`
			w := httptest.NewRecorder()
			e.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/webhooks/bounce", strings.NewReader(body)))

			if w.Code != tc.code || calls != 1 {
				t.Fatalf("got HTTP %d after %d calls, want HTTP %d after 1", w.Code, calls, tc.code)
			}
		})
	}
}
