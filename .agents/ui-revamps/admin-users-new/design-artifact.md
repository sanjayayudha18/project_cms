# Desain Artefak UI Revamp: Halaman Form & Navigasi Menu Pengaturan (`/settings/*`)

> Status: accepted 2026-12-03 (user)
> **Layar Target**:
> - **Halaman Form (Opsi A — Kartu Terpusat + Breadcrumb)**: `CreateUserPage`, `VendorUserFormPage`, `VendorBranchEditPage`
> - **Seluruh Sub-Halaman Menu Pengaturan (Breadcrumb Pengganti `BackLink`)**: 15 halaman Level-2 (`/settings/admin/*`, `/settings/rbac/*`, `/settings/roles`) + 2 halaman detail Level-3 (`VendorDetailPage`, `VendorBranchDetailPage`)
> **Skill Desain Frontend Pilihan User**: `hallmark` (*Opsi A: Centered Single Sheet Card + Interactive Breadcrumb Trail*)  
> **Dokumen Terkait**: [Audit](audit.md) (`accepted`) · [Brain Artifact Rencana Desain](file:///C:/Users/RB%20Yudha%20Rangga/.gemini/antigravity/brain/e81ab834-7b3c-46d1-9248-5a146ebabd2e/admin-users-new-revamp-plan.md) · [Prototipe HTML Interaktif](file:///C:/Users/RB%20Yudha%20Rangga/.gemini/antigravity/brain/e81ab834-7b3c-46d1-9248-5a146ebabd2e/admin-users-new-preview.html) · `ui-spec.md` *(Tahap 3)* · `tasks.md` *(Tahap 4)*

---

## 1. Keputusan Desain Pilihan User: Opsi A + Penyeragaman Menu Pengaturan

Berdasarkan arahan user:
1. **Desain Halaman Form Menggunakan Opsi A (Centered Single Sheet Card)**:
   - Kontainer terpusat (`mx-auto max-w-xl` untuk form standar / `max-w-2xl` untuk form dengan daftar pilihan vault seperti `VendorUserFormPage`).
   - **Satu Kartu Utuh (`rounded-xl border border-[var(--n-200)] bg-[var(--n-0)]`)** yang terdiri dari:
     - **Card Header**: Judul halaman, sub-deskripsi kontekstual (termasuk tautan ke `User Vendor` dan badge `Auth: LDAP` pada *Tambah Pengguna*), tanpa memecah layar menjadi banyak boks.
     - **Card Body**: Pasangan input 2 kolom (`sm:grid-cols-2`) untuk field pendek (`Nama Pengguna` + `Employee ID`, `Nama Lengkap` + `Email`), label *sentence-case* dengan penanda `(wajib)`, serta penanganan penuh 4 status UI (Loading, Empty, Error + Retry, dan Validation Error Summary).
     - **Card Footer (`bg-[var(--n-50)] border-t border-[var(--n-200)]`)**: Petunjuk tombol `Esc` di kiri serta tombol `Batal` dan `Simpan` di kanan.
2. **Penggantian Tombol `← Kembali ke ...` dengan Breadcrumb Interaktif di Seluruh Menu Pengaturan (`/settings/*`)**:
   - Menghapus duplikasi visual antara tombol `← Kembali ke Pengaturan` (`BackLink`) dan eyebrow `PENGATURAN` di bawahnya.
   - Mengintegrasikan jalur **Breadcrumb Interaktif** (`<nav aria-label="Breadcrumb">`) pada header seluruh halaman Pengaturan:
     - **Level 2 (Daftar/Modul)**: `Pengaturan / Manajemen Pengguna`, `Pengaturan / User Vendor`, `Pengaturan / Manajemen Role`, `Pengaturan / Daftar Vendor`, `Pengaturan / Daftar PKS`, `Pengaturan / Tipe PKS`, `Pengaturan / Master ATM`, `Pengaturan / Region`, `Pengaturan / Area ACM`, `Pengaturan / Hari Libur`, `Pengaturan / Import & Export Data Master`, `Pengaturan / Hierarki Pengguna`, `Pengaturan / Delegasi`, `Pengaturan / Cuti`, `Pengaturan / Kebijakan Persetujuan`.
     - **Level 3 (Form/Detail)**:
       - `Pengaturan / Manajemen Pengguna / Tambah Pengguna`
       - `Pengaturan / User Vendor / Tambah User Vendor` (dan `Ubah User Vendor`)
       - `Pengaturan / Daftar Vendor / {Kode · Nama Vendor}`
       - `Pengaturan / Daftar Vendor / {Vendor} / {Kode Cabang}`
       - `Pengaturan / Daftar Vendor / {Vendor} / Ubah Cabang`

---

## 2. Wireframe Standar Opsi A Across `/settings/*`

### 2.1 Halaman Form Level-3 (`CreateUserPage`, `VendorUserFormPage`, `VendorBranchEditPage`)

```text
+-----------------------------------------------------------------------------------+
|                        Pengaturan / Manajemen Pengguna / Tambah Pengguna          |
|                                                                                   |
|                        +-----------------------------------------------+          |
|                        | Tambah Pengguna                    [Auth:LDAP]|          |
|                        | Akun pegawai internal memakai login LDAP.     |          |
|                        | Akun vendor dibuat di menu User Vendor.       |          |
|                        |-----------------------------------------------|          |
|                        | Nama Pengguna (wajib)   Employee ID (wajib)   |          |
|                        | [ budi.santoso        ] [ E10492            ] |          |
|                        |                                               |          |
|                        | Nama Lengkap (wajib)    Email (wajib)         |          |
|                        | [ Budi Santoso        ] [ budi@cimbniaga... ] |          |
|                        |                                               |          |
|                        | Role (wajib)                                  |          |
|                        | [ ATM-USER — Operator Replenishment ATM     v]|          |
|                        |                                               |          |
|                        | [x] Karyawan internal (Pegawai tetap/kontrak) |          |
|                        |-----------------------------------------------|          |
|                        | Tekan Esc atau Batal       [ Batal ] [Simpan] |          |
|                        +-----------------------------------------------+          |
+-----------------------------------------------------------------------------------+
```

### 2.2 Halaman Daftar/Modul Level-2 (15 Halaman Menu Pengaturan)

```text
+-----------------------------------------------------------------------------------+
| Pengaturan / Manajemen Pengguna                                                   |
| Manajemen Pengguna                                            [ Tambah Pengguna ] |
| --------------------------------------------------------------------------------- |
| [ Cari nama/username... ] [ Role v ] [ Status v ]                                 |
| +-------------------------------------------------------------------------------+ |
| | Tabel Data ...                                                                | |
| +-------------------------------------------------------------------------------+ |
+-----------------------------------------------------------------------------------+
```

---

## 3. Human Gate 2 — Status Persetujuan
- [x] `audit.md` diperbarui dan disetujui (`accepted 2026-12-03`).
- [x] `design-artifact.md` diperbarui ke **Opsi A** dan diperluas mencakup penyeragaman navigasi & halaman form di seluruh menu Pengaturan (`/settings/*`).
- [ ] User mengonfirmasi (`accepted`) cakupan & desain **Tahap 2 (`design-artifact.md`)** untuk lanjut ke **Tahap 3 (`ui-spec.md`)**.
