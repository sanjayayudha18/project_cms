package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/cimb-niaga/cms/backend/internal/db"
	"github.com/cimb-niaga/cms/pkg/auth"
)

// Spec vendor-user-registration: read paths of VendorUserAdminService
// (List, Options, Get — R2.1, R2.2, R3.1, R3.2, R11.2). Fake replica reader.

type vuReader struct {
	rows  []db.ListVendorUsersAdminRow
	total int64
	get   *db.GetVendorUserAdminByIDRow // nil = pgx.ErrNoRows
	err   error                         // returned by every call when set

	roles    []db.ListVendorUserRoleOptionsRow
	vendors  []db.ListVendorOptionsAdminRow
	branches []db.ListVendorBranchOptionsAdminRow
	vaults   []db.ListVendorUserVaultOptionsRow

	listArgs   db.ListVendorUsersAdminParams
	countArgs  db.CountVendorUsersAdminParams
	branchCall bool
	vaultVID   int64
}

func (r *vuReader) ListVendorUsersAdmin(_ context.Context, a db.ListVendorUsersAdminParams) ([]db.ListVendorUsersAdminRow, error) {
	r.listArgs = a
	return r.rows, r.err
}
func (r *vuReader) CountVendorUsersAdmin(_ context.Context, a db.CountVendorUsersAdminParams) (int64, error) {
	r.countArgs = a
	return r.total, r.err
}
func (r *vuReader) GetVendorUserAdminByID(context.Context, int64) (db.GetVendorUserAdminByIDRow, error) {
	if r.err != nil {
		return db.GetVendorUserAdminByIDRow{}, r.err
	}
	if r.get == nil {
		return db.GetVendorUserAdminByIDRow{}, pgx.ErrNoRows
	}
	return *r.get, nil
}
func (r *vuReader) ListVendorUserRoleOptions(context.Context) ([]db.ListVendorUserRoleOptionsRow, error) {
	return r.roles, r.err
}
func (r *vuReader) ListVendorOptionsAdmin(context.Context) ([]db.ListVendorOptionsAdminRow, error) {
	return r.vendors, r.err
}
func (r *vuReader) ListVendorBranchOptionsAdmin(context.Context) ([]db.ListVendorBranchOptionsAdminRow, error) {
	r.branchCall = true
	return r.branches, r.err
}
func (r *vuReader) ListVendorUserVaultOptions(_ context.Context, vendorID int64) ([]db.ListVendorUserVaultOptionsRow, error) {
	r.vaultVID = vendorID
	return r.vaults, r.err
}

func readSvc(r *vuReader) *VendorUserAdminService { return &VendorUserAdminService{reader: r} }

func strp(s string) *string { return &s }

func TestVendorUserAdmin_ListPagingAndFilters(t *testing.T) {
	tests := []struct {
		name                  string
		f                     VendorUserFilter
		wantPage, wantSize    int
		wantLimit, wantOffset int64
		wantStatus            string
		wantQ                 *string
	}{
		{"defaults", VendorUserFilter{}, 1, 25, 25, 0, "active", nil},
		{"page 3 size 10", VendorUserFilter{Page: 3, PageSize: 10}, 3, 10, 10, 20, "active", nil},
		{"size capped at 100", VendorUserFilter{Page: 2, PageSize: 500}, 2, 100, 100, 100, "active", nil},
		{"status all, q trimmed", VendorUserFilter{Status: " all ", Q: "  budi "}, 1, 25, 25, 0, "all", strp("budi")},
		{"status inactive, blank q is nil", VendorUserFilter{Status: "inactive", Q: "   "}, 1, 25, 25, 0, "inactive", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &vuReader{total: 7}
			tt.f.VendorID, tt.f.VendorBranchID = i64(1), i64(10)

			page, err := readSvc(r).List(context.Background(), "ADMIN", tt.f)
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			if page.Page != tt.wantPage || page.PageSize != tt.wantSize || page.Total != 7 {
				t.Errorf("page = %d/%d total %d, want %d/%d total 7", page.Page, page.PageSize, page.Total, tt.wantPage, tt.wantSize)
			}
			a := r.listArgs
			if a.PageLimit != tt.wantLimit || a.PageOffset != tt.wantOffset || a.Status != tt.wantStatus {
				t.Errorf("list args = limit %d offset %d status %q", a.PageLimit, a.PageOffset, a.Status)
			}
			if (a.Q == nil) != (tt.wantQ == nil) || (a.Q != nil && *a.Q != *tt.wantQ) {
				t.Errorf("q = %v, want %v", a.Q, tt.wantQ)
			}
			if *a.VendorID != 1 || *a.VendorBranchID != 10 {
				t.Error("vendor/branch filter not passed to list")
			}
			c := r.countArgs
			if c.Status != a.Status || *c.VendorID != 1 || *c.VendorBranchID != 10 || (c.Q == nil) != (a.Q == nil) {
				t.Errorf("count args %+v differ from list args", c)
			}
		})
	}
}

func TestVendorUserAdmin_ListRejectsUnknownStatus(t *testing.T) {
	r := &vuReader{}
	_, err := readSvc(r).List(context.Background(), "APPACCESS", VendorUserFilter{Status: "deleted"})
	if kind, field := errField(err); kind != "validation" || field != "status" {
		t.Fatalf("err = %v, want validation on status", err)
	}
	if r.listArgs.Status != "" {
		t.Error("reader must not be called for an invalid status")
	}
}

func TestVendorUserAdmin_ListMapsRows(t *testing.T) {
	r := &vuReader{total: 4, rows: []db.ListVendorUsersAdminRow{
		{ID: 1, Username: "a", Role: "VENDOR-USER", VendorID: i64(1), VendorName: strp("PT A"), IsActive: true},
		{ID: 2, Username: "b", Role: "VENDOR-USER", VendorID: i64(1), VendorName: strp("PT A"),
			VendorBranchID: i64(10), VendorBranchName: strp("Jakarta"), IsActive: true},
		{ID: 3, Username: "c", Role: "VENDOR-USER", VendorID: i64(1), VendorBranchID: i64(10), VendorBranchName: strp("Jakarta"),
			IsActive: true, HasAssignment: true,
			Vaults: []byte(`[{"id":100,"vault_name":"V1","is_effective":true},{"id":101,"vault_name":"V2","is_effective":true}]`)},
		{ID: 4, Username: "d", Role: "VENDOR-USER", VendorID: i64(1), VendorBranchID: i64(10),
			IsActive: true, DeletedAt: pgtype.Timestamptz{Valid: true}, HasAssignment: true, AssignmentInvalid: true,
			Vaults: []byte(`[{"id":100,"vault_name":"V1","is_effective":false}]`)},
	}}

	page, err := readSvc(r).List(context.Background(), "ADMIN", VendorUserFilter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(page.Items) != 4 {
		t.Fatalf("items = %d, want 4", len(page.Items))
	}
	want := []struct {
		mode    VaultMode
		summary string
		active  bool
		vaults  int
	}{
		{VaultModeBranchAll, "Semua vault vendor", true, 0},
		{VaultModeBranchAll, "Semua vault cabang Jakarta", true, 0},
		{VaultModeSelected, "2 vault dipilih", true, 2},
		{VaultModeSelected, "Vault tidak berlaku", false, 1},
	}
	for i, w := range want {
		d := page.Items[i]
		if d.VaultMode != w.mode || d.ScopeSummary != w.summary || d.IsActive != w.active || len(d.Vaults) != w.vaults {
			t.Errorf("item %d = mode %q summary %q active %v vaults %d, want %+v", i, d.VaultMode, d.ScopeSummary, d.IsActive, len(d.Vaults), w)
		}
		if d.Vaults == nil {
			t.Errorf("item %d: vaults must be an empty slice, not nil (JSON [])", i)
		}
	}
	if v := page.Items[0].Vendor; v == nil || v.ID != 1 || v.Name != "PT A" || page.Items[0].Branch != nil {
		t.Errorf("item 0 vendor/branch = %+v / %+v", v, page.Items[0].Branch)
	}
	if v := page.Items[3].Vaults[0]; v.ID != 100 || v.IsEffective {
		t.Errorf("item 3 vault = %+v, want id 100 not effective", v)
	}
}

func TestVendorUserAdmin_ListErrors(t *testing.T) {
	boom := errors.New("replica down")
	if _, err := readSvc(&vuReader{err: boom}).List(context.Background(), "ADMIN", VendorUserFilter{}); !errors.Is(err, boom) {
		t.Errorf("reader error: err = %v, want wrapped %v", err, boom)
	}
	bad := &vuReader{rows: []db.ListVendorUsersAdminRow{{ID: 9, Vaults: []byte(`{not json`)}}}
	if _, err := readSvc(bad).List(context.Background(), "ADMIN", VendorUserFilter{}); err == nil {
		t.Error("corrupt vaults JSON must be an error")
	}
}

func TestVendorUserAdmin_OptionsWithoutVendor(t *testing.T) {
	r := &vuReader{
		roles:   []db.ListVendorUserRoleOptionsRow{{ID: 5, Role: "VENDOR-USER"}, {ID: 1, Role: "ADMIN"}, {ID: 6, Role: "VENDOR-ATM-USER"}},
		vendors: []db.ListVendorOptionsAdminRow{{ID: 1, Code: "A", Name: "PT A"}},
	}
	out, err := readSvc(r).Options(context.Background(), "ADMIN", nil)
	if err != nil {
		t.Fatalf("Options: %v", err)
	}
	if len(out.Roles) != 2 || out.Roles[0].Role != "VENDOR-USER" || out.Roles[1].Role != "VENDOR-ATM-USER" {
		t.Errorf("roles = %+v, want privileged role dropped", out.Roles)
	}
	if len(out.Vendors) != 1 {
		t.Errorf("vendors = %+v", out.Vendors)
	}
	if r.branchCall || r.vaultVID != 0 || out.Branches != nil || out.Vaults != nil {
		t.Error("branches/vaults must not be loaded without a vendor id")
	}
}

func TestVendorUserAdmin_OptionsWithVendorFiltersBranches(t *testing.T) {
	r := &vuReader{
		branches: []db.ListVendorBranchOptionsAdminRow{{ID: 10, VendorID: 1}, {ID: 20, VendorID: 2}, {ID: 11, VendorID: 1}},
		vaults:   []db.ListVendorUserVaultOptionsRow{{ID: 100, VendorBranchID: 10, VaultName: "V1"}},
	}
	out, err := readSvc(r).Options(context.Background(), "APPACCESS", i64(1))
	if err != nil {
		t.Fatalf("Options: %v", err)
	}
	if len(out.Branches) != 2 || out.Branches[0].ID != 10 || out.Branches[1].ID != 11 {
		t.Errorf("branches = %+v, want only vendor 1", out.Branches)
	}
	if r.vaultVID != 1 || len(out.Vaults) != 1 {
		t.Errorf("vaults loaded for vendor %d = %+v", r.vaultVID, out.Vaults)
	}
}

func TestVendorUserAdmin_OptionsError(t *testing.T) {
	boom := errors.New("replica down")
	if _, err := readSvc(&vuReader{err: boom}).Options(context.Background(), "ADMIN", i64(1)); !errors.Is(err, boom) {
		t.Errorf("err = %v, want wrapped %v", err, boom)
	}
}

func TestVendorUserAdmin_Get(t *testing.T) {
	t.Run("not found", func(t *testing.T) {
		if _, err := readSvc(&vuReader{}).Get(context.Background(), "ADMIN", 42); !errors.Is(err, auth.ErrUserNotFound) {
			t.Errorf("err = %v, want ErrUserNotFound", err)
		}
	})
	t.Run("reader error", func(t *testing.T) {
		boom := errors.New("replica down")
		_, err := readSvc(&vuReader{err: boom}).Get(context.Background(), "ADMIN", 42)
		if !errors.Is(err, boom) || errors.Is(err, auth.ErrUserNotFound) {
			t.Errorf("err = %v, want wrapped %v", err, boom)
		}
	})
	t.Run("found", func(t *testing.T) {
		r := &vuReader{get: &db.GetVendorUserAdminByIDRow{
			ID: 42, Username: "budi", Role: "VENDOR-USER", VendorID: i64(1), VendorName: strp("PT A"),
			VendorBranchID: i64(10), VendorBranchName: strp("Jakarta"), IsActive: true, MustChangePassword: true,
			HasAssignment: true, Vaults: []byte(`[{"id":100,"vault_name":"V1","is_effective":true}]`),
		}}
		d, err := readSvc(r).Get(context.Background(), "ADMIN", 42)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if d.ID != 42 || !d.MustChangePassword || d.VaultMode != VaultModeSelected || d.ScopeSummary != "1 vault dipilih" ||
			d.Branch == nil || d.Branch.Name != "Jakarta" {
			t.Errorf("detail = %+v", d)
		}
	})
}
