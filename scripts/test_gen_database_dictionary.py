#!/usr/bin/env python3
"""gen_database_dictionary.py 的 unittest 覆盖；不连接数据库、不写真实仓库产物。"""
from __future__ import annotations

import contextlib
import io
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

SCRIPT_DIR = Path(__file__).resolve().parent
REPO_ROOT = SCRIPT_DIR.parent
sys.path.insert(0, str(SCRIPT_DIR))

import gen_database_dictionary as dictionary  # noqa: E402


def column(name: str, logical_type: str = "UUID", **values: object) -> dict:
    result = {"name": name, "type": logical_type}
    result.update(values)
    return result


def table(name: str, source: str = "20_identity.yaml", **values: object) -> dict:
    short = name.split(".")[-1]
    result = {
        "table_name": f"guliangiam.{short}" if "." not in name else name,
        "_source": source,
        "pk": "id",
        "columns": [column("id", nullable=False)],
    }
    result.update(values)
    return result


def implicit_created_at() -> dict:
    return column(
        "created_at",
        "TIMESTAMPTZ",
        nullable=False,
        default="now()",
        comment="created",
        _dictionary_implicit=True,
    )


class RenderDictionaryTests(unittest.TestCase):
    def test_two_domains_implicit_composite_pk_indexes_constraints_and_fk(self) -> None:
        organization = table(
            "organizations",
            source="10_tenant.yaml",
            comment="Tenant",
            columns=[column("id", nullable=False), implicit_created_at()],
        )
        users = table(
            "users",
            comment="User registry",
            soft_delete=True,
            revision=True,
            rls=True,
            rls_force=True,
            rls_predicate="organization_id = current_org()",
            partition_by={"column": "created_at", "granularity": "month"},
            columns=[
                column("id", nullable=False, comment="PK"),
                column("organization_id", nullable=False),
                column("deleted_at", "TIMESTAMPTZ", nullable=True),
                implicit_created_at(),
            ],
            indexes=[
                {
                    "name": "idx_users_org",
                    "columns": ["organization_id", "created_at DESC"],
                    "unique": True,
                    "using": "btree",
                    "predicate": "deleted_at IS NULL",
                },
            ],
            constraints=[
                {
                    "name": "uq_users_org_id",
                    "type": "unique_partial",
                    "columns": ["organization_id", "id"],
                    "predicate": "deleted_at IS NULL",
                },
                {
                    "name": "ck_users_org",
                    "type": "check",
                    "expr": "organization_id IS NOT NULL",
                },
            ],
            fk_constraints=[
                {
                    "name": "fk_users_org",
                    "columns": ["organization_id"],
                    "ref_table": "guliangiam.organizations",
                    "ref_columns": ["id"],
                    "on_delete": "CASCADE",
                    "on_update": "RESTRICT",
                },
            ],
        )
        membership = table(
            "memberships",
            pk=["organization_id", "user_id"],
            columns=[
                column("organization_id", nullable=False),
                column("user_id", nullable=False),
                implicit_created_at(),
            ],
            indexes=[],
            constraints=[],
            fk_constraints=[],
        )
        lifecycle = {
            "users": [("soft_delete_operational", {"retention_days": 30})],
        }
        references = {
            ("users", "organization_id"): [{"kind": "tenant"}],
        }

        documents = dictionary.render_documents(
            [users, membership, organization],
            infra={"schema": "guliangiam"},
            lifecycle=lifecycle,
            references=references,
        )

        self.assertEqual(["identity", "tenant"], list(documents))
        identity = documents["identity"]
        tenant = documents["tenant"]
        self.assertLess(identity.index("## guliangiam.memberships"), identity.index("## guliangiam.users"))
        self.assertIn("禁止手工修改", identity)
        self.assertIn("20_identity.yaml", identity)
        self.assertIn("heap", identity)
        self.assertIn("utf8mb4_unicode_ci", identity)
        self.assertIn("待真实实例核验", identity)
        self.assertIn("organizations", tenant)

        self.assertIn("PK", identity)
        self.assertIn("organization_id, user_id", identity)
        self.assertIn("软删除", identity)
        self.assertIn("revision", identity)
        self.assertIn("FORCE", identity)
        self.assertIn("RANGE(created_at)", identity)
        self.assertIn("soft_delete_operational", identity)
        self.assertIn("retention_days=30", identity)

        self.assertIn("idx_users_org", identity)
        self.assertIn("organization_id, created_at DESC", identity)
        self.assertIn("btree", identity)
        self.assertIn("deleted_at IS NULL", identity)
        self.assertIn("uq_users_org_id", identity)
        self.assertIn("unique_partial", identity)
        self.assertIn("ck_users_org", identity)
        self.assertIn("organization_id IS NOT NULL", identity)
        self.assertIn("fk_users_org", identity)
        self.assertIn("guliangiam.organizations", identity)
        self.assertIn("CASCADE", identity)
        self.assertIn("RESTRICT", identity)

        # created_at 是加载器补列，应标记为隐式；普通 id 不是。
        created_row = next(line for line in identity.splitlines() if line.startswith("| created_at |"))
        id_row = next(line for line in identity.splitlines() if line.startswith("| id |"))
        self.assertTrue(created_row.endswith("| 是 | — |") or "| 是 |" in created_row)
        self.assertIn("| 否 |", id_row)
        self.assertIn("逻辑引用：tenant", identity)
        self.assertIn("CHAR(36)", identity)
        self.assertIn("TIMESTAMPTZ", identity)

    def test_markdown_cell_escapes_pipe_and_newlines_in_defaults_and_expressions(self) -> None:
        tricky_default = "'a|b'\n|| 'c'"
        tricky_comment = "first line\nsecond | line"
        tricky_expr = "a = 'x|y'\nAND b IS NOT NULL"
        tricky_predicate = "deleted_at\nIS NULL | enabled"
        tricky = table(
            "tricky",
            columns=[
                column(
                    "id",
                    "TEXT",
                    nullable=False,
                    default=tricky_default,
                    comment=tricky_comment,
                ),
            ],
            indexes=[{
                "name": "idx_tricky",
                "columns": ["id"],
                "predicate": tricky_predicate,
            }],
            constraints=[{
                "name": "ck_tricky",
                "type": "check",
                "expr": tricky_expr,
                "predicate": tricky_predicate,
            }],
        )

        markdown = dictionary.render_documents([tricky])["identity"]

        self.assertIn(r"'a\|b'<br>\|\| 'c'", markdown)
        self.assertIn("first line<br>second \\| line", markdown)
        self.assertIn(r"a = 'x\|y'<br>AND b IS NOT NULL", markdown)
        self.assertIn(r"deleted_at<br>IS NULL \| enabled", markdown)
        self.assertNotIn("'a|b'\n", markdown)

    def test_empty_collections_keep_all_sections(self) -> None:
        empty = table(
            "empty",
            columns=[column("id", nullable=False), implicit_created_at()],
        )

        markdown = dictionary.render_documents([empty])["identity"]

        for heading in ("### 字段", "### 索引", "### 约束", "### 外键"):
            self.assertIn(heading, markdown)
        for section in ("### 索引", "### 约束", "### 外键"):
            body = markdown.split(section, 1)[1].split("###", 1)[0]
            self.assertIn("\n无\n", body)

    def test_deterministic_domain_table_and_named_item_sorting(self) -> None:
        zebra = table("zebra", source="20_identity.yaml")
        alpha = table(
            "alpha",
            source="10_tenant.yaml",
            indexes=[
                {"name": "idx_z", "columns": ["id"]},
                {"name": "idx_a", "columns": ["id"]},
            ],
            constraints=[
                {"name": "ck_z", "type": "check", "expr": "z"},
                {"name": "ck_a", "type": "check", "expr": "a"},
            ],
            fk_constraints=[
                {"name": "fk_z", "column": "id", "ref_table": "guliangiam.zebra"},
                {"name": "fk_a", "column": "id", "ref_table": "guliangiam.zebra"},
            ],
        )
        beta = table("beta", source="10_tenant.yaml")

        first = dictionary.render_documents([zebra, alpha, beta])
        second = dictionary.render_documents([beta, zebra, alpha])

        self.assertEqual(first, second)
        self.assertEqual(["identity", "tenant"], list(first))
        tenant = first["tenant"]
        self.assertLess(tenant.index("## guliangiam.alpha"), tenant.index("## guliangiam.beta"))
        self.assertLess(tenant.index("idx_a"), tenant.index("idx_z"))
        self.assertLess(tenant.index("ck_a"), tenant.index("ck_z"))
        self.assertLess(tenant.index("fk_a"), tenant.index("fk_z"))

    def test_missing_or_malformed_optional_registries_are_tolerated(self) -> None:
        with tempfile.TemporaryDirectory() as temp_dir:
            root = Path(temp_dir)
            registries = root / "contracts/registries"
            registries.mkdir(parents=True)
            (registries / "lifecycle.yaml").write_text("tables: []\n", encoding="utf-8")
            (registries / "referential-integrity.yaml").write_text(
                "logical_references:\n  - table: sessions\n", encoding="utf-8"
            )

            lifecycle = dictionary.load_lifecycle(root)
            references = dictionary.load_logical_references(root)

        self.assertEqual({}, lifecycle)
        self.assertEqual({}, references)
        markdown = dictionary.render_documents(
            [table("sessions", columns=[column("id"), column("actor_id", "UUID")])],
            lifecycle=lifecycle,
            references=references,
        )["identity"]
        self.assertIn("### 外键", markdown)

    def test_registry_applies_to_and_logical_column_annotation(self) -> None:
        with tempfile.TemporaryDirectory() as temp_dir:
            root = Path(temp_dir)
            registries = root / "contracts/registries"
            registries.mkdir(parents=True)
            (registries / "lifecycle.yaml").write_text(
                "tables:\n"
                "  tokens:\n"
                "    applies_to: [sessions]\n"
                "    ttl: 30d\n"
                "    expiry_column: expires_at\n",
                encoding="utf-8",
            )
            (registries / "referential-integrity.yaml").write_text(
                "logical_references:\n"
                "  - {table: sessions, column: actor_id, kind: polymorphic}\n",
                encoding="utf-8",
            )

            lifecycle = dictionary.load_lifecycle(root)
            references = dictionary.load_logical_references(root)

        markdown = dictionary.render_documents(
            [table("sessions", columns=[column("expires_at"), column("actor_id")])],
            lifecycle=lifecycle,
            references=references,
        )["identity"]
        self.assertIn("tokens（ttl=30d）", markdown)
        self.assertIn("生命周期过期列：tokens", markdown)
        self.assertIn("逻辑引用：polymorphic", markdown)


class CliTests(unittest.TestCase):
    def setUp(self) -> None:
        self.temp = tempfile.TemporaryDirectory()
        self.root = Path(self.temp.name)
        self.documents = {"identity": "# identity\n", "tenant": "# tenant\n"}

    def tearDown(self) -> None:
        self.temp.cleanup()

    def run_cli(self, *args: str) -> tuple[int, str, str]:
        stdout = io.StringIO()
        stderr = io.StringIO()
        with contextlib.redirect_stdout(stdout), contextlib.redirect_stderr(stderr):
            rc = dictionary.main(["--root", str(self.root), *args])
        return rc, stdout.getvalue(), stderr.getvalue()

    def test_check_missing_consistent_and_drifted(self) -> None:
        output = self.root / "docs/generated/database"
        with mock.patch.object(dictionary, "collect_documents", return_value=(self.documents, 3)):
            rc, _, stderr = self.run_cli("--check")
            self.assertEqual(1, rc)
            self.assertIn(str(output / "identity.md"), stderr)
            self.assertIn(str(output / "tenant.md"), stderr)
            self.assertFalse(output.exists())

            rc, stdout, _ = self.run_cli()
            self.assertEqual(0, rc)
            self.assertIn("2 个", stdout)
            self.assertIn("3 张表", stdout)
            self.assertEqual("# identity\n", (output / "identity.md").read_text(encoding="utf-8"))

            rc, stdout, _ = self.run_cli("--check")
            self.assertEqual(0, rc)
            self.assertIn("零差异", stdout)

            (output / "tenant.md").write_text("drift\n", encoding="utf-8")
            rc, _, stderr = self.run_cli("--check")
            self.assertEqual(1, rc)
            self.assertIn(str(output / "tenant.md"), stderr)
            self.assertIn("不一致", stderr)

    def test_explicit_output_and_bad_schema_input_returns_one(self) -> None:
        custom_output = self.root / "tmp-dictionary"
        with mock.patch.object(dictionary, "collect_documents", return_value=(self.documents, 2)):
            rc, _, _ = self.run_cli("--output", "tmp-dictionary")
            self.assertEqual(0, rc)
            self.assertTrue((custom_output / "identity.md").is_file())

        schema_dir = self.root / "contracts/schema"
        schema_dir.mkdir(parents=True)
        (schema_dir / "20_bad.yaml").write_text(
            "table_name: guliangiam.bad\npk: id\ncolumns:\n  - {name: id}\n",
            encoding="utf-8",
        )
        rc, _, stderr = self.run_cli("--check")
        self.assertEqual(1, rc)
        self.assertIn("无法生成数据库字典", stderr)
        self.assertIn("缺少 type", stderr)

    def test_malformed_yaml_returns_one(self) -> None:
        schema_dir = self.root / "contracts/schema"
        schema_dir.mkdir(parents=True)
        (schema_dir / "20_bad.yaml").write_text("columns: [unterminated\n", encoding="utf-8")

        rc, _, stderr = self.run_cli()

        self.assertEqual(1, rc)
        self.assertIn("Schema YAML 解析失败", stderr)


class RootLoadingAndSmokeTests(unittest.TestCase):
    def test_collect_documents_uses_root_and_marks_implicit_columns(self) -> None:
        with tempfile.TemporaryDirectory() as temp_dir:
            root = Path(temp_dir)
            schema_dir = root / "contracts/schema"
            schema_dir.mkdir(parents=True)
            (schema_dir / "10_tenant.yaml").write_text(
                "table_name: guliangiam.organizations\n"
                "pk: id\n"
                "columns:\n"
                "  - {name: id, type: UUID, nullable: false}\n"
                "soft_delete: true\n",
                encoding="utf-8",
            )
            (schema_dir / "00_infra.yaml").write_text("schema: guliangiam\n", encoding="utf-8")

            documents, count = dictionary.collect_documents(root)

        self.assertEqual(1, count)
        markdown = documents["tenant"]
        self.assertIn("| created_at |", markdown)
        self.assertIn("| deleted_at |", markdown)
        self.assertIn("| updated_at |", markdown)
        created_row = next(line for line in markdown.splitlines() if line.startswith("| created_at |"))
        self.assertIn("| 是 |", created_row)

    @unittest.skipUnless((REPO_ROOT / "contracts/schema").is_dir(), "真实仓库 Schema 不存在")
    def test_real_repository_smoke_reads_only(self) -> None:
        documents, count = dictionary.collect_documents(REPO_ROOT)
        self.assertGreater(count, 0)
        self.assertTrue(documents)
        self.assertTrue(all(content.endswith("\n") for content in documents.values()))
        self.assertIn("tenant", documents)


if __name__ == "__main__":
    unittest.main(verbosity=2)
