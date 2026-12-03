import { Button } from "@/components/ui/Button";
import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useState } from "react";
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

  const goToList = () => void navigate({ to: LIST_PATH });
  const failed = optionsQuery.isError || userQuery.isError;
  const loading = optionsQuery.isPending || (isEdit && userQuery.isPending);

  return (
    <main className="flex flex-col gap-4 p-6">
      <h1 className="text-xl font-semibold text-[var(--n-800)]">
        {isEdit ? "Ubah User Vendor" : "Tambah User Vendor"}
      </h1>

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
