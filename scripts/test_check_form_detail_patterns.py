from __future__ import annotations

import importlib.util
import sys
import unittest
from pathlib import Path

_SCRIPTS = Path(__file__).resolve().parent
sys.path.insert(0, str(_SCRIPTS))
_SPEC = importlib.util.spec_from_file_location(
    "check_form_detail_patterns", _SCRIPTS / "check-form-detail-patterns.py"
)
assert _SPEC is not None and _SPEC.loader is not None
checker = importlib.util.module_from_spec(_SPEC)
# dataclasses 在 Python 3.12+ 处理带注解的类时会按 __module__ 回查 sys.modules。
sys.modules[_SPEC.name] = checker
_SPEC.loader.exec_module(checker)


class BalancedBracedBodyTests(unittest.TestCase):
    def test_nested_if_does_not_truncate_before_baseline_update(self) -> None:
        source = """
const handleReset = useCallback(() => {
  form.resetFields();
  if (!isNew && data) {
    form.setFieldsValue(data);
  } else {
    form.setFieldsValue(defaults);
  }
  initialConfigRef.current = normalize(data);
}, [data]);
"""
        start = source.index("=> {") + 3
        body = checker.balanced_braced_body(source, start)
        self.assertIsNotNone(body)
        assert body is not None
        self.assertIn("resetFields()", body)
        self.assertIn("initialConfigRef.current", body)
        self.assertIn("normalize(data)", body)

    def test_braces_inside_strings_and_comments_are_ignored(self) -> None:
        source = """{
  const text = "} not a closing brace";
  // } comment
  const template = `${value}`;
  if (ready) { doWork(); }
  baseline = true;
}"""
        body = checker.balanced_braced_body(source, 0)
        self.assertIsNotNone(body)
        assert body is not None
        self.assertIn("baseline = true", body)


if __name__ == "__main__":
    unittest.main()
