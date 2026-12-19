#!/usr/bin/env python3
"""Unit tests for check_sdlc_docs.py."""
from __future__ import annotations

import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT_DIR = Path(__file__).resolve().parent
sys.path.insert(0, str(SCRIPT_DIR))

import check_sdlc_docs as checker  # noqa: E402


def front_matter(**overrides: object) -> str:
    meta: dict[str, object] = {
        "doc_id": "GL-IAM-BIZ-001",
        "title": "商业章程",
        "version": "0.1.0",
        "status": "draft",
        "owner": "产品负责人",
        "approver": None,
        "baseline": "abc1234",
        "upstream": [],
        "downstream": ["GL-IAM-REQ-001"],
        "related": ["contracts/registries/open-items.yaml"],
        "classification": "internal",
    }
    meta.update(overrides)
    lines = ["---"]
    for key, value in meta.items():
        if isinstance(value, list):
            rendered = "[" + ", ".join(str(item) for item in value) + "]"
        elif value is None:
            rendered = "null"
        else:
            rendered = str(value)
        lines.append(f"{key}: {rendered}")
    lines.extend(["---", "", "# 商业章程", "", "| 版本 | 日期 | 角色 | 说明 | 批准 |", "|---|---|---|---|---|", "| 0.1.0 | 2026-12-13 | 产品负责人 | 初始稿 | 待评审 |", ""])
    return "\n".join(lines)


class DocumentValidationTests(unittest.TestCase):
    def setUp(self) -> None:
        self.temp = tempfile.TemporaryDirectory()
        self.repo = Path(self.temp.name)
        self.root = self.repo / "docs"
        self.root.mkdir()
        (self.repo / "contracts/registries").mkdir(parents=True)
        (self.repo / "contracts/registries/open-items.yaml").write_text("items: []\n", encoding="utf-8")

    def tearDown(self) -> None:
        self.temp.cleanup()

    def write_doc(self, rel: str, text: str) -> Path:
        path = self.root / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")
        return path

    def test_valid_document(self) -> None:
        path = self.write_doc("business/business-case.md", front_matter())
        doc = checker.validate_document(path, self.root, self.repo, strict=False)
        self.assertEqual([], doc.problems)

    def test_missing_front_matter(self) -> None:
        path = self.write_doc("x.md", "# 无元数据\n")
        doc = checker.validate_document(path, self.root, self.repo, strict=False)
        self.assertTrue(any("front matter" in p for p in doc.problems))

    def test_invalid_yaml(self) -> None:
        path = self.write_doc("x.md", "---\ndoc_id: [\n---\n")
        doc = checker.validate_document(path, self.root, self.repo, strict=False)
        self.assertTrue(any("解析失败" in p for p in doc.problems))

    def test_missing_required_field_and_bad_version(self) -> None:
        text = front_matter().replace('owner: 产品负责人\n', '').replace('version: 0.1.0', 'version: latest')
        path = self.write_doc("x.md", text)
        doc = checker.validate_document(path, self.root, self.repo, strict=False)
        self.assertTrue(any("owner" in p for p in doc.problems))
        self.assertTrue(any("SemVer" in p for p in doc.problems))

    def test_bad_status_and_list_type(self) -> None:
        text = front_matter(status="done", upstream="GL-IAM-REQ-001")
        path = self.write_doc("x.md", text)
        doc = checker.validate_document(path, self.root, self.repo, strict=False)
        self.assertTrue(any("status" in p for p in doc.problems))
        self.assertTrue(any("upstream" in p for p in doc.problems))

    def test_missing_version_history(self) -> None:
        text = front_matter().replace("| 版本 | 日期 | 角色 | 说明 | 批准 |", "| 修订 | 时间 | 角色 | 说明 | 批准 |")
        path = self.write_doc("x.md", text)
        doc = checker.validate_document(path, self.root, self.repo, strict=False)
        self.assertTrue(any("版本记录表" in p for p in doc.problems))

    def test_approved_requires_approver_and_evidence(self) -> None:
        path = self.write_doc("x.md", front_matter(status="approved", approver=None, related=[]))
        doc = checker.validate_document(path, self.root, self.repo, strict=False)
        self.assertTrue(any("approver" in p for p in doc.problems))
        self.assertTrue(any("AC-*" in p for p in doc.problems))

    def test_approved_with_evidence_and_approver(self) -> None:
        path = self.write_doc("x.md", front_matter(
            status="approved", approver="发布经理", related=["AC-AUTH-001", "TEST:go-test"]
        ))
        doc = checker.validate_document(path, self.root, self.repo, strict=False)
        self.assertEqual([], doc.problems)

    def test_missing_related_path(self) -> None:
        path = self.write_doc("x.md", front_matter(related=["internal/missing.go"]))
        doc = checker.validate_document(path, self.root, self.repo, strict=False)
        self.assertTrue(any("related 路径不存在" in p for p in doc.problems))

    def test_placeholder_detected(self) -> None:
        path = self.write_doc("x.md", front_matter() + "\nTODO: 待补充\n")
        doc = checker.validate_document(path, self.root, self.repo, strict=False)
        self.assertTrue(any("未完成占位" in p for p in doc.problems))

    def test_core_heading_and_substance(self) -> None:
        body = front_matter() + "\n## 产品定位\n\n待补充业务。\n"
        path = self.write_doc("business/business-case.md", body)
        doc = checker.validate_document(path, self.root, self.repo, strict=True)
        self.assertTrue(any("缺少必需章节" in p for p in doc.problems))

    def test_duplicate_ids_and_bad_upstream(self) -> None:
        self.write_doc("a.md", front_matter(upstream=["GL-IAM-NOPE-999"]))
        self.write_doc("b.md", front_matter(title="重复"))
        _, problems = checker.validate_repository(self.root, self.repo, strict=False)
        self.assertTrue(any("重复" in p for p in problems))
        self.assertTrue(any("不存在的文档 ID" in p for p in problems))

    def test_valid_upstream_and_generated_excluded(self) -> None:
        self.write_doc("a.md", front_matter(doc_id="GL-IAM-BIZ-001", downstream=[]))
        self.write_doc("b.md", front_matter(doc_id="GL-IAM-REQ-001", upstream=["GL-IAM-BIZ-001"]))
        self.write_doc("generated/database/ignored.md", "not yaml")
        self.write_doc("adr/ADR-001.md", "not yaml")
        docs, problems = checker.validate_repository(self.root, self.repo, strict=False)
        self.assertEqual([], problems)
        self.assertEqual(2, len(docs))

    def test_strict_missing_core_artifact(self) -> None:
        self.write_doc("a.md", front_matter(doc_id="GL-IAM-BIZ-001"))
        _, problems = checker.validate_repository(self.root, self.repo, strict=True)
        self.assertTrue(any("缺少核心工件" in p for p in problems))

    def test_missing_root(self) -> None:
        _, problems = checker.validate_repository(self.repo / "absent", self.repo, strict=False)
        self.assertTrue(any("目录不存在" in p for p in problems))

    def test_cli_allow_missing(self) -> None:
        self.write_doc("a.md", front_matter(doc_id="GL-IAM-BIZ-001", downstream=[]))
        rc = checker.main(["--root", str(self.root), "--repo-root", str(self.repo), "--allow-missing"])
        self.assertEqual(0, rc)


if __name__ == "__main__":
    unittest.main(verbosity=2)
