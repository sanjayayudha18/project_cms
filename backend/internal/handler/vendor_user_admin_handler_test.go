package handler

// Handler tests for /api/v1/admin/vendor-users (spec vendor-user-registration,
// task 4.2, Property 7): auth/role gates, status codes, no password_hash,
// Cache-Control: no-store on responses carrying a temporary password.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/cimb-niaga/cms/backend/internal/auth"
	"github.com/cimb-niaga/cms/backend/internal/db"
	pkgauth "github.com/cimb-niaga/cms/pkg/auth"
	custommw "github.com/cimb-niaga/cms/pkg/middleware"
)

const vuBase = "/api/v1/admin/vendor-users"

// fakeVendorUserSvc answers every call with a fixed user, or err when set.
type fakeVendorUserSvc struct{ err error }

func vuDetail() auth.VendorUserDetail {
	return auth.VendorUserDetail{
		ID: 7, Username: "vendor.a", FullName: "Vendor A", Email: "a@vendor.test", Role: "VENDOR-USER",
		Vendor: &auth.VendorUserRef{ID: 2, Name: "PT A"}, Branch: &auth.VendorUserRef{ID: 11, Name: "Cabang 11"},
		IsActive: true, MustChangePassword: true, VaultMode: auth.VaultModeSelected,
		Vaults:       []auth.VendorUserVault{{ID: 21, VaultName: "Vault 21", IsEffective: true}},
		ScopeSummary: "1 vault",
	}
}

func (f *fakeVendorUserSvc) List(context.Context, string, auth.VendorUserFilter) (auth.VendorUserPage, error) {
	if f.err != nil {
		return auth.VendorUserPage{}, f.err
	}
	return auth.VendorUserPage{Items: []auth.VendorUserDetail{vuDetail()}, Total: 1, Page: 1, PageSize: 20}, nil
}

func (f *fakeVendorUserSvc) Options(context.Context, string, *int64) (auth.VendorUserOptions, error) {
	if f.err != nil {
		return auth.VendorUserOptions{}, f.err
	}
	// Branches / Vaults left nil on purpose: must encode as [].
	return auth.VendorUserOptions{
		Roles:   []db.ListVendorUserRoleOptionsRow{{ID: 3, Role: "VENDOR-USER"}},
		Vendors: []db.ListVendorOptionsAdminRow{{ID: 2, Code: "V1", Name: "PT A"}},
	}, nil
}

func (f *fakeVendorUserSvc) Get(context.Context, string, int64) (auth.VendorUserDetail, error) {
	if f.err != nil {
		return auth.VendorUserDetail{}, f.err
	}
	return vuDetail(), nil
}

func (f *fakeVendorUserSvc) Create(context.Context, auth.Actor, auth.VendorUserInput) (auth.VendorUserDetail, string, error) {
	if f.err != nil {
		return auth.VendorUserDetail{}, "", f.err
	}
	return vuDetail(), "Tmp-Passw0rd!x", nil
}

func (f *fakeVendorUserSvc) Update(context.Context, auth.Actor, int64, auth.VendorUserInput) (auth.VendorUserDetail, error) {
	if f.err != nil {
		return auth.VendorUserDetail{}, f.err
	}
	return vuDetail(), nil
}

func (f *fakeVendorUserSvc) SetActive(context.Context, auth.Actor, int64, bool) error { return f.err }

func (f *fakeVendorUserSvc) ResetPassword(context.Context, auth.Actor, int64) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return "Tmp-Passw0rd!y", nil
}

// mountVendorUsers mounts the handler as cmd/api/main.go does.
func mountVendorUsers(r chi.Router, svc VendorUserAdminServicer, ts *pkgauth.TokenService) {
	r.With(custommw.RequireAuth(ts), custommw.RequireRoles("APPACCESS", "ADMIN")).
		Mount(vuBase, NewVendorUserAdminHandler(svc).Routes())
}

const vuBody = `{"username":"vendor.a","full_name":"Vendor A","email":"a@vendor.test","role":"VENDOR-USER","vendor_id":2,"vendor_branch_id":11,"vault_mode":"selected","vault_ids":[21]}`

// Property 7: only APPACCESS/ADMIN pass; success statuses and headers are right.
func TestVendorUserAdminHandler(t *testing.T) {
	cases := []struct {
		name, role, method, path, body string
		svcErr                         error
		wantCode                       int
		noStore                        bool
		wantBody                       string
	}{
		{"list no token", "", http.MethodGet, vuBase, "", nil, 401, false, ""},
		{"list internal role", "ATM-SPV", http.MethodGet, vuBase, "", nil, 403, false, ""},
		{"list ADMIN_PARAM", "ADMIN_PARAM", http.MethodGet, vuBase, "", nil, 403, false, ""},
		{"list vendor token", "VENDOR", http.MethodGet, vuBase, "", nil, 403, false, ""},
		{"create internal role", "ATM-SPV", http.MethodPost, vuBase, vuBody, nil, 403, false, ""},
		{"create vendor token", "VENDOR", http.MethodPost, vuBase, vuBody, nil, 403, false, ""},
		{"reset vendor token", "VENDOR", http.MethodPost, vuBase + "/7/reset-password", "", nil, 403, false, ""},
		{"list ADMIN", "ADMIN", http.MethodGet, vuBase + "?status=all", "", nil, 200, false, `"scope_summary":"1 vault"`},
		{"list APPACCESS", "APPACCESS", http.MethodGet, vuBase, "", nil, 200, false, ""},
		{"list bad page", "ADMIN", http.MethodGet, vuBase + "?page=x", "", nil, 400, false, ""},
		{"options empty lists are []", "ADMIN", http.MethodGet, vuBase + "/options", "", nil, 200, false, `"branches":[],"roles"`},
		{"get ADMIN", "ADMIN", http.MethodGet, vuBase + "/7", "", nil, 200, false, `"username":"vendor.a"`},
		{"get internal user id is 404", "ADMIN", http.MethodGet, vuBase + "/7", "", pkgauth.ErrUserNotFound, 404, false, ""},
		{"get bad id", "ADMIN", http.MethodGet, vuBase + "/abc", "", nil, 400, false, ""},
		{"create ADMIN", "ADMIN", http.MethodPost, vuBase, vuBody, nil, 201, true, `"temporary_password":"Tmp-Passw0rd!x"`},
		{"create APPACCESS", "APPACCESS", http.MethodPost, vuBase, vuBody, nil, 201, true, ""},
		{"create bad json", "ADMIN", http.MethodPost, vuBase, "{", nil, 400, false, ""},
		{"create service forbids actor", "ADMIN", http.MethodPost, vuBase, vuBody, auth.ErrActorNotAllowed, 403, false, ""},
		{"create conflict", "ADMIN", http.MethodPost, vuBase, vuBody, &auth.ConflictError{Field: "username", Message: "sudah dipakai"}, 409, false, `"field":"username"`},
		{"create invalid reference", "ADMIN", http.MethodPost, vuBase, vuBody, &auth.ReferenceError{Field: "vendor_branch_id", Message: "tidak valid"}, 422, false, ""},
		{"create unexpected", "ADMIN", http.MethodPost, vuBase, vuBody, errors.New("boom"), 500, false, ""},
		{"update ADMIN", "ADMIN", http.MethodPut, vuBase + "/7", vuBody, nil, 200, false, ""},
		{"update unknown id", "ADMIN", http.MethodPut, vuBase + "/7", vuBody, pkgauth.ErrUserNotFound, 404, false, ""},
		{"disable ADMIN", "ADMIN", http.MethodPost, vuBase + "/7/disable", "", nil, 204, false, ""},
		{"enable APPACCESS", "APPACCESS", http.MethodPost, vuBase + "/7/enable", "", nil, 204, false, ""},
		{"disable unknown id", "ADMIN", http.MethodPost, vuBase + "/7/disable", "", pkgauth.ErrUserNotFound, 404, false, ""},
		{"reset ADMIN", "ADMIN", http.MethodPost, vuBase + "/7/reset-password", "", nil, 200, true, `"temporary_password":"Tmp-Passw0rd!y"`},
		{"reset unknown id", "ADMIN", http.MethodPost, vuBase + "/7/reset-password", "", pkgauth.ErrUserNotFound, 404, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ts := testTokenService()
			r := chi.NewRouter()
			mountVendorUsers(r, &fakeVendorUserSvc{err: tc.svcErr}, ts)
			token := ""
			switch tc.role {
			case "":
			case "VENDOR":
				token = tokenForVendor(t, ts, 9, 42)
			default:
				token = tokenForRole(t, ts, 5, tc.role)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, vuRequest(tc.method, tc.path, token, tc.body))
			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.wantCode, rec.Body.String())
			}
			body := rec.Body.String()
			if strings.Contains(body, "password_hash") {
				t.Errorf("response leaks password_hash: %s", body)
			}
			if tc.wantBody != "" && !strings.Contains(body, tc.wantBody) {
				t.Errorf("body %s lacks %s", body, tc.wantBody)
			}
			if got := rec.Header().Get("Cache-Control"); tc.noStore && got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
			if strings.Contains(body, "temporary_password") && rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("temporary_password without no-store")
			}
		})
	}
}

func vuRequest(method, path, token, body string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req
}

// contractVendorUserCases feeds TestOpenAPIContract_Responses: every operation
// of /admin/vendor-users once, plus the documented error statuses.
func contractVendorUserCases() []contractCase {
	fail := func(err error) *fakeVendorUserSvc { return &fakeVendorUserSvc{err: err} }
	return []contractCase{
		{name: "vu list", method: http.MethodGet, path: vuBase + "?status=all&q=a", role: "ADMIN", wantStatus: 200},
		{name: "vu list bad page", method: http.MethodGet, path: vuBase + "?page=x", role: "ADMIN", wantStatus: 400},
		{name: "vu list no token", method: http.MethodGet, path: vuBase, wantStatus: 401},
		{name: "vu list forbidden", method: http.MethodGet, path: vuBase, role: "ATM-SPV", wantStatus: 403},
		{name: "vu list invalid filter", method: http.MethodGet, path: vuBase + "?status=zzz", role: "ADMIN",
			vu: fail(&pkgauth.ValidationError{Field: "status", Message: "tidak valid"}), wantStatus: 422},
		{name: "vu list unexpected", method: http.MethodGet, path: vuBase, role: "ADMIN", vu: fail(errors.New("boom")), wantStatus: 500},
		{name: "vu create", method: http.MethodPost, path: vuBase, body: vuBody, role: "ADMIN", wantStatus: 201},
		{name: "vu create bad json", method: http.MethodPost, path: vuBase, body: "{", role: "ADMIN", wantStatus: 400},
		{name: "vu create conflict", method: http.MethodPost, path: vuBase, body: vuBody, role: "ADMIN",
			vu: fail(&auth.ConflictError{Field: "email", Message: "sudah dipakai"}), wantStatus: 409},
		{name: "vu create invalid", method: http.MethodPost, path: vuBase, body: vuBody, role: "ADMIN",
			vu: fail(&auth.ReferenceError{Field: "vault_ids", Message: "tidak valid"}), wantStatus: 422},
		{name: "vu options", method: http.MethodGet, path: vuBase + "/options?vendor_id=2", role: "APPACCESS", wantStatus: 200},
		{name: "vu options bad vendor", method: http.MethodGet, path: vuBase + "/options?vendor_id=x", role: "ADMIN", wantStatus: 400},
		{name: "vu get", method: http.MethodGet, path: vuBase + "/7", role: "ADMIN", wantStatus: 200},
		{name: "vu get bad id", method: http.MethodGet, path: vuBase + "/abc", role: "ADMIN", wantStatus: 400},
		{name: "vu get not found", method: http.MethodGet, path: vuBase + "/7", role: "ADMIN", vu: fail(pkgauth.ErrUserNotFound), wantStatus: 404},
		{name: "vu update", method: http.MethodPut, path: vuBase + "/7", body: vuBody, role: "ADMIN", wantStatus: 200},
		{name: "vu update not found", method: http.MethodPut, path: vuBase + "/7", body: vuBody, role: "ADMIN", vu: fail(pkgauth.ErrUserNotFound), wantStatus: 404},
		{name: "vu update conflict", method: http.MethodPut, path: vuBase + "/7", body: vuBody, role: "ADMIN",
			vu: fail(&auth.ConflictError{Field: "email", Message: "sudah dipakai"}), wantStatus: 409},
		{name: "vu update invalid", method: http.MethodPut, path: vuBase + "/7", body: vuBody, role: "ADMIN",
			vu: fail(&pkgauth.ValidationError{Field: "vendor_id", Message: "tidak dapat diubah"}), wantStatus: 422},
		{name: "vu disable", method: http.MethodPost, path: vuBase + "/7/disable", role: "ADMIN", wantStatus: 204},
		{name: "vu disable not found", method: http.MethodPost, path: vuBase + "/7/disable", role: "ADMIN", vu: fail(pkgauth.ErrUserNotFound), wantStatus: 404},
		{name: "vu enable", method: http.MethodPost, path: vuBase + "/7/enable", role: "ADMIN", wantStatus: 204},
		{name: "vu reset", method: http.MethodPost, path: vuBase + "/7/reset-password", role: "ADMIN", wantStatus: 200},
		{name: "vu reset not found", method: http.MethodPost, path: vuBase + "/7/reset-password", role: "ADMIN", vu: fail(pkgauth.ErrUserNotFound), wantStatus: 404},
	}
}
