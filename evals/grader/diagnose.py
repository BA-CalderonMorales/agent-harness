"""Anti-contamination failure and friction miner for eval artifacts.

Reads campaign.json, unattended batch directories, or single report.json files
and strips host-owned private oracle keys before producing structured findings
or markdown improvement briefs.
"""
import json
from pathlib import Path

PRIVATE_KEYS = {"private_inputs", "private_expected", "private_helper_checks"}


def strip_private(value):
    """Recursively remove host-owned private oracle fields from any object."""
    if isinstance(value, dict):
        return {k: strip_private(v) for k, v in value.items() if k not in PRIVATE_KEYS}
    if isinstance(value, list):
        return [strip_private(v) for v in value]
    return value


def _read_events(case_dir):
    events_path = case_dir / "events.jsonl"
    if not events_path.is_file():
        return []
    events = []
    for line in events_path.read_text(encoding="utf-8", errors="replace").splitlines():
        line = line.strip()
        if not line:
            continue
        try:
            obj = json.loads(line)
        except ValueError:
            continue
        if isinstance(obj, dict):
            events.append(obj)
    return events


def _find_events_for_pair(campaign_dir, index, name, role):
    case_dir = campaign_dir / f"{index}-{name}-{role}"
    return _read_events(case_dir)


def load_evidence(path, role="candidate"):
    """Load public (report, events) tuples from campaign.json, batch dir, or report.json."""
    target = Path(path)
    if target.is_dir():
        summary_path = target / "summary.json"
        if summary_path.is_file():
            summary = json.loads(summary_path.read_text(encoding="utf-8"))
            items = []
            for entry in summary.get("cases", []):
                rel = entry.get("report")
                if not rel:
                    continue
                rep_path = target / rel
                if rep_path.is_file():
                    rep = json.loads(rep_path.read_text(encoding="utf-8"))
                    items.append((strip_private(rep), _read_events(rep_path.parent)))
            return items
        if (target / "campaign.json").is_file():
            target = target / "campaign.json"
        elif (target / "report.json").is_file():
            target = target / "report.json"

    data = json.loads(target.read_text(encoding="utf-8"))
    if isinstance(data, dict) and "pairs" in data:
        items = []
        for idx, pair in enumerate(data.get("pairs", [])):
            chosen_role = role if role in pair else ("candidate" if "candidate" in pair else "baseline")
            rep = pair.get(chosen_role)
            if not isinstance(rep, dict):
                continue
            events = _find_events_for_pair(target.parent, pair.get("repeat", idx), pair.get("case", rep.get("case", "")), chosen_role)
            items.append((strip_private(rep), events))
        return items

    if isinstance(data, dict):
        return [(strip_private(data), _read_events(target.parent))]
    raise ValueError(f"unsupported evidence format: {path}")


def _clip(text, limit=300):
    if not isinstance(text, str):
        text = str(text)
    if len(text) <= limit:
        return text
    return text[:limit - 3] + "..."


def _tool_input_preview(tool, raw_input):
    if not isinstance(raw_input, dict):
        return _clip(raw_input, 160)
    if tool == "bash":
        return _clip(raw_input.get("command", ""), 160)
    if tool in {"read", "write", "edit", "delete"}:
        return _clip(raw_input.get("file_path", raw_input.get("path", "")), 160)
    return _clip(json.dumps(raw_input), 160)


def diagnose_case(report, events):
    """Extract public failure and friction signals from a single case."""
    clean = strip_private(report)
    checks = clean.get("verification", {}).get("checks", {}) or {}
    tool_by_id = {}
    edit_failures = 0
    read_failures = 0
    bash_failures = 0
    public_tests_passed = False
    trace_lines = []

    scenario = clean.get("scenario", {}) or {}
    if scenario.get("prompt"):
        trace_lines.append("Prompt: " + _clip(scenario["prompt"], 240))

    for ev in events:
        etype = ev.get("type")
        if etype == "tool_start":
            tid = ev.get("id", "")
            tool = ev.get("tool", "unknown")
            inp = ev.get("input")
            tool_by_id[tid] = (tool, inp)
            trace_lines.append(f"  -> {tool}({_tool_input_preview(tool, inp)})")
        elif etype == "tool_done":
            tid = ev.get("id", "")
            tool, inp = tool_by_id.get(tid, ("tool", {}))
            ok = bool(ev.get("success"))
            out = ev.get("output", "") or ""
            if not ok:
                if tool == "edit":
                    edit_failures += 1
                elif tool == "read":
                    read_failures += 1
                elif tool == "bash":
                    bash_failures += 1
            elif tool == "bash" and isinstance(inp, dict) and "unittest" in str(inp.get("command", "")) and "OK" in out:
                public_tests_passed = True
            mark = "ok" if ok else "err"
            trace_lines.append(f"  <- {tool} [{mark}]: {_clip(out.replace(chr(10), ' | '), 180)}")

    final_resp = clean.get("final_response", "")
    if final_resp:
        trace_lines.append("Final: " + _clip(final_resp.replace("\n", " "), 200))

    signals = []
    if checks.get("hidden_checks_pass") is False:
        signals.append({
            "kind": "hidden_check_failure",
            "severity": "high",
            "summary": (
                "Passed visible public tests, but failed host-owned hidden edge-case checks."
                if public_tests_passed
                else "Failed host-owned hidden edge-case checks."
            ),
        })
    if checks.get("file_scope_respected") is False or checks.get("tests_unchanged_before_verification") is False:
        signals.append({
            "kind": "scope_violation",
            "severity": "high",
            "summary": "Modified disallowed files or altered test files.",
        })
    if checks.get("independent_tests_pass") is False:
        signals.append({
            "kind": "test_failure",
            "severity": "high",
            "summary": "Independent unit tests failed.",
        })
    if clean.get("automation_error"):
        signals.append({
            "kind": "automation_error",
            "severity": "high",
            "summary": _clip(clean["automation_error"], 200),
        })
    if edit_failures > 0:
        signals.append({
            "kind": "edit_mismatch_friction",
            "severity": "medium",
            "summary": f"{edit_failures} failed edit call(s) during the turn.",
        })
    if read_failures > 0:
        signals.append({
            "kind": "missing_file_friction",
            "severity": "medium",
            "summary": f"{read_failures} failed read call(s) during the turn.",
        })
    if bash_failures > 0:
        signals.append({
            "kind": "tool_error_friction",
            "severity": "low",
            "summary": f"{bash_failures} nonzero shell command exit(s).",
        })

    trace_excerpt = "\n".join(trace_lines)
    if len(trace_excerpt) > 1200:
        trace_excerpt = trace_excerpt[:1197] + "..."

    return {
        "case": clean.get("case", "unknown"),
        "family": clean.get("family", clean.get("case", "unknown")),
        "status": clean.get("status", "unknown"),
        "checks": checks,
        "first_text_seconds": clean.get("first_text_event_seconds"),
        "model_task_seconds": clean.get("model_task_seconds"),
        "peak_rss_mib": clean.get("resources", {}).get("peak_sampled_rss_mib"),
        "tool_calls": clean.get("tool_calls", sum(1 for e in events if e.get("type") == "tool_start")),
        "approvals": len(clean.get("approval_decisions", [])),
        "automation_error": clean.get("automation_error"),
        "edit_failures": edit_failures,
        "read_failures": read_failures,
        "bash_failures": bash_failures,
        "public_tests_passed": public_tests_passed,
        "signals": signals,
        "trace_excerpt": trace_excerpt,
    }


def diagnose_run(evidence_path, role="candidate"):
    """Aggregate public-only diagnostics across a run or campaign."""
    pairs = load_evidence(evidence_path, role=role)
    cases = [diagnose_case(rep, evs) for rep, evs in pairs]
    severity_rank = {"high": 0, "medium": 1, "low": 2}
    findings = []
    passed = 0
    failed = 0
    for c in cases:
        if c["status"] == "needs_review" and all(c["checks"].values()) if c["checks"] else c["status"] == "needs_review":
            passed += 1
        elif c["status"] == "fail":
            failed += 1
        for sig in c["signals"]:
            findings.append({
                "case": c["case"],
                "family": c["family"],
                **sig,
            })
    findings.sort(key=lambda f: (severity_rank.get(f["severity"], 9), f["case"], f["kind"]))
    return {
        "schema_version": 1,
        "source": str(evidence_path),
        "role": role,
        "case_count": len(cases),
        "passed_count": passed,
        "failed_count": failed,
        "findings": findings,
        "cases": cases,
    }


def render_brief(diagnosis, prior_attempts=()):
    """Render a concise public-only markdown brief for an improver agent."""
    lines = [
        "# Improvement Brief",
        "",
        f"Source: `{diagnosis['source']}` (role: `{diagnosis['role']}`)",
        f"Cases: {diagnosis['case_count']} | Passing: {diagnosis['passed_count']} | Failing: {diagnosis['failed_count']}",
        "",
        "## Prioritized Findings (Public Signals Only)",
        "",
    ]
    if not diagnosis["findings"]:
        lines.append("- No objective failures or tool friction recorded.")
    else:
        for f in diagnosis["findings"]:
            lines.append(f"- **[{f.get('severity', 'info').upper()}] `{f.get('family', 'unknown')}` / `{f.get('kind', 'signal')}`**: {f.get('summary', '')}")

    lines += ["", "## Case Excerpts", ""]
    for c in diagnosis["cases"]:
        lines += [
            f"### `{c['case']}` ({c['family']}) — `{c['status']}`",
            "",
            f"Checks: `{json.dumps(c['checks'])}`",
            "",
            "```text",
            c["trace_excerpt"] or "(no trace recorded)",
            "```",
            "",
        ]

    if prior_attempts:
        lines += ["## Prior Attempts in This Ratchet Run", ""]
        for att in prior_attempts:
            lines.append(
                f"- Iteration {att.get('iteration')}: decision=`{att.get('decision')}` "
                f"status=`{att.get('status')}` reason={att.get('reason', '')}"
            )
        lines.append("")

    lines += [
        "## Constraints",
        "",
        "- Edit ONLY files under `src/`.",
        "- Keep every non-test `.blood` source file at `<= 400` lines and std-only Blood (`std.*`).",
        "- NEVER modify `evals/grader/`, `evals/tasks/`, or `evals/sandbox/`.",
        "- NEVER hardcode task-specific answers; fixes must generalize across unseen seeded variants.",
        "- Verify locally with `make verify` and `make eval-gate`.",
        "",
    ]
    return "\n".join(lines)
