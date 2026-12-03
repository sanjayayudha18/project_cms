import { Badge } from "@/components/ui/Badge";
import { PageHeader } from "@/components/ui/PageHeader";
import { CheckCircle, XCircle } from "lucide-react";
import type { AdminVendor } from "../types";
import { SummaryStrip } from "./SummaryStrip";

export function VendorHeader({
  vendor,
  vendorId,
  showSummary = true,
}: {
  vendor: AdminVendor | undefined;
  vendorId: number;
  /** false for ATM-SPV: the summary reads branches/PICs/prices it may not access. */
  showSummary?: boolean;
}) {
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-start gap-4">
        {vendor && (
          <div className="flex h-12 min-w-12 items-center justify-center rounded-lg bg-[var(--n-900)] px-3 text-sm font-bold tabular-nums text-[var(--red-500)]">
            {vendor.code}
          </div>
        )}
        <div className="flex-1">
          <PageHeader
            breadcrumbs={[
              { label: "Pengaturan", to: "/settings" },
              {
                label: "Daftar Vendor",
                to: "/settings/admin/vendors",
                search: {},
                ariaLabel: "Kembali ke daftar",
              },
              { label: vendor ? vendor.code : `Vendor #${vendorId}` },
            ]}
            title={vendor ? `${vendor.code} · ${vendor.name}` : "Detail Vendor"}
            description={vendor?.legal_name}
          />
        </div>
        {vendor && (
          <div className="pt-1">
            {vendor.is_active ? (
              <Badge variant="success" icon={CheckCircle} label="Aktif" />
            ) : (
              <Badge variant="danger" icon={XCircle} label="Nonaktif" />
            )}
          </div>
        )}
      </div>

      {showSummary && <SummaryStrip vendorId={vendorId} />}
    </div>
  );
}
