#!/usr/bin/env python3
"""gen_database_dictionary.py — 从声明式 Schema 生成按域拆分的数据库字典。

唯一结构事实源：contracts/schema/*.yaml。生命周期与逻辑引用只读取可选的
contracts/registries/lifecycle.yaml、referential-integrity.yaml；缺失或结构变化
不会阻止结构字典生成。本脚本不连接数据库，也不声称取得真实实例 catalog 信息。

Usage:
  python3 scripts/gen_database_dictionary.py
  python3 scripts/gen_database_dictionary.py --check
  python3 scripts/gen_database_dictionary.py --root /tmp/repo --output /tmp/dict

输出：<root>/docs/generated/database/<domain>.md
"""
from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path
from typing import Any

import yaml

sys.path.insert(0, str(Path(__file__).resolve().parent))

import schema_common  # noqa: E402
from gen_schema import (  # noqa: E402
    fk_columns,
    fk_name,
    mysql_type_of,
    pg_column_type,
    resolve_ref_columns,
)
from schema_common import (  # noqa: E402
    IMPLICIT_COLUMNS,
    load_infra,
    load_tables,
    pk_columns,
    short_name,
)

ROOT = Path(__file__).resolve().parent.parent
DEFAULT_OUTPUT = Path("docs/generated/database")
GENERATOR = "scripts/gen_database_dictionary.py"


class DictionaryError(ValueError):
    """声明式 Schema 无法安全渲染为数据字典。"""


def _as_list(value: Any) -> list[Any]:
    return value if isinstance(value, list) else []


def _records(value: Any) -> list[dict]:
    return [item for item in _as_list(value) if isinstance(item, dict)]


def _compact(value: Any) -> str:
    if isinstance(value, bool):
        return "true" if value else "false"
    if isinstance(value, (dict, list)):
        return json.dumps(value, ensure_ascii=False, sort_keys=True, default=str)
    return str(value)


def _cell(value: Any) -> str:
    """转义所有表格单元格；表达式中的换行不能破坏 Markdown 表格。"""
    if value is None:
        return "—"
    text = _compact(value)
    if text == "":
        text = '""'
    return (
        text.replace("|", "\\|")
        .replace("\r\n", "<br>")
        .replace("\r", "<br>")
        .replace("\n", "<br>")
    )


def _row(values: list[Any]) -> str:
    return "| " + " | ".join(_cell(value) for value in values) + " |"


def _table(headers: list[str], rows: list[list[Any]]) -> list[str]:
    lines = [
        _row(headers),
        "| " + " | ".join("---" for _ in headers) + " |",
    ]
    lines.extend(_row(row) for row in rows)
    return lines


def _yesno(value: Any) -> str:
    return "是" if value else "否"


def _join_names(value: Any) -> str:
    if isinstance(value, list):
        return ", ".join(str(item) for item in value)
    if value is None:
        return ""
    return str(value)


def domain_of(table: dict) -> str:
    """20_identity.yaml → identity；保留没有序号前缀的文件名。"""
    source = Path(str(table.get("_source") or "")).name
    stem = re.sub(r"\.(?:yaml|yml)$", "", source)
    domain = re.sub(r"^\d+_", "", stem)
    return domain or "unknown"


def _validate_tables(tables: Any) -> list[dict]:
    if not isinstance(tables, list):
        raise DictionaryError("load_tables() 必须返回列表")
    if not tables:
        raise DictionaryError("未加载到任何表定义")

    for index, table in enumerate(tables):
        if not isinstance(table, dict):
            raise DictionaryError(f"第 {index + 1} 个表定义不是映射")
        full_name = table.get("table_name")
        if not isinstance(full_name, str) or not full_name.strip():
            raise DictionaryError(f"第 {index + 1} 个表定义缺少 table_name")
        columns = table.get("columns")
        if not isinstance(columns, list) or not columns:
            raise DictionaryError(f"{full_name}: columns 必须是非空列表")
        for col_index, column in enumerate(columns):
            if not isinstance(column, dict):
                raise DictionaryError(f"{full_name}: 第 {col_index + 1} 个列定义不是映射")
            if not isinstance(column.get("name"), str) or not column["name"].strip():
                raise DictionaryError(f"{full_name}: 第 {col_index + 1} 个列缺少 name")
            if not isinstance(column.get("type"), str) or not column["type"].strip():
                raise DictionaryError(f"{full_name}.{column['name']}: 缺少 type")
        for collection_name in ("indexes", "constraints", "fk_constraints"):
            entries = table.get(collection_name)
            if entries is None:
                continue
            if not isinstance(entries, list):
                raise DictionaryError(f"{full_name}: {collection_name} 必须是列表")
            for entry_index, entry in enumerate(entries):
                if not isinstance(entry, dict):
                    raise DictionaryError(
                        f"{full_name}: {collection_name}[{entry_index}] 必须是映射"
                    )
    return tables


def _load_optional_yaml(path: Path) -> Any:
    try:
        with path.open("r", encoding="utf-8") as handle:
            return yaml.safe_load(handle)
    except (OSError, yaml.YAMLError):
        # 两个注册表都是可选增强信息；缺失、不可读或暂时变形不应阻断结构字典。
        return None


def load_lifecycle(root: Path) -> dict[str, list[tuple[str, dict]]]:
    data = _load_optional_yaml(root / "contracts/registries/lifecycle.yaml")
    if not isinstance(data, dict) or not isinstance(data.get("tables"), dict):
        return {}

    result: dict[str, list[tuple[str, dict]]] = {}
    for family, entry in data["tables"].items():
        if not isinstance(entry, dict):
            continue
        targets = [str(family)]
        applies_to = entry.get("applies_to")
        if isinstance(applies_to, list):
            targets.extend(str(target) for target in applies_to if target is not None)
        elif isinstance(applies_to, str):
            targets.append(applies_to)
        for target in targets:
            table = short_name(target)
            result.setdefault(table, []).append((str(family), entry))
    return result


def load_logical_references(root: Path) -> dict[tuple[str, str], list[dict]]:
    data = _load_optional_yaml(root / "contracts/registries/referential-integrity.yaml")
    if not isinstance(data, dict):
        return {}
    result: dict[tuple[str, str], list[dict]] = {}
    for ref in _records(data.get("logical_references")):
        table = ref.get("table")
        column = ref.get("column")
        if not isinstance(table, str) or not isinstance(column, str):
            continue
        result.setdefault((short_name(table), column), []).append(ref)
    return result


def _lifecycle_table_note(entries: list[tuple[str, dict]]) -> str:
    if not entries:
        return "—"
    details = []
    retention_keys = (
        "retention_days",
        "retention",
        "ttl",
        "succeeded_retention_days",
        "dead_letter_retention_days",
    )
    for family, entry in entries:
        detail = ""
        for key in retention_keys:
            value = entry.get(key)
            if value is not None and not isinstance(value, (dict, list)):
                detail = f"{key}={_compact(value)}"
                break
        details.append(f"{family}（{detail}）" if detail else family)
    return "; ".join(details)


def _column_registry_note(
    table: dict,
    column: dict,
    lifecycle: dict[str, list[tuple[str, dict]]],
    references: dict[tuple[str, str], list[dict]],
) -> str:
    table_name = short_name(str(table["table_name"]))
    column_name = str(column["name"])
    notes: list[str] = []

    for family, entry in lifecycle.get(table_name, []):
        if entry.get("expiry_column") == column_name:
            notes.append(f"生命周期过期列：{family}")

    for ref in references.get((table_name, column_name), []):
        kind = ref.get("kind") or "已登记"
        notes.append(f"逻辑引用：{kind}")

    return "; ".join(notes)


def _partition_note(table: dict) -> str:
    partition = table.get("partition_by")
    if not partition:
        return "无"
    if isinstance(partition, dict):
        column = partition.get("column")
        granularity = partition.get("granularity")
        if column and granularity:
            return f"RANGE({column})；granularity={granularity}"
    return _compact(partition)


def _rls_note(table: dict) -> str:
    enabled = bool(table.get("rls") or table.get("rls_force"))
    notes = [_yesno(enabled)]
    if table.get("rls_force"):
        notes.append("FORCE")
    if table.get("rls_predicate"):
        notes.append(f"谓词：{table['rls_predicate']}")
    return "；".join(notes)


def _sorted_named(items: list[dict], expression_key: str = "expr") -> list[dict]:
    def key(item: dict) -> str:
        identity = item.get("name", "")
        payload = item.get("columns", item.get(expression_key, ""))
        return f"{identity}\0{_compact(payload)}"

    return sorted(items, key=key)


def _implicit(column: dict) -> str:
    if "_dictionary_implicit" in column:
        return _yesno(column["_dictionary_implicit"])
    # 直接调用渲染函数（或 mock load_tables）时按共享隐式列集合识别。
    return _yesno(column.get("name") in IMPLICIT_COLUMNS)


def render_table(
    table: dict,
    tables_by_short: dict[str, dict],
    lifecycle: dict[str, list[tuple[str, dict]]],
    references: dict[tuple[str, str], list[dict]],
) -> list[str]:
    full_name = str(table["table_name"])
    short = short_name(full_name)
    lines = [f"## {full_name}", ""]

    summary = [
        ["表名", full_name],
        ["注释", table.get("comment") or "—"],
        ["PK", _join_names(pk_columns(table)) or "无"],
        ["软删除", _yesno(table.get("soft_delete"))],
        ["revision", _yesno(table.get("revision"))],
        ["RLS", _rls_note(table)],
        ["partition", _partition_note(table)],
        ["生命周期登记", _lifecycle_table_note(lifecycle.get(short, []))],
    ]
    lines.extend(_table(["属性", "值"], summary))
    lines.append("")

    lines.extend(["### 字段", ""])
    columns = _records(table.get("columns"))
    if columns:
        rows = []
        for column in columns:
            rows.append([
                column.get("name", ""),
                column.get("type", ""),
                pg_column_type(column),
                mysql_type_of(str(column["type"])),
                _yesno(column.get("nullable", True)),
                column.get("default"),
                column.get("comment") or "—",
                _implicit(column),
                _column_registry_note(table, column, lifecycle, references) or "—",
            ])
        lines.extend(_table(
            ["列", "逻辑类型", "PG 类型", "MySQL 类型", "可空", "默认值", "说明", "是否隐式", "登记标注"],
            rows,
        ))
    else:
        lines.append("无")
    lines.append("")

    lines.extend(["### 索引", ""])
    indexes = _sorted_named(_records(table.get("indexes")))
    if indexes:
        rows = [
            [
                index.get("name", ""),
                _join_names(index.get("columns")),
                _yesno(index.get("unique")),
                index.get("using") or "—",
                index.get("predicate") or "—",
            ]
            for index in indexes
        ]
        lines.extend(_table(["名", "列", "唯一", "using", "predicate"], rows))
    else:
        lines.append("无")
    lines.append("")

    lines.extend(["### 约束", ""])
    constraints = _sorted_named(_records(table.get("constraints")))
    if constraints:
        rows = []
        for constraint in constraints:
            expression = constraint.get("expr", constraint.get("expression"))
            columns_or_expr = _join_names(constraint.get("columns")) or expression or "—"
            rows.append([
                constraint.get("name", ""),
                constraint.get("type") or "—",
                columns_or_expr,
                constraint.get("predicate") or "—",
            ])
        lines.extend(_table(["名", "类型", "列/表达式", "predicate"], rows))
    else:
        lines.append("无")
    lines.append("")

    lines.extend(["### 外键", ""])
    foreign_keys = _sorted_named(_records(table.get("fk_constraints")))
    if foreign_keys:
        rows = []
        for foreign_key in foreign_keys:
            try:
                ref_columns = resolve_ref_columns(foreign_key, tables_by_short)
            except (KeyError, TypeError, ValueError):
                ref_columns = ["目标表 PK 未声明"]
            rows.append([
                fk_name(foreign_key, short),
                _join_names(fk_columns(foreign_key)),
                foreign_key.get("ref_table") or "—",
                _join_names(ref_columns) or "—",
                foreign_key.get("on_delete") or "—",
                foreign_key.get("on_update") or "—",
            ])
        lines.extend(_table(["名", "列", "引用", "引用列", "on_delete", "on_update"], rows))
    else:
        lines.append("无")
    lines.append("")
    return lines


def render_domain(
    domain: str,
    tables: list[dict],
    sources: list[str],
    infra: dict,
    lifecycle: dict[str, list[tuple[str, dict]]],
    references: dict[tuple[str, str], list[dict]],
    tables_by_short: dict[str, dict] | None = None,
) -> str:
    schema_name = infra.get("schema") or "guliangiam"
    source_text = ", ".join(sorted(sources)) or "contracts/schema/*.yaml"
    lines = [
        f"# 数据库字典：{domain}",
        "",
        f"> 生成器：`{GENERATOR}`；结构事实源：`contracts/schema/*.yaml`（{source_text}）。",
        "> 本文件为生成物，禁止手工修改；请修改声明式 Schema 后重新生成。",
        "",
        "## 存储说明",
        "",
        f"- PostgreSQL：schema `{schema_name}`；heap 访问方法与默认表空间须在目标实例核验，"
        "实际分区及存储参数以实例 catalog 为准。",
        "- MySQL：InnoDB；字符集 utf8mb4；排序规则 utf8mb4_unicode_ci。",
        "- KingbaseES/GaussDB：引擎、表空间、分区与兼容行为待真实实例核验。",
        "- 本页类型和结构均来自声明文件，不代表已读取实际数据库 catalog。",
        "",
    ]
    if tables_by_short is None:
        tables_by_short = {short_name(str(table["table_name"])): table for table in tables}
    for table in tables:
        lines.extend(render_table(table, tables_by_short, lifecycle, references))
    return "\n".join(lines).rstrip() + "\n"


def render_documents(
    tables: list[dict],
    infra: dict | None = None,
    lifecycle: dict[str, list[tuple[str, dict]]] | None = None,
    references: dict[tuple[str, str], list[dict]] | None = None,
) -> dict[str, str]:
    tables = _validate_tables(tables)
    infra = infra if isinstance(infra, dict) else {}
    lifecycle = lifecycle or {}
    references = references or {}

    grouped: dict[str, list[dict]] = {}
    sources: dict[str, set[str]] = {}
    for table in tables:
        domain = domain_of(table)
        grouped.setdefault(domain, []).append(table)
        source = Path(str(table.get("_source") or "")).name
        if source:
            sources.setdefault(domain, set()).add(source)

    tables_by_short = {short_name(str(table["table_name"])): table for table in tables}
    documents: dict[str, str] = {}
    for domain in sorted(grouped):
        domain_tables = sorted(grouped[domain], key=lambda item: str(item["table_name"]))
        documents[domain] = render_domain(
            domain,
            domain_tables,
            sorted(sources.get(domain, set())),
            infra,
            lifecycle,
            references,
            tables_by_short,
        )
    return documents


def collect_documents(root: Path) -> tuple[dict[str, str], int]:
    """加载 root 下的 Schema 与可选登记，并返回（域文档, 表数）。"""
    schema_dir = root / "contracts/schema"
    infra_file = schema_dir / "00_infra.yaml"
    old_schema_dir = schema_common.SCHEMA_DIR
    old_infra_file = schema_common.INFRA_FILE
    old_apply = schema_common._apply_implicit_columns

    def marked_apply(table: dict) -> None:
        explicit = {
            column.get("name")
            for column in _records(table.get("columns"))
        }
        old_apply(table)
        for column in _records(table.get("columns")):
            column["_dictionary_implicit"] = column.get("name") not in explicit

    schema_common.SCHEMA_DIR = schema_dir
    schema_common.INFRA_FILE = infra_file
    schema_common._apply_implicit_columns = marked_apply
    try:
        tables = load_tables()
        infra = load_infra()
    except yaml.YAMLError as exc:
        raise DictionaryError(f"Schema YAML 解析失败：{exc}") from exc
    except OSError as exc:
        raise DictionaryError(f"读取 Schema 失败：{exc}") from exc
    finally:
        schema_common.SCHEMA_DIR = old_schema_dir
        schema_common.INFRA_FILE = old_infra_file
        schema_common._apply_implicit_columns = old_apply

    tables = _validate_tables(tables)
    lifecycle = load_lifecycle(root)
    references = load_logical_references(root)
    documents = render_documents(tables, infra, lifecycle, references)
    return documents, len(tables)


def _resolve_root(value: str | None) -> Path:
    root = Path(value) if value else ROOT
    if not root.is_absolute():
        root = Path.cwd() / root
    return root.resolve()


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="生成按域拆分的数据库字典")
    parser.add_argument("--root", default=None, help="仓库根目录（默认：脚本上两级）")
    parser.add_argument(
        "--output",
        default=None,
        help=f"输出目录；相对路径按 --root 解析（默认：{DEFAULT_OUTPUT}）",
    )
    parser.add_argument("--check", action="store_true", help="只校验缺失/差异，不写文件")
    args = parser.parse_args(argv)

    root = _resolve_root(args.root)
    output = Path(args.output) if args.output else DEFAULT_OUTPUT
    if not output.is_absolute():
        output = root / output

    try:
        documents, table_count = collect_documents(root)
    except (DictionaryError, KeyError, TypeError, ValueError) as exc:
        print(f"FAIL: 无法生成数据库字典：{exc}", file=sys.stderr)
        return 1

    if args.check:
        problems = 0
        for domain, content in documents.items():
            path = output / f"{domain}.md"
            if not path.is_file():
                print(f"FAIL: 缺少数据库字典文件：{path}", file=sys.stderr)
                problems += 1
                continue
            try:
                actual = path.read_text(encoding="utf-8")
            except OSError as exc:
                print(f"FAIL: 无法读取数据库字典文件：{path}：{exc}", file=sys.stderr)
                problems += 1
                continue
            if actual != content:
                print(f"FAIL: 数据库字典与声明式 Schema 不一致：{path}", file=sys.stderr)
                problems += 1
        if problems:
            return 1
        print(f"PASS: 数据库字典零差异（{len(documents)} 个文件，{table_count} 张表）")
        return 0

    try:
        output.mkdir(parents=True, exist_ok=True)
        for domain, content in documents.items():
            with (output / f"{domain}.md").open("w", encoding="utf-8", newline="\n") as handle:
                handle.write(content)
    except OSError as exc:
        print(f"FAIL: 写入数据库字典失败：{exc}", file=sys.stderr)
        return 1

    print(f"已生成 {len(documents)} 个数据库字典文件，共 {table_count} 张表 → {output}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
