import type { VendorUser, VendorUserOptions } from "../types";

export const OPTIONS: VendorUserOptions = {
  roles: [{ id: 3, role: "VENDOR-USER" }],
  vendors: [
    { id: 1, code: "GDN", name: "PT Gardanet" },
    { id: 2, code: "ABC", name: "PT Abacus" },
  ],
  branches: [
    { id: 10, vendor_id: 1, branch_code: "MDN", branch_name: "Medan", region_code: null },
    { id: 11, vendor_id: 1, branch_code: "JKT", branch_name: "Jakarta", region_code: null },
    { id: 20, vendor_id: 2, branch_code: "SBY", branch_name: "Surabaya", region_code: null },
  ],
  vaults: [
    { id: 100, vendor_branch_id: 10, vault_code: "V-MDN1", vault_name: "Vault Medan 1" },
    { id: 101, vendor_branch_id: 10, vault_code: "V-MDN2", vault_name: "Vault Medan 2" },
    { id: 110, vendor_branch_id: 11, vault_code: "V-JKT1", vault_name: "Vault Jakarta 1" },
  ],
};

export function vendorUser(overrides: Partial<VendorUser> = {}): VendorUser {
  return {
    id: 5,
    username: "budi",
    full_name: "Budi Santoso",
    email: "budi@vendor.test",
    role: "VENDOR-USER",
    vendor: { id: 1, name: "PT Gardanet" },
    branch: { id: 10, name: "Medan" },
    is_active: true,
    must_change_password: false,
    vault_mode: "selected",
    vaults: [{ id: 100, vault_name: "Vault Medan 1", is_effective: true }],
    assignment_invalid: false,
    scope_summary: "1 vault dipilih",
    ...overrides,
  };
}
