import { Button } from "@/components/ui/Button";
import { SettingsBreadcrumb } from "@/components/ui/SettingsBreadcrumb";
import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useCallback, useEffect, useState } from "react";
import { getVendorUser, getVendorUserOptions } from "../api";
import type { VendorUserCreated } from "../types";
import { TemporaryPasswordDialog } from "./TemporaryPasswordDialog";
import { VendorUserForm } from "./VendorUserForm";

const LIST_PATH = "/settings/admin/vendor-users";

/** New/edit page for vendor users. `id` set = edit mode. */
export function VendorUserFormPage({ id }: { id?: number }) {
  const navigate = useNavigate();
  const isEdit = id !== undefined;
  // Local state only: the temporary password dies with the dialog (R3.4).
  const [created, setCreated] = useState<VendorUserCreated | null>(null);
  const optionsQuery = useQuery({
    queryKey: ["admin-vendor-users", "options"],
    queryFn: () => getVendorUserOptions(),
  });
  const userQuery = useQuery({
    queryKey: ["admin-vendor-users", "detail", id],
    queryFn: () => getVendorUser(id as number),
    enabled: isEdit,
  });

  const goToList = useCallback(() => {
    void navigate({ to: LIST_PATH });
  }, [navigate]);

  useEffect(() => {
    if (created) return;
    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        goToList();
      }
    }
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [created, goToList]);

  const failed = optionsQuery.isError || userQuery.isError;
  const loading = optionsQuery.isPending || (isEdit && userQuery.isPending);
  const pageTitle = isEdit ? "Ubah User Vendor" : "Tambah User Vendor";

  return (
    <main className="flex flex-col gap-6 p-6">
      <div className="mx-auto flex w-full max-w-2xl flex-col gap-3">
        <SettingsBreadcrumb
          items={[
            { label: "Pengaturan", to: "/settings" },
            { label: "User Vendor", to: LIST_PATH },
            { label: pageTitle },
          ]}
        />

        <div className="overflow-hidden rounded-[var(--radius-lg)] border border-[var(--n-200)] bg-[var(--n-0)]">
          <div className="flex items-start justify-between gap-4 border-b border-[var(--n-200)] px-6 py-5">
            <div>
              <h1 className="text-xl font-bold tracking-tight text-[var(--n-900)]">{pageTitle}</h1>
              <p className="mt-1 text-xs text-[var(--n-600)]">
                Kelola akun lokal khusus pengguna portal vendor beserta cakupan cabang dan khazanah
                (vault).
              </p>
            </div>
            <span className="shrink-0 rounded-[var(--radius-sm)] border border-[var(--n-200)] bg-[var(--n-50)] px-2.5 py-1 font-mono text-xs font-medium text-[var(--n-700)]">
              Auth: Local
            </span>
          </div>

          <div className="p-6">
            {loading && !failed && <output className="text-sm text-[var(--n-600)]">Memuat…</output>}
            {failed && (
              <div
                role="alert"
                className="flex flex-col items-start gap-3 text-sm text-[var(--danger-fg)]"
              >
                <p>Data tidak dapat dimuat.</p>
                <Button
                  variant="secondary"
                  onClick={() => {
                    void optionsQuery.refetch();
                    if (isEdit) void userQuery.refetch();
                  }}
                >
                  Coba lagi
                </Button>
              </div>
            )}
            {optionsQuery.data && (!isEdit || userQuery.data) && (
              <VendorUserForm
                key={userQuery.data?.id ?? "new"}
                user={userQuery.data ?? null}
                options={optionsQuery.data}
                onCreated={setCreated}
                onUpdated={goToList}
                onCancel={goToList}
              />
            )}
          </div>
        </div>
      </div>

      {created && (
        <TemporaryPasswordDialog
          username={created.user.username}
          password={created.temporary_password}
          onClose={() => {
            setCreated(null);
            goToList();
          }}
        />
      )}
    </main>
  );
}
