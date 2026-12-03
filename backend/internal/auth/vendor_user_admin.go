package auth

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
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

// VendorUserAdminService manages vendor (VendorPortal) users and their vault
// assignment (spec vendor-user-registration, R1-R5, R11). Changes apply
// immediately -- documented GR#3 deviation like Role Management: every change
// runs in one pgx.Tx together with its audit_logs row, so a failed audit write
// rolls the change back (R3.8). ADMIN/APPACCESS is re-checked in every method
// (route guard + service, R1.3).

// VaultMode is how a vendor user's vault scope is stored.
type VaultMode string

const (
	// VaultModeBranchAll = no user_vendor_vaults rows: every active vault of the
	// user's branch, or of the whole vendor when the user has no branch.
	VaultModeBranchAll VaultMode = "branch_all"
	// VaultModeSelected = only the vaults listed in user_vendor_vaults.
	VaultModeSelected VaultMode = "selected"
)

// Audit actions written by VendorUserAdminService.
const (
	auditVendorUserCreated       = "vendor_user_created"
	auditVendorUserUpdated       = "vendor_user_updated"
	auditVendorUserDisabled      = "vendor_user_disabled"
	auditVendorUserEnabled       = "vendor_user_enabled"
	auditVendorUserPasswordReset = "vendor_user_password_reset"
	auditEntityUser              = "user"
)

// Postgres error codes, constraint names the vault-assignment writes can hit, and limits.
const (
	pgForeignKeyViolation   = "23503"
	pgCheckViolation        = "23514"
	vaultBranchTriggerName  = "trg_user_vendor_vaults_branch_chk"
	userVendorVaultsPrefix  = "user_vendor_vaults_"
	usersBranchOwnerFK      = "users_vendor_branch_owner_fk"
	defaultVendorUserPage   = 25
	maxVendorUserPageSize   = 100
	temporaryPasswordLength = 16
)

// Temporary password alphabet: no look-alikes (0/O, 1/l/I).
const (
	tempPassUpperChars  = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	tempPassLowerChars  = "abcdefghijkmnopqrstuvwxyz"
	tempPassDigitChars  = "23456789"
	tempPassSymbolChars = "!@#$%^&*-_=+?" //nolint:gosec // G101: character alphabet, not a credential
)

// Actor is the acting admin, resolved from the JWT by the handler.
type Actor struct {
	ID   int64
	Role string
	IP   string
}

// VendorUserInput is the create/update body. On Update, Username and VendorID
// are only compared against the stored values (they cannot change, R4.3);
// empty / 0 means "not sent".
type VendorUserInput struct {
	Username       string
	FullName       string
	Email          string
	Role           string
	VendorID       int64
	VendorBranchID *int64
	VaultMode      VaultMode
	VaultIDs       []int64 // >= 1 when VaultMode == selected; duplicates dropped
}

// VendorUserFilter is the list query. Status "" = "active".
type VendorUserFilter struct {
	VendorID       *int64
	VendorBranchID *int64
	Status         string // active | inactive | all
	Q              string
	Page           int
	PageSize       int
}

// VendorUserRef is a {id, name} pair (vendor or branch).
type VendorUserRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// VendorUserVault is one assigned vault; IsEffective = still inside user_vault_scope.
type VendorUserVault struct {
	ID          int64  `json:"id"`
	VaultName   string `json:"vault_name"`
	IsEffective bool   `json:"is_effective"`
}

// VendorUserDetail is the `user` object of the API (design "Handler"). It never
// carries password_hash (R11.3).
type VendorUserDetail struct {
	ID                 int64             `json:"id"`
	Username           string            `json:"username"`
	FullName           string            `json:"full_name"`
	Email              string            `json:"email"`
	Role               string            `json:"role"`
	Vendor             *VendorUserRef    `json:"vendor"`
	Branch             *VendorUserRef    `json:"branch"`
	IsActive           bool              `json:"is_active"`
	MustChangePassword bool              `json:"must_change_password"`
	VaultMode          VaultMode         `json:"vault_mode"`
	Vaults             []VendorUserVault `json:"vaults"`
	ScopeSummary       string            `json:"scope_summary"`
	AssignmentInvalid  bool              `json:"assignment_invalid"`
}

// VendorUserPage is one page of the list.
type VendorUserPage struct {
	Items    []VendorUserDetail
	Total    int64
	Page     int
	PageSize int
}

// VendorUserOptions feeds the form. Branches and Vaults are filled only when a
// vendor id is given.
type VendorUserOptions struct {
	Roles    []db.ListVendorUserRoleOptionsRow
	Vendors  []db.ListVendorOptionsAdminRow
	Branches []db.ListVendorBranchOptionsAdminRow
	Vaults   []db.ListVendorUserVaultOptionsRow
}

// VendorUserReader is the replica surface (*db.Queries satisfies it).
type VendorUserReader interface {
	ListVendorUsersAdmin(ctx context.Context, arg db.ListVendorUsersAdminParams) ([]db.ListVendorUsersAdminRow, error)
	CountVendorUsersAdmin(ctx context.Context, arg db.CountVendorUsersAdminParams) (int64, error)
	GetVendorUserAdminByID(ctx context.Context, id int64) (db.GetVendorUserAdminByIDRow, error)
	ListVendorUserRoleOptions(ctx context.Context) ([]db.ListVendorUserRoleOptionsRow, error)
	ListVendorOptionsAdmin(ctx context.Context) ([]db.ListVendorOptionsAdminRow, error)
	ListVendorBranchOptionsAdmin(ctx context.Context) ([]db.ListVendorBranchOptionsAdminRow, error)
	ListVendorUserVaultOptions(ctx context.Context, vendorID int64) ([]db.ListVendorUserVaultOptionsRow, error)
}

// VendorUserTxQueries is the primary-pool surface used inside a change tx
// (*db.Queries satisfies it).
type VendorUserTxQueries interface {
	GetRoleByName(ctx context.Context, role string) (db.GetRoleByNameRow, error)
	VendorExistsAdmin(ctx context.Context, id int64) (bool, error)
	VendorBranchBelongsToVendor(ctx context.Context, arg db.VendorBranchBelongsToVendorParams) (bool, error)
	ListActiveVaultsOfBranch(ctx context.Context, arg db.ListActiveVaultsOfBranchParams) ([]int64, error)
	FindUserAdminByUsername(ctx context.Context, username string) (int64, error)
	FindUserAdminByEmail(ctx context.Context, email string) (int64, error)
	FindUserAdminByEmailExcludingID(ctx context.Context, arg db.FindUserAdminByEmailExcludingIDParams) (int64, error)
	InsertVendorUserAdmin(ctx context.Context, arg db.InsertVendorUserAdminParams) (int64, error)
	LockVendorUserAdmin(ctx context.Context, id int64) (db.LockVendorUserAdminRow, error)
	ListVendorUserVaultIDs(ctx context.Context, userID int64) ([]int64, error)
	UpdateVendorUserAdmin(ctx context.Context, arg db.UpdateVendorUserAdminParams) error
	DeleteVendorUserVaults(ctx context.Context, userID int64) error
	InsertVendorUserVault(ctx context.Context, arg db.InsertVendorUserVaultParams) error
	SetVendorUserActive(ctx context.Context, arg db.SetVendorUserActiveParams) error
	SetVendorUserPassword(ctx context.Context, arg db.SetVendorUserPasswordParams) error
	GetVendorUserAdminByID(ctx context.Context, id int64) (db.GetVendorUserAdminByIDRow, error)
}

// TxBeginner opens a tx on the primary pool (*pgxpool.Pool satisfies it).
type TxBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// TxAuditWriter writes an audit row on the given tx (*audit.Writer satisfies it).
type TxAuditWriter interface {
	WriteTx(ctx context.Context, tx db.DBTX, entry audit.Entry) error
}

// Compile-time checks that the real implementations fit the narrow interfaces.
var (
	_ VendorUserReader    = (*db.Queries)(nil)
	_ VendorUserTxQueries = (*db.Queries)(nil)
	_ TxAuditWriter       = (*audit.Writer)(nil)
)

// VendorUserAdminService: see the comment at the top of this file.
type VendorUserAdminService struct {
	reader  VendorUserReader
	pool    TxBeginner
	audit   TxAuditWriter
	queries func(db.DBTX) VendorUserTxQueries // swapped by tests
}

// NewVendorUserAdminService wires the service. reader must be on the replica,
// pool on the primary (Sec 6).
func NewVendorUserAdminService(reader VendorUserReader, pool TxBeginner, auditWriter TxAuditWriter) *VendorUserAdminService {
	return &VendorUserAdminService{
		reader:  reader,
		pool:    pool,
		audit:   auditWriter,
		queries: func(t db.DBTX) VendorUserTxQueries { return db.New(t) },
	}
}

// vendorUserAudit is the audit snapshot: profile + scope, never a password or hash (R11.3).
type vendorUserAudit struct {
	Username       string    `json:"username"`
	FullName       string    `json:"full_name"`
	Email          string    `json:"email"`
	Role           string    `json:"role"`
	VendorID       int64     `json:"vendor_id"`
	VendorBranchID *int64    `json:"vendor_branch_id"`
	VaultMode      VaultMode `json:"vault_mode"`
	VaultIDs       []int64   `json:"vault_ids"`
}

// resolvedInput is a validated VendorUserInput.
type resolvedInput struct {
	username, fullName, email, role string
	roleID, vendorID                int64
	branchID                        *int64
	mode                            VaultMode
	vaultIDs                        []int64
}

func (r resolvedInput) snapshot() vendorUserAudit {
	return vendorUserAudit{
		Username: r.username, FullName: r.fullName, Email: r.email, Role: r.role,
		VendorID: r.vendorID, VendorBranchID: r.branchID, VaultMode: r.mode, VaultIDs: r.vaultIDs,
	}
}

// ---------------------------------------------------------------------------
// Reads (replica)
// ---------------------------------------------------------------------------

// List returns one page of vendor users (R2.1, R2.2). Replica, no audit.
func (s *VendorUserAdminService) List(ctx context.Context, actorRole string, f VendorUserFilter) (VendorUserPage, error) {
	if !isUserAdminActor(actorRole) {
		return VendorUserPage{}, ErrActorNotAllowed
	}
	status, err := normalizeStatus(f.Status)
	if err != nil {
		return VendorUserPage{}, err
	}
	page, size := f.Page, f.PageSize
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = defaultVendorUserPage
	}
	size = min(size, maxVendorUserPageSize)
	q := userrules.NilIfEmpty(strings.TrimSpace(f.Q))

	rows, err := s.reader.ListVendorUsersAdmin(ctx, db.ListVendorUsersAdminParams{
		VendorID: f.VendorID, VendorBranchID: f.VendorBranchID, Q: q, Status: status,
		PageLimit: int64(size), PageOffset: int64((page - 1) * size),
	})
	if err != nil {
		return VendorUserPage{}, fmt.Errorf("listing vendor users: %w", err)
	}
	total, err := s.reader.CountVendorUsersAdmin(ctx, db.CountVendorUsersAdminParams{
		VendorID: f.VendorID, VendorBranchID: f.VendorBranchID, Q: q, Status: status,
	})
	if err != nil {
		return VendorUserPage{}, fmt.Errorf("counting vendor users: %w", err)
	}
	items := make([]VendorUserDetail, 0, len(rows))
	for _, r := range rows {
		d, err := toVendorUserDetail(listRowAsDetailRow(r))
		if err != nil {
			return VendorUserPage{}, err
		}
		items = append(items, d)
	}
	return VendorUserPage{Items: items, Total: total, Page: page, PageSize: size}, nil
}

func normalizeStatus(s string) (string, error) {
	switch strings.TrimSpace(s) {
	case "", "active":
		return "active", nil
	case "inactive", "all":
		return strings.TrimSpace(s), nil
	}
	return "", &auth.ValidationError{Field: "status", Message: "harus active, inactive, atau all"}
}

// Options returns the form lookups (R3.1, R3.2). Replica, no audit.
func (s *VendorUserAdminService) Options(ctx context.Context, actorRole string, vendorID *int64) (VendorUserOptions, error) {
	if !isUserAdminActor(actorRole) {
		return VendorUserOptions{}, ErrActorNotAllowed
	}
	roles, err := s.reader.ListVendorUserRoleOptions(ctx)
	if err != nil {
		return VendorUserOptions{}, fmt.Errorf("listing vendor roles: %w", err)
	}
	roles = slices.DeleteFunc(roles, func(r db.ListVendorUserRoleOptionsRow) bool { return userrules.IsPrivileged(r.Role) })
	vendors, err := s.reader.ListVendorOptionsAdmin(ctx)
	if err != nil {
		return VendorUserOptions{}, fmt.Errorf("listing vendors: %w", err)
	}
	out := VendorUserOptions{Roles: roles, Vendors: vendors}
	if vendorID == nil {
		return out, nil
	}
	branches, err := s.reader.ListVendorBranchOptionsAdmin(ctx)
	if err != nil {
		return VendorUserOptions{}, fmt.Errorf("listing vendor branches: %w", err)
	}
	out.Branches = slices.DeleteFunc(branches, func(b db.ListVendorBranchOptionsAdminRow) bool { return b.VendorID != *vendorID })
	if out.Vaults, err = s.reader.ListVendorUserVaultOptions(ctx, *vendorID); err != nil {
		return VendorUserOptions{}, fmt.Errorf("listing vendor vaults: %w", err)
	}
	return out, nil
}

// Get returns one vendor user. A non-vendor / non-local id is ErrUserNotFound (R11.2).
func (s *VendorUserAdminService) Get(ctx context.Context, actorRole string, id int64) (VendorUserDetail, error) {
	if !isUserAdminActor(actorRole) {
		return VendorUserDetail{}, ErrActorNotAllowed
	}
	row, err := s.reader.GetVendorUserAdminByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return VendorUserDetail{}, auth.ErrUserNotFound
	}
	if err != nil {
		return VendorUserDetail{}, fmt.Errorf("loading vendor user: %w", err)
	}
	return toVendorUserDetail(row)
}

// ---------------------------------------------------------------------------
// Writes (primary, one tx each, audit in the same tx)
// ---------------------------------------------------------------------------

// Create registers a local vendor user with a system-generated temporary
// password (returned once, never stored in clear or audited) and its vault
// assignment (R3.2-R3.8).
func (s *VendorUserAdminService) Create(ctx context.Context, actor Actor, in VendorUserInput) (VendorUserDetail, string, error) {
	if !isUserAdminActor(actor.Role) {
		return VendorUserDetail{}, "", ErrActorNotAllowed
	}
	password, hash, err := newTemporaryCredentials()
	if err != nil {
		return VendorUserDetail{}, "", err
	}
	var detail VendorUserDetail
	err = s.inTx(ctx, func(tx pgx.Tx, q VendorUserTxQueries) error {
		res, err := s.resolveCreate(ctx, q, in)
		if err != nil {
			return err
		}
		id, err := q.InsertVendorUserAdmin(ctx, db.InsertVendorUserAdminParams{
			RoleID: res.roleID, Username: res.username, FullName: res.fullName, Email: res.email,
			PasswordHash: &hash, VendorID: &res.vendorID, VendorBranchID: res.branchID,
		})
		if err != nil {
			return mapVendorUserWriteError(err, "creating vendor user")
		}
		if err := insertVaults(ctx, q, id, res, actor.ID); err != nil {
			return err
		}
		if err := s.audit.WriteTx(ctx, tx, audit.Entry{
			ActorID: actor.ID, Action: auditVendorUserCreated, EntityType: auditEntityUser, EntityID: id,
			After: res.snapshot(), IP: actor.IP,
		}); err != nil {
			return fmt.Errorf("write audit log: %w", err)
		}
		detail, err = loadDetailTx(ctx, q, id)
		return err
	})
	if err != nil {
		return VendorUserDetail{}, "", err
	}
	return detail, password, nil
}

// Update changes profile, role, branch and vault assignment (R4.1-R4.4). The
// user row is locked; vendor and username cannot change; the assignment is
// deleted and rewritten in the same tx (so a branch change drops old rows, R4.2).
func (s *VendorUserAdminService) Update(ctx context.Context, actor Actor, id int64, in VendorUserInput) (VendorUserDetail, error) {
	if !isUserAdminActor(actor.Role) {
		return VendorUserDetail{}, ErrActorNotAllowed
	}
	var detail VendorUserDetail
	err := s.inTx(ctx, func(tx pgx.Tx, q VendorUserTxQueries) error {
		before, beforeVaults, err := lockVendorUser(ctx, q, id)
		if err != nil {
			return err
		}
		res, err := s.resolveUpdate(ctx, q, before, in)
		if err != nil {
			return err
		}
		if err := q.DeleteVendorUserVaults(ctx, id); err != nil {
			return fmt.Errorf("deleting vault assignment: %w", err)
		}
		if err := q.UpdateVendorUserAdmin(ctx, db.UpdateVendorUserAdminParams{
			ID: id, FullName: res.fullName, Email: res.email, RoleID: res.roleID, VendorBranchID: res.branchID,
		}); err != nil {
			return mapVendorUserWriteError(err, "updating vendor user")
		}
		if err := insertVaults(ctx, q, id, res, actor.ID); err != nil {
			return err
		}
		if err := s.audit.WriteTx(ctx, tx, audit.Entry{
			ActorID: actor.ID, Action: auditVendorUserUpdated, EntityType: auditEntityUser, EntityID: id,
			Before: lockedSnapshot(before, beforeVaults), After: res.snapshot(), IP: actor.IP,
		}); err != nil {
			return fmt.Errorf("write audit log: %w", err)
		}
		detail, err = loadDetailTx(ctx, q, id)
		return err
	})
	return detail, err
}

// SetActive soft-disables (is_active=false, deleted_at=now()) or enables a
// vendor user; the vault assignment is kept (R5.2, R5.3).
func (s *VendorUserAdminService) SetActive(ctx context.Context, actor Actor, id int64, active bool) error {
	if !isUserAdminActor(actor.Role) {
		return ErrActorNotAllowed
	}
	action := auditVendorUserDisabled
	if active {
		action = auditVendorUserEnabled
	}
	return s.inTx(ctx, func(tx pgx.Tx, q VendorUserTxQueries) error {
		before, _, err := lockVendorUser(ctx, q, id)
		if err != nil {
			return err
		}
		if err := q.SetVendorUserActive(ctx, db.SetVendorUserActiveParams{ID: id, Active: active}); err != nil {
			return fmt.Errorf("setting vendor user active: %w", err)
		}
		if err := s.audit.WriteTx(ctx, tx, audit.Entry{
			ActorID: actor.ID, Action: action, EntityType: auditEntityUser, EntityID: id,
			Before: map[string]bool{"is_active": before.IsActive},
			After:  map[string]bool{"is_active": active},
			IP:     actor.IP,
		}); err != nil {
			return fmt.Errorf("write audit log: %w", err)
		}
		return nil
	})
}

// ResetPassword sets a new system-generated temporary password and forces a
// change at next login (R5.1). The value is returned once; the audit row has
// no password or hash (R11.3).
func (s *VendorUserAdminService) ResetPassword(ctx context.Context, actor Actor, id int64) (string, error) {
	if !isUserAdminActor(actor.Role) {
		return "", ErrActorNotAllowed
	}
	password, hash, err := newTemporaryCredentials()
	if err != nil {
		return "", err
	}
	err = s.inTx(ctx, func(tx pgx.Tx, q VendorUserTxQueries) error {
		if _, _, err := lockVendorUser(ctx, q, id); err != nil {
			return err
		}
		if err := q.SetVendorUserPassword(ctx, db.SetVendorUserPasswordParams{ID: id, PasswordHash: &hash}); err != nil {
			return fmt.Errorf("resetting vendor user password: %w", err)
		}
		if err := s.audit.WriteTx(ctx, tx, audit.Entry{
			ActorID: actor.ID, Action: auditVendorUserPasswordReset, EntityType: auditEntityUser, EntityID: id,
			After: map[string]bool{"must_change_password": true}, IP: actor.IP,
		}); err != nil {
			return fmt.Errorf("write audit log: %w", err)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return password, nil
}

// inTx runs fn in one primary tx and commits only when fn succeeds.
func (s *VendorUserAdminService) inTx(ctx context.Context, fn func(pgx.Tx, VendorUserTxQueries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx, s.queries(tx)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Validation (R3.5-R3.7, R4.3, R4.4)
// ---------------------------------------------------------------------------

func (s *VendorUserAdminService) resolveCreate(ctx context.Context, q VendorUserTxQueries, in VendorUserInput) (resolvedInput, error) {
	res := resolvedInput{
		username: strings.TrimSpace(in.Username), fullName: strings.TrimSpace(in.FullName),
		email: strings.TrimSpace(in.Email), role: strings.TrimSpace(in.Role),
		vendorID: in.VendorID, branchID: in.VendorBranchID,
	}
	if res.username == "" {
		return res, &auth.ValidationError{Field: "username", Message: "wajib diisi"}
	}
	if err := userrules.ValidateProfile(res.fullName, res.email, res.role); err != nil {
		return res, err
	}
	if res.vendorID <= 0 {
		return res, &auth.ValidationError{Field: "vendor_id", Message: "wajib diisi"}
	}
	if err := checkUnique(ctx, q, "username", res.username, 0); err != nil {
		return res, err
	}
	if err := checkUnique(ctx, q, "email", res.email, 0); err != nil {
		return res, err
	}
	if err := resolveRole(ctx, q, &res); err != nil {
		return res, err
	}
	ok, err := q.VendorExistsAdmin(ctx, res.vendorID)
	if err != nil {
		return res, fmt.Errorf("checking vendor: %w", err)
	}
	if !ok {
		return res, &ReferenceError{Field: "vendor_id", Message: "bukan vendor aktif"}
	}
	if err := checkBranch(ctx, q, res.vendorID, res.branchID); err != nil {
		return res, err
	}
	return res, resolveVaults(ctx, q, &res, in.VaultMode, in.VaultIDs)
}

func (s *VendorUserAdminService) resolveUpdate(ctx context.Context, q VendorUserTxQueries, before db.LockVendorUserAdminRow, in VendorUserInput) (resolvedInput, error) {
	res := resolvedInput{
		username: before.Username, fullName: strings.TrimSpace(in.FullName),
		email: strings.TrimSpace(in.Email), role: strings.TrimSpace(in.Role),
		branchID: in.VendorBranchID,
	}
	if before.VendorID != nil {
		res.vendorID = *before.VendorID
	}
	if u := strings.TrimSpace(in.Username); u != "" && u != before.Username {
		return res, &auth.ValidationError{Field: "username", Message: "tidak dapat diubah"}
	}
	if in.VendorID != 0 && in.VendorID != res.vendorID {
		return res, &auth.ValidationError{Field: "vendor_id", Message: "tidak dapat diubah"}
	}
	if err := userrules.ValidateProfile(res.fullName, res.email, res.role); err != nil {
		return res, err
	}
	if res.email != before.Email {
		if err := checkUnique(ctx, q, "email", res.email, before.ID); err != nil {
			return res, err
		}
	}
	if err := resolveRole(ctx, q, &res); err != nil {
		return res, err
	}
	// An unchanged branch is not re-checked (same rule as UserAdminService.Update).
	if !samePtr(res.branchID, before.VendorBranchID) {
		if err := checkBranch(ctx, q, res.vendorID, res.branchID); err != nil {
			return res, err
		}
	}
	return res, resolveVaults(ctx, q, &res, in.VaultMode, in.VaultIDs)
}

// resolveRole accepts only an existing, non-privileged VENDOR- role.
func resolveRole(ctx context.Context, q VendorUserTxQueries, res *resolvedInput) error {
	if !vendorrole.IsVendor(res.role) || userrules.IsPrivileged(res.role) {
		return &ReferenceError{Field: "role", Message: "harus role vendor"}
	}
	row, err := q.GetRoleByName(ctx, res.role)
	if errors.Is(err, pgx.ErrNoRows) {
		return &ReferenceError{Field: "role", Message: "tidak ditemukan"}
	}
	if err != nil {
		return fmt.Errorf("resolving role: %w", err)
	}
	res.roleID, res.role = row.ID, row.Role
	return nil
}

// checkBranch: nil = vendor-wide (valid); otherwise an active branch of the vendor.
func checkBranch(ctx context.Context, q VendorUserTxQueries, vendorID int64, branchID *int64) error {
	if branchID == nil {
		return nil
	}
	ok, err := q.VendorBranchBelongsToVendor(ctx, db.VendorBranchBelongsToVendorParams{BranchID: *branchID, VendorID: vendorID})
	if err != nil {
		return fmt.Errorf("checking vendor branch: %w", err)
	}
	if !ok {
		return &ReferenceError{Field: "vendor_branch_id", Message: "bukan cabang aktif milik vendor"}
	}
	return nil
}

// resolveVaults validates the mode and, for "selected", that every vault is an
// active vault of the chosen branch (R3.7, R4.4). Duplicates are dropped.
func resolveVaults(ctx context.Context, q VendorUserTxQueries, res *resolvedInput, mode VaultMode, ids []int64) error {
	switch mode {
	case "", VaultModeBranchAll:
		res.mode, res.vaultIDs = VaultModeBranchAll, []int64{}
		return nil
	case VaultModeSelected:
	default:
		return &auth.ValidationError{Field: "vault_mode", Message: "harus branch_all atau selected"}
	}
	if res.branchID == nil {
		return &auth.ValidationError{Field: "vendor_branch_id", Message: "wajib diisi bila memilih vault tertentu"}
	}
	unique := slices.Compact(slices.Sorted(slices.Values(ids)))
	if len(unique) == 0 {
		return &auth.ValidationError{Field: "vault_ids", Message: "pilih minimal satu vault"}
	}
	active, err := q.ListActiveVaultsOfBranch(ctx, db.ListActiveVaultsOfBranchParams{BranchID: *res.branchID, VendorID: res.vendorID})
	if err != nil {
		return fmt.Errorf("listing branch vaults: %w", err)
	}
	for _, id := range unique {
		if !slices.Contains(active, id) {
			return &ReferenceError{Field: "vault_ids", Message: "vault bukan vault aktif di cabang ini"}
		}
	}
	res.mode, res.vaultIDs = VaultModeSelected, unique
	return nil
}

// checkUnique maps a FindUserAdminBy* lookup to a ConflictError (R3.6).
// excludeID > 0 skips that user (email on update).
func checkUnique(ctx context.Context, q VendorUserTxQueries, field, value string, excludeID int64) error {
	var err error
	switch {
	case field == "username":
		_, err = q.FindUserAdminByUsername(ctx, value)
	case excludeID > 0:
		_, err = q.FindUserAdminByEmailExcludingID(ctx, db.FindUserAdminByEmailExcludingIDParams{Email: value, ID: excludeID})
	default:
		_, err = q.FindUserAdminByEmail(ctx, value)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("checking %s uniqueness: %w", field, err)
	}
	return &ConflictError{Field: field, Message: "sudah digunakan"}
}

// ---------------------------------------------------------------------------
// Tx helpers
// ---------------------------------------------------------------------------

// lockVendorUser locks the target row; a non-vendor / non-local id is ErrUserNotFound (R11.2).
func lockVendorUser(ctx context.Context, q VendorUserTxQueries, id int64) (db.LockVendorUserAdminRow, []int64, error) {
	row, err := q.LockVendorUserAdmin(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, nil, auth.ErrUserNotFound
	}
	if err != nil {
		return row, nil, fmt.Errorf("locking vendor user: %w", err)
	}
	vaults, err := q.ListVendorUserVaultIDs(ctx, id)
	if err != nil {
		return row, nil, fmt.Errorf("loading vault assignment: %w", err)
	}
	return row, vaults, nil
}

func lockedSnapshot(r db.LockVendorUserAdminRow, vaultIDs []int64) vendorUserAudit {
	mode := VaultModeBranchAll
	if len(vaultIDs) > 0 {
		mode = VaultModeSelected
	}
	snap := vendorUserAudit{
		Username: r.Username, FullName: r.FullName, Email: r.Email, Role: r.Role,
		VendorBranchID: r.VendorBranchID, VaultMode: mode, VaultIDs: vaultIDs,
	}
	if r.VendorID != nil {
		snap.VendorID = *r.VendorID
	}
	return snap
}

func insertVaults(ctx context.Context, q VendorUserTxQueries, userID int64, res resolvedInput, actorID int64) error {
	for _, vaultID := range res.vaultIDs {
		if err := q.InsertVendorUserVault(ctx, db.InsertVendorUserVaultParams{
			UserID: userID, VendorBranchID: *res.branchID, VendorVaultID: vaultID, CreatedBy: actorID,
		}); err != nil {
			return mapVendorUserWriteError(err, "inserting vault assignment")
		}
	}
	return nil
}

func loadDetailTx(ctx context.Context, q VendorUserTxQueries, id int64) (VendorUserDetail, error) {
	row, err := q.GetVendorUserAdminByID(ctx, id)
	if err != nil {
		return VendorUserDetail{}, fmt.Errorf("reloading vendor user: %w", err)
	}
	return toVendorUserDetail(row)
}

// mapVendorUserWriteError turns DB constraint errors into field errors: unique
// -> 409, the vault trigger / user_vendor_vaults FKs -> vault_ids, the branch
// owner FK -> vendor_branch_id. Anything else is wrapped as an internal error.
func mapVendorUserWriteError(err error, op string) error {
	if field, ok := conflictFieldFromPgError(err); ok {
		return &ConflictError{Field: field, Message: "sudah digunakan"}
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && (pgErr.Code == pgCheckViolation || pgErr.Code == pgForeignKeyViolation) {
		switch {
		case pgErr.ConstraintName == vaultBranchTriggerName || strings.HasPrefix(pgErr.ConstraintName, userVendorVaultsPrefix):
			return &auth.ValidationError{Field: "vault_ids", Message: "Vault sudah tidak berada di cabang ini, muat ulang pilihan"}
		case pgErr.ConstraintName == usersBranchOwnerFK:
			return &ReferenceError{Field: "vendor_branch_id", Message: "bukan cabang milik vendor"}
		}
	}
	return fmt.Errorf("%s: %w", op, err)
}

// ---------------------------------------------------------------------------
// Row -> API shape
// ---------------------------------------------------------------------------

// listRowAsDetailRow copies a list row into the detail row shape (same columns minus role_id).
func listRowAsDetailRow(r db.ListVendorUsersAdminRow) db.GetVendorUserAdminByIDRow {
	return db.GetVendorUserAdminByIDRow{
		ID: r.ID, Username: r.Username, FullName: r.FullName, Email: r.Email, Role: r.Role,
		VendorID: r.VendorID, VendorName: r.VendorName, VendorBranchID: r.VendorBranchID,
		VendorBranchName: r.VendorBranchName, IsActive: r.IsActive, DeletedAt: r.DeletedAt,
		MustChangePassword: r.MustChangePassword, LastLoginAt: r.LastLoginAt,
		HasAssignment: r.HasAssignment, Vaults: r.Vaults, AssignmentInvalid: r.AssignmentInvalid,
	}
}

func toVendorUserDetail(r db.GetVendorUserAdminByIDRow) (VendorUserDetail, error) {
	vaults := []VendorUserVault{}
	if len(r.Vaults) > 0 {
		if err := json.Unmarshal(r.Vaults, &vaults); err != nil {
			return VendorUserDetail{}, fmt.Errorf("decoding vault assignment of user %d: %w", r.ID, err)
		}
	}
	d := VendorUserDetail{
		ID: r.ID, Username: r.Username, FullName: r.FullName, Email: r.Email, Role: r.Role,
		Vendor: ref(r.VendorID, r.VendorName), Branch: ref(r.VendorBranchID, r.VendorBranchName),
		IsActive: r.IsActive && !r.DeletedAt.Valid, MustChangePassword: r.MustChangePassword,
		VaultMode: VaultModeBranchAll, Vaults: vaults, AssignmentInvalid: r.AssignmentInvalid,
	}
	if r.HasAssignment {
		d.VaultMode = VaultModeSelected
	}
	d.ScopeSummary = scopeSummary(d)
	return d, nil
}

func ref(id *int64, name *string) *VendorUserRef {
	if id == nil {
		return nil
	}
	out := &VendorUserRef{ID: *id}
	if name != nil {
		out.Name = *name
	}
	return out
}

// scopeSummary is the one-line scope text shown in the list (R2.1).
func scopeSummary(d VendorUserDetail) string {
	switch {
	case d.VaultMode == VaultModeSelected && d.AssignmentInvalid:
		return "Vault tidak berlaku"
	case d.VaultMode == VaultModeSelected:
		return fmt.Sprintf("%d vault dipilih", len(d.Vaults))
	case d.Branch == nil:
		return "Semua vault vendor"
	}
	return "Semua vault cabang " + d.Branch.Name
}

// ---------------------------------------------------------------------------
// Temporary password (R3.3, R3.4)
// ---------------------------------------------------------------------------

// newTemporaryCredentials returns a fresh temporary password and its bcrypt hash.
func newTemporaryCredentials() (password, hash string, err error) {
	password, err = generateTemporaryPassword()
	if err != nil {
		return "", "", auth.ErrServiceUnavailable
	}
	if err := auth.ValidatePasswordStrength(password); err != nil {
		return "", "", fmt.Errorf("generated password fails local rules: %w", err)
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), BcryptCost)
	if err != nil {
		return "", "", auth.ErrServiceUnavailable
	}
	return password, string(h), nil
}

// generateTemporaryPassword builds 16 characters from crypto/rand with at least
// one upper, lower, digit and symbol, then shuffles them (Fisher-Yates).
func generateTemporaryPassword() (string, error) {
	classes := []string{tempPassUpperChars, tempPassLowerChars, tempPassDigitChars, tempPassSymbolChars}
	all := strings.Join(classes, "")
	out := make([]byte, 0, temporaryPasswordLength)
	for _, c := range classes {
		b, err := randomChar(c)
		if err != nil {
			return "", err
		}
		out = append(out, b)
	}
	for len(out) < temporaryPasswordLength {
		b, err := randomChar(all)
		if err != nil {
			return "", err
		}
		out = append(out, b)
	}
	for i := len(out) - 1; i > 0; i-- {
		j, err := randomIndex(i + 1)
		if err != nil {
			return "", err
		}
		out[i], out[j] = out[j], out[i]
	}
	return string(out), nil
}

func randomChar(alphabet string) (byte, error) {
	i, err := randomIndex(len(alphabet))
	if err != nil {
		return 0, err
	}
	return alphabet[i], nil
}

func randomIndex(n int) (int, error) {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0, err
	}
	return int(v.Int64()), nil
}
