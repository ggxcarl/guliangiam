import tempfile
import unittest
from pathlib import Path

from scripts import gen_traceability


class TraceabilityRenderTest(unittest.TestCase):
    def test_open_item_example_uses_registered_anchor_prefix_once(self):
        rendered = gen_traceability.render({}, {})

        self.assertIn("| 开放项 |", rendered)
        self.assertIn("OPEN-API/OPEN-DESIGN/OPEN-...", rendered)
        self.assertNotIn("`[OPEN:OPEN-API-05]`", rendered)

    def test_configure_docs_root_switches_all_inputs_and_output(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = (Path(tmp) / "docs-next").resolve()
            gen_traceability.configure_docs_root(root)
            try:
                self.assertEqual(root / "traceability-matrix.md", gen_traceability.TRACEABILITY_OUTPUT)
                self.assertEqual(root / "requirements", gen_traceability.REQUIREMENTS_DIR)
                self.assertEqual(root / "design", gen_traceability.DESIGN_DIR)
                self.assertEqual(root / "adr", gen_traceability.ADR_DIR)
                self.assertEqual(root / "acceptance-criteria.md", gen_traceability.AC_FILE)
                self.assertEqual(str(root), gen_traceability.SCAN_DIRS[2])
            finally:
                gen_traceability.configure_docs_root(gen_traceability.ROOT / "docs")

    def test_generated_frontend_registry_is_not_a_design_anchor(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            design = root / "design"
            (design / "frontend").mkdir(parents=True)
            (design / "README.md").write_text("# Design index\n", encoding="utf-8")
            (design / "frontend" / "registry.md").write_text("generated\n", encoding="utf-8")
            (design / "frontend" / "console.md").write_text(
                "[DESIGN:frontend/console]\n", encoding="utf-8"
            )
            old = gen_traceability.DESIGN_DIR
            gen_traceability.DESIGN_DIR = design
            try:
                problems = gen_traceability._validate_design_anchors()
                self.assertEqual([], problems)
            finally:
                gen_traceability.DESIGN_DIR = old


if __name__ == "__main__":
    unittest.main()
