package handler

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/cimb-niaga/cms/backend/internal/service/dsrtemplate"
	pkgauth "github.com/cimb-niaga/cms/pkg/auth"
	custommw "github.com/cimb-niaga/cms/pkg/middleware"
)

// Property 7 (dsr-universal-template): the template endpoint is constant.

const dsrTemplatePath = "/api/v1/dsr/template"

// mountDsrTemplateHandler wires the handler with a nil service, so any
// repository (or other service) call would panic and fail the test (R1.4).
func mountDsrTemplateHandler() (http.Handler, *pkgauth.TokenService) {
	tokenSvc := pkgauth.NewTokenService(pkgauth.TokenConfig{
		SecretKey:          []byte("test-secret-minimum-32-bytes-long!!"),
		AccessTokenExpiry:  15 * time.Minute,
		SessionMaxLifetime: time.Hour,
	}, noopBlacklist{})

	r := chi.NewRouter()
	r.With(custommw.RequireAuth(tokenSvc)).Mount("/api/v1/dsr", NewDsrUploadHandler(nil).Routes())
	return r, tokenSvc
}

func TestDsrTemplate_Vendor_ReturnsEmbeddedBytes(t *testing.T) {
	if len(dsrtemplate.Bytes) == 0 {
		t.Fatal("embedded template is empty")
	}
	router, ts := mountDsrTemplateHandler()
	token := tokenForVendor(t, ts, 1, 7)
	wantHeaders := map[string]string{
		"Content-Type":           "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"Content-Disposition":    `attachment; filename="Template_DSR_Universal.xlsx"`,
		"X-Content-Type-Options": "nosniff",
		"Cache-Control":          "no-store",
	}
	tests := []struct {
		name  string
		query string
	}{
		{"no query", ""},
		{"path traversal in query", "?file=../../.env&path=/etc/passwd"},
		{"vendor id in query", "?vendor_id=999"},
		{"malformed query", "?%zz=%zz"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(router, http.MethodGet, dsrTemplatePath+tt.query, token, "")

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
			}
			if !bytes.Equal(rec.Body.Bytes(), dsrtemplate.Bytes) {
				t.Errorf("body (%d bytes) differs from dsrtemplate.Bytes (%d bytes)",
					rec.Body.Len(), len(dsrtemplate.Bytes))
			}
			for key, want := range wantHeaders {
				if got := rec.Header().Get(key); got != want {
					t.Errorf("%s = %q, want %q", key, got, want)
				}
			}
		})
	}
}

func TestDsrTemplate_Rejected(t *testing.T) {
	router, ts := mountDsrTemplateHandler()
	tests := []struct {
		name  string
		token string
		want  int
	}{
		{"no token", "", http.StatusUnauthorized},
		{"invalid token", "not-a-jwt", http.StatusUnauthorized},
		{"no vendor claim", tokenForRole(t, ts, 1, "ATM-USER"), http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(router, http.MethodGet, dsrTemplatePath, tt.token, "")

			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d, body=%s", rec.Code, tt.want, rec.Body.String())
			}
			if bytes.Contains(rec.Body.Bytes(), dsrtemplate.Bytes) {
				t.Error("rejected response leaked the template")
			}
		})
	}
}

// R1.5. Swaps the package variable, so this test must not run in parallel.
func TestDsrTemplate_EmptyBytes_InternalError(t *testing.T) {
	original := dsrtemplate.Bytes
	t.Cleanup(func() { dsrtemplate.Bytes = original })
	dsrtemplate.Bytes = nil

	router, ts := mountDsrTemplateHandler()
	rec := doRequest(router, http.MethodGet, dsrTemplatePath, tokenForVendor(t, ts, 1, 7), "")

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500, body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "internal_error") {
		t.Errorf("body = %s, want internal_error", body)
	}
	for _, leak := range []string{".xlsx", "dsrtemplate", "/", `\`} {
		if strings.Contains(body, leak) {
			t.Errorf("error body mentions %q: %s", leak, body)
		}
	}
	if got := rec.Header().Get("Content-Disposition"); got != "" {
		t.Errorf("Content-Disposition = %q, want empty on error", got)
	}
}
