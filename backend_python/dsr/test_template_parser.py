"""Property 1 of spec dsr-universal-template: amounts typed into the universal template are
parsed back as the exact same Decimal, mapped to the right (section, flow, label)."""
import random
import tempfile
import unittest
from datetime import date
from decimal import Decimal
from pathlib import Path

from dsr.dsr_etl import DENOM_VALUES, read_daily_rows
from dsr.make_template import D0, DENOMS, TOT, build
from dsr.template_contract import DAILY_LINES

SEED = 20261126
ITERATIONS = 25
KEYS = [DENOM_VALUES[d] for d in DENOMS]
AKHIR_LABEL = "SALDO AKHIR SAMPAI PUKUL 00:00"
SEMENTARA_LABEL = "SALDO SEMENTARA PUKUL 09:00"
CADANGAN_LABEL = "TOTAL STATUS UANG CADANGAN"


def _random_amounts(rng: random.Random) -> list[Decimal]:
    """One amount per denom column: whole rupiah or two decimals."""
    return [Decimal(rng.randrange(10**10)) if rng.random() < 0.5
            else Decimal(rng.randrange(10**12)).scaleb(-2)
            for _ in DENOMS]


def _row_of(ws, label: str) -> int:
    hits = [r for r in range(1, ws.max_row + 1)
            if label in (ws.cell(r, 3).value, ws.cell(r, 4).value)]
    assert len(hits) == 1, f"{label!r} found {len(hits)} times"
    return hits[0]


def _write_row(ws, label: str, amounts: list[Decimal]) -> None:
    r = _row_of(ws, label)
    for i, amount in enumerate(amounts):
        ws.cell(r, D0 + i).value = float(amount)
    ws.cell(r, TOT).value = float(sum(amounts))


def _sum_columns(lines: dict, section: str, flow: str) -> list[Decimal]:
    picked = [v for (s, f, _), v in lines.items() if (s, f) == (section, flow)]
    return [sum(col, Decimal(0)) for col in zip(*picked)]


def _fill(rng: random.Random, path: Path):
    """Write the sample template with random inputs; return the hand-computed expectations."""
    lines = {line: _random_amounts(rng) for line in DAILY_LINES}
    awal, masuk, keluar = (_sum_columns(lines, "d0", f)
                           for f in ("saldo_awal", "penerimaan", "pengeluaran"))
    akhir = [a + i - o for a, i, o in zip(awal, masuk, keluar)]
    sementara = [a + i - o for a, i, o in zip(
        akhir, _sum_columns(lines, "d1", "penerimaan"), _sum_columns(lines, "d1", "pengeluaran"))]
    cadangan = _sum_columns(lines, "d1", "status_cadangan")

    wb = build(sample=True)
    ws = wb["Daily"]
    for (_, _, label), amounts in lines.items():
        _write_row(ws, label, amounts)
    for label, amounts in ((AKHIR_LABEL, akhir), (SEMENTARA_LABEL, sementara),
                           (CADANGAN_LABEL, cadangan)):
        _write_row(ws, label, amounts)
    wb.save(path)
    return lines, akhir, sementara, cadangan


class TemplateParserPropertyTests(unittest.TestCase):
    def test_random_amounts_are_parsed_exactly(self):
        rng = random.Random(SEED)
        # saldo_akhir sits right after the last d0 line.
        akhir_key = ("d0", "saldo_akhir", AKHIR_LABEL)
        expected_keys = list(DAILY_LINES)
        expected_keys.insert(sum(s == "d0" for s, _, _ in DAILY_LINES), akhir_key)

        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "filled.xlsx"
            for iteration in range(ITERATIONS):
                with self.subTest(seed=SEED, iteration=iteration):
                    lines, akhir, sementara, cadangan = _fill(rng, path)
                    fields, rows, errors = read_daily_rows(path)

                    self.assertEqual(errors, 0)
                    keys = [(r["section"], r["flow"], r["line_label"]) for r in rows]
                    self.assertEqual(keys, expected_keys)
                    expected = {**lines, akhir_key: akhir}
                    for key, row in zip(keys, rows):
                        self.assertEqual([row[k] for k in KEYS], expected[key], key)
                        self.assertEqual(row["line_total_idr"], sum(expected[key]), key)
                        for value in (*(row[k] for k in KEYS), row["line_total_idr"]):
                            self.assertIsInstance(value, Decimal)
                    self.assertEqual(fields["saldo_akhir_0000_total_idr"], sum(akhir))
                    self.assertEqual(fields["saldo_sementara_0900_total_idr"], sum(sementara))
                    self.assertEqual(fields["status_cadangan_total_idr"], sum(cadangan))

    def test_filled_template_yields_metadata_and_hand_computed_saldo_akhir(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "sample.xlsx"
            build(sample=True).save(path)
            fields, rows, errors = read_daily_rows(path)

        self.assertEqual(errors, 0)
        self.assertEqual(fields["company"], "PT. CONTOH VENDOR")
        self.assertEqual(fields["report_date"], date(2026, 7, 15))
        self.assertEqual(fields["subject"], "Laporan saldo harian ATM")
        self.assertEqual(fields["status_date"], date(2026, 7, 16))
        self.assertEqual(fields["vault"], "VAULT CONTOH")
        akhir = [r for r in rows if r["flow"] == "saldo_akhir"]
        self.assertEqual(len(akhir), 1)
        self.assertEqual(akhir[0]["section"], "d0")
        # Sample: per denom n=1..7, awal 10000n + one receipt 2000n, no payments = 12000n.
        self.assertEqual([akhir[0][k] for k in KEYS], [Decimal(12000 * n) for n in range(1, 8)])
        self.assertEqual(akhir[0]["line_total_idr"], Decimal(336000))
        self.assertEqual(fields["saldo_akhir_0000_total_idr"], Decimal(336000))


if __name__ == "__main__":
    unittest.main()
