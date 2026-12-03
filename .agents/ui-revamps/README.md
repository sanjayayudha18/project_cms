# UI Revamp Development (`.agents/ui-revamps/`)

Folder ini menyimpan artefak perancangan dan perombakan antarmuka pengguna (*UI/UX Revamp*) untuk portal frontend di CMS2 (`frontend/CompanyPortal-Vite` dan `frontend/VendorPortal-Vite`).

Metode ini digunakan saat melakukan redesain halaman, restrukturisasi komponen tabel/filter/modal, audit aksesibilitas, harmonisasi brand tokens (Merah Sirih vs Merah Menyala), dan peningkatan usability tanpa memerlukan migrasi skema database backend.

## Alur 4 Tahap UI Revamp SDLC

Alur UI Revamp bergerak secara sekuensial melalui 4 tahap:

```text
audit → desain artifact → ui-spec → tasks
```

```mermaid
flowchart LR
    A["1. audit.md<br>(Visual & UX Audit)"] --> B["2. Desain Artefak<br>(Interactive Design Artifact)"]
    B --> C["3. ui-spec.md<br>(UI/UX Specification)"]
    C --> D["4. tasks.md<br>(Component Build Plan)"]
```

## Struktur Folder per Revamp Layar

Setiap inisiatif UI Revamp dibuat di dalam subfolder kebab-case `.agents/ui-revamps/<nama-layar>/`:

```text
.agents/ui-revamps/<nama-layar>/
├── audit.md            # Tahap 1: Visual & UX Audit (Existing state, pain points, 4 mandatory UI states, brand check)
├── design-artifact.md  # Tahap 2: Desain Artefak (Rangkuman & link ke Brain Artifact interaktif untuk review/feedback user)
├── ui-spec.md          # Tahap 3: UI/UX Specification (Component hierarchy, design tokens, responsive breakpoints, Radix mapping)
└── tasks.md            # Tahap 4: Build Plan (Wave 1: Atoms/Molecules, Wave 2: Organisms/Grid, Wave 3: Integration, Wave 4: Tests)
```

## Pemilihan Skill Desain Frontend (Wajib Tanya User)

Setiap kali memulai **UI Revamp Dev**, agen **wajib menanyakan kepada user** skill desain frontend mana yang ingin dipakai sebagai acuan desain/UX (dapat memilih satu atau kombinasi), dengan tetap mematuhi aturan brand CMS2 (*Merah Sirih* vs *Merah Menyala*, Hard Rule Brand Red Hue 29 vs Danger Red Hue 12, self-hosted fonts, dan 4 status wajib UI):

1. **`ui-ux-pro-max`** — UI/UX design intelligence (heuristik UX, tipografi, layout, React/Tailwind best practices).
2. **`ui-craft`** (`redesign`, `shape`, `polish`, `harden`, `ui-craft-dense-dashboard`, `ui-craft-minimal`) — Anti-slop UI craft, wireframe-first, dense dashboard / minimal enterprise polish.
3. **`redesign-screen` (Mobbin)** — Redesain layar berbasis pola aplikasi produksi nyata dari Mobbin.
4. **`hallmark`** — Pendekatan desain *crafted, not generated*.
5. **`ui-styling` + `design-system` + `react-ui-ux-craft`** — Komponen Radix/shadcn, Tailwind CSS, arsitektur token 3-lapis, dan standar 4 status wajib UI CMS2.

## Pemetaan Skill untuk Desain Artefak

Untuk menyusun artefak desain yang berkualitas tinggi dan sesuai standar CMS2, kombinasikan skill pilihan user dengan pemetaan tahap berikut:

| Tahap Artefak | File Target | Skill yang Wajib Digunakan | Fungsi Skill dalam Pembuatan Artefak |
| :--- | :--- | :--- | :--- |
| **Tahap 1: Audit** | `audit.md` | `ui-ux-pro-max`<br>`react-ui-ux-craft`<br>`brand` | Audit heuristik UX, kontras warna OKLCH, verifikasi 4 status wajib UI (Loading, Empty, Error, 202 Maker-Checker), dan audit brand "Merah Sirih" vs "Merah Menyala". |
| **Tahap 2: Desain Artefak** | `design-artifact.md`<br>*(Brain Artifact)* | `generative_ui`<br>`design`<br>`ui-styling` | Pembuatan artefak visual interaktif (Antigravity Brain Artifact) dengan wireframe, mockup ASCII/HTML, 60/30/10 visual balance preview, serta tombol human feedback gate (`Proceed`). |
| **Tahap 3: UI Spec** | `ui-spec.md` | `ui-ux-pro-max`<br>`design-system`<br>`react-ui-ux-craft` | Arsitektur token 3-lapis (Primitive $\to$ Semantic $\to$ Component), diagram pohon komponen (Mermaid), pemisahan Container vs Presentational, pemetaan Radix/shadcn, dan responsive breakpoints. |
| **Tahap 4: Build Plan** | `tasks.md` | `gemini-cms-orchestrator`<br>`react-ui-ux-craft` | Work Breakdown Structure per Wave berbasis komponen (Atoms $\to$ Organisms $\to$ Page $\to$ Tests) dan penugasan model Gemini yang tepat. |

Setelah implementasi selesai, di-review, dan di-merge, folder dipindahkan ke `.agents/ui-revamps/done/<nama-layar>/`.
