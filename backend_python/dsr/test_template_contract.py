"""Validator tests of spec dsr-universal-template (Properties 1, 2, 3, 5, 6, 8) and Property 5 of spec
vendor-user-registration (VaultScope): `read_validated` against the universal template, with
a fake DB connection (no database needed)."""
import random
import sys
import tempfile
import unittest
from collections import Counter
from contextlib import nullcontext
from dataclasses import asdict
from decimal import Decimal
from itertools import combinations
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))  # `discover -s dsr` needs it

from dsr import dsr_etl
from dsr.make_template import D0, TOT, build
from dsr.template_contract import DAILY_LINES, RENCANA_HEADERS, read_validated
from dsr.test_template_parser import AKHIR_LABEL, KEYS, SEED, _fill, _row_of

VENDOR = 7
OTHER_VENDOR = 8
VAULT = "VAULT CONTOH"  # value of E7 in the sample template
USER = 3  # uploader id in the staged filenames below (CONTOH__3__...)
VAULTS = {VENDOR: [(1, VAULT, "Cabang A")], OTHER_VENDOR: [(2, "VAULT LAIN", "Cabang B")]}
SAMPLES = Path(__file__).resolve().parents[2] / "FTP_DATA" / "DSR_DATA"
COMPANY_CELL, DATE_CELL, VAULT_CELL, PLAN_DATE_CELL = "E4", "E5", "E7", "B2"


class FakeCursor:
    def __init__(self, conn):
        self.conn = conn
        self.params = None

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        return False

    def execute(self, sql, params):
        self.conn.statements.append(sql.strip())
        self.params = params
        self.query = sql

    def fetchall(self):
        if "user_vault_scope" in self.query:
            self.conn.scope_users.append(self.params[0])
            return [(vid,) for vid in self.conn.scope]
        return list(self.conn.vaults.get(self.params[0], []))

    def fetchone(self):
        vendor_id, label = self.params
        return (1,) if (vendor_id, label.lower()) in self.conn.mapped else None


class FakeConn:
    """Answers the read-only scope and vault queries; any other cursor use would fail loudly.
    `scope` = vault ids of user_vault_scope(USER); default = every vault of VENDOR."""

    def __init__(self, vaults=VAULTS, mapped=((VENDOR, VAULT),), scope=None):
        self.vaults = vaults
        self.scope = {v[0] for v in vaults.get(VENDOR, [])} if scope is None else set(scope)
        self.mapped = {(v, name.lower()) for v, name in mapped}
        self.statements: list[str] = []
        self.scope_users: list[int] = []  # user ids asked to user_vault_scope

    def cursor(self):
        return FakeCursor(self)


def _codes(issues) -> Counter:
    return Counter(i.code for i in issues)


def _denom_sum(row) -> Decimal:
    return sum((row[k] or Decimal(0) for k in KEYS), Decimal(0))


def _set(sheet: str, ref: str, value):
    def mutate(wb):
        wb[sheet][ref].value = value
    return mutate


def _set_cell(label: str, column: int, value):
    def mutate(wb):
        ws = wb["Daily"]
        ws.cell(_row_of(ws, label), column).value = value
    return mutate


def _rename_label(label: str):
    def mutate(wb):  # labels sit in column C (status cadangan) or D (the rest)
        ws = wb["Daily"]
        r = _row_of(ws, label)
        column = 3 if ws.cell(r, 3).value == label else 4
        ws.cell(r, column).value = "Label Diubah Vendor"
    return mutate


def _shift_total(label: str, delta: int):
    def mutate(wb):
        ws = wb["Daily"]
        ws.cell(_row_of(ws, label), TOT).value += delta
    return mutate


def _rename_header(header: str):
    def mutate(wb):
        wb["Rencana Isi"].cell(3, RENCANA_HEADERS.index(header) + 1).value = "Kolom Lain"
    return mutate


def _drop_sheet(name: str):
    def mutate(wb):
        del wb[name]
    return mutate


def _add_second_block(wb):
    ws = wb["Daily"]
    start = ws.max_row + 2
    for offset, source in enumerate(range(8, 12)):  # title, both header rows, SALDO AWAL
        for column in range(1, ws.max_column + 1):
            ws.cell(start + offset, column).value = ws.cell(source, column).value


class ContractTestCase(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.path = Path(tmp.name) / "dsr.xlsx"

    def validate(self, *mutations, sample=True, conn=None):
        wb = build(sample=sample)
        for mutate in mutations:
            mutate(wb)
        wb.save(self.path)
        return read_validated(self.path, VENDOR, USER, conn or FakeConn())


class AcceptedFileTests(ContractTestCase):
    def test_filled_template_passes_and_uses_canonical_vault_name(self):
        conn = FakeConn()
        result = self.validate(conn=conn)

        self.assertEqual((result.errors, result.warnings), ((), ()))
        self.assertEqual(result.daily_error_count, 0)
        self.assertEqual(len(result.daily_rows), len(DAILY_LINES) + 1)  # + saldo_akhir
        self.assertEqual({r["location"] for r in result.daily_rows}, {VAULT})
        self.assertTrue(result.rencana_rows)
        self.assertTrue(conn.statements)
        self.assertTrue(all(s.startswith("SELECT") for s in conn.statements))  # R4.11

    def test_random_amounts_pass_and_stay_exact(self):  # Property 1
        rng = random.Random(SEED)
        for iteration in range(5):
            with self.subTest(seed=SEED, iteration=iteration):
                lines, akhir, _, _ = _fill(rng, self.path)
                result = read_validated(self.path, VENDOR, USER, FakeConn())

                self.assertEqual(result.errors, ())
                got = {(r["section"], r["flow"], r["line_label"]): [r[k] for k in KEYS]
                       for r in result.daily_rows}
                self.assertEqual(got, {**lines, ("d0", "saldo_akhir", AKHIR_LABEL): akhir})
                for row in result.daily_rows:
                    self.assertEqual(row["line_total_idr"], _denom_sum(row))

    def test_empty_template_reports_only_the_blank_vault(self):  # Property 4 wording
        result = self.validate(sample=False)

        self.assertEqual([(i.code, i.column) for i in result.errors], [("META_MISSING", "Vault")])


class FailureConditionTests(ContractTestCase):
    """The structural, meta and cell rejections of Requirement 4 (totals and vault below)."""

    def assert_only(self, result, code, **where):
        self.assertEqual(_codes(result.errors), Counter({code: 1}), result.errors)
        issue = result.errors[0]
        for attr, expected in where.items():
            self.assertEqual(getattr(issue, attr), expected, attr)
        return issue

    def test_missing_sheet_is_named(self):
        for sheet in ("Daily", "Rencana Isi"):
            with self.subTest(sheet=sheet):
                issue = self.assert_only(self.validate(_drop_sheet(sheet)),
                                         "SHEET_MISSING", sheet=sheet)
                self.assertIn(sheet, issue.message)

    def test_each_missing_label_is_reported(self):
        labels = ["Hasil bongkaran CDM", "Untuk Kas Cadangan", "Kondisi Layak Edar"]
        result = self.validate(*(_rename_label(label) for label in labels))

        self.assertEqual(_codes(result.errors), Counter({"LABEL_MISSING": len(labels)}))
        for label, issue in zip(labels, result.errors):
            self.assertIn(f"'{label}'", issue.message)

    def test_duplicated_label_is_reported(self):
        result = self.validate(_set_cell("Hasil bongkaran CDM", 4, "Uang nyangkut CRM"))

        self.assertEqual(_codes(result.errors),
                         Counter({"LABEL_MISSING": 1, "LABEL_DUPLICATE": 1}))

    def test_each_missing_rencana_header_is_reported(self):
        for header in RENCANA_HEADERS[1:]:  # without 'ATM ID' the header row is not found
            with self.subTest(header=header):
                self.assert_only(self.validate(_rename_header(header)),
                                 "HEADER_MISSING", column=header)

    def test_empty_meta_field_is_named(self):
        cases = (("Daily", COMPANY_CELL, "Company"), ("Daily", DATE_CELL, "Tanggal"),
                 ("Daily", VAULT_CELL, "Vault"), ("Rencana Isi", PLAN_DATE_CELL, "Tanggal"))
        for sheet, ref, column in cases:
            with self.subTest(sheet=sheet, ref=ref):
                self.assert_only(self.validate(_set(sheet, ref, None)),
                                 "META_MISSING", sheet=sheet, column=column)

    def test_unreadable_amount_cell_is_located(self):
        label = "Dari CIMB Niaga CIT"
        row = _row_of(build(sample=True)["Daily"], label)
        for value in ("dua juta", "#REF!"):
            with self.subTest(value=value):
                result = self.validate(_set_cell(label, D0, value))

                issue = self.assert_only(result, "CELL_INVALID",
                                         sheet="Daily", row=row, column="F")
                self.assertIn(value, issue.message)

    def test_unreadable_workbook_is_reported_not_raised(self):
        self.path.write_bytes(b"bukan excel")

        result = read_validated(self.path, VENDOR, USER, FakeConn())

        self.assert_only(result, "FILE_UNREADABLE")


class AllViolationsReportedTests(ContractTestCase):
    """Property 3: k separate violations give k errors."""

    # (expected code, mutation); every entry touches its own sheet cell or row.
    MUTATIONS = (
        ("META_MISSING", _set("Daily", COMPANY_CELL, None)),
        ("META_MISSING", _set("Daily", DATE_CELL, None)),
        ("META_MISSING", _set("Rencana Isi", PLAN_DATE_CELL, None)),
        ("VAULT_UNKNOWN", _set("Daily", VAULT_CELL, "VAULT TIDAK ADA")),
        ("LABEL_MISSING", _rename_label("Hasil bongkaran CDM")),
        ("LABEL_MISSING", _rename_label("Untuk Kas Cadangan")),
        ("CELL_INVALID", _set_cell("Uang nyangkut CRM", D0, "abc")),
        ("CELL_INVALID", _set_cell("Setoran Ke Cash Management", D0 + 1, "#REF!")),
        ("TOTAL_MISMATCH", _shift_total("Dari CIMB Niaga CIT", 1)),
        ("TOTAL_ZERO", _set_cell("Untuk Cartridge Replenishment", TOT, 0)),
        ("HEADER_MISSING", _rename_header("Keterangan")),
    )

    def test_random_subsets_report_every_violation(self):
        rng = random.Random(SEED)
        subsets = [self.MUTATIONS] + [
            rng.sample(self.MUTATIONS, rng.randint(2, len(self.MUTATIONS) - 1))
            for _ in range(20)]
        for i, subset in enumerate(subsets):
            with self.subTest(seed=SEED, subset=i, codes=[code for code, _ in subset]):
                result = self.validate(*(mutate for _, mutate in subset))

                self.assertEqual(_codes(result.errors), Counter(code for code, _ in subset),
                                 result.errors)

    def test_missing_sheet_does_not_hide_the_other_sheet(self):
        result = self.validate(_drop_sheet("Rencana Isi"), _set("Daily", COMPANY_CELL, None))

        self.assertEqual(_codes(result.errors),
                         Counter({"SHEET_MISSING": 1, "META_MISSING": 1}))


class TotalIntegrityTests(ContractTestCase):
    """Property 5: equal, different, zero and uncalculated-formula totals."""

    # Rows of the sample template that hold non-zero amounts, including saldo_akhir.
    LABELS = ("SALDO AWAL", "Dari CIMB Niaga CIT", "Untuk Cartridge Replenishment",
              "Kondisi Layak Edar", AKHIR_LABEL)

    def row(self, result, label):
        return next(r for r in result.daily_rows if r["line_label"] == label)

    def test_equal_total_passes(self):
        result = self.validate()

        self.assertEqual((result.errors, result.warnings), ((), ()))
        for row in result.daily_rows:
            self.assertEqual(row["line_total_idr"], _denom_sum(row), row["line_label"])

    def test_different_total_is_rejected(self):
        for label in self.LABELS:
            for delta in (1, -1):
                with self.subTest(label=label, delta=delta):
                    result = self.validate(_shift_total(label, delta))

                    self.assertEqual(_codes(result.errors), Counter({"TOTAL_MISMATCH": 1}))
                    self.assertEqual(result.errors[0].column, "M")

    def test_zero_total_with_amounts_is_rejected(self):
        for label in self.LABELS:
            with self.subTest(label=label):
                result = self.validate(_set_cell(label, TOT, 0))

                self.assertEqual(_codes(result.errors), Counter({"TOTAL_ZERO": 1}))
                self.assertEqual(result.warnings, ())

    def test_uncalculated_formula_warns_and_totals_from_denominations(self):
        for label in self.LABELS:
            with self.subTest(label=label):
                result = self.validate(_set_cell(label, TOT, "=SUM(F1:L1)"))

                self.assertEqual(result.errors, ())
                self.assertEqual(_codes(result.warnings),
                                 Counter({"FORMULA_NOT_CALCULATED": 1}))
                row = self.row(result, label)
                self.assertGreater(row["line_total_idr"], 0)
                self.assertEqual(row["line_total_idr"], _denom_sum(row))

    def test_unsaved_template_formulas_with_typed_amounts_only_warn(self):
        label = "Dari CIMB Niaga CIT"
        result = self.validate(_set("Daily", VAULT_CELL, VAULT), _set_cell(label, D0, 5000),
                               sample=False)

        self.assertEqual(result.errors, ())
        self.assertEqual(_codes(result.warnings), Counter({"FORMULA_NOT_CALCULATED": 1}))
        self.assertEqual(self.row(result, label)["line_total_idr"], Decimal(5000))


class SingleOwnedVaultTests(ContractTestCase):
    """Property 6: exactly one block, one active vault of the uploading vendor."""

    def vault(self, value, conn=None):
        return self.validate(_set("Daily", VAULT_CELL, value), conn=conn)

    def test_second_block_is_rejected(self):
        result = self.validate(_add_second_block)

        self.assertIn("MULTI_BLOCK", _codes(result.errors))

    def test_blank_vault_is_rejected_without_a_query(self):
        for value in (None, "   "):
            with self.subTest(value=value):
                conn = FakeConn()
                result = self.vault(value, conn)

                self.assertEqual([(i.code, i.column) for i in result.errors],
                                 [("META_MISSING", "Vault")])
                self.assertEqual(conn.statements, [])

    def test_match_ignores_case_and_spacing_and_rows_get_the_db_name(self):
        result = self.vault("  vault   contoh ")

        self.assertEqual(result.errors, ())
        self.assertEqual({r["location"] for r in result.daily_rows}, {VAULT})

    def test_vault_of_another_vendor_is_unknown(self):
        result = self.vault("VAULT LAIN")

        self.assertEqual(_codes(result.errors), Counter({"VAULT_UNKNOWN": 1}))
        self.assertIn("VAULT LAIN", result.errors[0].message)
        self.assertIn(VAULT, result.errors[0].message)  # lists the vendor's own vaults

    def test_name_shared_by_two_branches_is_ambiguous(self):
        for second in (VAULT, VAULT.title()):
            with self.subTest(second=second):
                conn = FakeConn({VENDOR: [(1, VAULT, "Cabang A"), (2, second, "Cabang B")]})
                result = self.vault(VAULT, conn)

                self.assertEqual(_codes(result.errors), Counter({"VAULT_AMBIGUOUS": 1}))
                self.assertIn("Cabang A, Cabang B", result.errors[0].message)

    def test_unmapped_vault_only_warns(self):
        # A mapping of another vendor with the same name does not count.
        result = self.validate(conn=FakeConn(mapped=((OTHER_VENDOR, VAULT),)))

        self.assertEqual(result.errors, ())
        self.assertEqual(_codes(result.warnings), Counter({"VAULT_NOT_MAPPED": 1}))
        self.assertEqual({r["location"] for r in result.daily_rows}, {VAULT})


class CommitFakeCursor(FakeCursor):
    """Adds the queries of dry_run_file and _upsert_upload on top of the vault ones."""

    sql = ""

    def execute(self, sql, params):
        super().execute(sql, params)
        self.sql = " ".join(sql.split())
        if self.sql.startswith("INSERT INTO public.dsr_uploads"):
            self.conn.stored_checksum = params[1]
            self.conn.upload_params = params

    def executemany(self, sql, rows):
        sql = " ".join(sql.split())
        self.conn.statements.append(sql)
        self.conn.rows[sql.split()[2]] = list(rows)

    def fetchall(self):
        return [] if "public.atms" in self.sql else super().fetchall()

    def fetchone(self):
        if "FROM public.vendors WHERE code" in self.sql:
            return (VENDOR, "Vendor Contoh")
        if self.sql.startswith("SELECT checksum"):
            return (self.conn.stored_checksum,) if self.conn.stored_checksum else None
        if self.sql.startswith("INSERT INTO public.dsr_uploads"):
            return (1,)
        return super().fetchone()


class CommitFakeConn(FakeConn):
    def __init__(self, **kwargs):
        super().__init__(**kwargs)
        self.rows: dict[str, list] = {}
        self.stored_checksum = None
        self.transactions = 0

    def cursor(self):
        return CommitFakeCursor(self)

    def transaction(self):
        self.transactions += 1
        return nullcontext()

    def writes(self):
        return [s for s in self.statements if not s.startswith("SELECT")]


class DryRunFixture(ContractTestCase):
    def run_dry_run(self, *mutations, conn, filename=f"CONTOH__{USER}__dsr.xlsx"):
        """Dry-run one filled file. Returns (result, every `Validated` that read_validated
        produces, a callable committing the staged file)."""
        wb = build(sample=True)
        for mutate in mutations:
            mutate(wb)
        upload = self.path.with_name(filename)
        wb.save(upload)
        pending = self.path.parent / "pending"
        seen = []

        def spy(*args):
            seen.append(read_validated(*args))
            return seen[-1]

        for patcher in (mock.patch.object(dsr_etl, "PENDING_DIR", pending),
                        mock.patch.object(dsr_etl.template_contract, "read_validated", spy)):
            patcher.start()
            self.addCleanup(patcher.stop)

        result = dsr_etl.dry_run_file(conn, upload)
        self.assertEqual(conn.writes(), [])  # R4.11
        self.assertEqual(conn.transactions, 0)
        staged = pending / result["staged_filename"]
        return result, seen, lambda: dsr_etl.process_file(conn, staged)


class DryRunCommitConsistencyTests(DryRunFixture):
    """Property 2: both paths see the same validation; commit writes iff there is no error."""

    def test_accepted_file_commits_exactly_what_the_dry_run_showed(self):
        formula = _set_cell("Dari CIMB Niaga CIT", TOT, "=SUM(F1:L1)")
        cases = (("clean", (), {}, set()),
                 ("warnings only", (formula,), {"mapped": ()},
                  {"FORMULA_NOT_CALCULATED", "VAULT_NOT_MAPPED"}))
        for name, mutations, conn_args, warnings in cases:
            with self.subTest(name):
                conn = CommitFakeConn(**conn_args)
                result, seen, commit = self.run_dry_run(*mutations, conn=conn)
                commit()

                dry, committed = seen[-2:]
                self.assertEqual(dry, committed)  # fields, rows, errors, warnings
                self.assertEqual(result["validation"]["errors"], [])
                self.assertEqual({w["code"] for w in result["validation"]["warnings"]}, warnings)
                for table, shown in (("public.dsr_daily_rows", result["daily"]["rows"]),
                                     ("public.dsr_rencana_isi_rows", result["rencana_isi"]["rows"])):
                    written = conn.rows[table]
                    self.assertEqual(len(written), len(shown))
                    for row, preview in zip(written, shown):
                        self.assertEqual({k: row[k] for k in preview}, preview)
                self.assertTrue(any("public.dsr_receipts" in s for s in conn.writes()))

    def test_rejected_file_is_refused_by_commit_without_writing(self):
        cases = {"meta": _set("Daily", COMPANY_CELL, None),
                 "total": _shift_total("Dari CIMB Niaga CIT", 1),
                 "vault": _set("Daily", VAULT_CELL, "VAULT TIDAK ADA"),
                 "sheet": _drop_sheet("Rencana Isi")}
        for name, mutate in cases.items():
            with self.subTest(name):
                conn = CommitFakeConn()
                result, seen, commit = self.run_dry_run(mutate, conn=conn)
                with self.assertRaises(dsr_etl.TemplateRejected) as caught:
                    commit()

                dry, committed = seen[-2:]
                self.assertEqual(dry, committed)
                self.assertTrue(result["validation"]["errors"])
                self.assertEqual([asdict(i) for i in caught.exception.issues],
                                 result["validation"]["errors"])
                self.assertEqual(conn.writes(), [])
                self.assertEqual(conn.transactions, 0)

    def test_second_commit_of_the_same_file_is_skipped(self):
        conn = CommitFakeConn()
        _, _, commit = self.run_dry_run(conn=conn)
        commit()
        first = conn.writes()

        self.assertEqual(commit(), "skipped")
        self.assertEqual(conn.writes(), first)


class VaultScopeTests(ContractTestCase):
    """Property 5 of spec vendor-user-registration (R7.1-7.3, R11.4): accepted iff the
    file's vault is in the uploader's VaultScope."""

    OWNED = ((1, VAULT, "Cabang A"), (3, "VAULT KEDUA", "Cabang B"),
             (4, "VAULT RAHASIA", "Cabang C"))

    def conn(self, scope):
        return FakeConn({**VAULTS, VENDOR: list(self.OWNED)}, scope=scope)

    def test_accepted_iff_the_vault_is_in_scope(self):
        ids = [vid for vid, _, _ in self.OWNED]
        scopes = [set(c) for n in range(len(ids) + 1) for c in combinations(ids, n)]
        for vault_id, name, _ in self.OWNED:
            self.validate(_set("Daily", VAULT_CELL, name))  # writes self.path
            for scope in scopes:
                with self.subTest(vault=name, scope=scope):
                    conn = self.conn(scope)
                    result = read_validated(self.path, VENDOR, USER, conn)

                    self.assertEqual(conn.scope_users, [USER])
                    if vault_id in scope:
                        self.assertEqual(result.errors, ())
                        self.assertEqual(result.vendor_vault_id, vault_id)
                    else:
                        code = "VAULT_OUT_OF_SCOPE" if scope else "USER_SCOPE_EMPTY"
                        self.assertEqual(_codes(result.errors), Counter({code: 1}))
                        self.assertIsNone(result.vendor_vault_id)

    def assert_message(self, result, code, shown, hidden):
        self.assertEqual(_codes(result.errors), Counter({code: 1}))
        self.assertIsNone(result.vendor_vault_id)
        message = result.errors[0].message
        for text in shown:
            self.assertIn(text, message)
        for text in hidden:
            self.assertNotIn(text, message)

    def test_out_of_scope_message_names_only_the_vault_of_the_file(self):
        result = self.validate(_set("Daily", VAULT_CELL, "VAULT KEDUA"), conn=self.conn({1}))

        self.assert_message(result, "VAULT_OUT_OF_SCOPE", shown=("VAULT KEDUA",),
                            hidden=(VAULT, "VAULT RAHASIA", "Cabang"))

    def test_empty_scope_message_names_no_vault_even_for_an_unknown_name(self):
        for value in (VAULT, "VAULT TIDAK ADA"):
            with self.subTest(value=value):
                result = self.validate(_set("Daily", VAULT_CELL, value), conn=self.conn(()))

                self.assert_message(result, "USER_SCOPE_EMPTY", shown=("Hubungi admin",),
                                    hidden=[t for _, *texts in self.OWNED for t in texts])

    def test_unknown_message_lists_only_vaults_in_scope(self):
        result = self.validate(_set("Daily", VAULT_CELL, "VAULT TIDAK ADA"), conn=self.conn({3}))

        self.assert_message(result, "VAULT_UNKNOWN", shown=("VAULT KEDUA",),
                            hidden=(VAULT, "VAULT RAHASIA", "VAULT LAIN"))

    def test_ambiguous_message_lists_only_branches_in_scope(self):
        conn = FakeConn({VENDOR: [(1, VAULT, "Cabang A"), (2, VAULT, "Cabang Rahasia")]},
                        scope={1})

        self.assert_message(self.validate(conn=conn), "VAULT_AMBIGUOUS",
                            shown=("Cabang A",), hidden=("Cabang Rahasia",))


class VaultScopeUploadTests(DryRunFixture):
    """Property 5 on both upload paths (R7.1-7.3, R7.5)."""

    def assert_refused(self, code, conn, **dry_run):
        result, _, commit = self.run_dry_run(conn=conn, **dry_run)
        self.assertEqual([e["code"] for e in result["validation"]["errors"]], [code])
        with self.assertRaises(dsr_etl.TemplateRejected) as caught:
            commit()
        self.assertEqual([i.code for i in caught.exception.issues], [code])
        self.assertEqual((conn.writes(), conn.transactions), ([], 0))

    def test_in_scope_commit_stores_the_vault_id_and_stays_idempotent(self):
        conn = CommitFakeConn(scope={1})
        _, _, commit = self.run_dry_run(conn=conn)
        commit()
        first = conn.writes()

        self.assertEqual(conn.upload_params[-1], 1)  # vendor_vault_id, last INSERT param
        self.assertEqual(conn.scope_users, [USER, USER])  # dry-run and commit both check
        self.assertEqual(commit(), "skipped")
        self.assertEqual(conn.writes(), first)

    def test_out_of_scope_is_refused_by_dry_run_and_commit(self):
        self.assert_refused("VAULT_OUT_OF_SCOPE", CommitFakeConn(scope={99}))

    def test_empty_scope_is_refused_by_dry_run_and_commit(self):
        self.assert_refused("USER_SCOPE_EMPTY", CommitFakeConn(scope=()))

    def test_filename_without_uploader_id_counts_as_empty_scope(self):
        conn = CommitFakeConn()
        self.assert_refused("USER_SCOPE_EMPTY", conn, filename="CONTOH__dsr.xlsx")
        self.assertEqual(conn.scope_users, [])

    def test_commit_rechecks_a_scope_revoked_after_the_dry_run(self):
        conn = CommitFakeConn()
        result, _, commit = self.run_dry_run(conn=conn)
        self.assertEqual(result["validation"]["errors"], [])
        conn.scope = {99}

        with self.assertRaises(dsr_etl.TemplateRejected) as caught:
            commit()
        self.assertEqual([i.code for i in caught.exception.issues], ["VAULT_OUT_OF_SCOPE"])
        self.assertEqual((conn.writes(), conn.transactions), ([], 0))


class OldFormatTests(unittest.TestCase):
    """Property 8: the pre-template vendor files are always rejected."""

    def test_old_sample_files_are_rejected(self):
        for pattern in ("*TAG JAKARTA*.xls", "*BIJAK JAKARTA*.xlsx"):
            with self.subTest(pattern=pattern):
                path = next(iter(sorted(SAMPLES.glob(pattern))), None)
                if path is None:
                    self.skipTest(f"sample file {pattern} not present")

                result = read_validated(path, VENDOR, USER, FakeConn())

                self.assertTrue(result.errors)


if __name__ == "__main__":
    unittest.main()
