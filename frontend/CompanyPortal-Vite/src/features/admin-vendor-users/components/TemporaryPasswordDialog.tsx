import { Button } from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";
import { AlertTriangle, Copy } from "lucide-react";
import { useState } from "react";

interface TemporaryPasswordDialogProps {
  username: string;
  /** One-time value: the caller keeps it in local state only and drops it in `onClose` (R3.4). */
  password: string;
  onClose: () => void;
}

// Stable reference: Dialog re-runs its focus effect when onClose changes.
const ignoreDismiss = () => {};

/** Shown once after create or reset; closes only through its own button. Mount only while open. */
export function TemporaryPasswordDialog({
  username,
  password,
  onClose,
}: TemporaryPasswordDialogProps) {
  const [copyStatus, setCopyStatus] = useState("");
  const groups = password.match(/.{1,4}/g) ?? [];

  async function copy(): Promise<void> {
    try {
      // clipboard is undefined outside secure contexts; that lands in catch too.
      await navigator.clipboard.writeText(password);
      setCopyStatus("Password tersalin");
    } catch {
      setCopyStatus("Gagal menyalin. Pilih password lalu salin manual.");
    }
  }

  return (
    <Dialog open dismissible={false} onClose={ignoreDismiss} title="Password sementara">
      <div className="flex flex-col gap-4 text-sm text-[var(--n-700)]">
        <p>
          Username: <strong className="text-[var(--n-900)]">{username}</strong>
        </p>
        <div className="flex flex-wrap items-center gap-3">
          {/* Group spacing is CSS only, so a manual selection copies no spaces. */}
          <code className="flex flex-1 select-all flex-wrap gap-x-2 rounded-[var(--radius-md)] border border-[var(--n-300)] bg-[var(--n-100)] px-3 py-2 font-mono text-lg text-[var(--n-900)]">
            {groups.map((group, i) => (
              // biome-ignore lint/suspicious/noArrayIndexKey: static chunks of one string, never reordered
              <span key={i}>{group}</span>
            ))}
          </code>
          <Button variant="secondary" className="gap-2" onClick={() => void copy()}>
            <Copy className="size-4" aria-hidden="true" />
            Salin
          </Button>
        </div>
        <p aria-live="polite" className="min-h-5 text-[var(--n-600)]">
          {copyStatus}
        </p>
        <p className="flex items-start gap-2 font-medium text-[var(--n-900)]">
          <AlertTriangle
            className="mt-0.5 size-4 shrink-0 text-[var(--danger-fg)]"
            aria-hidden="true"
          />
          Password ini hanya ditampilkan sekali. Simpan sebelum menutup dialog; user wajib
          menggantinya saat login pertama.
        </p>
        <div className="flex justify-end">
          <Button onClick={onClose}>Saya sudah menyimpan password</Button>
        </div>
      </div>
    </Dialog>
  );
}
