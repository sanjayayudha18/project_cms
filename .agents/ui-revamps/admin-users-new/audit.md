# UI Revamp Audit: Halaman Form & Navigasi Menu Pengaturan (`/settings/*`)

> Status: accepted 2026-12-03 (user)
> **Layar Target**:
> 1. **Halaman Form Pengaturan (Layout Opsi A — Kartu Tunggal Terpusat + Breadcrumb)**:
>    - `/settings/admin/users/new` (`CreateUserPage.tsx` & `UserForm.tsx` — Tambah Pengguna)
>    - `/settings/admin/vendor-users/new` & `/settings/admin/vendor-users/$id/edit` (`VendorUserFormPage.tsx` & `VendorUserForm.tsx` — Tambah/Ubah User Vendor)
>    - `/settings/admin/vendors/$vendorId/branches/$branchId/edit` (`VendorBranchEditPage.tsx` — Ubah Cabang Vendor)
> 2. **Seluruh Sub-Halaman Menu Pengaturan (Penggantian `BackLink` / Tombol `← Kembali ke ...` dengan Breadcrumb Interaktif)**:
>    - **14 Halaman Menu Level-2** (`/settings/*`): `AdminUsersPage`, `VendorUsersPage`, `RoleManagementPage`, `RbacUsersPage`, `RbacDelegationsPage`, `RbacLeavesPage`, `RbacPoliciesPage`, `AdminVendorsPage`, `PksListPage`, `AdminPksTypesPage`, `AdminATMsPage`, `AdminRegionsPage`, `AdminAcmAreasPage`, `AdminHolidaysPage`, `MasterDataIOPage`
>    - **2 Halaman Detail Level-3**: `VendorHeader.tsx` (`VendorDetailPage`) & `VendorBranchDetailPage.tsx`
> **Skill Desain Frontend Pilihan User**: `hallmark` (*App Screen Redesign — Opsi A: Centered Single Card + Interactive Breadcrumb Trail*)  
> **Dokumen Terkait**: [Desain Artefak](design-artifact.md) *(Tahap 2)* · `ui-spec.md` *(Tahap 3)* · `tasks.md` *(Tahap 4)*

---

## 1. Scope & Guardrails

- **Cakupan Layar**:
  1. Merombak halaman form di bawah menu Pengaturan (`CreateUserPage`, `VendorUserFormPage`, `VendorBranchEditPage`) menggunakan **Opsi A (Centered Single Sheet Card `max-w-xl` + Interactive Breadcrumb + Integrated Card Footer)**.
  2. Mengganti pola tombol kembali `← Kembali ke ...` (`BackLink` maupun ghost button kembali) yang redundan terhadap eyebrow `PageHeader` di seluruh sub-halaman `/settings/*` menjadi **Breadcrumb Interaktif** (`Pengaturan / <Menu> / <Sub-Halaman>`).
- **Tanpa Perubahan Backend / Skema DB**: Tidak mengubah endpoint Go maupun kontrak `backend/api/openapi.yaml`.
- **Zero Regression**: Memperbarui dan menjaga seluruh automated test Vitest terkait (`CreateUserPage.test.tsx`, `UserFormDialog.test.tsx`, `VendorUserFormPage.test.tsx`, `backLinkPlacement.test.tsx`, `AdminPksTypesPage.test.tsx`, dll.) tetap 100% hijau.
- **Identitas Brand**: Mematuhi standar **Option A "Merah Sirih"** (`CompanyPortal-Vite`) — mode terang (*light mode only*), OKLCH tokens, rasio 60/30/10, dan pemisahan **Brand Red** (`--red-500`, Hue 29) vs **Danger Red** (`--danger-fg`, Hue 12).

---

## 2. Inventaris Halaman Pengaturan & Pola Navigasi Saat Ini

| Level | Halaman / Komponen | Route | Pola Navigasi Kembali Saat Ini | Masalah Visual & UX |
| :--- | :--- | :--- | :--- | :--- |
| **Level 2 (15 Halaman Daftar/Modul)** | `AdminUsersPage`, `VendorUsersPage`, `RoleManagementPage`, `RbacUsersPage`, `RbacDelegationsPage`, `RbacLeavesPage`, `RbacPoliciesPage`, `AdminVendorsPage`, `PksListPage`, `AdminPksTypesPage`, `AdminATMsPage`, `AdminRegionsPage`, `AdminAcmAreasPage`, `AdminHolidaysPage`, `MasterDataIOPage` | `/settings/admin/*`, `/settings/rbac/*`, `/settings/roles` | `<BackLink to="/settings" label="Kembali ke Pengaturan" />` di atas `<PageHeader eyebrow="Pengaturan" ... />` | Redundan: teks `"Pengaturan"` muncul dua kali berturut-turut (sebagai tombol ghost `← Kembali ke Pengaturan` dan sebagai eyebrow `PENGATURAN`), menambah ruang kosong vertikal di atas setiap halaman. |
| **Level 3 (Form)** | `CreateUserPage.tsx` | `/settings/admin/users/new` | `<BackLink to="/settings/admin/users" label="Kembali ke Manajemen Pengguna" />` + eyebrow `"Manajemen Pengguna"` + kartu `max-w-lg` rata kiri | Redundan dua kali menyebut `"Manajemen Pengguna"`, serta boks form `max-w-lg` menempel di kiri meninggalkan >60% layar kanan kosong. |
| **Level 3 (Form)** | `VendorUserFormPage.tsx` | `/settings/admin/vendor-users/new` & `$id/edit` | Tidak memiliki `BackLink`, tidak memiliki `PageHeader` maupun breadcrumb (hanya `<h1>Tambah User Vendor</h1>` + form `max-w-2xl` rata kiri) | Tidak konsisten dengan halaman pengaturan lain, tidak ada navigasi breadcrumb kembali ke daftar `User Vendor`, dan form rata kiri tanpa bingkai kartu terpusat. |
| **Level 3 (Form)** | `VendorBranchEditPage.tsx` | `/settings/admin/vendors/$vendorId/branches/$branchId/edit` | `<PageHeader eyebrow="Manajemen Vendor" ... />` lalu di bawahnya `<Button variant="ghost">← Kembali ke detail vendor</Button>` + form `max-w-lg` rata kiri | Urutan terbalik (tombol kembali berada di bawah judul halaman) dan kartu form `max-w-lg` rata kiri. |
| **Level 3 (Detail)** | `VendorHeader.tsx` (`VendorDetailPage`) & `VendorBranchDetailPage.tsx` | `/settings/admin/vendors/$vendorId` & `.../branches/$branchId` | Menggunakan `<Button variant="ghost">← Kembali ke daftar...</Button>` (di atas header pada VendorDetail, di bawah header pada BranchDetail) | Posisi dan komponen tidak seragam (bukan breadcrumb hierarkis `Pengaturan / Daftar Vendor / ...`). |

---

## 3. Titik Friksi UX & Kesenjangan Desain (`P1`–`P7`)

| ID | Kategori | Temuan Saat Ini | Solusi Target (Hallmark Opsi A) |
| :--- | :--- | :--- | :--- |
| **P1** | **Navigasi `← Kembali ke ...` Redundan & Tidak Konsisten di Seluruh Menu Pengaturan** | 15 halaman memakai `BackLink` di atas eyebrow `PENGATURAN`, 2 halaman memakai `Button variant="ghost"` di bawah/atas header, dan `VendorUserFormPage` tidak punya navigasi atas sama sekali. | Mengganti `BackLink` + eyebrow statis dengan **Interactive Breadcrumb Trail** (`Pengaturan / Manajemen Pengguna / Tambah Pengguna`) yang konsisten di seluruh sub-halaman `/settings/*`. |
| **P2** | **Form Rata Kiri (`max-w-lg` / `max-w-2xl`) Menyisakan Kanvas Kosong** | `CreateUserPage`, `VendorUserFormPage`, dan `VendorBranchEditPage` merender form rata kiri sehingga layar desktop tampak berat sebelah. | Menerapkan **Opsi A (Centered Single Sheet Card `mx-auto max-w-xl`)** dengan header kartu, body terstruktur, dan footer aksi terpadu (`Esc` hint + `Batal` + `Simpan`). |
| **P3** | **Pengelompokan Input & Tipografi Label (`UserForm.tsx`)** | Input ditumpuk 1 kolom datar dengan label `UPPERCASE TRACKING-WIDER` dan teks info LDAP terselip di tengah field. | Memasang pasangan field pendek dalam grid 2 kolom (`Nama Pengguna` + `Employee ID`, `Nama Lengkap` + `Email`), label *sentence-case* tenang dengan penanda `(wajib)`, serta memindahkan info LDAP & tautan `User Vendor` ke sub-header kartu. |
| **P4** | **Aksesibilitas & Error Summary pada `UserForm.tsx` dan `VendorBranchEditPage.tsx`** | `UserForm` belum memiliki `id`/`htmlFor` eksplisit, `aria-invalid`, `aria-describedby`, dan banner ringkasan error (`role="alert"`). | Menyetarakan kontrak ARIA dan ringkasan error `role="alert"` seperti pada `VendorUserForm.tsx`. |
| **P5** | **Kontrol Checkbox `Karyawan internal` Minim Konteks** | Checkbox polos tanpa keterangan. | Menambahkan keterangan ringkas `(Pegawai tetap/kontrak bank)` dan styling `accent-[var(--red-500)]`. |
| **P6** | **4 Status Wajib UI pada `useRoleOptions`** | `isLoading` dan `isError` pada `useRoleOptions("main")` diabaikan di `UserForm.tsx`. | Menangani status **Loading** (indikator muat), **Error** (pesan gagal + tombol `Coba lagi` via `refetch()`), dan **Empty** pada field `Role`. |
| **P7** | **Kompatibilitas Dual-Mode (`CreateUserPage` vs `UserFormDialog`)** | `UserForm.tsx` digunakan di halaman `CreateUserPage` dan modal `UserFormDialog`. | Kartu Opsi A dibungkus pada level halaman (`CreateUserPage`), sedangkan `UserForm` tetap bersih sehingga tampil rapi baik di dalam kartu halaman maupun di dalam modal dialog edit. |
