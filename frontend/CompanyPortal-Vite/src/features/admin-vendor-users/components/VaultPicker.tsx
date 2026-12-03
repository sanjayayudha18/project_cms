import { useId, useState } from "react";
import type { VendorUserOptions, VendorUserVaultMode } from "../types";

type VaultOption = VendorUserOptions["vaults"][number];

/** Search box appears above this many vaults (design: "dengan pencarian bila lebih dari 8"). */
const SEARCH_THRESHOLD = 8;

interface VaultPickerProps {
  /** Vaults of the chosen branch; ignored while `hasBranch` is false. */
  vaults: VaultOption[];
  hasBranch: boolean;
  mode: VendorUserVaultMode;
  selectedIds: number[];
  onModeChange: (mode: VendorUserVaultMode) => void;
  onSelectedChange: (ids: number[]) => void;
  /** Inline note shown after a branch change cleared the selection (R4.2). */
  resetNote: boolean;
  error?: string;
  /** DOM id of the first focusable control, used by the error summary links. */
  fieldId: string;
}

/**
 * Vault scope fieldset: radio "Semua vault cabang" / "Pilih vault tertentu" plus a checkbox list.
 * With no branch the user manages every vault of the vendor, so only an explanation shows (R3.7).
 */
export function VaultPicker({
  vaults,
  hasBranch,
  mode,
  selectedIds,
  onModeChange,
  onSelectedChange,
  resetNote,
  error,
  fieldId,
}: VaultPickerProps) {
  const uid = useId();
  const [query, setQuery] = useState("");
  const errorId = `${fieldId}-error`;
  const noteId = `${uid}-note`;
  const showSearch = vaults.length > SEARCH_THRESHOLD;
  const q = query.trim().toLowerCase();
  const visible = q
    ? vaults.filter((v) => `${v.vault_name} ${v.vault_code}`.toLowerCase().includes(q))
    : vaults;

  function toggle(id: number, checked: boolean): void {
    onSelectedChange(checked ? [...selectedIds, id] : selectedIds.filter((x) => x !== id));
  }

  return (
    <fieldset
      className="flex flex-col gap-2 rounded-[var(--radius-md)] border border-[var(--n-200)] p-3"
      aria-describedby={error ? errorId : resetNote ? noteId : undefined}
    >
      <legend className="px-1 text-xs font-medium uppercase tracking-wider text-[var(--n-600)]">
        Vault yang diurus
      </legend>

      {!hasBranch ? (
        <p id={fieldId} tabIndex={-1} className="text-sm text-[var(--n-600)]">
          Tanpa cabang: user mengurus semua vault vendor.
        </p>
      ) : (
        <>
          <label className="flex min-h-[44px] items-center gap-2 text-sm text-[var(--n-700)]">
            <input
              type="radio"
              id={fieldId}
              name={`${uid}-mode`}
              checked={mode === "branch_all"}
              onChange={() => onModeChange("branch_all")}
              className="h-4 w-4"
            />
            Semua vault cabang
          </label>
          <label className="flex min-h-[44px] items-center gap-2 text-sm text-[var(--n-700)]">
            <input
              type="radio"
              name={`${uid}-mode`}
              checked={mode === "selected"}
              onChange={() => onModeChange("selected")}
              className="h-4 w-4"
            />
            Pilih vault tertentu
          </label>

          {mode === "selected" && (
            <div className="flex flex-col gap-2 pl-6">
              {showSearch && (
                <>
                  <label htmlFor={`${uid}-search`} className="text-xs text-[var(--n-600)]">
                    Cari vault
                  </label>
                  <input
                    id={`${uid}-search`}
                    type="search"
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                    className="min-h-[44px] rounded-[var(--radius-md)] border border-[var(--n-300)] bg-[var(--n-0)] px-3 text-sm outline-none focus-visible:border-[var(--red-400)] focus-visible:ring-2 focus-visible:ring-[var(--red-100)]"
                  />
                </>
              )}
              {vaults.length === 0 ? (
                <p className="text-sm text-[var(--n-600)]">Cabang ini belum punya vault aktif.</p>
              ) : (
                <ul className="flex max-h-60 flex-col overflow-y-auto" aria-label="Daftar vault">
                  {visible.map((v) => (
                    <li key={v.id}>
                      <label className="flex min-h-[44px] items-center gap-2 text-sm text-[var(--n-700)]">
                        <input
                          type="checkbox"
                          checked={selectedIds.includes(v.id)}
                          onChange={(e) => toggle(v.id, e.target.checked)}
                          className="h-4 w-4"
                        />
                        {v.vault_name} <span className="text-[var(--n-500)]">({v.vault_code})</span>
                      </label>
                    </li>
                  ))}
                  {visible.length === 0 && (
                    <li className="text-sm text-[var(--n-600)]">Tidak ada vault yang cocok.</li>
                  )}
                </ul>
              )}
              <p className="text-xs text-[var(--n-500)]" aria-live="polite">
                {selectedIds.length} vault dipilih
              </p>
            </div>
          )}
        </>
      )}

      {resetNote && (
        <output id={noteId} className="text-xs text-[var(--n-600)]">
          Pilihan vault direset karena cabang berubah.
        </output>
      )}
      {error && (
        <p id={errorId} className="text-xs text-[var(--danger-fg)]">
          {error}
        </p>
      )}
    </fieldset>
  );
}
