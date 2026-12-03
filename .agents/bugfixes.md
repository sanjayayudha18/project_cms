# Bug Fix Log (Gemini / Antigravity)

Catatan perbaikan bug skala kecil yang diputuskan user tidak memerlukan alur spec fitur penuh (`.agents/specs/<feature>/`). Urutan terbaru di paling atas. Satu entri per perbaikan.

Template:

```markdown
## YYYY-MM-DD — <judul singkat>
- **Symptom**: gejala/error yang terlihat oleh user
- **Root cause**: akar penyebab masalah
- **Fix**: perubahan yang dilakukan (daftar file)
- **Tests**: automated test yang ditambahkan/dijalankan; manual browser verification: outstanding
- **Commit**: <sha>
```

---

## 2026-12-03 — Perbaikan 4 Job CI PR yang Gagal (`go (backend)`, `sqlc (backend-exq)`, `python`, `go-integration`)
- **Symptom**: Terdapat 8 *checks* yang gagal pada PR (4 *job* CI unik × 2 trigger `pull_request` dan `push`):
  1. `CI / go (backend)`: `golangci-lint` gagal dengan 4 error `unused` pada `backend/cmd/api/final_order_config.go`.
  2. `CI / sqlc (backend-exq)`: `git diff --exit-code -- internal/db internal/repository` gagal karena `backend-exq/internal/repository/models.go` belum sinkron dengan migrasi `046`–`050`.
  3. `CI / python`: `test_recipients_idempotent_and_readable_by_go` (`dsr_late_notify/test_job_integration.py`) gagal dengan `AssertionError: Tuples differ: ('sent', 102) != ('sent', 3)`.
  4. `CI / go-integration`: `scripts/check-coverage.sh` gagal karena *statement coverage* `internal/auth` (`87.0%` < `90%`) dan `internal/rolemgmt` (`91.7%` < `93%`) berada di bawah batas `backend/coverage-thresholds.txt`.
- **Root cause**:
  1. `backend/cmd/api/final_order_config.go` baru ditambahkan pada commit `875502d` tetapi belum dipanggil saat startup di `backend/cmd/api/main.go` maupun diuji di `final_order_config_test.go`.
  2. `backend-exq/sqlc.yaml` membaca skema dari `../backend/migrations`; setelah penambahan migrasi `046`–`050`, `sqlc generate` baru dijalankan di `backend/` dan belum di `backend-exq/`.
  3. Migrasi data `048_dsr_location_seed.sql` men-seed pemetaan `dsr_location_vault_maps` untuk 99 cabang vendor baseline aktif, sehingga `job.notify()` di `DsrLateNotifyTest` ikut menjaring 99 cabang baseline selain 3 cabang fixture test (`3 + 99 = 102`).
  4. Penambahan `vendor_user_admin.go` di `internal/auth` (beserta pengalihan validasi role vendor di `user_admin.go`) serta metode repository baru di `internal/rolemgmt` (`ListRoleFeatureKeys`, `PartyScope`, `ListVendorRolesForParty`) belum seluruhnya ter-cover oleh test di dalam package masing-masing.
- **Fix**:
  - `backend/cmd/api/main.go` & `backend/cmd/api/final_order_config_test.go`: Memanggil `loadFinalOrderConfig()` saat startup (fail-fast sesuai Task 2 spec `final-replenish-order`) dan menambahkan unit test konfigurasi `TestLoadFinalOrderConfig`.
  - `backend-exq/internal/repository/models.go`: Menjalankan ulang `sqlc generate` (v1.31.1) di `backend-exq/` dan mempertahankan perbaikan inflector `UserLeafe` -> `UserLeave`.
  - `backend_python/dsr_late_notify/test_job_integration.py`: Menonaktifkan baris `dsr_location_vault_maps` bawaan seed di dalam transaksi test `DsrLateNotifyTest.asyncSetUp` (di-rollback pada `asyncTearDown`) sebelum men-seed fixture test.
  - `backend/internal/auth/user_admin_vendor_test.go` & `backend/internal/auth/vendor_user_admin_test.go`: Menambahkan unit test `TestUserAdminHelpers_VendorAndLocalRules` dan cakupan error/konstruktor `VendorUserAdminService` (coverage `internal/auth` naik dari `87.0%` menjadi `90.8%` >= `90%`).
  - `backend/internal/rolemgmt/role_revamp_integration_test.go`: Menambahkan integration test `TestRepository_PartyScope_ListVendorRolesForParty_And_ListRoleFeatureKeys` (coverage `internal/rolemgmt` naik dari `91.7%` menjadi `95.0%` >= `93%`).
- **Tests**:
  - Test baru: `TestLoadFinalOrderConfig` (`backend/cmd/api/final_order_config_test.go`), `TestUserAdminHelpers_VendorAndLocalRules` (`backend/internal/auth/user_admin_vendor_test.go`), `TestRepository_PartyScope_ListVendorRolesForParty_And_ListRoleFeatureKeys` (`backend/internal/rolemgmt/role_revamp_integration_test.go`).
  - Verifikasi: `golangci-lint run --build-tags integration ./...` di `backend`, `backend-exq`, `pkg` (0 issues); `go test -tags integration -cover -count=1 ./internal/auth ./internal/rolemgmt` (`90.8%` & `95.0%`); `python -m unittest discover -v` di `backend_python/` (95 tests, 0 failures, 0 skipped).
  - Manual browser verification: tidak relevan (backend/CI-only; **outstanding (user)**).
- **Commit**: <sha>

## 2026-12-03 — Pilihan Cabang dan Vault Kosong pada Form & Filter User Vendor
- **Symptom**: Saat membuka halaman pendaftaran User Vendor (`/settings/admin/vendor-users/new`) dan memilih salah satu Vendor, dropdown **Cabang** tidak menampilkan daftar cabang milik vendor tersebut dan bagian **Vault** tidak dapat menampilkan daftar vault cabang; begitu pula dropdown filter **Cabang** pada halaman daftar User Vendor (`/settings/admin/vendor-users`).
- **Root cause**: Endpoint backend `GET /api/v1/admin/vendor-users/options` (`VendorUserAdminService.Options`) hanya mengembalikan `branches` dan `vaults` apabila query parameter `?vendor_id=<id>` dikirim (tanpa `vendor_id`, respons berisi `branches: []` dan `vaults: []`). Di sisi frontend, `VendorUserFormPage.tsx` dan `VendorUsersPage.tsx` hanya memanggil `getVendorUserOptions()` tanpa `vendorId`, dan `VendorUserForm.tsx` tidak memanggil `getVendorUserOptions(vendorId)` ketika vendor dipilih atau saat mode edit.
- **Fix**:
  - `frontend/CompanyPortal-Vite/src/features/admin-vendor-users/components/VendorUserForm.tsx`: Menambahkan query `useQuery` (`["admin-vendor-users", "options", vendorId]`) yang memanggil `getVendorUserOptions(vendorId)` ketika `vendorId` terisi dan belum termuat di prop `options.branches`.
  - `frontend/CompanyPortal-Vite/src/features/admin-vendor-users/components/VendorUsersPage.tsx`: Menyertakan `params.vendor_id` pada `queryKey` dan pemanggilan `getVendorUserOptions(params.vendor_id)` dengan `placeholderData` agar filter Cabang terisi saat filter Vendor dipilih.
  - `frontend/CompanyPortal-Vite/src/features/admin-vendor-users/__tests__/VendorUserFormPage.test.tsx`, `VendorUsersPage.test.tsx`, `VendorUserForm.test.tsx`: Menambahkan pengujian regresi untuk pengambilan opsi cabang dan vault berbasis `vendor_id`.
- **Tests**:
  - Test baru: `fetches vendor-scoped branches and vaults when a vendor is selected (Req 3.2)` di `VendorUserFormPage.test.tsx` & `passes the query-string filters to the API and fetches vendor-scoped branch options` di `VendorUsersPage.test.tsx`.
  - Verifikasi: `pnpm --dir frontend/CompanyPortal-Vite test -- src/features/admin-vendor-users` (4 file, 36 test lulus), `pnpm --dir frontend/CompanyPortal-Vite run lint` (0 error), `pnpm --dir frontend/CompanyPortal-Vite run build` (sukses).
  - Manual browser verification: **outstanding (user)**.
- **Commit**: <sha>

## 2026-11-20 — Fix CI Failures on PR #5 (Go Toolchain Vulnerability & Test Statement Coverage)
- **Symptom**: CI pipeline failed on GitHub PR #5 with 8 failing checks:
  1. `CI / go (backend)`, `CI / go (backend-exq)`, `CI / go (pkg)` failed during `govulncheck` reporting vulnerability `GO-2026-6859` in `net/http@go1.26.10`.
  2. `CI / go-integration` failed because statement coverage in `internal/audit` (81.2% < 86%) and `internal/repository` (63.6% < 86%) fell below the required thresholds defined in `backend/coverage-thresholds.txt`.
- **Root cause**:
  1. `go.work` and `go.mod` files pinned `toolchain go1.26.10`, which contained an active standard library vulnerability (`GO-2026-6859`, fixed in `go1.26.11`).
  2. `internal/audit`: The transaction writer method `WriteTx` had 0% coverage.
  3. `internal/repository`: Multiple new repository implementations and methods added in PR #5 (e.g. `PksListRepository`, `PksTypeRepository`, `VendorVaultAdminRepository`, `VendorPicAdminRepository`, `CashCountPicAdminRepository`, etc.) lacked integration test coverage.
- **Fix**:
  1. Bumped toolchain from `go1.26.10` to `go1.26.11` in `go.work`, `backend/go.mod`, `backend-exq/go.mod`, `backend-extapi/go.mod`, and `pkg/go.mod`.
  2. Added `TestWriter_WriteTx` to `backend/internal/audit/writer_test.go` (coverage raised from 81.2% to 87.5% >= 86%).
  3. Added comprehensive repository integration test coverage:
     - `backend/internal/repository/vendor_pks_admin_repository_test.go`
     - `backend/internal/repository/vendor_vault_admin_repository_test.go`
     - `backend/internal/repository/vendor_pic_admin_repository_test.go`
     - `backend/internal/repository/cash_count_admin_repository_test.go`
     - Expanded tests in `vendor_admin_repository_test.go`, `vendor_branch_admin_repository_test.go`, `user_admin_repository_test.go`, and `region_admin_repository_test.go`.
     Coverage raised from 63.6% to 87.4% (>= 86%).
- **Tests**:
  - `govulncheck ./...` in `backend`, `backend-exq`, `pkg` (0 vulnerabilities found).
  - `golangci-lint run --build-tags integration ./...` (0 issues across all modules).
  - `go test -tags integration -count=1 -cover -p 1 ./...` and `scripts/check-coverage.sh` passed across `backend`, `backend-exq`, and `pkg`.
  - Manual browser verification: outstanding (user).
- **Commit**: pending user approval

