import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { DataTable } from "@/components/ui/DataTable";
import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { AlertTriangle, CheckCircle, XCircle } from "lucide-react";
import type { VendorUser } from "../types";

export type VendorUserAction = "reset" | "disable" | "enable";

const baseColumns: ColumnDef<VendorUser, unknown>[] = [
  { accessorKey: "username", header: "Username" },
  { accessorKey: "full_name", header: "Nama" },
  { id: "vendor", header: "Vendor", cell: ({ row }) => row.original.vendor?.name ?? "-" },
  {
    id: "branch",
    header: "Cabang",
    cell: ({ row }) => row.original.branch?.name ?? "Semua cabang",
  },
  {
    id: "role",
    header: "Role",
    cell: ({ row }) => <Badge variant="neutral" label={row.original.role} />,
  },
  {
    id: "scope",
    header: "Cakupan vault",
    cell: ({ row }) => (
      <div className="flex flex-col items-start gap-1">
        <span>{row.original.scope_summary}</span>
        {row.original.assignment_invalid && (
          <span title="Semua vault yang ditugaskan sudah tidak berlaku (nonaktif atau pindah cabang). User ini belum bisa mengunggah DSR.">
            <Badge variant="warning" icon={AlertTriangle} label="Vault tidak berlaku" />
          </span>
        )}
      </div>
    ),
  },
  {
    id: "status",
    header: "Status",
    cell: ({ row }) =>
      row.original.is_active ? (
        <Badge variant="success" icon={CheckCircle} label="Aktif" />
      ) : (
        <Badge variant="danger" icon={XCircle} label="Nonaktif" />
      ),
  },
];

function actionsColumn(
  onAction: (action: VendorUserAction, user: VendorUser) => void,
): ColumnDef<VendorUser, unknown> {
  return {
    id: "actions",
    header: "Aksi",
    meta: { align: "right" },
    cell: ({ row }) => {
      const user = row.original;
      // Hidden suffix tells each row's controls apart for screen readers.
      const who = <span className="sr-only"> {user.username}</span>;
      return (
        <div className="flex items-center justify-end gap-2">
          <Link
            to="/settings/admin/vendor-users/$id"
            params={{ id: String(user.id) }}
            className="inline-flex min-h-[44px] items-center px-2 text-sm font-medium text-[var(--red-600)] underline underline-offset-2 focus-visible:ring-2 focus-visible:ring-[var(--red-100)]"
          >
            Ubah{who}
          </Link>
          <Button
            variant="secondary"
            className="whitespace-nowrap"
            onClick={() => onAction("reset", user)}
          >
            Reset password{who}
          </Button>
          {user.is_active ? (
            <Button variant="danger" onClick={() => onAction("disable", user)}>
              Nonaktifkan{who}
            </Button>
          ) : (
            <Button variant="secondary" onClick={() => onAction("enable", user)}>
              Aktifkan{who}
            </Button>
          )}
        </div>
      );
    },
  };
}

/** Vendor users table (Req 2.1-2.3) with per-row actions (Req 5.1). */
export function VendorUsersTable({
  users,
  onAction,
}: {
  users: VendorUser[];
  onAction: (action: VendorUserAction, user: VendorUser) => void;
}) {
  return (
    <DataTable
      data={users}
      columns={[...baseColumns, actionsColumn(onAction)]}
      emptyMessage="Tidak ada user vendor yang sesuai dengan filter saat ini"
    />
  );
}
