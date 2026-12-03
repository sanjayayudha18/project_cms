//go:build integration

package repository

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Migration 048 (seed dsr_location_vault_maps, data only) — dsr-universal-template task 6.2,
// Req 8.6, 9.1-9.5. The real SQL of the file runs inside the integrationTx transaction (its own
// BEGIN/COMMIT are stripped), so nothing is persisted whether or not 048 is already applied.

// seed048SQL returns the statements between the migration's BEGIN; and COMMIT;. It fails hard when
// either marker is missing, so a COMMIT can never reach the test database.
func seed048SQL(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../migrations/048_dsr_location_seed.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	_, body, okBegin := strings.Cut(string(raw), "\nBEGIN;")
	end := strings.LastIndex(body, "\nCOMMIT;")
	if !okBegin || end < 0 {
		t.Fatal("BEGIN;/COMMIT; not found in 048")
	}
	body = body[:end]
	if strings.Contains(body, "\nCOMMIT;") {
		t.Fatal("048 has more than one COMMIT;")
	}
	return body
}

// allMaps048 snapshots every mapping row as text, keyed by id.
func allMaps048(t *testing.T, tx pgx.Tx) map[int64]string {
	t.Helper()
	rows, err := tx.Query(context.Background(), `SELECT m.id, m::text FROM dsr_location_vault_maps m`)
	if err != nil {
		t.Fatalf("snapshot maps: %v", err)
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var row string
		if err := rows.Scan(&id, &row); err != nil {
			t.Fatalf("scan map: %v", err)
		}
		out[id] = row
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("snapshot maps: %v", err)
	}
	return out
}

func TestMigration048Seed(t *testing.T) {
	tx := integrationTx(t)
	ctx := context.Background()
	seed := seed048SQL(t)
	tag := fmt.Sprintf("%d", time.Now().UnixNano()%1e12)

	insertID := func(sql string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := tx.QueryRow(ctx, sql+" RETURNING id", args...).Scan(&id); err != nil {
			t.Fatalf("insert fixture: %v\n%s", err, sql)
		}
		return id
	}
	vendor := func(key string) int64 {
		return insertID(`INSERT INTO vendors (code, name) VALUES ($1, $1)`, "S48"+key+tag)
	}
	branch := func(vendorID int64, key string, active bool) int64 {
		return insertID(`INSERT INTO vendor_branches (vendor_id, branch_code, branch_name, is_active)
			VALUES ($1, $2, $2, $3)`, vendorID, fmt.Sprintf("S48%s-%d-%s", key, vendorID, tag), active)
	}
	seq := 0
	vault := func(branchID int64, name string, active bool) int64 {
		seq++
		return insertID(`INSERT INTO vendor_vaults (vendor_branch_id, vault_code, vault_name, type, category, currency_code, is_active)
			VALUES ($1, $2, $3, 'CASH', 'CASH', 'IDR', $4)`, branchID, fmt.Sprintf("S48-%d-%s", seq, tag), name, active)
	}
	name := func(s string) string { return s + " " + tag }

	v1, v2 := vendor("A"), vendor("B")
	b1, b2, bOff := branch(v1, "B1", true), branch(v1, "B2", true), branch(v1, "OFF", false)
	other := branch(v2, "B1", true)

	plain := vault(b1, name("Plain"), true)
	vault(b1, name("VaultOff"), false)
	vault(bOff, name("BranchOff"), true)
	vault(b1, name("Mapped"), true)
	remap := vault(b1, name("Remap"), true)
	vault(b1, name("Dup"), true)
	vault(b2, name("Dup"), true)
	vault(b1, name("Case"), true)
	vault(b2, strings.ToUpper(name("Case")), true)
	// Same name, but only one of the two vaults is active: not ambiguous.
	half := vault(b1, name("Half"), true)
	vault(b2, name("Half"), false)
	// Same name as "Plain" under another vendor: ambiguity is per vendor.
	otherPlain := vault(other, name("Plain"), true)

	const insMap = `INSERT INTO dsr_location_vault_maps (vendor_id, dsr_location, vendor_vault_id, is_active, deleted_at)
		VALUES ($1, $2, $3, $4, $5)`
	// Active mapping differing only in case, pointing at another vault: must stay and not be duplicated.
	insertID(insMap, v1, strings.ToUpper(name("Mapped")), plain, true, nil)
	// Deactivated mapping: stays as is, and the vault gets a fresh active one.
	insertID(insMap, v1, name("Remap"), plain, false, time.Now())

	before := allMaps048(t, tx)
	run := func() {
		t.Helper()
		if _, err := tx.Exec(ctx, seed); err != nil {
			t.Fatalf("run seed: %v", err)
		}
	}
	run()
	first := allMaps048(t, tx)
	run()
	second := allMaps048(t, tx)

	t.Run("existing rows untouched", func(t *testing.T) {
		for id, row := range before {
			if first[id] != row {
				t.Errorf("map %d changed:\n before %s\n after  %s", id, row, first[id])
			}
		}
	})

	t.Run("second run adds and changes nothing", func(t *testing.T) {
		if len(second) != len(first) {
			t.Fatalf("rows: first run %d, second run %d", len(first), len(second))
		}
		for id, row := range first {
			if second[id] != row {
				t.Errorf("map %d changed on second run: %s -> %s", id, row, second[id])
			}
		}
	})

	t.Run("active mappings per vendor and name", func(t *testing.T) {
		cases := []struct {
			desc    string
			vendor  int64
			label   string
			vaultID int64 // 0 = no active mapping expected
		}{
			{"active vault", v1, name("Plain"), plain},
			{"same name, other vendor", v2, name("Plain"), otherPlain},
			{"inactive vault", v1, name("VaultOff"), 0},
			{"inactive branch", v1, name("BranchOff"), 0},
			{"already mapped, other case", v1, name("Mapped"), plain},
			{"deactivated mapping", v1, name("Remap"), remap},
			{"ambiguous name", v1, name("Dup"), 0},
			{"ambiguous by case", v1, name("Case"), 0},
			{"duplicate name, one inactive", v1, name("Half"), half},
		}
		for _, c := range cases {
			rows, err := tx.Query(ctx, `SELECT vendor_vault_id FROM dsr_location_vault_maps
				WHERE is_active AND vendor_id = $1 AND lower(dsr_location) = lower($2)`, c.vendor, c.label)
			if err != nil {
				t.Fatalf("%s: query: %v", c.desc, err)
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[int64])
			if err != nil {
				t.Fatalf("%s: collect: %v", c.desc, err)
			}
			switch {
			case c.vaultID == 0 && len(got) != 0:
				t.Errorf("%s: expected no active mapping, got vaults %v", c.desc, got)
			case c.vaultID != 0 && (len(got) != 1 || got[0] != c.vaultID):
				t.Errorf("%s: expected one mapping to vault %d, got %v", c.desc, c.vaultID, got)
			}
		}
		// Seeded label is the vault name verbatim (Req 9.1).
		if n := pksCount(t, tx, `SELECT count(*) FROM dsr_location_vault_maps
			WHERE vendor_vault_id = $1 AND dsr_location = $2 AND is_active`, plain, name("Plain")); n != 1 {
			t.Errorf("seeded label: expected exactly %q, got %d rows", name("Plain"), n)
		}
	})
}
