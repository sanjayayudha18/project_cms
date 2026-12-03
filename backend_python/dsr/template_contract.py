"""Contract of the universal one-vault DSR template (spec dsr-universal-template).

Single source of truth for row labels and headers, shared by the template generator
(make_template.py) and the validator.
"""
from __future__ import annotations

from dataclasses import dataclass
from datetime import date
from decimal import Decimal
from pathlib import Path
from typing import Any

import pandas as pd

# Header fields (parser keys) that must not be empty.
REQUIRED_META: tuple[str, ...] = ("company", "report_date", "vault")

# Daily rows that must appear exactly once: (section, flow, label).
DAILY_LINES: tuple[tuple[str, str, str], ...] = (
    ("d0", "saldo_awal", "SALDO AWAL"),
    ("d0", "penerimaan", "Dari Rekonsiliasi Cartridge ATM dan CRM"),
    ("d0", "penerimaan", "Hasil bongkaran CDM"),
    ("d0", "penerimaan", "Uang nyangkut CRM"),
    ("d0", "penerimaan", "Dari CIMB Niaga CIT"),
    ("d0", "penerimaan", "Penyelesaian Klaim Nasabah"),
    ("d0", "penerimaan", "Penyelesaian Klaim Selisih Kurang Fisik"),
    ("d0", "pengeluaran", "Untuk Cartridge Replenishment ATM & CRM"),
    ("d0", "pengeluaran", "Setoran Ke Cash Management"),
    ("d1", "penerimaan", "Dari Batal Replenishment"),
    ("d1", "pengeluaran", "Untuk Cartridge Replenishment"),
    ("d1", "pengeluaran", "Untuk Kas Cadangan"),
    ("d1", "pengeluaran", "Untuk Lain-lain"),
    ("d1", "status_cadangan", "Kondisi Layak Edar"),
    ("d1", "status_cadangan", "Kondisi Rusak & Tidak Layak Edar"),
)

# Column headers of sheet 'Rencana Isi', in column order.
RENCANA_HEADERS: tuple[str, ...] = (
    "ATM ID",
    "Lokasi ATM",
    "50/100",
    "Jumlah Isi Denom 100rb",
    "Jumlah Isi Denom 50rb",
    "Saldo Splank Pukul 08:00",
    "Keterangan",
)


@dataclass(frozen=True)
class Issue:
    """One validation finding.

    code: SHEET_MISSING, LABEL_MISSING, META_MISSING, CELL_INVALID, TOTAL_MISMATCH,
    TOTAL_ZERO, MULTI_BLOCK, VAULT_UNKNOWN, VAULT_AMBIGUOUS, USER_SCOPE_EMPTY,
    VAULT_OUT_OF_SCOPE, LABEL_DUPLICATE,
    HEADER_MISSING, FORMULA_NOT_CALCULATED, FILE_UNREADABLE, PARSE_FAILED (errors);
    VAULT_NOT_MAPPED (warning). Empty `Vault` is META_MISSING.
    message: Indonesian text naming the sheet/row/column/label.
    """

    code: str
    message: str
    sheet: str | None = None
    row: int | None = None
    column: str | None = None


@dataclass(frozen=True)
class Validated:
    """Parse result plus findings; errors block commit, warnings do not."""

    daily_fields: dict[str, Any]
    daily_rows: list[dict[str, Any]]  # totals normalised, location = canonical vault_name
    daily_error_count: int
    plan_date: date | None
    rencana_rows: list[dict[str, Any]]
    errors: tuple[Issue, ...]
    warnings: tuple[Issue, ...]
    vendor_vault_id: int | None = None  # matched in-scope vault (spec vendor-user-registration R7)


def _etl():
    # Lazy import: dsr_etl will import this module (task 4.1); run either from
    # backend_python/ (package `dsr`) or from dsr/ (unittest discover -s dsr).
    try:
        from dsr import dsr_etl
    except ImportError:
        import dsr_etl
    return dsr_etl


def read_validated(path: Path, vendor_id: int, user_id: int | None, conn) -> Validated:
    """Parse a DSR file against the universal template contract, collecting every
    finding instead of stopping at the first (R4.1, R4.6). Same rules for every
    vendor: no per-vendor branch (R5.2). `vendor_id`/`user_id`/`conn` feed the vault
    checks; `user_id` (uploader, from the staged filename) limits the vault to the
    user's `user_vault_scope` (spec vendor-user-registration R7).
    """
    etl = _etl()
    errors: list[Issue] = []
    warnings: list[Issue] = []
    daily_fields: dict[str, Any] = {}
    daily_rows: list[dict[str, Any]] = []
    daily_error_count = 0
    plan_date: date | None = None
    rencana_rows: list[dict[str, Any]] = []
    vault_id: int | None = None

    engine = "xlrd" if path.suffix.lower() == ".xls" else None
    try:
        with pd.ExcelFile(path, engine=engine) as book:
            sheet_names = set(book.sheet_names)
    except Exception as exc:  # unreadable/corrupt workbook: report, don't raise
        errors.append(Issue("FILE_UNREADABLE", f"Berkas tidak dapat dibaca sebagai Excel: {exc}"))
        return Validated(daily_fields, daily_rows, daily_error_count, plan_date,
                         rencana_rows, tuple(errors), tuple(warnings))

    for sheet in (etl.DAILY_SHEET, etl.RENCANA_SHEET):
        if sheet not in sheet_names:
            errors.append(Issue("SHEET_MISSING", f"Sheet '{sheet}' tidak ditemukan.", sheet=sheet))

    daily_grid = rencana_grid = None
    if etl.DAILY_SHEET in sheet_names:
        try:
            daily_fields, daily_rows, daily_error_count = etl.read_daily_rows(path)
            daily_grid = pd.read_excel(path, sheet_name=etl.DAILY_SHEET, header=None, engine=engine)
        except Exception as exc:  # parser failure becomes an Issue (design step 2)
            errors.append(Issue("PARSE_FAILED", f"Sheet '{etl.DAILY_SHEET}' gagal dibaca: {exc}",
                                sheet=etl.DAILY_SHEET))

    if etl.RENCANA_SHEET in sheet_names:
        try:
            plan_date, rencana_rows = etl.read_rencana_isi_rows(path)
            rencana_grid = pd.read_excel(path, sheet_name=etl.RENCANA_SHEET, header=None,
                                         engine=engine)
        except Exception as exc:
            errors.append(Issue("PARSE_FAILED", f"Sheet '{etl.RENCANA_SHEET}' gagal dibaca: {exc}",
                                sheet=etl.RENCANA_SHEET))

    if daily_grid is not None:  # steps 3-6, 9: only on a Daily sheet the parser could read
        errors.extend(_check_blocks(etl, daily_grid))
        errors.extend(_check_meta(daily_fields))
        errors.extend(_check_labels(daily_rows))
        vault_errors, vault_warnings, canonical, vault_id = _check_vault(
            daily_fields, vendor_id, user_id, conn)
        errors.extend(vault_errors)
        warnings.extend(vault_warnings)
        amount_errors, amount_warnings, daily_rows = _check_amounts(etl, daily_grid, daily_rows, path)
        errors.extend(amount_errors)
        warnings.extend(amount_warnings)
        if canonical is not None:  # R6.3: location = canonical vault_name (new dicts, no mutation)
            daily_rows = [{**row, "location": canonical} for row in daily_rows]

    if rencana_grid is not None:
        errors.extend(_check_rencana(etl, rencana_grid, plan_date))

    return Validated(daily_fields, daily_rows, daily_error_count, plan_date,
                     rencana_rows, tuple(errors), tuple(warnings), vault_id)


_META_LABELS = {"company": "Company", "report_date": "Tanggal", "vault": "Vault"}

_VAULTS_SQL = """
SELECT v.id, v.vault_name, b.branch_name
FROM public.vendor_vaults v
JOIN public.vendor_branches b ON b.id = v.vendor_branch_id
WHERE b.vendor_id = %s AND v.is_active AND b.is_active
"""

_SCOPE_SQL = "SELECT vendor_vault_id FROM public.user_vault_scope(%s)"

_MAPPED_SQL = """
SELECT 1 FROM public.dsr_location_vault_maps
WHERE vendor_id = %s AND is_active AND lower(dsr_location) = lower(%s)
LIMIT 1
"""


def _norm(text: Any) -> str:
    """Case- and whitespace-insensitive form used to compare labels and names."""
    return " ".join(str(text).split()).lower()


def _check_blocks(etl, grid: pd.DataFrame) -> list[Issue]:
    """R6.2: one vault per file = exactly one denomination block."""
    blocks = len(etl._find_deno_header_rows(grid))
    if blocks <= 1:
        return []
    return [Issue("MULTI_BLOCK",
                  f"Sheet 'Daily' memuat {blocks} blok saldo; satu file hanya untuk satu vault. "
                  "Unggah satu file per vault memakai template resmi.", sheet="Daily")]


def _check_meta(fields: dict[str, Any]) -> list[Issue]:
    """R4.3, R6.3: Company, Tanggal and Vault must be filled (an unparseable date counts as empty)."""
    return [Issue("META_MISSING", f"Field '{_META_LABELS[key]}' di header sheet 'Daily' kosong.",
                  sheet="Daily", column=_META_LABELS[key])
            for key in REQUIRED_META
            if fields.get(key) is None or not str(fields.get(key)).strip()]


def _check_labels(rows: list[dict[str, Any]]) -> list[Issue]:
    """R4.2: every DAILY_LINES row appears exactly once."""
    counts: dict[tuple[str, str, str], int] = {}
    for row in rows:
        key = (row.get("section"), row.get("flow"), _norm(row.get("line_label") or ""))
        counts[key] = counts.get(key, 0) + 1
    issues: list[Issue] = []
    for section, flow, label in DAILY_LINES:
        n = counts.get((section, flow, _norm(label)), 0)
        if n == 0:
            issues.append(Issue("LABEL_MISSING",
                                f"Baris wajib '{label}' ({section.upper()}, {flow}) tidak ditemukan "
                                "di sheet 'Daily'.", sheet="Daily"))
        elif n > 1:
            issues.append(Issue("LABEL_DUPLICATE",
                                f"Baris wajib '{label}' ({section.upper()}, {flow}) muncul {n} kali "
                                "di sheet 'Daily'; harus tepat satu kali.", sheet="Daily"))
    return issues


def _check_vault(fields: dict[str, Any], vendor_id: int, user_id: int | None, conn
                 ) -> tuple[list[Issue], list[Issue], str | None, int | None]:
    """R6.4-R6.6: match `Vault` (trim, case-insensitive) to the uploader's active vaults,
    then require it to be in the uploader's VaultScope (vendor-user-registration R7.1-7.3).
    Messages only name vaults inside that scope (R11.4). Returns (errors, warnings,
    canonical vault_name or None, vendor_vault_id or None). Empty Vault is META_MISSING."""
    value = str(fields.get("vault") or "").strip()
    if not value:
        return [], [], None, None
    where = dict(sheet="Daily", column="Vault")
    scope: set[int] = set()
    if user_id is not None:  # no uploader id (legacy 2-part filename) = empty scope
        with conn.cursor() as cur:
            cur.execute(_SCOPE_SQL, (user_id,))
            scope = {row[0] for row in cur.fetchall()}
    if not scope:
        return [Issue("USER_SCOPE_EMPTY",
                      "Akun Anda belum punya vault yang berlaku. Hubungi admin.", **where)
                ], [], None, None
    with conn.cursor() as cur:
        cur.execute(_VAULTS_SQL, (vendor_id,))
        vaults = cur.fetchall()
    in_scope = [(vid, name, branch) for vid, name, branch in vaults if vid in scope]
    matches = [(vid, name, branch) for vid, name, branch in vaults if _norm(name) == _norm(value)]
    own = [m for m in matches if m[0] in scope]
    if not matches:
        known = ", ".join(sorted({name for _, name, _ in in_scope})) or "(belum ada vault aktif)"
        return [Issue("VAULT_UNKNOWN",
                      f"Vault '{value}' tidak dikenali sebagai vault aktif milik vendor Anda. "
                      f"Vault yang terdaftar: {known}.", **where)], [], None, None
    if not own:
        return [Issue("VAULT_OUT_OF_SCOPE", f"Vault {value} bukan tugas akun Anda.", **where)
                ], [], None, None
    if len(matches) > 1:  # branches listed only for the user's own matching vaults
        branches = ", ".join(sorted(branch for _, _, branch in own))
        return [Issue("VAULT_AMBIGUOUS",
                      f"Vault '{value}' cocok dengan lebih dari satu vault aktif (cabang: {branches}). "
                      "Hubungi admin untuk mengganti nama salah satu vault.", **where)
                ], [], None, None
    vault_id, canonical, _ = own[0]
    with conn.cursor() as cur:
        cur.execute(_MAPPED_SQL, (vendor_id, canonical))
        mapped = cur.fetchone() is not None
    warnings = [] if mapped else [Issue(
        "VAULT_NOT_MAPPED",
        f"Vault '{canonical}' belum punya pemetaan lokasi DSR aktif; DSR tetap tersimpan, tetapi "
        "belum dihitung di laporan keterlambatan sampai admin membuat pemetaannya.", **where)]
    return [], warnings, canonical, vault_id


def _check_rencana(etl, grid: pd.DataFrame, plan_date: date | None) -> list[Issue]:
    """R4.2: 'Rencana Isi' carries every RENCANA_HEADERS column and a plan date."""
    sheet = etl.RENCANA_SHEET
    issues: list[Issue] = []
    if plan_date is None:
        issues.append(Issue("META_MISSING", f"Tanggal rencana di sheet '{sheet}' kosong.",
                            sheet=sheet, column="Tanggal"))
    header_row = next((r for r in range(len(grid))
                       if any("atm id" in etl._cell_text(v).lower() for v in grid.iloc[r])), None)
    found = set() if header_row is None else {_norm(etl._cell_text(v)) for v in grid.iloc[header_row]}
    for header in RENCANA_HEADERS:
        if _norm(header) not in found:
            issues.append(Issue("HEADER_MISSING",
                                f"Kolom '{header}' tidak ditemukan di sheet '{sheet}'.",
                                sheet=sheet, column=header))
    return issues


def _data_rows(etl, grid: pd.DataFrame) -> list[tuple[int, dict[int, str], int | None]]:
    """(grid row, denom columns, total column) for every data row of every block, with the
    same coordinates as the parser. Grid row r / column c = Excel row r+1 / column c+1."""
    headers = etl._find_deno_header_rows(grid)
    out = []
    for i, header_row in enumerate(headers):
        denom_col, total_col = etl._column_maps(grid, header_row)
        end = headers[i + 1] if i + 1 < len(headers) else len(grid)
        out.extend((r, denom_col, total_col) for r in range(header_row + 2, end))
    return out


class _XlsxCells:
    """Cell facts pandas cannot see on an .xlsx: error values (`#REF!` reads as NaN) and
    formulas with no stored value (written by a tool, never saved in Excel). An .xls is
    read by xlrd with stored values only, so both checks are off there."""

    def __init__(self, path: Path, sheet: str):
        self._on = path.suffix.lower() in (".xlsx", ".xlsm")
        if self._on:
            from openpyxl import load_workbook  # already a dependency (requirements.txt)
            self._formulas = load_workbook(path, data_only=False)[sheet]
            self._values = load_workbook(path, data_only=True)[sheet]

    def error_text(self, r: int, c: int) -> str | None:
        if not self._on:
            return None
        cell = self._values.cell(r + 1, c + 1)
        return str(cell.value) if cell.data_type == "e" else None

    def uncached_formula(self, r: int, c: int) -> bool:
        return (self._on and self._formulas.cell(r + 1, c + 1).data_type == "f"
                and self._values.cell(r + 1, c + 1).value is None)


def _row_matches(etl, grid_row, label: str) -> bool:
    texts = [etl._cell_text(grid_row[c]) if c < len(grid_row) else "" for c in (2, 3)]
    if label == "SALDO AWAL":
        return "SALDO AWAL" in texts[0].upper()
    return label in texts


def _check_amounts(etl, grid: pd.DataFrame, rows: list[dict[str, Any]], path: Path
                   ) -> tuple[list[Issue], list[Issue], list[dict[str, Any]]]:
    """R4.4 unreadable amount cells; R4.5/R4.9/R4.10 row totals (uncached formula checked
    first). Only the rows the parser stores are checked. Returns (errors, warnings, rows)
    with an uncalculated formula total replaced by the denomination sum (new dicts)."""
    from openpyxl.utils import get_column_letter as col_letter
    errors: list[Issue] = []
    warnings: list[Issue] = []
    data = _data_rows(etl, grid)
    cells = _XlsxCells(path, etl.DAILY_SHEET)
    out: list[dict[str, Any]] = []
    cursor = 0
    for row in rows:
        label = row.get("line_label") or ""
        hit = next((i for i in range(cursor, len(data))
                    if _row_matches(etl, grid.iloc[data[i][0]], label)), None)
        if hit is None:  # cannot locate the row: leave it to the label checks
            out.append(row)
            continue
        cursor = hit + 1
        r, denom_col, total_col = data[hit]

        bad = False
        for c in [*denom_col, *([total_col] if total_col is not None else [])]:
            value = grid.iat[r, c] if c < grid.shape[1] else None
            shown = cells.error_text(r, c)
            if shown is None and etl.cell_number(value)[1]:
                shown = etl._cell_text(value)
            if shown is not None:
                bad = True
                errors.append(Issue("CELL_INVALID",
                                    f"Sel {col_letter(c + 1)}{r + 1} (baris '{label}') di sheet "
                                    f"'Daily' berisi '{shown}', bukan angka.",
                                    sheet="Daily", row=r + 1, column=col_letter(c + 1)))
        total = row.get("line_total_idr")
        if bad or total_col is None or total is None:
            out.append(row)
            continue

        s = sum((row.get(key) or Decimal(0) for key in denom_col.values()), Decimal(0))
        ref = f"{col_letter(total_col + 1)}{r + 1}"
        where = dict(sheet="Daily", row=r + 1, column=col_letter(total_col + 1))
        if total == s:
            out.append(row)
        elif total == 0 and cells.uncached_formula(r, total_col):  # R4.9 before R4.10
            warnings.append(Issue("FORMULA_NOT_CALCULATED",
                                  f"Total baris '{label}' (sel {ref}) masih rumus yang belum "
                                  "dihitung; total diambil dari jumlah denominasi. Buka dan "
                                  "simpan file di Excel agar total terisi.", **where))
            out.append({**row, "line_total_idr": s})
        elif total == 0:
            errors.append(Issue("TOTAL_ZERO", f"Total baris '{label}' (sel {ref}) bernilai 0, "
                                f"padahal jumlah denominasi {s}.", **where))
            out.append(row)
        else:
            errors.append(Issue("TOTAL_MISMATCH", f"Total baris '{label}' (sel {ref}) = {total}, "
                                f"tidak sama dengan jumlah denominasi {s}.", **where))
            out.append(row)
    return errors, warnings, out
