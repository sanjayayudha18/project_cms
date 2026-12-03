package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/cimb-niaga/cms/backend/internal/auth"
	"github.com/cimb-niaga/cms/pkg/middleware"

	pkgauth "github.com/cimb-niaga/cms/pkg/auth"
)

// VendorUserAdminServicer is the subset of auth.VendorUserAdminService the
// handler needs (spec vendor-user-registration, design "Handler").
type VendorUserAdminServicer interface {
	List(ctx context.Context, actorRole string, f auth.VendorUserFilter) (auth.VendorUserPage, error)
	Options(ctx context.Context, actorRole string, vendorID *int64) (auth.VendorUserOptions, error)
	Get(ctx context.Context, actorRole string, id int64) (auth.VendorUserDetail, error)
	Create(ctx context.Context, actor auth.Actor, in auth.VendorUserInput) (auth.VendorUserDetail, string, error)
	Update(ctx context.Context, actor auth.Actor, id int64, in auth.VendorUserInput) (auth.VendorUserDetail, error)
	SetActive(ctx context.Context, actor auth.Actor, id int64, active bool) error
	ResetPassword(ctx context.Context, actor auth.Actor, id int64) (string, error)
}

// VendorUserAdminHandler serves /api/v1/admin/vendor-users. Mount behind
// RequireAuth + RequireRoles("APPACCESS", "ADMIN") (R1.3, R11.1); the service
// re-checks the role. Flat JSON; request bodies are never logged (R11.3).
type VendorUserAdminHandler struct {
	svc VendorUserAdminServicer
}

// NewVendorUserAdminHandler creates the handler.
func NewVendorUserAdminHandler(svc VendorUserAdminServicer) *VendorUserAdminHandler {
	return &VendorUserAdminHandler{svc: svc}
}

// Routes returns the router for the vendor-users mount.
func (h *VendorUserAdminHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.List)
	r.Post("/", h.Create)
	r.Get("/options", h.Options) // before /{id}
	r.Get("/{id}", h.Get)
	r.Put("/{id}", h.Update)
	r.Post("/{id}/disable", h.Disable)
	r.Post("/{id}/enable", h.Enable)
	r.Post("/{id}/reset-password", h.ResetPassword)
	return r
}

type vendorUserRequestBody struct {
	Username       string         `json:"username"`
	FullName       string         `json:"full_name"`
	Email          string         `json:"email"`
	Role           string         `json:"role"`
	VendorID       int64          `json:"vendor_id"`
	VendorBranchID *int64         `json:"vendor_branch_id"`
	VaultMode      auth.VaultMode `json:"vault_mode"`
	VaultIDs       []int64        `json:"vault_ids"`
}

func (b vendorUserRequestBody) input() auth.VendorUserInput {
	return auth.VendorUserInput{
		Username: b.Username, FullName: b.FullName, Email: b.Email, Role: b.Role,
		VendorID: b.VendorID, VendorBranchID: b.VendorBranchID, VaultMode: b.VaultMode, VaultIDs: b.VaultIDs,
	}
}

func vendorUserActor(w http.ResponseWriter, r *http.Request) (auth.Actor, bool) {
	authCtx, ok := middleware.GetAuthContext(r.Context())
	if !ok {
		writeUnauthorized(w, "Token tidak valid")
		return auth.Actor{}, false
	}
	return auth.Actor{ID: authCtx.UserID, Role: authCtx.Role, IP: extractClientIP(r)}, true
}

// List handles GET / (R2.1, R2.2).
func (h *VendorUserAdminHandler) List(w http.ResponseWriter, r *http.Request) {
	authCtx, ok := middleware.GetAuthContext(r.Context())
	if !ok {
		writeUnauthorized(w, "Token tidak valid")
		return
	}
	q := r.URL.Query()
	page, pageSize, err := parsePageParams(q)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	vendorID, err := parseOptionalIDParam(q, "vendor_id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	branchID, err := parseOptionalIDParam(q, "vendor_branch_id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	res, err := h.svc.List(r.Context(), authCtx.Role, auth.VendorUserFilter{
		VendorID: vendorID, VendorBranchID: branchID, Status: q.Get("status"), Q: q.Get("q"),
		Page: page, PageSize: pageSize,
	})
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": res.Items, "total": res.Total, "page": res.Page, "page_size": res.PageSize,
	})
}

// Options handles GET /options; branches and vaults only with ?vendor_id= (R3.1, R3.2).
func (h *VendorUserAdminHandler) Options(w http.ResponseWriter, r *http.Request) {
	authCtx, ok := middleware.GetAuthContext(r.Context())
	if !ok {
		writeUnauthorized(w, "Token tidak valid")
		return
	}
	vendorID, err := parseOptionalIDParam(r.URL.Query(), "vendor_id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	opts, err := h.svc.Options(r.Context(), authCtx.Role, vendorID)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"roles": nonNil(opts.Roles), "vendors": nonNil(opts.Vendors),
		"branches": nonNil(opts.Branches), "vaults": nonNil(opts.Vaults),
	})
}

// nonNil makes a nil slice encode as [] instead of null.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// Get handles GET /{id}.
func (h *VendorUserAdminHandler) Get(w http.ResponseWriter, r *http.Request) {
	authCtx, ok := middleware.GetAuthContext(r.Context())
	if !ok {
		writeUnauthorized(w, "Token tidak valid")
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	u, err := h.svc.Get(r.Context(), authCtx.Role, id)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

// Create handles POST / (R3). The temporary password is shown once, so the
// response must never be cached.
func (h *VendorUserAdminHandler) Create(w http.ResponseWriter, r *http.Request) {
	actor, ok := vendorUserActor(w, r)
	if !ok {
		return
	}
	var body vendorUserRequestBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "Body tidak valid")
		return
	}
	u, password, err := h.svc.Create(r.Context(), actor, body.input())
	if err != nil {
		h.writeErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"user": u, "temporary_password": password})
}

// Update handles PUT /{id} (R4): full replace of profile, role, branch and vault assignment.
func (h *VendorUserAdminHandler) Update(w http.ResponseWriter, r *http.Request) {
	actor, ok := vendorUserActor(w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	var body vendorUserRequestBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "Body tidak valid")
		return
	}
	u, err := h.svc.Update(r.Context(), actor, id, body.input())
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

// Disable handles POST /{id}/disable (R5.2).
func (h *VendorUserAdminHandler) Disable(w http.ResponseWriter, r *http.Request) {
	h.setActive(w, r, false)
}

// Enable handles POST /{id}/enable.
func (h *VendorUserAdminHandler) Enable(w http.ResponseWriter, r *http.Request) {
	h.setActive(w, r, true)
}

func (h *VendorUserAdminHandler) setActive(w http.ResponseWriter, r *http.Request, active bool) {
	actor, ok := vendorUserActor(w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := h.svc.SetActive(r.Context(), actor, id, active); err != nil {
		h.writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ResetPassword handles POST /{id}/reset-password (R5.1).
func (h *VendorUserAdminHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	actor, ok := vendorUserActor(w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	password, err := h.svc.ResetPassword(r.Context(), actor, id)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"temporary_password": password})
}

// writeErr maps service errors per design "Error Handling": validation and
// reference -> 422 with field, conflict -> 409, unknown / non-vendor id -> 404.
func (h *VendorUserAdminHandler) writeErr(w http.ResponseWriter, err error) {
	var validationErr *pkgauth.ValidationError
	var referenceErr *auth.ReferenceError
	var conflictErr *auth.ConflictError
	switch {
	case errors.Is(err, auth.ErrActorNotAllowed):
		writeForbidden(w, auth.ErrActorNotAllowed.Error())
	case errors.Is(err, pkgauth.ErrUserNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Pengguna tidak ditemukan")
	case errors.As(err, &validationErr):
		writeValidationError(w, validationErr.Field, validationErr.Message)
	case errors.As(err, &referenceErr):
		writeValidationError(w, referenceErr.Field, referenceErr.Message)
	case errors.As(err, &conflictErr):
		writeJSON(w, http.StatusConflict, ErrorResponse{
			Error: "conflict", Message: "Data sudah digunakan",
			Details: []FieldError{{Field: conflictErr.Field, Message: conflictErr.Message}},
		})
	case errors.Is(err, pkgauth.ErrServiceUnavailable):
		writeServiceUnavailable(w, "Layanan sedang tidak tersedia")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "Terjadi kesalahan internal")
	}
}
