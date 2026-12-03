"""Integration tests for the dsr_receipts write in dsr_etl._upsert_upload
(dsr-late-report P2, migration 033) and the dry-run/commit consistency of spec
dsr-universal-template (Property 2) and the VaultScope check of spec
vendor-user-registration (Property 5). Skipped when DATABASE_URL is empty.

Run against a throwaway DB, never dev (build it with `go run ./cmd/migrate up`):
  cd backend_python && DATABASE_URL=postgres://...@localhost:5432/<tmp> \
      py -3 -m unittest dsr.test_dsr_receipts_db -v   (or discover -s dsr)
"""
from __future__ import annotations

import os
import sys
import tempfile
import unittest
import uuid
from datetime import date
from pathlib import Path
from unittest import mock

import psycopg

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))  # `discover -s dsr` needs it

from dsr import dsr_etl
from dsr.make_template import REM, TOT, build

DATABASE_URL = os.environ.get("DATABASE_URL", "")
REPORT_DATE = date(2099, 1, 1)
VAULT = "VAULT CONTOH"  # value of E7 in the sample template
SALDO_AWAL_ROW = 11


@unittest.skipUnless(DATABASE_URL, "DATABASE_URL not set")
class DsrReceiptsDbTest(unittest.TestCase):
    def setUp(self) -> None:
        self.conn = psycopg.connect(DATABASE_URL)
        self.tmp = tempfile.TemporaryDirectory()
        self.label = f"test_rcpt_{uuid.uuid4().hex[:10]}"
        self.vendor_ids: list[int] = []
        self.users: dict[int, int] = {}  # vendor id -> uploader (vendor-wide VaultScope)

    def tearDown(self) -> None:
        self.conn.rollback()
        with self.conn.cursor() as cur:
            cur.execute("DELETE FROM public.dsr_uploads WHERE report_date = %s", (REPORT_DATE,))
            if self.vendor_ids:  # receipts are append-only by design; test-only cleanup, temp DB is dropped anyway
                cur.execute("DELETE FROM public.dsr_receipts WHERE vendor_id = ANY(%s)", (self.vendor_ids,))
                cur.execute("DELETE FROM public.users WHERE vendor_id = ANY(%s)", (self.vendor_ids,))
                cur.execute(
                    "DELETE FROM public.vendor_vaults WHERE vendor_branch_id IN"
                    " (SELECT id FROM public.vendor_branches WHERE vendor_id = ANY(%s))",
                    (self.vendor_ids,))
                cur.execute("DELETE FROM public.vendor_branches WHERE vendor_id = ANY(%s)", (self.vendor_ids,))
                cur.execute("DELETE FROM public.vendors WHERE id = ANY(%s)", (self.vendor_ids,))
        self.conn.commit()  # dsr_receipts is append-only by design; the temp DB is dropped afterwards
        self.conn.close()
        self.tmp.cleanup()

    def workbook(self, name: str, tweak: int = 0, total_delta: int = 0) -> Path:
        """Filled universal template; `total_delta` != 0 breaks one row total (rejected)."""
        path = Path(self.tmp.name) / name
        wb = build(sample=True)
        daily = wb["Daily"]
        daily["E5"] = REPORT_DATE
        daily.cell(SALDO_AWAL_ROW, REM).value = f"revisi {tweak}"  # different bytes -> different checksum
        daily.cell(SALDO_AWAL_ROW, TOT).value += total_delta
        wb.save(path)
        return path

    def vendor(self, code: str, name: str) -> int:
        """Vendor with one active branch holding the active vault the template names, and
        one active vendor user without branch or vault rows (scope = every vendor vault)."""
        with self.conn.cursor() as cur:
            cur.execute("INSERT INTO public.vendors (code, name) VALUES (%s, %s) RETURNING id", (code, name))
            vid = cur.fetchone()[0]
            cur.execute(
                "INSERT INTO public.vendor_branches (vendor_id, branch_code, branch_name)"
                " VALUES (%s, %s, %s) RETURNING id", (vid, f"B-{code}", f"B-{code}"))
            cur.execute(
                "INSERT INTO public.vendor_vaults"
                " (vendor_branch_id, vault_code, vault_name, type, category, currency_code)"
                " VALUES (%s, %s, %s, 'CASH', 'CASH', 'IDR')", (cur.fetchone()[0], f"V-{code}", VAULT))
            cur.execute(
                "INSERT INTO public.users (role_id, username, full_name, email, is_karyawan,"
                " auth_source, vendor_id)"
                " SELECT id, %s, %s, %s, false, 'local', %s FROM public.roles WHERE role = 'VENDOR-USER'"
                " RETURNING id", (f"u-{code}", f"U {code}", f"{code.lower()}@test.invalid", vid))
            self.users[vid] = cur.fetchone()[0]
        self.conn.commit()
        self.vendor_ids.append(vid)
        return vid

    def new_vendor(self) -> int:
        return self.vendor(f"RC{uuid.uuid4().hex[:8]}", self.label)

    def ingest(self, path: Path, label: str | None = None, vendor_id: int | None = None) -> str:
        if vendor_id is None:
            vendor_id = self.vendor(f"RC{uuid.uuid4().hex[:8]}", label or self.label)
        return dsr_etl._upsert_upload(self.conn, path, label or self.label, vendor_id,
                                      self.users[vendor_id])

    def receipts(self, label: str | None = None) -> list[tuple]:
        with self.conn.cursor() as cur:
            cur.execute(
                "SELECT vendor_id, locations, received_at, checksum FROM public.dsr_receipts"
                " WHERE vendor_label = %s ORDER BY received_at, id",
                (label or self.label,),
            )
            return cur.fetchall()

    def uploads(self) -> int:
        with self.conn.cursor() as cur:
            cur.execute("SELECT count(*) FROM public.dsr_uploads WHERE vendor = %s", (self.label,))
            return cur.fetchone()[0]

    def test_commit_writes_one_receipt_with_locations_and_received_at(self) -> None:
        self.ingest(self.workbook("a.xlsx"))
        rows = self.receipts()
        self.assertEqual(1, len(rows))
        vendor_id, locations, received_at, checksum = rows[0]
        self.assertIsNotNone(vendor_id)
        self.assertEqual([VAULT], locations)
        self.assertIsNotNone(received_at)
        self.assertEqual(64, len(checksum))

    def test_two_vendors_with_same_name_receipt_gets_id_of_the_code(self) -> None:
        """Review R1: vendors.name is not unique; the id must follow the filename's code."""
        first = self.vendor(f"RA{uuid.uuid4().hex[:8]}", self.label)
        second = self.vendor(f"RB{uuid.uuid4().hex[:8]}", self.label)
        for vid in (second, first):
            self.assertEqual(vid, dsr_etl.resolve_vendor(self.conn, self._code(vid))[0])
        self.ingest(self.workbook("a.xlsx"), vendor_id=second)
        self.assertEqual(second, self.receipts()[-1][0])

    def _code(self, vid: int) -> str:
        with self.conn.cursor() as cur:
            cur.execute("SELECT code FROM public.vendors WHERE id = %s", (vid,))
            return cur.fetchone()[0]

    def test_failure_after_receipt_rolls_back_receipt_and_upload(self) -> None:
        real = dsr_etl._insert_receipt

        def insert_then_fail(*args, **kwargs):
            real(*args, **kwargs)
            raise RuntimeError("boom")

        with mock.patch.object(dsr_etl, "_insert_receipt", insert_then_fail):
            with self.assertRaises(RuntimeError):
                self.ingest(self.workbook("a.xlsx"))
        self.conn.rollback()
        self.assertEqual([], self.receipts())
        self.assertEqual(0, self.uploads())

    def test_recommit_same_file_keeps_one_receipt(self) -> None:
        path = self.workbook("a.xlsx")
        self.ingest(path)
        self.assertEqual("skipped", self.ingest(path))
        self.assertEqual(1, len(self.receipts()))

    def test_revision_adds_row_and_first_received_at_is_kept(self) -> None:
        self.ingest(self.workbook("a.xlsx", tweak=1))
        first = self.receipts()[0][2]
        self.ingest(self.workbook("b.xlsx", tweak=2))
        rows = self.receipts()
        self.assertEqual(2, len(rows))
        self.assertNotEqual(rows[0][3], rows[1][3])
        self.assertEqual(first, min(r[2] for r in rows))
        self.assertEqual(1, self.uploads())  # upload row itself is replaced

    def stored_rows(self) -> list[tuple]:
        with self.conn.cursor() as cur:
            cur.execute(
                "SELECT r.row_no, r.location, r.section, r.flow, r.line_label, r.line_total_idr"
                " FROM public.dsr_daily_rows r JOIN public.dsr_uploads u ON u.id = r.upload_id"
                " WHERE u.vendor = %s ORDER BY r.row_no", (self.label,))
            return cur.fetchall()

    def pin_to_new_branch(self, vendor_id: int, vault_name: str | None = None) -> None:
        """Pins the uploader to a new branch, optionally holding one vault."""
        code = uuid.uuid4().hex[:8]
        with self.conn.cursor() as cur:
            cur.execute(
                "INSERT INTO public.vendor_branches (vendor_id, branch_code, branch_name)"
                " VALUES (%s, %s, %s) RETURNING id", (vendor_id, f"P-{code}", f"P-{code}"))
            branch_id = cur.fetchone()[0]
            if vault_name:
                cur.execute(
                    "INSERT INTO public.vendor_vaults"
                    " (vendor_branch_id, vault_code, vault_name, type, category, currency_code)"
                    " VALUES (%s, %s, %s, 'CASH', 'CASH', 'IDR')",
                    (branch_id, f"PV-{code}", vault_name))
            cur.execute("UPDATE public.users SET vendor_branch_id = %s WHERE id = %s",
                        (branch_id, self.users[vendor_id]))
        self.conn.commit()

    def dry_run(self, path: Path, vendor_id: int | None = None) -> tuple[dict, Path]:
        """Dry-run `path` as `vendor_id` (default: a new vendor); returns (result, staged file)."""
        if vendor_id is None:
            vendor_id = self.new_vendor()
        code, uid = self._code(vendor_id), self.users[vendor_id]
        upload = path.rename(path.with_name(f"{code}__{uid}__{path.name}"))
        pending = Path(self.tmp.name) / "pending"
        with mock.patch.object(dsr_etl, "PENDING_DIR", pending):
            result = dsr_etl.dry_run_file(self.conn, upload)
        self.assert_nothing_stored()  # R4.11
        return result, pending / result["staged_filename"]

    def assert_nothing_stored(self) -> None:
        self.assertEqual((0, [], []), (self.uploads(), self.receipts(), self.stored_rows()))

    def test_commit_stores_exactly_the_dry_run_rows(self) -> None:
        result, staged = self.dry_run(self.workbook("a.xlsx"))
        self.assertEqual([], result["validation"]["errors"])
        dsr_etl.process_file(self.conn, staged)
        keys = ("row_no", "location", "section", "flow", "line_label", "line_total_idr")
        shown = [tuple(row[k] for k in keys) for row in result["daily"]["rows"]]
        self.assertEqual(sorted(shown), self.stored_rows())

    def test_rejected_file_is_refused_and_writes_no_row(self) -> None:
        result, staged = self.dry_run(self.workbook("bad.xlsx", total_delta=1))
        with self.assertRaises(dsr_etl.TemplateRejected) as caught:
            dsr_etl.process_file(self.conn, staged)
        self.assertEqual(["TOTAL_MISMATCH"], [e["code"] for e in result["validation"]["errors"]])
        self.assertEqual(["TOTAL_MISMATCH"], [i.code for i in caught.exception.issues])
        self.assert_nothing_stored()

    # Property 5 of spec vendor-user-registration, against the real user_vault_scope.

    def assert_commit_refused(self, code: str, staged: Path) -> None:
        with self.assertRaises(dsr_etl.TemplateRejected) as caught:
            dsr_etl.process_file(self.conn, staged)
        self.assertEqual([code], [i.code for i in caught.exception.issues])
        self.assert_nothing_stored()

    def test_in_scope_commit_stores_vault_id_and_recommit_is_skipped(self) -> None:
        vid = self.new_vendor()
        path = self.workbook("a.xlsx")
        self.ingest(path, vendor_id=vid)
        self.assertEqual("skipped", self.ingest(path, vendor_id=vid))
        with self.conn.cursor() as cur:
            cur.execute(
                "SELECT u.vendor_vault_id = s.vendor_vault_id FROM public.dsr_uploads u,"
                " public.user_vault_scope(%s) s WHERE u.vendor = %s", (self.users[vid], self.label))
            self.assertEqual([(True,)], cur.fetchall())
        self.assertEqual(1, len(self.receipts()))

    def test_out_of_scope_vault_is_refused_without_naming_other_vaults(self) -> None:
        vid = self.new_vendor()
        self.pin_to_new_branch(vid, "VAULT RAHASIA")
        result, staged = self.dry_run(self.workbook("a.xlsx"), vendor_id=vid)
        errors = result["validation"]["errors"]
        self.assertEqual(["VAULT_OUT_OF_SCOPE"], [e["code"] for e in errors])
        self.assertNotIn("RAHASIA", errors[0]["message"])
        self.assert_commit_refused("VAULT_OUT_OF_SCOPE", staged)

    def test_empty_scope_is_refused(self) -> None:
        vid = self.new_vendor()
        self.pin_to_new_branch(vid)  # branch without any vault
        result, staged = self.dry_run(self.workbook("a.xlsx"), vendor_id=vid)
        self.assertEqual(["USER_SCOPE_EMPTY"], [e["code"] for e in result["validation"]["errors"]])
        self.assert_commit_refused("USER_SCOPE_EMPTY", staged)

    def test_commit_rechecks_scope_changed_after_dry_run(self) -> None:
        vid = self.new_vendor()
        result, staged = self.dry_run(self.workbook("a.xlsx"), vendor_id=vid)
        self.assertEqual([], result["validation"]["errors"])
        self.pin_to_new_branch(vid, "VAULT KEDUA")
        self.assert_commit_refused("VAULT_OUT_OF_SCOPE", staged)


if __name__ == "__main__":
    unittest.main()
