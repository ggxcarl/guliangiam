import importlib.util
import tempfile
import unittest
from pathlib import Path

SCRIPT_DIR = Path(__file__).resolve().parent


def load(name: str):
    path = SCRIPT_DIR / f"{name}.py"
    spec = importlib.util.spec_from_file_location(name.replace("-", "_"), path)
    module = importlib.util.module_from_spec(spec)
    assert spec.loader is not None
    spec.loader.exec_module(module)
    return module


anchors = load("check-doc-anchors")
links = load("check-doc-links")


class DocGovernancePathTests(unittest.TestCase):
    def test_sdlc_remap_covers_renamed_architecture_and_design_domains(self):
        self.assertEqual(
            "docs/architecture/security-architecture.md",
            anchors.remap_sdlc_path("docs/architecture/security-model.md", "docs"),
        )
        self.assertEqual(
            "docs/database/README.md",
            anchors.remap_sdlc_path("docs/architecture/data-model.md", "docs"),
        )
        self.assertEqual(
            "docs/design/protocol/protocols.md",
            anchors.remap_sdlc_path("docs/design/protocol/oauth2.md", "docs"),
        )

    def test_staging_remap_uses_docs_next_prefix(self):
        self.assertEqual(
            "docs-next/operations/deployment.md",
            anchors.remap_sdlc_path("docs/operations/deployment.md", "docs-next"),
        )

    def test_document_level_resolution_drops_stale_chapter_number(self):
        resolved = anchors.resolve_ref("架构设计", "8.1", "docs", document_level=True)
        self.assertIsNotNone(resolved)
        path, section = resolved
        self.assertEqual("docs/architecture/security-architecture.md", path)
        self.assertIsNone(section)

    def test_link_checker_accepts_custom_root(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "README.md").write_text("[valid](other.md)\n", encoding="utf-8")
            (root / "other.md").write_text("ok\n", encoding="utf-8")
            old_repo = links.REPO
            links.REPO = tmp
            try:
                # Exercise the iterator and resolver with an isolated document root.
                files = list(links.iter_doc_files(str(root)))
                self.assertIn(str(root / "README.md"), files)
                self.assertIn(str(root / "other.md"), files)
                resolved, reason = links.resolve_target(files[0], "other.md")
                self.assertEqual(str(root / "other.md"), resolved)
                self.assertEqual("", reason)
            finally:
                links.REPO = old_repo


if __name__ == "__main__":
    unittest.main()
