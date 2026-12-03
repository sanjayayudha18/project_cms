-- Order replenish final (spec .kiro/specs/final-replenish-order/, migration 050, task 1.3).
-- Writes + read-after-write on the primary; list endpoints on the replica (Req 6.3). Money = bigint IDR.
-- Reused elsewhere: ListVaultSaldo (vault_allocations.sql), ListActiveUserRecipientsByRoles (notifications.sql).

-- Header ----------------------------------------------------------------------------------------------------------------

-- name: GetFinalOrderByDate :one
-- Req 6.1: header for H with the DMAA file names used.
SELECT fo.id, fo.process_date, fo.target_date, fo.status, fo.currency_code,
       fo.dmaa_file_id, df.name AS dmaa_file_name,
       fo.plan_dmaa_file_id, pf.name AS plan_dmaa_file_name,
       fo.warnings, fo.calc_trigger, fo.calculated_by, fo.calculated_at,
       fo.finalized_by, fo.finalized_at, fo.created_at, fo.updated_at
FROM final_orders fo
LEFT JOIN dmaa_files df ON df.id = fo.dmaa_file_id
LEFT JOIN dmaa_files pf ON pf.id = fo.plan_dmaa_file_id
WHERE fo.process_date = sqlc.arg('process_date')::date;

-- name: LockFinalOrder :one
-- Row lock for H inside the write tx; no rows = not created yet (Calculate then upserts).
SELECT id, process_date, target_date, status
FROM final_orders
WHERE process_date = sqlc.arg('process_date')::date
FOR UPDATE;

-- name: UpsertFinalOrderHeader :one
-- Calculate step 7: create or refresh the header. The WHERE keeps a finalized order untouched
-- (no row returned = finalized; the service rejects before this anyway).
INSERT INTO final_orders (process_date, target_date, status, dmaa_file_id, plan_dmaa_file_id, warnings,
                          calc_trigger, calculated_by, calculated_at)
VALUES (sqlc.arg('process_date')::date, sqlc.arg('target_date')::date, 'calculated',
        sqlc.narg('dmaa_file_id')::bigint, sqlc.narg('plan_dmaa_file_id')::bigint, sqlc.arg('warnings')::text[],
        sqlc.arg('calc_trigger')::text, sqlc.narg('calculated_by')::bigint, now())
ON CONFLICT (process_date) DO UPDATE
SET target_date       = EXCLUDED.target_date,
    dmaa_file_id      = EXCLUDED.dmaa_file_id,
    plan_dmaa_file_id = EXCLUDED.plan_dmaa_file_id,
    warnings          = EXCLUDED.warnings,
    calc_trigger      = EXCLUDED.calc_trigger,
    calculated_by     = EXCLUDED.calculated_by,
    calculated_at     = EXCLUDED.calculated_at,
    updated_at        = now()
WHERE final_orders.status = 'calculated'
RETURNING *;

-- name: SetFinalOrderWarnings :exec
-- Adjustment flow: refresh warnings (e.g. adjustment_orphan) without a full recalculation.
UPDATE final_orders
SET warnings = sqlc.arg('warnings')::text[], updated_at = now()
WHERE id = sqlc.arg('id') AND status = 'calculated';

-- name: SetFinalOrderFinalized :one
-- Req 5.1: calculated -> finalized; no row = already finalized (409).
UPDATE final_orders
SET status = 'finalized', finalized_by = sqlc.arg('finalized_by')::bigint, finalized_at = now(), updated_at = now()
WHERE id = sqlc.arg('id') AND status = 'calculated'
RETURNING *;

-- DMAA input ------------------------------------------------------------------------------------------------------------

-- name: LatestValidDmaaFile :one
-- Req 2.1 / 2.2: newest valid DMAA file for a file_date. Valid = ETL finished (status 'success'), the same
-- rule as the EOD scheduler (lib/services/scheduler_service.py). is_valid is NOT required: dmaa_etl.py sets it
-- false when it skipped unknown terminal IDs but still loaded every known one. No row = dmaa_missing / plan_missing.
SELECT id, name, file_date, is_valid
FROM dmaa_files
WHERE file_date = sqlc.arg('file_date')::date AND status = 'success'
ORDER BY processed_at DESC NULLS LAST, id DESC
LIMIT 1;

-- name: ListDmaaRowsForFile :many
-- Req 2.1 / 2.2: rows of one file for one periode_pred (PK = file, terminal, periode, denom: one row per pair).
SELECT terminal_id, denom, amount_replenish, amount_refund
FROM dmaa_atm_forecast
WHERE dmaa_file_id = sqlc.arg('dmaa_file_id') AND periode_pred = sqlc.arg('periode_pred')::date
ORDER BY terminal_id, denom;

-- Area + vault ----------------------------------------------------------------------------------------------------------

-- name: ListActiveAssignmentsForTerminals :many
-- Req 2.3: managing vendor branch of each ATM's active kelolaan on T (same resolution + tie-breaker as
-- ListForecastForDate). Terminals without one are absent = atm_unassigned.
SELECT DISTINCT ON (a.terminal_id)
       a.terminal_id, COALESCE(vp.vendor_branch_id, avp.vendor_branch_id)::bigint AS vendor_branch_id
FROM atms a
JOIN atm_vendor_packages avp ON avp.atm_id = a.id AND avp.is_active
LEFT JOIN vendor_packages_branch vp ON vp.id = avp.vendor_package_id
WHERE a.terminal_id = ANY(sqlc.arg('terminal_ids')::text[])
  AND avp.effective_start_date <= sqlc.arg('on_date')::date
  AND (avp.effective_end_date IS NULL OR avp.effective_end_date >= sqlc.arg('on_date')::date)
  AND COALESCE(vp.vendor_branch_id, avp.vendor_branch_id) IS NOT NULL
ORDER BY a.terminal_id, avp.effective_start_date DESC, avp.id DESC;

-- name: ListAtmVaultsForBranches :many
-- Req 2.4: active ATM / ATM_CASH vaults of the areas; their ids feed ListVaultSaldo(report_date = H).
SELECT vv.id AS vendor_vault_id, vv.vendor_branch_id
FROM vendor_vaults vv
WHERE vv.vendor_branch_id = ANY(sqlc.arg('vendor_branch_ids')::bigint[])
  AND vv.is_active AND vv.deleted_at IS NULL AND vv.category IN ('ATM', 'ATM_CASH')
ORDER BY vv.vendor_branch_id, vv.id;

-- name: ListActiveHolidayDates :many
-- Workday window for NextWorkday / PrevWorkday (service/workday.go).
SELECT holiday_date
FROM holidays
WHERE is_active AND holiday_date BETWEEN sqlc.arg('date_from')::date AND sqlc.arg('date_to')::date
ORDER BY holiday_date;

-- Lines (derived) -------------------------------------------------------------------------------------------------------

-- name: DeleteFinalOrderLines :exec
-- Recalculation: drop both derived line sets of a calculated order in one statement.
WITH deleted_atm AS (
    DELETE FROM final_order_atm_lines WHERE final_order_atm_lines.final_order_id = sqlc.arg('final_order_id')
)
DELETE FROM final_order_area_lines WHERE final_order_area_lines.final_order_id = sqlc.arg('final_order_id');

-- name: InsertFinalOrderAtmLines :execrows
-- Bulk ATM lines in one statement via parallel arrays (same length; vendor_branch_ids element 0 -> NULL =
-- atm_unassigned, ids start at 1). Not :copyfrom: that adds CopyFrom to db.DBTX and breaks every DBTX test fake.
INSERT INTO final_order_atm_lines (final_order_id, terminal_id, vendor_branch_id, denom,
                                   forecast_amount, plan_amount, refund_amount)
-- Select-list unnests zip element-wise (PG >= 10); sqlc v1.31.1 rejects multi-arg unnest in FROM.
SELECT sqlc.arg('final_order_id')::bigint,
       unnest(sqlc.arg('terminal_ids')::text[]),
       NULLIF(unnest(sqlc.arg('vendor_branch_ids')::bigint[]), 0),
       unnest(sqlc.arg('denoms')::int[]),
       unnest(sqlc.arg('forecast_amounts')::bigint[]),
       unnest(sqlc.arg('plan_amounts')::bigint[]),
       unnest(sqlc.arg('refund_amounts')::bigint[]);

-- name: InsertFinalOrderAreaLine :one
INSERT INTO final_order_area_lines (final_order_id, vendor_branch_id, denom, final_total, plan_total,
                                    refund_total, saldo_dsr, dsr_missing, raw_need, area_need, status)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: GetFinalOrderAtmLine :one
-- Adjustment target check: no row = 404 (Req 4).
SELECT * FROM final_order_atm_lines
WHERE final_order_id = sqlc.arg('final_order_id') AND terminal_id = sqlc.arg('terminal_id') AND denom = sqlc.arg('denom');

-- name: SumFinalOrderAreaInputs :one
-- Adjustment flow: Σ ATM_Final_Amount (active adjustment, else forecast), Σ plan, Σ refund of one area x denom
-- from the stored lines, to recompute that area line with ComputeAreaNeed.
SELECT COALESCE(SUM(COALESCE(adj.amount, l.forecast_amount)), 0)::bigint AS final_total,
       COALESCE(SUM(l.plan_amount), 0)::bigint                           AS plan_total,
       COALESCE(SUM(l.refund_amount), 0)::bigint                         AS refund_total
FROM final_order_atm_lines l
LEFT JOIN final_order_adjustments adj ON adj.final_order_id = l.final_order_id AND adj.terminal_id = l.terminal_id
     AND adj.denom = l.denom AND adj.is_active
WHERE l.final_order_id = sqlc.arg('final_order_id') AND l.vendor_branch_id = sqlc.arg('vendor_branch_id')
  AND l.denom = sqlc.arg('denom');

-- name: UpdateFinalOrderAreaLine :one
-- Adjustment flow: rewrite the totals of one area line (saldo_dsr / dsr_missing stay as calculated).
UPDATE final_order_area_lines
SET final_total = sqlc.arg('final_total'), plan_total = sqlc.arg('plan_total'), refund_total = sqlc.arg('refund_total'),
    raw_need = sqlc.arg('raw_need'), area_need = sqlc.arg('area_need'), status = sqlc.arg('status')
WHERE final_order_id = sqlc.arg('final_order_id') AND vendor_branch_id = sqlc.arg('vendor_branch_id')
  AND denom = sqlc.arg('denom')
RETURNING *;

-- name: ListFinalOrderAreaLines :many
-- Req 6.1: summary Area x denom (replica). Surplus = -raw_need when saldo_cukup (derived in the service).
SELECT al.id, al.vendor_branch_id, vb.branch_code, vb.branch_name, v.name AS vendor_name,
       al.denom, al.final_total, al.plan_total, al.refund_total, al.saldo_dsr, al.dsr_missing,
       al.raw_need, al.area_need, al.status
FROM final_order_area_lines al
JOIN vendor_branches vb ON vb.id = al.vendor_branch_id
JOIN vendors v ON v.id = vb.vendor_id
WHERE al.final_order_id = sqlc.arg('final_order_id')
ORDER BY v.name, vb.branch_code, al.denom DESC;

-- name: ListFinalOrderAtmLines :many
-- Req 6.2: ATM x denom lines with the active adjustment (replica). Filters: narg = no filter, q = '' = no filter.
SELECT l.id, l.terminal_id, l.vendor_branch_id, vb.branch_code, vb.branch_name, l.denom,
       l.forecast_amount, l.plan_amount, l.refund_amount,
       COALESCE(adj.amount, l.forecast_amount)::bigint AS final_amount,
       adj.id AS adjustment_id, adj.amount AS adjustment_amount, adj.reason AS adjustment_reason,
       adj.created_by AS adjustment_by, adj.created_at AS adjustment_at
FROM final_order_atm_lines l
LEFT JOIN vendor_branches vb ON vb.id = l.vendor_branch_id
LEFT JOIN final_order_adjustments adj ON adj.final_order_id = l.final_order_id AND adj.terminal_id = l.terminal_id
     AND adj.denom = l.denom AND adj.is_active
WHERE l.final_order_id = sqlc.arg('final_order_id')
  AND (sqlc.narg('vendor_branch_id')::bigint IS NULL OR l.vendor_branch_id = sqlc.narg('vendor_branch_id')::bigint)
  AND (sqlc.narg('denom')::int IS NULL OR l.denom = sqlc.narg('denom')::int)
  AND (sqlc.arg('q')::text = '' OR l.terminal_id ILIKE '%' || sqlc.arg('q')::text || '%')
ORDER BY l.terminal_id, l.denom DESC
LIMIT sqlc.arg('page_size')::int OFFSET (sqlc.arg('page')::int - 1) * sqlc.arg('page_size')::int;

-- name: CountFinalOrderAtmLines :one
-- Mirrors ListFinalOrderAtmLines' WHERE for pagination.
SELECT COUNT(*)
FROM final_order_atm_lines l
WHERE l.final_order_id = sqlc.arg('final_order_id')
  AND (sqlc.narg('vendor_branch_id')::bigint IS NULL OR l.vendor_branch_id = sqlc.narg('vendor_branch_id')::bigint)
  AND (sqlc.narg('denom')::int IS NULL OR l.denom = sqlc.narg('denom')::int)
  AND (sqlc.arg('q')::text = '' OR l.terminal_id ILIKE '%' || sqlc.arg('q')::text || '%');

-- Adjustments -----------------------------------------------------------------------------------------------------------

-- name: GetActiveAdjustment :one
SELECT * FROM final_order_adjustments
WHERE final_order_id = sqlc.arg('final_order_id') AND terminal_id = sqlc.arg('terminal_id')
  AND denom = sqlc.arg('denom') AND is_active;

-- name: GetAdjustmentByID :one
-- Cancel endpoint target ({id} must belong to the order of {date}).
SELECT * FROM final_order_adjustments
WHERE id = sqlc.arg('id') AND final_order_id = sqlc.arg('final_order_id');

-- name: DeactivateAdjustment :one
-- Req 4.2 / 4.3: soft-deactivate (never deleted); no row = already inactive.
UPDATE final_order_adjustments
SET is_active = false, deactivated_by = sqlc.arg('deactivated_by')::bigint, deactivated_at = now()
WHERE id = sqlc.arg('id') AND is_active
RETURNING *;

-- name: InsertAdjustment :one
-- Req 4.1: final_order_adjustments_active_uq keeps one active row per (order, ATM, denom).
INSERT INTO final_order_adjustments (final_order_id, terminal_id, denom, amount, reason, created_by)
VALUES (sqlc.arg('final_order_id'), sqlc.arg('terminal_id'), sqlc.arg('denom'), sqlc.arg('amount'),
        sqlc.arg('reason'), sqlc.arg('created_by'))
RETURNING *;

-- name: ListActiveAdjustmentsForOrder :many
-- Calculate step 6: active adjustments override forecast; ones without an ATM line = adjustment_orphan.
SELECT * FROM final_order_adjustments
WHERE final_order_id = sqlc.arg('final_order_id') AND is_active
ORDER BY terminal_id, denom;

-- name: ActorHasActiveAdjustment :one
-- Req 5.2 maker != checker: the finalizer must not own an active adjustment of this order.
SELECT EXISTS (
    SELECT 1 FROM final_order_adjustments
    WHERE final_order_id = sqlc.arg('final_order_id') AND created_by = sqlc.arg('user_id') AND is_active
);
