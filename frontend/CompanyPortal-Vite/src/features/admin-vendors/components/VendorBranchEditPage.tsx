import { Button } from "@/components/ui/Button";
import { SettingsBreadcrumb } from "@/components/ui/SettingsBreadcrumb";
import { useToast } from "@/lib/hooks/useToast";
import { applyServerFieldError } from "@/lib/utils/applyServerFieldError";
import { zodResolver } from "@hookform/resolvers/zod";
import { useNavigate } from "@tanstack/react-router";
import { useEffect } from "react";
import { useForm } from "react-hook-form";
import { pendingApprovalMessage } from "../../master-data/changeRequest";
import { useUpdateVendorBranch, useVendorBranch } from "../hooks";
import {
  type VendorBranchFormValues,
  toRegionCode,
  vendorBranchFormSchema,
} from "../lib/vendorBranchFormSchema";
import { VENDOR_VAULT_CATEGORIES } from "../lib/vendorVaultFormSchema";
import type { AdminVendorBranch, UpdateVendorBranchPayload } from "../types";
import { RegionCodeSelect } from "./RegionCodeSelect";

function toDefaultValues(branch: AdminVendorBranch): VendorBranchFormValues {
  return {
    branch_code: branch.branch_code,
    branch_name: branch.branch_name,
    location_id: branch.location_id ? String(branch.location_id) : "",
    region_code: branch.region_code ?? "",
    category: branch.category,
  };
}

interface VendorBranchEditPageProps {
  vendorId: number;
  branchId: number;
}

/**
 * Standalone page for editing a vendor branch (moved off the vendor detail
 * page per request: create still opens a dialog there, but edit is its own
 * route so it has room to grow and can be linked/refreshed directly).
 */
export function VendorBranchEditPage({ vendorId, branchId }: VendorBranchEditPageProps) {
  const { toast } = useToast();
  const navigate = useNavigate();
  const branchQuery = useVendorBranch(vendorId, branchId);
  const branch = branchQuery.data;
  const updateMutation = useUpdateVendorBranch(vendorId);

  const form = useForm<VendorBranchFormValues>({
    resolver: zodResolver(vendorBranchFormSchema),
    defaultValues: {
      branch_code: "",
      branch_name: "",
      location_id: "",
      region_code: "",
      category: "ATM",
    },
  });

  // biome-ignore lint/correctness/useExhaustiveDependencies: reset once the branch finishes loading, not on every render
  useEffect(() => {
    if (branch) form.reset(toDefaultValues(branch));
  }, [branch]);

  useEffect(() => {
    function handleKeyDown(e: KeyboardEvent): void {
      if (e.key !== "Escape" || updateMutation.isPending) return;
      const target = e.target as HTMLElement | null;
      if (target?.tagName === "SELECT") return;
      navigate({ to: "/settings/admin/vendors/$vendorId", params: { vendorId: String(vendorId) } });
    }
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [navigate, updateMutation.isPending, vendorId]);

  function backToVendor(): void {
    navigate({ to: "/settings/admin/vendors/$vendorId", params: { vendorId: String(vendorId) } });
  }

  async function onSubmit(values: VendorBranchFormValues): Promise<void> {
    if (!branch) return;
    try {
      const payload: UpdateVendorBranchPayload = {
        branch_name: values.branch_name,
        location_id: values.location_id ? Number(values.location_id) : null,
        region_code: toRegionCode(values.region_code),
        category: values.category,
      };
      const res = await updateMutation.mutateAsync({ branchId: branch.id, payload });
      toast({ type: "success", message: pendingApprovalMessage(res) });
      backToVendor();
    } catch (err) {
      const handled = applyServerFieldError(err, (field, error) =>
        form.setError(field as keyof VendorBranchFormValues, error),
      );
      if (!handled) {
        const message =
          err && typeof err === "object" && "message" in err
            ? String((err as { message: unknown }).message)
            : "Terjadi kesalahan yang tidak diketahui";
        toast({ type: "error", message });
      }
    }
  }

  return (
    <div className="flex flex-col gap-6 p-6">
      <div className="mx-auto flex w-full max-w-xl flex-col gap-3">
        <SettingsBreadcrumb
          items={[
            { label: "Pengaturan", to: "/settings" },
            { label: "Daftar Vendor", to: "/settings/admin/vendors", search: {} },
            {
              label: "Detail Vendor",
              to: "/settings/admin/vendors/$vendorId",
              params: { vendorId: String(vendorId) },
              ariaLabel: "Kembali ke detail vendor",
            },
            { label: "Ubah Cabang" },
          ]}
        />

        <div className="overflow-hidden rounded-[var(--radius-lg)] border border-[var(--n-200)] bg-[var(--n-0)]">
          <div className="flex items-start justify-between gap-4 border-b border-[var(--n-200)] px-6 py-5">
            <div>
              <h1 className="text-xl font-bold tracking-tight text-[var(--n-900)]">
                {branch ? `Ubah Cabang · ${branch.branch_code}` : "Ubah Cabang"}
              </h1>
              <p className="mt-1 text-xs text-[var(--n-600)]">
                Perubahan diajukan untuk persetujuan (maker-checker), belum langsung berlaku.
              </p>
            </div>
          </div>

          <div className="p-6">
            {branchQuery.isLoading && <p className="text-sm text-[var(--n-500)]">Memuat…</p>}
            {branchQuery.isError && (
              <p role="alert" className="text-sm text-[var(--danger-fg)]">
                Cabang tidak ditemukan
              </p>
            )}

            {branch && (
              <form onSubmit={form.handleSubmit(onSubmit)} className="flex flex-col gap-4">
                <Field label="Kode Cabang" error={form.formState.errors.branch_code?.message}>
                  <input
                    {...form.register("branch_code")}
                    disabled
                    className={`${inputClass} font-mono`}
                  />
                </Field>

                <Field label="Nama Cabang" error={form.formState.errors.branch_name?.message}>
                  <input {...form.register("branch_name")} className={inputClass} />
                </Field>

                <Field label="Kode Region" error={form.formState.errors.region_code?.message}>
                  <RegionCodeSelect
                    registration={form.register("region_code")}
                    currentCode={branch.region_code ?? undefined}
                    className={inputClass}
                  />
                </Field>

                <Field label="Tipe" error={form.formState.errors.category?.message}>
                  <select {...form.register("category")} className={inputClass}>
                    {VENDOR_VAULT_CATEGORIES.map((value) => (
                      <option key={value} value={value}>
                        {value}
                      </option>
                    ))}
                  </select>
                </Field>

                <Field
                  label="ID Lokasi (opsional)"
                  error={form.formState.errors.location_id?.message}
                >
                  <input
                    {...form.register("location_id")}
                    inputMode="numeric"
                    className={inputClass}
                  />
                </Field>

                <div className="-mx-6 -mb-6 mt-2 flex flex-wrap items-center justify-between gap-3 border-t border-[var(--n-200)] bg-[var(--n-50)] px-6 py-4">
                  <span className="text-xs text-[var(--n-500)]">
                    Tekan{" "}
                    <kbd className="rounded border border-[var(--n-300)] bg-[var(--n-0)] px-1.5 py-0.5 font-mono text-[11px] text-[var(--n-700)]">
                      Esc
                    </kbd>{" "}
                    atau Batal untuk kembali
                  </span>
                  <div className="flex items-center gap-3">
                    <Button
                      type="button"
                      variant="secondary"
                      disabled={updateMutation.isPending}
                      onClick={backToVendor}
                    >
                      Batal
                    </Button>
                    <Button type="submit" disabled={updateMutation.isPending}>
                      Simpan
                    </Button>
                  </div>
                </div>
              </form>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

const inputClass =
  "min-h-[44px] rounded-[var(--radius-md)] border border-[var(--n-300)] bg-[var(--n-0)] px-3 text-sm text-[var(--n-800)] outline-none focus-visible:border-[var(--red-400)] focus-visible:ring-2 focus-visible:ring-[var(--red-100)] disabled:bg-[var(--n-100)] disabled:text-[var(--n-500)]";

function Field({
  label,
  error,
  children,
}: {
  label: string;
  error?: string;
  children: React.ReactNode;
}) {
  return (
    <div className="flex flex-col gap-1">
      <span className="text-sm font-medium text-[var(--n-800)]">{label}</span>
      {children}
      {error && <span className="text-xs text-[var(--danger-fg)]">{error}</span>}
    </div>
  );
}
