import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

from scripts import gen_frontend_registry, gen_registry_md


class FrontendRegistryDocumentArgumentTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.doc = Path(self.tmp.name) / "registry.md"
        self.original_argv = sys.argv

    def tearDown(self):
        sys.argv = self.original_argv
        self.tmp.cleanup()

    def write_doc(self):
        self.doc.write_text(
            "# Registry\n"
            + gen_frontend_registry.MENU_TABLE_BEGIN
            + "\nold menu\n"
            + gen_frontend_registry.MENU_TABLE_END
            + "\n"
            + gen_frontend_registry.REGISTRY_BEGIN
            + "\nold pages\n"
            + gen_frontend_registry.REGISTRY_END
            + "\n",
            encoding="utf-8",
        )

    def test_missing_document_argument_returns_two(self):
        sys.argv = ["gen_frontend_registry.py", "--document"]
        self.assertEqual(2, gen_frontend_registry.main())

    def test_missing_generation_markers_returns_one(self):
        self.doc.write_text("# no markers\n", encoding="utf-8")
        sys.argv = ["gen_frontend_registry.py", "--document", str(self.doc)]
        self.assertEqual(1, gen_frontend_registry.main())

    def test_write_then_check_and_drift(self):
        self.write_doc()
        sys.argv = ["gen_frontend_registry.py", "--document", str(self.doc)]
        self.assertEqual(0, gen_frontend_registry.main())
        self.assertNotIn("old menu", self.doc.read_text())

        sys.argv = ["gen_frontend_registry.py", "--document", str(self.doc), "--check"]
        self.assertEqual(0, gen_frontend_registry.main())

        tampered = self.doc.read_text().replace(
            gen_frontend_registry.MENU_TABLE_END,
            "| tampered | row |\n\n" + gen_frontend_registry.MENU_TABLE_END,
            1,
        )
        self.doc.write_text(tampered)
        self.assertEqual(1, gen_frontend_registry.main())


class RegistryOutputDirectoryTests(unittest.TestCase):
    def test_output_directory_is_created_and_used(self):
        with tempfile.TemporaryDirectory() as tmp:
            output = Path(tmp) / "next" / "generated"
            argv = ["gen_registry_md.py", "--only", "naming", "--output-dir", str(output)]
            with mock.patch.object(sys, "argv", argv):
                gen_registry_md.main()
            self.assertTrue((output / "naming-registry.md").is_file())


if __name__ == "__main__":
    unittest.main()
