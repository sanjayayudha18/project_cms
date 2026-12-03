# Implementation Plan: Vendor User Registration

> Status: accepted 2026-11-25 (PO, "Terima tasks")
## Overview

Urutan implementasi: skema dan fungsi cakupan lebih dulu (semua bagian lain memakainya), lalu query sqlc, service, dan handler admin. Penyempitan Admin Users umum dan perubahan frontend Admin Users berjalan paralel karena tidak berbagi berkas. Penegakan DSR di Go menyusul setelah skema ada. Penegakan DSR di Python menunggu task 3.2 dan 4.1 spec `dsr-universal-template` selesai (D9).

Pola yang dirujuk: `auth.UserAdminService` + `DeactivateUserService` (validasi, `pkg/userrules`), `audit.Writer.WriteTx` (audit dalam tx, pola Role Management), FK komposit pemilik cabang dari migrasi `032`, Locked key `settings.users` (migrasi `046`, `rolemgmt.LockedKeys`), dan fitur `features/admin-users/` di CompanyPortal.

Prasyarat yang dicek (2026-11-25): migrasi terakhir di repo `047_role_portal.sql`; `048` dipesan `dsr-universal-template`, jadi spec ini memakai `049`. Cek ulang sebelum membuat berkas. `vendor_vaults_id_branch_uq` (migrasi `030`) dan `audit.Writer.WriteTx` sudah ada. Tidak ada dependensi baru.

### Model Split

**Sonnet-runnable**
- 1.2 Tes integrasi fungsi cakupan dan trigger (Property 1, 2, 3) — Sonnet, Medium (needs Opus 1.1)
- 2. Query sqlc dan katalog key — Sonnet, Medium (needs Opus 1.1)
  - 2.1 Query `vendor_users_admin.sql`, `LockedKeys`, pengecualian `no_hard_delete_test`
- 3.2 Tes service (Property 4, 8) — Sonnet, Medium (needs Opus 3.1)
- 4. Handler, mount, dan OpenAPI — Sonnet, Medium (needs Opus 3.1)
  - 4.1 Handler + `main.go` + `openapi.yaml` + `gen:api`
  - 4.2 Tes handler (Property 7) dan kontrak OpenAPI
- 5.2 Tes Admin Users umum (Property 9) — Sonnet, Medium (needs Opus 5.1)
- 6.2 Tes DSR Go (Property 5 bagian Confirm, Property 6) — Sonnet, Medium (needs Opus 6.1)
- 7.2 Tes Python cakupan (Property 5) — Sonnet, Medium (needs Opus 7.1)
- 8. Frontend CompanyPortal — Sonnet, Medium
  - 8.1 API client, tipe, key, route, kartu Pengaturan (needs 4.1)
  - 8.2 Daftar user vendor (needs 8.1)
  - 8.3 Form dan `VaultPicker` (needs 8.1)
  - 8.4 Dialog password sementara dan aksi baris (needs 8.2, 8.3)
  - 8.5 Admin Users umum: tanpa role vendor, tautan ke menu baru
  - 8.6 Tes frontend (needs 8.4, 8.5)
- 9. Checkpoint — Sonnet, Medium (needs semua task kode dan tes)
- 10. Dokumentasi dan graph — Haiku, Low (needs 9)
- 11. Cek browser manual — Haiku, Low (dikerjakan user, needs 9)

**Opus-required**
- 1.1 Migrasi `049_vendor_user_vaults.sql` + rollback — Opus, High — skema auth, fungsi cakupan yang menjadi dasar RBAC vault, trigger
- 3.1 `VendorUserAdminService` — Opus, High — pembuatan akun, password sementara, audit dalam tx, RBAC di service
- 5.1 Penyempitan `UserAdminService` umum — Opus, High — mengubah perilaku endpoint auth yang sudah dipakai
- 6.1 Penegakan cakupan DSR di Go — Opus, High — kontrol akses data vendor (IDOR) pada daftar, detail, dan confirm
- 7.1 Penegakan cakupan di `read_validated` + `vendor_vault_id` — Opus, High — gerbang commit DSR dan pesan error yang tidak boleh membocorkan vault lain

Dependensi lintas grup: Opus 1.1 harus selesai sebelum Sonnet 1.2, Sonnet 2.1, dan Opus 6.1. Sonnet 2.1 harus selesai sebelum Opus 3.1 dan Opus 6.1 (keduanya memakai kode sqlc; 6.1 menjalankan `sqlc generate` lagi, jadi tidak paralel dengan 2.1). Opus 3.1 harus selesai sebelum Sonnet 4.1. Sonnet 4.1 (`gen:api`) harus selesai sebelum Sonnet 8.1. Opus 7.1 juga menunggu task 3.2 dan 4.1 spec `dsr-universal-template`.

## Tasks

- [ ] 1. Skema dan fungsi cakupan
  - _Requirements: 6.1, 6.2, 6.3, 6.4, 6.5, 6.6, 8.3, 10.1, 10.2, 10.3, 10.4, 10.5_
  - _Model: Opus, Effort: High — migrasi skema auth; fungsi cakupan dipakai Go dan Python untuk keputusan akses._
  - [x] 1.1 Buat `backend/migrations/049_vendor_user_vaults.sql` (cek nomor dulu) persis design: constraint `users_id_vendor_branch_uq`, tabel `user_vendor_vaults` (FK `user_vendor_vaults_user_branch_fk`, unik `user_vendor_vaults_user_vault_uq`, index vault), trigger `trg_user_vendor_vaults_branch_chk` (`BEFORE INSERT OR UPDATE`, tolak bila cabang vault ≠ `NEW.vendor_branch_id`), kolom `dsr_uploads.vendor_vault_id` (NULL, FK, tanpa backfill), fungsi `user_vault_scope` dan `user_vault_scope_is_vendor_wide`, baris `menu_features` `settings.vendor-users` tanpa `role_permissions`; `COMMENT ON` untuk tabel, kolom, dan fungsi; dalam transaksi; tanpa assignment untuk user lama. Buat `backend/scripts/dev/rollback_049_vendor_user_vaults.sql`. Hanya membuat berkas: `migrate up` ke dev menunggu OK user (Sec 4 #7)
    - _Requirements: 6.1, 6.2, 6.3, 6.4, 6.6, 8.3, 10.1, 10.2, 10.3, 10.4, 10.5_
  - [x] 1.2 Tes integrasi `backend/internal/repository/vendor_user_scope_integration_test.go` (`//go:build integration`, skip tanpa `DATABASE_URL`), Property 1, 2, 3: tabel kasus R6 (tanpa baris dengan dan tanpa cabang, sebagian vault, vault nonaktif, cabang nonaktif, vault pindah cabang, semua tidak berlaku = kosong, user nonaktif = kosong) untuk kedua fungsi; trigger menolak vault cabang lain; duplikat ditolak; FK menolak baris untuk cabang selain cabang user; `UPDATE vendor_vaults SET vendor_branch_id` tetap berhasil walau vault punya assignment
    - _Requirements: 6.1, 6.2, 6.3, 6.4, 6.5, 6.6, 10.1, 10.2, 12.2, 12.6_
    - _Model: Sonnet, Effort: Medium — tes SQL atas aturan yang sudah ditetapkan task 1.1._

- [ ] 2. Query sqlc dan katalog key
  - _Requirements: 1.2, 2.1, 2.2, 2.4, 5.2, 10.4_
  - _Model: Sonnet, Effort: Medium — query read/write mengikuti pola `user_admin` yang ada._
  - [x] 2.1 Buat `backend/queries/vendor_users_admin.sql`: daftar dengan filter vendor, cabang, status, `q`, paginasi, ringkasan vault (`vault_mode`, daftar vault dengan `is_effective` dari `user_vault_scope`, `assignment_invalid`) dan hitungan total; get by id (hanya role `VENDOR-%` dan `auth_source='local'`); opsi (role vendor aktif, vendor, cabang, vault aktif per cabang); insert user, update profil dan cabang, `SELECT ... FOR UPDATE`, hapus dan insert `user_vendor_vaults`, set aktif, set password. Jalankan `sqlc generate` (v1.31.1) lalu perbaiki `UserLeafe` → `UserLeave`. Tambah `settings.vendor-users` ke `rolemgmt.LockedKeys`. Kecualikan `user_vendor_vaults` di `no_hard_delete_test.go` dengan komentar alasan
    - _Requirements: 1.2, 2.1, 2.2, 2.4, 5.2, 10.4_

- [ ] 3. `VendorUserAdminService`
  - _Requirements: 1.3, 3.2, 3.3, 3.4, 3.5, 3.6, 3.7, 3.8, 4.1, 4.2, 4.3, 4.4, 5.1, 5.2, 5.3, 11.2, 11.3_
  - _Model: Opus, Effort: High — pembuatan akun dan password, RBAC di service, audit dalam tx._
  - [x] 3.1 Buat `backend/internal/auth/vendor_user_admin.go` sesuai design: `List`, `Options` (replica), `Get`, `Create`, `Update`, `SetActive`, `ResetPassword`; cek `isUserAdminActor` di setiap method; target non-vendor → `ErrNotFound`; validasi role `VENDOR-` non-istimewa, vendor dan cabang aktif, `VaultMode` dan vault aktif di cabang (duplikat dibuang); keunikan via `pkg/userrules`; generator password `crypto/rand` 16 karakter (semua kelas, tanpa karakter mirip) yang lolos aturan password lokal; satu `pgx.Tx` per perubahan dengan `audit.WriteTx` (`vendor_user_created`, `vendor_user_updated`, `vendor_user_disabled`, `vendor_user_enabled`, `vendor_user_password_reset`), payload tanpa password atau hash; `Update` mengunci user, menolak ubah vendor atau username, menghapus lalu menulis ulang assignment; pemetaan error ke `ValidationError`/`ReferenceError`/`ConflictError`, termasuk error trigger → field `vault_ids`
    - _Requirements: 1.3, 3.2, 3.3, 3.4, 3.5, 3.6, 3.7, 3.8, 4.1, 4.2, 4.3, 4.4, 5.1, 5.2, 5.3, 11.2, 11.3_
  - [x] 3.2 Tes `backend/internal/auth/vendor_user_admin_test.go` (table-driven, repo dan tx palsu), Property 4 dan 8: setiap penolakan R3.5–3.7 dan R4.3–4.4 tanpa penulisan; audit gagal = rollback (R3.8); ganti cabang menghapus assignment lama (R4.2); nonaktif mempertahankan assignment (R5.3); payload audit tidak memuat password atau hash; password memenuhi aturan dan dua panggilan menghasilkan nilai berbeda; role internal lain ditolak di service
    - _Requirements: 3.3, 3.4, 3.5, 3.6, 3.7, 3.8, 4.2, 4.3, 4.4, 5.3, 12.1, 12.3_
    - _Model: Sonnet, Effort: Medium — tes di atas perilaku task 3.1._

- [ ] 4. Handler, mount, dan OpenAPI
  - _Requirements: 1.3, 1.4, 2.1, 2.2, 2.3, 3.3, 3.4, 11.1, 11.2, 11.3, 12.1_
  - _Model: Sonnet, Effort: Medium — handler flat JSON mengikuti `admin_user_handler.go`._
  - [x] 4.1 Buat `backend/internal/handler/vendor_user_admin_handler.go` (route di tabel design, flat JSON, `Cache-Control: no-store` pada respons berisi `temporary_password`, tanpa log body); mount di `cmd/api/main.go` dengan `RequireAuth` + `RequireRoles("APPACCESS","ADMIN")` di `/api/v1/admin/vendor-users`; tambah path dan skema ke `backend/api/openapi.yaml`; jalankan `pnpm --dir frontend/CompanyPortal-Vite run gen:api` dan sertakan `schema.d.ts` yang baru
    - _Requirements: 1.3, 1.4, 2.1, 2.2, 2.3, 3.3, 3.4, 11.1, 11.2, 11.3_
  - [x] 4.2 Tes `backend/internal/handler/vendor_user_admin_handler_test.go` (Property 7): 401 tanpa token, 403 untuk role internal lain dan token vendor, 404 untuk id user internal, 201/200/204 untuk ADMIN dan APPACCESS, respons tanpa `password_hash`, header `no-store`; `go test ./internal/handler -run OpenAPI` hijau
    - _Requirements: 1.3, 1.4, 11.1, 11.2, 11.3, 12.1_

- [ ] 5. Penyempitan Admin Users umum
  - _Requirements: 9.3, 9.4, 9.5_
  - _Model: Opus, Effort: High — mengubah perilaku endpoint auth yang sudah dipakai._
  - [x] 5.1 Ubah `backend/internal/auth/user_admin.go`: `Create` menolak role vendor dengan `ReferenceError{Field: "role"}` (422, pesan mengarah ke menu User Vendor); `Update` menolak perubahan `role`, `vendor_id`, atau `vendor_branch_id` pada user vendor (field lain tetap bisa diubah); `backend-extapi` tidak disentuh. Perbarui tes lama yang membuat user vendor lewat jalur ini
    - _Requirements: 9.3, 9.4, 9.5_
  - [x] 5.2 Tes (Property 9) di `backend/internal/auth/user_admin_test.go` dan tes handler admin user: create role vendor 422; ubah role, vendor, atau cabang user vendor 422; ubah nama atau email user vendor tetap 200; user internal tidak terpengaruh
    - _Requirements: 9.3, 9.4_
    - _Model: Sonnet, Effort: Medium — tes regresi atas task 5.1._

- [ ] 6. Penegakan cakupan DSR di Go
  - _Requirements: 4.5, 6.5, 7.4, 8.1, 8.2, 8.3_
  - _Model: Opus, Effort: High — kontrol akses data vendor pada daftar, detail, dan confirm._
  - [x] 6.1 Ubah `backend/internal/handler/dsr_upload_handler.go`: `Confirm` menolak 403 bila `user_id` di staged filename ≠ claim `id`; teruskan claim `id` ke service. Ubah `backend/queries/dsr.sql` (daftar, hitungan, `GetDsrUploadByIDForVendor`) dengan syarat cakupan dari design; endpoint baris daily dan rencana-isi memakai cek detail yang sama dulu (di luar cakupan → 404). Jalankan `sqlc generate` + perbaikan `UserLeafe`. Ubah `backend/internal/service/dsr_upload.go` bila signature berubah
    - _Requirements: 4.5, 6.5, 7.4, 8.1, 8.2, 8.3_
  - [x] 6.2 Tes (Property 5 bagian Confirm, Property 6): handler `Confirm` dengan `user_id` berbeda 403; integrasi DB `backend/internal/repository/dsr_scope_integration_test.go`: dua user satu vendor dengan cakupan berbeda hanya melihat upload vault-nya, upload `vendor_vault_id` NULL hanya untuk user seluruh vendor, detail di luar cakupan tidak ditemukan, perubahan assignment langsung berlaku tanpa login ulang
    - _Requirements: 4.5, 7.4, 8.1, 8.2, 8.3, 12.5_
    - _Model: Sonnet, Effort: Medium — tes di atas perilaku task 6.1._

- [ ] 7. Penegakan cakupan DSR di Python
  - Mulai hanya setelah task 3.2 dan 4.1 spec `dsr-universal-template` selesai (D9).
  - _Requirements: 7.1, 7.2, 7.3, 7.5, 11.4_
  - _Model: Opus, Effort: High — gerbang commit DSR; pesan tidak boleh membocorkan vault di luar cakupan._
  - [x] 7.1 Ubah `backend_python/dsr/template_contract.py` dan `dsr_etl.py`: `read_validated(path, vendor_id, user_id, conn)` dengan `user_id` dari `parse_upload_filename`; setelah vault cocok, cek `user_vault_scope` (`USER_SCOPE_EMPTY`, `VAULT_OUT_OF_SCOPE`); pesan `VAULT_UNKNOWN`/`VAULT_AMBIGUOUS` hanya menyebut vault dalam cakupan; `Validated.vendor_vault_id`; `_upsert_upload` menulis `dsr_uploads.vendor_vault_id`; dry-run dan commit memakai jalur yang sama
    - _Requirements: 7.1, 7.2, 7.3, 7.5, 11.4_
  - [x] 7.2 Tes (Property 5) di `backend_python/dsr/test_template_contract.py` dengan `conn` palsu: vault dalam cakupan lolos dan `vendor_vault_id` terisi; di luar cakupan ditolak saat dry-run dan commit tanpa menulis; cakupan kosong ditolak; pesan `VAULT_UNKNOWN` tidak memuat vault di luar cakupan; file yang lolos tetap idempoten per checksum (tes DB di `test_dsr_receipts_db.py`, skip tanpa `DATABASE_URL`)
    - _Requirements: 7.1, 7.2, 7.3, 7.5, 11.4, 12.4_
    - _Model: Sonnet, Effort: Medium — tes di atas perilaku task 7.1._

- [ ] 8. Frontend CompanyPortal
  - Skill: `ui-ux-pro-max` (pilihan user); aturan brand `rules/frontend-ui.md` menang.
  - _Requirements: 1.1, 1.2, 2.1, 2.2, 2.3, 3.1, 3.2, 3.4, 3.7, 4.2, 4.3, 4.4, 5.1, 9.1, 9.2, 12.7_
  - _Model: Sonnet, Effort: Medium — komponen mengikuti pola `features/admin-users/`._
  - [x] 8.1 `features/admin-vendor-users/api.ts` dan `types.ts` (dari `schema.d.ts`), key `settings.vendor-users` di `lib/auth/permissionKeys.ts`, route `routes/settings/admin/vendor-users.tsx`, `vendor-users-new.tsx`, `vendor-users-edit.tsx` dengan `requirePermission`, dan kartu "User Vendor" di `SettingsHubPage`
    - _Requirements: 1.1, 1.2_
  - [x] 8.2 `VendorUsersPage`, `VendorUserFilterBar`, `VendorUsersTable`: filter di query string, debounce pencarian, tabel `overflow-x-auto`, badge status dan "Vault tidak berlaku" (ikon + teks), empat keadaan UI, paginasi
    - _Requirements: 2.1, 2.2, 2.3_
  - [x] 8.3 `VendorUserForm`, `VaultPicker`, `lib/vendorUserFormSchema.ts`: field dan urutan dari design, Vendor dan Username read-only saat ubah, radio mode vault, checkbox vault dengan pencarian (> 8), reset vault saat cabang berubah + catatan inline, mode tanpa cabang, validasi blur dan submit, error per field (`aria-describedby`) + ringkasan berfokus, pemetaan 409/422 ke field
    - _Requirements: 3.1, 3.2, 3.7, 4.2, 4.3, 4.4_
  - [x] 8.4 `TemporaryPasswordDialog` (monospace, Salin + `aria-live`, peringatan satu kali, tutup hanya lewat tombol, password tidak disimpan di cache atau storage) dipakai setelah Create dan Reset; aksi baris Ubah, Reset password, Nonaktifkan/Aktifkan dengan dialog konfirmasi
    - _Requirements: 3.4, 5.1_
  - [x] 8.5 `features/admin-users/components/UserForm.tsx`: hapus role `VENDOR-*` dari opsi; form ubah user vendor tanpa field Vendor, Cabang, Role. `UsersTable.tsx`: tautan "Kelola di User Vendor" pada baris user vendor
    - _Requirements: 9.1, 9.2_
  - [x] 8.6 Tes Vitest: form (validasi, reset vault saat ganti cabang, mode tanpa cabang, error server per field), dialog password (tampil sekali, hanya tutup lewat tombol, salin), tabel (badge assignment tidak berlaku, empat keadaan), `UserForm` tanpa role vendor dan tautan di `UsersTable`; `pnpm --dir frontend/CompanyPortal-Vite run test` dan `lint` hijau
    - _Requirements: 9.1, 9.2, 12.7_

- [x] 9. Checkpoint: build, lint, dan semua tes
  - Jalankan dari `backend/`: `go test ./...`, `go test -tags integration ./...` (dengan `DATABASE_URL` lokal bila ada), `golangci-lint run --build-tags integration ./...`, `go test ./internal/handler -run OpenAPI`, `go run ./cmd/migrate status` (tidak ada MISMATCH). Dari `backend_python/`: `py -3 -m unittest discover -s dsr`. Frontend: `pnpm --dir frontend/CompanyPortal-Vite run test`, `lint`, `build`. Catat hasil di `### Test Results`.
  - _Requirements: 12.1, 12.2, 12.3, 12.4, 12.5, 12.6, 12.7_
  - _Model: Sonnet, Effort: Medium — triase kegagalan lintas bahasa._

- [x] 10. Dokumentasi dan graph
  - Usulkan perubahan CLAUDE.md Sec 3 (tabel `user_vendor_vaults`, kolom `dsr_uploads.vendor_vault_id`, fungsi cakupan, migrasi `049`) dan Sec 12 (keputusan D1–D12, deviasi GR#3 dan hard delete link table) untuk ditinjau user; perbarui `.claude/docs/data-map.md`, `.claude/docs/decisions.md`, `.claude/development-progress.md`; jalankan `graphify update .`.
  - _Requirements: 10.1, 10.5_
  - _Model: Haiku, Effort: Low — edit dokumen._

- [ ] 11. Cek browser manual (dikerjakan user)
  - Daftarkan user vendor dengan "Semua vault cabang" dan dengan vault tertentu, ubah cabang, reset password, nonaktifkan; pastikan Admin Users umum tidak menawarkan role vendor; login sebagai user vendor dan unggah DSR untuk vault di dalam dan di luar cakupan; cek daftar DSR. AI tidak menandai task ini selesai.
  - _Requirements: 1.1, 2.3, 3.4, 7.2, 8.1, 9.2_
  - _Model: Haiku, Effort: Low — daftar cek manual._

## Notes

### Asumsi dan risiko

- **Urutan dengan `dsr-universal-template`.** Task 7 bergantung pada `read_validated` dan jalur commit di spec itu. Bila spec itu tertunda, task 1–6 dan 8 tetap bisa selesai; validasi upload DSR sementara tetap per vendor sampai task 7 selesai.
- **Upload lama** (`dsr_uploads.vendor_vault_id` NULL) hanya terlihat oleh user seluruh vendor (R8.3). User yang di-pin ke cabang tidak lagi melihat upload lama di portal vendor setelah task 6.1. Ini sesuai requirement, tetapi perlu disampaikan ke vendor.
- **Tes lama Admin Users** yang membuat user vendor lewat `POST /api/v1/admin/users` akan gagal setelah task 5.1 dan perlu diubah ke penolakan 422 atau ke jalur baru.
- **`migrate up` ke dev** untuk `049` menunggu OK user (Sec 4 #7). Task 1.1 hanya membuat berkas.
- **Nomor migrasi** `049` dicek ulang sebelum task 1.1 (bergantung pada `048` milik `dsr-universal-template`).

### Definition of Done

- [ ] Sesuai requirement dan peta tabel; tabel dan kolom baru disetujui dan dicatat di CLAUDE.md Sec 3
- [ ] RBAC `APPACCESS`/`ADMIN` di route dan service; user vendor dan role lain ditolak
- [ ] Audit dalam tx yang sama untuk setiap perubahan; tanpa password atau hash di audit dan log
- [ ] Daftar dan opsi dibaca dari replica; penulisan di primary
- [ ] Endpoint baru di `openapi.yaml`, kontrak `-run OpenAPI` hijau, `schema.d.ts` diperbarui
- [ ] Semua tes lulus (Go, Python, Vitest), lint bersih, build hijau
- [ ] `/code-review` dan `/security-review` selesai di tahap 5
- [ ] Cek browser manual selesai oleh user (task 11)

### Catatan eksekusi

- **10 (2026-11-27)**: dokumentasi saja, tanpa kode. `.claude/docs/data-map.md` (bagian "Vendor user vault assignment (migration 049)") dan `.claude/docs/decisions.md` (entri "Vendor user registration + vault assignment", D1–D12, DD1–DD2, deviasi GR#3, hard delete link table) ditambah dari spec dan `049_vendor_user_vaults.sql`. `.claude/development-progress.md` baris fitur: kode + checkpoint 9 selesai, task 11 outstanding (user), stage 5 belum dimulai. **Usulan CLAUDE.md Sec 3 dan Sec 12 belum ditempel**: ada di `claude-md-proposal.md` dan menunggu tinjauan user (AI tidak menyunting `.claude/CLAUDE.md`). Karena itu butir DoD "dicatat di CLAUDE.md Sec 3" tetap `[ ]`. `graphify update .` dijalankan dari root repo.

- **1.1 (2026-11-25)**: nomor dicek ulang, `048` belum ada di repo (dipesan `dsr-universal-template`), jadi `049`. Trigger menolak dengan SQLSTATE `23514` dan `CONSTRAINT = 'trg_user_vendor_vaults_branch_chk'` supaya task 3.1 bisa memetakan error ke field `vault_ids` lewat nama constraint. Vault yang tidak ada dibiarkan ditolak FK (`23503`). Baris katalog memakai `sort_order` 13 (setelah `settings.rbac-leaves` = 12) dan `assignable_roles = {APPACCESS, ADMIN}` seperti `settings.users` di `046`. `dsr_uploads.vendor_vault_id` tanpa index (design tidak meminta; tambahkan bila task 6.1 butuh untuk filter daftar). Belum diterapkan ke dev: `migrate up` menunggu OK user.
- **7.2 (2026-11-26)**: tes Property 5 ditambah di `test_template_contract.py` (`VaultScopeTests`, `VaultScopeUploadTests`; `run_dry_run` dipindah ke `DryRunFixture`) dan `test_dsr_receipts_db.py` (4 tes terhadap `user_vault_scope` asli). Tidak ada bug di kode 7.1. `py -3 -m unittest discover -s dsr`: 73 OK (11 skip tanpa `DATABASE_URL`); dengan DB sementara lokal hasil `migrate up` (48 applied, termasuk `048` dan `049`; di-drop setelahnya): 73 OK, 0 skip. Konfirmasi oleh user lain = tes Go 6.2.
- **7.1 (2026-11-26)**: urutan cek di `_check_vault`: cakupan kosong → `USER_SCOPE_EMPTY` (dicek **sebelum** pencocokan nama, jadi user tanpa cakupan tidak pernah melihat daftar vault); tidak ada vault vendor yang cocok → `VAULT_UNKNOWN` (daftar = vault dalam cakupan saja); cocok tapi tak satu pun dalam cakupan → `VAULT_OUT_OF_SCOPE` (hanya menyebut nilai dari file); nama dipakai >1 vault vendor → `VAULT_AMBIGUOUS` dengan cabang dari vault yang cocok **dalam cakupan** saja. `user_id` `None` (nama file 2 bagian, mis. drop manual batch-drain) = cakupan kosong = ditolak; Go sudah menolak bentuk itu saat confirm (6.1). Tes lama disesuaikan: `FakeConn` menjawab `user_vault_scope` (default = semua vault `VENDOR`), `test_dsr_receipts_db.py` membuat user vendor tanpa cabang/assignment per vendor dan memakainya sebagai pengunggah. `py -3 -m unittest discover -s dsr`: 59 OK, termasuk 7 tes DB ke `localhost:5432` (dev). Tes Property 5 = 7.2.
- **5.1 (2026-11-25)**: penolakan memakai `pkgauth.ValidationError{Field: "role"}`, bukan `ReferenceError` seperti teks task/design, karena handler memetakan `ReferenceError` ke **400** `invalid_reference` sedangkan R9.3/R9.4 meminta **422**; handler tidak diubah. Update juga menolak user non-vendor yang diubah ke role vendor (kalau tidak, jalur umum tetap bisa membuat user vendor). Pembanding role case-insensitive; cabang hanya dibandingkan bila field dikirim (absen = tetap). Karena user `local` di jalur umum wajib role vendor, `Create` umum kini praktis hanya membuat user LDAP; tes hash password lokal (`Create_Local_HashesPasswordAndForcesChange`), `Create_BranchCheckDBError`, dan kasus `unknown vendor_id` create dihapus karena jalurnya tidak terjangkau lagi; kode `localCredentials`/`checkVendorBranch` di `Create` dibiarkan (bukan cakupan 5.1). Tes integrasi `user_admin_integration_test.go` kini men-seed user vendor lewat SQL. Hijau: `go test ./...` (backend), `go test -tags integration ./internal/auth ./internal/handler ./internal/repository` ke DB dev lokal, `golangci-lint` 0 issue.

- **6.1 (2026-11-25)**: temuan saat kerja: `Upload` dulu mengirim **vendor_id** (bukan claim `id`) sebagai `user_id` ke `WriteAndDryRun`, jadi staged filename berisi id vendor. Kini `caller.UserID` (claim `id`); tanpa ini cek `Confirm` tidak bermakna dan Python (task 7.1) akan menghitung cakupan user yang salah. `Confirm` menolak 403 "File ini bukan milik Anda" bila bagian kedua filename ≠ claim `id`, termasuk bentuk lama 2 bagian (tidak pernah dibuat `Upload`). Syarat cakupan design ditambahkan ke `GetDsrUploadByIDForVendor`, `ListDsrUploadsByVendor`, `CountDsrUploadsByVendor`; endpoint daily/rencana-isi sudah lewat `getUploadForVendor` lebih dulu (di luar cakupan → `ErrDsrFileNotFound` → 404). `GetDsrUploadByChecksum` (hasil `Confirm` setelah commit) tidak difilter: di luar teks task, dan isinya file yang baru dikirim user sendiri. Tanpa index `dsr_uploads.vendor_vault_id` (filter utama tetap `vendor`; tambah bila daftar lambat). `vendorContext` kini mengembalikan struct `dsrCaller`. Fixture tes lama disesuaikan (`BIJAK__7__` → `BIJAK__1__`, signature `GetSaldoFile`/`GetRencanaIsiFile`); tes baru = task 6.2. `sqlc generate` hanya mengubah `dsr.sql.go` (+ perbaikan `UserLeafe`; `vendor_users_admin.sql.go` utuh). Hijau: `go build ./...`, `go test ./internal/service`, `go test ./internal/handler -run Dsr` (+ `-tags integration`), `golangci-lint` handler+service 0 issue. Merah di luar 6.1: `TestAuthHandler_MyPermissions` mengharapkan daftar key tanpa `settings.vendor-users` (dampak `LockedKeys` task 2.1).

- **3.1 (2026-11-25)**: tanpa berkas repository baru: service memakai interface sempit `VendorUserReader` (replica) dan `VendorUserTxQueries` (dalam tx primary) yang dipenuhi langsung `*db.Queries` (cek compile-time di berkas), `TxBeginner` (`*pgxpool.Pool`), dan `TxAuditWriter` (`*audit.Writer.WriteTx`); field `queries` bisa diganti tes 3.2 untuk tx palsu. Tipe `Actor{ID, Role, IP}` didefinisikan di `internal/auth`. Not found (non-vendor/non-local/tidak ada) = `pkgauth.ErrUserNotFound` (handler lama sudah memetakannya ke 404). Validasi menghasilkan `ValidationError` (field wajib, `vault_mode`, vendor/username tidak dapat diubah, trigger `trg_user_vendor_vaults_branch_chk` / FK `user_vendor_vaults_*` → `vault_ids`) dan `ReferenceError` (role, vendor, cabang, vault di luar cabang); **handler 4.1 harus memetakan keduanya ke 422** sesuai design (handler Admin Users lama memetakan `ReferenceError` ke 400). Tanpa `Phone`: kolom tidak ada di `users` (catatan 2.1). `Update` boleh pada user nonaktif; cabang yang tidak berubah tidak dicek ulang (pola `UserAdminService.Update`), tetapi mode `selected` tetap menuntut vault aktif di cabang aktif. `VaultMode` kosong = `branch_all`. `List` default `active`, halaman 25, maks 100 (diklem). `scope_summary`: "Semua vault vendor" / "Semua vault cabang X" / "N vault dipilih" / "Vault tidak berlaku". Password: 16 karakter `crypto/rand`, satu per kelas + acak + Fisher-Yates, tanpa `0 O 1 l I`, dicek `ValidatePasswordStrength`, bcrypt `BcryptCost`. Hijau: `go build ./...`, `go vet ./internal/auth`, `go test ./internal/auth`, `golangci-lint --build-tags integration ./internal/auth/...` 0 issue (satu `//nolint:gosec` G101 untuk konstanta alfabet simbol). Tes perilaku = task 3.2.

- **8.4 (2026-11-26)**: `Dialog` mendapat prop `dismissible` (default `true`; `false` = tanpa tombol tutup, Escape dan klik overlay diabaikan), dipakai `TemporaryPasswordDialog`. Password hanya di state lokal halaman; mutasi Create dan Reset memakai `gcTime: 0` + `reset()`. Aksi baris berupa tombol sebaris (pola `UsersTable`), bukan menu dropdown seperti kata design; konfirmasi untuk Reset, Nonaktifkan, dan Aktifkan. Query key daftar dan opsi diseragamkan ke `["admin-vendor-users", …]` (8.2 memakai `"vendor-users"`, sehingga invalidasi dari form tidak menyegarkan daftar). Belum ditangani: tombol Back browser atau reload saat dialog terbuka tetap membuang password (bisa di-reset ulang). Untuk 8.6: nama aksesibel aksi baris memuat username (mis. "Reset password budi"). Hijau: `tsc -b tsconfig.app.json`, `biome check .`, vitest `components/ui` + `admin-users` 80 lulus; 7 gagal lama di `UserFormDialog.test.tsx` (8.6). Cek browser: outstanding (user).

- **8.6 (2026-11-26)**: tes baru di `features/admin-vendor-users/__tests__/` (form, halaman form, daftar, dialog password); `UserFormDialog.test.tsx` dan `UsersTable.test.tsx` disesuaikan ke perilaku 8.5 (tes pembuatan user vendor lewat Admin Users dihapus karena jalurnya tidak ada lagi). Dua bug ditemukan tes dan diperbaiki di `VendorUserForm.tsx`: (1) ringkasan error tidak mendapat fokus karena `react-hook-form` memindahkan fokus ke field pertama (`shouldFocusError: false`); (2) label "Username" melanggar tes bahasa UI, kini "Nama Pengguna". Belum diperbaiki (di luar 8.6): form Tambah Pengguna umum masih menawarkan Auth Source "Local (vendor)" padahal role vendor tidak ditawarkan dan server menolak user local non-vendor (catatan 5.1), jadi pilihan itu buntu; tautan "Kelola di User Vendor" di `UsersTable` masih anchor biasa (muat ulang penuh) dengan komentar usang tentang route. Hijau: `pnpm run test` 214 berkas / 2056 tes, `pnpm run lint`, `tsc -b tsconfig.app.json`. Cek browser: outstanding (user).

- **9 parsial (2026-11-26)**: dijalankan atas persetujuan user walau 7.1/7.2 belum selesai; **tidak dicentang**, ulangi setelah keduanya (detail di `### Test Results`). Semua perintah hijau setelah satu perbaikan tabel tes di `cmd/api/route_permissions_test.go`. Terbuka: cakupan paket `auth` 77,7% (< 80%); `-race` dilewati (cgo mati); dari 8.6, form Tambah Pengguna umum masih menawarkan Auth Source "Local (vendor)" yang buntu (dicatat, tidak diperbaiki).
- **Susulan 9 (2026-11-26)**: kedua temuan terbuka ditutup. (1) Cakupan `auth` 87,0% lewat `auth/vendor_user_admin_read_test.go` (detail di `### Test Results`). (2) Lanjutan 8.5: `UserForm.tsx` mode tambah tidak lagi menampilkan pilihan Auth Source; diganti teks "Pengguna baru memakai login LDAP (internal). Akun vendor dibuat di menu User Vendor" dengan tautan ke `/settings/admin/vendor-users`. Alasan: backend `user_admin.go` tidak bisa membuat user local lagi (role vendor ditolak R9.3, `vendor_id` untuk role non-vendor ditolak `vendorFields`, local tanpa `vendor_id` ditolak `localCredentials`). Mode ubah tetap menampilkan Auth Source (disabled). Tes `UserFormDialog.test.tsx` disesuaikan (2 tes jalur local dihapus); Vitest 214 berkas / 2054 tes lulus, `tsc` dan `lint` bersih. Cek browser: outstanding (user).

### Test Results

#### Checkpoint PARSIAL task 9 — 2026-11-26 (disetujui user)

> **Belum final.** Task 7.1 dan 7.2 **belum dikerjakan** (menunggu task 3.2 dan 4.1 spec `dsr-universal-template`). **Property 5 bagian Python (cakupan vault saat upload DSR: dry-run, commit, cakupan kosong; R7.1–7.3, R7.5, R11.4, R12.4) tidak diuji dan belum ada implementasinya.** Checkpoint ini **wajib diulang** setelah 7.1/7.2; task 9 tidak dicentang.

Go 1.26.11, golangci-lint 2.13.0. DB = dev lokal (`localhost:5432`). "PASS" Go = baris `--- PASS` pada `-v` (termasuk subtest).

| Perintah | Hasil |
|---|---|
| `go build ./...` (backend) | lulus |
| `go test ./...` (tanpa `DATABASE_URL`) | lulus: 3046 PASS, 0 FAIL, 0 SKIP; total cakupan statement 51,1% |
| `go test -tags integration ./...` | lulus: 3695 PASS (1270 test level atas), 0 FAIL, 0 SKIP; total cakupan 68,9% |
| `golangci-lint run --build-tags integration ./...` | 0 issue |
| `go test ./internal/handler -run OpenAPI` | lulus (0 FAIL, 0 SKIP) |
| `go run ./cmd/migrate status` | 47 applied, 0 pending, 0 MISMATCH (`049` applied; `048` belum ada di repo) |
| `py -3 -m unittest discover -s dsr` tanpa `DATABASE_URL` | 19 test, OK, 5 skip |
| sama, dengan `DATABASE_URL` lokal | 19 test, OK, 0 skip (log `ERROR:root` "Rencana Isi" muncul pada tes yang lulus) |
| `pnpm --dir frontend/CompanyPortal-Vite run test` | 214 berkas / 2056 tes lulus |
| `... run test:coverage` | lulus; statements 84,63%, branches 80,41%, functions 80,95%, lines 85,69% |
| `... run lint` | 683 berkas, bersih |
| `... run build` | lulus; initial JS 201,6 KB gzip (budget 300); peringatan Vite chunk > 500 KB |
| `-race` | **dilewati**: cgo mati di mesin ini |
| Cakupan Python | **tidak diukur**: modul `coverage` tidak terpasang |
| Cek browser | **outstanding (user)**, task 11 |

**Cakupan paket Go (dengan integrasi):** `auth` **77,7% (di bawah target 80%)**, `handler` 82,8%, `repository` 87,4%, `service` 84,0%, `rolemgmt` 91,7%; `cmd/api` 66,1%. Di `auth/vendor_user_admin.go`, jalur tulis (`Create`, `Update`, `SetActive`, `ResetPassword`) 85–93%, tetapi jalur baca belum diuji di level service: `List` 8%, `Options` 9,5%, `Get` 25%. Frontend: `admin-vendor-users/api.ts` 0% (di-mock di tes komponen).

**Susulan 2026-11-26 (cakupan `auth`):** tambah `auth/vendor_user_admin_read_test.go` (tes service `List`, `Options`, `Get` dengan reader palsu: paginasi dan batas ukuran halaman, normalisasi `status`, `q` di-trim, pemetaan baris ke `vault_mode`/`scope_summary`/`is_active`, role istimewa dibuang dari opsi, cabang difilter per vendor, `ErrUserNotFound`, error reader diteruskan). `go test -tags integration -cover ./internal/auth/` → **87,0%** (sebelumnya 77,7%); `go vet` dan `golangci-lint` 0 issue.

**Perbaikan saat checkpoint:** `TestRouteWalkPermissionMapping` (`cmd/api`) gagal karena 8 route `/api/v1/admin/vendor-users*` belum ada di tabel mount tes. Ditambah satu baris pengecualian di `cmd/api/route_permissions_test.go` (guard statis `APPACCESS`/`ADMIN`, sama seperti `/admin/users`; diff lain hanya perataan `gofmt`). Kode produksi tidak diubah. Setelah itu semua perintah di atas hijau.

**Jejak ke Requirement dan Property**

| Property | Requirements | Bukti | Status |
|---|---|---|---|
| 1, 2 | 6.1–6.5, 8.3, 12.2 | `repository/vendor_user_scope_integration_test.go` (`TestUserVaultScope_Table`) | lulus untuk fungsi SQL dan Go; pemakaian oleh Python belum ada (7.1) |
| 3 | 6.6, 10.1, 10.2, 12.6 | sama (`TestUserVendorVaults_Constraints`) | lulus |
| 4, 8 | 3.3–3.8, 4.1–4.4, 5.1, 5.3, 11.3, 12.3 | `auth/vendor_user_admin_test.go` (13 test) | lulus |
| 5 (Go, Confirm) | 7.4 | `handler/dsr_upload_handler_scope_test.go` (`TestDsrConfirm_OtherUserStagedFile_Forbidden`, `TestDsrConfirm_OwnStagedFile_PassesGuard`) | lulus |
| 5 (Python) | 7.1–7.3, 7.5, 11.4, 12.4 | — | **tidak diuji** (7.1/7.2 belum) |
| 6 | 8.1–8.3, 12.5 | `repository/dsr_scope_integration_test.go` (`TestDsrUploadScope`) | lulus |
| 7 | 1.3, 1.4, 11.1, 11.2, 12.1 | `handler/vendor_user_admin_handler_test.go`, kontrak OpenAPI, `cmd/api` route walk | lulus |
| 9 | 9.3, 9.4 | `auth/user_admin_test.go`, `auth/user_admin_vendor_test.go`, tes handler admin user | lulus |
| UI | 9.1, 9.2, 12.7 | Vitest `admin-vendor-users/__tests__/`, `admin-users/__tests__/` | lulus |

#### Checkpoint PENUH task 9 — 2026-11-27

Dijalankan setelah semua task kode dan tes (1.1–8.6, termasuk 7.1/7.2) dicentang. Menggantikan checkpoint parsial 2026-11-26 di atas (disimpan sebagai riwayat). Semua hijau tanpa perubahan kode.

Go 1.26.11, golangci-lint 2.13.0, Python 3.14.7. DB Go = dev lokal (`localhost:5432`); DB tes Python = DB sementara hasil `go run ./cmd/migrate up` (0 → 48 applied), di-drop setelahnya (diverifikasi tidak ada). "PASS" Go = baris `--- PASS` pada `-v` (termasuk subtest).

| Perintah | Hasil |
|---|---|
| `go build ./...` (backend) | lulus |
| `go test -count=1 ./...` (tanpa `DATABASE_URL`) | lulus: 3072 PASS, 0 FAIL, 0 SKIP; total cakupan statement 51,5% |
| `go test -count=1 -tags integration ./...` | lulus: 3725 PASS (1282 test level atas), 0 FAIL, 0 SKIP; total cakupan 69,3% |
| `golangci-lint run --build-tags integration ./...` | 0 issue |
| `go test ./internal/handler -run OpenAPI` | lulus: 287 PASS, 0 FAIL, 0 SKIP |
| `go run ./cmd/migrate status` (dev) | 48 applied (termasuk `048`, `049`), 0 pending, 0 MISMATCH |
| `py -3 -m unittest discover -s dsr` tanpa `DATABASE_URL` | 73 test, OK, 11 skip |
| sama, dengan DB sementara | 73 test, OK, 0 skip |
| `pnpm --dir frontend/CompanyPortal-Vite run test` | 214 berkas / 2054 tes lulus (stderr jsdom `window.scrollTo` not implemented, bukan kegagalan) |
| `... run test:coverage` | lulus; statements 84,6%, branches 80,31%, functions 80,88%, lines 85,66% |
| `... run lint` | 683 berkas, bersih |
| `... run build` | lulus; initial JS 201,6 KB gzip (budget 300); peringatan Vite chunk > 500 KB |
| Grep keamanan berkas baru | tidak ada `console.log`/`debugger`, log password/hash, atau penyimpanan password di storage (satu pemakaian storage hanya di tes yang memeriksanya) |
| `-race` | **dilewati**: cgo mati di mesin ini |
| Cakupan Python | **tidak diukur**: modul `coverage` tidak terpasang |
| Cek browser | **outstanding (user)**, task 11 |

**Cakupan paket Go (dengan integrasi):** `auth` 87,0%, `handler` 82,8%, `repository` 87,4%, `service` 84,0%, `rolemgmt` 91,7%; `cmd/api` 66,1% (bootstrap, di luar target `internal/*`). Frontend: `admin-vendor-users/components` 93,64% statements; `admin-vendor-users/api.ts` 0% (di-mock di tes komponen).

**Jejak ke Requirement dan Property** (semua lulus pada run ini)

| Property | Requirements | Bukti |
|---|---|---|
| 1, 2 | 6.1–6.5, 8.3, 12.2 | `repository/vendor_user_scope_integration_test.go` (`TestUserVaultScope_Table`) |
| 3 | 6.6, 10.1, 10.2, 12.6 | sama (`TestUserVendorVaults_Constraints`) |
| 4, 8 | 3.3–3.8, 4.1–4.4, 5.1, 5.3, 11.3, 12.3 | `auth/vendor_user_admin_test.go` (13 test), `vendor_user_admin_read_test.go` (8 test, jalur baca) |
| 5 (Go, Confirm) | 7.4 | `handler/dsr_upload_handler_scope_test.go` (`TestDsrConfirm_OtherUserStagedFile_Forbidden`, `TestDsrConfirm_OwnStagedFile_PassesGuard`) |
| 5 (Python) | 7.1–7.3, 7.5, 11.4, 12.4 | `dsr/test_template_contract.py` (`VaultScopeTests`, `VaultScopeUploadTests`), `dsr/test_dsr_receipts_db.py` (4 tes terhadap `user_vault_scope` asli) |
| 6 | 8.1–8.3, 12.5 | `repository/dsr_scope_integration_test.go` (`TestDsrUploadScope`) |
| 7 | 1.3, 1.4, 11.1, 11.2, 12.1 | `handler/vendor_user_admin_handler_test.go`, kontrak OpenAPI, `cmd/api` `TestRouteWalkPermissionMapping` |
| 9 | 9.3, 9.4 | `auth/user_admin_test.go`, `auth/user_admin_vendor_test.go`, tes handler admin user |
| UI | 9.1, 9.2, 12.7 | Vitest `admin-vendor-users/__tests__/`, `admin-users/__tests__/` |

## Task Dependency Graph

**Wave 0:** 1.1 (migrasi), 5.1 (Admin Users umum, Go), 8.5 (Admin Users umum, frontend). Tidak berbagi berkas.
**Wave 1:** 1.2 (tes cakupan, needs 1.1), 2.1 (sqlc, needs 1.1), 5.2 (tes Admin Users, needs 5.1).
**Wave 2:** 3.1 (service, needs 2.1), 6.1 (DSR Go, needs 1.1 dan 2.1; `sqlc generate` setelah 2.1).
**Wave 3:** 3.2 (tes service, needs 3.1), 4.1 (handler + `gen:api`, needs 3.1), 6.2 (tes DSR Go, needs 6.1).
**Wave 4:** 4.2 (tes handler, needs 4.1), 8.1 (FE api dan route, needs 4.1).
**Wave 5:** 8.2 (daftar, needs 8.1), 8.3 (form, needs 8.1).
**Wave 6:** 8.4 (dialog dan aksi, needs 8.2 dan 8.3), 7.1 (Python, needs 1.1 serta task 3.2 dan 4.1 `dsr-universal-template`).
**Wave 7:** 8.6 (tes FE, needs 8.4 dan 8.5), 7.2 (tes Python, needs 7.1).
**Wave 8:** 9 (checkpoint, needs semua task kode dan tes).
**Wave 9:** 10 (dokumentasi, needs 9), 11 (cek browser manual, needs 9).

```json
{
  "waves": [
    { "id": 0, "tasks": ["1.1", "5.1", "8.5"] },
    { "id": 1, "tasks": ["1.2", "2.1", "5.2"] },
    { "id": 2, "tasks": ["3.1", "6.1"] },
    { "id": 3, "tasks": ["3.2", "4.1", "6.2"] },
    { "id": 4, "tasks": ["4.2", "8.1"] },
    { "id": 5, "tasks": ["8.2", "8.3"] },
    { "id": 6, "tasks": ["8.4", "7.1"] },
    { "id": 7, "tasks": ["8.6", "7.2"] },
    { "id": 8, "tasks": ["9"] },
    { "id": 9, "tasks": ["10", "11"] }
  ]
}
```
