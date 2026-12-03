import { Button } from "@/components/ui/Button";
import type { ApiError } from "@/lib/api/client";
import { useToast } from "@/lib/hooks/useToast";
import { applyServerFieldError } from "@/lib/utils/applyServerFieldError";
import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useRef, useState } from "react";
import { type FieldErrors, useForm } from "react-hook-form";
import { createVendorUser, getVendorUserOptions, updateVendorUser } from "../api";
import { type VendorUserFormValues, buildVendorUserFormSchema } from "../lib/vendorUserFormSchema";
import type { VendorUser, VendorUserCreated, VendorUserOptions, VendorUserRequest } from "../types";
import { VaultPicker } from "./VaultPicker";

interface VendorUserFormProps {
  /** null = create; a user = edit (Vendor and Username become read-only, R4.3). */
  user: VendorUser | null;
  options: VendorUserOptions;
  /** Create only: receives the one-time temporary password. */
  onCreated: (created: VendorUserCreated) => void;
  /** Edit only. */
  onUpdated: () => void;
  onCancel: () => void;
}

const FIELD_LABELS: Record<string, string> = {
  username: "Nama Pengguna",
  full_name: "Nama lengkap",
  email: "Email",
  vendor_id: "Vendor",
  vendor_branch_id: "Cabang",
  role: "Role",
  vault_ids: "Vault",
  vault_mode: "Vault",
};

const fieldId = (name: string) => `vu-${name}`;

function toDefaultValues(user: VendorUser | null): VendorUserFormValues {
  if (!user) {
    return {
      username: "",
      full_name: "",
      email: "",
      vendor_id: null,
      vendor_branch_id: null,
      role: "",
      vault_mode: "branch_all",
      vault_ids: [],
    };
  }
  return {
    username: user.username,
    full_name: user.full_name,
    email: user.email,
    vendor_id: user.vendor?.id ?? null,
    vendor_branch_id: user.branch?.id ?? null,
    role: user.role,
    vault_mode: user.vault_mode,
    vault_ids: user.vaults.map((v) => v.id),
  };
}

function toPayload(values: VendorUserFormValues): VendorUserRequest {
  const selected = values.vendor_branch_id !== null && values.vault_mode === "selected";
  return {
    username: values.username.trim(),
    full_name: values.full_name.trim(),
    email: values.email.trim(),
    role: values.role,
    vendor_id: values.vendor_id ?? undefined,
    vendor_branch_id: values.vendor_branch_id,
    vault_mode: selected ? "selected" : "branch_all",
    vault_ids: selected ? values.vault_ids : [],
  };
}

/** Create/edit form for vendor users (R3, R4). Mount one instance per user: defaults are read once. */
export function VendorUserForm({
  user,
  options,
  onCreated,
  onUpdated,
  onCancel,
}: VendorUserFormProps) {
  const mode = user ? "edit" : "create";
  const { toast } = useToast();
  const queryClient = useQueryClient();
  const summaryRef = useRef<HTMLDivElement>(null);
  const [vaultsReset, setVaultsReset] = useState(false);

  const form = useForm<VendorUserFormValues>({
    resolver: zodResolver(buildVendorUserFormSchema(mode)),
    defaultValues: toDefaultValues(user),
    mode: "onBlur",
    // The error summary takes focus; RHF's own focus-first-field would steal it back.
    shouldFocusError: false,
  });
  const { errors, submitCount } = form.formState;

  // gcTime 0: the temporary password in the result must not linger in the mutation cache (R3.4).
  const createMutation = useMutation<VendorUserCreated, ApiError, VendorUserRequest>({
    mutationFn: createVendorUser,
    gcTime: 0,
  });
  const updateMutation = useMutation<VendorUser, ApiError, VendorUserRequest>({
    mutationFn: (payload) => updateVendorUser(user?.id ?? 0, payload),
  });
  const isPending = createMutation.isPending || updateMutation.isPending;

  const vendorId = form.watch("vendor_id");
  const branchId = form.watch("vendor_branch_id");
  const vaultMode = form.watch("vault_mode");
  const vaultIds = form.watch("vault_ids");
  const hasPreloadedVendorOptions =
    vendorId !== null && options.branches.some((b) => b.vendor_id === vendorId);
  const vendorOptionsQuery = useQuery({
    queryKey: ["admin-vendor-users", "options", vendorId],
    queryFn: () => getVendorUserOptions(vendorId as number),
    enabled: vendorId !== null && !hasPreloadedVendorOptions,
  });
  const sourceBranches = vendorOptionsQuery.data?.branches ?? options.branches;
  const sourceVaults = vendorOptionsQuery.data?.vaults ?? options.vaults;
  const branches = sourceBranches.filter((b) => b.vendor_id === vendorId);
  const vaults = sourceVaults.filter((v) => v.vendor_branch_id === branchId);
  const vendorName = options.vendors.find((v) => v.id === vendorId)?.name ?? user?.vendor?.name;

  function focusSummary(): void {
    // Wait a tick so the summary (shown after submitCount changes) is mounted.
    setTimeout(() => summaryRef.current?.focus(), 0);
  }

  async function onSubmit(values: VendorUserFormValues): Promise<void> {
    const payload = toPayload(values);
    try {
      if (user) {
        await updateMutation.mutateAsync(payload);
        await queryClient.invalidateQueries({ queryKey: ["admin-vendor-users"] });
        toast({ type: "success", message: "User vendor berhasil diperbarui" });
        onUpdated();
      } else {
        const created = await createMutation.mutateAsync(payload);
        createMutation.reset(); // drop the temporary password from the mutation cache (R3.4)
        await queryClient.invalidateQueries({ queryKey: ["admin-vendor-users"] });
        toast({ type: "success", message: "User vendor berhasil didaftarkan" });
        onCreated(created);
      }
    } catch (err) {
      const handled = applyServerFieldError(err, (field, error) =>
        form.setError(field as keyof VendorUserFormValues, error),
      );
      if (handled) focusSummary();
      else {
        const message =
          err && typeof err === "object" && "message" in err
            ? String((err as { message: unknown }).message)
            : "Terjadi kesalahan yang tidak diketahui";
        toast({ type: "error", message });
      }
    }
  }

  function onInvalid(_: FieldErrors<VendorUserFormValues>): void {
    focusSummary();
  }

  /** Props wiring an input to its label-less error text (label is rendered by Field). */
  function describe(name: keyof VendorUserFormValues) {
    return {
      id: fieldId(name),
      "aria-invalid": errors[name] ? true : undefined,
      "aria-describedby": errors[name] ? `${fieldId(name)}-error` : undefined,
    } as const;
  }

  function handleVendorChange(value: string): void {
    form.setValue("vendor_id", value ? Number(value) : null, { shouldValidate: submitCount > 0 });
    form.setValue("vendor_branch_id", null);
    form.setValue("vault_mode", "branch_all");
    form.setValue("vault_ids", []);
    setVaultsReset(false);
  }

  function handleBranchChange(value: string): void {
    const next = value ? Number(value) : null;
    if (next === branchId) return;
    if (vaultIds.length > 0) setVaultsReset(true);
    form.setValue("vendor_branch_id", next, { shouldValidate: submitCount > 0 });
    form.setValue("vault_ids", []);
    // Tanpa cabang = semua vault vendor; "selected" needs a branch (R3.7).
    if (next === null) form.setValue("vault_mode", "branch_all");
  }

  const errorEntries = Object.entries(errors).filter(([, e]) => e?.message);

  return (
    <form
      onSubmit={form.handleSubmit(onSubmit, onInvalid)}
      noValidate
      className="flex max-w-2xl flex-col gap-4"
    >
      {submitCount > 0 && errorEntries.length > 0 && (
        <div
          ref={summaryRef}
          role="alert"
          tabIndex={-1}
          className="rounded-[var(--radius-md)] border border-[var(--danger-fg)] bg-[var(--n-0)] p-3 text-sm text-[var(--danger-fg)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--red-100)]"
        >
          <p className="font-medium">Periksa {errorEntries.length} isian berikut:</p>
          <ul className="mt-1 list-disc pl-5">
            {errorEntries.map(([name, e]) => (
              <li key={name}>
                <a
                  href={`#${fieldId(name === "vault_mode" ? "vault_ids" : name)}`}
                  className="underline"
                  onClick={(ev) => {
                    ev.preventDefault();
                    document.getElementById(fieldId(name))?.focus();
                  }}
                >
                  {FIELD_LABELS[name] ?? name}
                </a>
                : {e?.message}
              </li>
            ))}
          </ul>
        </div>
      )}

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Field name="username" label="Nama Pengguna" required error={errors.username?.message}>
          <input
            {...form.register("username")}
            {...describe("username")}
            readOnly={mode === "edit"}
            autoComplete="off"
            className={`${mode === "edit" ? readOnlyClass : inputClass} font-mono`}
          />
        </Field>

        <Field name="full_name" label="Nama lengkap" required error={errors.full_name?.message}>
          <input
            {...form.register("full_name")}
            {...describe("full_name")}
            className={inputClass}
          />
        </Field>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Field name="email" label="Email" required error={errors.email?.message}>
          <input
            type="email"
            autoComplete="off"
            {...form.register("email")}
            {...describe("email")}
            className={inputClass}
          />
        </Field>

        <Field name="vendor_id" label="Vendor" required error={errors.vendor_id?.message}>
          {mode === "edit" ? (
            <input
              value={vendorName ?? ""}
              readOnly
              id={fieldId("vendor_id")}
              className={readOnlyClass}
            />
          ) : (
            <select
              value={vendorId ?? ""}
              onChange={(e) => handleVendorChange(e.target.value)}
              onBlur={() => form.trigger("vendor_id")}
              {...describe("vendor_id")}
              className={inputClass}
            >
              <option value="">Pilih vendor</option>
              {options.vendors.map((v) => (
                <option key={v.id} value={v.id}>
                  {v.name}
                </option>
              ))}
            </select>
          )}
        </Field>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Field
          name="vendor_branch_id"
          label="Cabang"
          error={errors.vendor_branch_id?.message}
          hint="Kosongkan agar user mengurus seluruh cabang vendor."
        >
          <select
            value={branchId ?? ""}
            onChange={(e) => handleBranchChange(e.target.value)}
            disabled={vendorId === null}
            {...describe("vendor_branch_id")}
            className={inputClass}
          >
            <option value="">Tanpa cabang (semua cabang)</option>
            {branches.map((b) => (
              <option key={b.id} value={b.id}>
                {b.branch_name} ({b.branch_code})
              </option>
            ))}
          </select>
        </Field>

        <Field name="role" label="Role" required error={errors.role?.message}>
          <select {...form.register("role")} {...describe("role")} className={inputClass}>
            <option value="">Pilih role</option>
            {options.roles.map((r) => (
              <option key={r.id} value={r.role}>
                {r.role}
              </option>
            ))}
          </select>
        </Field>
      </div>

      <VaultPicker
        fieldId={fieldId("vault_ids")}
        vaults={vaults}
        hasBranch={branchId !== null}
        mode={vaultMode}
        selectedIds={vaultIds}
        resetNote={vaultsReset}
        error={errors.vault_ids?.message ?? errors.vault_mode?.message}
        onModeChange={(m) => {
          form.setValue("vault_mode", m);
          setVaultsReset(false);
        }}
        onSelectedChange={(ids) => {
          form.setValue("vault_ids", ids, { shouldValidate: submitCount > 0 });
          setVaultsReset(false);
        }}
      />

      <div className="-mx-6 -mb-6 mt-2 flex flex-wrap items-center justify-between gap-3 border-t border-[var(--n-200)] bg-[var(--n-50)] px-6 py-4">
        <span className="text-xs text-[var(--n-500)]">
          Tekan{" "}
          <kbd className="rounded border border-[var(--n-300)] bg-[var(--n-0)] px-1.5 py-0.5 font-mono text-[11px] text-[var(--n-700)]">
            Esc
          </kbd>{" "}
          atau Batal untuk kembali
        </span>
        <div className="flex items-center gap-3">
          <Button type="button" variant="secondary" disabled={isPending} onClick={onCancel}>
            Batal
          </Button>
          <Button type="submit" disabled={isPending}>
            {isPending ? "Menyimpan…" : mode === "create" ? "Daftarkan" : "Simpan"}
          </Button>
        </div>
      </div>
    </form>
  );
}

const inputClass =
  "min-h-[44px] rounded-[var(--radius-md)] border border-[var(--n-300)] bg-[var(--n-0)] px-3 text-sm text-[var(--n-800)] outline-none focus-visible:border-[var(--red-400)] focus-visible:ring-2 focus-visible:ring-[var(--red-100)] disabled:bg-[var(--n-100)] disabled:text-[var(--n-500)] aria-[invalid=true]:border-[var(--danger-fg)]";
const readOnlyClass =
  "min-h-[44px] rounded-[var(--radius-md)] border border-[var(--n-200)] bg-[var(--n-100)] px-3 text-sm text-[var(--n-700)] outline-none";

function Field({
  name,
  label,
  required,
  error,
  hint,
  children,
}: {
  name: string;
  label: string;
  required?: boolean;
  error?: string;
  hint?: string;
  children: ReactNode;
}) {
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={fieldId(name)} className="text-sm font-medium text-[var(--n-800)]">
        {label}
        {required && <span className="ml-1 font-normal text-xs text-[var(--n-500)]">(wajib)</span>}
      </label>
      {children}
      {hint && !error && <span className="text-xs text-[var(--n-500)]">{hint}</span>}
      {error && (
        <span id={`${fieldId(name)}-error`} className="text-xs text-[var(--danger-fg)]">
          {error}
        </span>
      )}
    </div>
  );
}
