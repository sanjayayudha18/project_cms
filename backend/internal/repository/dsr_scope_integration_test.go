//go:build integration

package repository

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/cimb-niaga/cms/backend/internal/db"
)

// vendor-user-registration task 6.2 (Property 6, Req 8.1-8.3, 12.5): the dsr.sql scope filter.
// Reuses seedScopeFixture/newUser/assign/inSavepoint from vendor_user_scope_integration_test.go.
// Needs migration 049 applied; skips without DATABASE_URL. All writes roll back with integrationTx.

func seedUpload(t *testing.T, ctx context.Context, tx pgx.Tx, vendorName string, vaultID *int64, day int) int64 {
	t.Helper()
	var id int64
	if err := tx.QueryRow(ctx, `INSERT INTO dsr_uploads (filename, checksum, vendor, report_date, vendor_vault_id)
		VALUES ($1, md5(random()::text || clock_timestamp()::text), $2, make_date(2031, 1, $3), $4) RETURNING id`,
		"scope_test.xlsx", vendorName, day, vaultID).Scan(&id); err != nil {
		t.Fatalf("seed upload: %v", err)
	}
	return id
}

func listIDs(t *testing.T, ctx context.Context, q *db.Queries, vendor string, userID int64) []int64 {
	t.Helper()
	rows, err := q.ListDsrUploadsByVendor(ctx, db.ListDsrUploadsByVendorParams{Vendor: vendor, UserID: userID, Page: 1, PageSize: 100})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	n, err := q.CountDsrUploadsByVendor(ctx, db.CountDsrUploadsByVendorParams{Vendor: vendor, UserID: userID})
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	out := make([]int64, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.ID)
	}
	if int64(len(out)) != n {
		t.Fatalf("count %d != listed %d", n, len(out))
	}
	slices.Sort(out)
	return out
}

func canGet(t *testing.T, ctx context.Context, q *db.Queries, vendor string, userID, uploadID int64) bool {
	t.Helper()
	_, err := q.GetDsrUploadByIDForVendor(ctx, db.GetDsrUploadByIDForVendorParams{ID: uploadID, Vendor: vendor, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return false
	}
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	return true
}

func TestDsrUploadScope(t *testing.T) {
	tx := integrationTx(t)
	ctx := context.Background()
	f := seedScopeFixture(t, ctx, tx)
	q := db.New(tx)
	vendor := "UVV " + f.tag // dsr_uploads.vendor = vendor name
	admin := f.newUser(t, ctx, tx, "admin", 0, true)

	upA1 := seedUpload(t, ctx, tx, vendor, &f.vaultA1, 1)
	upA2 := seedUpload(t, ctx, tx, vendor, &f.vaultA2, 2)
	upB := seedUpload(t, ctx, tx, vendor, &f.vaultB, 3)
	upLegacy := seedUpload(t, ctx, tx, vendor, nil, 4)
	other := seedUpload(t, ctx, tx, "OTHER "+f.tag, &f.vaultA1, 5) // other vendor, same vault id: never visible

	// Two users of one vendor, same branch, different scope.
	u1 := f.newUser(t, ctx, tx, "u1", f.branchA, true)
	u2 := f.newUser(t, ctx, tx, "u2", f.branchA, true)
	wide := f.newUser(t, ctx, tx, "wide", 0, true)
	if err := assign(ctx, tx, u1, f.branchA, f.vaultA1, admin); err != nil {
		t.Fatal(err)
	}
	if err := assign(ctx, tx, u2, f.branchA, f.vaultA2, admin); err != nil {
		t.Fatal(err)
	}

	t.Run("users with different scope see only their vault", func(t *testing.T) {
		if got := listIDs(t, ctx, q, vendor, u1); !reflect.DeepEqual(got, ids(upA1)) {
			t.Fatalf("u1 list = %v, want [%d]", got, upA1)
		}
		if got := listIDs(t, ctx, q, vendor, u2); !reflect.DeepEqual(got, ids(upA2)) {
			t.Fatalf("u2 list = %v, want [%d]", got, upA2)
		}
	})

	t.Run("legacy NULL vault upload only for vendor-wide user", func(t *testing.T) {
		if got := listIDs(t, ctx, q, vendor, wide); !reflect.DeepEqual(got, ids(upA1, upA2, upB, upLegacy)) {
			t.Fatalf("wide list = %v", got)
		}
		for _, u := range []int64{u1, u2} {
			if canGet(t, ctx, q, vendor, u, upLegacy) {
				t.Fatalf("branch-scoped user %d must not see legacy upload", u)
			}
		}
		if !canGet(t, ctx, q, vendor, wide, upLegacy) {
			t.Fatal("vendor-wide user must see legacy upload")
		}
	})

	t.Run("detail outside scope is not found", func(t *testing.T) {
		if !canGet(t, ctx, q, vendor, u1, upA1) {
			t.Fatal("u1 must see own vault upload")
		}
		for _, id := range []int64{upA2, upB} {
			if canGet(t, ctx, q, vendor, u1, id) {
				t.Fatalf("u1 must not see upload %d", id)
			}
		}
		if canGet(t, ctx, q, vendor, wide, other) {
			t.Fatal("another vendor's upload must never be visible")
		}
		if canGet(t, ctx, q, vendor, u1, other) {
			t.Fatal("another vendor's upload must never be visible")
		}
	})

	t.Run("assignment change applies immediately", func(t *testing.T) {
		inSavepoint(t, ctx, tx, func(sp pgx.Tx) {
			sq := db.New(sp)
			if _, err := sp.Exec(ctx, `DELETE FROM user_vendor_vaults WHERE user_id=$1`, u1); err != nil {
				t.Fatal(err)
			}
			// no rows left + branch A = whole branch A
			if got := listIDs(t, ctx, sq, vendor, u1); !reflect.DeepEqual(got, ids(upA1, upA2)) {
				t.Fatalf("after clearing rows list = %v", got)
			}
			if err := assign(ctx, sp, u1, f.branchA, f.vaultA2, admin); err != nil {
				t.Fatal(err)
			}
			if got := listIDs(t, ctx, sq, vendor, u1); !reflect.DeepEqual(got, ids(upA2)) {
				t.Fatalf("after reassign list = %v", got)
			}
			if canGet(t, ctx, sq, vendor, u1, upA1) || !canGet(t, ctx, sq, vendor, u1, upA2) {
				t.Fatal("detail must follow the new assignment")
			}
		})
	})

	t.Run("inactive user sees nothing", func(t *testing.T) {
		inSavepoint(t, ctx, tx, func(sp pgx.Tx) {
			if _, err := sp.Exec(ctx, `UPDATE users SET is_active=false WHERE id=$1`, wide); err != nil {
				t.Fatal(err)
			}
			if got := listIDs(t, ctx, db.New(sp), vendor, wide); len(got) != 0 {
				t.Fatalf("inactive user list = %v", got)
			}
		})
	})
}
