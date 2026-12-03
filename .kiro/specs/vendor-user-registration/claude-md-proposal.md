# Usulan perubahan CLAUDE.md — vendor-user-registration (task 10)

> Status: draft, **menunggu tinjauan user**. Tidak ditempel ke `.claude/CLAUDE.md` oleh AI. User menempel dan commit sendiri.
> Sumber fakta: `requirements.md` (D1–D12), `design.md` (DD1, DD2, deviasi GR#3, hard delete), `backend/migrations/049_vendor_user_vaults.sql`.

## 1. Sec 3 — DB logical groups

**Letak:** di daftar `### DB logical groups`, tambahkan bullet baru tepat setelah bullet `*   **Auth**: \`roles\`, \`users\` ...` (sebelum bullet `Auth/Core — Role Management`).

**Teks (siap tempel):**

```
*   **Auth/Vendor — vault per user vendor** (migration `049`, `.kiro/specs/vendor-user-registration/`, applied to dev): `user_vendor_vaults` (link table, tanpa soft-delete; baris dihapus saat assignment diganti; FK komposit `(user_id, vendor_branch_id)` → `users (id, vendor_branch_id)`; unik `(user_id, vendor_vault_id)`; trigger `trg_user_vendor_vaults_branch_chk` menolak vault di luar cabang user saat ditulis), `dsr_uploads.vendor_vault_id` (NULL = upload sebelum 049, tanpa backfill), constraint `users_id_vendor_branch_uq`, fungsi `user_vault_scope(bigint)` (VaultScope, satu definisi untuk Go dan Python) dan `user_vault_scope_is_vendor_wide(bigint)`, menu `settings.vendor-users` (Locked, tanpa `role_permissions`). Detail: [docs/data-map.md](./docs/data-map.md#vendor-user-vault-assignment-migration-049).
```

## 2. Sec 12 — Resolved Decisions

**Letak:** di daftar `## 12. Resolved Decisions`, tambahkan bullet baru setelah bullet `*   **Role Management revamp — ...` atau di akhir daftar (sebelum bullet `*   Full rationale, affected files ...`).

**Teks (siap tempel):**

```
*   **Vendor user registration + vault assignment (`vendor-user-registration`, migration `049`, 2026-11-25)**: user vendor didaftarkan dan diubah hanya lewat menu User Vendor (`/api/v1/admin/vendor-users`, `APPACCESS`/`ADMIN` dicek di route + service). Admin Users umum menolak role `portal='vendor'` dan perubahan vendor, cabang, atau role user vendor (422). Perubahan langsung berlaku tanpa maker-checker dengan `audit_logs` dalam **tx yang sama** (audit gagal = rollback). **Deviasi dari Golden Rule #3, sama seperti Role Management.** Cakupan vault (VaultScope) dihitung saat dibaca oleh `user_vault_scope()`: tanpa baris assignment = seluruh cabang (atau seluruh vendor bila cabang NULL); baris yang tidak lagi berlaku diabaikan, cakupan tidak pernah melebar. Ditegakkan pada upload DSR (dry-run + commit) serta daftar dan detail DSR; Orders, realisasi, dan notifikasi tetap per cabang. Link table `user_vendor_vaults` **hard delete** saat assignment diganti (seperti `branch_coverage_areas`; riwayat di `audit_logs`). Keputusan D1–D12 dan DD1–DD2: [docs/decisions.md](./docs/decisions.md#vendor-user-registration--vault-assignment).
```

## 3. Sec 12 — Migration baseline bullet (opsional, satu kalimat)

Bullet `*   **Migration baseline (2026-09-18)**` memuat daftar "currently up to `047_`; next free `048`". Bila user ingin daftar tetap akurat, ubah menjadi "currently up to `049_`; next free `050`" dan tambahkan di awal daftar itu: `049_vendor_user_vaults.sql` dan `048_dsr_location_seed.sql` (`dsr-universal-template`) applied to dev via `migrate up` (`migrate status` 2026-11-27: 48 applied, 0 pending).

## 4. Catatan

- Tidak ada perubahan Sec 1–2, 4–11, 13–15.
- Sec 11 (DoD) tidak diubah. Butir "tabel dan kolom baru ... dicatat di CLAUDE.md Sec 3" di `tasks.md` tetap `[ ]` sampai user menempel usulan ini.
