import { SettingsBreadcrumb } from "@/components/ui/SettingsBreadcrumb";
import { useNavigate } from "@tanstack/react-router";
import { useEffect } from "react";
import { UserForm } from "./UserForm";

/** Tambah Pengguna on its own page (small-works 2026-11-20); edit stays a dialog. */
export function CreateUserPage() {
  const navigate = useNavigate();
  const backToList = () => navigate({ to: "/settings/admin/users" });

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        backToList();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  });

  return (
    <div className="flex flex-col gap-6 p-6">
      <div className="mx-auto flex w-full max-w-xl flex-col gap-3">
        <SettingsBreadcrumb
          items={[
            { label: "Pengaturan", to: "/settings" },
            {
              label: "Manajemen Pengguna",
              to: "/settings/admin/users",
              ariaLabel: "Kembali ke Manajemen Pengguna",
            },
            { label: "Tambah Pengguna" },
          ]}
        />
        <div className="overflow-hidden rounded-[var(--radius-lg)] border border-[var(--n-200)] bg-[var(--n-0)]">
          <div className="flex items-start justify-between gap-4 border-b border-[var(--n-200)] px-6 py-5">
            <div>
              <h1 className="text-xl font-bold tracking-tight text-[var(--n-900)]">
                Tambah Pengguna
              </h1>
              <p className="mt-1 text-xs text-[var(--n-600)]">
                Akun pegawai internal memakai autentikasi direktori LDAP.
              </p>
            </div>
            <span className="shrink-0 rounded-[var(--radius-sm)] border border-[var(--n-200)] bg-[var(--n-50)] px-2.5 py-1 font-mono text-xs font-medium text-[var(--n-700)]">
              Auth: LDAP
            </span>
          </div>
          <div className="p-6">
            <UserForm user={null} variant="page" onSaved={backToList} onCancel={backToList} />
          </div>
        </div>
      </div>
    </div>
  );
}
