#!/usr/bin/env python3
"""scan_sql_injection.registry_diff 的 glob 感知比对回归（CODE-003）。

旧实现用文件路径精确集合相减，registry 中
``internal/infra/mysql/*/sql.go`` 这一条 glob 登记无法匹配任何文件，
导致整族 mysql sql.go 被误报为"未注册扫描文件"（87 vs 37 的差异来源）。
"""

from __future__ import annotations

import importlib.util
import io
import unittest
from contextlib import redirect_stdout
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SCRIPT = ROOT / "scripts" / "scan_sql_injection.py"

_spec = importlib.util.spec_from_file_location("scan_sql_injection", SCRIPT)
assert _spec and _spec.loader
scanner = importlib.util.module_from_spec(_spec)
with redirect_stdout(io.StringIO()):
    _spec.loader.exec_module(scanner)


class RegistryDiffTests(unittest.TestCase):
    def test_glob_entry_covers_whole_family(self) -> None:
        entries = [{"file": "internal/infra/mysql/*/sql.go"}]
        scan_files = {
            "internal/infra/mysql/users/sql.go",
            "internal/infra/mysql/orders/sql.go",
        }
        new_points, missing_exact, unmatched_globs = scanner.registry_diff(scan_files, entries)
        self.assertEqual([], new_points)
        self.assertEqual([], missing_exact)
        self.assertEqual([], unmatched_globs)

    def test_exact_entry_still_required_and_reported_when_absent(self) -> None:
        entries = [{"file": "internal/infra/postgres/records/repository.go"}]
        new_points, missing_exact, unmatched_globs = scanner.registry_diff(set(), entries)
        self.assertEqual([], new_points)
        self.assertEqual(["internal/infra/postgres/records/repository.go"], missing_exact)
        self.assertEqual([], unmatched_globs)

    def test_unregistered_and_unmatched_glob_reported_separately(self) -> None:
        entries = [{"file": "internal/infra/mysql/*/sql.go"}]
        scan_files = {"internal/app/roles/delete_role.go"}
        new_points, missing_exact, unmatched_globs = scanner.registry_diff(scan_files, entries)
        self.assertEqual(["internal/app/roles/delete_role.go"], new_points)
        self.assertEqual([], missing_exact)
        self.assertEqual(["internal/infra/mysql/*/sql.go"], unmatched_globs)

    def test_real_registry_mysql_family_no_longer_floods_diff(self) -> None:
        import json

        registry = json.loads(
            (ROOT / "contracts" / "security" / "sql-injection-registry.json").read_text(
                encoding="utf-8"
            )
        )
        scan_files = {
            "internal/infra/mysql/users/sql.go",
            "internal/infra/mysql/payments/sql.go",
        }
        new_points, _, _ = scanner.registry_diff(scan_files, registry["entries"])
        self.assertEqual([], new_points)


if __name__ == "__main__":
    unittest.main()
