/**
 * Vendor user admin API client (backend/internal/handler/vendor_user_admin_handler.go,
 * mounted at /api/v1/admin/vendor-users; APPACCESS/ADMIN). Paths are relative to apiConfig.baseURL.
 */
import { api } from "@/lib/api/client";
import type {
  VendorUser,
  VendorUserCreated,
  VendorUserOptions,
  VendorUserPage,
  VendorUserRequest,
  VendorUsersListParams,
} from "./types";

const BASE = "/admin/vendor-users";

function toQueryString(params: VendorUsersListParams): string {
  const q = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== "") q.set(key, String(value));
  }
  return q.toString();
}

export async function listVendorUsers(params: VendorUsersListParams): Promise<VendorUserPage> {
  const { data } = await api.get<VendorUserPage>(`${BASE}?${toQueryString(params)}`);
  return data;
}

export async function getVendorUser(id: number): Promise<VendorUser> {
  const { data } = await api.get<{ user: VendorUser }>(`${BASE}/${id}`);
  return data.user;
}

/** Roles, vendors, branches and vaults for the form; `vendorId` narrows the lists. */
export async function getVendorUserOptions(vendorId?: number): Promise<VendorUserOptions> {
  const qs = vendorId === undefined ? "" : `?vendor_id=${vendorId}`;
  const { data } = await api.get<VendorUserOptions>(`${BASE}/options${qs}`);
  return data;
}

/** The temporary password is returned once; never cache or persist it. */
export async function createVendorUser(payload: VendorUserRequest): Promise<VendorUserCreated> {
  const { data } = await api.post<VendorUserCreated>(BASE, payload);
  return data;
}

export async function updateVendorUser(
  id: number,
  payload: VendorUserRequest,
): Promise<VendorUser> {
  const { data } = await api.put<{ user: VendorUser }>(`${BASE}/${id}`, payload);
  return data.user;
}

export async function disableVendorUser(id: number): Promise<void> {
  await api.post(`${BASE}/${id}/disable`);
}

export async function enableVendorUser(id: number): Promise<void> {
  await api.post(`${BASE}/${id}/enable`);
}

/** Returns the new temporary password once; never cache or persist it. */
export async function resetVendorUserPassword(id: number): Promise<string> {
  const { data } = await api.post<{ temporary_password: string }>(`${BASE}/${id}/reset-password`);
  return data.temporary_password;
}
