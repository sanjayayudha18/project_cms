-- 050_final_replenish_order.sql
-- Order replenish final (penyesuaian DSR, FSD v1.0 §3 langkah 8) (.kiro/specs/final-replenish-order/, requirements +
-- design + tasks accepted 2026-11-27; task 1.1). Req 2.6, 3.4, 4.1, 4.2, 4.3, 5.1, 6.4. Tabel = design Data Models.
--
--   1. Guard: role + user ADMIN (granted_by) ada.
--   2. final_orders: satu header per tanggal proses H, state machine sendiri calculated -> finalized (deviasi
--      terdokumentasi, sama seperti Vendor Request / vault plan).
--   3. final_order_atm_lines + final_order_area_lines: data turunan, dihapus + ditulis ulang selama `calculated`.
--   4. final_order_adjustments: penyesuaian nominal per (order, ATM, denom), tidak pernah dihapus; satu aktif.
--   5. menu_features `final-order` (menu tingkat atas, portal main, assignable_roles 4 role) + role_permissions.
--   6. Post-check.
--   Uang = bigint rupiah utuh (DMAA dan DSR tidak punya sen), mata uang eksplisit di final_orders.currency_code.
--
-- SAFETY (Sec 4 #7: migrasi + uang):
--   * Satu tx. Hanya tabel baru + 1 baris katalog + 4 grant; tidak ada data lama yang diubah, tidak ada rewrite.
--   * Binary lama tidak membaca objek baru, jadi tetap jalan sesudah 050.
--
-- ROLLBACK (forward-only shop; dev script = backend/scripts/dev/rollback_050_final_replenish_order.sql):
--   BEGIN;
--   DELETE FROM public.role_permissions rp USING public.menu_features mf
--     WHERE rp.menu_feature_id = mf.id AND mf.key = 'final-order';
--   DELETE FROM public.menu_features WHERE key = 'final-order';
--   DROP TABLE IF EXISTS public.final_order_adjustments, public.final_order_area_lines,
--     public.final_order_atm_lines, public.final_orders;
--   COMMIT;
BEGIN;

-- 1. Guard ------------------------------------------------------------------------------------------------------------
DO $$
DECLARE
  missing text;
BEGIN
  SELECT string_agg(r, ', ' ORDER BY r) INTO missing
  FROM unnest(ARRAY['ATM-USER', 'ATM-SPV', 'BRANCH-ATM-SPV', 'ADMIN']) AS r
  WHERE NOT EXISTS (SELECT 1 FROM public.roles ro WHERE ro.role = r);
  IF missing IS NOT NULL THEN
    RAISE EXCEPTION '050: role tidak ada: %', missing;
  END IF;

  IF NOT EXISTS (SELECT 1 FROM public.users u JOIN public.roles ar ON ar.id = u.role_id WHERE ar.role = 'ADMIN') THEN
    RAISE EXCEPTION '050: tidak ada user ADMIN untuk role_permissions.granted_by';
  END IF;
END
$$;

-- 2. final_orders -----------------------------------------------------------------------------------------------------
CREATE TABLE public.final_orders (
    id                bigserial PRIMARY KEY,
    process_date      date NOT NULL CONSTRAINT final_orders_process_date_uq UNIQUE,
    target_date       date NOT NULL,
    status            text NOT NULL CONSTRAINT final_orders_status_chk CHECK (status IN ('calculated', 'finalized')),
    currency_code     text NOT NULL DEFAULT 'IDR',
    dmaa_file_id      bigint REFERENCES public.dmaa_files(id),
    plan_dmaa_file_id bigint REFERENCES public.dmaa_files(id),
    warnings          text[] NOT NULL DEFAULT '{}',
    calc_trigger      text NOT NULL CONSTRAINT final_orders_calc_trigger_chk
                          CHECK (calc_trigger IN ('schedule', 'dsr_commit', 'manual')),
    calculated_by     bigint REFERENCES public.users(id),
    calculated_at     timestamptz NOT NULL,
    finalized_by      bigint REFERENCES public.users(id),
    finalized_at      timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT final_orders_target_after_process_chk CHECK (target_date > process_date),
    CONSTRAINT final_orders_finalized_chk
        CHECK ((status = 'finalized') = (finalized_at IS NOT NULL AND finalized_by IS NOT NULL))
);

COMMENT ON TABLE public.final_orders IS 'Order replenish final per tanggal proses H (spec final-replenish-order, migration 050). Own state machine calculated -> finalized (documented deviation, not approval_requests). After finalized the order and its lines never change.';
COMMENT ON COLUMN public.final_orders.process_date IS 'H: tanggal proses (Workday) saat order dihitung dan difinalisasi.';
COMMENT ON COLUMN public.final_orders.target_date IS 'T: tanggal replenish = Workday berikutnya setelah H (periode_pred DMAA).';
COMMENT ON COLUMN public.final_orders.dmaa_file_id IS 'File DMAA H (Forecast Replenish). NULL = dmaa_missing.';
COMMENT ON COLUMN public.final_orders.plan_dmaa_file_id IS 'File DMAA H-1 (Plan Replenish). NULL = plan_missing.';
COMMENT ON COLUMN public.final_orders.warnings IS 'Kode warning hitungan terakhir: dmaa_missing, plan_missing, atm_unassigned, adjustment_orphan.';
COMMENT ON COLUMN public.final_orders.calculated_by IS 'User pemicu hitungan manual; NULL untuk schedule / dsr_commit.';

-- 3. Baris turunan ----------------------------------------------------------------------------------------------------
CREATE TABLE public.final_order_atm_lines (
    id               bigserial PRIMARY KEY,
    final_order_id   bigint NOT NULL REFERENCES public.final_orders(id),
    terminal_id      text NOT NULL,
    vendor_branch_id bigint REFERENCES public.vendor_branches(id),
    denom            integer NOT NULL CONSTRAINT final_order_atm_lines_denom_chk CHECK (denom > 0),
    forecast_amount  bigint NOT NULL CONSTRAINT final_order_atm_lines_forecast_chk CHECK (forecast_amount >= 0),
    plan_amount      bigint NOT NULL CONSTRAINT final_order_atm_lines_plan_chk CHECK (plan_amount >= 0),
    refund_amount    bigint NOT NULL CONSTRAINT final_order_atm_lines_refund_chk CHECK (refund_amount >= 0),
    CONSTRAINT final_order_atm_lines_uq UNIQUE (final_order_id, terminal_id, denom)
);

COMMENT ON TABLE public.final_order_atm_lines IS 'Input per ATM x denom dari file DMAA H (forecast) dan H-1 (plan). Derived: deleted + rewritten on recalculation while the order is calculated. Money = bigint IDR.';
COMMENT ON COLUMN public.final_order_atm_lines.vendor_branch_id IS 'Cabang kelolaan aktif pada T. NULL = atm_unassigned (tidak masuk area mana pun).';

CREATE TABLE public.final_order_area_lines (
    id               bigserial PRIMARY KEY,
    final_order_id   bigint NOT NULL REFERENCES public.final_orders(id),
    vendor_branch_id bigint NOT NULL REFERENCES public.vendor_branches(id),
    denom            integer NOT NULL CONSTRAINT final_order_area_lines_denom_chk CHECK (denom > 0),
    final_total      bigint NOT NULL,
    plan_total       bigint NOT NULL,
    refund_total     bigint NOT NULL,
    saldo_dsr        bigint NOT NULL,
    dsr_missing      boolean NOT NULL,
    raw_need         bigint NOT NULL,
    area_need        bigint NOT NULL CONSTRAINT final_order_area_lines_need_chk
                         CHECK (area_need >= 0 AND area_need % denom = 0),
    status           text NOT NULL CONSTRAINT final_order_area_lines_status_chk
                         CHECK (status IN ('perlu_isi', 'saldo_cukup')),
    CONSTRAINT final_order_area_lines_uq UNIQUE (final_order_id, vendor_branch_id, denom)
);

COMMENT ON TABLE public.final_order_area_lines IS 'Kebutuhan per area (cabang vendor) x denom: raw_need = (final_total + plan_total) - (saldo_dsr + refund_total); area_need = max(raw_need, 0) dibulatkan ke atas ke kelipatan denom. Derived, rewritten while calculated. Money = bigint IDR.';
COMMENT ON COLUMN public.final_order_area_lines.final_total IS 'Jumlah ATM_Final_Amount (forecast atau penyesuaian aktif) ATM area ini.';
COMMENT ON COLUMN public.final_order_area_lines.saldo_dsr IS 'Saldo DSR vault ATM/ATM_CASH area ini; 0 bila dsr_missing.';
COMMENT ON COLUMN public.final_order_area_lines.raw_need IS 'Kebutuhan sebelum pembulatan; boleh negatif (surplus).';

-- 4. Penyesuaian ------------------------------------------------------------------------------------------------------
CREATE TABLE public.final_order_adjustments (
    id             bigserial PRIMARY KEY,
    final_order_id bigint NOT NULL REFERENCES public.final_orders(id),
    terminal_id    text NOT NULL,
    denom          integer NOT NULL CONSTRAINT final_order_adjustments_denom_chk CHECK (denom > 0),
    amount         bigint NOT NULL CONSTRAINT final_order_adjustments_amount_chk
                       CHECK (amount >= 0 AND amount % denom = 0),
    reason         text NOT NULL CONSTRAINT final_order_adjustments_reason_chk
                       CHECK (char_length(btrim(reason)) BETWEEN 10 AND 500),
    is_active      boolean NOT NULL DEFAULT true,
    created_by     bigint NOT NULL REFERENCES public.users(id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    deactivated_by bigint REFERENCES public.users(id),
    deactivated_at timestamptz
);

CREATE UNIQUE INDEX final_order_adjustments_active_uq
    ON public.final_order_adjustments (final_order_id, terminal_id, denom) WHERE is_active;

COMMENT ON TABLE public.final_order_adjustments IS 'Penyesuaian nominal ATM-USER per (order, ATM, denom). Never deleted: replaced/cancelled rows get is_active=false. At most one active row (final_order_adjustments_active_uq). Survives recalculation; an adjustment whose ATM line disappears is ignored + adjustment_orphan.';
COMMENT ON COLUMN public.final_order_adjustments.amount IS 'Nominal pengganti forecast DMAA (IDR, kelipatan denom, >= 0).';

-- 5. Katalog izin -----------------------------------------------------------------------------------------------------
INSERT INTO public.menu_features (parent_id, key, label, kind, sort_order, portal, assignable_roles)
VALUES (NULL, 'final-order', 'Order Final', 'menu', 11, 'main', ARRAY['ATM-USER', 'ATM-SPV', 'BRANCH-ATM-SPV', 'ADMIN'])
ON CONFLICT (key) DO NOTHING;

INSERT INTO public.role_permissions (role_id, menu_feature_id, granted_by)
SELECT ro.id, mf.id,
       (SELECT u.id FROM public.users u JOIN public.roles ar ON ar.id = u.role_id
        WHERE ar.role = 'ADMIN' ORDER BY u.id LIMIT 1)
FROM public.roles ro
JOIN public.menu_features mf ON mf.key = 'final-order'
WHERE ro.role IN ('ATM-USER', 'ATM-SPV', 'BRANCH-ATM-SPV', 'ADMIN')
ON CONFLICT (role_id, menu_feature_id) DO NOTHING;

-- 6. Post-check -------------------------------------------------------------------------------------------------------
DO $$
DECLARE
  n int;
BEGIN
  SELECT count(*) INTO n
  FROM public.role_permissions rp
  JOIN public.menu_features mf ON mf.id = rp.menu_feature_id
  JOIN public.roles ro ON ro.id = rp.role_id
  WHERE mf.key = 'final-order' AND ro.role IN ('ATM-USER', 'ATM-SPV', 'BRANCH-ATM-SPV', 'ADMIN');
  IF n <> 4 THEN
    RAISE EXCEPTION '050: diharapkan 4 role_permissions final-order, ditemukan %', n;
  END IF;
END
$$;

COMMIT;
