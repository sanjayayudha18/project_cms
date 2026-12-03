---
name: cms2-scope
description: Start or advance a CMS2 scope with Scope-Driven Development (ScDD) — roadmap README.md + one phase file per phase (<n>.<m>-<slug>.md: AC -> Design -> Gerbang Sec 4 #7 -> Tasks -> Test Results -> Review -> Incidents) under .agents/scopes/<n>-<scope>/ or .claude/dev-plan/plan-perscope/dev-phase-perscope/<n>-<scope>/, stopping at every human gate. Use when the user says "ScDD", "scope driven", "rencana per fase", "lanjut fase", or picks Scope-Driven Dev at Step 0.
---

# CMS2 Scope-Driven Development (ScDD) Driver

Source of truth: `.agents/rules/GEMINI.md` §4 + `.agents/rules/steering/sdlc-protocols.md` §4 + `.kiro/steering/scope-driven-standard.md` (entry checklist, gates, templates, traceability).

## Step 0 — Wajib Setiap Kali Memulai

1. **Metode sudah dipilih?** Jika belum, sajikan 5 metode pengembangan sesuai `GEMINI.md` §4 Langkah 0 beserta evaluasi *Entry Checklist* ScDD di bawah ini, lalu tunggu keputusan user.
2. **Input Wajib**: nomor + nama scope, file area `.claude/dev-plan/plan-perscope/<n>-<scope>.md` (jika ada), serta dokumen sumber resmi (`FSD` / `URS` / `DSR`) beserta bab/barisnya. Jika belum lengkap, tanyakan ke user.
3. **Lokasi Folder**:
   - Untuk scope baru di Antigravity: `.agents/scopes/<n>-<scope>/` (atau `.claude/dev-plan/plan-perscope/dev-phase-perscope/<n>-<scope>/` jika melanjutkan scope yang sudah ada di sana seperti `5-cash-count`).
   - Jika folder sudah ada, baca `README.md` + baris `> Status:` di setiap file fase, lalu lanjutkan dari gate pertama yang belum selesai. Jika kode dan dokumen berbeda → **BERHENTI dan tanyakan ke user**.
4. **Baca Dokumen Sumber Secara Utuh**: Jangan pernah menulis AC hanya dari judul sub-bab; baca seluruh teks sumber terlebih dahulu.

## Entry Checklist per Fase (Wajib Lolos Semua)

1. **Sumber resmi**: Ada dokumen resmi (DSR/FSD/URS) yang menjelaskan alur dan aturan bisnis.
2. **Dapat ditunjuk ke baris sumber**: Setiap aturan bisnis fase ini menunjuk ke bab/baris dokumen sumber.
3. **Konflik PO sudah diputuskan**: Tidak ada pertanyaan terbuka yang mengubah perilaku; jika masih ada poin yang gagal, masukkan ke fase tanpa kode `<n>.0-keputusan.md` (hanya daftar pertanyaan + opsi, **jangan dijawab sendiri oleh AI**).
4. **Tabel baru disetujui**: Nama tabel/kolom baru yang dibutuhkan fase ini telah disetujui user.

## Tahapan & Human Gates

| Tahap | Yang Dikerjakan AI | Human Gate (Wajib Tunggu User) | Skill & Agent Pendukung |
|---|---|---|---|
| **R — Roadmap** | Buat `README.md` dari template: daftar periksa per fase (✅/❌ + bukti), tabel fase, dependensi antar-fase, keputusan lintas-fase. Poin yang belum lolos masuk ke `<n>.0-keputusan.md`. | **Gate R**: Roadmap `README.md` `accepted` | `cms2-sdlc`, `graphify` |
| **1 — Phase Plan** | Tulis satu file fase `<n>.<m>-<slug>.md` (hanya untuk fase yang checklist-nya ✅): `## Acceptance Criteria` (`AC-<n>.<m>-01` dst. + rujukan baris sumber) → `## Design` → `## Gerbang Sec 4 #7` (rumus + contoh angka konkret, persetujuan skema, tes wajib, security review) → `## Tasks` (`_AC:_`, `_Model:_`, `_Skills:_`, `_Agent:_`) + `### Task Dependency Graph`. Jalankan cek traceability 100%. | **Gate 1**: Rencana fase `accepted` | `db-migration-sqlc`, `go-chi-endpoint`, `cms2-master-data`, `openapi-frontend-sync`, `react-ui-ux-craft` |
| **2 — Build & Test** | Eksekusi task per wave menggunakan `gemini-cms-orchestrator` / `cms-task-runner.md`. Jalankan seluruh automated test (`go test ./...`, `golangci-lint`, `pnpm test|lint|build`) dan isi `## Test Results`. Verifikasi browser manual dicatat `outstanding (user)`. | **Gate 2**: Build + automated tests hijau | `gemini-cms-orchestrator`, `db-sqlc-architect.md`, `go-backend-specialist.md`, `react-portal-specialist.md` |
| **3 — Review & Merge** | Isi `## Review` (temuan `R1…` Important vs nit, pemeriksaan DoD 10 poin, audit `security-fin-reviewer.md` wajib untuk fase Sec 4 #7). | **Gate 3**: Code owner menyetujui merge → status `done <date> <sha>` | `security-fin-reviewer.md` |
| **4 — Incidents** | Pasca-rilis: catat insiden di `## Incidents` + tambahkan regression test. | On-call | `cms2-bugfix` |

## Aturan Ketat Gate

- **Dilarang Self-Approve**: AI tidak pernah menulis `accepted` atau `done` tanpa instruksi user. Tulis satu file tahap pada satu waktu, lalu berhenti.
- **Ambiguitas di Tengah Build**: Ubah status fase menjadi `blocked`, catat pertanyaan, tahan task terdampak, dan tanyakan ke user. Setelah dijawab → tambah AC baru (jangan gunakan ulang nomor AC lama) → minta persetujuan Gate 1 kembali.
- **Migrasi Dev (`go run ./cmd/migrate up`)**: Wajib meminta izin eksplisit user di sesi berjalan sebelum mengeksekusi `migrate up`.
- **Update di Setiap Gate**:
  1. Perbarui tabel fase di `README.md` dan baris scope di `.agents/development-progress.md`.
  2. Jika ada keputusan/tabel baru yang diterapkan, perbarui `.agents/rules/steering/database.md` & `security-compliance.md`.
  3. Setelah modifikasi kode, jalankan `graphify update .`.
