# Implementation Plan — Order Replenish Final (Penyesuaian DSR, 2.4a)

> Status: draft (dibuka lagi 2026-11-30: P2, P3, P5, P21–P23 menunggu jawaban; status accepted sebelumnya ditulis AI, bukan manusia)

## Overview

Urutan: skema `050` + sqlc → fungsi murni (rumus, hari kerja, validasi) dengan property test → service hitung, penyesuaian, finalisasi → worker + handler + OpenAPI → integrasi Forecast Browser / Vendor Request → frontend → gate kualitas → dokumentasi → cek browser (user).

Pola yang diikuti:
- Layering + flat JSON: `backend/internal/handler/vendor_request_*`, `service/vendor_request_actions.go`.
- Saldo vault per DSR: `ListVaultSaldo` (`backend/queries/vault_allocations.sql`).
- State machine sendiri + audit dalam tx: vault plan (`service/vault_plan*.go`).
- Worker ticker di `cmd/api`: outbox email notifikasi (`internal/notification`).
- Go: skill `ecc:golang-patterns`, test `ecc:golang-testing`; UI: tanya skill desain ke user dulu (CLAUDE.md global), lalu `ui-ux-pro-max`.

Fungsi murni dipisah dari `final_order.go` agar task paralel tidak menyentuh file yang sama: `final_order_calc.go` (rumus), `workday.go` (hari kerja), `final_order_validate.go` (validasi penyesuaian).

### Model Split

- **Opus-required** (zona bahaya CLAUDE.md Sec 4 #7: uang, migrasi, maker-checker, state machine): 1, 3, 4, 5, 8.
- **Sonnet-runnable**: 6, 7, 9, 10.
- **Haiku-runnable**: 2, 11.
- **User**: 1.2 (OK `migrate up`), 12 (cek browser).
- Dependensi lintas grup: 4–5 butuh 1.3 + 3; 7 butuh 4–6; 8.2 butuh 8.1; 9 butuh 7.2 (+ 8.1 untuk 9.3); 10 butuh semua kode.

## Tasks

- [ ] 1. Skema `050` dan query sqlc
  _Model: Opus, Effort: Medium — migrasi + CHECK uang; salah constraint = data salah_
  - [x] 1.1 Tulis `backend/migrations/050_final_replenish_order.sql` (4 tabel + index di design Data Models, `menu_features` key `final-order` portal `main`, `assignable_roles` + `role_permissions` ATM-USER/ATM-SPV/BRANCH-ATM-SPV/ADMIN) dan `backend/scripts/dev/rollback_050_final_replenish_order.sql`
    _Requirements: 2.6, 3.4, 4.1, 4.2, 4.3, 5.1, 6.4_
  - [x] 1.2 `go run ./cmd/migrate status` lalu `up` ke dev **setelah OK user**; catat jumlah applied/pending — OK user 2026-11-27; `050` applied to dev 2026-11-27 (49 applied, 0 pending); 4 tabel `final_order*` + 4 grant `final-order` terverifikasi
    _Requirements: 2.6_
  - [x] 1.3 Tulis `backend/queries/final_order.sql` (daftar query di design) → `sqlc generate` (v1.31.1, fix `UserLeafe` → `UserLeave`); `go build ./...`
    _Requirements: 2.1, 2.2, 2.3, 2.4, 6.1, 6.2_

- [x] 2. Konfigurasi
  _Model: Haiku, Effort: Low — empat env var dengan default_
  Tambah `FINAL_ORDER_START_DATE` (kosong = mati), `FINAL_ORDER_CALC_TIME` (`09:30`), `FINAL_ORDER_ADJUST_WINDOW` (`11:45-12:00`), `FINAL_ORDER_PUBLISH_TIME` (`12:30`) ke config `backend` + `backend/.env.example`; parse gagal = start gagal dengan pesan jelas.
  _Requirements: 1.1, 1.7, 4.7, 5.6, 7.4_

- [ ] 3. Fungsi murni + property test
  _Model: Opus, Effort: High — matematika uang dan tanggal, sumber kebenaran test_
  - [x] 3.1 `service/final_order_calc.go`: `ComputeAreaNeed` (int64, `raw`, `need` dibulatkan ke atas ke kelipatan denom, status, surplus) + test tabel dengan contoh angka Q12 (270.000.000; saldo cukup surplus 30.000.000; saldo 180.050.000 → 270.000.000; penyesuaian → 240.000.000) + **Property 1** (`rapid`)
    _Requirements: 3.1, 3.2, 3.3, 3.4_
  - [x] 3.2 `service/workday.go`: `NextWorkday`, `PrevWorkday` atas daftar libur aktif + Sabtu/Minggu, test tabel (libur berurutan, akhir tahun) + bagian tanggal **Property 3** (`rapid`)
    _Requirements: 1.1, 1.2_
  - [x] 3.3 `service/final_order_validate.go`: validasi penyesuaian (≥ 0, kelipatan denom, alasan trim 10–500) → field error + **Property 8** (`rapid`)
    _Requirements: 4.1_

- [ ] 4. Service hitung
  _Model: Opus, Effort: High — orkestrasi lintas modul, tx + advisory lock, hasil uang_
  - [x] 4.1 `service/final_order.go` `Calculate(ctx, H, trigger, actor)`: langkah 1–7 di design (file H/H-1, union baris ATM, area kelolaan pada T, saldo vault `ATM`/`ATM_CASH`, `dsr_missing`, warnings `dmaa_missing`/`plan_missing`/`atm_unassigned`/`adjustment_orphan`), satu tx, tolak `finalized`, simpan file id; notifikasi `dmaa_missing` ke ATM-USER + ATM-SPV aktif; tolak H < `FINAL_ORDER_START_DATE`
    _Requirements: 1.1, 1.4, 1.5, 1.6, 1.7, 2.1, 2.2, 2.3, 2.4, 2.5, 2.6, 3.1, 3.5_
  - [ ] 4.2 `RecalculateIfCalculated(ctx, H)` + panggil dari `service/dsr_upload.go` setelah commit sukses (error hanya di-log, upload tetap sukses) + unit test hook
    _Requirements: 1.3_
  - [ ] 4.3 Integration test (`//go:build integration`, skip tanpa `DATABASE_URL`): seed DMAA H + H-1, DSR, kelolaan, vault, holidays → **Property 2**, **Property 3** (pemilihan file), **Property 4** (hitung ulang idempoten + penyesuaian bertahan); DSR hilang → saldo 0 + `dsr_missing`; tanpa file H → `dmaa_missing`
    _Requirements: 1.3, 1.5, 1.6, 2.1, 2.2, 2.3, 2.4, 2.5, 2.6, 3.1, 3.5_

- [ ] 5. Service penyesuaian + finalisasi
  _Model: Opus, Effort: High — maker-checker, state machine, audit dalam tx_
  - [x] 5.1 `service/final_order_adjust.go` `SetAdjustment` / `CancelAdjustment`: guard role ATM-USER, kunci order, tolak `finalized` (409), baris tidak ada (404), ganti penyesuaian aktif, hitung ulang area line terkait via `ComputeAreaNeed`, `audit_logs` before/after dalam tx, `outside_window`
    _Requirements: 3.5, 4.1, 4.2, 4.3, 4.4, 4.5, 4.6, 4.7_
  - [ ] 5.2 `Finalize`: guard role ATM-SPV, cek status (409), cek `ActorHasActiveAdjustment` (403 `maker_checker`), set final + audit + `notification.Send` ke ATM-USER aktif dalam satu tx; tidak menolak sebelum `FINAL_ORDER_PUBLISH_TIME`
    _Requirements: 5.1, 5.2, 5.3, 5.4, 5.5, 5.6_
  - [ ] 5.3 Test: unit dengan repo palsu **Property 5**, **Property 6**, **Property 7** (service layer); integration: audit gagal → rollback penyesuaian/finalisasi
    _Requirements: 4.2, 4.4, 4.6, 5.1, 5.2, 5.3, 5.4_

- [ ] 6. Worker hitung otomatis
  _Model: Sonnet, Effort: Medium — pola ticker yang sudah ada_
  Goroutine ticker 1 menit di `backend/cmd/api/main.go`: start date terlewati, Workday, jam WIB ≥ `FINAL_ORDER_CALC_TIME`, belum ada order H → `Calculate(H, "schedule")`; berhenti rapi saat shutdown; test logika pemicu (jam palsu).
  _Requirements: 1.1, 1.2, 1.7_

- [ ] 7. Handler, route, kontrak
  _Model: Sonnet, Effort: Medium — endpoint flat JSON mengikuti handler tetangga_
  - [ ] 7.1 `handler/final_order_handler.go` (6 endpoint di design), mount di `main.go` dengan `RequirePermission("final-order")` + role guard, key di `internal/rolemgmt/keys.go`; list dari replica, tulis + read-after-write dari primary; uang sebagai string desimal
    _Requirements: 1.4, 4.1, 4.4, 4.5, 4.6, 5.1, 5.3, 5.4, 6.1, 6.2, 6.3, 6.4_
  - [ ] 7.2 Tambah path `/final-orders*` ke `backend/api/openapi.yaml`; `go test ./internal/handler -run OpenAPI` hijau
    _Requirements: 6.1, 6.2_
  - [ ] 7.3 Handler test: matriks RBAC route layer (**Property 7**), 400/404/409/422, `route_permissions_test.go` diperbarui
    _Requirements: 4.6, 5.4, 6.4_

- [ ] 8. Integrasi Forecast Browser / Vendor Request
  _Model: Opus, Effort: Medium — mengubah sumber nominal order yang sudah jalan_
  - [x] 8.1 `ListForecastForDate` + response Forecast Browser: kolom `final_amount`, `final_status` (`none` bila sebelum start date); `sqlc generate`; OpenAPI schema forecast diperbarui
    _Requirements: 7.1, 7.4_
  - [ ] 8.2 Guard create Vendor Request (409 `final_order_not_ready`) di `service/vendor_request_create.go` + test **Property 9** dan regresi: sebelum start date / setting kosong perilaku lama; state machine Vendor Request tidak berubah
    _Requirements: 7.3, 7.4, 8.2_

- [ ] 9. Frontend CompanyPortal
  _Model: Sonnet, Effort: Medium — layar baru dalam pola yang ada_
  - [ ] 9.1 `pnpm run gen:api`; key `final-order` di `lib/auth/permissionKeys.ts` + `__fixtures__/catalog-keys.json`; item sidebar "Order Final"
    _Requirements: 6.4_
  - [ ] 9.2 Tanya skill desain ke user, lalu `features/final-order/`: pemilih tanggal, header status/H/T/file/warnings, tombol Hitung Ulang + Finalisasi per role, tabel summary area × denom, tabel detail ATM + dialog ubah/batalkan penyesuaian, banner di luar jam panduan, 4 state UI, uang `tabular-nums` IDR rata kanan, status teks + warna; vitest
    _Requirements: 4.7, 5.6, 6.1, 6.2, 6.5_
  - [ ] 9.3 Forecast Browser: kolom "Nominal final" + badge status, prefill nominal, pesan untuk 409 `final_order_not_ready`; vitest
    _Requirements: 7.1, 7.2, 7.3_

- [ ] 10. Gate kualitas
  _Model: Sonnet, Effort: Medium — jalankan dan perbaiki sampai hijau_
  `cd backend && go test ./...` + integration (0 skip dengan `DATABASE_URL`), `golangci-lint run --build-tags integration ./...`, `govulncheck ./...`, coverage `internal/*` ≥ 80 %; `pnpm --dir frontend/CompanyPortal-Vite run test|lint|build`; regresi: tabel `dmaa_atm_forecast`/`dsr_*` dan ETL tidak berubah (`git diff`), test Vendor Request + vault plan lama hijau. Catat di `## Notes` → `### Test Results`.
  _Requirements: 8.1, 8.2_

- [ ] 11. Dokumentasi
  _Model: Haiku, Effort: Low — mencatat yang sudah dibangun_
  CLAUDE.md Sec 3 (grup DB `final_orders*`, migrasi `050`) + Sec 12 (keputusan Q1–Q12 ringkas, deviasi state machine) + baseline migrasi; `.claude/docs/data-map.md`, `.claude/docs/decisions.md`, `.claude/development-progress.md`; `graphify update .`
  _Requirements: 2.6_

- [ ] 12. Cek browser manual (user)
  Layar Order Final per role (ATM-USER ubah/batal, ATM-SPV finalisasi, BRANCH-ATM-SPV/ADMIN baca), Forecast Browser nominal final + tolak sebelum final. Dicatat **outstanding (user)** sampai user konfirmasi.
  _Requirements: 6.5, 7.2_

## Notes

- **Sebelum build**: PO diminta mencocokkan contoh angka Q12 dengan satu contoh data nyata. Bila beda, task 3.1 dan requirements diperbarui dulu (gate 1 lagi).
- `FINAL_ORDER_START_DATE` dikosongkan di semua env sampai UAT; rilis bisa masuk tanpa mengubah alur Vendor Request.
- Migrasi `050` hanya membuat tabel baru + seed katalog izin; tidak mengubah data yang ada.
- Commit hanya saat user bilang "commit" (konvensi CMS2).

### Test Results

_Belum dijalankan._

### Catatan eksekusi

- **1.3** (2026-11-27): `backend/queries/final_order.sql` → `internal/db/final_order.sql.go` (sqlc v1.31.1, `UserLeafe` fix). `go build` + `go vet` (+ `-tags integration`) hijau. Insert unnest + DELETE CTE dicoba di dev dalam tx ROLLBACK.
  - **File DMAA valid = `status = 'success'` saja** (aturan scheduler EOD), bukan `AND is_valid`: `dmaa_etl.py` set `is_valid=false` bila ada terminal tak dikenal tapi tetap memuat sisanya; kedua file di dev `is_valid=false`. Kolom `is_valid` ikut dikembalikan bila 4.1 mau memberi warning.
  - ATM lines bulk = `InsertFinalOrderAtmLines` (`:execrows`, array paralel, `vendor_branch_ids` elemen `0` = NULL/`atm_unassigned`), bukan `:copyfrom`: itu menambah `CopyFrom` ke `db.DBTX` dan merusak 4 fake DBTX di test.
  - Query tambahan untuk 5.1 (di luar daftar design): `GetFinalOrderAtmLine`, `SumFinalOrderAreaInputs`, `UpdateFinalOrderAreaLine`, `GetAdjustmentByID`, `SetFinalOrderWarnings`, `CountFinalOrderAtmLines`; hari libur = `ListActiveHolidayDates(from, to)`. Penerima notifikasi pakai ulang `ListActiveUserRecipientsByRoles`.
- **8.1** (2026-11-30): `final_amount` (int64, null = tidak ada baris order) + `final_status` di Forecast Browser; `VendorRequestService.WithFinalOrderStart` belum dipanggil di `main.go` (`loadFinalOrderConfig` juga belum) — sambungkan di 8.2/6. `target_date` tidak unik: dipakai H terbaru, 8.2 harus sama. `dmaa_atm_forecast` bisa punya baris ganda per file untuk (terminal, periode, denom) — dilaporkan, keputusan user. Integration test hijau di Postgres sementara (dev mati).
- **4.1** (2026-11-30): `service/final_order.go` (struct, sentinel, `Calculate`) + `final_order_calculate_test.go`. Unit + lint hijau; alur penuh diuji sekali di Postgres 18 sementara (migrasi 001-050; DB dev mati), test permanen = 4.3. **Perlu keputusan / konfirmasi**:
  - (uang) Area dengan >1 vault dan satu saja `unknown`: Req 2.5 = saldo 0 hanya bila area tak punya baris saldo atau ada sel NULL; design langkah 5 = `unknown` -> saldo 0. `ListVaultSaldo` tidak membedakan keduanya. Sementara: seluruh area saldo 0 + `dsr_missing` (terpusat di `sumAreaSaldo`).
  - Hanya `schedule` yang membuat order; `manual`/`dsr_commit` tanpa order -> `ErrFinalOrderNotFound` (tabel Error Handling), padahal langkah 7 "buat bila belum ada". Akibat: hari yang terlewat worker tidak bisa dibuat manual.
  - H bukan hari kerja ditolak (`ErrFinalOrderNotWorkday`, Q8) dan fitur mati / sebelum start -> `ErrFinalOrderDisabled`; kode HTTP keduanya belum ada di design (7.1).
  - Notifikasi `dmaa_missing` sekali saat kondisi mulai, tidak tiap hitung ulang (Req 1.6 tidak menyebut). Hitung ulang manual menulis `audit_logs` `final_order_recalculated` (design tidak menyebut; GR#3); schedule/dsr_commit tidak (tanpa actor).
  - Parameter actor = `*Actor` (bukan `*int64` seperti design) agar role bisa dicek di service.
  - Forecast yang denomnya tidak ada di DSR (selain 7 denom) dianggap `dsr_missing`.

## Task Dependency Graph

- **Wave 0:** 1.1, 2, 3.1, 3.2, 3.3 — tanpa dependensi, file berbeda.
- **Wave 1:** 1.2 (butuh 1.1 + OK user), 1.3 (butuh 1.1).
- **Wave 2:** 4.1, 5.1 (butuh 1.3, 3.x), 8.1 (butuh 1.3).
- **Wave 3:** 4.2 (butuh 4.1), 5.2 (butuh 5.1, file sama), 6 (butuh 4.1, 2), 8.2 (butuh 8.1).
- **Wave 4:** 4.3 (butuh 4.2, 1.2), 5.3 (butuh 5.2), 7.1 (butuh 4.x, 5.x; `main.go` setelah 6).
- **Wave 5:** 7.2, 7.3 (butuh 7.1).
- **Wave 6:** 9.1 (butuh 7.2, 8.1).
- **Wave 7:** 9.2, 9.3 (butuh 9.1).
- **Wave 8:** 10 (semua kode).
- **Wave 9:** 11 (butuh 10).
- **Wave 10:** 12 (butuh 10, dikerjakan user).

```json
{
  "waves": [
    { "id": 0, "tasks": ["1.1", "2", "3.1", "3.2", "3.3"] },
    { "id": 1, "tasks": ["1.2", "1.3"] },
    { "id": 2, "tasks": ["4.1", "5.1", "8.1"] },
    { "id": 3, "tasks": ["4.2", "5.2", "6", "8.2"] },
    { "id": 4, "tasks": ["4.3", "5.3", "7.1"] },
    { "id": 5, "tasks": ["7.2", "7.3"] },
    { "id": 6, "tasks": ["9.1"] },
    { "id": 7, "tasks": ["9.2", "9.3"] },
    { "id": 8, "tasks": ["10"] },
    { "id": 9, "tasks": ["11"] },
    { "id": 10, "tasks": ["12"] }
  ]
}
```
