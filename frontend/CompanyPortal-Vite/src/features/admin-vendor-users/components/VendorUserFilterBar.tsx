import { FilterSelect } from "@/components/ui/FilterSelect";
import type { VendorUserOptions, VendorUserStatus } from "../types";

export interface VendorUsersUrlParams {
  page: number;
  page_size: number;
  status: VendorUserStatus;
  vendor_id: number | undefined;
  vendor_branch_id: number | undefined;
  q: string;
}

const STATUS_OPTIONS = [
  { value: "active", label: "Aktif" },
  { value: "inactive", label: "Nonaktif" },
  { value: "all", label: "Semua" },
];

interface VendorUserFilterBarProps {
  params: VendorUsersUrlParams;
  searchInput: string;
  options: VendorUserOptions | undefined;
  onSearchInputChange: (value: string) => void;
  onParamsChange: (partial: Partial<VendorUsersUrlParams>) => void;
}

/** Vendor / cabang / status / search filters (Req 2.2). Cabang is enabled only once a vendor is picked. */
export function VendorUserFilterBar({
  params,
  searchInput,
  options,
  onSearchInputChange,
  onParamsChange,
}: VendorUserFilterBarProps) {
  const vendorOptions = (options?.vendors ?? []).map((v) => ({
    value: String(v.id),
    label: v.name,
  }));
  const branchOptions = (options?.branches ?? [])
    .filter((b) => b.vendor_id === params.vendor_id)
    .map((b) => ({ value: String(b.id), label: b.branch_name }));

  return (
    <div className="flex flex-wrap items-end gap-4">
      <div className="flex flex-col gap-1">
        <label
          htmlFor="vendor-users-search"
          className="text-xs font-medium uppercase tracking-wider text-[var(--n-600)]"
        >
          Cari
        </label>
        <input
          id="vendor-users-search"
          type="text"
          value={searchInput}
          onChange={(e) => onSearchInputChange(e.target.value.slice(0, 100))}
          maxLength={100}
          placeholder="Nama, username, atau email"
          className="min-h-[44px] rounded-[var(--radius-md)] border border-[var(--n-300)] bg-[var(--n-0)] px-3 text-sm text-[var(--n-800)] outline-none focus-visible:border-[var(--red-400)] focus-visible:ring-2 focus-visible:ring-[var(--red-100)]"
        />
      </div>

      <FilterSelect
        label="Vendor"
        options={vendorOptions}
        value={params.vendor_id ? String(params.vendor_id) : null}
        onChange={(value) =>
          onParamsChange({
            vendor_id: value ? Number(value) : undefined,
            vendor_branch_id: undefined,
            page: 1,
          })
        }
      />

      <FilterSelect
        label="Cabang"
        options={branchOptions}
        value={params.vendor_branch_id ? String(params.vendor_branch_id) : null}
        disabled={params.vendor_id === undefined}
        onChange={(value) =>
          onParamsChange({ vendor_branch_id: value ? Number(value) : undefined, page: 1 })
        }
      />

      <FilterSelect
        label="Status"
        options={STATUS_OPTIONS}
        value={params.status}
        onChange={(value) =>
          onParamsChange({ status: (value as VendorUserStatus | null) ?? "active", page: 1 })
        }
        placeholder="Aktif"
      />
    </div>
  );
}
