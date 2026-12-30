#!/usr/bin/env python3
"""Bounded, monotonic recursive self-improvement ratchet.

Runs in isolated git worktrees:
  diagnose (public signals only) -> propose change -> Stage 1 gates
  (make verify && make eval-gate) -> Stage 2 fresh-seed paired A/B campaign
  -> Stage 3 monotonic promotion on `canary` (never touches main or pushes).
"""
import argparse
import datetime as dt
import hashlib
import json
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

_EVALS_ROOT = str(Path(__file__).resolve().parents[1])
if _EVALS_ROOT not in sys.path:
    sys.path.insert(0, _EVALS_ROOT)

from grader.diagnose import diagnose_run, render_brief
from runners import campaign
from runners import interactive as base
from sandbox.resources import profile
from sandbox.terminal import available
from tasks.suite import FAMILIES

EVAL_BOUNDARY_PREFIXES = ("evals/grader/", "evals/tasks/", "evals/sandbox/")
IGNORED_STATUS_PREFIXES = ("build/", "__pycache__/")


def _is_ignored_status(path_str):
    norm = path_str.replace("\\", "/")
    return any(norm.startswith(p) or f"/{p}" in norm for p in IGNORED_STATUS_PREFIXES)


def check_changed_files(worktree, allow_eval_edits=False):
    """Return (changed_files, error_or_none) enforcing protected eval boundaries."""
    proc = subprocess.run(
        ["git", "status", "--porcelain", "-uall"],
        cwd=worktree,
        capture_output=True,
        text=True,
        check=True,
    )
    files = []
    for line in proc.stdout.splitlines():
        if len(line) < 4:
            continue
        rel = line[3:].strip()
        if " -> " in rel:
            rel = rel.split(" -> ", 1)[1].strip()
        rel = rel.strip('"')
        if not rel or _is_ignored_status(rel):
            continue
        files.append(rel)
    if not files:
        return [], "no changes produced"
    if not allow_eval_edits:
        for f in files:
            norm = f.replace("\\", "/")
            if any(norm.startswith(prefix) for prefix in EVAL_BOUNDARY_PREFIXES):
                return files, f"candidate modified protected eval boundary: {f}"
    return files, None


def run_stage1_gates(worktree, timeout=240):
    """Run make verify && make eval-gate inside the candidate worktree."""
    output_chunks = []
    for target in ("verify", "eval-gate"):
        try:
            proc = subprocess.run(
                ["make", target],
                cwd=worktree,
                capture_output=True,
                text=True,
                timeout=timeout,
            )
        except subprocess.TimeoutExpired:
            return False, f"make {target} timed out after {timeout}s"
        combined = (proc.stdout or "") + (proc.stderr or "")
        output_chunks.append(f"=== make {target} (exit {proc.returncode}) ===\n{combined}")
        if proc.returncode != 0:
            full = "\n".join(output_chunks)
            return False, full[-2000:]
    return True, "ok"


def apply_candidate_patch(worktree, patch_path):
    """Check and apply a patch cleanly inside the candidate worktree."""
    patch_file = str(Path(patch_path).resolve())
    subprocess.run(["git", "apply", "--check", patch_file], cwd=worktree, check=True, capture_output=True, text=True)
    subprocess.run(["git", "apply", patch_file], cwd=worktree, check=True, capture_output=True, text=True)


def invoke_improver(
    worktree,
    brief_path,
    diagnosis_path,
    iteration,
    champion_binary,
    model,
    improver_cmd=None,
    repair_note=None,
    timeout=240,
):
    """Run either a custom improver command or self-hosted `agent-harness run --yes`."""
    prompt_text = Path(brief_path).read_text(encoding="utf-8")
    if repair_note:
        prompt_text += f"\n\n## Repair Required (Stage 1 gate failed)\n\n```text\n{repair_note}\n```\n"
    env = base.sanitized_env()
    env.update(
        AH_RATCHET_BRIEF=str(Path(brief_path).resolve()),
        AH_RATCHET_DIAGNOSIS=str(Path(diagnosis_path).resolve()),
        AH_RATCHET_WORKTREE=str(Path(worktree).resolve()),
        AH_RATCHET_ITER=str(iteration),
        AH_RATCHET_REPAIR_NOTE=repair_note or "",
    )
    if improver_cmd:
        cmd = ["sh", "-c", improver_cmd]
    else:
        cmd = [
            str(Path(champion_binary).resolve()),
            "run",
            "--yes",
            "--cwd",
            str(Path(worktree).resolve()),
            "--max-turns",
            "12",
            "--model",
            model,
            "--json",
            "-",
        ]
    proc = subprocess.run(
        cmd,
        cwd=worktree,
        input=prompt_text,
        capture_output=True,
        text=True,
        timeout=timeout,
        env=env,
    )
    return {
        "returncode": proc.returncode,
        "stdout_tail": (proc.stdout or "")[-1000:],
        "stderr_tail": (proc.stderr or "")[-1000:],
    }


def _export_diff(worktree, dest_path):
    subprocess.run(["git", "add", "-N", "."], cwd=worktree, check=True, capture_output=True, text=True)
    proc = subprocess.run(["git", "diff", "HEAD"], cwd=worktree, check=True, capture_output=True, text=True)
    dest_path.write_text(proc.stdout, encoding="utf-8")
    return proc.stdout


def _commit_promoted_worktree(repo_root, worktree, run_id, iteration, keep_branch=True):
    subprocess.run(["git", "add", "-A"], cwd=worktree, check=True, capture_output=True, text=True)
    msg = f"chore(ratchet): promote {run_id} iter-{iteration} canary"
    subprocess.run(
        ["git", "-c", "user.name=agent-harness-ratchet", "-c", "user.email=ratchet@local",
         "commit", "--no-verify", "-m", msg],
        cwd=worktree,
        check=True,
        capture_output=True,
        text=True,
    )
    new_rev = subprocess.run(
        ["git", "rev-parse", "HEAD"],
        cwd=worktree,
        check=True,
        capture_output=True,
        text=True,
    ).stdout.strip()
    branch_name = None
    if keep_branch:
        branch_name = f"ratchet/{run_id}-iter-{iteration}"
        subprocess.run(["git", "branch", branch_name, new_rev], cwd=repo_root, check=True, capture_output=True, text=True)
    return new_rev, branch_name


def _write_summary_md(run_dir, ledger):
    lines = [
        "# Ratchet Run Summary",
        "",
        f"Run: `{ledger['run_id']}` | Model: `{ledger['model']}` | Families: `{', '.join(ledger['families'])}`",
        f"Initial champion: `{ledger['initial_champion_ref'][:12]}` | Final champion: `{ledger['champion_ref'][:12]}`",
        f"Promotions: **{ledger['promotions']}** | Status: `{ledger['status']}`",
        "",
        "| Iter | Status | Decision | Changed files | Reason |",
        "|---:|---|---|---|---|",
    ]
    for it in ledger["iterations"]:
        files_s = ", ".join(it.get("changed_files", [])[:4]) or "-"
        if len(it.get("changed_files", [])) > 4:
            files_s += f" (+{len(it['changed_files']) - 4})"
        lines.append(
            f"| {it['iteration']} | `{it['status']}` | `{it.get('decision', '-')}` | {files_s} | {it.get('reason', '')} |"
        )
    lines.append("")
    (run_dir / "summary.md").write_text("\n".join(lines), encoding="utf-8")


def _cleanup_worktree(repo_root, worktree):
    if worktree.exists():
        subprocess.run(["git", "worktree", "remove", "--force", str(worktree)], cwd=repo_root, capture_output=True, text=True)
    subprocess.run(["git", "worktree", "prune"], cwd=repo_root, capture_output=True, text=True)


def run_ratchet(
    families,
    model,
    iterations=1,
    repeats=1,
    max_repairs=1,
    timeout=120,
    budget_seconds=480,
    improver_cmd=None,
    candidate_patch=None,
    from_evidence=None,
    allow_eval_edits=False,
    keep_branch=True,
    diagnose_only=False,
    output=None,
    repo_root=None,
    resource_limits=None,
):
    """Execute a bounded monotonic self-improvement ratchet loop."""
    if not (1 <= iterations <= 5):
        raise ValueError("iterations must be in 1..5")
    if not (1 <= repeats <= 6):
        raise ValueError("repeats must be in 1..6")
    if not (0 <= max_repairs <= 3):
        raise ValueError("max_repairs must be in 0..3")
    families = list(families)
    if not families or set(families) - set(FAMILIES):
        raise ValueError(f"families must be chosen from: {', '.join(FAMILIES)}")
    if not diagnose_only and len(families) < 2:
        raise ValueError("at least 2 families are required for monotonic promotion")

    root = Path(repo_root or base.ROOT).resolve()
    out_root = Path(output or (root / "evals/results/ratchet")).resolve()
    out_root.mkdir(parents=True, exist_ok=True)
    stamp = dt.datetime.now(dt.timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    run_dir = Path(tempfile.mkdtemp(prefix=f"ratchet-{stamp}-", dir=out_root))
    run_id = run_dir.name
    limits = resource_limits or profile()

    champion_ref = subprocess.run(
        ["git", "rev-parse", "HEAD"], cwd=root, check=True, capture_output=True, text=True
    ).stdout.strip()
    ledger = {
        "schema_version": 1,
        "run_id": run_id,
        "status": "running",
        "model": model,
        "families": families,
        "initial_champion_ref": champion_ref,
        "champion_ref": champion_ref,
        "champion_binary": None,
        "promotions": 0,
        "iterations": [],
        "started_at": base.timestamp(),
    }

    def save_ledger():
        base.save_atomic(run_dir / "ledger.json", ledger)
        _write_summary_md(run_dir, ledger)

    save_ledger()

    if diagnose_only:
        ev_path = Path(from_evidence).resolve() if from_evidence else None
        if ev_path is None:
            available()
            base.preflight(model)
            built = base.build_app()
            _, probe_manifest = campaign.run_campaign(
                built, built, run_dir / "probe", None, 1, budget_seconds, timeout, model,
                families=families, resource_limits=limits,
            )
            ev_path = next((run_dir / "probe").glob("campaign-*/campaign.json"))
        diag = diagnose_run(ev_path, role="candidate")
        brief = render_brief(diag)
        base.save_atomic(run_dir / "diagnosis.json", diag)
        (run_dir / "brief.md").write_text(brief, encoding="utf-8")
        ledger["status"] = "diagnosed"
        ledger["finished_at"] = base.timestamp()
        save_ledger()
        return run_dir, ledger

    # Pin initial champion binary.
    built_initial = root / "build/agent-harness"
    if not built_initial.is_file():
        built_initial = base.build_app()
    champion_binary = run_dir / "champion-0"
    shutil.copyfile(built_initial, champion_binary)
    champion_binary.chmod(0o500)
    ledger["champion_binary"] = str(champion_binary)
    ledger["initial_champion_sha256"] = hashlib.sha256(champion_binary.read_bytes()).hexdigest()
    save_ledger()

    prior_evidence = Path(from_evidence).resolve() if from_evidence else None
    for idx in range(1, iterations + 1):
        iter_dir = run_dir / f"iter-{idx}"
        iter_dir.mkdir()
        record = {"iteration": idx, "base_ref": ledger["champion_ref"], "status": "running", "decision": "retain", "reason": ""}

        # Step 1: Diagnose public-only signals (if evidence exists or was produced).
        if prior_evidence is not None and prior_evidence.exists():
            diag = diagnose_run(prior_evidence, role="candidate")
        else:
            diag = {
                "schema_version": 1,
                "source": "initial-champion",
                "role": "baseline",
                "case_count": 0,
                "passed_count": 0,
                "failed_count": 0,
                "findings": [],
                "cases": [],
            }
        diag_path = iter_dir / "diagnosis.json"
        brief_path = iter_dir / "brief.md"
        base.save_atomic(diag_path, diag)
        brief_path.write_text(render_brief(diag, ledger["iterations"]), encoding="utf-8")

        # Step 2: Isolated git worktree.
        wt = iter_dir / "worktree"
        try:
            subprocess.run(
                ["git", "worktree", "add", "--detach", str(wt), ledger["champion_ref"]],
                cwd=root,
                check=True,
                capture_output=True,
                text=True,
            )

            # Step 3: Propose + Stage 1 self-repair.
            attempts = 1 if candidate_patch else (1 + max_repairs)
            repair_note = None
            stage1_ok = False
            changed_files = []
            for attempt in range(attempts):
                if candidate_patch:
                    try:
                        apply_candidate_patch(wt, candidate_patch)
                    except subprocess.CalledProcessError as err:
                        record.update(status="patch_failed", decision="reject", reason=(err.stderr or str(err)).strip()[:300])
                        break
                else:
                    inv = invoke_improver(
                        wt, brief_path, diag_path, idx, champion_binary, model,
                        improver_cmd=improver_cmd, repair_note=repair_note, timeout=timeout,
                    )
                    record["last_improver_rc"] = inv["returncode"]
                changed_files, boundary_err = check_changed_files(wt, allow_eval_edits=allow_eval_edits)
                record["changed_files"] = changed_files
                if boundary_err:
                    record.update(status="boundary_rejected", decision="reject", reason=boundary_err)
                    if candidate_patch or "protected eval boundary" in boundary_err:
                        break
                    repair_note = boundary_err
                    continue
                ok, gate_out = run_stage1_gates(wt, timeout=max(timeout, 240))
                if ok:
                    stage1_ok = True
                    break
                repair_note = gate_out
                record["stage1_error"] = gate_out[-600:]
            if record["status"] in {"patch_failed", "boundary_rejected"}:
                ledger["iterations"].append(record)
                save_ledger()
                continue
            if not stage1_ok:
                record.update(status="stage1_failed", decision="reject", reason="Stage 1 gates failed")
                ledger["iterations"].append(record)
                save_ledger()
                continue

            # Step 4: Stage 2 fresh-seed paired A/B campaign.
            _export_diff(wt, iter_dir / "candidate.patch")
            cand_bin = wt / "build/agent-harness"
            if not cand_bin.is_file():
                subprocess.run(["make", "build"], cwd=wt, check=True, capture_output=True, text=True)
            camp_dir, manifest = campaign.run_campaign(
                baseline=champion_binary,
                candidate=cand_bin,
                output=iter_dir / "campaign",
                cases=None,
                repeats=repeats,
                budget=budget_seconds,
                timeout=timeout,
                model=model,
                families=families,
                resource_limits=limits,
            )
            prior_evidence = camp_dir / "campaign.json"
            record["campaign_json"] = str(prior_evidence)
            record["decision"] = manifest["decision"]
            record["reason"] = manifest.get("reason", "")

            # Step 5: Stage 3 monotonic promotion or rollback.
            if manifest["decision"] == "canary":
                shutil.copyfile(iter_dir / "candidate.patch", iter_dir / "promoted.patch")
                new_champ_bin = run_dir / f"champion-{idx}"
                shutil.copyfile(cand_bin, new_champ_bin)
                new_champ_bin.chmod(0o500)
                new_ref, branch_name = _commit_promoted_worktree(root, wt, run_id, idx, keep_branch=keep_branch)
                champion_binary = new_champ_bin
                ledger["champion_binary"] = str(new_champ_bin)
                ledger["champion_ref"] = new_ref
                ledger["promotions"] += 1
                record["promoted_ref"] = new_ref
                record["promoted_branch"] = branch_name
                record["status"] = "promoted"
            else:
                record["status"] = "not_promoted"
        finally:
            _cleanup_worktree(root, wt)

        ledger["iterations"].append(record)
        save_ledger()

    ledger["status"] = "finished"
    ledger["finished_at"] = base.timestamp()
    save_ledger()
    return run_dir, ledger


def build_parser():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--families", nargs="+", choices=FAMILIES, default=["bugfix", "edit_target", "paths"])
    parser.add_argument("--model", default="auto")
    parser.add_argument("--iterations", type=int, default=1)
    parser.add_argument("--repeats", type=int, default=1)
    parser.add_argument("--max-repairs", type=int, default=1)
    parser.add_argument("--timeout", type=int, default=120)
    parser.add_argument("--budget-seconds", type=float, default=480)
    parser.add_argument("--improver-cmd", default=None)
    parser.add_argument("--candidate-patch", type=Path, default=None)
    parser.add_argument("--from-evidence", type=Path, default=None)
    parser.add_argument("--allow-eval-edits", action="store_true")
    parser.add_argument("--no-keep-branch", action="store_true")
    parser.add_argument("--diagnose-only", action="store_true")
    parser.add_argument("--output", type=Path, default=None)
    return parser


def main(argv=None):
    args = build_parser().parse_args(argv)
    model = base.resolve_model(args.model)
    try:
        run_dir, ledger = run_ratchet(
            families=args.families,
            model=model,
            iterations=args.iterations,
            repeats=args.repeats,
            max_repairs=args.max_repairs,
            timeout=args.timeout,
            budget_seconds=args.budget_seconds,
            improver_cmd=args.improver_cmd,
            candidate_patch=args.candidate_patch,
            from_evidence=args.from_evidence,
            allow_eval_edits=args.allow_eval_edits,
            keep_branch=not args.no_keep_branch,
            diagnose_only=args.diagnose_only,
            output=args.output,
        )
    except (ValueError, OSError, subprocess.CalledProcessError) as error:
        print(f"error: {error}", file=sys.stderr)
        return 2
    print(f"Ratchet {ledger['status']} | promotions={ledger['promotions']} | champion={ledger['champion_ref'][:12]}")
    print(f"Summary: {run_dir / 'summary.md'}")
    print(f"Ledger: {run_dir / 'ledger.json'}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
