# UI/UX Specification: Halaman Form (Opsi A) & Navigasi Breadcrumb Menu Pengaturan (`/settings/*`)

> Status: accepted 2026-12-03 (user)
> **Portal**: `CompanyPortal-Vite` (Option A — **"Merah Sirih"**, Light Mode Only, OKLCH)  
> **Skill Desain Frontend**: `hallmark` (*Opsi A: Centered Single Sheet Card + Interactive Breadcrumb Trail*) + `design-system` + `react-ui-ux-craft`  
> **Dokumen Terkait**: [Audit](audit.md) (`accepted`) · [Desain Artefak](design-artifact.md) (`accepted`) · [Brain Artifact](file:///C:/Users/RB%20Yudha%20Rangga/.gemini/antigravity/brain/e81ab834-7b3c-46d1-9248-5a146ebabd2e/admin-users-new-revamp-plan.md) · `tasks.md` *(Tahap 4)*

---

## 1. Diagram Hierarki Komponen & Pemisahan Container vs Presentational (`S1`)

### 1.1 Pohon Komponen (`flowchart TD`)

```mermaid
flowchart TD
    subgraph SharedUI["Shared UI Primitives (src/components/ui/)"]
        SB["SettingsBreadcrumb.tsx<br/>(Presentational Breadcrumb Trail)"]
        PH["PageHeader.tsx<br/>(Supports breadcrumbs?: BreadcrumbItem[] | eyebrow)"]
    end

    subgraph Level2Pages["15 Halaman Menu Pengaturan Level-2 (/settings/*)"]
        L2["AdminUsersPage, VendorUsersPage, RoleManagementPage,<br/>RbacUsersPage, RbacDelegationsPage, RbacLeavesPage, RbacPoliciesPage,<br/>AdminVendorsPage, PksListPage, AdminPksTypesPage, AdminATMsPage,<br/>AdminRegionsPage, AdminAcmAreasPage, AdminHolidaysPage, MasterDataIOPage"]
        L2 --> PH
        PH --> SB
    end

    subgraph Level3DetailPages["2 Halaman Detail Level-3 (/settings/admin/vendors/*)"]
        VD["VendorHeader.tsx (VendorDetailPage)"] --> PH
        VBD["VendorBranchDetailPage.tsx"] --> PH
    end

    subgraph Level3FormPages["3 Halaman Form Level-3 (Layout Opsi A — Centered Sheet Card)"]
        CUP["CreateUserPage.tsx<br/>(Container: mx-auto max-w-xl)"]
        VUFP["VendorUserFormPage.tsx<br/>(Container: mx-auto max-w-2xl)"]
        VBEP["VendorBranchEditPage.tsx<br/>(Container: mx-auto max-w-xl)"]

        CUP --> SB
        CUP --> Card1["Opsi A Sheet Card (Header + Body + Footer)"]
        Card1 --> UF["UserForm.tsx (variant='page' | 'dialog')"]

        VUFP --> SB
        VUFP --> Card2["Opsi A Sheet Card (Header + Body + Footer)"]
        Card2 --> VUF["VendorUserForm.tsx"]

        VBEP --> SB
        VBEP --> Card3["Opsi A Sheet Card (Header + Body + Footer)"]
    end
```

### 1.2 Pemisahan Container vs Presentational (Smart vs Dumb Components)

| Komponen | Jenis | Tanggung Jawab |
| :--- | :--- | :--- |
| `SettingsBreadcrumb.tsx` | **Presentational (Atom/Molecule)** | Merender `<nav aria-label="Breadcrumb"><ol>...</ol></nav>` berisi daftar item `{ label: string; to?: string; params?: Record<string, string>; search?: Record<string, unknown> }`. Item yang memiliki `to` dirender sebagai `<Link>` (`@tanstack/react-router`), dan item terakhir dirender dengan `aria-current="page"`. |
| `PageHeader.tsx` | **Presentational (Molecule)** | Menerima prop opsional `breadcrumbs?: SettingsBreadcrumbItem[]`. Jika `breadcrumbs` diberikan, merender `<SettingsBreadcrumb items={breadcrumbs} />` di posisi atas judul `<h1>` (menggantikan `eyebrow` teks statis dan menggantikan kebutuhan `<BackLink>` terpisah). |
| `CreateUserPage.tsx` | **Container (Page)** | Mengelola navigasi balik (`useNavigate` ke `/settings/admin/users`), shortcut tombol `Escape` untuk kembali saat tidak sedang menyimpan, merender `<SettingsBreadcrumb>` (`Pengaturan / Manajemen Pengguna / Tambah Pengguna`), dan membungkus `<UserForm>` di dalam kartu terpusat **Opsi A (`mx-auto max-w-xl`)**. |
| `UserForm.tsx` | **Stateful Organism** | Mengelola state `react-hook-form` + `zodResolver`, mutasi `useCreateUser`/`useUpdateUser`, query `useRoleOptions` & `useVendorOptions`, banner ringkasan error `role="alert"`, grid 2 kolom responsif (`Nama Pengguna` + `Employee ID`, `Nama Lengkap` + `Email`), serta mendukung `variant?: "page" | "dialog"` (default `"dialog"`). |
| `VendorUserFormPage.tsx` | **Container (Page)** | Mengelola query `getVendorUserOptions` & `getVendorUser`, merender `<SettingsBreadcrumb>` (`Pengaturan / User Vendor / Tambah|Ubah User Vendor`), menangani 4 status UI halaman, dan membungkus `<VendorUserForm>` di dalam kartu terpusat **Opsi A (`mx-auto max-w-2xl`)**. |
| `VendorBranchEditPage.tsx` | **Container (Page)** | Mengelola query detail cabang & mutasi maker-checker `updateBranch`, merender `<SettingsBreadcrumb>` (`Pengaturan / Daftar Vendor / Detail Vendor / Ubah Cabang`), dan membungkus form di dalam kartu terpusat **Opsi A (`mx-auto max-w-xl`)**. |

---

## 2. Spesifikasi Teknis per Bagian (`S2`–`S4`)

### `S2` — Komponen `SettingsBreadcrumb` & Integrasi `PageHeader` di Seluruh Menu Pengaturan

1. **Kontrak Props `SettingsBreadcrumb.tsx`**:
   ```tsx
   export interface SettingsBreadcrumbItem {
     label: string;
     to?: string;
     params?: Record<string, string>;
     search?: Record<string, unknown>;
     /** Optional accessible aria-label override if needed by tests/screen readers */
     ariaLabel?: string;
   }

   export interface SettingsBreadcrumbProps {
     items: SettingsBreadcrumbItem[];
   }
   ```
2. **Struktur DOM & Styling (`SettingsBreadcrumb`)**:
   - `<nav aria-label="Breadcrumb">`
   - `<ol className="flex flex-wrap items-center gap-1.5 text-xs font-medium text-[var(--n-500)]">`
   - Setiap item link (`item.to` terdefinisi):
     - `<Link to={item.to} params={item.params} search={item.search} className="inline-flex items-center min-h-[28px] rounded-[var(--radius-sm)] px-1 -mx-1 text-[var(--n-600)] transition-colors duration-150 hover:bg-[var(--red-50)] hover:text-[var(--red-600)] focus-visible:ring-2 focus-visible:ring-[var(--red-100)] outline-none">`
   - Pemisah antar item: `<li aria-hidden="true" className="text-[var(--n-400)] select-none">/</li>`
   - Item aktif terakhir (`!item.to`):
     - `<li aria-current="page" className="font-semibold text-[var(--n-900)]">{item.label}</li>`
3. **Pemetaan Jalur Breadcrumb pada 20 Halaman `/settings/*`**:
   - **15 Halaman Level-2** (`AdminUsersPage`, `VendorUsersPage`, `RoleManagementPage`, `RbacUsersPage`, `RbacDelegationsPage`, `RbacLeavesPage`, `RbacPoliciesPage`, `AdminVendorsPage`, `PksListPage`, `AdminPksTypesPage`, `AdminATMsPage`, `AdminRegionsPage`, `AdminAcmAreasPage`, `AdminHolidaysPage`, `MasterDataIOPage`):
     - Menghapus `<BackLink to="/settings" label="Kembali ke Pengaturan" />` yang terpisah.
     - Menyertakan `breadcrumbs={[{ label: "Pengaturan", to: "/settings" }, { label: "<Judul Halaman>" }]}` pada `<PageHeader>`.
   - **2 Halaman Detail Level-3**:
     - `VendorHeader.tsx`: Menghapus `<Button variant="ghost">← Kembali ke daftar</Button>`, memakai `breadcrumbs={[{ label: "Pengaturan", to: "/settings" }, { label: "Daftar Vendor", to: "/settings/admin/vendors", search: {} }, { label: vendor ? vendor.code : "Detail Vendor" }]}`.
     - `VendorBranchDetailPage.tsx`: Menghapus `<Button variant="ghost">← Kembali ke daftar cabang</Button>`, memakai `breadcrumbs={[{ label: "Pengaturan", to: "/settings" }, { label: "Daftar Vendor", to: "/settings/admin/vendors", search: {} }, { label: "Detail Vendor", to: "/settings/admin/vendors/$vendorId", params: { vendorId: String(vendorId) }, search: {} }, { label: branch ? branch.branch_code : "Detail Cabang" }]}`.
   - **3 Halaman Form Level-3**:
     - `CreateUserPage.tsx`: `Pengaturan` (`/settings`) `/` `Manajemen Pengguna` (`/settings/admin/users`) `/` `Tambah Pengguna`
     - `VendorUserFormPage.tsx`: `Pengaturan` (`/settings`) `/` `User Vendor` (`/settings/admin/vendor-users`) `/` `Tambah User Vendor` (atau `Ubah User Vendor`)
     - `VendorBranchEditPage.tsx`: `Pengaturan` (`/settings`) `/` `Daftar Vendor` (`/settings/admin/vendors`) `/` `Detail Vendor` (`/settings/admin/vendors/$vendorId`) `/` `Ubah Cabang`

---

### `S3` — Spesifikasi Kartu Form Terpusat Opsi A (`CreateUserPage`, `VendorUserFormPage`, `VendorBranchEditPage`)

1. **Kontainer Luar Halaman Form**:
   - Wrapper halaman: `<div className="flex flex-col gap-4 p-6">`
   - Kontainer terpusat:
     - `CreateUserPage.tsx` & `VendorBranchEditPage.tsx`: `<div className="mx-auto w-full max-w-xl flex flex-col gap-3">`
     - `VendorUserFormPage.tsx`: `<div className="mx-auto w-full max-w-2xl flex flex-col gap-3">`
2. **Struktur Kartu Tunggal Opsi A**:
   - **Bingkai Kartu**: `rounded-[var(--radius-lg)] border border-[var(--n-200)] bg-[var(--n-0)] overflow-hidden`
   - **Card Header**:
     - Kelas: `border-b border-[var(--n-200)] px-6 py-5 flex items-start justify-between gap-4`
     - Sisi Kiri:
       - `<h1 className="text-xl font-bold tracking-tight text-[var(--n-900)]">{title}</h1>`
       - Sub-deskripsi `<p className="text-xs text-[var(--n-600)] mt-1">...`:
         - Pada `CreateUserPage`: *"Pengguna baru memakai login LDAP (internal). Akun vendor dibuat di menu [User Vendor](/settings/admin/vendor-users)."* (memastikan tautan `User Vendor` dengan `href="/settings/admin/vendor-users"` berada di lokasi yang prominen dan tetap lulus unit test).
         - Pada `VendorUserFormPage`: *"Daftarkan atau perbarui akun lokal khusus pengguna portal vendor beserta cakupan cabang dan khazanah (vault)."*
         - Pada `VendorBranchEditPage`: *"Perubahan diajukan untuk persetujuan (maker-checker), belum langsung berlaku."*
     - Sisi Kanan (Badge Konteks):
       - Pada `CreateUserPage`: `<span className="shrink-0 rounded-[var(--radius-sm)] border border-[var(--n-200)] bg-[var(--n-50)] px-2.5 py-1 font-mono text-xs font-medium text-[var(--n-700)]">Auth: LDAP</span>`
   - **Card Body**: `p-6`
   - **Card Footer (Terintegrasi di Bawah Form)**:
     - Kelas: `border-t border-[var(--n-200)] bg-[var(--n-50)] px-6 py-4 -mx-6 -mb-6 mt-2 flex flex-wrap items-center justify-between gap-3` (saat `variant="page"`).
     - Sisi Kiri: `<span className="text-xs text-[var(--n-500)]">Tekan <kbd className="rounded border border-[var(--n-300)] bg-[var(--n-0)] px-1.5 py-0.5 font-mono text-[11px] text-[var(--n-700)]">Esc</kbd> atau Batal untuk kembali</span>`
     - Sisi Kanan: Tombol `Batal` (`variant="secondary"`) dan `Simpan` / `Daftarkan` (`variant="primary"`).
3. **Dukungan Tombol `Escape`**:
   - Pada `CreateUserPage`, `VendorUserFormPage` (saat dialog password sementara belum terbuka), dan `VendorBranchEditPage`, menekan tombol `Escape` (ketika fokus tidak berada pada elemen `<select>` yang sedang terbuka dan mutasi tidak sedang `isPending`) memanggil fungsi batal/kembali ke halaman induk.

---

### `S4` — Spesifikasi `UserForm.tsx` & `useRoleOptions.ts` (Grid 2 Kolom, ARIA & 4 Status Wajib UI)

1. **Peningkatan `useRoleOptions.ts`**:
   - Mengekspos `refetch: query.refetch` bersama `{ options, isLoading: query.isLoading, isError: query.isError, refetch: query.refetch }`.
2. **Grid Layout & Tipografi Label (`UserForm.tsx`)**:
   - Pada `mode === "create"`:
     - Baris 1 (`grid grid-cols-1 sm:grid-cols-2 gap-4`): **Nama Pengguna** (`font-mono`) + **Employee ID** (`font-mono`).
     - Baris 2 (`grid grid-cols-1 sm:grid-cols-2 gap-4`): **Nama Lengkap** + **Email**.
     - Baris 3: **Role** (`<select>`).
     - Baris 4: Checkbox **Karyawan internal** dengan sub-keterangan `(Pegawai tetap/kontrak bank)`.
   - Pada `mode === "edit"` (`UserFormDialog`):
     - Mempertahankan field `Auth Source` (disabled), `Vendor`, dan `Cabang` sesuai aturan bisnis Req 4.2, Req 9.1, dan Req 9.2.
   - **Tipografi Label (Hallmark Floor #9)**:
     - Mengganti `uppercase tracking-wider text-xs` dengan sentence-case `text-sm font-medium text-[var(--n-800)]`.
     - Menambahkan atribut `id`, `aria-invalid={Boolean(error)}`, dan `aria-describedby` tanpa mengubah teks label aksesibel (`Nama Pengguna`, `Nama Lengkap`, `Email`, `Role`, `Employee ID`, `Karyawan internal`) sehingga `screen.getByLabelText(...)` dan `control(...)` pada test tetap bekerja 100%.
3. **Penanganan 4 Status Wajib UI pada `CreateUserPage` / `UserForm`**:
   - **1. Loading State**:
     - Saat `useRoleOptions` berstatus `isLoading: true`, tampilkan indikator muat `"Memuat daftar role…"` di bawah/pada field `Role`.
     - Saat submit berlangsung (`isPending: true`), tombol `Batal` dan `Simpan` di-disable (`disabled={isPending}`).
   - **2. Empty State**:
     - Saat `!isLoading && !isError && roleOptions.length === 0`, tampilkan pesan bantu di bawah dropdown `Role`: *"Belum ada role portal internal yang tersedia."*
   - **3. Error State**:
     - Saat `useRoleOptions` berstatus `isError: true`, tampilkan pesan error inline dengan `role="alert"` (`"Gagal memuat daftar role"`) beserta tombol `<Button type="button" variant="secondary" onClick={() => void refetchRoleOptions()}>Coba lagi</Button>`.
     - Saat validasi gagal setelah submit (`submitCount > 0 && errorEntries.length > 0`), tampilkan banner ringkasan error `role="alert"` dengan ikon `AlertCircle` (`aria-hidden="true"`) di bagian atas form.
   - **4. Maker-Checker Pending (`202 Accepted`) / Audit Feedback**:
     - Pada `VendorBranchEditPage.tsx` (yang menggunakan maker-checker `202 Accepted`), toast sukses menampilkan `pendingApprovalMessage()` dan deskripsi kartu menyatakan perubahan masuk ke antrean persetujuan Checker.
     - Pada `CreateUserPage.tsx` (`POST /admin/users` — direct apply + atomic `audit_logs`), badge header kartu menampilkan `Auth: LDAP` dan toast sukses menampilkan `"Pengguna berhasil dibuat"`.

---

## 3. Arsitektur Design Tokens 3-Lapis & Tipografi (`S5`)

Seluruh komponen wajib memakai CSS Custom Properties yang sudah dideklarasikan di `CompanyPortal-Vite` (dilarang menggunakan hex literal atau font CDN eksternal):

| Lapis Token | Nama Token CSS | Nilai / Peruntukan pada Layar Pengaturan |
| :--- | :--- | :--- |
| **Surface (60%)** | `--n-50` | Latar kanvas halaman pengaturan |
| **Surface (60%)** | `--n-0` | Permukaan kartu form Opsi A (`bg-[var(--n-0)]`) dan latar input aktif |
| **Surface (60%)** | `--n-100` | Latar input `disabled` / `readOnly` dan badge netral |
| **Border & Ink (30%)** | `--n-200`, `--n-300` | Border kartu (`--n-200`), garis pemisah header/footer kartu, dan border input (`--n-300`) |
| **Border & Ink (30%)** | `--n-900`, `--n-800`, `--n-600`, `--n-500` | Judul halaman (`--n-900`), label input & teks isi (`--n-800`), deskripsi seksi & breadcrumb link (`--n-600`), hint (`--n-500`) |
| **Brand Accent (10% — Hue 29)** | `--red-500`, `--red-600`, `--red-400`, `--red-100`, `--red-50` | Tombol CTA primer `Simpan` (`--red-500` hover `--red-600`), link `User Vendor` & hover breadcrumb (`--red-600` / `--red-50`), fokus ring (`--red-400` + `--red-100`), checkbox `accent-[var(--red-500)]` |
| **Danger / Error (Hue 12)** | `--danger-fg` | Border input invalid (`aria-[invalid=true]:border-[var(--danger-fg)]`), teks pesan error field, dan alert gagal muat |
| **Radius & Spacing (4pt)** | `--radius-sm` (`4px`), `--radius-md` (`6px`), `--radius-lg` (`10px`) | Badge/breadcrumb (`--radius-sm`), input & button (`--radius-md`), kartu form Opsi A (`--radius-lg`) |
| **Typography** | `Plus Jakarta Sans` (body/heading) & `JetBrains Mono` (`font-mono`) | `font-mono` pada input `Nama Pengguna`, `Employee ID`, kode cabang, dan badge `Auth: LDAP` |

---

## 4. Responsive Breakpoints & Tabel Copywriting (`S6`)

### 4.1 Responsive Breakpoints

| Breakpoint | Lebar Viewport | Perilaku Layout Opsi A & Breadcrumb |
| :--- | :--- | :--- |
| **Desktop** | $\ge 1280\text{px}$ | Kartu form terpusat (`mx-auto max-w-xl` / `576px` atau `max-w-2xl` / `672px`), pasangan field tampil 2 kolom (`sm:grid-cols-2 gap-4`), footer menampilkan petunjuk `Esc` di kiri dan tombol aksi di kanan. |
| **Laptop / Tablet** | $768\text{px} - 1279\text{px}$ | Kartu form tetap terpusat dengan padding halaman `p-6`, pasangan field tetap 2 kolom, breadcrumb membungkus otomatis (`flex-wrap`) bila panjang. |
| **Mobile** | $< 640\text{px}$ | Pasangan field otomatis turun menjadi 1 kolom (`grid-cols-1`), seluruh kontrol input dan tombol mempertahankan tinggi sentuh minimum `min-h-[44px]`. |

### 4.2 Tabel Copywriting Standar

| Lokasi | Teks Copywriting (Bahasa Indonesia) |
| :--- | :--- |
| **Breadcrumb Level-2** | `Pengaturan / <Nama Menu>` |
| **Breadcrumb Tambah Pengguna** | `Pengaturan / Manajemen Pengguna / Tambah Pengguna` |
| **Sub-judul Kartu Tambah Pengguna** | `Pengguna baru memakai login LDAP (internal). Akun vendor dibuat di menu User Vendor.` |
| **Hint `Nama Pengguna`** | `Sesuai username direktori LDAP.` |
| **Hint `Employee ID`** | `Nomor Induk Pegawai (NIP).` |
| **Loading Role** | `Memuat daftar role…` |
| **Error Role** | `Gagal memuat daftar role.` + tombol `Coba lagi` |
| **Empty Role** | `Belum ada role portal internal yang tersedia.` |
| **Footer Shortcut Hint** | `Tekan Esc atau Batal untuk kembali` |

---

## 5. Strategi Kompatibilitas Pengujian Otomatis (`S7`)

Karena sebelumnya terdapat unit test yang memeriksa keberadaan `<BackLink>` secara spesifik (seperti `backLinkPlacement.test.tsx`, `CreateUserPage.test.tsx`, dan `AdminPksTypesPage.test.tsx`), implementasi pada Tahap 4 (`tasks.md`) wajib:
1. Memastikan setiap link induk pada `<SettingsBreadcrumb>` tetap merender elemen `<a>` (`<Link>`) dengan `href` yang tepat (`/settings` untuk halaman Level-2, `/settings/admin/users` untuk `CreateUserPage`, `/settings/admin/vendor-users` untuk `VendorUserFormPage`, dan `/settings/admin/vendors` untuk halaman vendor).
2. Memperbarui asersi di `backLinkPlacement.test.tsx` dan `CreateUserPage.test.tsx` agar menguji keberadaan navigasi breadcrumb induk (`role="navigation", name="Breadcrumb"` dengan link `Pengaturan` menuju `/settings` atau `Manajemen Pengguna` menuju `/settings/admin/users`) sesuai desain Opsi A yang disetujui user.
3. Mempertahankan 100% kompatibilitas DOM pada `UserForm.tsx` untuk selector `getByLabelText("Nama Pengguna")`, `getByLabelText("Nama Lengkap")`, `getByLabelText("Email")`, `getByLabelText("Role")`, `getByLabelText("Employee ID")`, serta struktur `<label><span>{label}</span>{children}</label>` yang dipakai oleh helper `control(label)` di `UserFormDialog.test.tsx`.
