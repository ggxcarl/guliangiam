#!/usr/bin/env python3
"""Validate the seven-stage SDLC document set.

The checker treats YAML front matter as the document identity registry. It does
not validate generated reference pages or ADRs, which have their own generators
and governance. In strict mode every core artifact and its decision sections
must exist and contain substantive text.

Usage:
  python3 scripts/check_sdlc_docs.py --root docs-next --allow-missing
  python3 scripts/check_sdlc_docs.py --root docs
"""
from __future__ import annotations

import argparse
import re
import sys
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

import yaml

DOC_ID_RE = re.compile(r"^GL-IAM-[A-Z]+-\d{3}$")
SEMVER_RE = re.compile(r"^\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.-]+)?$")
STATUSES = {"draft", "in_review", "approved", "superseded"}
REQUIRED_FIELDS = (
    "doc_id", "title", "version", "status", "owner", "approver",
    "baseline", "upstream", "downstream", "related", "classification",
)
LIST_FIELDS = ("upstream", "downstream", "related")
GENERATED_PARTS = {"generated", "adr", "docs-archive"}
GENERATED_NAMES = {"traceability-matrix.md", "registry.md"}

# path -> required heading tokens. A heading only needs to contain the token.
CORE_ARTIFACTS: dict[str, tuple[str, ...]] = {
    "README.md": ("七阶段", "角色导航", "事实源"),
    "business/business-case.md": ("产品定位", "客户", "目标", "范围", "假设", "可行性"),
    "business/stakeholders-scope.md": ("干系人", "职责", "系统边界", "外部依赖"),
    "requirements/README.md": ("编号", "优先级", "追溯"),
    "requirements/functional.md": ("角色", "功能需求", "异常", "优先级"),
    "requirements/non-functional.md": ("性能", "安全", "可用性", "兼容", "可观测"),
    "requirements/data.md": ("数据所有权", "生命周期", "分类"),
    "architecture/system-overview.md": ("系统上下文", "架构", "运行时", "技术选型"),
    "architecture/runtime-and-modules.md": ("进程", "模块", "worker"),
    "architecture/data-flow-and-integration.md": ("写路径", "读路径", "外部集成"),
    "architecture/security-architecture.md": ("信任边界", "认证", "授权", "租户"),
    "architecture/threat-model.md": ("资产", "信任边界", "STRIDE", "残余风险", "复评"),
    "architecture/observability.md": ("指标", "日志", "追踪", "告警"),
    "architecture/resilience-and-multi-region.md": ("故障", "降级", "灾备"),
    "database/README.md": ("模型关系", "事实源", "方言"),
    "database/conceptual-model.md": ("核心实体", "实体关系", "租户"),
    "database/logical-model.md": ("逻辑实体", "不变量", "引用完整性", "生命周期"),
    "database/physical-model.md": ("物理结构", "索引", "存储", "迁移"),
    "database/persistence-portability.md": ("仓储", "方言", "租户隔离", "迁移"),
    "engineering/document-control.md": ("文档身份", "版本", "评审", "裁剪"),
    "engineering/document-templates.md": ("需求", "设计", "运维", "验收"),
    "engineering/development-environment.md": ("准备", "启动", "代码生成", "验证"),
    "engineering/configuration-management.md": ("配置优先级", "秘密", "环境"),
    "engineering/coding-and-review.md": ("分层", "命名", "评审"),
    "engineering/ci-cd-and-quality-gates.md": ("流水线", "门禁", "覆盖率"),
    "testing/test-strategy.md": ("测试分层", "场景", "覆盖率", "准入"),
    "testing/test-plan.md": ("范围", "环境", "进度", "出口"),
    "testing/test-case-matrix.md": ("正常流", "异常流", "边界"),
    "testing/test-report.md": ("执行记录", "覆盖率", "未验证"),
    "operations/deployment.md": ("前置条件", "部署", "迁移", "验证"),
    "operations/backup-and-dr.md": ("备份", "恢复", "PITR", "演练"),
    "operations/rollback.md": ("触发", "应用回滚", "数据库回滚", "验证"),
    "operations/incident-response.md": ("分级", "响应", "证据", "复盘"),
    "release/release-plan.md": ("发布范围", "制品", "go/no-go", "观察"),
    "release/release-record.md": ("版本", "审批", "发布结果"),
    "release/acceptance-report.md": ("验收范围", "验收结论", "签署"),
    "release/delivery-validation-report.md": ("交付清单", "校验结果", "遗留风险"),
}


@dataclass
class Document:
    path: Path
    rel: str
    meta: dict[str, Any]
    body: str
    problems: list[str] = field(default_factory=list)

    @property
    def doc_id(self) -> str:
        return str(self.meta.get("doc_id", ""))


def parse_front_matter(text: str) -> tuple[dict[str, Any], str, list[str]]:
    if not text.startswith("---\n"):
        return {}, text, ["缺少 YAML front matter（文件必须以 --- 开始）"]
    end = text.find("\n---\n", 4)
    if end < 0:
        return {}, text, ["YAML front matter 未闭合（缺少独立 --- 行）"]
    raw = text[4:end]
    body = text[end + 5 :]
    try:
        meta = yaml.safe_load(raw) or {}
    except yaml.YAMLError as exc:
        return {}, body, [f"YAML front matter 解析失败：{exc}"]
    if not isinstance(meta, dict):
        return {}, body, ["YAML front matter 必须是键值映射"]
    return meta, body, []


def _headings(body: str) -> list[tuple[int, str, int]]:
    result: list[tuple[int, str, int]] = []
    in_fence = False
    fence = ""
    for number, line in enumerate(body.splitlines(), 1):
        stripped = line.lstrip()
        if stripped.startswith("```") or stripped.startswith("~~~"):
            marker = stripped[:3]
            if not in_fence:
                in_fence, fence = True, marker
            elif marker == fence:
                in_fence = False
            continue
        if in_fence or not line.startswith("#"):
            continue
        match = re.match(r"^(#{2,6})\s+(.+?)\s*$", line)
        if match:
            result.append((len(match.group(1)), match.group(2), number))
    return result


def _section_text(body: str, heading_line: int, level: int) -> str:
    lines = body.splitlines()
    collected: list[str] = []
    in_fence = False
    fence = ""
    for line in lines[heading_line:]:
        stripped = line.lstrip()
        if stripped.startswith("```") or stripped.startswith("~~~"):
            marker = stripped[:3]
            if not in_fence:
                in_fence, fence = True, marker
            elif marker == fence:
                in_fence = False
            collected.append(line)
            continue
        if not in_fence:
            match = re.match(r"^(#{2,6})\s+", line)
            if match and len(match.group(1)) <= level:
                break
        collected.append(line)
    return "\n".join(collected).strip()


def _is_repo_path(value: str) -> bool:
    if not value or value.startswith(("http://", "https://", "#")):
        return False
    if re.match(r"^(REQ|AC|ADR|OPEN|DESIGN|FR|NFR|RISK)-", value):
        return False
    return "/" in value or value.endswith((".go", ".py", ".yaml", ".yml", ".md", ".sh", ".sql"))


def validate_document(
    path: Path,
    root: Path,
    repo_root: Path,
    *,
    strict: bool,
) -> Document:
    rel = path.relative_to(root).as_posix()
    problems: list[str] = []
    try:
        text = path.read_text(encoding="utf-8")
    except (OSError, UnicodeError) as exc:
        return Document(path, rel, {}, "", [f"无法读取：{exc}"])

    meta, body, parse_problems = parse_front_matter(text)
    problems.extend(parse_problems)
    doc = Document(path, rel, meta, body, problems)
    if parse_problems:
        return doc

    for key in REQUIRED_FIELDS:
        if key not in meta:
            problems.append(f"缺少元数据字段 `{key}`")
    doc_id = meta.get("doc_id")
    if not isinstance(doc_id, str) or not DOC_ID_RE.fullmatch(doc_id):
        problems.append("doc_id 必须匹配 GL-IAM-<STAGE>-<NNN>")
    version = meta.get("version")
    if not isinstance(version, str) or not SEMVER_RE.fullmatch(version):
        problems.append("version 必须是 SemVer，例如 1.0.0")
    if meta.get("status") not in STATUSES:
        problems.append(f"status 必须是 {sorted(STATUSES)} 之一")
    for key in ("title", "owner", "baseline", "classification"):
        if not isinstance(meta.get(key), str) or not meta[key].strip():
            problems.append(f"{key} 必须是非空字符串")
    if meta.get("approver") is not None and not isinstance(meta.get("approver"), str):
        problems.append("approver 必须是角色字符串或 null")
    for key in LIST_FIELDS:
        if not isinstance(meta.get(key), list) or not all(isinstance(x, str) for x in meta[key]):
            problems.append(f"{key} 必须是字符串列表")

    if not re.search(r"^\|\s*版本\s*\|\s*日期\s*\|", body, re.MULTILINE):
        problems.append("正文缺少版本记录表（表头：版本 | 日期 | ...）")
    elif isinstance(version, str) and version not in body:
        problems.append(f"版本记录表未列出当前 version {version}")

    if meta.get("status") == "approved":
        approver = meta.get("approver")
        if not isinstance(approver, str) or not approver.strip():
            problems.append("approved 文档必须填写 approver")
        if not any(str(item).startswith(("AC-", "TEST:")) for item in meta.get("related", [])):
            problems.append("approved 文档必须在 related 中关联 AC-* 或 TEST:* 验收证据")

    for item in meta.get("related", []):
        if _is_repo_path(item):
            clean = item.split("#", 1)[0]
            if clean:
                candidate = repo_root / clean
                # During staging, prose uses final docs/ paths. Resolve them to
                # docs-next until the old tree is archived and switched.
                if not candidate.exists() and root.name == "docs-next" and clean.startswith("docs/"):
                    candidate = root / clean[len("docs/"):]
                if not candidate.exists():
                    problems.append(f"related 路径不存在：{item}")

    for number, line in enumerate(body.splitlines(), 1):
        if re.search(r"待补充|内容待填写|待完善", line) or re.search(r"(^|\s)(TODO|TBD)(\s|$)", line):
            if not any(token in line for token in ("禁止", "不得", "无主", "扫描")):
                problems.append(f"正文第 {number} 行存在未完成占位内容")

    if strict and rel in CORE_ARTIFACTS:
        headings = _headings(body)
        for token in CORE_ARTIFACTS[rel]:
            if not any(token.casefold() in title.casefold() for _, title, _ in headings):
                problems.append(f"缺少必需章节，标题需包含“{token}”")
        for level, title, line_number in headings:
            text_section = _section_text(body, line_number, level)
            plain = re.sub(r"[`*|\-:#\s]", "", text_section)
            if len(plain) < 12 and any(token in title for token in CORE_ARTIFACTS[rel]):
                problems.append(f"必需章节“{title}”缺少实质内容")
    return doc


def _excluded(path: Path, root: Path) -> bool:
    rel_path = path.relative_to(root)
    if any(part in GENERATED_PARTS for part in rel_path.parts):
        return True
    return path.name in GENERATED_NAMES


def validate_repository(root: Path, repo_root: Path, *, strict: bool) -> tuple[list[Document], list[str]]:
    problems: list[str] = []
    documents: list[Document] = []
    if not root.is_dir():
        return [], [f"文档目录不存在：{root}"]
    for path in sorted(root.rglob("*.md")):
        if _excluded(path, root):
            continue
        doc = validate_document(path, root, repo_root, strict=strict)
        documents.append(doc)
        problems.extend(f"{doc.rel}: {problem}" for problem in doc.problems)

    by_id: dict[str, Document] = {}
    for doc in documents:
        if not doc.doc_id:
            continue
        if doc.doc_id in by_id:
            problems.append(
                f"{doc.rel}: doc_id {doc.doc_id} 与 {by_id[doc.doc_id].rel} 重复"
            )
        else:
            by_id[doc.doc_id] = doc
    for doc in documents:
        for key in ("upstream", "downstream"):
            for ref in doc.meta.get(key, []):
                if ref not in by_id:
                    problems.append(f"{doc.rel}: {key} 引用了不存在的文档 ID {ref}")

    if strict:
        for rel in CORE_ARTIFACTS:
            if not (root / rel).is_file():
                problems.append(f"缺少核心工件：{rel}")
        if not documents:
            problems.append("没有可校验的受控文档")
    return documents, problems


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="校验 SDLC 文档身份、章节和追溯关系")
    parser.add_argument("--root", default="docs", help="文档根目录（默认 docs）")
    parser.add_argument("--repo-root", default=None, help="仓库根目录（默认当前目录）")
    parser.add_argument("--allow-missing", action="store_true", help="编写期允许核心工件尚未创建")
    args = parser.parse_args(argv)
    repo_root = Path(args.repo_root).resolve() if args.repo_root else Path.cwd().resolve()
    root = Path(args.root)
    if not root.is_absolute():
        root = repo_root / root
    documents, problems = validate_repository(root, repo_root, strict=not args.allow_missing)
    if problems:
        print(f"FAIL: SDLC 文档校验发现 {len(problems)} 个问题", file=sys.stderr)
        for problem in problems:
            print(f"  {problem}", file=sys.stderr)
        return 1
    print(f"PASS: SDLC 文档校验通过（{len(documents)} 份受控文档）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
