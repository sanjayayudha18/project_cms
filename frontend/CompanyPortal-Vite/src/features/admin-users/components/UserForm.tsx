import { Button } from "@/components/ui/Button";
import { isVendorRole } from "@/lib/auth/store";
import { useToast } from "@/lib/hooks/useToast";
import { applyServerFieldError } from "@/lib/utils/applyServerFieldError";
import { zodResolver } from "@hookform/resolvers/zod";
import { AlertCircle } from "lucide-react";
import { Controller, useForm } from "react-hook-form";
import { useCreateUser, useUpdateUser, useVendorOptions } from "../hooks";
import { useRoleOptions } from "../lib/useRoleOptions";
import { type UserFormValues, buildUserFormSchema } from "../lib/userFormSchema";
import type { AdminUser, CreateUserPayload, UpdateUserPayload } from "../types";

interface UserFormProps {
  user: AdminUser | null;
  variant?: "page" | "dialog";
  /** Called after a successful save. */
  onSaved: () => void;
  onCancel: () => void;
}

function toDefaultValues(user: AdminUser | null): UserFormValues {
  if (!user) {
    return {
      username: "",
      full_name: "",
      email: "",
      role: "",
      is_karyawan: true,
      auth_source: "ldap",
      temporary_password: "",
      employee_id: "",
      vendor_id: null,
      vendor_branch_id: null,
      supervisor_id: null,
      approval_level: null,
    };
  }
  return {
    username: user.username,
    full_name: user.full_name,
    email: user.email,
    role: user.role,
    is_karyawan: user.is_karyawan,
    auth_source: user.auth_source,
    temporary_password: "",
    employee_id: user.employee_id ?? "",
    vendor_id: user.vendor_id,
    vendor_branch_id: user.vendor_branch_id,
    supervisor_id: user.supervisor_id,
    approval_level: user.approval_level,
  };
}

/**
 * Create/edit form for admin Users (Req 3, 4), shared by the create page and
 * the edit dialog. Username + Auth Source are immutable once created (Req 4.2
 * -- ErrImmutableField), so both are disabled in edit mode; Password Sementara
 * only ever appears in create mode for auth_source=local (Req 3.3, 11.3a).
 * Mount a fresh instance per user (key) -- defaults are read once.
 */
export function UserForm({ user, variant = "dialog", onSaved, onCancel }: UserFormProps) {
  const mode = user ? "edit" : "create";
  const { toast } = useToast();
  const optionsQuery = useVendorOptions();
  const createMutation = useCreateUser();
  const updateMutation = useUpdateUser();

  const form = useForm<UserFormValues>({
    resolver: zodResolver(buildUserFormSchema(mode)),
    defaultValues: toDefaultValues(user),
  });

  const authSource = form.watch("auth_source");
  const role = form.watch("role");
  const vendorId = form.watch("vendor_id");
  const branchOptions = (optionsQuery.data?.branches ?? []).filter((b) => b.vendor_id === vendorId);
  // Vendor roles are managed in the User Vendor menu, never here (Req 9.2).
  const {
    options: roleOptions,
    isLoading: isRolesLoading = false,
    isError: isRolesError = false,
    refetch: refetchRoles,
  } = useRoleOptions("main", user?.role);
  // Editing a vendor user: Vendor, Cabang and Role are owned by User Vendor (Req 9.1).
  const isVendorUserEdit = mode === "edit" && user !== null && isVendorRole(user.role);
  const isPending = createMutation.isPending || updateMutation.isPending;
  const errorCount = Object.values(form.formState.errors).filter((err) =>
    Boolean(err?.message),
  ).length;

  async function onSubmit(values: UserFormValues): Promise<void> {
    try {
      if (mode === "create") {
        const payload: CreateUserPayload = {
          username: values.username,
          full_name: values.full_name,
          email: values.email,
          role: values.role,
          is_karyawan: values.is_karyawan,
          auth_source: values.auth_source,
          temporary_password:
            values.auth_source === "local" ? values.temporary_password : undefined,
          employee_id: values.employee_id,
          vendor_id: values.vendor_id,
          vendor_branch_id: values.vendor_branch_id,
          supervisor_id: values.supervisor_id,
          approval_level: values.approval_level,
        };
        await createMutation.mutateAsync(payload);
        toast({ type: "success", message: "Pengguna berhasil dibuat" });
      } else {
        if (!user) return;
        const payload: UpdateUserPayload = {
          full_name: values.full_name,
          email: values.email,
          role: values.role,
          is_karyawan: values.is_karyawan,
          employee_id: values.employee_id,
          vendor_id: values.vendor_id,
          vendor_branch_id: values.vendor_branch_id,
          supervisor_id: values.supervisor_id,
          approval_level: values.approval_level,
        };
        await updateMutation.mutateAsync({ id: user.id, payload });
        toast({ type: "success", message: "Pengguna berhasil diperbarui" });
      }
      onSaved();
    } catch (err) {
      const handled = applyServerFieldError(err, (field, error) =>
        form.setError(field as keyof UserFormValues, error),
      );
      if (!handled) {
        const message =
          err && typeof err === "object" && "message" in err
            ? String((err as { message: unknown }).message)
            : "Terjadi kesalahan yang tidak diketahui";
        toast({ type: "error", message });
      }
      // Form stays mounted either way so the operator can see/fix the error.
    }
  }

  return (
    <form onSubmit={form.handleSubmit(onSubmit)} className="flex flex-col gap-4">
      {form.formState.submitCount > 0 && errorCount > 0 && (
        <div
          role="alert"
          className="flex items-start gap-2.5 rounded-[var(--radius-md)] border border-[var(--danger-fg)] bg-[var(--n-50)] px-3 py-2.5 text-xs text-[var(--danger-fg)]"
        >
          <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <p className="font-medium">
            Periksa kembali isian formulir ({errorCount} kolom perlu diperbaiki).
          </p>
        </div>
      )}

      {mode === "create" ? (
        <>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field
              label="Nama Pengguna"
              error={form.formState.errors.username?.message}
              hint="Sesuai username direktori LDAP."
              hintId="user-form-username-hint"
              errorId="user-form-username-err"
            >
              <input
                {...form.register("username")}
                aria-invalid={Boolean(form.formState.errors.username)}
                aria-describedby={
                  form.formState.errors.username
                    ? "user-form-username-err"
                    : "user-form-username-hint"
                }
                className={`${inputClass} font-mono`}
              />
            </Field>

            <Field
              label="Employee ID"
              error={form.formState.errors.employee_id?.message}
              hint="Nomor Induk Pegawai (NIP)."
              hintId="user-form-employee-id-hint"
              errorId="user-form-employee-id-err"
            >
              <input
                {...form.register("employee_id")}
                aria-invalid={Boolean(form.formState.errors.employee_id)}
                aria-describedby={
                  form.formState.errors.employee_id
                    ? "user-form-employee-id-err"
                    : "user-form-employee-id-hint"
                }
                className={`${inputClass} font-mono`}
              />
            </Field>
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field label="Nama Lengkap" error={form.formState.errors.full_name?.message}>
              <input
                {...form.register("full_name")}
                aria-invalid={Boolean(form.formState.errors.full_name)}
                className={inputClass}
              />
            </Field>

            <Field label="Email" error={form.formState.errors.email?.message}>
              <input
                type="email"
                autoComplete="off"
                {...form.register("email")}
                aria-invalid={Boolean(form.formState.errors.email)}
                className={inputClass}
              />
            </Field>
          </div>
        </>
      ) : (
        <>
          <Field label="Nama Pengguna" error={form.formState.errors.username?.message}>
            <input
              {...form.register("username")}
              disabled
              aria-invalid={Boolean(form.formState.errors.username)}
              className={`${inputClass} font-mono`}
            />
          </Field>

          <Field label="Nama Lengkap" error={form.formState.errors.full_name?.message}>
            <input
              {...form.register("full_name")}
              aria-invalid={Boolean(form.formState.errors.full_name)}
              className={inputClass}
            />
          </Field>

          <Field label="Email" error={form.formState.errors.email?.message}>
            <input
              type="email"
              autoComplete="off"
              {...form.register("email")}
              aria-invalid={Boolean(form.formState.errors.email)}
              className={inputClass}
            />
          </Field>
        </>
      )}

      {!isVendorUserEdit && (
        <div className="flex flex-col gap-1">
          <Field
            label="Role"
            error={form.formState.errors.role?.message}
            hint={
              isRolesLoading
                ? "Memuat daftar role…"
                : !isRolesError && roleOptions.length === 0
                  ? "Belum ada role portal internal yang tersedia."
                  : undefined
            }
          >
            <select
              {...form.register("role")}
              disabled={isRolesLoading}
              aria-invalid={Boolean(form.formState.errors.role)}
              className={inputClass}
            >
              <option value="">Pilih role</option>
              {roleOptions.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </select>
          </Field>
          {isRolesError && (
            <div
              role="alert"
              className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius-md)] border border-[var(--danger-fg)] bg-[var(--n-50)] px-3 py-2 text-xs text-[var(--danger-fg)]"
            >
              <span>Gagal memuat daftar role</span>
              <Button type="button" variant="secondary" onClick={() => void refetchRoles?.()}>
                Coba lagi
              </Button>
            </div>
          )}
        </div>
      )}

      {mode === "create" ? (
        // Local accounts are vendor users, created only in User Vendor (vendor-user-registration R9.2/9.3).
        <p className="rounded-[var(--radius-md)] border border-[var(--n-200)] bg-[var(--n-50)] px-3 py-2.5 text-xs text-[var(--n-600)]">
          Pengguna baru memakai login LDAP (internal). Akun vendor dibuat di menu{" "}
          <a
            href="/settings/admin/vendor-users"
            className="font-medium text-[var(--red-600)] underline underline-offset-2 focus-visible:ring-2 focus-visible:ring-[var(--red-100)]"
          >
            User Vendor
          </a>
          .
        </p>
      ) : (
        <Field label="Auth Source">
          <select {...form.register("auth_source")} disabled className={inputClass}>
            <option value="ldap">LDAP (internal)</option>
            <option value="local">Local (vendor)</option>
          </select>
        </Field>
      )}

      {mode === "create" && authSource === "local" && (
        <Field
          label="Password Sementara"
          error={form.formState.errors.temporary_password?.message}
          hint="Pengguna akan diminta mengganti password ini saat login pertama."
        >
          <input
            type="password"
            autoComplete="new-password"
            {...form.register("temporary_password")}
            aria-invalid={Boolean(form.formState.errors.temporary_password)}
            className={inputClass}
          />
        </Field>
      )}

      {authSource === "local" && !isVendorUserEdit && (
        <Field label="Vendor" error={form.formState.errors.vendor_id?.message}>
          <Controller
            control={form.control}
            name="vendor_id"
            render={({ field }) => (
              <select
                value={field.value ?? ""}
                onChange={(e) => {
                  field.onChange(e.target.value ? Number(e.target.value) : null);
                  // Cabang milik vendor lama tidak berlaku lagi (Req 2.10).
                  form.setValue("vendor_branch_id", null);
                }}
                aria-invalid={Boolean(form.formState.errors.vendor_id)}
                className={inputClass}
              >
                <option value="">Pilih vendor</option>
                {(optionsQuery.data?.vendors ?? []).map((v) => (
                  <option key={v.id} value={v.id}>
                    {v.name}
                  </option>
                ))}
              </select>
            )}
          />
        </Field>
      )}

      {isVendorRole(role) && !isVendorUserEdit && (
        <Field
          label="Cabang"
          error={form.formState.errors.vendor_branch_id?.message}
          hint="Pilih 'Semua cabang' agar akun melihat pihak di seluruh cabang vendor."
        >
          <Controller
            control={form.control}
            name="vendor_branch_id"
            render={({ field }) => (
              <select
                value={field.value ?? ""}
                onChange={(e) => field.onChange(e.target.value ? Number(e.target.value) : null)}
                disabled={vendorId === null}
                aria-invalid={Boolean(form.formState.errors.vendor_branch_id)}
                className={inputClass}
              >
                <option value="">Semua cabang</option>
                {branchOptions.map((b) => (
                  <option key={b.id} value={b.id}>
                    {b.branch_name} ({b.branch_code})
                  </option>
                ))}
              </select>
            )}
          />
        </Field>
      )}

      {mode === "edit" && (
        <Field label="Employee ID" error={form.formState.errors.employee_id?.message}>
          <input
            {...form.register("employee_id")}
            aria-invalid={Boolean(form.formState.errors.employee_id)}
            className={`${inputClass} font-mono`}
          />
        </Field>
      )}

      <label className="flex min-h-[44px] items-center gap-2 text-sm text-[var(--n-700)]">
        <input
          type="checkbox"
          {...form.register("is_karyawan")}
          className="h-4 w-4 accent-[var(--red-500)]"
        />
        <span>Karyawan internal</span>
        <span className="text-xs text-[var(--n-500)]">(Pegawai tetap/kontrak bank)</span>
      </label>

      {variant === "page" ? (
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
              Simpan
            </Button>
          </div>
        </div>
      ) : (
        <div className="flex justify-end gap-3 pt-2">
          <Button type="button" variant="secondary" disabled={isPending} onClick={onCancel}>
            Batal
          </Button>
          <Button type="submit" disabled={isPending}>
            Simpan
          </Button>
        </div>
      )}
    </form>
  );
}

const inputClass =
  "min-h-[44px] rounded-[var(--radius-md)] border border-[var(--n-300)] bg-[var(--n-0)] px-3 text-sm text-[var(--n-800)] outline-none focus-visible:border-[var(--red-400)] focus-visible:ring-2 focus-visible:ring-[var(--red-100)] disabled:bg-[var(--n-100)] disabled:text-[var(--n-500)] aria-[invalid=true]:border-[var(--danger-fg)]";

function Field({
  label,
  error,
  hint,
  hintId,
  errorId,
  children,
}: {
  label: string;
  error?: string;
  hint?: string;
  hintId?: string;
  errorId?: string;
  children: React.ReactNode;
}) {
  return (
    <div className="flex flex-col gap-1">
      {/* biome-ignore lint/a11y/noLabelWithoutControl: the input/select arrives via children, so the label does wrap it (field name = accessible label) */}
      <label className="flex flex-col gap-1">
        <span className="text-sm font-medium text-[var(--n-800)]">{label}</span>
        {children}
      </label>
      {hint && !error && (
        <span id={hintId} className="text-xs text-[var(--n-500)]">
          {hint}
        </span>
      )}
      {error && (
        <span id={errorId} className="text-xs text-[var(--danger-fg)]">
          {error}
        </span>
      )}
    </div>
  );
}
