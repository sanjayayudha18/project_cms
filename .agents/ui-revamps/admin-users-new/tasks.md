# UI Revamp Tasks: Halaman Form (Opsi A) & Navigasi Breadcrumb Menu Pengaturan (`/settings/*`)

> Status: accepted 2026-12-03 (user)
> **Portal**: `CompanyPortal-Vite` (Option A — **"Merah Sirih"**, Light Mode Only, OKLCH)  
> **Skill Desain Frontend**: `hallmark` (*Opsi A: Centered Single Sheet Card + Interactive Breadcrumb Trail*)  
> **Dokumen Terkait**: [Audit](audit.md) (`accepted`) · [Desain Artefak](design-artifact.md) (`accepted`) · [UI Spec](ui-spec.md) (`accepted`)

---

## Overview

Rencana implementasi berbasis komponen (*Component-Driven Development*) untuk:
1. Membangun komponen `SettingsBreadcrumb` dan memperluas `PageHeader` agar mendukung prop `breadcrumbs`.
2. Merombak 3 halaman form pengaturan (`CreateUserPage` + `UserForm`, `VendorUserFormPage` + `VendorUserForm`, `VendorBranchEditPage`) ke tata letak **Opsi A (Centered Single Sheet Card)** dengan penanganan penuh 4 status wajib UI dan aksesibilitas.
3. Mengganti tombol kembali `← Kembali ke ...` (`BackLink` / ghost button) yang redundan di seluruh 15 halaman menu Pengaturan Level-2 dan 2 halaman detail vendor Level-3 menjadi jalur **Breadcrumb Interaktif** (`Pengaturan / ...`).
4. Memperbarui dan memverifikasi seluruh unit test Vitest, linter Biome, dan build TypeScript/Vite di `frontend/CompanyPortal-Vite`.

### Model Split

| Tier Model | Task ID | Alasan Pemilihan |
| :--- | :--- | :--- |
| **Gemini 4 Hydrogen** | `1.1`, `3.1`, `3.2` | Pembuatan komponen presentasional murni (`SettingsBreadcrumb`, `PageHeader`) dan migrasi prop `breadcrumbs` yang terpola jelas pada 15 halaman Level-2. |
| **Gemini 4 Argon** | `2.1`, `2.2`, `2.3`, `4.1` | Refactoring komponen form stateful (`UserForm`, `VendorUserForm`, `VendorBranchEditPage`), penanganan 4 status UI + ARIA error summary, dan penyesuaian suite pengujian otomatis lintas fitur. |

---

## Tasks

- [x] 1. Wave 0 — Shared UI Primitives (`SettingsBreadcrumb` & `PageHeader`)
  _Model: Gemini 4 Hydrogen, Effort: Medium — komponen presentasional terisolasi di `src/components/ui/`_
  - [x] 1.1 Bangun `SettingsBreadcrumb.tsx` dan perluas `PageHeader.tsx` dengan prop `breadcrumbs`
    - Buat `frontend/CompanyPortal-Vite/src/components/ui/SettingsBreadcrumb.tsx` yang merender `<nav aria-label="Breadcrumb"><ol>...</ol></nav>` menggunakan `<Link>` (`@tanstack/react-router`) untuk item yang memiliki `to` dan `<li aria-current="page">` untuk item aktif terakhir.
    - Perbarui `frontend/CompanyPortal-Vite/src/components/ui/PageHeader.tsx` agar menerima `breadcrumbs?: SettingsBreadcrumbItem[]` (opsional; `eyebrow?: string` tetap didukung untuk halaman non-pengaturan). Jika `breadcrumbs` diberikan, render `<SettingsBreadcrumb items={breadcrumbs} />` di atas `<h1>`.
    - Tambahkan unit test di `frontend/CompanyPortal-Vite/src/components/ui/SettingsBreadcrumb.test.tsx`.
    - **File Eksklusif**:
      - `frontend/CompanyPortal-Vite/src/components/ui/SettingsBreadcrumb.tsx`
      - `frontend/CompanyPortal-Vite/src/components/ui/SettingsBreadcrumb.test.tsx`
      - `frontend/CompanyPortal-Vite/src/components/ui/PageHeader.tsx`
    - _Spec: S1, S2, S5_
    - _Requirements: S1, S2, S5_
    - _Model: Gemini 4 Hydrogen_
    - _Skills: hallmark, design-system, ui-styling, react-ui-ux-craft_
    - _Agent: react-portal-specialist.md_

- [x] 2. Wave 1 — Revamp 3 Halaman Form Pengaturan ke Opsi A (Kartu Terpusat + 4 UI States)
  _Model: Gemini 4 Argon, Effort: Medium — form stateful dengan validasi Zod, React Query, dan kompatibilitas dialog_
  - [x] 2.1 Revamp `CreateUserPage.tsx`, `UserForm.tsx`, dan `useRoleOptions.ts` (Opsi A + 4 Status UI)
    - Perbarui `useRoleOptions.ts` agar mengekspos `refetch: query.refetch`.
    - Perbarui `CreateUserPage.tsx` menggunakan kontainer terpusat `mx-auto w-full max-w-xl`, `<SettingsBreadcrumb>` (`Pengaturan` → `/settings`, `Manajemen Pengguna` → `/settings/admin/users`, `Tambah Pengguna`), kartu Opsi A (`rounded-[var(--radius-lg)] border border-[var(--n-200)] bg-[var(--n-0)]`) dengan Card Header (`Tambah Pengguna`, sub-deskripsi informasi login LDAP + link `<a href="/settings/admin/vendor-users">User Vendor</a>`, dan badge `Auth: LDAP`), serta listener tombol `Escape` untuk kembali ke `/settings/admin/users`.
    - Perbarui `UserForm.tsx` dengan prop `variant?: "page" | "dialog"` (default `"dialog"`):
      - Pada `mode === "create"`, tata field `Nama Pengguna` + `Employee ID` dan `Nama Lengkap` + `Email` dalam grid 2 kolom (`grid-cols-1 sm:grid-cols-2 gap-4`), gunakan label *sentence-case* (Hallmark Floor #9), atribut `aria-invalid`, `aria-describedby`, dan banner ringkasan error `role="alert"` saat submit gagal.
      - Tangani 4 status UI pada field `Role`: **Loading** (`"Memuat daftar role…"`), **Error** (`role="alert"` `"Gagal memuat daftar role"` + tombol `Coba lagi` yang memanggil `refetch()`), dan **Empty** (`"Belum ada role portal internal yang tersedia."`).
      - Saat `variant === "page"`, tampilkan Card Footer terpadu (`Tekan Esc atau Batal untuk kembali` + tombol `Batal` & `Simpan`); saat `variant === "dialog"` (`UserFormDialog`), pertahankan tampilan kompak tanpa duplikasi header/footer halaman.
    - **File Eksklusif**:
      - `frontend/CompanyPortal-Vite/src/features/admin-users/lib/useRoleOptions.ts`
      - `frontend/CompanyPortal-Vite/src/features/admin-users/components/UserForm.tsx`
      - `frontend/CompanyPortal-Vite/src/features/admin-users/components/CreateUserPage.tsx`
    - _Spec: S1, S2, S3, S4, S5, S6_
    - _Requirements: S1, S2, S3, S4, S5, S6_
    - _Model: Gemini 4 Argon_
    - _Skills: hallmark, react-ui-ux-craft, ui-styling_
    - _Agent: react-portal-specialist.md_

  - [x] 2.2 Revamp `VendorUserFormPage.tsx` dan `VendorUserForm.tsx` ke Kartu Terpusat Opsi A + Breadcrumb
    - Perbarui `VendorUserFormPage.tsx` dengan kontainer terpusat `mx-auto w-full max-w-2xl`, `<SettingsBreadcrumb>` (`Pengaturan` → `/settings`, `User Vendor` → `/settings/admin/vendor-users`, `Tambah User Vendor` / `Ubah User Vendor`), kartu Opsi A (Card Header + Body untuk state loading/error/form), serta dukungan tombol `Escape` (saat dialog password sementara tidak sedang terbuka).
    - Sesuaikan `VendorUserForm.tsx` agar menyatu rapi di dalam kartu Opsi A (label *sentence-case* tanpa uppercase tracking-wider, dan Card Footer terpadu dengan tombol `Batal` & `Daftarkan`/`Simpan`).
    - **File Eksklusif**:
      - `frontend/CompanyPortal-Vite/src/features/admin-vendor-users/components/VendorUserFormPage.tsx`
      - `frontend/CompanyPortal-Vite/src/features/admin-vendor-users/components/VendorUserForm.tsx`
    - _Spec: S1, S2, S3, S5, S6_
    - _Requirements: S1, S2, S3, S5, S6_
    - _Model: Gemini 4 Argon_
    - _Skills: hallmark, react-ui-ux-craft, ui-styling_
    - _Agent: react-portal-specialist.md_

  - [x] 2.3 Revamp `VendorBranchEditPage.tsx`, `VendorHeader.tsx`, dan `VendorBranchDetailPage.tsx` (Opsi A + Breadcrumb)
    - Pada `VendorBranchEditPage.tsx`: ganti `<PageHeader>` + `<Button variant="ghost">← Kembali ke detail vendor</Button>` dan form rata kiri menjadi kontainer terpusat `mx-auto w-full max-w-xl` dengan `<SettingsBreadcrumb>` (`Pengaturan` → `/settings`, `Daftar Vendor` → `/settings/admin/vendors`, `Detail Vendor` → `/settings/admin/vendors/$vendorId`, `Ubah Cabang`) serta kartu Opsi A (Card Header + Body + Card Footer).
    - Pada `VendorHeader.tsx` dan `VendorBranchDetailPage.tsx`: ganti tombol `<Button variant="ghost">← Kembali ke daftar...</Button>` dengan prop `breadcrumbs` pada `<PageHeader>`.
    - **File Eksklusif**:
      - `frontend/CompanyPortal-Vite/src/features/admin-vendors/components/VendorBranchEditPage.tsx`
      - `frontend/CompanyPortal-Vite/src/features/admin-vendors/components/VendorHeader.tsx`
      - `frontend/CompanyPortal-Vite/src/features/admin-vendors/components/VendorBranchDetailPage.tsx`
    - _Spec: S1, S2, S3, S5, S6_
    - _Requirements: S1, S2, S3, S5, S6_
    - _Model: Gemini 4 Argon_
    - _Skills: hallmark, react-ui-ux-craft, ui-styling_
    - _Agent: react-portal-specialist.md_

- [x] 3. Wave 2 — Penyeragaman Breadcrumb Pengganti `BackLink` di 15 Halaman Menu Pengaturan Level-2
  _Model: Gemini 4 Hydrogen, Effort: Medium — penggantian `<BackLink>` + `eyebrow="Pengaturan"` menjadi `<PageHeader breadcrumbs={[...]} />` di 15 halaman_
  - [x] 3.1 Migrasi Breadcrumb pada 8 Halaman Akses, Persetujuan & Import/Export
    - Hapus `<BackLink to="/settings" label="Kembali ke Pengaturan" />` dan ganti `eyebrow="Pengaturan"` pada `<PageHeader>` dengan `breadcrumbs={[{ label: "Pengaturan", to: "/settings" }, { label: "<Judul Halaman>" }]}` pada:
      - `frontend/CompanyPortal-Vite/src/features/admin-users/components/AdminUsersPage.tsx`
      - `frontend/CompanyPortal-Vite/src/features/admin-vendor-users/components/VendorUsersPage.tsx`
      - `frontend/CompanyPortal-Vite/src/features/role-management/components/RoleManagementPage.tsx`
      - `frontend/CompanyPortal-Vite/src/features/rbac-settings/components/RbacUsersPage.tsx`
      - `frontend/CompanyPortal-Vite/src/features/rbac-settings/components/RbacDelegationsPage.tsx`
      - `frontend/CompanyPortal-Vite/src/features/rbac-settings/components/RbacLeavesPage.tsx`
      - `frontend/CompanyPortal-Vite/src/features/rbac-settings/components/RbacPoliciesPage.tsx`
      - `frontend/CompanyPortal-Vite/src/features/master-data-io/components/MasterDataIOPage.tsx`
    - _Spec: S1, S2, S6_
    - _Requirements: S1, S2, S6_
    - _Model: Gemini 4 Hydrogen_
    - _Skills: hallmark, react-ui-ux-craft_
    - _Agent: react-portal-specialist.md_

  - [x] 3.2 Migrasi Breadcrumb pada 7 Halaman Data Master Pengaturan
    - Hapus `<BackLink to="/settings" label="Kembali ke Pengaturan" />` dan ganti `eyebrow="Pengaturan"` pada `<PageHeader>` dengan `breadcrumbs={[{ label: "Pengaturan", to: "/settings" }, { label: "<Judul Halaman>" }]}` pada:
      - `frontend/CompanyPortal-Vite/src/features/admin-vendors/components/AdminVendorsPage.tsx`
      - `frontend/CompanyPortal-Vite/src/features/admin-pks/components/PksListPage.tsx`
      - `frontend/CompanyPortal-Vite/src/features/admin-pks-types/components/AdminPksTypesPage.tsx`
      - `frontend/CompanyPortal-Vite/src/features/admin-atms/components/AdminATMsPage.tsx`
      - `frontend/CompanyPortal-Vite/src/features/admin-regions/components/AdminRegionsPage.tsx`
      - `frontend/CompanyPortal-Vite/src/features/admin-acm-areas/AdminAcmAreasPage.tsx`
      - `frontend/CompanyPortal-Vite/src/features/admin-holidays/AdminHolidaysPage.tsx`
    - _Spec: S1, S2, S6_
    - _Requirements: S1, S2, S6_
    - _Model: Gemini 4 Hydrogen_
    - _Skills: hallmark, react-ui-ux-craft_
    - _Agent: react-portal-specialist.md_

- [x] 4. Wave 3 — Pembaruan Unit Test, Verifikasi Otomatis (`test`, `lint`, `build`) & `graphify update`
  _Model: Gemini 4 Argon, Effort: Medium — sinkronisasi test suite dengan pola Breadcrumb + Opsi A & verifikasi penuh_
  - [x] 4.1 Perbarui test suite terkait dan jalankan verifikasi penuh `CompanyPortal-Vite`
    - Perbarui `CreateUserPage.test.tsx` untuk memverifikasi breadcrumb `Pengaturan / Manajemen Pengguna / Tambah Pengguna`, kartu Opsi A, shortcut `Escape`, serta 4 status UI pada `Role` (loading, error + tombol `Coba lagi`, empty).
    - Perbarui `backLinkPlacement.test.tsx` dan `AdminPksTypesPage.test.tsx` (serta test lain di `features/admin-vendors` bila terdampak) agar memverifikasi keberadaan navigasi breadcrumb `<nav aria-label="Breadcrumb">` dengan link `Pengaturan` (`href="/settings"`).
    - Pastikan `UserFormDialog.test.tsx` dan `VendorUserFormPage.test.tsx` lulus 100%.
    - Jalankan:
      - `pnpm --dir frontend/CompanyPortal-Vite run test`
      - `pnpm --dir frontend/CompanyPortal-Vite run lint`
      - `pnpm --dir frontend/CompanyPortal-Vite run build`
      - `graphify update .`
    - **File Eksklusif**:
      - `frontend/CompanyPortal-Vite/src/features/admin-users/__tests__/CreateUserPage.test.tsx`
      - `frontend/CompanyPortal-Vite/src/features/admin-users/__tests__/UserFormDialog.test.tsx`
      - `frontend/CompanyPortal-Vite/src/features/admin-vendor-users/__tests__/VendorUserFormPage.test.tsx`
      - `frontend/CompanyPortal-Vite/src/features/rbac-settings/__tests__/backLinkPlacement.test.tsx`
      - `frontend/CompanyPortal-Vite/src/features/admin-pks-types/__tests__/AdminPksTypesPage.test.tsx`
      - `frontend/CompanyPortal-Vite/src/features/admin-vendors/__tests__/*` *(bila terdampak oleh penggantian ghost back button ke breadcrumb)*
    - _Spec: S4, S7_
    - _Requirements: S4, S7_
    - _Model: Gemini 4 Argon_
    - _Skills: react-ui-ux-craft, hallmark_
    - _Agent: react-portal-specialist.md_

---

## Notes

- **Golden Rule #1**: Tidak ada penambahan dependency npm baru dan tidak ada pemuatan font eksternal.
- **Golden Rule #10**: Pengecekan visual di browser dilakukan secara manual oleh user dan dicatat sebagai **`outstanding (user)`**.
- **Komponen `BackLink.tsx`**: File `src/components/ui/BackLink.tsx` dan `BackLink.test.tsx` tetap dipertahankan di codebase agar tidak mematahkan import potensial di luar `/settings/*`, namun seluruh halaman di bawah `/settings/*` bermigrasi ke `SettingsBreadcrumb` / `PageHeader` `breadcrumbs`.

### Catatan eksekusi

- **Wave 3 (`Task 4.1`)**:
  - Memperbarui `CreateUserPage.test.tsx` untuk meneruskan `...rest` (`aria-label`) pada mock `<Link>` serta menambahkan pengujian untuk breadcrumb (`Pengaturan` → `/settings`, `Manajemen Pengguna` → `/settings/admin/users`, `Tambah Pengguna` dengan `aria-current="page"`), badge `Auth: LDAP`, tombol `Escape`, dan 4 status UI pada `useRoleOptions` (`Memuat daftar role…`, error `Gagal memuat daftar role` + tombol `Coba lagi` yang memanggil `refetch`, serta empty state `Belum ada role portal internal yang tersedia.`).
  - Memperbarui `VendorUserFormPage.test.tsx` dengan mock `<Link>` dan asersi navigasi breadcrumb (`Pengaturan` → `/settings`, `User Vendor` → `/settings/admin/vendor-users`, `Tambah User Vendor`) serta tombol `Escape`.
  - Memperbarui `backLinkPlacement.test.tsx` agar mock `<Link>` meneruskan `...rest` (`aria-label`) dan memverifikasi bahwa ke-12 halaman Pengaturan merender `<nav aria-label="Breadcrumb">` dengan tepat satu tautan ke `/settings` (`Kembali ke Pengaturan`), sedangkan `SettingsHubPage` tidak merendernya.
  - Memperbarui `AdminPksTypesPage.test.tsx` dengan mock `<Link>` `@tanstack/react-router` dan asersi breadcrumb `<nav aria-label="Breadcrumb">` menuju `/settings`.
  - Memperbarui selector list di `RoleManagementPage.test.tsx` agar di-scope ke `within(screen.getByRole("region", { name: "Daftar peran" })).getByRole("list")` sehingga tidak berbenturan dengan elemen `<ol>` milik `SettingsBreadcrumb`.
  - Menjalankan `pnpm --dir frontend/CompanyPortal-Vite run gen:api` untuk menyinkronkan `src/lib/api/schema.d.ts` dengan `backend/api/openapi.yaml` sehingga `schema.test.ts` lulus.

### Test Results

| Pemeriksaan | Perintah | Hasil | Detail |
| :--- | :--- | :--- | :--- |
| **Unit & Integration Test** | `pnpm --dir frontend/CompanyPortal-Vite run test` | **PASS** | `215 passed (215)` test files · `2065 passed (2065)` tests (44.21s) |
| **Linter & Formatter** | `pnpm --dir frontend/CompanyPortal-Vite run lint` | **PASS** | `biome check .` — `Checked 685 files in 324ms. No fixes applied.` (0 error, 0 warning) |
| **Typecheck & Production Build** | `pnpm --dir frontend/CompanyPortal-Vite run build` | **PASS** | `tsc -b tsconfig.app.json && vite build && node scripts/check-bundle.mjs` — `2809 modules transformed`, initial JS `202.0 KB gzip` (budget `300.0 KB`) |
| **Knowledge Graph Update** | `graphify update .` | **PASS** | AST-only re-extraction selesai (`21813 nodes`, `48309 edges`, `1182 communities`) |
| **Manual Browser Verification** | Visual & interaksi browser (`:5173`) | **`outstanding (user)`** | Sesuai Golden Rule #10, verifikasi manual tampilan di browser dilakukan oleh user |

---

## Review

- **Kesesuaian Spesifikasi (`S1`–`S7`)**:
  - Komponen `SettingsBreadcrumb` dan prop `breadcrumbs` pada `PageHeader` telah terintegrasi di seluruh 15 halaman menu Pengaturan Level-2, 2 halaman detail vendor Level-3, dan 3 halaman form Level-3 tanpa meninggalkan tombol kembali yang redundan.
  - Tiga halaman form (`CreateUserPage`, `VendorUserFormPage`, `VendorBranchEditPage`) menggunakan tata letak **Opsi A (Centered Single Sheet Card)** dengan Card Header kontekstual, Card Body responsif, Card Footer terpadu dengan petunjuk `Esc`, serta listener tombol `Escape`.
  - `UserForm.tsx` dan `useRoleOptions.ts` menangani 4 status wajib UI (Loading, Empty, Error + Retry `Coba lagi`, serta banner ringkasan error `role="alert"` dan feedback audit/maker-checker) dengan tipografi label sentence-case sesuai Hallmark Floor #9 dan token warna OKLCH **"Merah Sirih"**.
- **Status Gerbang Kualitas**: Seluruh pemeriksaan otomatis (`pnpm test`, `pnpm lint`, `pnpm build`, dan `graphify update .`) lulus 100% hijau; pengecekan visual browser manual berstatus **`outstanding (user)`**.

---

## Task Dependency Graph

**Wave 0:** Task `1.1` membangun primitif bersama `SettingsBreadcrumb.tsx` dan dukungan `breadcrumbs` di `PageHeader.tsx`.  
**Wave 1:** Task `2.1`, `2.2`, dan `2.3` berjalan paralel merombak 3 halaman form (`CreateUserPage`, `VendorUserFormPage`, `VendorBranchEditPage`) serta 2 halaman detail vendor ke desain Opsi A + Breadcrumb.  
**Wave 2:** Task `3.1` dan `3.2` berjalan paralel menggantikan `BackLink` dengan `PageHeader` `breadcrumbs` pada 15 halaman menu Pengaturan Level-2.  
**Wave 3:** Task `4.1` memperbarui unit test yang memeriksa navigasi & form baru, lalu menjalankan seluruh automated checks (`pnpm test`, `pnpm lint`, `pnpm build`) dan `graphify update .`.

```json
{
  "waves": [
    { "id": 0, "tasks": ["1.1"] },
    { "id": 1, "tasks": ["2.1", "2.2", "2.3"] },
    { "id": 2, "tasks": ["3.1", "3.2"] },
    { "id": 3, "tasks": ["4.1"] }
  ]
}
```
