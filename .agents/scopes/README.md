# Scope-Driven Development / ScDD (`.agents/scopes/`)

Folder ini menyimpan artefak **Scope-Driven Development (ScDD)** yang dikerjakan melalui **Gemini / Google Antigravity** (kembaran dari `.claude/dev-plan/plan-perscope/dev-phase-perscope/<n>-<scope>/`, mengacu pada standar `.kiro/steering/scope-driven-standard.md` dan skill `cms2-scope`).

Metode ini digunakan untuk scope yang kebutuhannya **sudah jelas di dokumen sumber resmi** (`FSD` / `URS` / `DSR`) sehingga setiap kriteria penerimaan (`AC-<n>.<m>-01`) dapat menunjuk langsung ke bab/baris sumber tanpa perlu membuat `requirements.md` EARS terpisah.

## Struktur Folder per Scope

```text
.agents/scopes/<n>-<scope>/
├── README.md              # Roadmap scope: Entry Checklist per fase, tabel status fase, dependensi, keputusan lintas-fase
├── <n>.0-keputusan.md     # (Opsional) Fase 0 tanpa kode untuk menyelesaikan konflik/pertanyaan PO yang memblokir
└── <n>.<m>-<slug>.md      # Satu file per fase: AC -> Design -> Gerbang Sec 4 #7 -> Tasks -> Test Results -> Review -> Incidents
```

Setelah seluruh fase dalam sebuah scope selesai di-review dan di-merge (`done <date> <sha>`), folder scope dapat diarsipkan ke `.agents/scopes/done/<n>-<scope>/`.
