//go:build integration

package repository

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Migration 049 (.kiro/specs/vendor-user-registration/, task 1.2): Property 1-3 — user_vault_scope(),
// user_vault_scope_is_vendor_wide(), trigger trg_user_vendor_vaults_branch_chk, unique + composite FK, and
// "moving a vault is never blocked" (Req 6.6). Needs 049 applied; skips without DATABASE_URL.
// Every write is inside integrationTx; each case runs in its own savepoint that is rolled back.

type scopeFixture struct {
	vendorID                 int64
	branchA, branchB         int64
	vaultA1, vaultA2, vaultB int64
	roleID                   int64
	tag                      string
}

func seedScopeFixture(t *testing.T, ctx context.Context, tx pgx.Tx) scopeFixture {
	t.Helper()
	f := scopeFixture{tag: fmt.Sprintf("%d", time.Now().UnixNano()%1_000_000_000)}
	one := func(what, sql string, args ...any) int64 {
		var id int64
		if err := tx.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("seed %s: %v", what, err)
		}
		return id
	}
	f.roleID = one("role", `SELECT id FROM roles ORDER BY id LIMIT 1`)
	f.vendorID = one("vendor", `INSERT INTO vendors (code, name, contact_email, is_active) VALUES ($1, $2, $3, true) RETURNING id`,
		"UVV_"+f.tag, "UVV "+f.tag, "uvv."+f.tag+"@example.com")
	branch := func(code string) int64 {
		return one("branch "+code, `INSERT INTO vendor_branches (vendor_id, branch_code, branch_name, is_active) VALUES ($1, $2, $2, true) RETURNING id`,
			f.vendorID, code+"_"+f.tag)
	}
	vault := func(branchID int64, code string) int64 {
		return one("vault "+code, `INSERT INTO vendor_vaults (vendor_branch_id, vault_code, vault_name, type, category, currency_code, is_active)
			VALUES ($1, $2, $2, 'main', 'ATM', 'IDR', true) RETURNING id`, branchID, code+"_"+f.tag)
	}
	f.branchA, f.branchB = branch("UVA"), branch("UVB")
	f.vaultA1, f.vaultA2, f.vaultB = vault(f.branchA, "UVA1"), vault(f.branchA, "UVA2"), vault(f.branchB, "UVB1")
	return f
}

// newUser inserts a vendor user (branch 0 = vendor-wide). Returns the id.
func (f scopeFixture) newUser(t *testing.T, ctx context.Context, tx pgx.Tx, name string, branch int64, active bool) int64 {
	t.Helper()
	var br any
	if branch != 0 {
		br = branch
	}
	var id int64
	uname := "uv_" + name + "_" + f.tag
	if err := tx.QueryRow(ctx, `INSERT INTO users (role_id, username, full_name, email, is_karyawan, auth_source, vendor_id, vendor_branch_id, is_active)
		VALUES ($1, $2, $2, $3, false, 'ldap', $4, $5, $6) RETURNING id`,
		f.roleID, uname, uname+"@example.com", f.vendorID, br, active).Scan(&id); err != nil {
		t.Fatalf("seed user %s: %v", name, err)
	}
	return id
}

func assign(ctx context.Context, tx pgx.Tx, userID, branchID, vaultID, by int64) error {
	_, err := tx.Exec(ctx, `INSERT INTO user_vendor_vaults (user_id, vendor_branch_id, vendor_vault_id, created_by) VALUES ($1,$2,$3,$4)`,
		userID, branchID, vaultID, by)
	return err
}

func scopeOf(t *testing.T, ctx context.Context, tx pgx.Tx, userID int64) []int64 {
	t.Helper()
	rows, err := tx.Query(ctx, `SELECT vendor_vault_id FROM user_vault_scope($1)`, userID)
	if err != nil {
		t.Fatalf("user_vault_scope: %v", err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		t.Fatalf("collect scope: %v", err)
	}
	slices.Sort(got)
	return got
}

func ids(v ...int64) []int64 {
	out := append([]int64{}, v...)
	slices.Sort(out)
	return out
}

// inSavepoint runs fn in a nested tx and always rolls it back.
func inSavepoint(t *testing.T, ctx context.Context, tx pgx.Tx, fn func(sp pgx.Tx)) {
	t.Helper()
	sp, err := tx.Begin(ctx)
	if err != nil {
		t.Fatalf("savepoint: %v", err)
	}
	defer func() { _ = sp.Rollback(ctx) }()
	fn(sp)
}

func wantPgCode(t *testing.T, err error, code string) {
	t.Helper()
	var pe *pgconn.PgError
	if !errors.As(err, &pe) || pe.Code != code {
		t.Fatalf("want SQLSTATE %s, got %v", code, err)
	}
}

func TestUserVaultScope_Table(t *testing.T) {
	tx := integrationTx(t)
	ctx := context.Background()
	f := seedScopeFixture(t, ctx, tx)
	admin := f.newUser(t, ctx, tx, "admin", 0, true) // created_by

	exec := func(sp pgx.Tx, sql string, args ...any) {
		t.Helper()
		if _, err := sp.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("exec %q: %v", sql, err)
		}
	}

	cases := []struct {
		name     string
		branch   int64 // 0 = vendor-wide
		inactive bool
		setup    func(sp pgx.Tx, uid int64)
		want     []int64
		wantWide bool
	}{
		{name: "no rows, no branch = whole vendor", want: ids(f.vaultA1, f.vaultA2, f.vaultB), wantWide: true},
		{name: "no rows, branch A = branch vaults", branch: f.branchA, want: ids(f.vaultA1, f.vaultA2)},
		{name: "partial vault rows", branch: f.branchA, want: ids(f.vaultA1),
			setup: func(sp pgx.Tx, uid int64) {
				if err := assign(ctx, sp, uid, f.branchA, f.vaultA1, admin); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "inactive vault dropped (no rows)", branch: f.branchA, want: ids(f.vaultA1),
			setup: func(sp pgx.Tx, uid int64) {
				exec(sp, `UPDATE vendor_vaults SET is_active=false WHERE id=$1`, f.vaultA2)
			}},
		{name: "inactive vault dropped (rows)", branch: f.branchA, want: ids(f.vaultA1),
			setup: func(sp pgx.Tx, uid int64) {
				for _, v := range []int64{f.vaultA1, f.vaultA2} {
					if err := assign(ctx, sp, uid, f.branchA, v, admin); err != nil {
						t.Fatal(err)
					}
				}
				exec(sp, `UPDATE vendor_vaults SET is_active=false WHERE id=$1`, f.vaultA2)
			}},
		{name: "inactive branch = empty", branch: f.branchA, want: ids(),
			setup: func(sp pgx.Tx, uid int64) {
				exec(sp, `UPDATE vendor_branches SET is_active=false WHERE id=$1`, f.branchA)
			}},
		{name: "inactive branch dropped for vendor-wide user", want: ids(f.vaultA1, f.vaultA2), wantWide: true,
			setup: func(sp pgx.Tx, uid int64) {
				exec(sp, `UPDATE vendor_branches SET is_active=false WHERE id=$1`, f.branchB)
			}},
		{name: "vault moved to other branch is dropped, move not blocked", branch: f.branchA, want: ids(f.vaultA1),
			setup: func(sp pgx.Tx, uid int64) {
				for _, v := range []int64{f.vaultA1, f.vaultA2} {
					if err := assign(ctx, sp, uid, f.branchA, v, admin); err != nil {
						t.Fatal(err)
					}
				}
				exec(sp, `UPDATE vendor_vaults SET vendor_branch_id=$1 WHERE id=$2`, f.branchB, f.vaultA2)
			}},
		{name: "all assigned rows invalid = empty, never widened", branch: f.branchA, want: ids(),
			setup: func(sp pgx.Tx, uid int64) {
				if err := assign(ctx, sp, uid, f.branchA, f.vaultA1, admin); err != nil {
					t.Fatal(err)
				}
				exec(sp, `UPDATE vendor_vaults SET is_active=false WHERE id=$1`, f.vaultA1)
			}},
		{name: "inactive user = empty", branch: f.branchA, inactive: true, want: ids()},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inSavepoint(t, ctx, tx, func(sp pgx.Tx) {
				uid := f.newUser(t, ctx, sp, "case", c.branch, !c.inactive)
				if c.setup != nil {
					c.setup(sp, uid)
				}
				if got := scopeOf(t, ctx, sp, uid); !reflect.DeepEqual(got, c.want) {
					t.Fatalf("user_vault_scope = %v, want %v", got, c.want)
				}
				var wide bool
				if err := sp.QueryRow(ctx, `SELECT user_vault_scope_is_vendor_wide($1)`, uid).Scan(&wide); err != nil {
					t.Fatal(err)
				}
				if wide != c.wantWide {
					t.Fatalf("is_vendor_wide = %v, want %v", wide, c.wantWide)
				}
			})
		})
	}

	t.Run("non-vendor and unknown user = empty", func(t *testing.T) {
		inSavepoint(t, ctx, tx, func(sp pgx.Tx) {
			var id int64
			if err := sp.QueryRow(ctx, `INSERT INTO users (role_id, username, full_name, email, is_karyawan, auth_source)
				VALUES ($1, $2, $2, $3, false, 'ldap') RETURNING id`, f.roleID, "uv_int_"+f.tag, "uv_int_"+f.tag+"@example.com").Scan(&id); err != nil {
				t.Fatal(err)
			}
			if got := scopeOf(t, ctx, sp, id); len(got) != 0 {
				t.Fatalf("internal user scope = %v, want empty", got)
			}
			if got := scopeOf(t, ctx, sp, -1); len(got) != 0 {
				t.Fatalf("unknown user scope = %v, want empty", got)
			}
		})
	})
}

func TestUserVendorVaults_Constraints(t *testing.T) {
	tx := integrationTx(t)
	ctx := context.Background()
	f := seedScopeFixture(t, ctx, tx)
	admin := f.newUser(t, ctx, tx, "admin", 0, true)
	userA := f.newUser(t, ctx, tx, "ua", f.branchA, true)

	t.Run("trigger rejects vault of another branch", func(t *testing.T) {
		inSavepoint(t, ctx, tx, func(sp pgx.Tx) {
			err := assign(ctx, sp, userA, f.branchA, f.vaultB, admin)
			wantPgCode(t, err, "23514")
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.ConstraintName != "trg_user_vendor_vaults_branch_chk" {
				t.Fatalf("constraint = %q", pe.ConstraintName)
			}
		})
	})

	t.Run("duplicate (user, vault) rejected", func(t *testing.T) {
		inSavepoint(t, ctx, tx, func(sp pgx.Tx) {
			if err := assign(ctx, sp, userA, f.branchA, f.vaultA1, admin); err != nil {
				t.Fatal(err)
			}
			wantPgCode(t, assign(ctx, sp, userA, f.branchA, f.vaultA1, admin), "23505")
		})
	})

	t.Run("FK rejects branch other than the user's branch", func(t *testing.T) {
		inSavepoint(t, ctx, tx, func(sp pgx.Tx) {
			// vault B is in branch B, so the trigger passes; the composite FK must reject (user is in A).
			wantPgCode(t, assign(ctx, sp, userA, f.branchB, f.vaultB, admin), "23503")
		})
	})

	t.Run("FK rejects rows for a user without a branch", func(t *testing.T) {
		inSavepoint(t, ctx, tx, func(sp pgx.Tx) {
			wide := f.newUser(t, ctx, sp, "wide", 0, true)
			wantPgCode(t, assign(ctx, sp, wide, f.branchA, f.vaultA1, admin), "23503")
		})
	})

	t.Run("user branch cannot change while rows remain", func(t *testing.T) {
		inSavepoint(t, ctx, tx, func(sp pgx.Tx) {
			if err := assign(ctx, sp, userA, f.branchA, f.vaultA1, admin); err != nil {
				t.Fatal(err)
			}
			_, err := sp.Exec(ctx, `UPDATE users SET vendor_branch_id=$1 WHERE id=$2`, f.branchB, userA)
			wantPgCode(t, err, "23503")
		})
	})

	t.Run("moving an assigned vault to another branch still succeeds", func(t *testing.T) {
		inSavepoint(t, ctx, tx, func(sp pgx.Tx) {
			if err := assign(ctx, sp, userA, f.branchA, f.vaultA1, admin); err != nil {
				t.Fatal(err)
			}
			if _, err := sp.Exec(ctx, `UPDATE vendor_vaults SET vendor_branch_id=$1 WHERE id=$2`, f.branchB, f.vaultA1); err != nil {
				t.Fatalf("vault move blocked: %v", err)
			}
		})
	})
}
