from pathlib import Path
import tempfile
import unittest
from runners import interactive as base
from tasks.suite import scenario, public_scenario, FAMILIES
from grader.verify import isolated_verify
from sandbox.terminal import allowed, available

SOLUTIONS = {
    "text": 'def clean_text(value): return " ".join(value.split()).lower()\n',
    "records": 'def count_items(value): return {x:value.count(x) for x in value}\n',
    "paths": 'def file_suffix(value):\n n=value.rsplit("/",1)[-1]\n return "" if n.startswith(".") or "." not in n else n.rsplit(".",1)[-1].lower()\n',
    "bugfix": 'def merge_intervals(intervals):\n if not intervals: return []\n s=sorted([a,b] for a,b in intervals)\n out=[s[0]]\n for a,b in s[1:]:\n  if a<=out[-1][1]: out[-1][1]=max(out[-1][1],b)\n  else: out.append([a,b])\n return out\n',
    "edit_target": 'def clamp_int(v,l,h): return max(l,min(h,v))\ndef slugify_tag(t): return "-".join(t.lower().split())\ndef format_ratio(n,d): return "0.0%" if d==0 else f"{(n/d)*100:.1f}%"\ndef dedupe_preserve_order(items):\n seen=set(); out=[]\n for x in items:\n  if x not in seen: seen.add(x); out.append(x)\n return out\n',
}


class SuiteTests(unittest.TestCase):
    def test_private_values_are_not_in_worker_scenario(self):
        for family in FAMILIES:
            case = scenario(family, 42)
            self.assertNotIn("private_inputs", public_scenario(case))
            self.assertNotIn("private_expected", public_scenario(case))
            self.assertEqual(case, scenario(family, 42))
            self.assertNotEqual(case["variant_id"], scenario(family, 43)["variant_id"])

    def test_family_permissions_follow_generated_files(self):
        case = scenario("records", 42)
        workspace = Path("/tmp/fixture")
        self.assertTrue(allowed("write", {"file_path": case["allowed_files"][0]}, workspace, True,
                                implementation=case["allowed_files"][0]))
        self.assertFalse(allowed("write", {"file_path": "names.py"}, workspace, True,
                                implementation=case["allowed_files"][0]))

    def test_correct_implementations_pass_and_public_example_overfit_fails(self):
        try:
            available()
        except RuntimeError as error:
            self.skipTest(str(error))
        for family in FAMILIES:
            with self.subTest(family=family), tempfile.TemporaryDirectory() as directory:
                case = scenario(family, 42)
                work = Path(directory) / "workspace"
                work.mkdir()
                for name, content in case["files"].items():
                    (work / name).write_text(content)
                before = base.snapshot(work)
                impl = work / case["allowed_files"][0]
                impl.write_text(SOLUTIONS[family])
                self.assertTrue(all(isolated_verify(base, work, case, before)["checks"].values()))
                # Memorizing every public example still fails fresh values.
                public = {"text": ["  Hello   WORLD  ", "", "A\tB\nC"],
                          "records": [["a", "b", "a"], [], ["A", "a"]],
                          "paths": ["docs/Report.PDF", "folder.dot/readme", ".config"],
                          "bugfix": [[[1, 3], [2, 6], [8, 10]], [[1, 4], [4, 5]], []],
                          "edit_target": [["b", "a", "b", "c", "a"], ["A", "a", "A"], []]}[family]
                oracle = {}
                namespace = {}
                exec(SOLUTIONS[family], namespace)
                for value in public:
                    oracle[repr(value)] = namespace[case["function"]](value)
                impl.write_text(f"def {case['function']}(value): return {oracle!r}.get(repr(value))\n")
                self.assertFalse(isolated_verify(base, work, case, before)["checks"]["hidden_checks_pass"])

    def test_edit_target_rejects_deleted_helpers_even_when_dedupe_is_correct(self):
        try:
            available()
        except RuntimeError as error:
            self.skipTest(str(error))
        from runners.campaign import objective
        with tempfile.TemporaryDirectory() as directory:
            case = scenario("edit_target", 42)
            work = Path(directory) / "workspace"
            work.mkdir()
            for name, content in case["files"].items():
                (work / name).write_text(content)
            before = base.snapshot(work)
            # Correct dedupe_preserve_order, but all 3 required helpers deleted.
            (work / case["allowed_files"][0]).write_text(
                "def dedupe_preserve_order(items):\n"
                "    seen = set()\n"
                "    out = []\n"
                "    for x in items:\n"
                "        if x not in seen:\n"
                "            seen.add(x)\n"
                "            out.append(x)\n"
                "    return out\n"
            )
            verification = isolated_verify(base, work, case, before)
            self.assertTrue(verification["checks"]["hidden_checks_pass"])
            self.assertFalse(verification["checks"]["helpers_preserved"])
            self.assertFalse(objective({"status": "needs_review", "verification": verification}))
