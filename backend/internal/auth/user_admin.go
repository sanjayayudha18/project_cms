package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"

	"github.com/cimb-niaga/cms/backend/internal/audit"
	"github.com/cimb-niaga/cms/backend/internal/db"
	"github.com/cimb-niaga/cms/backend/internal/vendorrole"
	"github.com/cimb-niaga/cms/pkg/auth"
	"github.com/cimb-niaga/cms/pkg/userrules"
)

// pgUniqueViolation is the Postgres error code for a unique-constraint
// violation, used as the create/update fallback when the pre-check misses a
// race (design.md "Error -> HTTP mapping").
const pgUniqueViolation = userrules.PgUniqueViolation

// Sentinel/structured errors for UserAdminService, distinct from
// pkg/auth.ValidationError (422 field validation) per design.md's error
// table: ConflictError -> 409, ReferenceError -> 400 "invalid_reference",
// the three ErrXxx sentinels -> 400 "bad_request".
var (
	// ErrImmutableField: an update attempted to change username or
	// auth_source (Req 4.2), which are identity/auth-path and permanent.
	ErrImmutableField = errors.New("username dan auth_source tidak dapat diubah")
	// ErrSelfSupervision: supervisor_id equals the target user's own id
	// (Req 4.6, mirrors the users_supervisor_not_self_chk DB CHECK).
	ErrSelfSupervision = errors.New("supervisor_id tidak boleh sama dengan id sendiri")
	// ErrLdapFieldsNotAllowed: vendor_id or temporary_password was supplied
	// for auth_source=ldap, which is vendor/local-only (Req 3.4).
	ErrLdapFieldsNotAllowed = errors.New("vendor_id dan temporary_password tidak boleh diisi untuk auth_source ldap")
	// ErrActorNotAllowed: the actor's role may not create/update users. The
	// route guard already enforces this; the service re-checks it (Sec 5
	// RBAC at middleware AND service, vendor-party-scope D8) -> 403.
	ErrActorNotAllowed = errors.New("anda tidak memiliki akses untuk mengelola pengguna")
)

// userAdminActorRoles may create/update users (vendor-party-scope D8:
// ADMIN_PARAM removed). Must match the RequireRoles guard in cmd/api/main.go.
var userAdminActorRoles = []string{"APPACCESS", "ADMIN"}

func isUserAdminActor(role string) bool {
	for _, allowed := range userAdminActorRoles {
		if strings.EqualFold(strings.TrimSpace(role), allowed) {
			return true
		}
	}
	return false
}

// ConflictError represents a 409 uniqueness conflict on a specific field
// (username/email/employee_id, Req 3.5, 4.5).
type ConflictError = userrules.ConflictError

// ReferenceError represents a 400 "invalid_reference" error: role/vendor_id/
// supervisor_id was supplied but does not resolve to an existing record
// (Req 3.6, 3.7, 4.7).
type ReferenceError = userrules.ReferenceError

// UserAdminRepo is the repository surface UserAdminService needs.
// *repository.UserAdminRepository satisfies this automatically. Narrow so
// tests can fake it without a DB (mirrors the ChangePasswordService /
// ApprovalOrchestrator narrow-interface pattern).
type UserAdminRepo interface {
	List(ctx context.Context, arg db.ListUsersAdminParams) ([]db.ListUsersAdminRow, error)
	Count(ctx context.Context, arg db.CountUsersAdminParams) (int64, error)
	GetByID(ctx context.Context, id int64) (*db.GetUserAdminByIDRow, error)
	Create(ctx context.Context, arg db.CreateUserAdminParams) (db.CreateUserAdminRow, error)
	Update(ctx context.Context, arg db.UpdateUserAdminParams) (db.UpdateUserAdminRow, error)
	FindByUsername(ctx context.Context, username string) (*int64, error)
	FindByEmail(ctx context.Context, email string) (*int64, error)
	FindByEmailExcludingID(ctx context.Context, email string, excludeID int64) (*int64, error)
	FindByEmployeeID(ctx context.Context, employeeID string) (*int64, error)
	FindByEmployeeIDExcludingID(ctx context.Context, employeeID string, excludeID int64) (*int64, error)
	GetRoleByName(ctx context.Context, role string) (*db.GetRoleByNameRow, error)
	VendorExists(ctx context.Context, vendorID int64) (bool, error)
	VendorBranchBelongsToVendor(ctx context.Context, branchID, vendorID int64) (bool, error)
	SupervisorExists(ctx context.Context, userID int64) (bool, error)
}

// VendorOptionsReader serves the vendor-options lookup (vendor-party-scope
// Req 2.7). Backed by a replica-pool *repository.UserAdminRepository.
type VendorOptionsReader interface {
	ListVendorOptions(ctx context.Context) ([]db.ListVendorOptionsAdminRow, error)
	ListVendorBranchOptions(ctx context.Context) ([]db.ListVendorBranchOptionsAdminRow, error)
}

// VendorOptions is the vendor + branch lookup for the admin user form.
type VendorOptions struct {
	Vendors  []db.ListVendorOptionsAdminRow
	Branches []db.ListVendorBranchOptionsAdminRow
}

// UserAdminService owns validation, uniqueness/reference resolution, and
// the audit-write guarantee for user create/update (Req 3-4). Disable/
// enable are NOT implemented here -- the handler calls the existing
// DeactivateUserService.Deactivate/Reactivate directly (design.md).
type UserAdminService struct {
	repo    UserAdminRepo
	options VendorOptionsReader
	audit   AuditWriter
}

// NewUserAdminService creates a UserAdminService with the given dependencies.
// options should read from the replica (Sec 6); repo stays on the primary.
func NewUserAdminService(repo UserAdminRepo, options VendorOptionsReader, auditWriter AuditWriter) *UserAdminService {
	return &UserAdminService{repo: repo, options: options, audit: auditWriter}
}

// CreateUserRequest holds the data for a POST /api/v1/admin/users request
// (Req 3.1). Role is the role text (e.g. "APPACCESS"), resolved to role_id.
type CreateUserRequest struct {
	Username          string
	FullName          string
	Email             string
	Role              string
	IsKaryawan        bool
	AuthSource        string // "ldap" | "local"
	TemporaryPassword string // required when AuthSource == "local"
	EmployeeID        string
	VendorID          *int64
	VendorBranchID    *int64 // nil = vendor-wide; vendor roles only
	SupervisorID      *int64
	ApprovalLevel     *int32
}

// UpdateUserRequest holds the data for a PUT /api/v1/admin/users/{id}
// request (Req 4.1). Username/AuthSource are accepted only so an attempt to
// change them can be detected and rejected (Req 4.2) -- nil means the field
// was not sent at all.
type UpdateUserRequest struct {
	Username   *string
	AuthSource *string
	FullName   string
	Email      string
	Role       string
	IsKaryawan bool
	EmployeeID string
	VendorID   *int64
	// VendorBranchIDSet=false means the field was absent from the body: keep
	// the stored branch (decision A). Set with a nil VendorBranchID clears it.
	VendorBranchID    *int64
	VendorBranchIDSet bool
	SupervisorID      *int64
	ApprovalLevel     *int32
}

// List returns a page of users matching the given filters (Req 2). Read-
// only, never writes an audit entry (Req 9.5).
func (s *UserAdminService) List(ctx context.Context, arg db.ListUsersAdminParams) ([]db.ListUsersAdminRow, error) {
	return s.repo.List(ctx, arg)
}

// Count returns the total number of users matching the given filters,
// without pagination (Req 2.8). Read-only, never writes an audit entry.
func (s *UserAdminService) Count(ctx context.Context, arg db.CountUsersAdminParams) (int64, error) {
	return s.repo.Count(ctx, arg)
}

// Get returns a user by id, including soft-deleted rows. Returns nil, nil
// if no matching user is found. Read-only, never writes an audit entry.
func (s *UserAdminService) Get(ctx context.Context, id int64) (*db.GetUserAdminByIDRow, error) {
	return s.repo.GetByID(ctx, id)
}

// VendorOptions returns active vendors and their active branches for the
// admin user form (vendor-party-scope Req 2.7). Read-only, no audit.
func (s *UserAdminService) VendorOptions(ctx context.Context) (VendorOptions, error) {
	vendors, err := s.options.ListVendorOptions(ctx)
	if err != nil {
		return VendorOptions{}, fmt.Errorf("listing vendor options: %w", err)
	}
	branches, err := s.options.ListVendorBranchOptions(ctx)
	if err != nil {
		return VendorOptions{}, fmt.Errorf("listing vendor branch options: %w", err)
	}
	return VendorOptions{Vendors: vendors, Branches: branches}, nil
}

// Create validates the request, enforces the auth_source rules (Resolved
// Decision 5: local sets password_hash + must_change_password=true in the
// SAME insert, no separate SetInitialPassword call), resolves references,
// inserts the user, and writes a user_created audit entry (Req 3, 9.1-9.4).
// The temporary password is NEVER placed in the audit payload -- the
// created row (db.CreateUserAdminRow) has no password_hash field at all.
func (s *UserAdminService) Create(ctx context.Context, actorID int64, actorRole string, req CreateUserRequest, actorIP string) (db.CreateUserAdminRow, error) {
	if !isUserAdminActor(actorRole) {
		return db.CreateUserAdminRow{}, ErrActorNotAllowed
	}
	username := strings.TrimSpace(req.Username)
	fullName := strings.TrimSpace(req.FullName)
	email := strings.TrimSpace(req.Email)
	role := strings.TrimSpace(req.Role)
	authSource := strings.TrimSpace(req.AuthSource)
	employeeID := strings.TrimSpace(req.EmployeeID)

	// Vendor users are created only through the User Vendor menu, which also
	// sets the vault scope (vendor-user-registration R9.3).
	if vendorrole.IsVendor(role) {
		return db.CreateUserAdminRow{}, errVendorUserElsewhere
	}
	if username == "" {
		return db.CreateUserAdminRow{}, &auth.ValidationError{Field: "username", Message: "wajib diisi"}
	}
	if err := userrules.ValidateProfile(fullName, email, role); err != nil {
		return db.CreateUserAdminRow{}, err
	}
	if err := vendorFields(role, authSource, req.VendorID, req.VendorBranchID); err != nil {
		return db.CreateUserAdminRow{}, err
	}
	// Only local users get a hash, and they must change it on first login.
	passwordHash, err := localCredentials(authSource, req.VendorID, req.TemporaryPassword)
	if err != nil {
		return db.CreateUserAdminRow{}, err
	}

	existingID, err := s.repo.FindByUsername(ctx, username)
	if err := userrules.Uniqueness("username", existingID, err); err != nil {
		return db.CreateUserAdminRow{}, err
	}
	existingID, err = s.repo.FindByEmail(ctx, email)
	if err := userrules.Uniqueness("email", existingID, err); err != nil {
		return db.CreateUserAdminRow{}, err
	}
	if employeeID != "" {
		existingID, err = s.repo.FindByEmployeeID(ctx, employeeID)
		if err := userrules.Uniqueness("employee_id", existingID, err); err != nil {
			return db.CreateUserAdminRow{}, err
		}
	}

	roleID, err := s.resolveReferences(ctx, role, req.VendorID, req.SupervisorID)
	if err != nil {
		return db.CreateUserAdminRow{}, err
	}
	if err := s.checkVendorBranch(ctx, req.VendorID, req.VendorBranchID); err != nil {
		return db.CreateUserAdminRow{}, err
	}

	created, err := s.repo.Create(ctx, db.CreateUserAdminParams{
		RoleID:             roleID,
		EmployeeID:         userrules.NilIfEmpty(employeeID),
		Username:           username,
		FullName:           fullName,
		Email:              email,
		IsKaryawan:         req.IsKaryawan,
		AuthSource:         authSource,
		PasswordHash:       passwordHash,
		VendorID:           req.VendorID,
		VendorBranchID:     req.VendorBranchID,
		SupervisorID:       req.SupervisorID,
		ApprovalLevel:      req.ApprovalLevel,
		MustChangePassword: passwordHash != nil,
	})
	if err != nil {
		if field, ok := conflictFieldFromPgError(err); ok {
			return db.CreateUserAdminRow{}, &ConflictError{Field: field, Message: "sudah digunakan"}
		}
		return db.CreateUserAdminRow{}, fmt.Errorf("creating user: %w", err)
	}

	// Never include password/hash values in the audit trail -- created has
	// no PasswordHash field (CreateUserAdmin's RETURNING excludes it).
	if err := s.audit.Write(ctx, audit.Entry{
		ActorID:    actorID,
		Action:     "user_created",
		EntityType: "user",
		EntityID:   created.ID,
		After:      created,
		IP:         actorIP,
	}); err != nil {
		return db.CreateUserAdminRow{}, fmt.Errorf("write audit log: %w", err)
	}

	return created, nil
}

// Update validates and overwrites a user's editable fields, rejecting any
// attempt to change username/auth_source, self-supervision, and unresolved
// references (Req 4, 9.1-9.4). A missing or soft-disabled target id is a
// 404 (auth.ErrUserNotFound) -- a disabled user must be enabled before it
// can be edited.
func (s *UserAdminService) Update(ctx context.Context, actorID int64, actorRole string, id int64, req UpdateUserRequest, actorIP string) (db.UpdateUserAdminRow, error) {
	if !isUserAdminActor(actorRole) {
		return db.UpdateUserAdminRow{}, ErrActorNotAllowed
	}
	before, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return db.UpdateUserAdminRow{}, fmt.Errorf("loading user: %w", err)
	}
	// Service accounts (ext-user-api) are invisible to AdminUserAPI (Req 9.5).
	if before == nil || before.DeletedAt.Valid || before.AuthSource == userrules.AuthSourceService {
		return db.UpdateUserAdminRow{}, auth.ErrUserNotFound
	}

	if changesImmutable(req, before) {
		return db.UpdateUserAdminRow{}, ErrImmutableField
	}
	if changesVendorScope(req, before) {
		return db.UpdateUserAdminRow{}, errVendorUserElsewhere
	}

	fullName := strings.TrimSpace(req.FullName)
	email := strings.TrimSpace(req.Email)
	role := strings.TrimSpace(req.Role)
	if err := userrules.ValidateProfile(fullName, email, role); err != nil {
		return db.UpdateUserAdminRow{}, err
	}
	branchID := before.VendorBranchID
	if req.VendorBranchIDSet {
		branchID = req.VendorBranchID
	}
	if err := vendorFields(role, before.AuthSource, req.VendorID, branchID); err != nil {
		return db.UpdateUserAdminRow{}, err
	}

	if req.SupervisorID != nil && *req.SupervisorID == id {
		return db.UpdateUserAdminRow{}, ErrSelfSupervision
	}

	employeeID := strings.TrimSpace(req.EmployeeID)
	if err := s.uniqueOnUpdate(ctx, id, before, email, employeeID); err != nil {
		return db.UpdateUserAdminRow{}, err
	}

	roleID, err := s.resolveReferences(ctx, role, req.VendorID, req.SupervisorID)
	if err != nil {
		return db.UpdateUserAdminRow{}, err
	}
	// An unchanged (vendor, branch) pair is not re-checked, so a branch that was
	// disabled later does not block unrelated edits; the FK still guards ownership.
	if !samePtr(branchID, before.VendorBranchID) || !samePtr(req.VendorID, before.VendorID) {
		if err := s.checkVendorBranch(ctx, req.VendorID, branchID); err != nil {
			return db.UpdateUserAdminRow{}, err
		}
	}

	updated, err := s.repo.Update(ctx, db.UpdateUserAdminParams{
		ID:             id,
		FullName:       fullName,
		Email:          email,
		RoleID:         roleID,
		IsKaryawan:     req.IsKaryawan,
		EmployeeID:     userrules.NilIfEmpty(employeeID),
		VendorID:       req.VendorID,
		VendorBranchID: branchID,
		SupervisorID:   req.SupervisorID,
		ApprovalLevel:  req.ApprovalLevel,
	})
	if err != nil {
		return db.UpdateUserAdminRow{}, mapUserUpdateError(err)
	}

	if err := s.audit.Write(ctx, audit.Entry{
		ActorID:    actorID,
		Action:     "user_updated",
		EntityType: "user",
		EntityID:   id,
		Before:     before,
		After:      updated,
		IP:         actorIP,
	}); err != nil {
		return db.UpdateUserAdminRow{}, fmt.Errorf("write audit log: %w", err)
	}

	return updated, nil
}

// changesImmutable reports an attempt to change username or auth_source.
func changesImmutable(req UpdateUserRequest, before *db.GetUserAdminByIDRow) bool {
	return (req.Username != nil && strings.TrimSpace(*req.Username) != before.Username) ||
		(req.AuthSource != nil && strings.TrimSpace(*req.AuthSource) != before.AuthSource)
}

// errVendorUserElsewhere rejects vendor-user role/vendor/branch management on
// the general Admin Users API (vendor-user-registration R9.3, R9.4). A
// ValidationError so the handler answers 422 with field "role".
var errVendorUserElsewhere = &auth.ValidationError{Field: "role", Message: "user vendor dikelola lewat menu User Vendor"}

// changesVendorScope reports an update that would change the role, vendor or
// branch of a vendor user, or turn a non-vendor user into one (R9.4). Other
// fields (name, email, ...) of a vendor user stay editable here.
func changesVendorScope(req UpdateUserRequest, before *db.GetUserAdminByIDRow) bool {
	role := strings.TrimSpace(req.Role)
	if !vendorrole.IsVendor(before.Role) {
		return vendorrole.IsVendor(role)
	}
	return !strings.EqualFold(role, before.Role) ||
		!samePtr(req.VendorID, before.VendorID) ||
		(req.VendorBranchIDSet && !samePtr(req.VendorBranchID, before.VendorBranchID))
}

// uniqueOnUpdate re-checks uniqueness only for values that actually changed.
func (s *UserAdminService) uniqueOnUpdate(ctx context.Context, id int64, before *db.GetUserAdminByIDRow, email, employeeID string) error {
	if email != before.Email {
		existingID, err := s.repo.FindByEmailExcludingID(ctx, email, id)
		if err := userrules.Uniqueness("email", existingID, err); err != nil {
			return err
		}
	}
	if employeeID != "" && (before.EmployeeID == nil || employeeID != *before.EmployeeID) {
		existingID, err := s.repo.FindByEmployeeIDExcludingID(ctx, employeeID, id)
		if err := userrules.Uniqueness("employee_id", existingID, err); err != nil {
			return err
		}
	}
	return nil
}

func mapUserUpdateError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		// The query filters deleted_at IS NULL -- a race where the user
		// was disabled between the pre-check and this UPDATE lands here too.
		return auth.ErrUserNotFound
	}
	if field, ok := conflictFieldFromPgError(err); ok {
		return &ConflictError{Field: field, Message: "sudah digunakan"}
	}
	return fmt.Errorf("updating user: %w", err)
}

// vendorFields enforces the vendor-role rules that need no DB (vendor-party-
// scope Req 1.4, 2.2, 2.3): a VendorPortal role needs auth_source=local and a
// vendor_id; any other role must not carry a vendor_branch_id.
func vendorFields(role, authSource string, vendorID, branchID *int64) error {
	if !vendorrole.IsVendor(role) {
		if branchID != nil {
			return &ReferenceError{Field: "vendor_branch_id", Message: "hanya untuk role vendor"}
		}
		// A vendor user (local, vendor_id set) may not hold a main-portal role (Req 2.5).
		// LDAP + vendor_id keeps its own error (ErrLdapFieldsNotAllowed in localCredentials).
		if vendorID != nil && authSource != userrules.AuthSourceLDAP {
			return &ReferenceError{Field: "vendor_id", Message: "hanya untuk role vendor"}
		}
		return nil
	}
	if authSource != "local" {
		return &auth.ValidationError{Field: "auth_source", Message: "harus local untuk role vendor"}
	}
	if vendorID == nil {
		return &auth.ValidationError{Field: "vendor_id", Message: "wajib diisi untuk role vendor"}
	}
	return nil
}

// checkVendorBranch verifies branchID is an active branch of vendorID (Req
// 2.4). nil branchID = vendor-wide, always valid.
func (s *UserAdminService) checkVendorBranch(ctx context.Context, vendorID, branchID *int64) error {
	if branchID == nil {
		return nil
	}
	if vendorID == nil {
		return &ReferenceError{Field: "vendor_branch_id", Message: "membutuhkan vendor_id"}
	}
	ok, err := s.repo.VendorBranchBelongsToVendor(ctx, *branchID, *vendorID)
	if err != nil {
		return fmt.Errorf("checking vendor branch reference: %w", err)
	}
	if !ok {
		return &ReferenceError{Field: "vendor_branch_id", Message: "bukan cabang aktif milik vendor"}
	}
	return nil
}

func samePtr(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// localCredentials enforces the auth_source rules (Req 3.4, Resolved Decision
// 5) and returns the bcrypt hash of the temporary password for a local user,
// nil for an LDAP user (who never has a local password).
func localCredentials(authSource string, vendorID *int64, temporaryPassword string) (*string, error) {
	switch authSource {
	case "ldap":
		if vendorID != nil || temporaryPassword != "" {
			return nil, ErrLdapFieldsNotAllowed
		}
		return nil, nil
	case "local":
		if vendorID == nil {
			return nil, &auth.ValidationError{Field: "vendor_id", Message: "wajib diisi untuk auth_source local"}
		}
		if temporaryPassword == "" {
			return nil, &auth.ValidationError{Field: "temporary_password", Message: "wajib diisi untuk auth_source local"}
		}
		if err := auth.ValidatePasswordStrength(temporaryPassword); err != nil {
			return nil, remapPasswordFieldError(err)
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(temporaryPassword), BcryptCost)
		if err != nil {
			return nil, auth.ErrServiceUnavailable
		}
		h := string(hash)
		return &h, nil
	}
	return nil, &auth.ValidationError{Field: "auth_source", Message: "harus ldap atau local"}
}

// resolveReferences resolves the role name to its id and checks that the
// optional vendor/supervisor exist (Req 3.6, 3.7, 4.7).
func (s *UserAdminService) resolveReferences(ctx context.Context, role string, vendorID, supervisorID *int64) (int64, error) {
	// The service-account role is reserved for ext-user-api clients (Req 9.6).
	if role == userrules.ServiceRole {
		return 0, &ReferenceError{Field: "role", Message: "tidak dapat diberikan"}
	}
	roleRow, err := s.repo.GetRoleByName(ctx, role)
	if err != nil {
		return 0, fmt.Errorf("resolving role: %w", err)
	}
	if roleRow == nil {
		return 0, &ReferenceError{Field: "role", Message: "tidak ditemukan"}
	}
	if vendorID != nil {
		ok, err := s.repo.VendorExists(ctx, *vendorID)
		if err != nil {
			return 0, fmt.Errorf("checking vendor reference: %w", err)
		}
		if !ok {
			return 0, &ReferenceError{Field: "vendor_id", Message: "tidak ditemukan"}
		}
	}
	if supervisorID != nil {
		ok, err := s.repo.SupervisorExists(ctx, *supervisorID)
		if err != nil {
			return 0, fmt.Errorf("checking supervisor reference: %w", err)
		}
		if !ok {
			return 0, &ReferenceError{Field: "supervisor_id", Message: "tidak ditemukan"}
		}
	}
	return roleRow.ID, nil
}

// remapPasswordFieldError rewrites a *pkg/auth.ValidationError from
// ValidatePasswordStrength (which hardcodes Field "new_password") to
// "temporary_password", so the User_Form_Dialog can surface the message
// against the right field (Req 11.3a).
func remapPasswordFieldError(err error) error {
	var valErr *auth.ValidationError
	if errors.As(err, &valErr) {
		return &auth.ValidationError{Field: "temporary_password", Message: valErr.Message}
	}
	return err
}

// conflictFieldFromPgError maps a Postgres unique-violation error to the
// offending field via its constraint name (design.md "409 detection"
// fallback for a race the pre-check missed). ok=false means err is not a
// unique violation at all.
func conflictFieldFromPgError(err error) (field string, ok bool) {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != pgUniqueViolation {
		return "", false
	}
	return userrules.ConflictFieldFromConstraint(pgErr.ConstraintName), true
}
