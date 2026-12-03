package auth

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"

	"github.com/cimb-niaga/cms/backend/internal/audit"
	"github.com/cimb-niaga/cms/backend/internal/db"
	"github.com/cimb-niaga/cms/pkg/auth"
)

// Spec vendor-user-registration task 3.2 (Property 4, 8). Fake pool/tx/queries:
// no DB needed.

type vuTx struct {
	pgx.Tx
	committed, rolledBack bool
}

func (t *vuTx) Commit(context.Context) error   { t.committed = true; return nil }
func (t *vuTx) Rollback(context.Context) error { t.rolledBack = true; return nil }

type vuPool struct {
	txs []*vuTx
}

func (p *vuPool) Begin(context.Context) (pgx.Tx, error) {
	tx := &vuTx{}
	p.txs = append(p.txs, tx)
	return tx, nil
}

type vuAudit struct {
	entries []audit.Entry
	err     error
}

func (a *vuAudit) WriteTx(_ context.Context, _ db.DBTX, e audit.Entry) error {
	if a.err != nil {
		return a.err
	}
	a.entries = append(a.entries, e)
	return nil
}

// vuQ is the fake VendorUserTxQueries. writes lists every mutating call in order.
type vuQ struct {
	roles        map[string]int64
	vendors      map[int64]bool
	branches     map[[2]int64]bool // {branch, vendor}
	activeVaults map[int64][]int64 // branch -> vault ids
	usernames    map[string]int64
	emails       map[string]int64

	locked       *db.LockVendorUserAdminRow // nil = pgx.ErrNoRows
	lockedVaults []int64

	vaultInsertErr error
	writes         []string
	insertedHash   string
	setHash        string
	insertedVaults []int64
}

func newVuQ() *vuQ {
	vendor, branch := int64(1), int64(10)
	return &vuQ{
		roles:        map[string]int64{"VENDOR-USER": 5, "VENDOR-ATM-USER": 6, "ATM-SPV": 7, "ADMIN": 1},
		vendors:      map[int64]bool{vendor: true},
		branches:     map[[2]int64]bool{{branch, vendor}: true, {11, vendor}: true},
		activeVaults: map[int64][]int64{branch: {100, 101, 102}, 11: {200}},
		usernames:    map[string]int64{"taken": 99},
		emails:       map[string]int64{"taken@v.co": 99},
	}
}

func (q *vuQ) GetRoleByName(_ context.Context, role string) (db.GetRoleByNameRow, error) {
	id, ok := q.roles[role]
	if !ok {
		return db.GetRoleByNameRow{}, pgx.ErrNoRows
	}
	return db.GetRoleByNameRow{ID: id, Role: role}, nil
}
func (q *vuQ) VendorExistsAdmin(_ context.Context, id int64) (bool, error) { return q.vendors[id], nil }
func (q *vuQ) VendorBranchBelongsToVendor(_ context.Context, a db.VendorBranchBelongsToVendorParams) (bool, error) {
	return q.branches[[2]int64{a.BranchID, a.VendorID}], nil
}
func (q *vuQ) ListActiveVaultsOfBranch(_ context.Context, a db.ListActiveVaultsOfBranchParams) ([]int64, error) {
	return q.activeVaults[a.BranchID], nil
}
func (q *vuQ) FindUserAdminByUsername(_ context.Context, u string) (int64, error) {
	if id, ok := q.usernames[u]; ok {
		return id, nil
	}
	return 0, pgx.ErrNoRows
}
func (q *vuQ) FindUserAdminByEmail(_ context.Context, e string) (int64, error) {
	if id, ok := q.emails[e]; ok {
		return id, nil
	}
	return 0, pgx.ErrNoRows
}
func (q *vuQ) FindUserAdminByEmailExcludingID(_ context.Context, a db.FindUserAdminByEmailExcludingIDParams) (int64, error) {
	if id, ok := q.emails[a.Email]; ok && id != a.ID {
		return id, nil
	}
	return 0, pgx.ErrNoRows
}
func (q *vuQ) InsertVendorUserAdmin(_ context.Context, a db.InsertVendorUserAdminParams) (int64, error) {
	q.writes = append(q.writes, "insert_user")
	if a.PasswordHash != nil {
		q.insertedHash = *a.PasswordHash
	}
	return 42, nil
}
func (q *vuQ) LockVendorUserAdmin(context.Context, int64) (db.LockVendorUserAdminRow, error) {
	if q.locked == nil {
		return db.LockVendorUserAdminRow{}, pgx.ErrNoRows
	}
	return *q.locked, nil
}
func (q *vuQ) ListVendorUserVaultIDs(context.Context, int64) ([]int64, error) {
	return q.lockedVaults, nil
}
func (q *vuQ) UpdateVendorUserAdmin(context.Context, db.UpdateVendorUserAdminParams) error {
	q.writes = append(q.writes, "update_user")
	return nil
}
func (q *vuQ) DeleteVendorUserVaults(context.Context, int64) error {
	q.writes = append(q.writes, "delete_vaults")
	return nil
}
func (q *vuQ) InsertVendorUserVault(_ context.Context, a db.InsertVendorUserVaultParams) error {
	if q.vaultInsertErr != nil {
		return q.vaultInsertErr
	}
	q.writes = append(q.writes, "insert_vault")
	q.insertedVaults = append(q.insertedVaults, a.VendorVaultID)
	return nil
}
func (q *vuQ) SetVendorUserActive(_ context.Context, a db.SetVendorUserActiveParams) error {
	if a.Active {
		q.writes = append(q.writes, "enable")
	} else {
		q.writes = append(q.writes, "disable")
	}
	return nil
}
func (q *vuQ) SetVendorUserPassword(_ context.Context, a db.SetVendorUserPasswordParams) error {
	q.writes = append(q.writes, "set_password")
	if a.PasswordHash != nil {
		q.setHash = *a.PasswordHash
	}
	return nil
}
func (q *vuQ) GetVendorUserAdminByID(_ context.Context, id int64) (db.GetVendorUserAdminByIDRow, error) {
	return db.GetVendorUserAdminByIDRow{ID: id, Username: "new", FullName: "N", Email: "n@v.co", Role: "VENDOR-USER", IsActive: true}, nil
}

// ---- helpers ----

func vuSvc(q *vuQ) (*VendorUserAdminService, *vuPool, *vuAudit) {
	pool, aud := &vuPool{}, &vuAudit{}
	return &VendorUserAdminService{
		pool: pool, audit: aud,
		queries: func(db.DBTX) VendorUserTxQueries { return q },
	}, pool, aud
}

var vuActor = Actor{ID: 1, Role: "ADMIN", IP: "10.0.0.1"}

func i64(v int64) *int64 { return &v }

func validInput() VendorUserInput {
	return VendorUserInput{
		Username: "budi", FullName: "Budi", Email: "budi@v.co", Role: "VENDOR-USER",
		VendorID: 1, VendorBranchID: i64(10), VaultMode: VaultModeSelected, VaultIDs: []int64{100, 101},
	}
}

func lockedUser() *db.LockVendorUserAdminRow {
	return &db.LockVendorUserAdminRow{
		ID: 42, Username: "budi", FullName: "Budi", Email: "budi@v.co", RoleID: 5, Role: "VENDOR-USER",
		VendorID: i64(1), VendorBranchID: i64(10), IsActive: true,
	}
}

// errField returns the field of a Validation/Reference/Conflict error, or "".
func errField(err error) (kind, field string) {
	var ve *auth.ValidationError
	var re *ReferenceError
	var ce *ConflictError
	switch {
	case errors.As(err, &ve):
		return "validation", ve.Field
	case errors.As(err, &re):
		return "reference", re.Field
	case errors.As(err, &ce):
		return "conflict", ce.Field
	}
	return "", ""
}

func assertNoWrite(t *testing.T, q *vuQ, pool *vuPool, aud *vuAudit) {
	t.Helper()
	if len(q.writes) != 0 {
		t.Errorf("writes = %v, want none", q.writes)
	}
	if len(aud.entries) != 0 {
		t.Errorf("audit entries = %d, want 0", len(aud.entries))
	}
	for _, tx := range pool.txs {
		if tx.committed {
			t.Error("tx committed on a rejected change")
		}
	}
}

// ---- RBAC (R1.3) ----

func TestVendorUserAdmin_RejectsNonAdminActor(t *testing.T) {
	for _, role := range []string{"ATM-SPV", "VENDOR-USER", "ADMIN_PARAM", ""} {
		t.Run(role, func(t *testing.T) {
			q := newVuQ()
			q.locked = lockedUser()
			svc, pool, aud := vuSvc(q)
			a := Actor{ID: 2, Role: role}
			ctx := context.Background()

			_, _, e1 := svc.Create(ctx, a, validInput())
			_, e2 := svc.Update(ctx, a, 42, validInput())
			e3 := svc.SetActive(ctx, a, 42, false)
			_, e4 := svc.ResetPassword(ctx, a, 42)
			_, e5 := svc.List(ctx, role, VendorUserFilter{})
			_, e6 := svc.Get(ctx, role, 42)
			_, e7 := svc.Options(ctx, role, nil)
			for i, err := range []error{e1, e2, e3, e4, e5, e6, e7} {
				if !errors.Is(err, ErrActorNotAllowed) {
					t.Errorf("method %d: err = %v, want ErrActorNotAllowed", i, err)
				}
			}
			if len(pool.txs) != 0 {
				t.Error("no tx may be opened for a denied actor")
			}
			assertNoWrite(t, q, pool, aud)
		})
	}
}

// ---- Create rejections (R3.5-3.7), Property 4 ----

func TestVendorUserAdmin_CreateRejections(t *testing.T) {
	tests := []struct {
		name      string
		mut       func(*VendorUserInput)
		wantKind  string
		wantField string
	}{
		{"empty username", func(i *VendorUserInput) { i.Username = " " }, "validation", "username"},
		{"bad email", func(i *VendorUserInput) { i.Email = "nope" }, "validation", "email"},
		{"empty name", func(i *VendorUserInput) { i.FullName = "" }, "validation", "full_name"},
		{"internal role", func(i *VendorUserInput) { i.Role = "ATM-SPV" }, "reference", "role"},
		{"privileged role", func(i *VendorUserInput) { i.Role = "ADMIN" }, "reference", "role"},
		{"unknown vendor role", func(i *VendorUserInput) { i.Role = "VENDOR-NOPE" }, "reference", "role"},
		{"no vendor", func(i *VendorUserInput) { i.VendorID = 0 }, "validation", "vendor_id"},
		{"inactive vendor", func(i *VendorUserInput) { i.VendorID = 77 }, "reference", "vendor_id"},
		{"branch of other vendor", func(i *VendorUserInput) { i.VendorBranchID = i64(999) }, "reference", "vendor_branch_id"},
		{"duplicate username", func(i *VendorUserInput) { i.Username = "taken" }, "conflict", "username"},
		{"duplicate email", func(i *VendorUserInput) { i.Email = "taken@v.co" }, "conflict", "email"},
		{"bad vault mode", func(i *VendorUserInput) { i.VaultMode = "all" }, "validation", "vault_mode"},
		{"selected without branch", func(i *VendorUserInput) { i.VendorBranchID = nil }, "validation", "vendor_branch_id"},
		{"selected without vaults", func(i *VendorUserInput) { i.VaultIDs = nil }, "validation", "vault_ids"},
		{"vault of another branch", func(i *VendorUserInput) { i.VaultIDs = []int64{100, 200} }, "reference", "vault_ids"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := newVuQ()
			svc, pool, aud := vuSvc(q)
			in := validInput()
			tt.mut(&in)

			_, pw, err := svc.Create(context.Background(), vuActor, in)
			kind, field := errField(err)
			if kind != tt.wantKind || field != tt.wantField {
				t.Fatalf("err = %v (%s/%s), want %s/%s", err, kind, field, tt.wantKind, tt.wantField)
			}
			if pw != "" {
				t.Error("password returned on failure")
			}
			assertNoWrite(t, q, pool, aud)
		})
	}
}

// ---- Create success + audit payload (R3.3, R3.4, R11.3) ----

func TestVendorUserAdmin_CreateSuccessAuditHasNoSecrets(t *testing.T) {
	q := newVuQ()
	svc, pool, aud := vuSvc(q)
	in := validInput()
	in.VaultIDs = []int64{101, 100, 101} // duplicate dropped

	detail, pw, err := svc.Create(context.Background(), vuActor, in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if detail.ID != 42 {
		t.Errorf("detail.ID = %d, want 42", detail.ID)
	}
	if !slices.Equal(q.insertedVaults, []int64{100, 101}) {
		t.Errorf("inserted vaults = %v, want [100 101]", q.insertedVaults)
	}
	if !pool.txs[0].committed {
		t.Error("tx not committed")
	}
	if len(aud.entries) != 1 || aud.entries[0].Action != "vendor_user_created" || aud.entries[0].ActorID != vuActor.ID {
		t.Fatalf("audit = %+v", aud.entries)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(q.insertedHash), []byte(pw)); err != nil {
		t.Error("stored hash does not match returned password")
	}
	raw, _ := json.Marshal(aud.entries[0])
	for _, secret := range []string{pw, q.insertedHash, "password"} {
		if strings.Contains(strings.ToLower(string(raw)), strings.ToLower(secret)) {
			t.Errorf("audit payload leaks %q: %s", secret, raw)
		}
	}
}

func TestVendorUserAdmin_CreateBranchAllWritesNoVaults(t *testing.T) {
	q := newVuQ()
	svc, _, _ := vuSvc(q)
	in := validInput()
	in.VaultMode, in.VaultIDs = VaultModeBranchAll, []int64{100} // ids ignored in branch_all

	if _, _, err := svc.Create(context.Background(), vuActor, in); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if slices.Contains(q.writes, "insert_vault") {
		t.Errorf("branch_all must not write vaults, writes = %v", q.writes)
	}
}

// ---- Audit failure = rollback (R3.8), Property 8 ----

func TestVendorUserAdmin_AuditFailureRollsBack(t *testing.T) {
	auditErr := errors.New("audit down")
	ctx := context.Background()
	ops := map[string]func(*VendorUserAdminService) error{
		"create":  func(s *VendorUserAdminService) error { _, _, e := s.Create(ctx, vuActor, validInput()); return e },
		"update":  func(s *VendorUserAdminService) error { _, e := s.Update(ctx, vuActor, 42, validInput()); return e },
		"disable": func(s *VendorUserAdminService) error { return s.SetActive(ctx, vuActor, 42, false) },
		"reset":   func(s *VendorUserAdminService) error { _, e := s.ResetPassword(ctx, vuActor, 42); return e },
	}
	for name, op := range ops {
		t.Run(name, func(t *testing.T) {
			q := newVuQ()
			q.locked = lockedUser()
			svc, pool, aud := vuSvc(q)
			aud.err = auditErr

			err := op(svc)
			if !errors.Is(err, auditErr) {
				t.Fatalf("err = %v, want wrapped audit error", err)
			}
			tx := pool.txs[0]
			if tx.committed || !tx.rolledBack {
				t.Errorf("committed=%v rolledBack=%v, want rollback only", tx.committed, tx.rolledBack)
			}
		})
	}
}

// ---- Update (R4.2-R4.4) ----

func TestVendorUserAdmin_UpdateRejections(t *testing.T) {
	tests := []struct {
		name      string
		mut       func(*VendorUserInput)
		wantKind  string
		wantField string
	}{
		{"username change", func(i *VendorUserInput) { i.Username = "other" }, "validation", "username"},
		{"vendor change", func(i *VendorUserInput) { i.VendorID = 2 }, "validation", "vendor_id"},
		{"internal role", func(i *VendorUserInput) { i.Role = "ATM-SPV" }, "reference", "role"},
		{"duplicate email", func(i *VendorUserInput) { i.Email = "taken@v.co" }, "conflict", "email"},
		{"branch of other vendor", func(i *VendorUserInput) { i.VendorBranchID = i64(999) }, "reference", "vendor_branch_id"},
		{"vault not in new branch", func(i *VendorUserInput) { i.VendorBranchID = i64(11); i.VaultIDs = []int64{100} }, "reference", "vault_ids"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := newVuQ()
			q.locked = lockedUser()
			svc, pool, aud := vuSvc(q)
			in := validInput()
			tt.mut(&in)

			_, err := svc.Update(context.Background(), vuActor, 42, in)
			kind, field := errField(err)
			if kind != tt.wantKind || field != tt.wantField {
				t.Fatalf("err = %v (%s/%s), want %s/%s", err, kind, field, tt.wantKind, tt.wantField)
			}
			assertNoWrite(t, q, pool, aud)
		})
	}
}

func TestVendorUserAdmin_UpdateBranchChangeReplacesAssignment(t *testing.T) {
	q := newVuQ()
	q.locked = lockedUser()
	q.lockedVaults = []int64{100, 101} // old assignment on branch 10
	svc, pool, aud := vuSvc(q)
	in := validInput()
	in.VendorBranchID, in.VaultMode, in.VaultIDs = i64(11), VaultModeSelected, []int64{200}

	if _, err := svc.Update(context.Background(), vuActor, 42, in); err != nil {
		t.Fatalf("Update: %v", err)
	}
	want := []string{"delete_vaults", "update_user", "insert_vault"}
	if !slices.Equal(q.writes, want) {
		t.Errorf("writes = %v, want %v (old rows deleted before the branch changes)", q.writes, want)
	}
	if !slices.Equal(q.insertedVaults, []int64{200}) {
		t.Errorf("inserted = %v, want [200]", q.insertedVaults)
	}
	if !pool.txs[0].committed || len(aud.entries) != 1 || aud.entries[0].Action != "vendor_user_updated" {
		t.Errorf("committed=%v audit=%+v", pool.txs[0].committed, aud.entries)
	}
}

func TestVendorUserAdmin_UpdateToBranchAllClearsAssignment(t *testing.T) {
	q := newVuQ()
	q.locked = lockedUser()
	q.lockedVaults = []int64{100}
	svc, _, _ := vuSvc(q)
	in := validInput()
	in.VaultMode, in.VaultIDs = VaultModeBranchAll, nil

	if _, err := svc.Update(context.Background(), vuActor, 42, in); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if !slices.Equal(q.writes, []string{"delete_vaults", "update_user"}) {
		t.Errorf("writes = %v", q.writes)
	}
}

// ---- SetActive keeps the assignment (R5.3) ----

func TestVendorUserAdmin_SetActiveKeepsAssignment(t *testing.T) {
	for _, active := range []bool{false, true} {
		q := newVuQ()
		q.locked = lockedUser()
		q.lockedVaults = []int64{100}
		svc, pool, aud := vuSvc(q)

		if err := svc.SetActive(context.Background(), vuActor, 42, active); err != nil {
			t.Fatalf("SetActive(%v): %v", active, err)
		}
		want := "disable"
		action := "vendor_user_disabled"
		if active {
			want, action = "enable", "vendor_user_enabled"
		}
		if !slices.Equal(q.writes, []string{want}) {
			t.Errorf("active=%v writes = %v, want only %q (assignment untouched)", active, q.writes, want)
		}
		if !pool.txs[0].committed || aud.entries[0].Action != action {
			t.Errorf("active=%v committed=%v audit=%+v", active, pool.txs[0].committed, aud.entries)
		}
	}
}

// ---- Non-vendor / unknown target (R11.2) ----

func TestVendorUserAdmin_NonVendorTargetIsNotFound(t *testing.T) {
	ctx := context.Background()
	q := newVuQ() // locked == nil -> ErrNoRows
	svc, pool, aud := vuSvc(q)

	_, e1 := svc.Update(ctx, vuActor, 7, validInput())
	e2 := svc.SetActive(ctx, vuActor, 7, false)
	_, e3 := svc.ResetPassword(ctx, vuActor, 7)
	for i, err := range []error{e1, e2, e3} {
		if !errors.Is(err, auth.ErrUserNotFound) {
			t.Errorf("method %d: err = %v, want ErrUserNotFound", i, err)
		}
	}
	assertNoWrite(t, q, pool, aud)
}

// ---- Temporary password (R3.3, R3.4, R5.1) ----

func TestVendorUserAdmin_GeneratedPasswordMeetsRulesAndDiffers(t *testing.T) {
	seen := map[string]bool{}
	for range 20 {
		pw, err := generateTemporaryPassword()
		if err != nil {
			t.Fatal(err)
		}
		if len(pw) != temporaryPasswordLength {
			t.Fatalf("len = %d, want %d", len(pw), temporaryPasswordLength)
		}
		if err := auth.ValidatePasswordStrength(pw); err != nil {
			t.Fatalf("%q fails local password rules: %v", pw, err)
		}
		if strings.ContainsAny(pw, "0O1lI") {
			t.Fatalf("%q has look-alike characters", pw)
		}
		if seen[pw] {
			t.Fatalf("duplicate password %q", pw)
		}
		seen[pw] = true
	}
}

func TestVendorUserAdmin_ResetPasswordTwiceDiffersAndAuditClean(t *testing.T) {
	q := newVuQ()
	q.locked = lockedUser()
	svc, pool, aud := vuSvc(q)
	ctx := context.Background()

	p1, err := svc.ResetPassword(ctx, vuActor, 42)
	if err != nil {
		t.Fatal(err)
	}
	h1 := q.setHash
	p2, err := svc.ResetPassword(ctx, vuActor, 42)
	if err != nil {
		t.Fatal(err)
	}
	if p1 == p2 {
		t.Error("two resets returned the same password")
	}
	if bcrypt.CompareHashAndPassword([]byte(h1), []byte(p1)) != nil {
		t.Error("hash does not match first password")
	}
	if !pool.txs[0].committed || len(aud.entries) != 2 || aud.entries[0].Action != "vendor_user_password_reset" {
		t.Fatalf("audit = %+v", aud.entries)
	}
	for i, e := range aud.entries {
		raw, _ := json.Marshal(e)
		for _, secret := range []string{p1, p2, h1, q.setHash} {
			if strings.Contains(string(raw), secret) {
				t.Errorf("entry %d leaks a secret: %s", i, raw)
			}
		}
	}
}

// ---- DB constraint mapping (R3.7 backstop) ----

func TestVendorUserAdmin_VaultTriggerErrorMapsToVaultIDs(t *testing.T) {
	q := newVuQ()
	q.vaultInsertErr = &pgconn.PgError{Code: pgCheckViolation, ConstraintName: vaultBranchTriggerName}
	svc, pool, aud := vuSvc(q)

	_, _, err := svc.Create(context.Background(), vuActor, validInput())
	if kind, field := errField(err); kind != "validation" || field != "vault_ids" {
		t.Fatalf("err = %v, want validation/vault_ids", err)
	}
	if pool.txs[0].committed || len(aud.entries) != 0 {
		t.Error("failed vault write must roll back with no audit row")
	}

	if svc := NewVendorUserAdminService(&vuReader{}, pool, aud); svc == nil || svc.queries == nil {
		t.Error("NewVendorUserAdminService must initialize fields")
	}
	if err := mapVendorUserWriteError(&pgconn.PgError{Code: pgUniqueViolation, ConstraintName: "users_username_key"}, "op"); err == nil {
		t.Error("expected ConflictError for unique violation")
	}
	if err := mapVendorUserWriteError(&pgconn.PgError{Code: pgForeignKeyViolation, ConstraintName: usersBranchOwnerFK}, "op"); err == nil {
		t.Error("expected ReferenceError for branch owner FK")
	}
	if err := mapVendorUserWriteError(errors.New("other"), "op"); err == nil {
		t.Error("expected wrapped error")
	}
}

