-- rollback_049_vendor_user_vaults.sql
-- Undo backend/migrations/049_vendor_user_vaults.sql (spec .kiro/specs/vendor-user-registration/, task 1.1, Req 10.5).
-- DEV ONLY. Run by hand, with the user's OK:
--   psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -X -f backend/scripts/dev/rollback_049_vendor_user_vaults.sql
-- Stop the new backend and the Python DSR commit first: after this script the pre-049 code matches the schema.
-- LOST: every vault assignment (user_vendor_vaults) and every dsr_uploads.vendor_vault_id value. audit_logs keep the history.
-- NOT reversed: vendor users created through the new screen stay in `users` (they become normal vendor users).

BEGIN;

-- 1. catalog row (Locked key; delete any grant someone added by hand first)
DELETE FROM public.role_permissions rp
USING public.menu_features mf
WHERE rp.menu_feature_id = mf.id
  AND mf.key = 'settings.vendor-users';
DELETE FROM public.menu_features WHERE key = 'settings.vendor-users';

-- 2. scope functions
DROP FUNCTION IF EXISTS public.user_vault_scope_is_vendor_wide(bigint);
DROP FUNCTION IF EXISTS public.user_vault_scope(bigint);

-- 3. dsr_uploads column (drops its FK)
ALTER TABLE public.dsr_uploads DROP COLUMN IF EXISTS vendor_vault_id;

-- 4. table (drops trigger, index, FKs), then the trigger function
DROP TABLE IF EXISTS public.user_vendor_vaults;
DROP FUNCTION IF EXISTS public.user_vendor_vaults_branch_chk();

-- 5. users constraint (only user_vendor_vaults_user_branch_fk depended on it)
ALTER TABLE public.users DROP CONSTRAINT IF EXISTS users_id_vendor_branch_uq;

-- migration bookkeeping: let `migrate up` apply 049 again
DELETE FROM public.schema_migrations WHERE version = '049_vendor_user_vaults.sql';

COMMIT;
