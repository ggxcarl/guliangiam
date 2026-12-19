#!/usr/bin/env python3
"""P0 scanner — dynamic SQL construction point collector.

扫 Go 代码里绕过 pgx 参数化的动态 SQL 构造模式，输出 JSON 供人工分类 + 检测子模块 E-1~E-5 用。
规则见 P0 方案文档 — 只抓真正的动态（非 compile-time 常量）构造。

扫描 4 类模式：
  whitelist_token   strings.Replace(const, "{TOKEN}", dynamic, 1) + dynamic 必须经 whitelist
  internal_const    fmt.Sprintf/SB.WriteString 拼 SQL + 参数来源可确定是内部常量
  concat_risk       `+` 运算符拼 SQL 片段（过滤掉编译期常量 + 内部常量）
  variable_arg      Exec/Query 首参是变量名（不是 const queryXxx）

独立 registry 对比仅用于人工复核报告：差异按文件计数，不等于 SQL 注入数量。
强制门禁由 check-schema-evolution-audit.py 与 ast-sql-scanner 的 AST/E-5 检查承担；
本脚本不以文件级 registry 差异作为退出条件，也不输出误导性的 FATAL。
"""
import os, re, json, sys, fnmatch

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
INTERNAL = os.path.join(ROOT, "internal")

hits = {k: [] for k in ("whitelist_token", "internal_const", "concat_risk", "variable_arg")}

SQL_KW = r"(SELECT|INSERT|UPDATE|DELETE|FROM|WHERE|ORDER\s+BY|GROUP\s+BY|SET)"

def rel(p):
    return os.path.relpath(p, ROOT)

def walk_go_files():
    for dirpath, _, files in os.walk(INTERNAL):
        if any(s in dirpath for s in ["/vendor/", "/node_modules/"]):
            continue
        for fn in files:
            if fn.endswith(".go") and not fn.endswith("_test.go"):
                yield os.path.join(dirpath, fn)

for path in walk_go_files():
    with open(path) as f:
        lines = f.read().splitlines()
    for i, stripped in enumerate(lines, 1):
        if stripped.lstrip().startswith("//"):
            continue
        spf = re.search(r"fmt\.Sprintf\s*\(\s*([`\"])([^\1]*)(?:SELECT|INSERT|UPDATE|DELETE|FROM|WHERE)[^\1]*\1", stripped, re.IGNORECASE)
        if spf and re.search(r"%[sqv]", spf.group(2)):
            hits["internal_const"].append({"file": rel(path), "line": i, "snippet": stripped[:200]})
            continue
        if "strings.Replace(" in stripped and re.search(r"\{[A-Z_]+\}", stripped):
            hits["whitelist_token"].append({"file": rel(path), "line": i, "snippet": stripped[:200]})
            continue
        if ".WriteString(" in stripped and "fmt.Sprintf" in stripped and re.search(SQL_KW, stripped, re.IGNORECASE):
            hits["internal_const"].append({"file": rel(path), "line": i, "snippet": stripped[:200]})
            continue

QUERY_FIRST_ARG = re.compile(r"\.(Exec|Query|QueryRow)\s*\(\s*ctx\s*,\s*(\w+)")
SQL_CONST_PREFIXES = ("query", "Query", "sql", "SQL", "q", "countSQL", "selectSQL", "baseQuery", "Receipt", "Refund", "Attempt", "Recon")

for path in walk_go_files():
    with open(path) as f:
        lines = f.read().splitlines()
    for i, stripped in enumerate(lines, 1):
        if stripped.lstrip().startswith("//"):
            continue
        if any(x in stripped for x in ["set_tenant_context", "set_config(", "guliangiam.set_"]):
            continue
        if "Batch" in stripped:
            continue
        m = QUERY_FIRST_ARG.search(stripped)
        if m:
            arg = m.group(2)
            if not arg.startswith(SQL_CONST_PREFIXES):
                hits["variable_arg"].append({"file": rel(path), "line": i, "arg": arg, "snippet": stripped[:200]})

CONCAT_SQL = re.compile(
    r"(`[^`]*(?:WHERE|ORDER|FROM|JOIN|SELECT|UPDATE|DELETE)[^`]*`\s*\+\s*\w+)"
    r"|(\w+\s*\+\s*`[^`]*(?:WHERE|ORDER|FROM|JOIN)[^`]*`)",
    re.IGNORECASE
)
CONCAT_SQL2 = re.compile(
    r"(?:\"[^\"]*(?:WHERE|ORDER|FROM|JOIN|SELECT|UPDATE|DELETE)[^\"]*\"\s*\+\s*\w+)"
    r"|(\w+\s*\+\s*\"[^\"]*(?:WHERE|ORDER|FROM|JOIN)[^\"]*\")",
    re.IGNORECASE
)
for path in walk_go_files():
    with open(path) as f:
        lines = f.read().splitlines()
    for i, stripped in enumerate(lines, 1):
        if stripped.lstrip().startswith("//"):
            continue
        if CONCAT_SQL.search(stripped) or CONCAT_SQL2.search(stripped):
            if not any(noise in stripped for noise in ["smtp_sender", "cannot transition", "in current state", "HTTP URL", "apiURL"]):
                hits["concat_risk"].append({"file": rel(path), "line": i, "snippet": stripped[:200]})

def split_registry_patterns(reg_entries):
    """把 registry 的 file 条目拆成精确路径与 fnmatch glob（如 mysql/*/sql.go）。"""
    exact, globs = set(), []
    for e in reg_entries:
        pattern = e["file"]
        if any(ch in pattern for ch in "*?["):
            globs.append(pattern)
        else:
            exact.add(pattern)
    return exact, globs


def file_is_registered(path, exact, globs):
    return path in exact or any(fnmatch.fnmatch(path, g) for g in globs)


def registry_diff(scan_files, reg_entries):
    """返回 (未注册扫描文件, 无命中的精确条目, 无命中的 glob 模式)。

    文件级集合比对仅用于人工复核；glob 条目按 fnmatch 展开，避免
    contracts/security/sql-injection-registry.json 中 mysql/*/sql.go
    这类一条登记覆盖整族文件时被误报为几十个差异。
    """
    exact, globs = split_registry_patterns(reg_entries)
    new_points = sorted(f for f in scan_files if not file_is_registered(f, exact, globs))
    missing_exact = sorted(exact - scan_files)
    unmatched_globs = sorted(
        g for g in globs if not any(fnmatch.fnmatch(f, g) for f in scan_files)
    )
    return new_points, missing_exact, unmatched_globs


registry_path = os.path.join(ROOT, "contracts/security/sql-injection-registry.json")
if os.path.exists(registry_path):
    with open(registry_path) as f:
        reg = json.load(f)
    scan_files = {h["file"] for cat in hits.values() for h in cat}
    new_points, missing_exact, unmatched_globs = registry_diff(scan_files, reg.get("entries", []))
    print(f"\n=== vs registry ===")
    print(f"  unregistered scan files: {len(new_points)} → REVIEW (report-only; not a vulnerability count)")
    for f in new_points:
        print(f"    + {f}")
    print(f"  registry entries with no scan hit: {len(missing_exact)}")
    for f in missing_exact:
        print(f"    - {f}")
    if unmatched_globs:
        print(f"  registry glob patterns with no scan hit: {len(unmatched_globs)}")
        for g in unmatched_globs:
            print(f"    ~ {g}")

print("\n=== SCAN SUMMARY ===")
for cat, items in hits.items():
    print(f"  {cat}: {len(items)}")

json.dump(hits, sys.stdout, indent=2, ensure_ascii=False)
