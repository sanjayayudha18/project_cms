package repository

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// stripSQLLineComments removes `-- ...` line comments before pattern
// matching, so a doc comment that merely mentions "DELETE FROM users" in
// prose (explaining why there isn't one) doesn't false-positive.
func stripSQLLineComments(content []byte) string {
	lines := strings.Split(string(content), "\n")
	for i, line := range lines {
		if idx := strings.Index(line, "--"); idx != -1 {
			lines[i] = line[:idx]
		}
	}
	return strings.Join(lines, "\n")
}

// TestQueries_NoHardDelete is the "guard di repo: tidak ada path SQL DELETE
// FROM <table>" guarantee, originally Auth-Local-Lifecycle Task 7 for users,
// extended to vendors by the Admin User & Vendor Management spec (Req 5.3,
// 8.3, 14.6), and extended to atms by the Admin ATM Management spec (Req
// 5.3). There is no runtime code path to test for any of these tables
// (there's simply no such method), so this test guards the invariant at its
// source: no queries/*.sql file may ever define one. A user, vendor, or atm
// row must never be physically removed — audit_logs rows (and, for users,
// audit_logs.actor_id; for atms, child rows in atm_denoms/
// atm_vendor_packages via FK CASCADE) referencing it would dangle or
// cascade-delete unexpectedly otherwise. Disable/enable (soft-delete via
// is_active/deleted_at) are the only lifecycle transitions.
func TestQueries_NoHardDelete(t *testing.T) {
	files, err := filepath.Glob("../../queries/*.sql")
	if err != nil {
		t.Fatalf("glob queries/*.sql: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no query files found — check the glob path (expected backend/queries relative to this package)")
	}

	// Master-data tables (plan.md T3.7): vendor_branches/vaults/pics soft-
	// disable via is_active/deleted_at; atm_vendor_packages (ATM assignments)
	// via is_active alone (no deleted_at); vendor_packages_branch (migration
	// 016: branch special price) is effective-dated history like
	// vendor_package_prices -- "disable" closes effective_end_date, never a
	// row toggle. All of them: deleting a row would erase kelolaan/pricing
	// history that audit_logs and master_data_change_requests still reference.
	// regions (.kiro/specs/region-management, migration 018): soft-disable via
	// is_active/deleted_at -- locations.region_id references it.
	// vendor_request_vendor_parties/_events (cit-send-vendor, migration 029):
	// keputusan vendor = bukti; pihak yang hilang -> withdrawn, events append-only.
	// vendor_request_vault_tickets (cit-vault-select, migration 030): nomor tiket
	// tidak pernah dipakai ulang; vault yang hilang -> nonaktif.
	// holidays (replenishment-realisasi, migration 031): soft-disable via is_active/deleted_at.
	// vendor_request_realizations: resubmit menimpa (upsert); replenish_classifications: tiket
	// nonaktif -> void. Baris anak *_amounts boleh replace-all (bukan bukti sendiri).
	// dsr_receipts (dsr-late-report, migration 033): append-only, bukti waktu terima DSR pertama.
	// vendor_pks (vendor-pks, migration 022): riwayat PKS; diganti = replaced_at, terminate = terminated_*.
	// cash_count_* (5.1 parameter, migration 041): soft-disable via is_active/deleted_at. Not guarded:
	// cash_count_area_regions (pure link table, rewritten by the area applier) and
	// cash_count_category_params (versioned sets, superseded_at).
	// user_vendor_vaults (vendor-user-registration, migration 049) is deliberately NOT guarded: pure link
	// table, rows are deleted when a vendor user's vault assignment is replaced (history in audit_logs).
	tables := []string{
		"users", "vendors", "atms",
		"vendor_branches", "vendor_vaults", "vendor_pics", "vendor_packages_branch", "atm_vendor_packages",
		"regions", "dsr_location_vault_maps",
		"vendor_request_vendor_parties", "vendor_request_vendor_party_events",
		"vendor_request_vault_tickets",
		"holidays", "vendor_request_realizations", "replenish_classifications",
		"dsr_receipts",
		"vendor_pks",
		"cash_count_anomaly_categories", "cash_count_checklist_items", "cash_count_areas", "cash_count_pics",
	}

	for _, f := range files {
		content, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		sqlOnly := stripSQLLineComments(content)

		for _, table := range tables {
			// \b<table>\b so "user_leaves"/"vendor_branches" etc. don't false-positive.
			hardDelete := regexp.MustCompile(`(?is)DELETE\s+FROM\s+(public\.)?\b` + table + `\b`)
			if hardDelete.MatchString(sqlOnly) {
				t.Errorf("%s defines a hard DELETE FROM %s — forbidden; use the existing soft-delete (Disable/Deactivate) path instead", f, table)
			}
		}
	}
}

// TestNoHardDeletePattern_ActuallyFires keeps TestQueries_NoHardDelete from
// passing vacuously: the exact pattern it builds must match a real hard
// DELETE on every guarded table (incl. schema prefix, mixed case, line breaks)
// and must NOT match a look-alike table name or a commented-out mention.
func TestNoHardDeletePattern_ActuallyFires(t *testing.T) {
	guarded := []string{
		"users", "vendors", "atms",
		"vendor_branches", "vendor_vaults", "vendor_pics", "vendor_packages_branch", "atm_vendor_packages",
		"regions", "dsr_location_vault_maps",
		"vendor_request_vendor_parties", "vendor_request_vendor_party_events",
		"vendor_request_vault_tickets",
		"holidays", "vendor_request_realizations", "replenish_classifications",
		"dsr_receipts",
		"vendor_pks",
		"cash_count_anomaly_categories", "cash_count_checklist_items", "cash_count_areas", "cash_count_pics",
	}
	for _, table := range guarded {
		re := regexp.MustCompile(`(?is)DELETE\s+FROM\s+(public\.)?\b` + table + `\b`)
		for _, sql := range []string{
			"DELETE FROM " + table + " WHERE id = $1;",
			"delete from public." + table + " where id = $1",
			"DELETE\n  FROM   " + table,
		} {
			if !re.MatchString(stripSQLLineComments([]byte(sql))) {
				t.Errorf("pattern failed to flag %q", sql)
			}
		}
		if re.MatchString(stripSQLLineComments([]byte("-- DELETE FROM " + table + " is forbidden\nSELECT 1;"))) {
			t.Errorf("pattern must ignore a commented-out mention for %s", table)
		}
		if re.MatchString("DELETE FROM " + table + "_archive WHERE id = $1") {
			t.Errorf("pattern must not flag look-alike table %s_archive", table)
		}
	}
}

// vendorPksImmutableSet finds an assignment to a vendor_pks column that must never
// change after insert (spec vendor-pks, D1): only replaced_* and terminated_* move.
var (
	vendorPksUpdate       = regexp.MustCompile(`(?is)\bUPDATE\s+(public\.)?vendor_pks\s+SET\s+(.*?)(\bWHERE\b|\bRETURNING\b|;|$)`)
	vendorPksImmutableSet = regexp.MustCompile(`(?i)\b(pks_name|effective_date|expiry_date)\s*=`)
)

func updatesVendorPksImmutable(sql string) bool {
	for _, m := range vendorPksUpdate.FindAllStringSubmatch(sql, -1) {
		if vendorPksImmutableSet.MatchString(m[2]) {
			return true
		}
	}
	return false
}

// TestQueries_VendorPksImmutableColumns: no queries/*.sql file UPDATEs
// vendor_pks.pks_name / effective_date / expiry_date (Property 5, Req 3.9).
func TestQueries_VendorPksImmutableColumns(t *testing.T) {
	files, err := filepath.Glob("../../queries/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("glob queries/*.sql: %v (found %d)", err, len(files))
	}
	sawVendorPksUpdate := false
	for _, f := range files {
		content, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		sqlOnly := stripSQLLineComments(content)
		if vendorPksUpdate.MatchString(sqlOnly) {
			sawVendorPksUpdate = true
		}
		if updatesVendorPksImmutable(sqlOnly) {
			t.Errorf("%s UPDATEs pks_name/effective_date/expiry_date of vendor_pks — forbidden; a new PKS replaces the old one", f)
		}
	}
	if !sawVendorPksUpdate {
		t.Error("no UPDATE vendor_pks found in queries/ — the scan would pass vacuously; check the pattern")
	}
}

func TestVendorPksImmutablePattern_ActuallyFires(t *testing.T) {
	for _, sql := range []string{
		"UPDATE vendor_pks SET pks_name = $2 WHERE id = $1;",
		"update public.vendor_pks\nset terminated_at = now(), Expiry_Date=$2\nwhere id = $1",
		"UPDATE vendor_pks SET effective_date = $2 RETURNING id;",
	} {
		if !updatesVendorPksImmutable(sql) {
			t.Errorf("pattern failed to flag %q", sql)
		}
	}
	for _, sql := range []string{
		"UPDATE vendor_pks SET replaced_at = $2 WHERE id = $1 AND expiry_date = $3;",
		"UPDATE vendor_pks_archive SET pks_name = $2;",
		"SELECT pks_name = $1 FROM vendor_pks;",
	} {
		if updatesVendorPksImmutable(sql) {
			t.Errorf("pattern must not flag %q", sql)
		}
	}
}
