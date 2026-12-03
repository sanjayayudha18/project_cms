---
name: cms2-ui-revamp
description: Start or advance a CMS2 UI Revamp — redesign of an existing screen in CompanyPortal-Vite or VendorPortal-Vite (layout, table/filter/modal overhaul, 4 mandatory UI states, brand alignment, responsive, a11y) through audit.md -> design-artifact.md -> ui-spec.md -> tasks.md under .agents/ui-revamps/<screen>/, stopping at every human gate. Use when the user says "revamp UI", "UI revamp", "redesain layar", "rombak tampilan", or picks UI Revamp Dev at Step 0.
---

# CMS2 UI Revamp Driver

Source of truth: `.agents/rules/GEMINI.md` §4 + `.agents/rules/steering/frontend.md` + `.agents/rules/steering/sdlc-protocols.md` + `.claude/rules/frontend-ui.md` + `.kiro/steering/ui_design.md`.
Aturan brand CMS2 selalu menang di atas saran generik dari skill desain mana pun.

## Step 0 — Wajib Setiap Kali Memulai

1. **Metode sudah dipilih?** Jika belum, sajikan 5 metode pengembangan sesuai `GEMINI.md` §4 Langkah 0 beserta evaluasi *Fit Check* di bawah, lalu tunggu keputusan user.
2. **Fit Check UI Revamp** (semua poin harus lolos; jika ada yang gagal, rekomendasikan Spec-Driven Dev atau ScDD):
   - Merombak layar yang **sudah ada** pada satu portal (`CompanyPortal-Vite` atau `VendorPortal-Vite`); tidak ada aturan bisnis baru.
   - **Tanpa perubahan skema/migrasi DB**, tanpa endpoint baru atau perubahan kontrak (`backend/api/openapi.yaml` tidak berubah).
   - **Tidak menyentuh area kritis Sec 4 #7** (auth, kalkulasi uang, rekonsiliasi, delete) — perubahan *tampilan/format* uang diperbolehkan.
   - Jika di tengah revamp ditemukan kebutuhan perubahan backend/API → tandai tahap `blocked` dan tanyakan ke user.
3. **Eksplorasi Kode Terlebih Dahulu**: Jalankan `graphify query "<screen>"` lalu baca komponen, hook, dan test layar tersebut dari ujung ke ujung — jangan pernah melakukan audit hanya dari asumsi.

## 6 Tahap Sekuensial & Human Gates (`.agents/ui-revamps/<screen>/`)

| # | Artefak | Isi Wajib | Human Gate (User) | Skill Pendukung |
|---|---|---|---|---|
| **1** | `audit.md` | Layout + pohon komponen + aliran data saat ini; titik friksi UX (`P1…`); cek brand (**"Merah Sirih"** $\le 10\%$ merah di CompanyPortal vs **"Merah Menyala"** di VendorPortal; **Hard Rule**: Brand Red `--red-500` Hue 29 hanya untuk CTA/Primary vs Danger Red `--danger-500` Hue 12 untuk destruktif/error); **4 Status Wajib UI** (Loading skeleton, Empty state + panduan, Error + retry, Maker-checker `202 Accepted` pending); format uang (`IDR` eksplisit, rata kanan, `JetBrains Mono`, `tabular-nums`, tanpa float); aksesibilitas (kontras OKLCH, fokus keyboard, status tidak hanya dari warna). | **Gate 1**: `audit.md` `accepted` | `ui-ux-pro-max`, `react-ui-ux-craft`, `brand` |
| **2** | `design-artifact.md` (+ Brain Artifact) | Rancangan wireframe/mockup interaktif (60/30/10 visual balance, current vs proposed, pemetaan ke tiap `P#`, 4 status UI, desktop `1280px` + laptop `1024px`, data dummy realistis IDR/terminal ID). | **Gate 2**: Desain `accepted` | `ui-ux-pro-max`, `generative_ui`, `ui-styling` |
| **3** | `ui-spec.md` | Spesifikasi teknis UI: pohon komponen (Mermaid `flowchart TD`), pemisahan Container vs Presentational, pemakaian CSS variables/tokens eksisting (4pt spacing scale, OKLCH tokens, self-hosted fonts `@fontsource-variable/plus-jakarta-sans` & `@fontsource-variable/jetbrains-mono`), pemetaan primitif Radix/shadcn, 4 status UI per bagian, breakpoints, dan tabel copywriting. | **Gate 3**: `ui-spec.md` `accepted` | `ui-ux-pro-max`, `design-system`, `react-ui-ux-craft` |
| **4** | `tasks.md` | Rencana build per Wave: **W1** Atoms/Molecules → **W2** Organisms (tabel, filter toolbar, dialog) → **W3** Integrasi Halaman (hooks, 4 UI states, toast) → **W4** Automated Tests. Setiap task memiliki cakupan file eksklusif, `_Spec:_ S#`, `_Model:_`, `_Skills:_`, `_Agent: react-portal-specialist.md_`, serta `## Task Dependency Graph`. | **Gate 4**: `tasks.md` `accepted` | `gemini-cms-orchestrator`, `react-ui-ux-craft` |
| **5** | Build → `tasks.md` `### Test Results` | Eksekusi kode per wave. Jalankan `pnpm --dir frontend/<PortalApp> run test`, `lint`, `build` hingga 100% hijau. Catat pengecekan browser manual sebagai `outstanding (user)` (Golden Rule #10). | **Gate 5**: Build + automated tests hijau | `ui-ux-pro-max`, `react-ui-ux-craft`, `ui-styling` |
| **6** | `tasks.md` `## Review` | Review `R1…` (Important vs nit), verifikasi ulang kesesuaian brand + a11y + 4 status UI terhadap `ui-spec.md`, dan checklist DoD. Setelah merge (`done <date> <sha>`), pindahkan folder ke `.agents/ui-revamps/done/<screen>/`. | **Gate 6**: Code owner merge | `react-portal-specialist.md` |

## Larangan Keras

- **Dilarang Menulis Lebih dari Satu File Tahap Sekaligus**: Setiap file dimulai dengan `> Status: draft` dan wajib menunggu persetujuan user (`accepted`) sebelum membuat file tahap berikutnya.
- **Dilarang Menambah Dependency npm Baru** tanpa izin eksplisit user (Golden Rule #1) atau memuat font eksternal dari Google Fonts CDN.
- **Dilarang Mengubah Kontrak API**, semantik response, guard RBAC, atau alur maker-checker dalam metode UI Revamp.
- Setelah modifikasi kode selesai, jalankan `graphify update .` dan perbarui `.agents/development-progress.md`.
