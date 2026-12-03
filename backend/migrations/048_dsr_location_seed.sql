-- 048_dsr_location_seed.sql
-- Seed awal pemetaan lokasi DSR -> vault (.kiro/specs/dsr-universal-template/, design DsrLocationSeed; task 6.1).
-- Req 9.1, 9.2, 9.3, 9.4, 9.5. Migrasi DATA saja: tanpa DDL, tanpa tabel/kolom baru (R7.1).
--
--   Untuk tiap vault aktif di cabang vendor aktif: satu baris dsr_location_vault_maps dengan
--   dsr_location = btrim(vault_name) (template universal: sel "Vault" diisi persis vault_name, R6.1).
--   * Hanya bila belum ada pemetaan aktif untuk (vendor_id, lower(label)) (NOT EXISTS): idempoten (R9.3),
--     baris lama tidak diubah atau dinonaktifkan (R9.2).
--   * Hanya vault aktif + cabang aktif (R9.1, R9.4).
--   * Nama ambigu (dipakai > 1 vault aktif milik vendor yang sama, beda cabang, termasuk beda huruf besar kecil)
--     DILEWATI, tidak dipilih salah satunya (R9.5): dua baris dengan (vendor_id, lower(label)) sama dalam satu
--     INSERT akan melanggar dsr_location_vault_maps_active_uq. Upload untuk nama itu ditolak VAULT_AMBIGUOUS
--     sampai admin mengganti nama vault. Jumlahnya dicetak lewat RAISE NOTICE.
--   * Seed melewati maker-checker (D11); baris hasil seed dikelola seperti pemetaan lain lewat layar admin.
--
-- SAFETY (Sec 4 #7: migrasi data): satu tx; INSERT saja; vendor_vaults/vendor_branches kecil (master data).
-- Jalankan lewat `go run ./cmd/migrate up` (bukan psql -f manual), setelah OK user.
--
-- ROLLBACK (dev): semua baris seed punya created_at sama = now() = waktu mulai tx ini (dicetak oleh NOTICE di
-- bawah sebagai seed_ts). Hapus hanya baris seed yang belum diubah sejak dibuat:
--   BEGIN;
--   DELETE FROM public.dsr_location_vault_maps
--   WHERE created_at = '<seed_ts>'::timestamptz AND updated_at = created_at;
--   DELETE FROM public.schema_migrations WHERE version = '048_dsr_location_seed.sql';
--   COMMIT;

BEGIN;

DO $$
DECLARE
  ambiguous_count bigint;
BEGIN
  SELECT count(*) INTO ambiguous_count
  FROM (
    SELECT b.vendor_id, lower(btrim(v.vault_name))
    FROM public.vendor_vaults v
    JOIN public.vendor_branches b ON b.id = v.vendor_branch_id
    WHERE v.is_active AND b.is_active
    GROUP BY 1, 2
    HAVING count(*) > 1
  ) a;
  RAISE NOTICE '048_dsr_location_seed: % nama vault ambigu per vendor dilewati; seed_ts = %',
    ambiguous_count, now();
END $$;

WITH candidates AS (
  SELECT b.vendor_id, btrim(v.vault_name) AS label, v.id AS vault_id,
         count(*) OVER (PARTITION BY b.vendor_id, lower(btrim(v.vault_name))) AS n
  FROM public.vendor_vaults v
  JOIN public.vendor_branches b ON b.id = v.vendor_branch_id
  WHERE v.is_active AND b.is_active
)
INSERT INTO public.dsr_location_vault_maps (vendor_id, dsr_location, vendor_vault_id)
SELECT c.vendor_id, c.label, c.vault_id
FROM candidates c
WHERE c.n = 1
  AND NOT EXISTS (
    SELECT 1 FROM public.dsr_location_vault_maps m
    WHERE m.is_active AND m.vendor_id = c.vendor_id
      AND lower(m.dsr_location) = lower(c.label));

COMMIT;
