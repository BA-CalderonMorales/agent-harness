"""Deterministic unit tests for anti-contamination diagnosis and the ratchet."""
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest import mock

from grader.diagnose import diagnose_case, diagnose_run, render_brief
from runners import ratchet


class DiagnoseTests(unittest.TestCase):
    def test_diagnosis_never_leaks_private_oracle_data(self):
        report = {
            "case": "bugfix",
            "family": "bugfix",
            "status": "fail",
            "scenario": {
                "prompt": "Fix merge_intervals.",
                "private_inputs": ["TOP_SECRET_INPUT_999"],
                "private_expected": ["TOP_SECRET_EXPECTED_888"],
            },
            "verification": {"checks": {"hidden_checks_pass": False, "file_scope_respected": True}},
        }
        diag = diagnose_case(report, [])
        brief = render_brief({"source": "test", "role": "candidate", "case_count": 1,
                              "passed_count": 0, "failed_count": 1, "findings": diag["signals"],
                              "cases": [diag]})
        blob = json.dumps(diag) + brief
        self.assertNotIn("TOP_SECRET_INPUT_999", blob)
        self.assertNotIn("TOP_SECRET_EXPECTED_888", blob)

    def test_diagnosis_classifies_hidden_check_failure_and_edit_friction(self):
        report = {
            "case": "bugfix",
            "family": "bugfix",
            "status": "fail",
            "scenario": {"prompt": "Fix merge_intervals."},
            "verification": {"checks": {"hidden_checks_pass": False, "file_scope_respected": True}},
            "resources": {"peak_sampled_rss_mib": 11.5},
        }
        events = [
            {"type": "tool_start", "id": "c1", "tool": "edit", "input": {"file_path": "a.py"}},
            {"type": "tool_done", "id": "c1", "success": False, "output": "old_string not found"},
            {"type": "tool_start", "id": "c2", "tool": "bash", "input": {"command": "python -m unittest -v"}},
            {"type": "tool_done", "id": "c2", "success": True, "output": "Ran 3 tests\nOK\n"},
        ]
        diag = diagnose_case(report, events)
        kinds = {s["kind"] for s in diag["signals"]}
        self.assertIn("hidden_check_failure", kinds)
        self.assertIn("edit_mismatch_friction", kinds)
        self.assertTrue(diag["public_tests_passed"])
        self.assertIn("Passed visible public tests", diag["signals"][0]["summary"])


class RatchetTests(unittest.TestCase):
    def _init_repo(self, directory):
        repo = Path(directory) / "repo"
        repo.mkdir()
        subprocess.run(["git", "init", "-q", "-b", "main", str(repo)], check=True)
        subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "config", "user.name", "t"], cwd=repo, check=True)
        subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "config", "user.email", "t@t"], cwd=repo, check=True)
        (repo / "src").mkdir()
        (repo / "src/app.txt").write_text("v0\n")
        (repo / "build").mkdir()
        (repo / "build/agent-harness").write_bytes(b"bin-v0")
        subprocess.run(["git", "add", "src/app.txt"], cwd=repo, check=True)
        subprocess.run(["git", "commit", "-q", "-m", "init"], cwd=repo, check=True)
        return repo

    def test_eval_boundary_lock_rejects_grader_or_task_tampering(self):
        with tempfile.TemporaryDirectory() as td:
            repo = self._init_repo(td)
            (repo / "evals/grader").mkdir(parents=True)
            (repo / "evals/grader/verify.py").write_text("# tampered\n")
            files, err = ratchet.check_changed_files(repo, allow_eval_edits=False)
            self.assertIn("evals/grader/verify.py", files)
            self.assertIn("protected eval boundary", err)
            _, ok_err = ratchet.check_changed_files(repo, allow_eval_edits=True)
            self.assertIsNone(ok_err)

    def test_ratchet_promotes_canary_and_advances_champion_monotonically(self):
        with tempfile.TemporaryDirectory() as td:
            repo = self._init_repo(td)
            orig_head = subprocess.run(["git", "rev-parse", "HEAD"], cwd=repo, check=True, capture_output=True, text=True).stdout.strip()
            call_count = {"n": 0}

            def fake_improver(wt, brief_path, diagnosis_path, iteration, champion_binary, model, **kwargs):
                call_count["n"] += 1
                (wt / "src/app.txt").write_text(f"v{iteration}\n")
                (wt / "build").mkdir(exist_ok=True)
                (wt / "build/agent-harness").write_bytes(f"bin-v{iteration}".encode())
                return {"returncode": 0, "stdout_tail": "", "stderr_tail": ""}

            def fake_campaign(baseline, candidate, output, **kwargs):
                output.mkdir(parents=True, exist_ok=True)
                camp = output / "campaign-mock"
                camp.mkdir()
                decision = "canary" if call_count["n"] == 1 else "reject"
                manifest = {"decision": decision, "reason": f"mock {decision}", "pairs": []}
                (camp / "campaign.json").write_text(json.dumps(manifest))
                return camp, manifest

            with mock.patch.object(ratchet, "invoke_improver", side_effect=fake_improver), \
                 mock.patch.object(ratchet, "run_stage1_gates", return_value=(True, "ok")), \
                 mock.patch.object(ratchet.campaign, "run_campaign", side_effect=fake_campaign):
                run_dir, ledger = ratchet.run_ratchet(
                    families=["bugfix", "edit_target"],
                    model="mock",
                    iterations=2,
                    repo_root=repo,
                    output=Path(td) / "out",
                    keep_branch=True,
                )
            self.assertEqual(ledger["promotions"], 1)
            self.assertNotEqual(ledger["champion_ref"], orig_head)
            self.assertEqual(ledger["iterations"][0]["status"], "promoted")
            self.assertEqual(ledger["iterations"][1]["status"], "not_promoted")
            self.assertTrue((run_dir / "iter-1/promoted.patch").is_file())
            cur_head = subprocess.run(["git", "rev-parse", "HEAD"], cwd=repo, check=True, capture_output=True, text=True).stdout.strip()
            self.assertEqual(cur_head, orig_head)

    def test_ratchet_stage1_self_repair_retries_with_error_feedback(self):
        with tempfile.TemporaryDirectory() as td:
            repo = self._init_repo(td)
            notes = []

            def fake_improver(wt, brief_path, diagnosis_path, iteration, champion_binary, model, repair_note=None, **kwargs):
                notes.append(repair_note)
                (wt / "src/app.txt").write_text("fixed\n" if repair_note else "broken\n")
                (wt / "build").mkdir(exist_ok=True)
                (wt / "build/agent-harness").write_bytes(b"bin-fixed")
                return {"returncode": 0, "stdout_tail": "", "stderr_tail": ""}

            gate_calls = {"n": 0}
            def fake_gate(wt, timeout=240):
                gate_calls["n"] += 1
                if gate_calls["n"] == 1:
                    return False, "compile error on line 42"
                return True, "ok"

            def fake_campaign(baseline, candidate, output, **kwargs):
                output.mkdir(parents=True, exist_ok=True)
                camp = output / "campaign-mock"
                camp.mkdir()
                manifest = {"decision": "retain", "reason": "tie", "pairs": []}
                (camp / "campaign.json").write_text(json.dumps(manifest))
                return camp, manifest

            with mock.patch.object(ratchet, "invoke_improver", side_effect=fake_improver), \
                 mock.patch.object(ratchet, "run_stage1_gates", side_effect=fake_gate), \
                 mock.patch.object(ratchet.campaign, "run_campaign", side_effect=fake_campaign):
                _, ledger = ratchet.run_ratchet(
                    families=["bugfix", "edit_target"],
                    model="mock",
                    iterations=1,
                    max_repairs=1,
                    repo_root=repo,
                    output=Path(td) / "out",
                    keep_branch=False,
                )
            self.assertEqual(notes[0], None)
            self.assertIn("compile error on line 42", notes[1])
            self.assertEqual(ledger["iterations"][0]["status"], "not_promoted")
