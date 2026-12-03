import { Button } from "@/components/ui/Button";
import { ConfirmActionDialog } from "@/components/ui/ConfirmActionDialog";
import { EmptyState } from "@/components/ui/EmptyState";
import { PageHeader } from "@/components/ui/PageHeader";
import type { ApiError } from "@/lib/api/client";
import { useToast } from "@/lib/hooks/useToast";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { AlertCircle } from "lucide-react";
import { useEffect, useState } from "react";
import {
  disableVendorUser,
  enableVendorUser,
  getVendorUserOptions,
  listVendorUsers,
  resetVendorUserPassword,
} from "../api";
import type { VendorUser, VendorUserStatus } from "../types";
import { TemporaryPasswordDialog } from "./TemporaryPasswordDialog";
import { VendorUserFilterBar, type VendorUsersUrlParams } from "./VendorUserFilterBar";
import { type VendorUserAction, VendorUsersTable } from "./VendorUsersTable";

const SEARCH_DEBOUNCE_MS = 300;
const DEFAULT_PAGE_SIZE = 25;
const STATUSES: VendorUserStatus[] = ["active", "inactive", "all"];

const ACTION_COPY: Record<
  VendorUserAction,
  { title: string; confirmLabel: string; message: (username: string) => string }
> = {
  reset: {
    title: "Reset Password",
    confirmLabel: "Reset password",
    message: (u) =>
      `Reset password "${u}"? Password lama tidak berlaku lagi dan password sementara baru ditampilkan satu kali.`,
  },
  disable: {
    title: "Nonaktifkan User Vendor",
    confirmLabel: "Nonaktifkan",
    message: (u) => `Nonaktifkan akun "${u}"? User tidak bisa login sampai diaktifkan kembali.`,
  },
  enable: {
    title: "Aktifkan User Vendor",
    confirmLabel: "Aktifkan",
    message: (u) => `Aktifkan kembali akun "${u}"?`,
  },
};

/** Resolves with the new temporary password for "reset", otherwise null. */
async function runAction(action: VendorUserAction, id: number): Promise<string | null> {
  if (action === "reset") return resetVendorUserPassword(id);
  await (action === "disable" ? disableVendorUser(id) : enableVendorUser(id));
  return null;
}

function num(v: unknown): number | undefined {
  return typeof v === "number" ? v : undefined;
}

function parseParams(raw: Record<string, unknown>): VendorUsersUrlParams {
  return {
    page: num(raw.page) ?? 1,
    page_size: num(raw.page_size) ?? DEFAULT_PAGE_SIZE,
    status: STATUSES.includes(raw.status as VendorUserStatus)
      ? (raw.status as VendorUserStatus)
      : "active",
    vendor_id: num(raw.vendor_id),
    vendor_branch_id: num(raw.vendor_branch_id),
    q: typeof raw.q === "string" ? raw.q : "",
  };
}

/** Defaults are omitted so links stay short and shareable. */
function toSearch(p: VendorUsersUrlParams): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  if (p.page !== 1) out.page = p.page;
  if (p.page_size !== DEFAULT_PAGE_SIZE) out.page_size = p.page_size;
  if (p.status !== "active") out.status = p.status;
  if (p.vendor_id !== undefined) out.vendor_id = p.vendor_id;
  if (p.vendor_branch_id !== undefined) out.vendor_branch_id = p.vendor_branch_id;
  if (p.q !== "") out.q = p.q;
  return out;
}

/** User Vendor list (Req 2.1-2.3): filters in the query string, four UI states, pagination. */
export function VendorUsersPage() {
  const raw = useSearch({ strict: false }) as Record<string, unknown>;
  const navigate = useNavigate();
  const params = parseParams(raw);

  const [searchInput, setSearchInput] = useState(params.q);
  useEffect(() => setSearchInput(params.q), [params.q]);
  // biome-ignore lint/correctness/useExhaustiveDependencies: params is re-derived each render; only the typed text should trigger navigation
  useEffect(() => {
    if (searchInput === params.q) return;
    const timer = setTimeout(
      () =>
        navigate({ to: ".", search: toSearch({ ...params, q: searchInput, page: 1 }) as never }),
      SEARCH_DEBOUNCE_MS,
    );
    return () => clearTimeout(timer);
  }, [searchInput]);

  function setParams(partial: Partial<VendorUsersUrlParams>): void {
    navigate({ to: ".", search: toSearch({ ...params, ...partial }) as never });
  }

  const listQuery = useQuery({
    queryKey: ["admin-vendor-users", "list", params],
    queryFn: () =>
      listVendorUsers({
        page: params.page,
        page_size: params.page_size,
        status: params.status,
        vendor_id: params.vendor_id,
        vendor_branch_id: params.vendor_branch_id,
        q: params.q || undefined,
      }),
  });
  const optionsQuery = useQuery({
    queryKey: ["admin-vendor-users", "options", params.vendor_id],
    queryFn: () => getVendorUserOptions(params.vendor_id),
    placeholderData: (prev) => prev,
    staleTime: 5 * 60_000,
  });

  const { toast } = useToast();
  const queryClient = useQueryClient();
  const [pending, setPending] = useState<{ action: VendorUserAction; user: VendorUser } | null>(
    null,
  );
  // Local state only: the temporary password dies with the dialog (R3.4).
  const [secret, setSecret] = useState<{ username: string; password: string } | null>(null);
  const actionMutation = useMutation<
    string | null,
    ApiError,
    { action: VendorUserAction; id: number }
  >({
    mutationFn: ({ action, id }) => runAction(action, id),
    gcTime: 0,
  });

  async function confirmAction(): Promise<void> {
    if (!pending) return;
    const { action, user } = pending;
    try {
      const password = await actionMutation.mutateAsync({ action, id: user.id });
      actionMutation.reset(); // drop the temporary password from the mutation cache
      setPending(null);
      if (password !== null) {
        setSecret({ username: user.username, password });
      } else {
        const done = action === "disable" ? "dinonaktifkan" : "diaktifkan";
        toast({ type: "success", message: `User "${user.username}" ${done}` });
      }
      void queryClient.invalidateQueries({ queryKey: ["admin-vendor-users"] });
    } catch (err) {
      setPending(null);
      toast({ type: "error", message: (err as ApiError).message });
    }
  }

  const users = listQuery.data?.items ?? [];
  const total = listQuery.data?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / params.page_size));
  const hasFilter = params.q !== "" || params.vendor_id !== undefined || params.status !== "active";
  const goCreate = () => navigate({ to: "/settings/admin/vendor-users/new" });

  return (
    <div className="flex flex-col gap-6 p-6">
      <PageHeader
        breadcrumbs={[
          { label: "Pengaturan", to: "/settings", ariaLabel: "Kembali ke Pengaturan" },
          { label: "User Vendor" },
        ]}
        title="User Vendor"
        actions={<Button onClick={goCreate}>Daftarkan User Vendor</Button>}
      />

      <VendorUserFilterBar
        params={params}
        searchInput={searchInput}
        options={optionsQuery.data}
        onSearchInputChange={setSearchInput}
        onParamsChange={setParams}
      />

      {listQuery.isLoading && (
        <div
          className="flex flex-col gap-2"
          aria-busy="true"
          aria-label="Memuat daftar user vendor"
        >
          {["a", "b", "c", "d", "e"].map((k) => (
            <div key={k} className="h-10 w-full animate-pulse rounded bg-[var(--n-200)]" />
          ))}
        </div>
      )}

      {listQuery.isError && (
        <div role="alert" className="flex flex-col items-center gap-3 py-12">
          <AlertCircle className="h-10 w-10 text-[var(--danger-fg)]" aria-hidden="true" />
          <p className="text-sm text-[var(--n-700)]">Gagal memuat daftar user vendor</p>
          <Button variant="secondary" onClick={() => listQuery.refetch()}>
            Coba Lagi
          </Button>
        </div>
      )}

      {listQuery.isSuccess && users.length === 0 && (
        <div className="flex flex-col items-center gap-3">
          <EmptyState
            message={
              hasFilter
                ? "Tidak ada user vendor yang sesuai dengan filter saat ini"
                : "Belum ada user vendor"
            }
          />
          {!hasFilter && <Button onClick={goCreate}>Daftarkan User Vendor</Button>}
        </div>
      )}

      {listQuery.isSuccess && users.length > 0 && (
        <VendorUsersTable users={users} onAction={(action, user) => setPending({ action, user })} />
      )}

      {listQuery.isSuccess && (
        <div className="flex flex-wrap items-center justify-between gap-4 text-sm text-[var(--n-600)]">
          <span aria-live="polite">
            Halaman {params.page} dari {totalPages} ({total} user)
          </span>
          <div className="flex items-center gap-2">
            <Button
              variant="secondary"
              disabled={params.page <= 1}
              onClick={() => setParams({ page: params.page - 1 })}
            >
              Sebelumnya
            </Button>
            <Button
              variant="secondary"
              disabled={params.page >= totalPages}
              onClick={() => setParams({ page: params.page + 1 })}
            >
              Berikutnya
            </Button>
          </div>
        </div>
      )}

      {pending && (
        <ConfirmActionDialog
          open
          title={ACTION_COPY[pending.action].title}
          message={ACTION_COPY[pending.action].message(pending.user.username)}
          confirmLabel={ACTION_COPY[pending.action].confirmLabel}
          isPending={actionMutation.isPending}
          onConfirm={() => void confirmAction()}
          // Closing mid-request would hide the outcome (and a new password).
          onClose={() => {
            if (!actionMutation.isPending) setPending(null);
          }}
        />
      )}
      {secret && (
        <TemporaryPasswordDialog
          username={secret.username}
          password={secret.password}
          onClose={() => setSecret(null)}
        />
      )}
    </div>
  );
}
