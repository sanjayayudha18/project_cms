# PROJECT\_CONTEXT.md — Cash Management System (CMS) for ATM & CIT
> **AI: READ THIS FIRST, EVERY SESSION.** Single source of truth. If your work conflicts with this, STOP and ask. Never invent endpoints, tables, columns, env vars, or modules.
> **For simple explanations of CMS concepts**, see [eli5.md](./eli5.md) — use when explaining to teammates or stakeholders.
> **What's built vs pending**: [development-progress.md](./development-progress.md) — update it when a spec finishes or a feature changes status.
* * *
## 0\. Golden Rules
1. Stack is FIXED (Sec 2). No new libs/frameworks without approval.
2. Follow module & table map (Sec 3). No modules/tables not listed unless asked.
3. Every state-changing action respects maker-checker + writes audit\_log (Sec 5).
4. Money = numeric / integer minor units, never float (Sec 6).
5. Plan before non-trivial work. Small diffs. One concern per change.
6. DB topology: write/update -> primary; read/report/dashboard -> read replica (Sec 6).
7. Two frontends: internal (LDAP) + vendor portal (local auth). Keep separate (Sec 5).
8. Two backend entrypoints, one codebase: `cmd/api` (transactional, office hours) + EOD pipeline in Python (`backend_python/`, file-driven; scheduler scans/retries 05:00–09:00 WIB). Shared `internal/*` for Go (Sec 14).
9. EOD batch output is the source of truth for the transactional module. Write to DB, signal readiness before transactional reads (Sec 14).
10. Manual browser check/testing of a change (clicking through the UI, verifying a flow end-to-end) is done by the **user**, not the AI. Ship the code + automated checks (unit/integration tests, typecheck, build); state plainly that manual browser verification is outstanding instead of attempting or claiming it.

* * *
## 0a. Development Stage & DB Schema Policy
**Current phase**: Early development (greenfield) — **no longer an MVP** (user 2026-11-12): the target is the full FSD v1.0 scope (Sec 1 Goal). Schema is **MUTABLE** — database changes (new tables, columns, migrations) are expected and encouraged as requirements evolve. No need to wait for formal approval on schema changes during this stage, though structural decisions that affect the module/table map (Sec 3) should still be flagged in CLAUDE.md after they are applied.

* * *
## 1\. Overview
*   **Name**: CROWN THE Cash Management System
*   **Goal**: E2E ATM cash management, scope = FSD v1.0 §A (user 2026-11-12, **no longer an MVP**): (1) vendor & master data management, (2) DMAA forecast intake, (3) daily ATM cash forecasting — DMAA + vendor DSR → nominal adjustment → final replenishment order, (4) ATM replenish order fulfilment, (5) cash count schedule & execution (vault + selective machine), (6) invoicing trip ATM replenish. Payment in SMART is out of scope. Also parked in the plan: escrow reconciliation vs Corebanking, CIT journal/reconciliation, EOD Final Realisasi.
*   **Stage**: Greenfield, built with AI — **not vibe-coded**. All development goes through the AI-Native SDLC (Sec 4a) — Kiro spec or ScDD: intent → spec → plan → tests → review → incidents, each stage gated by a human (small fixes per Sec 4a rule 3 excepted).
*   **Roles**: Admin, Operator, Manager (approver), Vendor, Branch/Internal User.

* * *
## 1a. graphify (codebase navigation)

This project has a knowledge graph at graphify-out/ with god nodes, community structure, and cross-file relationships.

Rules:
- For codebase questions, first run `graphify query "<question>"` when graphify-out/graph.json exists. Use `graphify path "<A>" "<B>"` for relationships and `graphify explain "<concept>"` for focused concepts. These return a scoped subgraph, usually much smaller than GRAPH_REPORT.md or raw grep output.
- If graphify-out/wiki/index.md exists, use it for broad navigation instead of raw source browsing.
- Read graphify-out/GRAPH_REPORT.md only for broad architecture review or when query/path/explain do not surface enough context.
- After modifying code, run `graphify update .` to keep the graph current (AST-only, no API cost).


## 2\. Tech Stack (SOURCE OF TRUTH)

| Layer | Choice |
| ---| --- |
| Backend | Go + Chi (v5) |
| DB pool | pgx v5 / pgxpool — primary + replica pools created in `backend/cmd/api/main.go` (no shared `pkg/database`) |
| SQL codegen | sqlc **v1.31.1** (pinned) — `backend/sqlc.yaml`, queries in `backend/queries/` |
| API contract | OpenAPI 3.0.3, hand-written — `backend/api/openapi.yaml` (pilot: `/vendor-requests*`, `/vendor/replenish-orders*`); kin-openapi **v0.151.0** (Go tests only), openapi-typescript **7.13.0** (CompanyPortal devDependency) |
| EOD / ETL | Python — FastAPI + pandas + psycopg (`backend_python/`, Sec 14) |
| Frontend | React + Vite, served via Nginx |
| Database | PostgreSQL (external, NON-dockerized) — primary + read replica |
| Cache | Redis (Memorystore in prod) |
| Auth internal | LDAP -> JWT |
| Auth vendor | Local credentials (CMS DB) -> JWT |
| Email | Company SMTP relay |
| Container | Docker + docker-compose (local) |
| Cloud | GCP (Sec 10) |

> Frontend: Dockerized. Backend: Dockerized or local. Database: NOT dockerized.
* * *
## 2a. Commands

```bash
# Go (run per module; go.work links them)
cd backend && go test ./...          # ATM backend (integration tests skip when DATABASE_URL is empty)
cd backend-exq && go test ./...
cd pkg && go test ./...
cd backend && go run ./cmd/api       # ATM API :8080  (backend-exq: go run ./cmd/api → :8081)

# Lint + vuln scan (config: root .golangci.yml; run per module)
cd backend && golangci-lint run --build-tags integration ./...
cd backend && govulncheck ./...      # go install golang.org/x/vuln/cmd/govulncheck@latest

# sqlc (after editing backend/queries/*.sql)
cd backend && sqlc generate          # MUST be v1.31.1 — see note below

# OpenAPI contract (after editing backend/api/openapi.yaml or a handler it covers)
cd backend && go test ./internal/handler -run OpenAPI      # spec valid + routes == spec + responses match
pnpm --dir frontend/CompanyPortal-Vite run gen:api         # regenerate src/lib/api/schema.d.ts (commit it; a vitest fails when stale)

# Frontends (pnpm; same scripts in both apps)
pnpm --dir frontend/CompanyPortal-Vite run dev|build|test|lint     # dev :5173
pnpm --dir frontend/VendorPortal-Vite  run dev|build|test|lint     # dev :5174

# Python EOD (run from backend_python/ so `lib` imports resolve)
cd backend_python && python -m eod_retry_scheduler.run   # :8091
cd backend_python && python -m service_dsr_etl.run       # :8090
cd backend_python && python -m unittest discover -s dsr && python -m unittest discover -s itm/cashpos   # stdlib unittest; pytest is not installed
cd backend_python && python -m unittest lib.test_import_jobs -v   # integration; skips when DATABASE_URL is empty (use localhost, not host.docker.internal)

# Migrations: numbered SQL in backend/migrations/, applied + tracked by cmd/migrate (schema_migrations; psql must be on PATH)
cd backend && go run ./cmd/migrate status   # applied/pending + checksum per file; exit ≠ 0 on MISMATCH
cd backend && go run ./cmd/migrate up       # applies pending files with psql -f, under an advisory lock (DATABASE_URL, localhost from a host shell)
```

*   **Migrations**: never `psql -f` a migration by hand any more — it would not be recorded and `up` would run it again. A new file = new `NNN_*.sql` → `migrate status` → `up` (dev needs the user's OK, Sec 4 #7). Never edit a file that is already applied (checksum `MISMATCH` stops every run); write a new one. Deploy steps: [docs/deployment.md](./docs/deployment.md).

*   **sqlc inflector quirk**: v1.31.1 generates `UserLeafe` for the `user_leaves` table. After every `sqlc generate`, hand-fix `UserLeafe` → `UserLeave` in `backend/internal/db/` before building.
*   **Dev DB host**: `backend/.env` uses `host.docker.internal`, which only resolves inside a container — from a host shell use `localhost:5432`.
*   Browser verification is the user's job (Golden Rule #10); `dev` commands are for the user or the preview tool, not for claiming a UI check.
* * *
## 3\. Architecture, Modules & Data Map
### Backend layout — Go workspace, three modules

Repo root is a Go workspace (`go.work`) linking four sibling modules. `pkg/` is shared infra with **no** dependency on either backend; `backend/` and `backend-exq/` each depend on `pkg/` only — never on each other (acyclic, compiler-enforced). `backend-extapi/` (ext-user-api) also depends on `pkg/` only, and neither backend imports it.

```plain
CMS2/
  go.work                    # links backend/, backend-exq/, backend-extapi/, pkg/
  pkg/                       # shared: auth, middleware, config, response, csvexport
    auth/                    # JWT TokenService, blacklist, Provider/UserRepository interfaces
    middleware/              # RequireAuth, RequireRoles, rate limiter
    config/                  # env config loader, Load(defaultPort)
    response/                # {success,data} envelope (adopted by backend-exq; NOT by backend — see below)
    csvexport/               # CSV contract (CSVSafe, Writer, 6 master-data entities); shared by backend + backend-exq (spec vendor-data-export)
    reports/                 # report CSV contract (Report_Kind, viewer roles, validators, cells); shared by backend + backend-exq (spec report-export-migration)
  backend/                   # ATM backend — own go.mod, port 8080
    cmd/api/main.go          # bootstrap + route registration
    internal/<module>/       # ATM-specific: auth (login service), handler, service, repository
    migrations/              # sole owner of ALL DB migrations (CIT tables included)
  backend-extapi/            # External user API for CIMB IDM (spec .kiro/specs/ext-user-api/): only /api/ext/v1/*, /health, /ready; OAuth2 client credentials (api_clients); holds EXT_JWT_SECRET, refuses to start if JWT_SECRET is set; CLI cmd/extclient. Own go.mod, port 8082. Depends on pkg/ only; backend/ and backend-exq/ never import it
  backend-exq/               # async export jobs (API + worker + janitor; spec .kiro/specs/vendor-data-export/; also report CSV exports DSR telat + replenishment, spec report-export-migration) + dashboard monitoring queries (renamed from backend-cit, 2026-10-20). CIT logic is NOT built here any more — see Sec 12. Own go.mod, port 8081
    cmd/api/main.go          # health check + RequireAuth-protected route group; validates tokens, issues none
    internal/<module>/       # CIT-specific: cit, journal, dsr, reconciliation, integration, handler, service, repository
```

**ATM's `internal/handler` keeps its existing flat JSON response shape** (e.g. `{"access_token":...}`) for wire compatibility with `CompanyPortal-Vite`/`VendorPortal-Vite` — it does NOT use `pkg/response`'s envelope. CIT endpoints are built in `backend/` (2026-10-08) and therefore use the same flat JSON; `pkg/response` is for the future `backend-exq`.

### Frontends (two separate SPAs)

```plain
frontend/CompanyPortal-Vite/ # internal app, LDAP login
frontend/VendorPortal-Vite/  # vendor portal, local login
```

### Actual code layout (ATM `backend/internal/`)
Layered, not one package per domain: `handler/` (HTTP) → `service/` (business rules, maker-checker `Submit`, appliers) → `repository/` (read-only repos over sqlc) → `db/` (sqlc-generated, do not hand-edit except the known inflector fix in Sec 2a). Cross-cutting packages: `approval/`, `audit/`, `auth/`, `rolemgmt/`. New ATM code follows this layering; the domain list below is the **logical scope** (what may exist), not a package list. For any Go backend coding (`backend/`, `backend-exq/`, `pkg/`), always invoke the `ecc:golang-patterns` skill first, and `ecc:golang-testing` when writing or fixing Go tests; this file's layering, flat-JSON, maker-checker and testing rules (Sec 8, `//go:build integration` skips without `DATABASE_URL`) win over their generic advice.

### Modules / domains (create ONLY these unless told)
**Platform Core**: `internal/auth` (LDAP + local, JWT, /me) · `internal/user` · `internal/audit` · `internal/approval` (maker-checker) · `internal/document` · `internal/notification` (in-app + SMTP) · `internal/export` (CSV/XLSX/PDF)

**Master Data**: `internal/vendor` · `internal/vendorpic` · `internal/vault` · `internal/location` · `internal/atm` · `internal/assignment`

**ATM Operations**: `internal/dsr` · `internal/replenishment` · `internal/cashcount` (vault + selective machine cash count — BA/checklist/photo/e-sign/recap report → reconciliation runs externally in Rec 7 (FSD v1.0, 2026-10-01); tables not yet approved, see Sec 3 DB map note)

**Finance**: `internal/invoice` (invoicing trip, FSD v1.0 §6: CROWN computes the vendor trip billing + vendor review/appeal + approval — NO payment execution) · `internal/reconciliation`

**CIT**: built in ATM `backend/` (decision 2026-10-08, not `backend-exq`) — first slice = rencana CIT tim ACM (Phase 2.2a, `.claude/sdlc/cit-acm-plan/`). Logical scope: `internal/cit` · `internal/journal` · CIT reconciliation (order vs DSR vs journal)

**Integration**: `internal/corebanking` (escrow **batch file** ingest + parse -> feeds reconciliation)
### DB logical groups (canonical table names)
*   **Auth**: `roles`, `users` (add `auth_source` = ldap|local; password hash only for local)
*   **Core**: `audit_logs`, `approval_requests`, `master_data_change_requests` (staged master-data changes — see Sec 12), `master_data_import_batches` (CSV import files, one approval per batch, idempotent per SHA-256 — Sec 12), `documents`, `notifications` + `notification_emails` (migration `025`: in-app row per recipient user + email outbox per address; detail [docs/data-map.md](./docs/data-map.md#notifications-migration-025)), `import_jobs` (migration `019`: one row per file version, unique per hash, status machine pending→processing→completed→superseded / failed→max_retries_exhausted; **replaces `retry_file_tracking`**; helper is Python-only today, `lib/import_jobs.py` — Go `internal/importjob` comes with the first Go file ingest (forecast 2.1 engine dropped 2026-10-08)), `late_detections`, `scan_runs`, `retry_audit_logs` (EOD tracking, `retry_audit_logs.file_id` → `import_jobs.id`), `export_jobs` (migration `034`, see bullet below), `schema_migrations` (migration tracking: `version` = file name PK, `checksum` SHA-256, `applied_at`, `applied_by` = DB `current_user`, `baseline` bool; created by `backend/cmd/migrate` itself with `CREATE TABLE IF NOT EXISTS`, not by a migration file — be-tech-debt D1)
*   **Auth/Core — Role Management** (approved, `.kiro/specs/role-management`; originally migration `040_role_permissions.sql`, now part of `001_baseline_schema.sql` + seeded in `002_baseline_seed.sql` — applied):
    *   Columns + constraints: see [docs/data-map.md](./docs/data-map.md#role-management-tables-menu_features-role_permissions). `role_permissions` row presence = grant; new roles start with zero access.
*   **Auth/Core — role portal + cakupan pihak** (migration `047`, applied to dev 2026-11-25, `.kiro/specs/role-management-revamp/`): kolom `roles.portal` (+ `roles_portal_chk`, `roles_portal_prefix_chk`), `roles.party_scope text[]` (+ `roles_party_scope_values_chk`, `roles_party_scope_portal_chk`), `menu_features.portal` (+ `menu_features_portal_chk`); katalog vendor `vendor-dsr`, `vendor-orders`, `vendor-realizations`. Detail: [docs/data-map.md](./docs/data-map.md#role-portal-migration-047).
*   **Auth/Core — permission catalog coverage** (migration `046`, applied to dev 2026-11-24, `.kiro/specs/permission-catalog-coverage/`): `menu_features.assignable_roles text[]` (NULL = any internal role); menus `approvals`, `exports` + 19 feature keys. Detail: [docs/data-map.md](./docs/data-map.md#permission-catalog-coverage-migration-046).
*   **Master**: `vendors` (incl. `legal_name`, `npwp`, `kind` = FLM_VENDOR|INTERNAL — see vendor-pricing note below), `vendor_branches`, `branch_coverage_areas`, `vendor_vaults` (category ATM/CASH/ATM_CASH), `vendor_pics`, `vendor_packages_branch` (renamed from `vendor_packages`, migration `011`; as of migration `016` a branch-scoped special price table — "harga khusus cabang" — see Sec 12), `cimb_branches`, `package_frequencies`, `vendor_package_prices` (vendor-wide PT/branch/ATM-override price tree, unrelated to and unchanged by migration 016; identifier column split into `package`/`package_code` by migration `017` — see below), `locations`, `atms` (incl. `cimb_branch_id`, `price_machine_group`, `price_class` generated columns), `atm_vendor_packages` (= ATM assignments/kelolaan ATM: effective-dated, no overlapping active period per ATM; two package sources since migration `023`: `vendor_package_id` → `vendor_packages_branch` (paket khusus cabang) **or** `vendor_id` + `vendor_branch_id` + `package` (label paket vendor-wide from `vendor_package_prices.package`), exactly one via `avp_source_chk`; the managing cabang is always known — see Sec 12). **There is no `vendor_assignments` table** — earlier drafts of this map used that name; the real names above follow the DB (decision D4, Sec 12). Most are soft-disabled (`is_active`/`deleted_at`), never hard-deleted, **except `branch_coverage_areas`** (pure link table, no soft-delete columns; removed by deleting the row, FK `ON DELETE CASCADE` from `vendor_branches`) **and `vendor_packages_branch`/`vendor_package_prices`** (effective-dated history since migration 016/009 respectively — "disable" closes `effective_end_date`, never a row toggle, never hard-deleted either).
    *   Detailed per-table notes + migration history (pricing 009/010, code split 017, regions 018, `branch_coverage_areas` 007, vault category 008): [docs/data-map.md](./docs/data-map.md). Rules that always apply:
    *   `ROH` (`vendors.kind='INTERNAL'`) is an internal CIMB-branch unit, not an FLM vendor, never billed; its branches live in `cimb_branches`.
    *   Two separate price tables — don't conflate: `vendor_package_prices` = vendor-wide PT/branch/ATM-override tree; `vendor_packages_branch` = a branch's own special price. Both effective-dated; "disable" closes `effective_end_date`.
    *   `vendor_package_prices.package` = label ("PAKET 3", joins `package_frequencies.package_code`); `vendor_package_prices.package_code` = unique per-row code, **server-generated at apply time, never client-supplied**.
    *   `atms.price_machine_group`/`price_class` are generated columns; unmapped → NULL so pricing lookups fail hard, never mis-price.
    *   `vendor_vaults.type` is always mirrored from `category` — never set it independently.
    *   `branch_coverage_areas` is read-only today; if it gets a screen, use the master-data maker-checker pattern (Sec 12).
    *   `regions` has soft-delete (018); disable is blocked while a `locations` row **or an active vendor branch** (042) references it, checked inside the disable tx after `FOR UPDATE` on the region row.
    *   Known gaps: handler `integration_test.go` only runs migrations 001+002; ATM assignment doesn't validate `machine_group`/`price_class` match (accepted 2026-09-23).
*   **ATM**: `atm_dsr_uploads`, `atm_dsr_rows`, `replenishment_instructions`, `cash_count_schedules`, `cash_count_evidences` (table names approved 2026-09-25; columns defined by the Phase 5 spec)
*   **ATM — kuota kunjungan replenish** (migration `021_atm_visit_quota.sql`, applied to dev 2026-10-01, `.claude/sdlc/atm-visit-quota/`): `atm_visit_quotas` (sisa per ATM; `remaining` may go negative = kelebihan kuota; no automatic reset), `atm_visits` (one counted visit per (vendor_request, ATM), UNIQUE, soft-cancel only), laporan selesai berhasil/gagal per ATM (since migration 026 stored on `vendor_request_tickets.result`; `vendor_request_atm_results` was dropped) + `vendor_requests.status` `completion_pending` and `completion_*` columns. Kuota = `package_frequencies.cr_frequency` of the active package — **read-only, never modified**; no `jumlah_kunjungan` column exists. Detail: [docs/data-map.md](./docs/data-map.md#atm-visit-quota-migration-021).
*   **ATM — tiket replenish + nomor request per region** (migration `026_replenish_ticket_region.sql`, applied to dev 2026-10-08, `.claude/sdlc/replenish-ticket/`): `vendor_request_tickets` (one **active** ticket per (request, ATM) = one trip, `<terminal_id>_<50K|100K|MIX>_<YYYYMMDD replenish_date>_<NNN>`, NNN global per (terminal_id, replenish_date), never reused; FK `request_number` → `vendor_requests.request_number`, no `vendor_request_id`; holds the laporan selesai `result`), `vendor_branches.region_code` (clean code, maker-checker master data; NULL = requests for that cabang are rejected; since migration 042 an FK to `regions.code`), `vendor_requests.region_code` (snapshot) + `vendor_request_number_seq.region_code` (counter per vendor+region+date). Detail: [docs/data-map.md](./docs/data-map.md#replenish-ticket--request-region-migration-026).
*   **CIT — penetapan vault ACM** (migration `027_acm_vault_assignment.sql` + comment-only `028`, applied to dev 2026-10-08, `.claude/sdlc/cit-acm-plan/`): `dsr_location_vault_maps` (label lokasi DSR → `vendor_vaults`, master-data maker-checker), `acm_areas` + `acm_area_branches` (one area per branch) + `acm_area_members`, `vendor_request_vault_plans` (one per request × area), `vendor_request_vault_assignments` (one vault branch per request × ATM, tier 1–3, urgent, saldo/kapasitas snapshot); `dsr_daily_rows.flow` + `saldo_akhir`; `vendor_requests` statuses `vault_assignment → vault_review → ready` + `vault_flow`/`vault_reviewed_*`/`vault_rejection_reason`; roles `ACM-USER`/`ACM-SPV`. Detail: [docs/data-map.md](./docs/data-map.md#acm-vault-assignment-migration-027--comment-028).
*   **CIT — kirim ke vendor** (migration `029_vendor_request_send.sql`, applied to dev 2026-10-09, `.claude/sdlc/cit-send-vendor/`): `vendor_request_vendor_parties` (one per request × branch × role replenish|vault, `content` jsonb snapshot of what the vendor sees, status pending/accepted/rejected/withdrawn, never deleted) + `vendor_request_vendor_party_events` (append-only); `vendor_requests` statuses `sent_to_vendor → vendor_accepted` / `vendor_rejected` + `vendor_sent`/`sent_at`/`vendor_accepted_at`. Detail: [docs/data-map.md](./docs/data-map.md#send-to-vendor-migration-029).
*   **CIT — pemenuhan vault per request** (migration `030_vault_allocation.sql`, applied to dev 2026-10-13, `.claude/sdlc/cit-vault-select/` v3; **replaces** 027 per-ATM assignment + area per cabang for new plans): `acm_area_regions` (region_code → one Area ACM), `vendor_request_vault_plans` one live plan per request (partial unique) + `buffer_reason`, `vendor_request_vault_allocations` (+ `_amounts`, amount multiple of denom) = vaults (CASH/ATM_CASH) per plan, `vendor_request_vault_tickets` (tiket pemenuhan vault per request × vault, `<vault_code>_<YYYYMMDD>_<NNN>`, never reused). `acm_area_branches` + `vendor_request_vault_assignments` kept, unused. Detail: [docs/data-map.md](./docs/data-map.md#vault-allocation-per-request-migration-030).
*   **ATM — realisasi replenish vs order** (migration `031_replenish_realization.sql`, applied to dev 2026-10-14, `.claude/sdlc/replenishment-realisasi/`): `holidays` (Core; workday = Mon–Fri minus active rows, one active row per date, ADMIN-only), `vendor_request_realizations` (+ `_amounts`; vendor realisation report, one per replenish ticket), `replenish_classifications` (+ `_amounts`; per ticket or `no_order` per unmatched `itm_replenish` row, written only by the Python job `replenish_classify`, final rows never recomputed; order/ITM/vendor amounts + generated `diff` stored). Money `bigint` IDR. Detail: [docs/data-map.md](./docs/data-map.md#replenish-realization-migration-031).
*   **Auth/Master — cakupan pihak vendor** (migration `032_vendor_party_scope.sql`, applied to dev 2026-10-20, `.kiro/specs/vendor-party-scope/`): roles `VENDOR-ATM-USER` (pihak replenish saja) + `VENDOR-VAULT-USER` (pihak vault saja), `role_permissions` copied from `VENDOR-USER`; `users.vendor_branch_id` must be a cabang of the same vendor (composite FK `users_vendor_branch_owner_fk` → `vendor_branches (id, vendor_id)`, UNIQUE `vendor_branches_id_vendor_uq`); `vendor_pics.roles text[]` ⊆ {replenish, vault, cashcount}, default all three, empty = contact only. Detail: [docs/data-map.md](./docs/data-map.md#vendor-party-scope-migration-032).
*   **Peran PIC vendor — deviasi GR#3 (vendor-party-scope, Req 9 / D6e, 2026-10-21)**: ubah `vendor_pics.roles` (replenish/vault/cashcount) lewat layar (`PUT …/admin/vendors/{vendorID}/pics/{id}/roles`) **langsung berlaku** tanpa maker-checker; `audit_logs` (`vendor_pic_roles_updated`, before/after) ditulis dalam **tx yang sama** (audit gagal = rollback); guard `ADMIN`/`ADMIN_PARAM` di route + service layer. Create PIC dan impor CSV PIC tetap maker-checker (D1–D4); field PIC lain tetap maker-checker.
*   **Core/ATM — laporan DSR telat** (migrasi `033_dsr_receipts.sql`, applied to dev 2026-10-27, `.claude/sdlc/dsr-late-report/`): `dsr_receipts` (append-only, satu baris per commit DSR yang dikonfirmasi; ditulis `dsr_etl.py` dalam tx yang sama dengan `dsr_uploads`). Detail: [docs/data-map.md](./docs/data-map.md#dsr-receipts-migration-033).
*   **Core — ekspor asinkron** (migration `034_export_jobs.sql`, applied to dev 2026-10-28, `.kiro/specs/vendor-data-export/`): `export_jobs` (one row per export request, dedupe per user + `params_hash`, status queued → running → succeeded → downloading → downloaded / expired) + `export_job_chunks` (CSV bytes per chunk, deleted after download, failure, or 10 minutes after ready). Migration `035_export_jobs_reports.sql` (`report_params jsonb`, report kinds `dsr_late_daily`, `dsr_late_summary`, `replenishment_amount_mismatch`, `replenishment_trips`; applied to dev 2026-10-29 via `migrate up`). Detail: [docs/data-map.md](./docs/data-map.md#export-jobs-migration-034).
*   **Core — impor CSV data master** (migration `036_master_data_import_batches_file_name.sql`, applied to dev 2026-11-02 via `migrate up`, `.kiro/specs/master-data-import-revamp/`): kolom `master_data_import_batches.file_name` (text NULL, CHECK 1–255; batch sebelum 036 tetap NULL).
*   **Finance**: `invoice_uploads`, `invoice_items`, `invoice_reconciliation_results`
*   **CIT**: `cit_orders`, `cit_handover_evidences`, `cit_journals`, `cit_dsr_uploads`, `cit_reconciliation_results`
*   **Integration**: `escrow_batch_files`, `escrow_batch_rows`, `escrow_reconciliation_results`
*   **Vendor PKS: applied to dev 2026-11-05 (migrations `022` + `037`, `.kiro/specs/vendor-pks/`)**: tabel `vendor_pks` (satu PKS aktif per vendor, riwayat via `replaced_at`, terminate via `terminated_at`; status dihitung fungsi `vendor_pks_status()`, bukan kolom), `vendor_pics.is_director` (Direktur Utama = PIC tingkat vendor; tanpa login, tanpa roles, bukan penerima notifikasi; constraint di `037`), kind ekspor `vendor_pks` (`037`). `vendors` tidak berubah (D32). Detail: [docs/data-map.md](./docs/data-map.md#vendor-pks-migrations-022-037).
*   **Vendor PKS per Type: applied to dev 2026-11-18 (migration `043`, `.kiro/specs/vendor-pks-type/`)**: tabel master `vendor_pks_types` (maker-checker `vendor_pks_type`, `code` unique, `name`, default seed CIT & FLM, nonaktif diblokir jika type masih dipakai oleh PKS aktif/terminated). Tabel `vendor_pks` dimodifikasi: `pks_type_id` (FK NOT NULL), `wod_number` (NOT NULL, unique global case-insensitive pada PKS aktif), `vendor_pks_active_uq` menjadi per `(vendor_id, pks_type_id)` aktif (satu PKS aktif per vendor per type). Change request PKS kini per `(vendor_id, pks_type_id)`. CSV vendor ekspor tidak lagi memuat kolom PKS (kini 7 kolom); ekspor `vendor_pks` di `backend-exq` per PKS aktif dengan kolom type dan WOD, serta filter berpasangan `pks_type` + `pks_status` (termasuk status netral `belum_diisi`). Detail: [docs/data-map.md](./docs/data-map.md#vendor-pks-type-migration-043).
*   **Daftar PKS + reminder per PKS: applied to dev 2026-11-19 (migration `044`, `.kiro/specs/vendor-pks-list/`)**: kolom `vendor_pks.renewal_days` (`integer NOT NULL DEFAULT 270`, CHECK 30–3666 dan ≤ masa PKS; backfill hanya baris yang bukan 270). Fungsi status baru `vendor_pks_record_status(replaced_at, terminated_at, effective, expiry, renewal_days, today)`; fungsi lama `vendor_pks_status` + `vendor_pks_validity_months` di-drop oleh `045` (applied to dev 2026-11-19). Menu `settings.pks` (`sort_order` 2); `role_permissions`: ADMIN, ADMIN_PARAM → `settings.pks`; ATM-SPV → `settings` + `settings.pks` (baca saja). Env `VENDOR_PKS_RENEWAL_MONTHS` sudah dihapus. Detail: [docs/data-map.md](./docs/data-map.md#daftar-pks--reminder-migration-044).
*   **Auth — ext-user-api (migration `039_ext_api_clients.sql`, applied to dev 2026-11-10 via `migrate up`, `.kiro/specs/ext-user-api/`)**: role `EXT-CLIENT` (tanpa `role_permissions` = tanpa hak menu; tidak bisa login); `users.auth_source='service'` = akun layanan client (inactive, tidak bisa login, tidak tampil di API admin user); tabel `api_clients` (`client_id` format `crown_` + 26 karakter base32, `secret_hash` bcrypt, `credential_version`, `scopes` ⊆ `users:read`/`users:write`, `assignable_roles` dengan CHECK yang mencerminkan `pkg/userrules.PrivilegedRoles`, `allowed_cidrs`, `service_user_id` UNIQUE → akun layanan, `is_active`/`disabled_at`; tanpa DELETE).
*   **Still NOT migrated (FSD v1.0, approved 2026-10-05; split off to `vendor-cis-limit`)**: `vendor_branches.cis_limit_amount/cis_limit_currency` (area vault vendor = `vendor_branches`; edits go through master-data maker-checker), `vendor_vaults.escrow_account` (one escrow per vault; an area with ATM + Cash escrow uses separate ATM and CASH vaults, not `ATM_CASH`). PKS Amber threshold = 9 months, a constant/config. CIS coverage: avg ≤ limit → Covered. Monitoring Limit CIS deferred until escrow balance ingest exists.
*   **Cash count — parameter + mapping PIC (migration `041_cash_count_parameters.sql`, applied to dev 2026-11-13 via `migrate up`, ScDD 5.1)**: `cash_count_category_params` (one row per set, one active set, versioned via `superseded_at`), `cash_count_anomaly_categories`, `cash_count_checklist_items` (no seed), `cash_count_areas` + `cash_count_area_regions` (one region one area, link table), `cash_count_pics` (COORDINATOR per `region_code` / EXECUTOR per area); roles `CC-CWM`, `CC-COORDINATOR`, `CC-EXECUTOR`, `CC-CCR`, `CC-RECON`, `CC-D3`, `CC-D2`; export kind `cash_count_pics`. All master-data maker-checker; maker role per entity type (`CC-CWM`/`CC-CCR`, ADMIN read-only). Detail: [docs/data-map.md](./docs/data-map.md#cash-count-parameters-migration-041).
*   **Region baku ATM + cabang vendor (migration `042_region_standardization.sql`, applied to dev 2026-11-18 via `migrate up`, `.kiro/specs/region-standardization/`)**: `regions` = the one region list for ATMs (`locations.region_id`) **and** vendor branches; 13 rows renamed in place to vendor-branch-style codes (`BALNUS, INDTIM, JABAR, JATENG, JATIM, JKTBAR, JKTPST, JKTSEL, JKTTIM, JKTUTR, KAL, SUMATERA, TGR`, ESQ names). `vendor_branches.region_code` → FK `regions.code` (`vendor_branches_region_code_fk`); **`vendor_branches.region` dropped** — the branch's region name is `regions.region`. New table `region_cities` (code, name, `region_id`; 22 former city codes; table only, no screen/API). Region code rule everywhere = `^[A-Z0-9]{2,10}$`. Branch submit/CSV/apply accept only an **active** region (apply takes `FOR SHARE` on it). `acm_area_regions` / `cash_count_*` were remapped but have **no** FK to `regions` yet. Temporary `migration_042_backup` feeds `backend/scripts/dev/rollback_042_region_standardization.sql`; drop it in a later migration. Detail: [docs/data-map.md](./docs/data-map.md#region-standardization-migration-042).
*   **Cash count — table NAMES approved 2026-11-12 (user, ScDD 5.0 K8), columns NOT approved, NOT migrated**: `cash_count_reschedule_requests`, `cash_count_machine_assignments`, `cash_count_machine_assignment_atms`, `cash_count_vault_results`, `cash_count_machine_cassettes`, `cash_count_checklist_answers`, `cash_count_reconciliations` (+ the earlier `cash_count_schedules`, `cash_count_evidences`). Columns are decided per phase at gate 1 — [.claude/dev-plan/plan-perscope/dev-phase-perscope/5-cash-count/](./dev-plan/plan-perscope/dev-phase-perscope/5-cash-count/README.md); the column draft in data-map is input, not approved. PKS status/flag and CIS coverage are computed on read; daily escrow balance comes from the planned `escrow_batch_rows`. Detail + open questions: [docs/data-map.md](./docs/data-map.md#proposed--fsd-v10-2026-10-01--not-approved-not-migrated).
> Need a new table/column? Propose here FIRST, get approval, then migrate.
* * *
## 3a. Business Rules & Requirements
> Full URS summary (FNC 001–003, forecast uploads, pemenuhan/pengambilan dana, reports, dashboard, cash count, invoice recon, NFR, DGCC): [docs/requirements.md](./docs/requirements.md). Anything there not in code/schema is a **spec**, not live behaviour — check code first. Flow diagrams: `.claude/feature-flows/<feature>/feature-flow.md`.

Always-on rules (money/recon — never re-derive):
*   **Forecast / Order ATM (decided 2026-11-12, user; supersedes 2026-10-08)**: CROWN runs no forecasting model of its own — the DMAA team sends `Order_All_*.xlsx` (ready 06:00), `backend_python/dmaa/dmaa_etl.py` loads `dmaa_files` + `dmaa_atm_forecast`. DMAA `amount_replenish` is **no longer the final order amount**: CROWN adjusts it with the vendor DSR and forms the final replenishment order per FSD v1.0 §3 (`.document/DSR End To End Cash Management V01.md`): step 8 `(Forecast Replenish + Plan Replenish) − (Saldo DSR + Forecast Refund)` at 09:30–10:00 (Plan Replenish = the H-1 forecast file), complaint/project upload with duplicate-ATM-ID drop + info email, blank-amount orders filled by ATM Monitoring, manual adjust 11:45–12:00, final order shown 12:30. **Not built** — today's Vendor Request still takes the DMAA amount as is; needs a full Kiro spec (money, Sec 4 #7), dev-plan 2.4a. Refund: `amount_refund = 0` until DMAA sends it. Problem-ATM exclusion + FSD input lists (complaint/project/problem/adjustment) **are CROWN's job** (Phase 2, not built yet). Distinct from the EOD `Final Realisasi` formula (Sec 14).
*   DSR upload deadline **09:00**; late/missing DSR feeds the FLM penalty report.
*   No extra order for an ATM with an emergency/adhoc order issued up to H-1 or active on H0; ATMs in "problem" status are excluded from recommendations.
*   Key NFRs: dashboard ≤3s p95 · DSR upload ≤30s/doc · 300 concurrent users · office hours 07:00–20:00, uptime 24×7.
* * *
## 4\. AI Collaboration Rules (the leash)
1. Plan first for non-trivial work: list files + steps, wait for OK.
2. Small diffs, one concern. No drive-by refactors.
3. Ask, don't guess on names/contracts/rules. No invented APIs/columns/env.
4. Respect stack & module map. No new deps without approval.
5. Read before edit. Match existing patterns in `pkg/` and `internal/`.
6. No hallucinated files/functions.
7. STOP & flag on: auth, money/journal, reconciliation, data migrations, deletes. These always need a full gated chain: a Kiro spec, or ScDD with its filled `## Gerbang Sec 4 #7` (formula + numeric examples, schema approval, money/RBAC/maker-checker tests, security review — Sec 4a, decided 2026-11-12).
8. State tradeoffs in 1-2 lines.
9. Every feature ships with tests (Sec 8).

* * *
## 4a. AI-Native SDLC (per-feature artifact chain)
> **Standard (changed 2026-11-09, user): hybrid Kiro + gates.** New features use a Kiro spec in `.kiro/specs/<feature>/`; format, headings, traceability checklist and the stage/gate map: [`.kiro/steering/kiro-spec-standard.md`](../.kiro/steering/kiro-spec-standard.md) (Sec 7 there). Ref: Claude Academy "AI-Native SDLC Playbook". Reference examples: `.kiro/specs/vendor-pks/`, `.kiro/specs/done/`.

Every non-trivial feature moves through 6 stages, recorded in the spec folder. Every file carries a `> Status: draft | accepted YYYY-MM-DD (<role>)` line under its title; only a human sets `accepted`. Together those files are the audit trail.

| Stage | Artifact (`.kiro/specs/<feature>/`) | Human gate (AI never self-approves) | AI does |
| ---| ---| ---| --- |
| 1 Plan | `requirements.md` → `## Introduction` | Product owner accepts Introduction; open questions answered | Capture problem/outcome/constraints in the originator's words; list open questions, don't answer them |
| 2 Design | `requirements.md` (EARS) + `design.md` | PO accepts requirements; engineer accepts design | Requirements, API, data model, Correctness Properties, out-of-scope; flag Sec 4 #7 items (auth/money/recon/migration/delete) |
| 3 Build | `tasks.md` | Engineer accepts tasks | Tasks with `_Requirements:_`, Model Split, Task Dependency Graph → then small diffs; keep `tasks.md` in sync with the diff |
| 4 Test | `tasks.md` → `## Notes` → `### Test Results` | Build + tests green | Feedback loop: run `go test ./...` / `npm test` / typecheck / build, fix until green; trace tests → requirements/properties |
| 5 Deploy | `review.md` | Code owner merges | Review passes (bugs / security / compliance), Important vs nit, Sec 11 DoD checklist |
| 6 Maintain | `incidents.md` | On-call | Log incidents, add a regression test/eval per incident; a breach → new spec (loop closes) |

**Rules for the AI:**
0. **Ask first, every time.** For any feature addition or fix, before writing code ask the user: *"Pakai spec Kiro baru (`.kiro/specs/<feature>/`), Scope Driven Development (ScDD), UI Revamp (`.claude/ui-revamps/<screen>/`), Small Work (`small-works.md`), atau cukup dokumentasi bug fix?"* Check the ScDD entry checklist (and the UI Revamp + Small Work fit checks) first and **suggest** one method with the checklist points that pass/fail (e.g. "PO conflict #2 open → Kiro"). Wait for the answer. Bug-fix documentation goes in [bugfixes.md](./bugfixes.md) (newest first, use its template). Don't decide it yourself. Rule 3 below is only the default you suggest; the user makes the call. Anything touching Sec 4 #7 or the schema always gets a full gated chain (Kiro, or ScDD with its Sec 4 #7 gate).
1. Before coding a feature, check `.kiro/specs/<feature>/`, ScDD `.claude/dev-plan/plan-perscope/dev-phase-perscope/<n>-<scope>/`, and `.claude/sdlc/<feature>/` (legacy, rule 7). Missing → start at `requirements.md` `## Introduction` (Kiro) or the scope `README.md` roadmap (ScDD). Never skip a stage or start the next one before the previous artifact is accepted by a human.
2. Work only from the latest accepted artifact. If code and artifact disagree, STOP and ask. Don't silently fix either one.
3. Small fixes/typos/single-file bugs are exempt, so there's no artifact chain for them; small non-bug changes go through Small Work (below). Anything touching Sec 4 #7 or the schema is never exempt.
4. Manual browser verification is the user's job (Golden Rule #10). Record it in `### Test Results` as "outstanding (user)" and never mark it done.
5. When a stage finishes, update the feature row in `development-progress.md` (ScDD: one row per scope, updated at every gate).
6. Lessons from incidents/reviews go to `.claude/lessons-learned.md`. A durable rule goes into this file, as a versioned change, reviewed like code.
7. Features started in `.claude/sdlc/<feature>/` (old 6-file chain intent → spec → plan → tests → review → incidents, how-to in [`.claude/sdlc/README.md`](./sdlc/README.md)) finish there; don't migrate them. New features use `.kiro/specs/` or ScDD. Kiro specs already started finish in Kiro; ScDD is for new scopes only.

### Scope Driven Development (ScDD) — second method (decided 2026-11-12, user)
> Standard: [`.kiro/steering/scope-driven-standard.md`](../.kiro/steering/scope-driven-standard.md). Skill: `cms2-scope`.

For scopes whose **requirements are already clear** in an official source (DSR/FSD/URS). No EARS `requirements.md`: each phase file holds numbered **AC** (`AC-5.1-01`) pointing to source lines, then design + tasks (`_AC:_`), test results, review and incidents in the same file.
*   **Where**: `.claude/dev-plan/plan-perscope/dev-phase-perscope/<n>-<scope>/` → `README.md` (roadmap: entry checklist per phase, phase table, dependencies, cross-phase decisions) + `<n>.<m>-<slug>.md` per phase. The area file `plan-perscope/<n>-<scope>.md` stays the summary and the only home of area checklist + PO conflicts.
*   **Entry checklist, per phase**: official source · every rule points to source lines · PO conflicts decided · new tables approved. A failing point goes to a no-code `<n>.0-keputusan.md` phase; only dependent phases wait.
*   **Gates** (human only): roadmap README once per scope; per phase (1) plan accepted, (2) build + tests green, (3) review + merge. Mid-build ambiguity → phase `blocked`, new AC, gate 1 again (README too if >1 phase changes).
*   Execution: `claude-cms-orchestrator` / `cms-task-runner` with the phase file path.

### UI Revamp — third method (decided 2026-11-20, user)
> Skill: `cms2-ui-revamp` (stages, gates, skill per stage). Gemini twin: `.agents/ui-revamps/`.

For redesigning **existing** screens of one portal (layout, table/filter/modal overhaul, 4 UI states, brand alignment, responsive, a11y). **Fit check**: no schema/migration, no new/changed endpoint (`openapi.yaml` unchanged), no new business rule, nothing in Sec 4 #7 (money *display* is fine). Fails → Kiro or ScDD.
*   **Where**: `.claude/ui-revamps/<screen>/` → `audit.md` → design mockup on the **"Design" Artifact type** + `design.md` (link + artboard → audit point map) → `ui-spec.md` → `tasks.md` (waves + `## Test Results` + `## Review`); after merge move to `.claude/ui-revamps/done/<screen>/`. Mockups use dummy data only.
*   **Gates** (human only): audit accepted · design accepted · ui-spec accepted · tasks accepted · build + tests green · review + merge. Browser check stays `outstanding (user)`.
*   **Skills**: `ui-ux-pro-max` mandatory for design, spec + code (Sec 13 brand wins); audit `design:design-critique` + `design:accessibility-review`; design `artifact-design`, `ui-styling`; spec `ecc:design-system`, `design:design-handoff`; code `ecc:react-patterns`, `ecc:react-testing`, `ecc:frontend-a11y`; review `/code-review` + `ecc:react-review`.

### Small Work Development — fourth method (decided 2026-11-20, user)
> Log + template: [small-works.md](./small-works.md).

For small **non-bug** changes (label/copy, add/hide/reorder a UI element, small tweak to existing behaviour, docs/tooling/config). **Fit check**: one concern, a few files (≤ 5 as rule of thumb), no schema/migration, no new/changed endpoint, no new business rule, nothing in Sec 4 #7, not a bug (→ bugfixes.md), not a screen redesign (→ UI Revamp). Fails → another method.
*   **Where**: one entry in `small-works.md` (newest first): Request · Fit check · AC · Change · Tests · Commit.
*   **Gate** (human only): user OKs the AC before code; then build + tests green and review before commit. Browser check stays `outstanding (user)`. No `development-progress.md` row.

* * *
## 5\. Cross-Cutting Domain Rules (NON-NEGOTIABLE)
*   **Auth split**: Internal -> LDAP bind (no local password). Vendor -> local creds (bcrypt/argon2), separate frontend + login route. Both issue same JWT; role + auth\_source in claims. Vendors scoped to own assignments only.
*   **Maker-checker**: any create/update/delete on financial or master data -> `approval_requests` (pending -> approved/rejected). Effect applies only after approval. Maker != checker.
*   **Invoice (decided 2026-11-12, user)**: CROWN **computes** the monthly trip invoice per vendor per FSD v1.0 §6 (`.document/DSR End To End Cash Management V01.md`): price scheme upload (replaces the previous one, upload date = effective date), ATM master from ESQ, trips per ATM vs package minimum, prorata for mid-month activate/deactivate, penalties; vendor reviews and may appeal, then approval. Does NOT trigger/execute payment (SMART, outside CROWN). Terminal = finalised invoice, downloaded by VOC.
*   **Escrow reconciliation**: source = batch file from Corebanking. Ingest -> parse into `escrow_batch_rows` -> reconcile vs CMS cash position -> store deltas. Idempotent per file hash.
*   **Audit**: every state change writes `audit_logs` (who, what, before/after, when, ip).
*   **RBAC**: enforce at middleware AND service layer.
*   **Idempotency**: all file ingests (DSR/invoice/escrow) idempotent per file hash -> `import_jobs`.
*   **Consistent response**: `backend-exq` endpoints return the `pkg/response` envelope. Exception: ATM `backend/internal/handler` keeps its existing flat JSON shape for frontend wire compatibility (Sec 3) — match the neighbouring handlers there, don't mix shapes.

* * *
## 6\. Money, Data Integrity & DB Topology
*   Monetary/cash amounts as **numeric** (or integer minor units). NEVER float/double.
*   Currency: default IDR, always store code explicitly.
*   Timestamps: timestamptz, store UTC, display Asia/Jakarta.
*   **Read/Write split**: Primary pool -> all writes + transactional reads. Replica pool -> reporting, dashboards, cash monitoring, exports, heavy reads. Repos expose `db` (primary) vs `dbRead` (replica). Never write on replica. Read-after-write in same flow uses primary (beware replica lag).
*   Reconciliation results reproducible & explainable (store inputs + deltas).
*   Keep raw rows (`atm_dsr_rows`, `escrow_batch_rows`) separate from summaries.

* * *
## 7\. Glossary

| Term | Meaning |
| ---| --- |
| DSR | Daily Status Report: cash position per ATM/CRM per day. |
| CIT | Cash in Transit: physical pickup/delivery by vendor. |
| Replenishment | Instruction + execution to refill ATM cash. |
| Vault | Vendor cash vault holding bank cash. |
| Escrow reconciliation | Match CMS cash position vs Corebanking escrow batch file. |
| Forecast (DMAA) | Forecast per ATM/denom/date received from the DMAA team; CROWN adjusts it with the DSR into the final replenishment order (2026-11-12). |
| Cash count | Physical count: vault (vendor) + selective machine. |
| Maker-checker | Two-person approval control. |
| Invoicing trip | CROWN computes the vendor trip invoice from executed replenishment (FSD §6); appeal + approve, no payment. |

* * *
## 8\. Testing
*   Go: `go test ./...`. Table-driven services. Mock repos for unit tests.
*   Integration: real Postgres for repo/API tests.
*   Frontend: component tests for critical flows on BOTH frontends.
*   Coverage >= 80% on `internal/*`. No merge with failing/skipped tests.
*   Always test: LDAP vs local auth, maker-checker gates, RBAC denials, money math, reconciliation deltas, replica-vs-primary routing.

* * *
## 9\. Env, Config & Docker

```plain
APP_ENV=development
PORT=8080
DATABASE_URL=postgres://user:pass@primary-host:5432/cms
DATABASE_REPLICA_URL=postgres://user:pass@replica-host:5432/cms
REDIS_URL=redis://localhost:6379
JWT_SECRET=change_me
SESSION_MAX_LIFETIME=1h
TRUSTED_PROXIES=            # CIDR/IP list of proxies (Nginx) whose X-Forwarded-For is believed; empty = none (QC F13)
LDAP_URL=ldap://ldap.company.local:389
LDAP_BASE_DN=dc=company,dc=local
LDAP_BIND_DN=
LDAP_BIND_PASSWORD=
SMTP_HOST=smtp.company.local
SMTP_PORT=587
SMTP_USER=
SMTP_PASSWORD=
SMTP_FROM=cms-noreply@company.co.id
GCS_BUCKET=
LOG_LEVEL=info
```

*   Never commit `.env`. Never log secrets/JWTs/LDAP/SMTP creds.
*   docker-compose (local): one file per backend — `backend/docker-compose.yaml` (backend + redis) and `backend-exq/docker-compose.yaml`, both `context: ..` (repo root). Postgres external. Frontends: `frontend/docker-compose.yml` (each app builds from its own folder).
*   Backend Dockerfile: multi-stage, distroless/alpine, non-root, HEALTHCHECK on /health. `backend/Dockerfile` and `backend-exq/Dockerfile` both build from repo root (context `.`) to resolve `pkg/` via `go.work`.
*   Frontend Dockerfiles: Vite build -> Nginx serve dist (one image per frontend).
*   .dockerignore: root `.dockerignore` is an allowlist for the backend builds (`go.work*`, `pkg/`, `backend/`, `backend-exq/`; never `.env`). Docker only reads the one at the context root, so per-folder files under `backend*/` are ignored. Frontends keep their own (node\_modules, dist, .env, .git).

* * *
## 10\. GCP Deployment
> Product map (Compute Engine, Load Balancer, CloudSQL primary + replica, GCS, Memorystore, Artifact Registry, Cloud Build, Secret Manager, DNS, Armor, Logging, Monitoring), pipeline: [docs/deployment.md](./docs/deployment.md).
*   **Target (decided 2026-11-05, user)**: ONE Compute Engine VM runs everything — both frontends (Nginx) and all backends (`backend` 8080, `backend-exq` 8081, Python EOD). FE and BE traffic are separated by a **GCP Load Balancer** in front of the VM; the LB routing detail (host/path rules, health checks, `TRUSTED_PROXIES`) is **not designed yet**. The earlier "2028: one VM per backend" plan is dropped.
*   **Now (development phase)**: everything runs on the developer's local PC; no GCP environment yet. `backend-exq` (8081) first deploys with the async export release (`.kiro/specs/vendor-data-export/`).
*   Both backends must share the **same** CloudSQL, **same** Redis (JWT blacklist + rate limits) and **same** `JWT_SECRET`; only ATM issues tokens, CIT only validates.
*   Images tagged by git SHA (never `latest`); keep the previous SHA deployable per service for rollback.

* * *
## 11\. Definition of Done
- [ ] Matches requirement + module/table map (Sec 3)
- [ ] Correct auth path (LDAP internal / local vendor), scoped RBAC
- [ ] Maker-checker + audit\_log wired (Sec 5)
- [ ] Reads on replica, writes on primary (Sec 6)
- [ ] Money as numeric, timestamps timestamptz
- [ ] Tests passing incl. auth/RBAC/money cases
- [ ] No secrets/config hardcoded; .env.example updated
- [ ] Response shape per Sec 5 (`pkg/response` envelope in `backend-exq`; flat JSON matching neighbours in ATM `backend`)
- [ ] New/changed endpoint in a module already in `backend/api/openapi.yaml` is in the spec and passes the contract test (`-run OpenAPI`) + `gen:api`; a new module starts with its spec
- [ ] Builds cleanly in Docker

* * *
## 12\. Resolved Decisions
*   Escrow integration: batch file -> `internal/corebanking` ingest -> reconciliation.
*   Invoice (2026-11-12, user): CROWN computes trip billing + appeal loop (FSD v1.0 §6). No payment execution.
*   Frontends: two separate SPAs. Internal = LDAP; Vendor = local creds in CMS.
*   Email: company SMTP relay.
*   DB topology: primary for write/update, read replica for reporting/dashboard/cash monitoring.
*   **CIT location + `backend-exq` (2026-10-08, user)**: CIT functions are built in ATM `backend/` (flat JSON, same layering). `backend-cit/` was renamed to `backend-exq/` (done 2026-10-20, 8b41612) — a backend for data export + dashboard monitoring queries (replica reads).
*   Backend topology: `backend/` (ATM) and `backend-exq/` (export + dashboard queries) are separate Go modules sharing `pkg/` (Sec 3). Target = ONE Compute Engine VM for FE + all backends behind a GCP Load Balancer (Sec 10, 2026-11-05; the 2028 split-VM plan is dropped). The module split still keeps each backend its own image/deploy unit.
*   Cash count (vault + selective machine) is confirmed in-scope per URS v0.3 Rev1, and its table names (`cash_count_schedules`, `cash_count_evidences`) were **approved 2026-09-25** into Sec 3; column design (and any extra BA/checklist/e-sign tables) is decided in the Phase 5 spec.
*   **Master-data maker-checker (D1–D4)** — every create/update/disable/enable on `vendors`, `vendor_branches`, `vendor_vaults`, `vendor_pics`, `vendor_packages_branch`, `vendor_package_prices`, `atms`, `atm_vendor_packages` is staged: `MasterDataChangeService.Submit` → `master_data_change_requests` + `approval_requests` → endpoint returns **202**; the row changes only on final approval, via a per-entity `Applier` registered in `cmd/api/main.go`, in one tx with an audit entry. Stale → not applied; apply failure → 409. RBAC at route group (`ADMIN`/`ADMIN_PARAM`) **and** inside `Submit`. CSV import = one batch, one approval, all-or-nothing (upsert) — **to be replaced by the FSD replace-all + re-upload-rejected-records flow (decided 2026-10-01, not yet built; see docs/requirements.md)**. Bulk format is CSV (stdlib) only for now. **New master-data entities must follow: queries → read-only repo → service `Submit` → `Applier` in `main.go` → handler 202.** Before touching any master-data entity, invoke the `/cms2-master-data` skill (full 9-step checklist).
*   **`admin/users`** apply immediately (not maker-checker), guarded `APPACCESS`. Local-user create issues a temp password + `must_change_password=true`.
*   **Role Management (and planned Region Management) — documented deviation from Golden Rule #3**: apply immediately, but the `audit_logs` write is in the **same transaction** (audit failure rolls back) and `APPACCESS`/`ADMIN` is re-checked at route + service layer.
*   **Role portal + party scope (`role-management-revamp`, migration `047`, applied to dev 2026-11-25)**: `roles.portal` (`main` | `vendor` | `service`) is locked to the name prefix by `roles_portal_prefix_chk` (`vendor` ⇔ `VENDOR-%`); `roles.party_scope text[]` ⊆ {`replenish`, `vault`}, required for vendor roles and NULL otherwise — it replaces the fixed `vendorrole.PartyRoles`/`ForParty` list. `menu_features.portal` (`main` | `vendor`) holds the Portal_Cabang catalog (`vendor-dsr`, `vendor-orders`, `vendor-realizations`); a grant must match the role's portal (422 `role_not_assignable`). Portal and scope cannot be changed after creation. Detail: [docs/data-map.md](./docs/data-map.md#role-portal-migration-047).
*   **Permission catalog (`permission-catalog-coverage`, 2026-11-24)**: the `menu_features` catalog drives sidebar, route guards (`requirePermission`) and ATM API mounts (`RequirePermission` in `main.go`; existing role guards stay in front of or inside the handler). `Always_On` keys always pass and cannot be revoked; `Locked` keys (`/admin/users`, `/admin/roles`) stay static, APPACCESS/ADMIN only. A grant to a role outside `assignable_roles` → 422 `role_not_assignable`. No new GR#3 deviation. Detail: [docs/decisions.md](./docs/decisions.md).
*   **Laporan DSR telat — Phase 2.3** (2026-10-27, user/PO decisions S1–S5 + K1–K5 via `.claude/sdlc/dsr-late-report/`, migration `033`, applied to dev): penerimaan DSR = commit ETL yang sukses (`dsr_receipts`, append-only, tx sama dengan `dsr_uploads`; vendor `dsr_etl.py` sendiri, bukan `import_jobs`); batas 09:00:00 WIB inklusif; cabang wajib kirim = cabang FLM aktif dengan ≥1 vault aktif, vault tanpa map lokasi hanya diperingatkan. Laporan bulanan hidup (dihitung saat dibuka, bukan snapshot). RBAC 4 role (`ATM-USER`, `ATM-SPV`, `BRANCH-ATM-SPV`, `ADMIN`), dicek di route + service. **Python = penulis notifikasi kedua** setelah 2.2c (`dsr_late_notify` → `notifications` + `notification_emails`, email oleh worker Go). Env `DSR_LATE_START_DATE` (Go) dan `RETRY_DSR_LATE_START_DATE` (Python) **harus sama** (K5). Detail: [docs/decisions.md](./docs/decisions.md).
*   **Kuota kunjungan ATM (2026-10-01)**: laporan selesai replenish is maker-checker on the Vendor Request itself (`approved → completion_pending → completed`, reject → back to `approved`; checker ≠ `completion_submitted_by`); approve counts one visit per successful ATM in the same tx. **Reset kuota + cancel visit = same documented GR#3 deviation as Role Management** (apply immediately, audit in the same tx, `ADMIN`/`ATM-SPV`/`BRANCH-ATM-SPV` re-checked at route + service). Over quota never blocks (flagged + on-screen warning) and, since 2026-10-07, notifies the report's maker + all active `ATM-SPV` in-app + email in the approve tx.
*   **Reminder PKS = documented deviation from Golden Rule #3 (`vendor-pks-list`, Req 2, sama seperti Role Management)**: `PUT /api/v1/admin/pks/{pksID}/reminder` langsung berlaku (tanpa maker-checker) untuk semua baris PKS, termasuk yang sudah diganti/terminasi; `audit_logs` (`vendor_pks_reminder_updated`, before/after) ditulis dalam **tx yang sama** (audit gagal = rollback); `ADMIN`/`ADMIN_PARAM` dicek di route + service layer. Create PKS dan perubahan field PKS lain tetap maker-checker.
*   **Soft-delete only** for `users`, `vendors`, `atms` (and other master data) — `is_active=false` + `deleted_at`, never `DELETE FROM`; enforced by `internal/repository/no_hard_delete_test.go`. `atms.terminal_id` is immutable after create.
*   **Notifications (Phase 0.3, 2026-10-07, `.claude/sdlc/notification/`, migration 025)**: `notification.Send` writes inside the caller's tx (rollback-safe); email goes through the `notification_emails` outbox, sent by a goroutine in `cmd/api` via stdlib `net/smtp` (retry 1/5/15 min, then `failed`; `SMTP_HOST` empty → rows `skipped`). `/api/v1/notifications` is self-scoped (claim `id`; someone else's id → 404); list/unread-count on the replica, mark-read on the primary. **Documented deviations**: retention = **hard delete** after 90 days (notifications are not master data); **no `audit_logs` per notification / mark-read** (the triggering event is audited). First consumer: over-quota on laporan selesai approve. EOD alert from Python deferred to Phase 7.
*   **Migration runner (BE-03, 2026-10-15, `.claude/sdlc/be-tech-debt/` Fase D)**: `backend/cmd/migrate status|up|baseline --through NNN` replaces the hand-run `psql -f` (Sec 2a). Rules: only top-level `NNN_*.sql` (not `archives/`); pending = every file not in `schema_migrations`, lower numbers that appear later included (so `022` will still run); each file runs as-is through `psql -v ON_ERROR_STOP=1 -X -q -f` (files own their `BEGIN`/`COMMIT`; `006` uses `CONCURRENTLY`), row written only after psql succeeds; first failure stops; an applied file whose SHA-256 changed stops the run before anything executes; one run at a time via `pg_advisory_lock(hashtext('cms.schema_migrations'))`; psql gets the connection through `PG*` env from `pgx.ParseConfig` (password never in argv/log). Not run at API start: a deploy step from the operator host outside 07:00–20:00 ([docs/deployment.md](./docs/deployment.md)). CI (`go-integration`, `python`) builds its DB with `go run ./cmd/migrate up`. **Dev baselined `--through 031` on 2026-10-15** (user OK; `status` = 29 applied, 0 pending, all `baseline=true`); 022/024 are not in the dir, so never marked — from now on every new file goes to dev through `migrate up`.
*   **Migration baseline (2026-09-18)**: `001_baseline_schema.sql` + `002_baseline_seed.sql` (dev password hash `password123`); old 001–040 live in `backend/migrations/archives/2026-09-18_pre-baseline/`. New migrations continue the sequence (currently up to `049_`; next free `050`; `048_dsr_location_seed.sql` (data-only seed `dsr_location_vault_maps`, `.kiro/specs/dsr-universal-template/`) applied to dev 2026-11-26 and `049_vendor_user_vaults.sql` (`.kiro/specs/vendor-user-registration/`) applied to dev 2026-11-25, both via `migrate up` (48 applied, 0 pending, checked 2026-11-27); `047_role_portal.sql` applied to dev 2026-11-25 via `migrate up` (46 applied, 0 pending; dev rollback `backend/scripts/dev/rollback_047_role_portal.sql`); `046_permission_catalog_coverage.sql` applied to dev 2026-11-24 via `migrate up` (45 applied, 0 pending; dev rollback `backend/scripts/dev/rollback_046_permission_catalog_coverage.sql`); `045_drop_old_vendor_pks_functions.sql` (drops `vendor_pks_status` + `vendor_pks_validity_months`, task 10 of `vendor-pks-list`; dev rollback `backend/scripts/dev/rollback_045_drop_old_vendor_pks_functions.sql`) applied to dev 2026-11-19 via `migrate up` (44 applied, 0 pending); `044_vendor_pks_list.sql` applied to dev 2026-11-19 via `migrate up` (43 applied, 0 pending); `043_vendor_pks_type.sql` applied to dev 2026-11-18 via `migrate up` (42 applied, 0 pending; `.kiro/specs/vendor-pks-type/`; seed `CIT` & `FLM`, constraints `vendor_pks_active_uq`, `vendor_pks_wod_uq`; `master_data_change_requests_vendor_pks_pending_uq`); `042_region_standardization.sql` applied to dev 2026-11-18 via `migrate up` (41 applied, 0 pending; 10 unfinished dev requests soft-cancelled first, rollback script exercised once on dev); `041_cash_count_parameters.sql` applied to dev 2026-11-13 via `migrate up` (40 applied, 0 pending); `040_vendor_vaults_revamp.sql` committed `dde5cfc` (`.agents/specs/vendor-vaults-export-revamp/`), applied to dev 2026-11-12 via `migrate up` (39 applied, 0 pending); `039_ext_api_clients.sql` applied to dev 2026-11-10 via `migrate up` (38 applied, 0 pending); `022_vendor_pks.sql` + `037_export_jobs_vendor_pks.sql` applied to dev 2026-11-05 via `migrate up` (36 applied, 0 pending); `036_master_data_import_batches_file_name.sql` applied to dev 2026-11-02 via `migrate up`; `035_export_jobs_reports.sql` applied to dev 2026-10-29 via `migrate up`; `034_export_jobs.sql` applied to dev 2026-10-28 via `migrate up`; `033_dsr_receipts.sql` applied to dev 2026-10-27 via `migrate up`; `032_vendor_party_scope.sql` applied to dev 2026-10-20 via `migrate up`; `031_replenish_realization.sql` applied to dev 2026-10-14; `030_vault_allocation.sql` applied to dev 2026-10-13; `029_vendor_request_send.sql` applied to dev 2026-10-09; `027_acm_vault_assignment.sql` + `028_dsr_flow_comment.sql` applied to dev 2026-10-08; `022` was reserved for `vendor-pks` (split from `vendor-pks-cis-limit` 2026-11-05) and is now used, see above; `024` was the dev seed of `vendor_packages_branch`, now archived; `025_notifications.sql` + `023_atm_assignment_vendor_source.sql` applied to dev 2026-10-07; `019_import_jobs.sql` + `020_import_jobs_current_uq_uploads.sql` applied to dev 2026-09-29, `021_atm_visit_quota.sql` applied to dev 2026-10-01, `026_replenish_ticket_region.sql` applied to dev 2026-10-08).
*   `vendor_packages_branch` and `atm_vendor_packages` were truncated by migration 011 — dev was re-seeded 2026-09-24 (verified 2026-10-07); a fresh DB built from migrations alone still has them empty.
*   **import_jobs (Phase 0.2, `.claude/sdlc/import-export-jobs/`)**: S7 — `retry_file_tracking` merged into `import_jobs`. S4 — documented deviation from Sec 5 audit: user actions write `audit_logs` (real `users.id`) in the same tx; system/scheduler actions write `retry_audit_logs` + structured log (`audit_logs.actor_id` is NOT NULL). C3 — the late/SLA check also reads the legacy source tables (`dmaa_files`, `itm_*_files`, `dsr_uploads`), read-only; ETLs unchanged. R4 — Go helper `internal/importjob` and contract tests deferred to forecast 2.1. R5 — Go JWT carries the user id in claim `id` (no `sub`).
*   **Tiket replenish + nomor request per region (2026-10-08, `.claude/sdlc/replenish-ticket/`, migration 026)**: new requests are numbered `REP-<vendor prefix>-<vendor_branches.region_code>-<YYYYMMDD>-<NNN>`; all ATMs of one request must resolve (active kelolaan) to one region code, a cabang without a code → 422; old numbers (`REP-<v>-<date>-<n>`, `VR-…`) are never rewritten and old requests skip the region check on edit. Each (request, ATM) gets one ticket at create (in the create tx, advisory lock per (terminal, date)); edits deactivate/reactivate/issue, never reuse a number; submit/approve/cancel don't touch tickets. Laporan selesai writes `result` on the active ticket. Vendor-branch CSV gained `region_code` (pre-026 files keep the current code). No GR#3 deviation.
*   **Penetapan vault ACM (2026-10-08, `.claude/sdlc/cit-acm-plan/`, migration 027)**: ATM-SPV approve now moves a Vendor Request to `vault_assignment` (`vault_flow=true`) and creates one `draft` vault plan per ACM area (by replenish branch; a branch without area waits + ADMIN warning, plan created when assigned). ACM-USER picks one vault branch per ATM (tier 1 same vendor+region, 2 other vendor same region, 3 other region = urgent + reason), ACM-SPV approves per area; all areas approved → `vault_review`; ATM-SPV approve → `ready` (laporan selesai from `ready` or legacy `approved`), reject → `vault_assignment` + all plans `draft`. Capacity = DSR `saldo_akhir` per mapped vault − order already charged to that branch on the date (all non-cancelled/rejected `vault_flow` requests, user 2026-10-08); warning only, never blocks. Maker ≠ checker inside ACM and across layers (ATM-SPV reviewer ≠ plan maker/approver). Notifications per spec FR6.3. **Two documented deviations**: (1) vault plans use their own state machine on `vendor_request_vault_plans`, not `approval_requests` (same pattern as Vendor Request itself; audit in tx); (2) Area ACM admin (areas, branches, members) = **GR#3 deviation like Role Management**: apply immediately, `audit_logs` in the same tx, `ADMIN` re-checked at route + service. `dsr_location_vault_maps` follows normal master-data maker-checker. Pindah buku antar escrow is out of scope (later phase).
*   **Kirim Vendor Request ke vendor (2026-10-09, `.claude/sdlc/cit-send-vendor/`, migration 029)**: ATM-SPV vault approve → `sent_to_vendor` directly (`ready` = legacy 2.2a); every replenish + vault branch of the request is a party and accepts/rejects (reason 10–500) in VendorPortal Orders (`/api/v1/vendor/replenish-orders`, `VENDOR-USER`; scope = `users.vendor_id` = JWT claim + `users.vendor_branch_id` read from DB per call, outside scope → 404). All accepted → `vendor_accepted` (laporan selesai only from there). Vault rejects → `vault_assignment`, only affected area plans back to `draft`; replenish rejects → `vendor_rejected` → ATM-SPV `vendor-return` (→ `rejected`, revise/edit/re-approve, every party re-accepts) or cancel. Resend only to changed/rejected parties, missing ones `withdrawn`. Notifications per vendor branch (users + PICs of that branch or vendor-wide). **Documented deviation**: vendor decisions have their own state machine on `vendor_request_vendor_parties`, not `approval_requests` (audit in tx). No deadline; FSD cash pickup is a later phase.
*   **Pemenuhan vault ACM v3 (2026-10-13, `.claude/sdlc/cit-vault-select/`, migration 030)** — supersedes the per-ATM part of 2.2a above: **one plan per request**, owned by the Area ACM that holds the request's `region_code` (ADMIN maps regions in Area ACM, one area per region; no area or no region code → request waits + ADMIN warning; mapping creates the waiting plans). ACM-USER splits the order per denom over one or more vaults (branch → vault, `CASH`/`ATM_CASH` only), each amount a multiple of its denom; submit needs Σ per denom ≥ order, any excess = buffer with one reason 10–500 per plan. Tier per vault vs the request's vendor + region; tier 3 only urgent + reason. Capacity = DSR saldo − other live plans' allocations on the date, warning only. Submit issues **tiket pemenuhan vault** per (request, vault) under an advisory lock; same vault keeps its number, dropped → inactive, returning → old number; reject/cancel never touch tickets. Vendor parties: replenish branch sees its ATMs + every vault of the request; vault branch sees its vaults + the replenish branches. Same two deviations as 2.2a (plan state machine; Area ACM admin immediate + audit in tx). Detail: [docs/decisions.md](./docs/decisions.md).
*   **Realisasi replenish vs order — 2.2c (2026-10-14, `.claude/sdlc/replenishment-realisasi/`, migration 031)**: laporan selesai is now made by the **vendor** (replenish party only, VendorPortal Orders `POST /api/v1/vendor/replenish-orders/{id}/realization`: per ATM success/failed + date + amount per denom, all ATMs at once → `completion_pending`); ATM-SPV/BRANCH-ATM-SPV approve/reject unchanged (reject → `vendor_accepted`). `/vendor-requests/{id}/complete` → 409 `completion_by_vendor` when `vendor_sent`; **legacy requests (`vendor_sent=false`) stay reported by ATM-USER**. Classification runs in **Python EOD** (`backend_python/replenish_classify/`: after `itm_replenish` success + cron 09:15 WIB + manual run), only non-final rows: ITM fill ±2 workdays, nearest wins (tie: date, then `replenish_time`), `on_schedule|early|late|not_done`, final after the window, unmatched ITM → `no_order`, cancelled/inactive → `void`, rejected/vendor_rejected → `void` once the window closed (pending before); a vendor report after final updates only the vendor columns; ITM wins over the vendor report (difference = flag); no backfill before `RETRY_REPLENISH_CLASSIFY_START_DATE`. No vendor deadline; late = flag + notification. **K3: Python writes notifications directly** into `notifications` + `notification_emails` (same columns as Go `notification.Send`; Go worker sends the email) — first Python writer, keep both sides in sync. Job actions → `retry_audit_logs`. Screens/exports ≤ 31 days, replica, export audited. **Holidays = GR#3 deviation like Role Management** (immediate, audit in tx, `ADMIN` at route + service). Detail: [docs/decisions.md](./docs/decisions.md).
*   **Kelolaan ATM — sumber paket (2026-10-07, `.claude/sdlc/atm-package-source/`, migration 023)**: a kelolaan picks the package from **paket khusus cabang** (`vendor_packages_branch`) or **paket vendor-wide** (label from `vendor_package_prices`); the managing cabang is chosen in both modes ("Semua cabang" removed). Vendor-wide submits are validated (active FLM vendor, its active cabang, a tariff matching the ATM's `price_machine_group`/`price_class`) at submit **and** apply (apply failure → 409 `ErrATMAssignmentSourceInvalid`). Readers resolve the label as `COALESCE(p.package_code, avp.package)` and cabang as `COALESCE(p.vendor_branch_id, avp.vendor_branch_id)`. New read-only endpoint `GET /api/v1/admin/atms/{atmID}/assignment-package-options?vendor_id=`. CSV `atm-assignments` gained column `package_source` (old files without it stay valid). Still maker-checker, no GR#3 deviation.
*   **Client IP (QC F13, 2026-10-12, `.claude/sdlc/client-ip-trust/`)**: the client IP (login rate limit, `audit_logs.ip`) comes only from `r.RemoteAddr`, set by `pkg/middleware.TrustedRealIP(cfg.TrustedProxies)` in `backend/cmd/api/main.go`: `X-Forwarded-For` is read right-to-left only when the peer is in `TRUSTED_PROXIES`; `X-Real-IP`/`True-Client-IP` are ignored. Never read IP headers in handlers. chi `RealIP` is removed from both backends. Prod value + Nginx/LB notes: [docs/deployment.md](./docs/deployment.md).
*   **External user API untuk IDM (2026-11-10, `.kiro/specs/ext-user-api/`, migration `039`; keputusan D1–D24 PO)**: modul Go terpisah `backend-extapi/` (port 8082, D22) — hanya `/api/ext/v1/*`, `/health`, `/ready`; secret `EXT_JWT_SECRET` (bukan `JWT_SECRET`; start gagal bila `JWT_SECRET` diset); CLI `extclient` membuat dan merotasi kredensial. `backend` dan `backend-exq` tidak memasang route `/api/ext` dan tidak mengimpor modul ini. Aturan validasi user dipindah ke `pkg/userrules` dan dipakai kedua sisi. **Documented deviation from Golden Rule #3 (D18, sama seperti Role Management)**: perubahan user dari IDM langsung berlaku; `audit_logs` ditulis dalam **tx yang sama** (audit gagal = rollback); pelaku audit = akun layanan client (D6); role istimewa (`ADMIN`, `APPACCESS`, `ADMIN_PARAM`, `EXT-CLIENT`) tidak bisa diberikan atau disentuh (D5); tiap client punya allowlist role sendiri (`assignable_roles`). CI modul ini ditunda ke Jenkins (D23, perkiraan Desember 2026); gate kualitas dijalankan lokal. Urutan rilis pertama: migrasi `039` → `backend` baru → start `backend-extapi` → `extclient create` (lihat [docs/deployment.md](./docs/deployment.md)).
*   Full rationale, affected files, and per-migration history: [docs/decisions.md](./docs/decisions.md).

* * *
## 13\. UI/UX & Brand
> Full palette + rules live in [rules/frontend-ui.md](./rules/frontend-ui.md), auto-loaded for `frontend/**`. Internal app = "Merah Sirih" (red ≤10% accent); vendor portal = "Merah Menyala" (brand-forward). Everywhere, including exports: money in `tabular-nums`, currency (IDR) explicit, right-aligned; never encode status by colour alone. For any UI coding, always invoke the `ui-ux-pro-max` skill first; the brand rules above win over its suggestions.

* * *
## 14\. Backend Split: Transactional vs Batch (EOD)
**One codebase, two entrypoints.** Domain logic stays shared in `internal/*`. Two ways to run it:
*   `cmd/api` — transactional server. Always on, serves the frontends. Active during office hours, idle at night.
*   `cmd/batch` — End-of-Day runner. Now the Python pipeline (see decision below): file-driven, its scheduler scans/retries 05:00–09:00 WIB, idle outside that window.

> **Decision 2026-09-25: EOD stays in Python**, not a Go `cmd/batch`. The live pipeline is `backend_python/` with the monitoring page `features/eod-monitoring`. Read `cmd/batch` below as "the Python EOD pipeline"; the handoff rules (DB = source of truth, run table, read only `success` runs, idempotent per `processing_date`, alerts) still apply unchanged.

### `backend_python/` layout (verified 2026-09-29)

```plain
backend_python/
  dmaa/dmaa_etl.py                  # FTP_DATA/DMAA/Order_All_*.xlsx -> dmaa_files, dmaa_atm_forecast (bak/ = old versions, unused)
  itm/cashpos/itm_cashpos_etl.py    # FTP_DATA/ITM CSV cash-position snapshot -> itm_cashpos_files, itm_cashpos (+ test)
  itm/replenish/itm_replenish_etl.py# FTP_DATA/ITM CSV -> itm_replenish_files, itm_replenish
  dsr/dsr_etl.py                    # vendor DSR workbook (sheets 'Daily' + 'Rencana Isi') -> dsr_uploads, dsr_daily_rows, dsr_rencana_isi_rows (+ test)
  lib/                              # shared: database.py (pool), schemas, services/ (scheduler_service, detector, retry_executor, audit_service), utils/ (checksum, timezone WIB)
  eod_retry_scheduler/              # FastAPI, port 8091, env prefix RETRY_  — runs/retries dmaa, itm_cashpos, itm_replenish
  service_dsr_etl/                  # FastAPI, port 8090, env prefix DSR_ETL_ — DSR only (vendor-upload dry-run/commit)
```

*   **ETL scripts** are standalone CLIs: read input from `FTP_DATA/<DMAA|DSR|ITM>/` (repo root), idempotent per SHA-256 file checksum, move processed files to `backup/`. Money parsed as `Decimal`, never float.
*   **DSR filename contract** (written by Go `backend/internal/service/dsr_upload.go`): `<vendor_code>__<uploaded_by_user_id>__<original_filename>` (2-part form without user id also accepted). DSR amounts are **full IDR** despite the "(x 1.000)" header label.
*   **The two FastAPI services** share the same app shape (`main.py` lifespan creates a DB pool + starts `SchedulerService`) and the same routes: `GET /health`, `/status`, `/status/{file_id}/history`, `/summary`, `/late`, `/audit`; `POST /process/{file_type}`, `/retry/{file_id}`. `service_dsr_etl` adds `POST /process/dsr/dry-run` + `/process/dsr/commit`. Auth via `*_AUTH_MODE` (`api_key` | `jwt`) + `*_AUTH_SECRET`.
*   **Why DSR is split out**: DSR has a vendor-upload dry-run/commit flow; DMAA/ITM are batch-shaped. Don't merge them back.
*   **Frontend routing (S6)**: `features/eod-monitoring` calls `/api/eod/*`, which is NOT a Go route. Vite dev proxy (`vite.config.ts`) and `frontend/CompanyPortal-Vite/nginx.conf` map `/api/eod/<path>` → `eod_retry_scheduler` `:8091/<path>` (prefix stripped). For the UI, run it with `RETRY_AUTH_MODE=jwt` and `RETRY_AUTH_SECRET` = Go `JWT_SECRET` (only ADMIN/APPACCESS access tokens pass). DSR (`service_dsr_etl` :8090) is not exposed to the browser.
*   **Scheduler**: scans every `*_SCAN_INTERVAL_MINUTES` (15) between `SCAN_CRON_START_HOUR`–`END_HOUR` (05–09 WIB), auto-retries up to `MAX_AUTO_RETRIES` (3) every `RETRY_INTERVAL_MINUTES` (30). SLA (WIB): DMAA 06:00, ITM cashpos/replenish 07:00, DSR 09:00 — past SLA → `late_detections`.
*   **Own tracking tables**: `import_jobs` (replaced `retry_file_tracking`), `retry_audit_logs`, `late_detections`, `scan_runs` (these play the "run table" role above). **Deploy prerequisite**: the host running the Python ETL/scheduler must use `TZ=Asia/Jakarta` (DMAA `file_date` derives from file mtime in host TZ).
*   Config: each service has its own `.env.example` (`RETRY_*` / `DSR_ETL_*`, incl. `*_DATABASE_URL`, `*_ETL_*_SCRIPT` paths, `*_FTP_DATA_ROOT`). Never commit `backend_python/.env`.

Both run on the **same VM**. Their windows **partly overlap**: the Python scheduler scans/retries 05:00–09:00 WIB while office hours start 07:00, so 07:00–09:00 is shared with live transactional traffic. The ETLs are light (file-sized, one file at a time) and most files land before their SLA (DMAA 06:00, ITM 07:00), so the overlap is mostly DSR ingest (SLA 09:00) and retries. Rule: keep heavy/bulk batch work (backfills, reprocessing many dates) out of 07:00–20:00; if overlap ever causes contention, move EOD services to their own VM/container limits rather than adding a "borrowing" mechanism.

> This EOD `Final Realisasi` formula is separate from the daily `Order ATM` formula (Sec 3a) — don't conflate the two, they answer different questions (backdated realisasi summary vs. same-day/H-2 order calc).

**What the batch/EOD does** (backdated summary work, mirrors corebanking EOD):
*   Ingest & compute from DSR (saldo akhir 00:00 per vault), Opti Cash forecast (Order H-1 & H), horizon H-2 (refund validation).
*   Compute Final Realisasi = rekomendasi DMAA − (saldo DSR + refund horizon H-2), per vendor.
*   Produce the daily summaries the transactional module reads the next working day.

**Handoff rules (NON-NEGOTIABLE):**
*   EOD output is written to **DB = source of truth** (durable, queryable, auditable). Redis only as a cache layer on top, never the store of record for EOD results.
*   Every EOD run is tracked in a run table (an `eod_runs` table): `processing_date`, status (running/success/failed), started\_at, finished\_at, records\_processed, error.
*   Transactional module reads a `processing_date` only after its run is marked **success**. Never read partial/in-progress data.
*   On completion, emit a domain event (`EODCompleted` / `SummaryReady`) — fits the in-process event-driven model.
*   Batch ingests are idempotent per file/`processing_date` (re-run safe).

**EOD Monitoring (admin / app-support only):**
*   Dedicated dashboard page: per-run status, `processing_date`, duration, records processed, last success, failures with error detail.
*   **Email alert** to admin/app-support on: EOD failure, AND EOD not completed before office-hours start (the critical case — stops operators working on stale data). Sent via company SMTP.
*   Scope this page + alerts to admin/app-support roles only.

* * *
## 15\. Where docs live
*   Feature specs (standard since 2026-11-09) + steering docs: `.kiro/` (`.kiro/specs/<feature>/`, `.kiro/steering/`) — Sec 4a.
*   ScDD scopes (since 2026-11-12): `.claude/dev-plan/plan-perscope/dev-phase-perscope/<n>-<scope>/`; standard `.kiro/steering/scope-driven-standard.md` — Sec 4a.
*   UI Revamp (since 2026-11-20): `.claude/ui-revamps/<screen>/`; skill `cms2-ui-revamp` — Sec 4a.
*   Small Work (since 2026-11-20): `.claude/small-works.md` (log + template) — Sec 4a.
*   Legacy feature artifacts: `.claude/sdlc/<feature>/` — only for features already started there (Sec 4a rule 7).
*   Detail moved out of this file (read on demand): `.claude/docs/` — `requirements.md` (URS), `data-map.md` (table/column notes), `decisions.md` (decision log), `deployment.md` (GCP). Keep this file to always-on rules; put long history there.
*   Path-scoped rules (auto-loaded by path): `.claude/rules/` — `frontend-ui.md` for `frontend/**`.
*   Project skills (loaded on `/name` or when the task matches): `.claude/skills/` — `cms2-master-data` (maker-checker checklist for master-data entities), `cms2-sdlc` (start/advance a feature through the Sec 4a stages, skill per stage), `cms2-bugfix` (diagnose → failing test → fix → log in `bugfixes.md`), `cms2-ui-revamp` (audit → design artifact → ui-spec → tasks for a screen redesign).
*   Tech-debt backlog (architecture review 2026-10-12, read on demand): `.claude/FE_debt.md` (FE-xx) and `.claude/BE_debt.md` (BE-xx). Update an item's Status (`open` → `in-progress` → `done <sha>`) when you work on it.
