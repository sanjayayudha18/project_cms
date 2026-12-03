# Requirements Document

> Status: accepted 2026-11-25 (PO) — Introduction + Open Questions ("Terima, lanjut tahap 2"); Glossary + Requirements EARS ("Terima, lanjut design")
> Revisi 2026-11-25: R10.1 dan R10.4 disesuaikan dengan DD1 dan DD2 design (PO: "terima DD1 dan DD2").
## Introduction

**Masalah (kata pemohon, 2026-11-25).** User portal vendor saat ini hanya bisa di-assign ke satu cabang vendor, belum ke vault. Pemohon ingin memastikan setiap user vendor bisa di-assign sesuai cabang vendor dan vault-nya, dan meminta menu dan form khusus untuk pendaftaran user vendor.

**Outcome yang diinginkan.** Admin mendaftarkan user vendor lewat satu menu dan form khusus, sekaligus menentukan cabang dan vault yang boleh diurus user itu. Sistem lalu membatasi akses user tersebut sesuai assignment itu, mulai dari upload DSR.

**Kondisi kode saat ini (dicek 2026-11-25):**
- `users.vendor_branch_id` (migrasi `032`) mengikat user vendor ke **satu** cabang. Nilai NULL berarti user berlaku untuk seluruh vendor. FK komposit `users_vendor_branch_owner_fk` memastikan cabang itu milik vendor user. Tidak ada kolom atau tabel yang mengikat user ke vault (`vendor_vaults`).
- Pembuatan user vendor saat ini memakai layar umum Admin Users (`frontend/CompanyPortal-Vite/src/features/admin-users/`: `CreateUserPage`, `UserForm` dengan field "Cabang"). API-nya `/api/v1/admin/users`, dijaga `RequireRoles("APPACCESS", "ADMIN")` dan dicek ulang di `auth.UserAdminService`. Perubahan langsung berlaku tanpa maker-checker (CLAUDE.md Sec 12, `admin/users`). User lokal baru mendapat password sementara dan `must_change_password=true`.
- Role vendor yang ada: `VENDOR-USER`, `VENDOR-ATM-USER` (pihak replenish), `VENDOR-VAULT-USER` (pihak vault). Sejak migrasi `047`, role vendor punya `roles.portal='vendor'` dan `roles.party_scope` (⊆ `replenish`, `vault`).
- Batasan cabang (`users.vendor_branch_id`) sudah dipakai di Orders (`vendor_party.go`, `replenishment_read.go`) dan untuk penerima notifikasi (`notifications.sql`).
- Upload DSR (`backend/internal/handler/dsr_upload_handler.go`, `vendorContext()`) hanya membaca `vendor_id`. User yang di-pin ke cabang A tetap bisa mengunggah DSR untuk vault cabang B milik vendor yang sama. Spec `dsr-universal-template` (sel `Vault`, R6.4) memvalidasi vault terhadap semua vault aktif milik vendor, bukan per user.
- Kontak vendor (`vendor_pics`) adalah data master terpisah dari `users` dan tidak bisa login.

**Ruang lingkup (usulan, menunggu PO):**
- Menu dan form khusus pendaftaran user vendor di portal internal.
- Assignment user vendor ke cabang dan vault.
- Penegakan assignment vault pada upload DSR. Area lain (Orders, realisasi, notifikasi) menunggu keputusan PO (lihat Open Questions).

**Tidak termasuk (usulan):**
- Pendaftaran mandiri oleh vendor (self-registration) dari portal vendor, kecuali PO memutuskan lain.
- Perubahan alur login vendor (local credentials ke JWT) dan perubahan user internal (LDAP).
- Perubahan `vendor_pics`.

**Area sensitif (CLAUDE.md Sec 4 #7):** auth dan RBAC (siapa bisa membuat user dan apa yang boleh diakses user vendor), skema baru (tabel atau kolom assignment vault), dan migrasi data bila user lama harus diberi assignment. Spec ini wajib melalui rantai Kiro penuh dengan security review.

**Keterkaitan:** spec `dsr-universal-template` (wave 0 belum dijalankan). Aturan vault per user di spec ini akan mempersempit validasi sel `Vault` di sana. Urutan pengerjaan kedua spec perlu diputuskan (Open Question 9).

## Open Questions

> PO 2026-11-25: "semua open question saya ikut saran/rekomendasi". Setiap jawaban di bawah adalah saran AI yang diterima PO.

1. ✅ DIPUTUSKAN PO 2026-11-25 (D1, ikut saran AI): **siapa yang mendaftarkan.** Hanya admin internal `APPACCESS`/`ADMIN`, sama seperti `/api/v1/admin/users` hari ini, dicek di route dan service layer. Tidak ada pendaftaran dari portal vendor.
2. ✅ DIPUTUSKAN PO 2026-11-25 (D2, ikut saran AI): **tanpa maker-checker.** Langsung berlaku seperti `admin/users` (Sec 12), dengan `audit_logs` (before/after) ditulis dalam **transaksi yang sama**; audit gagal berarti rollback.
3. ✅ DIPUTUSKAN PO 2026-11-25 (D3, ikut saran AI): **menu baru "User Vendor"** di bawah Pengaturan (key katalog baru, misalnya `settings.vendor-users`, terkunci untuk `APPACCESS`/`ADMIN` seperti `/admin/users`). Menu ini menangani daftar, buat, ubah assignment, nonaktifkan, dan reset password user vendor. Layar Admin Users umum tetap menampilkan user vendor, tetapi pembuatan user vendor dipindah ke menu baru dan baris user vendor menautkan ke menu itu.
4. ✅ DIPUTUSKAN PO 2026-11-25 (D4, ikut saran AI): **satu user, satu cabang, sebagian atau semua vault cabang itu.** User vendor yang di-assign vault wajib punya `vendor_branch_id`; vault yang dipilih harus vault aktif di cabang itu (bisa banyak). Satu vault boleh di-assign ke banyak user. Tidak ada assignment lintas cabang, supaya konsisten dengan `vendor_branch_id` yang sudah dipakai Orders dan notifikasi.
5. ✅ DIPUTUSKAN PO 2026-11-25 (D5, ikut saran AI): **tanpa baris assignment vault = semua vault dalam cakupan user** (semua vault cabangnya bila `vendor_branch_id` terisi, semua vault vendor bila NULL), sama dengan arti NULL hari ini, sehingga user lama tidak rusak. Di form, admin memilih secara eksplisit "Semua vault cabang" atau daftar vault tertentu.
6. ✅ DIPUTUSKAN PO 2026-11-25 (D6, ikut saran AI): **`users.vendor_branch_id` tetap dipakai**, tidak diganti. Assignment vault berlaku untuk semua role vendor (`roles.portal='vendor'`), tidak bergantung pada `party_scope`. Usulan tabel baru (diputuskan di tahap design): `user_vendor_vaults (user_id, vendor_vault_id, vendor_branch_id, created_at, created_by)` dengan FK komposit ke `vendor_vaults (id, vendor_branch_id)` (constraint `vendor_vaults_id_branch_uq`, migrasi `030`, sudah ada).
7. ✅ DIPUTUSKAN PO 2026-11-25 (D7, ikut saran AI): **area penegakan tahap ini: upload DSR saja** (dry-run dan commit: sel `Vault` harus vault dalam cakupan user) **dan daftar/detail upload DSR di portal vendor** (hanya file untuk vault dalam cakupan). Orders, realisasi, dan notifikasi tetap per cabang seperti sekarang. Laporan DSR telat adalah laporan internal per vendor/vault, tidak berubah.
8. ✅ DIPUTUSKAN PO 2026-11-25 (D8, ikut saran AI): **isi form:** username, nama lengkap, email, telepon (opsional), vendor, cabang, role (hanya role `portal='vendor'`), dan vault (pilihan "Semua vault cabang" atau multi-pilih). **Password awal** dibuat sistem dan ditampilkan sekali ke admin dengan `must_change_password=true`, sama seperti sekarang. Password tidak dikirim lewat email.
9. ✅ DIPUTUSKAN PO 2026-11-25 (D9, ikut saran AI): **jalankan wave 0 `dsr-universal-template` lebih dulu.** Task di wave itu tidak menyentuh area spec ini. Penyempitan vault per user ditambahkan oleh spec ini di atas `read_validated` setelah validator template selesai (task 3.2 di sana), tanpa mengubah kontrak template.
10. ✅ DIPUTUSKAN PO 2026-11-25 (D10, ikut saran AI): **tanpa migrasi data untuk user lama.** Karena D5, user lama tanpa baris assignment tetap mengakses semua vault dalam cakupannya. Admin mempersempit secara manual lewat menu baru bila perlu.
11. ✅ DIPUTUSKAN PO 2026-11-25 (D11, ikut saran AI): **vault nonaktif atau pindah cabang: baris dibiarkan dan diabaikan saat dibaca.** Cakupan efektif hanya menghitung vault aktif yang masih berada di cabang user. Penonaktifan vault tidak diblokir. Bila semua vault yang di-assign ternyata tidak berlaku, user **tidak** otomatis melebar ke semua vault; ia tidak bisa mengunggah DSR sampai admin memperbarui assignment, dan layar User Vendor menandai assignment yang tidak berlaku.
12. ✅ DIPUTUSKAN PO 2026-11-25 (D12, ikut saran AI): **audit lewat `audit_logs` saja** (aksi buat, ubah assignment, nonaktifkan, reset password; before/after). Tidak ada layar riwayat dan tidak ada ekspor CSV di spec ini.

## Glossary

- **VendorUser**: baris `users` dengan role `portal='vendor'` (`roles.portal`, migrasi `047`) dan `auth_source='local'`.
- **VendorUserAdmin**: pengguna internal dengan role `APPACCESS` atau `ADMIN`.
- **VendorUserMenu**: menu "User Vendor" di bawah Pengaturan pada CompanyPortal, key katalog `settings.vendor-users` (Locked, seperti `settings.users`).
- **VendorUserAPI**: endpoint backend ATM untuk daftar, pendaftaran, ubah assignment, aktif/nonaktif, dan reset password VendorUser.
- **VendorUserForm**: form pendaftaran dan ubah VendorUser di VendorUserMenu.
- **VaultAssignment**: baris yang mengikat satu VendorUser ke satu `vendor_vaults` di cabang VendorUser itu (tabel baru, nama final di design; usulan `user_vendor_vaults`).
- **VaultScope**: himpunan vault yang boleh diurus VendorUser, dihitung saat dibaca (Requirement 6).
- **AdminUsersScreen**: layar dan API umum Admin Users yang sudah ada (`/api/v1/admin/users`, `features/admin-users`).
- **DsrUploadFlow**: upload DSR vendor (`/api/v1/dsr/uploads`, dry-run dan confirm/commit, `service_dsr_etl`).
- **DsrUploadList**: daftar dan detail upload DSR di portal vendor (`GET /api/v1/dsr/uploads`, `/uploads/daily/{fileId}`, `/uploads/rencana-isi/{fileId}`).

## Requirements

### Requirement 1: Menu User Vendor

**User Story:** Sebagai VendorUserAdmin, saya ingin satu menu khusus untuk user vendor, supaya pendaftaran dan assignment vault tidak tercampur dengan user internal.

#### Acceptance Criteria

1. THE VendorUserMenu SHALL tampil di bawah Pengaturan hanya untuk VendorUserAdmin (D1, D3).
2. THE VendorUserMenu SHALL terdaftar di katalog `menu_features` dengan key `settings.vendor-users` sebagai Locked key yang tidak bisa diberikan ke role lain lewat Role Management.
3. IF pengguna bukan VendorUserAdmin memanggil VendorUserAPI, THEN THE VendorUserAPI SHALL menolak dengan 403, dicek di middleware route DAN di service layer.
4. IF pemanggil tidak terautentikasi, THEN THE VendorUserAPI SHALL menolak dengan 401.

### Requirement 2: Daftar user vendor

**User Story:** Sebagai VendorUserAdmin, saya ingin melihat semua user vendor beserta cabang dan vault-nya, supaya saya tahu siapa mengurus vault mana.

#### Acceptance Criteria

1. WHEN VendorUserAdmin membuka VendorUserMenu, THE VendorUserAPI SHALL mengembalikan daftar VendorUser dengan username, nama, email, vendor, cabang, role, status aktif, dan ringkasan VaultScope ("Semua vault cabang", "Semua vault vendor", atau daftar nama vault).
2. THE VendorUserAPI SHALL mendukung filter vendor, cabang, status aktif, dan pencarian teks (username, nama, email), dengan paginasi.
3. WHEN VendorUser punya VaultAssignment tetapi tidak satu pun vault-nya berlaku (Requirement 6.4), THE VendorUserAPI SHALL menandai baris itu, dan THE VendorUserMenu SHALL menampilkan tanda dengan ikon dan teks, bukan hanya warna.
4. THE VendorUserAPI SHALL membaca daftar dari read replica.

### Requirement 3: Pendaftaran user vendor

**User Story:** Sebagai VendorUserAdmin, saya ingin mendaftarkan user vendor lengkap dengan cabang dan vault-nya dalam satu form, supaya user langsung bekerja dengan cakupan yang benar.

#### Acceptance Criteria

1. THE VendorUserForm SHALL memuat field username, nama lengkap, email, telepon (opsional), vendor, cabang, role, dan pilihan vault ("Semua vault cabang" atau multi-pilih vault) (D8).
2. THE VendorUserForm SHALL hanya menawarkan role aktif dengan `roles.portal='vendor'`, vendor aktif, cabang aktif milik vendor terpilih, dan vault aktif milik cabang terpilih.
3. WHEN VendorUserAdmin mengirim form yang valid, THE VendorUserAPI SHALL membuat VendorUser dengan `auth_source='local'`, `must_change_password=true`, password sementara buatan sistem, dan VaultAssignment sesuai pilihan, dalam satu transaksi bersama `audit_logs` (before/after), lalu langsung berlaku tanpa maker-checker (D2).
4. WHEN pendaftaran berhasil, THE VendorUserForm SHALL menampilkan password sementara satu kali kepada VendorUserAdmin, dan THE VendorUserAPI SHALL tidak menyimpan password itu sebagai teks, tidak menulisnya ke `audit_logs`, dan tidak mencatatnya ke log.
5. IF role bukan role `portal='vendor'`, role termasuk role istimewa (`pkg/userrules.PrivilegedRoles`), cabang bukan milik vendor, atau vault bukan vault aktif milik cabang terpilih, THEN THE VendorUserAPI SHALL menolak dengan 422 yang menyebut field yang salah, tanpa membuat baris apa pun.
6. IF username atau email sudah dipakai, THEN THE VendorUserAPI SHALL menolak dengan 409 yang menyebut field itu (aturan `pkg/userrules`).
7. IF pilihan vault berupa daftar tertentu, THEN THE VendorUserAPI SHALL mewajibkan cabang terisi dan minimal satu vault (D4).
8. IF audit gagal ditulis, THEN THE VendorUserAPI SHALL membatalkan seluruh transaksi.

### Requirement 4: Ubah cabang dan vault user vendor

**User Story:** Sebagai VendorUserAdmin, saya ingin mengubah cabang dan vault seorang user vendor, supaya cakupannya mengikuti tugas terbaru.

#### Acceptance Criteria

1. WHEN VendorUserAdmin menyimpan perubahan nama, email, telepon, role, cabang, atau pilihan vault, THE VendorUserAPI SHALL menerapkannya langsung dalam satu transaksi bersama `audit_logs` (before/after, termasuk daftar vault sebelum dan sesudah).
2. WHEN cabang diubah, THE VendorUserAPI SHALL menghapus seluruh VaultAssignment lama dalam transaksi yang sama dan menerapkan pilihan vault baru untuk cabang baru.
3. THE VendorUserAPI SHALL tidak mengizinkan perubahan vendor dan username VendorUser.
4. IF data yang dikirim melanggar Requirement 3.5 atau 3.7, THEN THE VendorUserAPI SHALL menolak dengan 422 tanpa mengubah apa pun.
5. WHEN VaultAssignment berubah, THE VaultScope baru SHALL berlaku pada request DsrUploadFlow dan DsrUploadList berikutnya tanpa VendorUser perlu login ulang.

### Requirement 5: Aktif, nonaktif, dan reset password

**User Story:** Sebagai VendorUserAdmin, saya ingin menonaktifkan, mengaktifkan, dan me-reset password user vendor dari menu yang sama.

#### Acceptance Criteria

1. THE VendorUserMenu SHALL menyediakan aksi nonaktifkan, aktifkan, dan reset password dengan perilaku yang sama seperti AdminUsersScreen (soft-disable, password sementara ditampilkan satu kali, `must_change_password=true`), masing-masing dengan `audit_logs` dalam transaksi yang sama.
2. THE VendorUserAPI SHALL tidak menghapus baris `users` secara fisik (soft-delete saja).
3. WHEN VendorUser dinonaktifkan, THE VendorUserAPI SHALL mempertahankan VaultAssignment-nya.

### Requirement 6: Cakupan vault efektif (VaultScope)

**User Story:** Sebagai PO, saya ingin aturan cakupan vault yang jelas dan tidak melebar diam-diam.

#### Acceptance Criteria

1. WHILE VendorUser tidak punya baris VaultAssignment dan `vendor_branch_id` terisi, THE VaultScope SHALL berisi semua vault aktif di cabang itu (D5).
2. WHILE VendorUser tidak punya baris VaultAssignment dan `vendor_branch_id` NULL, THE VaultScope SHALL berisi semua vault aktif milik vendornya (D5).
3. WHILE VendorUser punya baris VaultAssignment, THE VaultScope SHALL berisi hanya vault pada baris itu yang aktif, cabangnya aktif, dan masih berada di cabang VendorUser (D11).
4. IF VendorUser punya baris VaultAssignment tetapi tidak satu pun memenuhi Requirement 6.3, THEN THE VaultScope SHALL kosong dan SHALL tidak melebar ke semua vault (D11).
5. THE VaultScope SHALL dihitung dari data terbaru di DB pada setiap request yang memakainya, bukan dari claim JWT.
6. WHEN vault dinonaktifkan atau dipindah cabang, THE sistem SHALL tidak memblokir aksi itu karena VaultAssignment (D11).

### Requirement 7: Penegakan pada upload DSR

**User Story:** Sebagai PO, saya ingin user vendor hanya bisa mengunggah DSR untuk vault yang menjadi tugasnya.

#### Acceptance Criteria

1. WHEN VendorUser mengunggah DSR, THE DsrUploadFlow SHALL memeriksa bahwa vault pada file (sel `Vault` Template_Universal, spec `dsr-universal-template`) ada di VaultScope pengunggah, baik saat dry-run maupun saat commit (D7).
2. IF vault pada file tidak ada di VaultScope pengunggah, THEN THE DsrUploadFlow SHALL menolak file dengan error berbahasa Indonesia yang menyebut nama vault itu, tanpa menulis ke `dsr_uploads`, `dsr_daily_rows`, `dsr_rencana_isi_rows`, maupun `dsr_receipts`.
3. IF VaultScope pengunggah kosong, THEN THE DsrUploadFlow SHALL menolak upload dengan pesan bahwa user belum punya vault yang berlaku dan harus menghubungi admin.
4. THE DsrUploadFlow SHALL menentukan pengunggah dari token di sisi server dan memeriksa ulang VaultScope saat commit, bukan dari data yang dikirim browser.
5. WHEN file lolos pemeriksaan VaultScope, THE DsrUploadFlow SHALL berperilaku sama seperti sebelum spec ini (termasuk idempotensi per checksum).

### Requirement 8: Penegakan pada daftar dan detail DSR

**User Story:** Sebagai VendorUser, saya hanya ingin melihat DSR untuk vault yang menjadi tugas saya.

#### Acceptance Criteria

1. WHEN VendorUser membuka DsrUploadList, THE DsrUploadList SHALL hanya menampilkan upload yang vault-nya ada di VaultScope VendorUser.
2. IF VendorUser meminta detail upload yang vault-nya di luar VaultScope, THEN THE DsrUploadList SHALL menjawab 404.
3. WHEN upload lama tidak bisa dikaitkan ke satu vault (file sebelum Template_Universal), THE DsrUploadList SHALL menampilkannya hanya kepada VendorUser yang VaultScope-nya mencakup semua vault vendor (Requirement 6.2). Cara mengaitkan upload ke vault ditentukan di design.

### Requirement 9: Konsistensi dengan Admin Users umum

**User Story:** Sebagai VendorUserAdmin, saya ingin satu jalur pembuatan user vendor, supaya aturan cabang dan vault tidak bisa dilewati.

#### Acceptance Criteria

1. THE AdminUsersScreen SHALL tetap menampilkan VendorUser di daftar, dengan tautan ke VendorUserMenu untuk mengelolanya (D3).
2. THE AdminUsersScreen SHALL tidak lagi menawarkan role `portal='vendor'` pada form buat user.
3. IF `POST /api/v1/admin/users` dipanggil dengan role `portal='vendor'`, THEN THE AdminUsersScreen API SHALL menolak dengan 422 yang mengarahkan ke VendorUserAPI.
4. IF `PUT /api/v1/admin/users/{id}` mencoba mengubah vendor, cabang, atau role VendorUser, THEN THE AdminUsersScreen API SHALL menolak dengan 422 yang mengarahkan ke VendorUserAPI.
5. THE perubahan ini SHALL tidak mengubah `backend-extapi` (ext-user-api IDM), yang tetap dibatasi `api_clients.assignable_roles`.

### Requirement 10: Data dan skema

**User Story:** Sebagai engineer, saya ingin perubahan skema yang minimal dan dijaga constraint DB.

#### Acceptance Criteria

1. THE VaultAssignment SHALL disimpan di satu tabel baru yang dijaga FK komposit ke cabang user (`users (id, vendor_branch_id)`) dan trigger saat baris ditulis yang menolak vault di luar cabang itu, sehingga DB menolak vault di luar cabang VendorUser saat ditulis tanpa memblokir pemindahan vault kelak (DD2, design). Nama tabel, kolom, dan constraint diusulkan di design dan disetujui sebelum migrasi (CLAUDE.md Sec 3).
2. THE VaultAssignment SHALL unik per (user, vault).
3. THE migrasi SHALL tidak membuat VaultAssignment untuk user yang sudah ada (D10).
4. THE migrasi SHALL menambah key `settings.vendor-users` ke katalog `menu_features` sebagai Locked key tanpa baris `role_permissions`, yang aksesnya dijaga role statis `APPACCESS`/`ADMIN` seperti `settings.users` (DD1, design).
5. THE migrasi SHALL dijalankan lewat `go run ./cmd/migrate up` dan memuat cara rollback untuk dev.

### Requirement 11: Keamanan

**User Story:** Sebagai engineer, saya ingin fitur ini tidak membuka celah akses.

#### Acceptance Criteria

1. THE VendorUserAPI SHALL tidak dapat dipanggil dengan token user vendor (role `portal='vendor'`).
2. THE VendorUserAPI SHALL mengembalikan 404 untuk id user yang bukan VendorUser, sehingga tidak bisa dipakai mengubah user internal.
3. THE VendorUserAPI SHALL tidak mengembalikan `password_hash` dan tidak mencatat password, token, atau isi body request ke log.
4. THE pesan error untuk VendorUser di DsrUploadFlow SHALL tidak membocorkan nama vault atau cabang lain di luar VaultScope-nya.

### Requirement 12: Pengujian

**User Story:** Sebagai engineer, saya ingin cakupan uji untuk RBAC, cakupan vault, dan penegakan DSR.

#### Acceptance Criteria

1. THE test suite SHALL memuat uji RBAC VendorUserAPI: 401 tanpa token, 403 untuk role internal lain dan untuk VendorUser, 200/201 untuk `ADMIN` dan `APPACCESS`, dicek di route dan service.
2. THE test suite SHALL memuat uji VaultScope untuk setiap kondisi Requirement 6 (tanpa baris dengan dan tanpa cabang, sebagian vault, vault nonaktif, vault pindah cabang, semua tidak berlaku).
3. THE test suite SHALL memuat uji pendaftaran dan ubah untuk setiap penolakan Requirement 3.5–3.8 dan 4.2–4.4, termasuk rollback saat audit gagal.
4. THE test suite SHALL memuat uji DsrUploadFlow: vault di dalam cakupan lolos, di luar cakupan ditolak saat dry-run dan saat commit, cakupan kosong ditolak.
5. THE test suite SHALL memuat uji DsrUploadList: hanya upload dalam cakupan yang tampil, detail di luar cakupan 404.
6. THE test suite SHALL memuat uji integrasi DB untuk constraint VaultAssignment (vault di luar cabang ditolak, unik per user dan vault), di-skip bila `DATABASE_URL` kosong.
7. THE test suite SHALL memuat uji komponen VendorUserForm dan VendorUserMenu (validasi, password sementara tampil sekali, tanda assignment tidak berlaku) dan uji bahwa AdminUsersScreen tidak menawarkan role vendor.
