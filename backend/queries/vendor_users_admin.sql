-- User Vendor registration (spec vendor-user-registration, task 2.1). Queries for
-- VendorUserAdminService. Scope = vendor users only: role 'VENDOR-%' and
-- auth_source = 'local'. Never selects password_hash. No DELETE on users (soft-disable only);
-- the only DELETE is on the link table user_vendor_vaults (assignment replaced, history in audit_logs).
-- NOTE: users has no phone column (design.md mentions one; requirements do not) -- not selected here.

-- name: ListVendorUsersAdmin :many
-- List with filters vendor_id, vendor_branch_id, status ('active'|'inactive'|'all'; caller resolves absent
-- to 'active'), q (substring over username/full_name/email) and pagination. `vaults` = assigned vaults as
-- jsonb [{id, vault_name, is_effective}] (is_effective from user_vault_scope); empty array = branch_all.
-- assignment_invalid = has rows but none effective (Req 2.3). Run on the replica.
SELECT u.id, u.username, u.full_name, u.email, r.role, u.vendor_id, v.name AS vendor_name,
       u.vendor_branch_id, vb.branch_name AS vendor_branch_name,
       u.is_active, u.deleted_at, u.must_change_password, u.last_login_at,
       (a.assigned_count > 0)::boolean AS has_assignment,
       a.vaults::jsonb AS vaults,
       (a.assigned_count > 0 AND a.effective_count = 0)::boolean AS assignment_invalid
FROM users u
JOIN roles r ON r.id = u.role_id
LEFT JOIN vendors v ON v.id = u.vendor_id
LEFT JOIN vendor_branches vb ON vb.id = u.vendor_branch_id
CROSS JOIN LATERAL (
    SELECT COUNT(*) AS assigned_count,
           COUNT(*) FILTER (WHERE s.vendor_vault_id IS NOT NULL) AS effective_count,
           COALESCE(jsonb_agg(jsonb_build_object(
               'id', vv.id, 'vault_name', vv.vault_name, 'is_effective', s.vendor_vault_id IS NOT NULL
           ) ORDER BY vv.vault_name, vv.id), '[]'::jsonb) AS vaults
    FROM user_vendor_vaults x
    JOIN vendor_vaults vv ON vv.id = x.vendor_vault_id
    LEFT JOIN LATERAL user_vault_scope(u.id) s ON s.vendor_vault_id = x.vendor_vault_id
    WHERE x.user_id = u.id
) a
WHERE r.role LIKE 'VENDOR-%' AND u.auth_source = 'local'
  AND (sqlc.narg('vendor_id')::bigint IS NULL OR u.vendor_id = sqlc.narg('vendor_id')::bigint)
  AND (sqlc.narg('vendor_branch_id')::bigint IS NULL OR u.vendor_branch_id = sqlc.narg('vendor_branch_id')::bigint)
  AND (sqlc.narg('q')::text IS NULL
        OR u.username ILIKE '%' || sqlc.narg('q')::text || '%'
        OR u.full_name ILIKE '%' || sqlc.narg('q')::text || '%'
        OR u.email ILIKE '%' || sqlc.narg('q')::text || '%')
  AND (
        sqlc.arg('status')::text = 'all'
        OR (sqlc.arg('status')::text = 'active' AND u.deleted_at IS NULL)
        OR (sqlc.arg('status')::text = 'inactive' AND u.deleted_at IS NOT NULL)
      )
ORDER BY u.full_name ASC, u.id ASC
LIMIT sqlc.arg('page_limit')::bigint OFFSET sqlc.arg('page_offset')::bigint;

-- name: CountVendorUsersAdmin :one
-- Same filters as ListVendorUsersAdmin, no LIMIT/OFFSET: pagination total.
SELECT COUNT(*)
FROM users u
JOIN roles r ON r.id = u.role_id
WHERE r.role LIKE 'VENDOR-%' AND u.auth_source = 'local'
  AND (sqlc.narg('vendor_id')::bigint IS NULL OR u.vendor_id = sqlc.narg('vendor_id')::bigint)
  AND (sqlc.narg('vendor_branch_id')::bigint IS NULL OR u.vendor_branch_id = sqlc.narg('vendor_branch_id')::bigint)
  AND (sqlc.narg('q')::text IS NULL
        OR u.username ILIKE '%' || sqlc.narg('q')::text || '%'
        OR u.full_name ILIKE '%' || sqlc.narg('q')::text || '%'
        OR u.email ILIKE '%' || sqlc.narg('q')::text || '%')
  AND (
        sqlc.arg('status')::text = 'all'
        OR (sqlc.arg('status')::text = 'active' AND u.deleted_at IS NULL)
        OR (sqlc.arg('status')::text = 'inactive' AND u.deleted_at IS NOT NULL)
      );

-- name: GetVendorUserAdminByID :one
-- One vendor user (any status). Non-vendor or non-local users return no row -> service maps to ErrNotFound
-- (Req 11.2). Same projection as the list row.
SELECT u.id, u.username, u.full_name, u.email, r.role, u.role_id, u.vendor_id, v.name AS vendor_name,
       u.vendor_branch_id, vb.branch_name AS vendor_branch_name,
       u.is_active, u.deleted_at, u.must_change_password, u.last_login_at,
       (a.assigned_count > 0)::boolean AS has_assignment,
       a.vaults::jsonb AS vaults,
       (a.assigned_count > 0 AND a.effective_count = 0)::boolean AS assignment_invalid
FROM users u
JOIN roles r ON r.id = u.role_id
LEFT JOIN vendors v ON v.id = u.vendor_id
LEFT JOIN vendor_branches vb ON vb.id = u.vendor_branch_id
CROSS JOIN LATERAL (
    SELECT COUNT(*) AS assigned_count,
           COUNT(*) FILTER (WHERE s.vendor_vault_id IS NOT NULL) AS effective_count,
           COALESCE(jsonb_agg(jsonb_build_object(
               'id', vv.id, 'vault_name', vv.vault_name, 'is_effective', s.vendor_vault_id IS NOT NULL
           ) ORDER BY vv.vault_name, vv.id), '[]'::jsonb) AS vaults
    FROM user_vendor_vaults x
    JOIN vendor_vaults vv ON vv.id = x.vendor_vault_id
    LEFT JOIN LATERAL user_vault_scope(u.id) s ON s.vendor_vault_id = x.vendor_vault_id
    WHERE x.user_id = u.id
) a
WHERE u.id = $1 AND r.role LIKE 'VENDOR-%' AND u.auth_source = 'local';

-- name: LockVendorUserAdmin :one
-- SELECT ... FOR UPDATE inside the change tx (Update/SetActive/ResetPassword). Only vendor + local users.
SELECT u.id, u.username, u.full_name, u.email, u.role_id, r.role, u.vendor_id, u.vendor_branch_id,
       u.is_active, u.deleted_at, u.must_change_password
FROM users u
JOIN roles r ON r.id = u.role_id
WHERE u.id = $1 AND r.role LIKE 'VENDOR-%' AND u.auth_source = 'local'
FOR UPDATE OF u;

-- name: ListVendorUserVaultIDs :many
-- Stored assignment rows of a user (for the audit before/after and Update). Primary pool.
SELECT vendor_vault_id FROM user_vendor_vaults WHERE user_id = $1 ORDER BY vendor_vault_id;

-- name: InsertVendorUserAdmin :one
-- Create (Req 3.3): auth_source 'local', password_hash set, must_change_password true, in this one insert.
-- Role lookup reuses GetRoleByName (users_admin.sql).
INSERT INTO users (
    role_id, username, full_name, email, is_karyawan, auth_source, password_hash,
    vendor_id, vendor_branch_id, must_change_password
) VALUES (
    sqlc.arg('role_id'), sqlc.arg('username'), sqlc.arg('full_name'), sqlc.arg('email'),
    false, 'local', sqlc.arg('password_hash'),
    sqlc.arg('vendor_id'), sqlc.narg('vendor_branch_id'), true
)
RETURNING id;

-- name: UpdateVendorUserAdmin :exec
-- Profile + role + branch only (Req 4.1). vendor_id and username are never touched (Req 4.3).
-- The caller deletes the user's user_vendor_vaults rows BEFORE this when the branch changes
-- (FK user_vendor_vaults_user_branch_fk would otherwise reject the update).
UPDATE users
SET full_name = sqlc.arg('full_name'),
    email = sqlc.arg('email'),
    role_id = sqlc.arg('role_id'),
    vendor_branch_id = sqlc.narg('vendor_branch_id'),
    updated_at = now()
WHERE id = sqlc.arg('id');

-- name: DeleteVendorUserVaults :exec
-- Replaces the assignment (Update): link table, no soft-delete; history lives in audit_logs.
DELETE FROM user_vendor_vaults WHERE user_id = $1;

-- name: InsertVendorUserVault :exec
-- One assignment row. vendor_branch_id must equal users.vendor_branch_id (FK) and the vault must belong to it
-- (trigger trg_user_vendor_vaults_branch_chk).
INSERT INTO user_vendor_vaults (user_id, vendor_branch_id, vendor_vault_id, created_by)
VALUES (sqlc.arg('user_id'), sqlc.arg('vendor_branch_id'), sqlc.arg('vendor_vault_id'), sqlc.arg('created_by'));

-- name: SetVendorUserActive :exec
-- Soft-disable / enable (Req 5.2). Assignment rows are left alone (Req 5.3).
UPDATE users
SET is_active = sqlc.arg('active')::boolean,
    deleted_at = CASE WHEN sqlc.arg('active')::boolean THEN NULL ELSE now() END,
    updated_at = now()
WHERE id = sqlc.arg('id');

-- name: SetVendorUserPassword :exec
-- Reset password (Req 5.1): new temporary hash, must_change_password true, lockout cleared.
UPDATE users
SET password_hash = sqlc.arg('password_hash'),
    must_change_password = true,
    password_changed_at = NULL,
    failed_login_attempts = 0,
    locked_until = NULL,
    updated_at = now()
WHERE id = sqlc.arg('id');

-- name: ListVendorUserRoleOptions :many
-- Form options: vendor roles (prefix VENDOR-); the service drops privileged roles. Replica.
SELECT id, role FROM roles WHERE role LIKE 'VENDOR-%' ORDER BY role;

-- name: ListVendorUserVaultOptions :many
-- Active vaults of active branches of one vendor, for the vault picker. Replica.
SELECT vv.id, vv.vendor_branch_id, vv.vault_name, vv.vault_code
FROM vendor_vaults vv
JOIN vendor_branches vb ON vb.id = vv.vendor_branch_id
WHERE vv.is_active AND vb.is_active AND vb.vendor_id = $1
ORDER BY vb.id, vv.vault_name, vv.id;

-- name: ListActiveVaultsOfBranch :many
-- Validation of VaultIDs on write (primary pool): active vaults of one active branch of the vendor.
SELECT vv.id
FROM vendor_vaults vv
JOIN vendor_branches vb ON vb.id = vv.vendor_branch_id
WHERE vv.is_active AND vb.is_active AND vb.id = sqlc.arg('branch_id') AND vb.vendor_id = sqlc.arg('vendor_id');
