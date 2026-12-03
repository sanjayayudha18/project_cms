//go:build integration

package auth

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cimb-niaga/cms/backend/internal/repository"
)

// TestUserAdminService_VendorBranch_Integration proves on a real DB that the
// general Admin Users service no longer creates or re-scopes vendor users
// (vendor-user-registration R9.3, R9.4: 422 on "role"), still edits their
// other fields, and that the composite FK users_vendor_branch_owner_fk
// rejects another vendor's branch underneath the service (vendor-party-scope
// Req 2.5). Everything runs in one transaction rolled back on cleanup.
func TestUserAdminService_VendorBranch_Integration(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set — skipping integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("connecting to database: %v", err)
	}
	t.Cleanup(pool.Close)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })

	tag := time.Now().Format("150405.000000000")
	seed := func(sql string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := tx.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", sql, err)
		}
		return id
	}
	vendorA := seed(`INSERT INTO vendors (code, name, is_active) VALUES ($1, $1, true) RETURNING id`, "TVPA_"+tag)
	vendorB := seed(`INSERT INTO vendors (code, name, is_active) VALUES ($1, $1, true) RETURNING id`, "TVPB_"+tag)
	branchA := seed(`INSERT INTO vendor_branches (vendor_id, branch_code, branch_name) VALUES ($1, $2, 'Medan') RETURNING id`, vendorA, "A1-"+tag)
	branchAOff := seed(`INSERT INTO vendor_branches (vendor_id, branch_code, branch_name, is_active) VALUES ($1, $2, 'Tutup', false) RETURNING id`, vendorA, "A2-"+tag)
	branchB := seed(`INSERT INTO vendor_branches (vendor_id, branch_code, branch_name) VALUES ($1, $2, 'Bandung') RETURNING id`, vendorB, "B1-"+tag)

	repo := repository.NewUserAdminRepository(tx)
	auditW := &fakeAuditWriter{}
	svc := NewUserAdminService(repo, repo, auditW)

	t.Run("service rejects vendor user create (R9.3)", func(t *testing.T) {
		_, err := svc.Create(ctx, 1, "APPACCESS", CreateUserRequest{
			Username: "ok." + tag, FullName: "Vendor ok", Email: "ok." + tag + "@example.com",
			Role: "VENDOR-ATM-USER", AuthSource: "local", TemporaryPassword: "Passw0rd1",
			VendorID: &vendorA, VendorBranchID: &branchA,
		}, "")
		assertFieldError(t, err, "role", false)
	})
	if len(auditW.entries) != 0 {
		t.Fatalf("rejected create wrote %d audit entries", len(auditW.entries))
	}

	// Vendor users now come from the User Vendor menu; seed one directly.
	userID := seed(`INSERT INTO users (role_id, username, full_name, email, is_karyawan, auth_source, password_hash, vendor_id, vendor_branch_id)
		VALUES ((SELECT id FROM roles WHERE role = 'VENDOR-ATM-USER'), $1, 'Vendor ok', $2, false, 'local', 'x', $3, $4) RETURNING id`,
		"ok."+tag, "ok."+tag+"@example.com", vendorA, branchA)
	got, err := svc.Get(ctx, userID)
	if err != nil || got == nil || got.VendorBranchID == nil || *got.VendorBranchID != branchA || got.Role != "VENDOR-ATM-USER" {
		t.Fatalf("Get seeded vendor user = %+v, %v", got, err)
	}

	for name, req := range map[string]UpdateUserRequest{
		"vendor change":  {FullName: "Vendor ok", Email: got.Email, Role: "VENDOR-ATM-USER", VendorID: &vendorB},
		"branch change":  {FullName: "Vendor ok", Email: got.Email, Role: "VENDOR-ATM-USER", VendorID: &vendorA, VendorBranchIDSet: true, VendorBranchID: &branchAOff},
		"branch cleared": {FullName: "Vendor ok", Email: got.Email, Role: "VENDOR-ATM-USER", VendorID: &vendorA, VendorBranchIDSet: true},
		"role change":    {FullName: "Vendor ok", Email: got.Email, Role: "VENDOR-VAULT-USER", VendorID: &vendorA},
	} {
		t.Run("service rejects "+name+" (R9.4)", func(t *testing.T) {
			_, err := svc.Update(ctx, 1, "ADMIN", userID, req, "")
			assertFieldError(t, err, "role", false)
		})
	}
	created := got

	t.Run("FK rejects other vendor's branch below the service", func(t *testing.T) {
		sp, err := tx.Begin(ctx) // savepoint: the FK error must not abort the outer tx
		if err != nil {
			t.Fatalf("savepoint: %v", err)
		}
		defer func() { _ = sp.Rollback(ctx) }()
		_, err = sp.Exec(ctx, `UPDATE users SET vendor_id = $1 WHERE id = $2`, vendorB, created.ID)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23503" || pgErr.ConstraintName != "users_vendor_branch_owner_fk" {
			t.Fatalf("err = %v, want FK users_vendor_branch_owner_fk violation", err)
		}
	})

	t.Run("update edits name, keeps vendor scope", func(t *testing.T) {
		updated, err := svc.Update(ctx, 1, "APPACCESS", created.ID, UpdateUserRequest{
			FullName: "Vendor renamed", Email: got.Email, Role: "VENDOR-ATM-USER", VendorID: &vendorA,
		}, "")
		if err != nil || updated.FullName != "Vendor renamed" || updated.VendorBranchID == nil || *updated.VendorBranchID != branchA {
			t.Fatalf("update = %+v, %v", updated, err)
		}
		if len(auditW.entries) != 1 || auditW.entries[0].Action != "user_updated" {
			t.Errorf("audit entries = %+v, want one user_updated", auditW.entries)
		}
	})

	t.Run("vendor-options lists active branches only", func(t *testing.T) {
		opts, err := svc.VendorOptions(ctx)
		if err != nil {
			t.Fatalf("VendorOptions: %v", err)
		}
		seen := map[int64]bool{}
		for _, b := range opts.Branches {
			seen[b.ID] = true
		}
		if !seen[branchA] || !seen[branchB] || seen[branchAOff] {
			t.Errorf("branches A=%v B=%v inactive=%v, want true/true/false", seen[branchA], seen[branchB], seen[branchAOff])
		}
		vendorSeen := false
		for _, v := range opts.Vendors {
			vendorSeen = vendorSeen || v.ID == vendorA
		}
		if !vendorSeen {
			t.Error("vendor A missing from options")
		}
	})
}
