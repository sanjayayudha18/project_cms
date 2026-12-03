# Small Work Log (Gemini / Antigravity)

Perubahan kecil **bukan bug** (*Small Work Dev*) yang tidak memerlukan spec (`.agents/specs/`), scope-driven dev (`.agents/scopes/`), maupun UI Revamp. Kembaran Claude: `.claude/small-works.md` (CLAUDE.md Sec 4a).
Urutan terbaru di paling atas. Satu entri per perubahan.

**Fit check** (semua harus lolos; gagal satu → Spec / Scope / UI Revamp / Bug Fix):
- Satu concern, sedikit file (patokan ≤ 5), satu portal atau satu modul backend
- Tanpa skema/migrasi, tanpa endpoint baru/berubah (`openapi.yaml` tidak berubah)
- Tanpa aturan bisnis baru, tidak menyentuh Sec 4 #7 (auth, uang, rekonsiliasi, migrasi, delete)
- Bukan bug (→ [bugfixes.md](./bugfixes.md)), bukan redesain layar (→ UI Revamp)

Contoh: ubah label/teks, tambah/sembunyikan/urutkan elemen UI, tweak kecil perilaku yang ada, nilai default, docs/tooling/config.

**Alur**: AI tulis entri (Request + Fit check + AC) → **user OK AC** (satu-satunya gate) → koding + test → isi Change/Tests → review → commit saat user bilang "commit".

Template:

```markdown
## YYYY-MM-DD — <judul singkat>
- **Request**: permintaan user, pakai kata-kata user
- **Fit check**: lolos (atau poin yang gagal → metode lain)
- **AC**: 1. … 2. …  (accepted YYYY-MM-DD oleh user)
- **Change**: file yang disentuh
- **Tests**: automated check yang ditambah/dijalankan; manual browser verification: outstanding (user)
- **Commit**: <sha>
```

---

## 2026-12-03 — Sinkronisasi dokumentasi `.agents/` dengan `.claude/` (Delta migrasi 046–050, RBAC katalog, ScDD & UI Revamp skills)
- **Request**: "cek folder '.claude' apakah dokumen kita untuk antigravity sudah sesuai quality dan isi nya untuk melanjutkan development CROWN" → "setuju"
- **Fit check**: lolos — dokumentasi/rules/skills di `.agents/` saja, tanpa perubahan kode aplikasi, tanpa skema/migrasi baru, tanpa endpoint baru/berubah, bukan bug, bukan redesign layar.
- **AC**: (accepted 2026-12-03 oleh user)
  1. `GEMINI.md` dan `steering/database.md` memuat urutan migrasi terbaru hingga `050_final_replenish_order.sql` (next free: `051`) beserta tabel/kolom/fungsi baru dari migrasi `046`–`050` dengan ukuran tiap file di `.agents/rules/` tetap di bawah batas 24 KB.
  2. `steering/security-compliance.md` dan `steering/backend.md` memuat aturan penegakan RBAC katalog `menu_features` (`RequirePermission`, `RequireVendorPermission`, `roles.party_scope` di `046`–`047`), deviasi GR#3 `admin/vendor-users` (`049`), state machine `final_orders` (`050`), dan kontrak DSR Universal Template (`048`).
  3. `gemini-cms-devplanner.md` dan `.agents/scopes/README.md` selaras dengan standar ScDD (`README.md` roadmap + `<n>.<m>-<slug>.md` per fase + `## Gerbang Sec 4 #7`), serta skill `cms2-scope` dan `cms2-ui-revamp` tersedia di `.agents/skills/`.
  4. `.agents/development-progress.md` tersinkronisasi dengan status fitur aktif terbaru dari `.claude/development-progress.md`.
- **Change**: `.agents/rules/GEMINI.md`, `.agents/rules/steering/{database,security-compliance,backend,sdlc-protocols}.md`, `.agents/agents/gemini-cms-devplanner.md`, `.agents/scopes/README.md`, `.agents/README.md`, `.agents/skills/cms2-scope/SKILL.md`, `.agents/skills/cms2-ui-revamp/SKILL.md`, `.agents/development-progress.md`, `.agents/changes.md`.
- **Tests**: verifikasi ukuran seluruh file di `.agents/rules/` `< 24.000` bytes; tidak ada perubahan kode aplikasi.
- **Commit**: —

---
