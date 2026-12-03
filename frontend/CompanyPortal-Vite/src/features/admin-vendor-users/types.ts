/** Types for the vendor user admin screen, derived from the OpenAPI schema (backend /admin/vendor-users). */
import type { components, operations } from "@/lib/api/schema";

export type VendorUser = components["schemas"]["VendorUser"];
export type VendorUserVault = components["schemas"]["VendorUserVault"];
export type VendorUserPage = components["schemas"]["VendorUserPage"];
export type VendorUserRequest = components["schemas"]["VendorUserRequest"];
export type VendorUserOptions = components["schemas"]["VendorUserOptions"];
export type VendorUserVaultMode = NonNullable<VendorUserRequest["vault_mode"]>;
export type VendorUserCreated = components["schemas"]["VendorUserCreated"];

export type VendorUsersListParams = NonNullable<
  operations["listVendorUsers"]["parameters"]["query"]
>;
export type VendorUserStatus = NonNullable<VendorUsersListParams["status"]>;
