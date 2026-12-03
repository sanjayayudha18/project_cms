-- rollback_050_final_replenish_order.sql
-- Undo backend/migrations/050_final_replenish_order.sql (spec .kiro/specs/final-replenish-order/, task 1.1).
-- DEV ONLY. Run by hand, with the user's OK:
--   psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -X -f backend/scripts/dev/rollback_050_final_replenish_order.sql
-- Stop the new backend first: after this script the pre-050 code matches the schema.
-- LOST: every final order, its lines and every adjustment. audit_logs keep the history.

BEGIN;

-- 1. catalog row + every grant on it (also grants added later through Manajemen Peran)
DELETE FROM public.role_permissions rp
USING public.menu_features mf
WHERE rp.menu_feature_id = mf.id
  AND mf.key = 'final-order';
DELETE FROM public.menu_features WHERE key = 'final-order';

-- 2. tables, children first (drops indexes, constraints, FKs)
DROP TABLE IF EXISTS public.final_order_adjustments;
DROP TABLE IF EXISTS public.final_order_area_lines;
DROP TABLE IF EXISTS public.final_order_atm_lines;
DROP TABLE IF EXISTS public.final_orders;

-- migration bookkeeping: let `migrate up` apply 050 again
DELETE FROM public.schema_migrations WHERE version = '050_final_replenish_order.sql';

COMMIT;
