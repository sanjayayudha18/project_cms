# Requirements Document — Order Replenish Final (Penyesuaian DSR, 2.4a)

> Status: draft (dibuka lagi 2026-11-30: P2, P3, P5, P21–P23 menunggu jawaban; status accepted sebelumnya ditulis AI, bukan manusia)

## Introduction

### Masalah
Sejak keputusan user 2026-11-12, nominal `amount_replenish` dari DMAA **bukan lagi nominal order final**. CROWN harus menyesuaikannya dengan saldo DSR vendor lalu membentuk order replenish final, sesuai FSD v1.0 §3 (`.document/DSR End To End Cash Management V01.md` L364–L420):

- **Langkah 8 (09:30–10:00), CROWN**: `Kebutuhan = (Forecast Replenish + Plan Replenish) − (Saldo DSR + Forecast Refund)`. *Plan Replenish membaca file forecast H-1.* (L383)
- **Langkah 23–26 (11:35–12:15), CROWN + ATM Monitoring & Support**: data order diperbarui; bila ada penyesuaian, nilai final replenish diubah manual pukul 11:45–12:00. (L413–L414)
- **Langkah 27 (12:30), CROWN**: tampilkan Final Replenish Order: *summary per vendor vault area per denominasi* + *detail per ATM ID* yang dikelola area tersebut. (L415, L420)

### Kondisi kode saat ini (dicek 2026-11-27)
- `dmaa_atm_forecast` menyimpan forecast **per file DMAA × ATM (`terminal_id`) × `periode_pred` × `denom`** (PK `dmaa_file_id, terminal_id, periode_pred, denom`), jadi file H-1 tetap tersimpan setelah file H masuk. Denom yang ada: 100.000 dan 50.000; semua `amount_replenish` kelipatan denom. `amount_refund` selalu `0`.
- Vendor Request (`vendor_request_items`) menyalin `amount_replenish` DMAA lewat Forecast Browser (`ListForecastForDate`); ATM-USER boleh menimpa nominal. Tidak ada rumus penyesuaian.
- Saldo DSR ada di `dsr_daily_rows` **per blok lokasi × denom** (`flow = saldo_akhir`, `section = d0` = posisi 00:00), dipetakan ke `vendor_vaults` lewat `dsr_location_vault_maps` (seed `048`). Query `ListVaultSaldo` (`backend/queries/vault_allocations.sql`) sudah menjumlah saldo per vault. DSR **tidak** punya saldo per ATM.
- ATM dikelola cabang vendor lewat kelolaan ATM aktif (`atm_vendor_packages` → `COALESCE(vendor_packages_branch.vendor_branch_id, atm_vendor_packages.vendor_branch_id)`).
- Tidak ada tabel untuk hasil hitung, penyesuaian manual, atau status "order final".

### Outcome yang diharapkan
Setiap hari kerja pukul 12:30 tim ATM melihat order replenish final per area vault vendor × denom (dengan saldo DSR sudah dikurangkan) dan per ATM, input + hasil tersimpan untuk ditelusuri, dan Vendor Request untuk tanggal itu memakai nominal final.

### Ruang lingkup
- Hitung langkah 8 per hari kerja, simpan input + hasil (dapat direproduksi, CLAUDE.md Sec 6).
- Penyesuaian manual nominal final per ATM (langkah 25), lalu finalisasi oleh checker.
- Tampilan order final: summary per area × denom + detail per ATM (langkah 27).
- Order final menjadi sumber nominal Vendor Request.

### Tidak termasuk
- Upload complaint/project, buang ATM ID ganda + email info, order bernominal kosong (langkah 9–22) → **2.4b** (ditahan, `.kiro/specs/problem-atm-exclusion/`).
- Pengecualian ATM bermasalah dan aturan emergency/adhoc H-1/H0 → 2.4b.
- Pengiriman uang bank ke vault vendor (CIT pickup/delivery) — kebutuhan area hanya ditampilkan.
- EOD Final Realisasi (CLAUDE.md Sec 14) — rumus berbeda, jangan dicampur.
- Model forecasting sendiri.

### Area sensitif (CLAUDE.md Sec 4 #7)
- **Uang**: rumus nominal order → rantai penuh, contoh angka (Q12), test money math.
- **Migrasi/skema**: tabel baru (Design → Data Models), perlu persetujuan.
- **Maker-checker / RBAC**: penyesuaian manual + finalisasi.

## Open Questions

> Semua dijawab user 2026-11-27: "semua open question saya ikuti rekomendasi". Rekomendasi AI di bawah menjadi keputusan.

| # | Pertanyaan | Keputusan |
| --- | --- | --- |
| Q1 | Tingkat hitung: forecast per ATM, saldo DSR per vault. | ✅ DIPUTUSKAN PO 2026-11-27 (mengikuti saran): rumus dihitung **per area × denom**. Detail per ATM **tidak** dibagi dari hasil area: nominal final ATM = forecast DMAA ATM (+ penyesuaian manual). Hasil area = **kebutuhan isi vault** (berapa uang yang harus ditambah ke vault area agar semua ATM terisi). |
| Q2 | Arti "vendor vault area". | ✅ DIPUTUSKAN PO 2026-11-27 (mengikuti saran): area = **cabang vendor** (`vendor_branches`) yang mengelola ATM lewat kelolaan ATM aktif. Saldo area = jumlah saldo vault aktif cabang itu. |
| Q3 | Forecast Replenish vs Plan Replenish. | ✅ DIPUTUSKAN PO 2026-11-27 (mengikuti saran): hari proses H, tanggal replenish target T = hari kerja berikutnya. **Forecast Replenish** = file DMAA valid terbaru tanggal H, `periode_pred = T`. **Plan Replenish** = file DMAA valid terbaru hari kerja sebelumnya (H-1), `periode_pred = H` (uang yang keluar dari vault hari ini, belum tercermin di saldo 00:00). Tidak ada hitung ganda karena `periode_pred` berbeda. |
| Q4 | Sumber saldo DSR. | ✅ DIPUTUSKAN PO 2026-11-27 (mengikuti saran): `saldo_akhir` section `d0` DSR `report_date = H`, `daily_status = completed`; vault aktif kategori `ATM` dan `ATM_CASH` saja. |
| Q5 | Hasil ≤ 0 dan pembulatan. | ✅ DIPUTUSKAN PO 2026-11-27 (mengikuti saran): kebutuhan area = `max(0, …)`, ≤ 0 tampil sebagai 0 dengan status "Saldo cukup" + surplus. Hasil positif dibulatkan **ke atas** ke kelipatan denom. Nominal per ATM tetap kelipatan denom. |
| Q6 | DSR belum masuk pukul 09:30. | ✅ DIPUTUSKAN PO 2026-11-27 (mengikuti saran): area dihitung dengan saldo `0` dan ditandai "DSR belum masuk" (order penuh, aman). DSR yang masuk sebelum finalisasi memicu hitung ulang. Setelah final, tidak dihitung ulang. |
| Q7 | Penyesuaian manual. | ✅ DIPUTUSKAN PO 2026-11-27 (mengikuti saran): **ATM-USER** mengubah nominal final per ATM × denom (≥ 0, kelipatan denom, alasan 10–500 karakter). **ATM-SPV** memfinalisasi order satu tanggal (satu persetujuan per hari); finalisasi ditolak bila pelaku pernah membuat penyesuaian aktif di order itu (maker ≠ checker). Tanpa batas naik/turun. |
| Q8 | Jam proses dikunci atau panduan. | ✅ DIPUTUSKAN PO 2026-11-27 (mengikuti saran): sistem hanya mengunci **urutan status** (dihitung → final). Jam 09:30 = jadwal hitung otomatis (config); jam 11:45–12:00 dan 12:30 = panduan dengan peringatan, tidak menolak. Tidak dihitung pada hari bukan hari kerja (`holidays` + Sabtu/Minggu). |
| Q9 | Order final → Vendor Request. | ✅ DIPUTUSKAN PO 2026-11-27 (mengikuti saran): ATM-USER tetap membuat Vendor Request lewat Forecast Browser. Untuk `periode_pred = T` mulai `FINAL_ORDER_START_DATE`, Forecast Browser menampilkan dan mengisi nominal final, dan pembuatan Vendor Request untuk T **ditolak sampai order T final**. Sebelum tanggal mulai: perilaku lama. |
| Q10 | Forecast Refund. | ✅ DIPUTUSKAN PO 2026-11-27 (mengikuti saran): dipakai dari `amount_refund` file H, `periode_pred = T` (hari ini `0`); tidak ada logika khusus. |
| Q11 | Aturan emergency/adhoc. | ✅ DIPUTUSKAN PO 2026-11-27 (mengikuti saran): masuk 2.4b. |
| Q12 | Contoh angka. | ✅ DIPUTUSKAN PO 2026-11-27 (mengikuti saran): contoh **sintetis** di bawah dipakai sebagai acuan test. ⚠️ Sebelum gate design, PO diminta mencocokkan dengan 1 contoh data nyata. |

### Tinjauan ulang 2026-11-30

> Koreksi: rekomendasi Q1–Q12 di atas ditulis AI **sesudah** user menjawab "ikuti rekomendasi", jadi tanda "DIPUTUSKAN PO" di atas belum sah sampai dikonfirmasi manusia. Q1–Q4 dan Q12 **dibuka lagi** (P1–P5); Q6 diganti P6/P7; Q5 dan Q7–Q11 dikonfirmasi user 2026-11-30 (Q9 ditambah P10 dan P11; Q8 ditambah P12). Requirement EARS dan design diperbarui setelah P1–P5 dijawab.

| # | Pertanyaan | Status |
| --- | --- | --- |
| P1 | Apakah saldo DSR mengurangi nominal per ATM di Vendor Request? | ✅ user 2026-11-30: tidak, hanya per area. Nominal ATM = forecast DMAA + penyesuaian manual; hasil rumus = kebutuhan isi vault (tampilan). Alokasi vault ACM tetap terhadap total order ATM |
| P2 | Saldo vault kategori mana? Spec `ATM`+`ATM_CASH`; ACM memakai `CASH`+`ATM_CASH` | ❓ TERBUKA (PO) |
| P3 | Area = cabang pengelola ATM atau cabang pemilik vault pemasok? | ❓ TERBUKA (PO) |
| P4 | Forecast Sabtu/Minggu pada hari Jumat | ✅ user 2026-11-30: satu order H mencakup semua tanggal sesudah H sampai hari kerja berikutnya (Jumat = Sabtu, Minggu, Senin; hari libur sama). Nominal ATM tetap per tanggal, kebutuhan vault = jumlahnya. ATM yang ikut = yang punya baris di file DMAA H |
| P5 | Arti Forecast/Plan + satu contoh angka nyata (ganti Q12) | ❓ TERBUKA — user 2026-11-30 menjawab "DMAA dan DSR"; artinya belum jelas. Pilihan: A Plan = file DMAA H-1, DSR hanya saldo; B = A + Rencana Isi DSR sebagai pembanding; C Rencana Isi dulu, DMAA cadangan; D DMAA dulu, Rencana Isi cadangan; E dijumlahkan (hitung ganda). **Ditunda: user memeriksa dokumen dulu**; contoh angka nyata tetap perlu |
| P6 | DSR area belum masuk | ✅ user 2026-11-30: tetap dihitung, finalisasi ditahan sampai DSR masuk atau ATM-SPV konfirmasi + alasan |
| P7 | Sebagian vault tidak diketahui | ✅ user 2026-11-30: pakai saldo yang diketahui + tanda; finalisasi ikut P6 |
| P8 | File DMAA `is_valid=false` | ✅ user 2026-11-30: dipakai bila `status='success'`, dengan peringatan |
| P9 | Baris DMAA ganda antar file di Forecast Browser | ✅ user 2026-11-30: file terbaru saja |
| P10 | Ubah nominal final saat membuat Vendor Request | ✅ user 2026-11-30: tidak boleh |
| P11 | Guard "harus final" saat edit item | ✅ user 2026-11-30: berlaku juga |
| P12 | Order hari yang terlewat worker | ✅ user 2026-11-30: boleh dibuat manual |
| P13 | Notifikasi `dmaa_missing` sekali; hitung ulang manual diaudit; denom di luar 7 denom DSR = `dsr_missing` | ✅ user 2026-11-30: setuju |
| P14 | Kode HTTP | ✅ user 2026-11-30: bukan hari kerja 422; fitur mati 409 |
| P15 | Batas nominal penyesuaian (task 5.1) | ✅ user 2026-11-30: > Rp 1 kuadriliun ditolak 422 (pengaman overflow int64, bukan batas bisnis) |
| P16 | Batal penyesuaian yang tidak aktif | ✅ user 2026-11-30: 404 |
| P17 | Batal penyesuaian orphan (ATM tidak ada lagi di order) | ✅ user 2026-11-30: boleh; warning `adjustment_orphan` hilang setelah orphan terakhir |
| P18 | Ujung jam penyesuaian | ✅ user 2026-11-30: inklusif di kedua ujung (12:00:00 masuk, 12:00:01 di luar) |

#### Bukti tinjauan ulang (AI, 2026-11-30; diputuskan sejauh ini: P1, P4, P19, P20)

> Sumber: FSD v1.0 §3, URS v0.3, DB dev (baca saja), workbook DSR BIJAK `report_date` 2026-07-15. "Usulan" = saran AI, **bukan** keputusan. Di bagian ini denom 100.000 = 100k, 50.000 = 50k.

| # | Bukti | Usulan AI |
| --- | --- | --- |
| P1 | URS "Pengelolaan Data Pendukung": data dikelompokkan per vendor, vault, denom untuk menghitung **kebutuhan uang per vendor**. FSD L420: summary per area + detail per ATM. DSR tidak punya saldo per ATM. FSD L413 menyebut "nilai final replenish" diubah, tanpa menyebut per ATM atau per area. | Tidak mengurangi nominal per ATM |
| P2 | Dari 49 cabang pengelola ATM, 47 hanya punya satu vault. ABACUS_001 (28 ATM) punya satu `CASH` + satu `ATM`; ADVANTAGE_032 (3 ATM) hanya `CASH`. Sembilan cabang (136 ATM) hanya punya vault `ATM`, jadi filter ACM (`CASH`+`ATM_CASH`) membuat saldonya hilang. | `ATM`+`ATM_CASH`; ADVANTAGE_032 perlu keputusan sendiri |
| P3 | Vault pemasok dipilih ACM per Vendor Request, sesudah order final. Pukul 09:30 pemasok belum diketahui. | Cabang pengelola ATM |
| P4 | File Jumat 17/07 berisi Jumat–Senin; Sabtu+Minggu = Rp 99,86 M. Spec memakai T = Senin saja, jadi Rp 99,86 M itu tidak masuk order mana pun. Guard Req 7.3 juga menolak Vendor Request Sabtu/Minggu **selamanya** (tidak ada order dengan T akhir pekan). 31 dari 388 pasangan ATM × denom akhir pekan juga punya baris Senin. | Satu order per H dengan beberapa tanggal target (H+1 s.d. hari kerja berikutnya), nominal tetap per tanggal; kebutuhan vault = jumlahnya |
| P5 | URS: "order hari sebelumnya yang akan diisi pada hari H" mengurangi saldo fisik; FSD: Plan = file H-1. Cocok dengan Q3. Tetapi file H **juga** memuat `periode_pred = H`, dan isinya berbeda: dari 444 pasangan untuk Senin 20/07, hanya 69 ada di kedua file (167 hanya di file Jumat, 208 hanya di file Senin). Spec mengabaikan baris H di file H tanpa alasan tertulis. | Plan = file H-1 @ H (sesuai FSD + URS); DMAA menjelaskan arti baris H di file H |

Pertanyaan baru yang muncul dari bukti:

| # | Pertanyaan | Bukti | Usulan AI | Status |
| --- | --- | --- | --- | --- |
| P19 | DSR tanggal laporan mana yang dipakai pada H? | Workbook BIJAK tanggal 15/07 memuat mutasi 15/07 sampai saldo akhir 00:00, rencana isi 16/07, jadi baru bisa dikirim pagi 16/07. Contoh URS: laporan 01-Aug diterima 02-Aug 08:28 = OK. Q4 memakai `report_date = H`, yang baru datang H+1: **semua area selalu "DSR belum masuk" dan saldo 0**. Laporan DSR telat (batas X 09:00 untuk `report_date` X) dan kapasitas vault ACM (`report_date` = tanggal replenish) memakai asumsi yang sama. | ~~`report_date = H − 1`~~ (tidak dipakai) | ✅ user 2026-11-30: pakai DSR yang **diunggah vendor pada pagi hari H**, apa pun `report_date`-nya (isinya bisa perhitungan pagi hari H atau H−1, tergantung proses vendor). Sistem tidak menebak dasar perhitungannya; cukup membaca dan memproses DSR yang dikirim |
| P20 | Satuan nominal DSR | Workbook BIJAK memakai ×1.000 (saldo 100k tertulis 15.119.900, rencana isi satu ATM 250.000). ETL menyimpan apa adanya sebagai rupiah penuh: saldo terbaca Rp 15 juta, bukan Rp 15,12 M, sehingga order hampir tidak berkurang. Template Universal sudah rupiah penuh. | Hanya DSR Template Universal yang dipakai; file lama ×1.000 tidak boleh masuk hitungan | ✅ user 2026-11-30: hanya DSR **Template Universal** (rupiah penuh); file lama ×1.000 tidak masuk hitungan |
| P21 | Tanggal file DMAA | `dmaa_files.file_date` = mtime file. Dua file dev (`Order_All_20260717`, `_20260720`) sama-sama tercatat 2026-08-21, jadi pilihan file H/H-1 salah bila file disalin ulang atau terlambat. | Ambil tanggal dari nama file `Order_All_YYYYMMDD` (ETL berubah → Req 8.1 ikut berubah) | ❓ TERBUKA |
| P22 | Data `holidays` | Tabel kosong di dev (0 baris): hari libur dianggap hari kerja. | Wajib diisi sebelum `FINAL_ORDER_START_DATE` | ❓ TERBUKA (pemilik data) |
| P23 | Vendor dengan banyak vault | Template Universal = satu file per vault, tetapi `dsr_etl.py` menghapus upload lama dengan (`report_date`, vendor) yang sama dan `dsr_uploads_date_vendor_uq` hanya mengizinkan satu. File vault kedua **menimpa** file vault pertama, jadi saldo area lain hilang. | Simpan satu upload per (tanggal, vendor, vault); diperbaiki di modul DSR lewat spec terpisah (migrasi + ETL) | ❓ TERBUKA |

Calon contoh nyata untuk P5 (BIJAK_001, H = Kamis 2026-07-16, T = Jumat 2026-07-17; angka sudah ×1.000). Dua input adalah **pengganti**: Forecast dari file 17/07 (file 16/07 tidak tersedia), Plan dari sheet Rencana Isi 16/07 (file DMAA 15/07 tidak tersedia). Refund 0.

| Denom | Forecast | Plan | Saldo akhir 15/07 | Kebutuhan |
| --- | --- | --- | --- | --- |
| 100k | 17.310.000.000 | 4.800.000.000 | 15.119.900.000 | **6.990.100.000** |
| 50k | 7.130.000.000 | 21.400.000.000 | 22.166.150.000 | **6.363.850.000** |

Silang: "Saldo sementara" di DSR (10.319.900.000 dan 766.150.000) = saldo akhir − rencana isi, sehingga Forecast − Saldo sementara memberi hasil yang sama. PO perlu memberi file DMAA 15/07 dan 16/07 serta angka order sebenarnya untuk memastikan.

Dampak (P1, P4, P19, P20 diputuskan; sisanya bila usulan diterima): Q3/Q4 + Req 2, Req 1.3 (pemicu hitung ulang = DSR yang diunggah pada hari H, bukan `report_date = H`), Req 7.3, skema `050` (P4: tanggal target per baris; `050` sudah applied, jadi perlu migrasi baru), `loadAreaSaldo`, `LatestValidDmaaFile`, `ListForecastForDate`. `ComputeAreaNeed`, validasi, dan penyesuaian tetap terpakai.

### Contoh angka (Q12, sintetis)
Area: cabang vendor **ABA-MDN**, H = 2027-01-05 (Selasa), T = 2027-01-06. Vault aktif ATM: V1. Refund 0.

| Denom | ATM | Forecast T (file H) | Plan H (file H-1) |
| --- | --- | --- | --- |
| 100.000 | ATM-A | 200.000.000 | 100.000.000 |
| 100.000 | ATM-B | 150.000.000 | 0 |
| 50.000 | ATM-A | 50.000.000 | 0 |

Saldo DSR V1 00:00: 100.000 = 180.000.000; 50.000 = 80.000.000.

- 100.000: (350.000.000 + 100.000.000) − (180.000.000 + 0) = **270.000.000** kebutuhan isi vault.
- 50.000: (50.000.000 + 0) − (80.000.000 + 0) = −30.000.000 → **0**, "Saldo cukup", surplus 30.000.000.
- Pembulatan: saldo 100.000 = 180.050.000 (bukan kelipatan) → 269.950.000 → dibulatkan ke atas = **270.000.000**.
- ATM-USER mengubah ATM-B 100.000 menjadi 120.000.000 → total forecast 320.000.000 → kebutuhan **240.000.000**. Detail ATM: ATM-A 200.000.000, ATM-B 120.000.000.

## Glossary

- **Process_Date (H)**: hari kerja tempat order dihitung.
- **Target_Date (T)**: hari kerja pertama setelah H; tanggal replenish yang diorder.
- **Workday**: Senin–Jumat yang bukan baris aktif `holidays`.
- **Area**: satu `vendor_branches` yang mengelola ATM lewat kelolaan ATM aktif pada T.
- **Forecast_Replenish**: Σ `amount_replenish` file DMAA valid terbaru dengan `file_date = H`, `periode_pred = T`.
- **Plan_Replenish**: Σ `amount_replenish` file DMAA valid terbaru dengan `file_date` = Workday sebelum H, `periode_pred = H`.
- **Saldo_DSR**: Σ `saldo_akhir` d0 DSR `report_date = H` dari vault aktif kategori `ATM`/`ATM_CASH` milik Area, per denom.
- **Area_Need**: kebutuhan isi vault Area per denom (Req 3).
- **ATM_Final_Amount**: nominal final per ATM × denom = penyesuaian aktif bila ada, selain itu Forecast_Replenish ATM itu.
- **Final_Order**: hasil hitung satu H (satu run aktif), status `calculated` → `finalized`.
- **FinalOrderAPI**: endpoint `backend` `/api/v1/final-orders/*`.
- **FinalOrderCalculator**: service Go yang menghitung dan menyimpan Final_Order.
- **FinalOrderScreen**: layar CompanyPortal Order Final.
- **ForecastBrowser**: layar + endpoint sumber Vendor Request yang sudah ada.

## Requirements

### Requirement 1: Hitung otomatis dan ulang

**User Story:** Sebagai tim ATM Monitoring, saya ingin order dihitung otomatis setelah batas DSR, supaya order siap tanpa langkah manual.

#### Acceptance Criteria

1. WHEN the clock reaches `FINAL_ORDER_CALC_TIME` (default 09:30 WIB) on a Workday, THE FinalOrderCalculator SHALL compute the Final_Order for H = that day and T = the next Workday (Q3, Q8).
2. THE FinalOrderCalculator SHALL NOT run automatically on a non-Workday (Q8).
3. WHEN a DSR upload for `report_date = H` is committed and the Final_Order of H is `calculated`, THE FinalOrderCalculator SHALL recompute that Final_Order (Q6).
4. WHEN an ATM-USER or ATM-SPV calls recalculate and the Final_Order of H is not `finalized`, THE FinalOrderAPI SHALL recompute it; IF it is `finalized`, THEN THE FinalOrderAPI SHALL respond 409 `final_order_finalized` (Q6, Q8).
5. THE FinalOrderCalculator SHALL run at most one computation per H at a time and SHALL replace the previous calculation of H in one transaction, keeping active adjustments (Req 4).
6. IF no valid DMAA file exists with `file_date = H`, THEN THE FinalOrderCalculator SHALL store the Final_Order with status `calculated`, zero lines and the warning `dmaa_missing`, and SHALL notify active ATM-USER and ATM-SPV in-app.
7. THE FinalOrderCalculator SHALL NOT compute for H before `FINAL_ORDER_START_DATE`; empty = feature off (Q9).

### Requirement 2: Input hitung

**User Story:** Sebagai tim ATM, saya ingin tahu angka mana yang dipakai, supaya hasil bisa dicek.

#### Acceptance Criteria

1. THE FinalOrderCalculator SHALL take Forecast_Replenish and the refund from the newest valid DMAA file with `file_date = H` and `periode_pred = T` (Q3, Q10).
2. THE FinalOrderCalculator SHALL take Plan_Replenish from the newest valid DMAA file with `file_date` = the Workday before H and `periode_pred = H`; IF that file does not exist, THEN Plan_Replenish SHALL be 0 with the warning `plan_missing` (Q3).
3. THE FinalOrderCalculator SHALL assign each ATM to the Area of its active ATM assignment on T; an ATM without one SHALL be listed under warning `atm_unassigned` and excluded from Area totals.
4. THE FinalOrderCalculator SHALL take Saldo_DSR from completed DSR uploads with `report_date = H`, `saldo_akhir` section `d0`, mapped through active `dsr_location_vault_maps`, for active vaults of category `ATM` or `ATM_CASH` of the Area (Q4).
5. IF an Area has no such saldo row or a NULL denom cell, THEN THE FinalOrderCalculator SHALL use Saldo_DSR = 0 for that Area and mark it `dsr_missing` (Q6).
6. THE FinalOrderCalculator SHALL store, per Final_Order, the DMAA file ids used, and per line every input value, so the result can be recomputed from stored data (CLAUDE.md Sec 6).

### Requirement 3: Rumus kebutuhan area

**User Story:** Sebagai tim ATM, saya ingin kebutuhan isi vault per area dan denom, supaya order sesuai saldo vendor.

#### Acceptance Criteria

1. THE FinalOrderCalculator SHALL compute, per Area × denom, `raw = Σ ATM_Final_Amount + Σ Plan_Replenish − (Saldo_DSR + Σ refund)` in integer rupiah (Q1, Q3).
2. IF `raw ≤ 0`, THEN Area_Need SHALL be 0, status `saldo_cukup`, surplus `−raw` (Q5).
3. IF `raw > 0`, THEN Area_Need SHALL be `raw` rounded up to the next multiple of the denom, status `perlu_isi` (Q5).
4. THE FinalOrderCalculator SHALL use integer arithmetic only (bigint rupiah, no float) (CLAUDE.md Sec 6).
5. WHEN an adjustment changes, THE Area_Need of that Area × denom SHALL be recomputed from stored inputs in the same transaction.

### Requirement 4: Penyesuaian manual

**User Story:** Sebagai ATM Monitoring & Support (ATM-USER), saya ingin mengubah nominal final per ATM, supaya order mengikuti kondisi lapangan.

#### Acceptance Criteria

1. WHEN an ATM-USER sets an amount for (H, terminal_id, denom) of a `calculated` Final_Order, THE FinalOrderAPI SHALL require amount ≥ 0, a multiple of denom, and a reason of 10–500 characters, else 422 with a field error (Q7).
2. THE FinalOrderAPI SHALL store the adjustment as the new active one for that key, deactivate the previous one, and write `audit_logs` (before/after) in the same transaction.
3. WHEN an ATM-USER cancels an active adjustment, THE FinalOrderAPI SHALL deactivate it (no hard delete) with audit, so ATM_Final_Amount returns to the forecast.
4. IF the Final_Order is `finalized`, THEN THE FinalOrderAPI SHALL reject set and cancel with 409 `final_order_finalized`.
5. IF the terminal_id/denom is not a line of the Final_Order, THEN THE FinalOrderAPI SHALL respond 404.
6. THE FinalOrderAPI SHALL allow set/cancel only to ATM-USER, at route and service layer, else 403.
7. WHEN the server time is outside `FINAL_ORDER_ADJUST_WINDOW` (default 11:45–12:00 WIB), THE FinalOrderAPI SHALL still accept the change and return `outside_window: true` (Q8).

### Requirement 5: Finalisasi

**User Story:** Sebagai ATM-SPV, saya ingin mengesahkan order satu hari, supaya Vendor Request memakai angka yang sudah dicek.

#### Acceptance Criteria

1. WHEN an ATM-SPV finalizes a `calculated` Final_Order, THE FinalOrderAPI SHALL set status `finalized`, `finalized_by`, `finalized_at` and write `audit_logs` in the same transaction (Q7).
2. IF the actor created any active adjustment of that Final_Order, THEN THE FinalOrderAPI SHALL respond 403 `maker_checker` (Q7).
3. IF the Final_Order is already `finalized`, THEN THE FinalOrderAPI SHALL respond 409.
4. THE FinalOrderAPI SHALL allow finalize only to ATM-SPV, at route and service layer, else 403.
5. WHEN a Final_Order is finalized, THE FinalOrderAPI SHALL notify active ATM-USER in-app + email in the same transaction.
6. WHEN the server time is before the guidance time `FINAL_ORDER_PUBLISH_TIME` (default 12:30 WIB), THE FinalOrderAPI SHALL still finalize (Q8).

### Requirement 6: Tampilan order final

**User Story:** Sebagai tim ATM, saya ingin melihat summary per area × denom dan detail per ATM, sesuai FSD langkah 27.

#### Acceptance Criteria

1. THE FinalOrderAPI SHALL return for a given H: status, H, T, DMAA files used, warnings, and per Area × denom: Forecast_Replenish (after adjustment), Plan_Replenish, Saldo_DSR, refund, Area_Need, status, surplus, `dsr_missing`.
2. THE FinalOrderAPI SHALL return per ATM × denom (paged, filter Area, denom, terminal_id): Area, forecast amount, Plan_Replenish, ATM_Final_Amount, active adjustment (amount, reason, by, at).
3. THE FinalOrderAPI SHALL read from the replica for list endpoints and from the primary for writes and read-after-write (CLAUDE.md Sec 6).
4. THE FinalOrderAPI SHALL allow ATM-USER, ATM-SPV, BRANCH-ATM-SPV and ADMIN to read, else 403.
5. THE FinalOrderScreen SHALL show money right-aligned in `tabular-nums` with IDR, status as text + colour, and the four UI states (loading, empty, error, data) (CLAUDE.md Sec 13).

### Requirement 7: Sumber Vendor Request

**User Story:** Sebagai ATM-USER, saya ingin Vendor Request memakai nominal final, supaya order ke vendor sudah disesuaikan.

#### Acceptance Criteria

1. WHEN ForecastBrowser lists `periode_pred = T` with T ≥ `FINAL_ORDER_START_DATE`, THE ForecastBrowser SHALL return `final_amount` (ATM_Final_Amount) and `final_status` (`calculated` | `finalized` | `none`) per row (Q9).
2. THE ForecastBrowser create form SHALL prefill each item amount with `final_amount` when present.
3. IF a Vendor Request is created for `periode_pred = T` ≥ `FINAL_ORDER_START_DATE` and the Final_Order with Target_Date T is not `finalized`, THEN THE VendorRequestAPI SHALL respond 409 `final_order_not_ready` (Q9).
4. WHEN `periode_pred` < `FINAL_ORDER_START_DATE` or the setting is empty, THE ForecastBrowser and VendorRequestAPI SHALL behave as before this feature.

### Requirement 8: Tidak berubah

#### Acceptance Criteria

1. THE `dmaa_atm_forecast`, `dsr_*` tables and the DMAA/DSR ETL SHALL NOT change.
2. THE Vendor Request state machine, vault plans and vendor flow SHALL NOT change.
