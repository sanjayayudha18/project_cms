"""Generator tests for the universal DSR template (spec dsr-universal-template, Property 4)."""
import re
import tempfile
import unittest
from pathlib import Path

import openpyxl

from dsr.make_template import DENOMS, OUT, build
from dsr.template_contract import DAILY_LINES, RENCANA_HEADERS
from dsr_etl import read_daily_rows

SHEETS = ["Daily", "Rencana Isi", "Petunjuk"]


def _cells(wb) -> dict[tuple[str, str], object]:
    """Every non-empty cell value/formula, keyed by (sheet, coordinate)."""
    return {(ws.title, c.coordinate): c.value
            for ws in wb.worksheets for row in ws.iter_rows() for c in row
            if c.value is not None}


class TemplateFileTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.committed = openpyxl.load_workbook(OUT)

    def test_committed_file_matches_generator(self):
        # Compared after a save/load round trip (not bytes: xlsx metadata changes per build).
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "generated.xlsx"
            build().save(path)
            generated = openpyxl.load_workbook(path)
        self.assertEqual(self.committed.sheetnames, SHEETS)
        self.assertEqual(generated.sheetnames, SHEETS)
        self.assertEqual(_cells(self.committed), _cells(generated),
                         "template is stale: run `py -3 -m dsr.make_template` from backend_python/")

    def test_every_daily_label_appears_exactly_once(self):
        ws = self.committed["Daily"]
        texts = [c.value for row in ws.iter_rows(min_col=3, max_col=4) for c in row]
        for _, _, label in DAILY_LINES:
            with self.subTest(label=label):
                self.assertEqual(texts.count(label), 1)

    def test_rencana_headers_in_column_order(self):
        header = [c.value for c in self.committed["Rencana Isi"][3]]
        self.assertEqual(header, list(RENCANA_HEADERS))

    def test_seven_denomination_columns(self):
        header = [self.committed["Daily"].cell(10, col).value for col in range(6, 13)]
        self.assertEqual(header, [100000, 50000, 20000, 10000, 5000, 2000, 1000])
        self.assertEqual(header, DENOMS)

    def test_totals_are_formulas(self):
        ws = self.committed["Daily"]
        wanted = ("SALDO AWAL", "Subtotal Penerimaan", "Subtotal Pengeluaran",
                  "SALDO AKHIR SAMPAI PUKUL 00:00", "SALDO SEMENTARA PUKUL 09:00",
                  "TOTAL STATUS UANG CADANGAN")
        seen = set()
        for r in range(1, ws.max_row + 1):
            label = ws.cell(r, 3).value
            if label not in wanted:
                continue
            seen.add(label)
            # Column M = row total; F..L are also formulas except on the input row SALDO AWAL.
            cols = [13] if label == "SALDO AWAL" else range(6, 14)
            for col in cols:
                with self.subTest(row=r, col=col):
                    self.assertTrue(str(ws.cell(r, col).value).startswith("="))
        self.assertEqual(seen, set(wanted))

    def test_no_real_vendor_data(self):
        daily = self.committed["Daily"]
        self.assertEqual(daily["E4"].value, "PT. NAMA VENDOR")  # placeholder only
        self.assertIsNone(daily["E2"].value)  # sender
        self.assertIsNone(daily["E7"].value)  # vault
        for r in range(11, daily.max_row + 1):
            for col in range(6, 13):
                value = daily.cell(r, col).value
                # Signature labels ("Diperiksa", "( nama )") sit in these columns too.
                self.assertNotIsInstance(value, (int, float),
                                         f"prefilled amount at row {r} col {col}")
        rencana = self.committed["Rencana Isi"]
        for row in rencana.iter_rows(min_row=4, values_only=True):
            self.assertEqual([v for v in row if v is not None], [])
        for key, value in _cells(self.committed).items():
            if isinstance(value, str):
                self.assertIsNone(re.search(r"\d{7,}", value), f"account-like number at {key}")

    def test_empty_template_parses_to_contract_rows(self):
        fields, rows, error_count = read_daily_rows(OUT)
        self.assertEqual(error_count, 0)
        self.assertFalse(fields.get("vault"))
        # saldo_akhir is only emitted once the vendor fills `Vault`.
        self.assertEqual([(r["section"], r["flow"], r["line_label"]) for r in rows],
                         list(DAILY_LINES))


if __name__ == "__main__":
    unittest.main()
