# Design Document — Order Replenish Final (Penyesuaian DSR, 2.4a)

> Status: draft (dibuka lagi 2026-11-30: P2, P3, P5, P21–P23 menunggu jawaban; status accepted sebelumnya ditulis AI, bukan manusia)

## Overview

Satu modul baru di `backend/` (Go, flat JSON, layering handler → service → db) yang menghitung order replenish final per hari kerja, menyimpan input + hasil, menerima penyesuaian manual (ATM-USER), dan difinalisasi oleh ATM-SPV. Forecast Browser membaca nominal final untuk Vendor Request. Keputusan Q1–Q12 di `requirements.md`.

Kenapa Go, bukan Python EOD: hitungnya terjadi di jam kantor (09:30–12:30), dipicu ulang oleh commit DSR dan aksi user, dan memakai query master data yang sudah ada di sqlc (`ListVaultSaldo`, kelolaan ATM). Python EOD (05:00–09:00) tidak disentuh.

## Architecture

```mermaid
flowchart LR
  T[Ticker cmd/api<br/>tiap menit] -->|Workday & >= 09:30 & belum ada| C[FinalOrderCalculator]
  D[DSR commit<br/>dsr_upload.go] -->|report_date = H, status calculated| C
  U[POST recalculate] --> C
  C -->|baca| DM[(dmaa_atm_forecast<br/>file H & H-1)]
  C -->|baca| DS[(dsr_daily_rows saldo_akhir d0<br/>+ dsr_location_vault_maps)]
  C -->|baca| K[(atm_vendor_packages<br/>vendor_vaults)]
  C -->|tulis 1 tx| FO[(final_orders<br/>+ atm_lines + area_lines)]
  A[PUT/cancel adjustment<br/>ATM-USER] -->|tx + audit| ADJ[(final_order_adjustments)]
  ADJ --> FO
  F[POST finalize<br/>ATM-SPV] -->|tx + audit + notif| FO
  FO --> S[FinalOrderScreen]
  FO --> FB[Forecast Browser /<br/>Vendor Request create]
```

Alur data per H:
1. `T = nextWorkday(H)`, `Hprev = prevWorkday(H)` dari tabel `holidays` + Sabtu/Minggu.
2. File DMAA: `F_H` = file valid terbaru `file_date = H`; `F_prev` = file valid terbaru `file_date = Hprev`.
3. Baris ATM: union (terminal_id, denom) dari `F_H` @ `periode_pred = T` (forecast, refund) dan `F_prev` @ `periode_pred = H` (plan). Nilai yang tidak ada = 0.
4. Area per ATM = cabang kelolaan aktif pada T (`COALESCE(vp.vendor_branch_id, avp.vendor_branch_id)`), seperti `ListForecastForDate`.
5. Saldo per Area × denom = Σ `ListVaultSaldo(report_date = H)` atas vault aktif kategori `ATM`/`ATM_CASH` milik Area. `unknown` → saldo 0 + `dsr_missing`.
6. `ATM_Final_Amount` = penyesuaian aktif atau forecast. Area: `raw = Σ final + Σ plan − (saldo + Σ refund)`; `need = raw ≤ 0 ? 0 : ceilToDenom(raw)`.
7. Satu tx: kunci `final_orders` H (`FOR UPDATE`, buat bila belum ada), tolak bila `finalized`, hapus + tulis ulang `final_order_atm_lines` dan `final_order_area_lines`, simpan file id + warnings.

## Components and Interfaces

### Backend (`backend/`)

#### Migrasi `050_final_replenish_order.sql`
Tabel di Data Models + katalog izin: `menu_features` key `final-order` (portal `main`, `assignable_roles` = ATM-USER, ATM-SPV, BRANCH-ATM-SPV, ADMIN) + `role_permissions` untuk keempat role itu. Rollback dev: `backend/scripts/dev/rollback_050_final_replenish_order.sql`.

#### Queries `backend/queries/final_order.sql` (sqlc)
- `GetFinalOrderByDate`, `LockFinalOrder` (`FOR UPDATE`), `UpsertFinalOrderHeader`, `SetFinalOrderFinalized`.
- `LatestValidDmaaFile(file_date)`, `ListDmaaRowsForFile(file_id, periode_pred)`.
- `ListActiveAssignmentsForTerminals(terminal_ids[], on_date)` → terminal_id, vendor_branch_id.
- `ListAtmVaultsForBranches(branch_ids[])` → vault id, branch id (kategori `ATM`, `ATM_CASH`, aktif).
- Pakai ulang `ListVaultSaldo` (`vault_allocations.sql`).
- `DeleteFinalOrderLines`, `InsertFinalOrderAtmLine`, `InsertFinalOrderAreaLine` (batch via `CopyFrom` bila > 1.000 baris).
- `ListFinalOrderAreaLines`, `ListFinalOrderAtmLines` (paged, filter) — replica.
- `GetActiveAdjustment`, `DeactivateAdjustment`, `InsertAdjustment`, `ListActiveAdjustmentsForOrder`, `ActorHasActiveAdjustment`.
- `nextWorkday` / `prevWorkday`: query `holidays` (sudah ada, mig `031`).

#### Service `backend/internal/service/final_order.go`
- `ComputeAreaNeed(in AreaInput) AreaResult` — fungsi murni, int64, tanpa DB (target property test).
- `FinalOrderService.Calculate(ctx, H, trigger, actorID *int64) error` — langkah 1–7 di Architecture, `pg_advisory_xact_lock(hashtext('final_order:' || H))`.
- `RecalculateIfCalculated(ctx, H)` — dipanggil setelah commit DSR; error hanya di-log, upload DSR tetap sukses.
- `SetAdjustment`, `CancelAdjustment` — validasi Req 4, tx: kunci order, tolak `finalized`, ganti penyesuaian aktif, hitung ulang area line yang terkena, `audit.Write` (`final_order_adjustment_set` / `_cancelled`, before/after).
- `Finalize(ctx, H, actor)` — Req 5, tx: kunci, cek status, cek `ActorHasActiveAdjustment`, set final, audit `final_order_finalized`, `notification.Send` ke ATM-USER aktif.
- Guard role di setiap method (RBAC service layer).

#### Worker (`backend/cmd/api/main.go`)
Goroutine ticker 1 menit, sama pola dengan worker outbox email: bila `FINAL_ORDER_START_DATE` ≤ hari ini, hari ini Workday, jam WIB ≥ `FINAL_ORDER_CALC_TIME`, dan belum ada `final_orders` hari ini → `Calculate(H, "schedule")`. Advisory lock membuat dua instance aman.

#### Handler `backend/internal/handler/final_order_handler.go`
| Method + path | Role | Keterangan |
| --- | --- | --- |
| `GET /api/v1/final-orders/{date}` | ATM-USER, ATM-SPV, BRANCH-ATM-SPV, ADMIN | header + area lines (replica); 404 bila belum ada |
| `GET /api/v1/final-orders/{date}/atms?vendor_branch_id=&denom=&q=&page=&page_size=` | sama | ATM lines + penyesuaian aktif (replica) |
| `POST /api/v1/final-orders/{date}/recalculate` | ATM-USER, ATM-SPV | 200 header baru; 409 `final_order_finalized` |
| `PUT /api/v1/final-orders/{date}/adjustments` | ATM-USER | body `{terminal_id, denom, amount, reason}`; 200 `{adjustment, area_line, outside_window}` |
| `POST /api/v1/final-orders/{date}/adjustments/{id}/cancel` | ATM-USER | 200 |
| `POST /api/v1/final-orders/{date}/finalize` | ATM-SPV | 200; 403 `maker_checker`; 409 |

`{date}` = H (`YYYY-MM-DD`). Uang di JSON = string desimal (pola yang sudah ada). Route di-mount dengan `RequirePermission("final-order")` + role guard. Semua path masuk `backend/api/openapi.yaml` + contract test.

#### Perubahan pada modul yang ada
- `queries/vendor_request.sql` `ListForecastForDate`: LEFT JOIN `final_orders` (`target_date = periode_pred`) + `final_order_atm_lines` + penyesuaian aktif → kolom `final_amount`, `final_status`. Hanya bila `periode_pred ≥ FINAL_ORDER_START_DATE` (service mengisi `none` selain itu).
- `service/vendor_request_create.go`: Req 7.3 guard sebelum insert.
- `service/dsr_upload.go`: setelah commit sukses → `RecalculateIfCalculated(report_date)`.
- `pkg/config` / `backend` config: `FINAL_ORDER_START_DATE`, `FINAL_ORDER_CALC_TIME` (`09:30`), `FINAL_ORDER_ADJUST_WINDOW` (`11:45-12:00`), `FINAL_ORDER_PUBLISH_TIME` (`12:30`); `.env.example` diperbarui.

### Frontend (`frontend/CompanyPortal-Vite/`)
- `features/final-order/`: route `/final-order?date=`, item sidebar "Order Final" (key `final-order`). Pemilih tanggal H; header (status, H, T, file DMAA, warnings, tombol Hitung Ulang / Finalisasi sesuai role); tabel summary Area × denom; tabel detail ATM dengan dialog "Ubah nominal" (nominal + alasan) dan "Batalkan penyesuaian". Banner info di luar jam panduan.
- `features/vendor-request` Forecast Browser: kolom "Nominal final" + badge status; prefill nominal; pesan saat 409 `final_order_not_ready`.
- `pnpm run gen:api` setelah `openapi.yaml` berubah.
- Desain UI mengikuti `ui-ux-pro-max` + brand Merah Sirih (CLAUDE.md Sec 13); skill desain ditanyakan ke user sebelum build UI.

## Data Models

Migrasi `050_final_replenish_order.sql` (**tabel baru, perlu persetujuan user**). Uang `bigint` rupiah utuh (DMAA dan DSR tidak punya sen; pola `ListVaultSaldo`). Mata uang IDR eksplisit di kolom `currency_code` header.

```sql
CREATE TABLE final_orders (
  id                 bigserial PRIMARY KEY,
  process_date       date NOT NULL UNIQUE,            -- H
  target_date        date NOT NULL,                   -- T
  status             text NOT NULL CHECK (status IN ('calculated','finalized')),
  currency_code      text NOT NULL DEFAULT 'IDR',
  dmaa_file_id       bigint REFERENCES dmaa_files(id), -- F_H, NULL = dmaa_missing
  plan_dmaa_file_id  bigint REFERENCES dmaa_files(id), -- F_prev, NULL = plan_missing
  warnings           text[] NOT NULL DEFAULT '{}',
  calc_trigger       text NOT NULL CHECK (calc_trigger IN ('schedule','dsr_commit','manual')),
  calculated_by      bigint REFERENCES users(id),
  calculated_at      timestamptz NOT NULL,
  finalized_by       bigint REFERENCES users(id),
  finalized_at       timestamptz,
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  CHECK (target_date > process_date),
  CHECK ((status = 'finalized') = (finalized_at IS NOT NULL AND finalized_by IS NOT NULL))
);

CREATE TABLE final_order_atm_lines (
  id                bigserial PRIMARY KEY,
  final_order_id    bigint NOT NULL REFERENCES final_orders(id),
  terminal_id       text NOT NULL,
  vendor_branch_id  bigint REFERENCES vendor_branches(id), -- NULL = atm_unassigned
  denom             integer NOT NULL CHECK (denom > 0),
  forecast_amount   bigint NOT NULL CHECK (forecast_amount >= 0),
  plan_amount       bigint NOT NULL CHECK (plan_amount >= 0),
  refund_amount     bigint NOT NULL CHECK (refund_amount >= 0),
  UNIQUE (final_order_id, terminal_id, denom)
);

CREATE TABLE final_order_area_lines (
  id                bigserial PRIMARY KEY,
  final_order_id    bigint NOT NULL REFERENCES final_orders(id),
  vendor_branch_id  bigint NOT NULL REFERENCES vendor_branches(id),
  denom             integer NOT NULL CHECK (denom > 0),
  final_total       bigint NOT NULL,  -- Σ ATM_Final_Amount
  plan_total        bigint NOT NULL,
  refund_total      bigint NOT NULL,
  saldo_dsr         bigint NOT NULL,
  dsr_missing       boolean NOT NULL,
  raw_need          bigint NOT NULL,  -- boleh negatif
  area_need         bigint NOT NULL CHECK (area_need >= 0 AND area_need % denom = 0),
  status            text NOT NULL CHECK (status IN ('perlu_isi','saldo_cukup')),
  UNIQUE (final_order_id, vendor_branch_id, denom)
);

CREATE TABLE final_order_adjustments (
  id              bigserial PRIMARY KEY,
  final_order_id  bigint NOT NULL REFERENCES final_orders(id),
  terminal_id     text NOT NULL,
  denom           integer NOT NULL CHECK (denom > 0),
  amount          bigint NOT NULL CHECK (amount >= 0 AND amount % denom = 0),
  reason          text NOT NULL CHECK (char_length(btrim(reason)) BETWEEN 10 AND 500),
  is_active       boolean NOT NULL DEFAULT true,
  created_by      bigint NOT NULL REFERENCES users(id),
  created_at      timestamptz NOT NULL DEFAULT now(),
  deactivated_by  bigint REFERENCES users(id),
  deactivated_at  timestamptz
);
CREATE UNIQUE INDEX final_order_adjustments_active_uq
  ON final_order_adjustments (final_order_id, terminal_id, denom) WHERE is_active;
```

Catatan:
- `*_lines` adalah data turunan: hitung ulang menghapus + menulis ulang baris order yang masih `calculated` dalam satu tx. Setelah `finalized` tidak pernah berubah. Input tersimpan di baris + file id di header, jadi hasil final bisa dihitung ulang dari data tersimpan.
- Penyesuaian tidak pernah dihapus (soft: `is_active=false`). Penyesuaian yang ATM-nya hilang setelah hitung ulang diabaikan + warning `adjustment_orphan`.
- Perlu update CLAUDE.md Sec 3 (grup DB baru) + `docs/data-map.md` setelah migrasi diterapkan.

## Correctness Properties

### Property 1: Rumus kebutuhan area
*For any* non-negative final_total, plan_total, saldo_dsr, refund_total and denom > 0, `ComputeAreaNeed` returns `raw = final + plan − (saldo + refund)`, `need = 0` and status `saldo_cukup` with surplus `−raw` when `raw ≤ 0`, else `need` = smallest multiple of denom ≥ `raw` with status `perlu_isi`.
**Validates: Requirements 3.1, 3.2, 3.3, 3.4**

### Property 2: Total area = jumlah ATM
*For any* Final_Order and any set of adjustments, each area line's `final_total` equals Σ ATM_Final_Amount and `plan_total` equals Σ plan_amount of its ATM lines with the same Area and denom.
**Validates: Requirements 3.1, 3.5, 4.2, 4.3**

### Property 3: Pilihan file dan tanggal
*For any* H and holiday set, T is the first Workday after H, Forecast comes only from the newest valid file of H at `periode_pred = T`, and Plan only from the newest valid file of the previous Workday at `periode_pred = H`.
**Validates: Requirements 1.1, 1.2, 2.1, 2.2**

### Property 4: Hitung ulang idempoten dan menjaga penyesuaian
*For any* unchanged inputs, recalculating a `calculated` Final_Order yields the same lines, and every active adjustment still determines its ATM_Final_Amount.
**Validates: Requirements 1.3, 1.4, 1.5, 2.6**

### Property 5: Order final tidak berubah
*For any* `finalized` Final_Order, recalculate, DSR commit, set and cancel adjustment leave the header and all lines unchanged and return 409 where an API is called.
**Validates: Requirements 1.4, 4.4, 5.3**

### Property 6: Maker ≠ checker
*For any* Final_Order, an ATM-SPV who created an active adjustment of it cannot finalize it.
**Validates: Requirements 5.2**

### Property 7: Matriks RBAC
*For any* role, each endpoint allows exactly the roles in the handler table, at route and service layer.
**Validates: Requirements 4.6, 5.4, 6.4**

### Property 8: Validasi penyesuaian
*For any* amount and reason, set adjustment succeeds only when amount ≥ 0, amount % denom = 0 and 10 ≤ len(trim(reason)) ≤ 500.
**Validates: Requirements 4.1**

### Property 9: Guard Vendor Request
*For any* `periode_pred` ≥ `FINAL_ORDER_START_DATE`, a Vendor Request create for that date succeeds only when the Final_Order with that Target_Date is `finalized`; for earlier dates behaviour is unchanged.
**Validates: Requirements 7.3, 7.4**

## Error Handling

| Kondisi | Respons |
| --- | --- |
| `{date}` bukan tanggal | 400 `invalid_date` |
| Order H belum ada | 404 |
| Role tidak diizinkan | 403 |
| Finalisasi oleh pembuat penyesuaian | 403 `maker_checker` |
| Order sudah final (recalculate, adjust, finalize lagi) | 409 `final_order_finalized` |
| Nominal/alasan tidak valid | 422 + field error |
| ATM/denom bukan baris order | 404 |
| Vendor Request untuk T yang belum final | 409 `final_order_not_ready` |
| File DMAA H tidak ada | order `calculated` tanpa baris, warning `dmaa_missing`, notifikasi |
| DSR area belum masuk | saldo 0, `dsr_missing` |
| Gagal hitung otomatis / dari commit DSR | log terstruktur, upload DSR tetap sukses, worker mencoba lagi menit berikutnya |

## Testing Strategy

- **Unit (table-driven + `pgregory.net/rapid`)**: `ComputeAreaNeed` (Property 1, contoh angka Q12 sebagai kasus tetap), `nextWorkday`/`prevWorkday` (Property 3), validasi penyesuaian (Property 8).
- **Service dengan repo palsu**: maker-checker, status final, RBAC service layer (Property 5–7).
- **Integration (`//go:build integration`, skip tanpa `DATABASE_URL`)**: `Calculate` end-to-end di Postgres nyata dengan seed DMAA H/H-1, DSR, kelolaan, holidays (Property 2–4); audit dalam tx (rollback bila audit gagal); guard Vendor Request (Property 9); replica vs primary.
- **Contract**: `go test ./internal/handler -run OpenAPI` + `gen:api` freshness.
- **Frontend (vitest)**: layar Order Final (4 state, aksi per role, dialog penyesuaian), Forecast Browser prefill + pesan 409.
- Cek browser manual: **outstanding (user)**.

## Documented deviation

- **State machine sendiri** di `final_orders` (calculated → finalized), bukan `approval_requests` — pola sama dengan Vendor Request dan vault plan (CLAUDE.md Sec 12). Maker-checker tetap: penyesuaian (ATM-USER) ≠ finalisasi (ATM-SPV), audit dalam tx yang sama.
- Baris `*_lines` dihapus + ditulis ulang saat hitung ulang (data turunan, bukan master data; hanya selama `calculated`).

## Files touched

- `backend/migrations/050_final_replenish_order.sql`, `backend/scripts/dev/rollback_050_final_replenish_order.sql`
- `backend/queries/final_order.sql`, `backend/queries/vendor_request.sql`, `backend/internal/db/*` (sqlc)
- `backend/internal/service/final_order.go` (+ tests), `vendor_request_create.go`, `dsr_upload.go`
- `backend/internal/handler/final_order_handler.go` (+ tests), `backend/cmd/api/main.go`, config + `.env.example`
- `backend/api/openapi.yaml`, `backend/internal/rolemgmt/keys.go`
- `frontend/CompanyPortal-Vite/src/features/final-order/*`, `features/vendor-request/*`, `lib/api/schema.d.ts`, `lib/auth/permissionKeys.ts`
- Docs: CLAUDE.md Sec 3/12, `.claude/docs/data-map.md`, `.claude/docs/decisions.md`, `.claude/development-progress.md`
