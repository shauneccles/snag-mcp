"""Summarises an agent-bench run: per task, the skill, the snag calls, the
calls that failed, the time, and the context and output tokens; the answers go
to answers.md beside it.

    python3 scripts/agent-bench/report.py OUTDIR
"""

import json
import re
import sys
from collections import Counter
from pathlib import Path


def task(runs: Path, n: str) -> dict:
    events = [json.loads(line) for line in (runs / f"{n}.jsonl").read_text().splitlines() if line.strip()]
    calls: Counter[str] = Counter()
    skill, answer, seen = False, "", set()
    peak = out_tokens = 0
    for e in events:
        if e.get("type") not in ("assistant", "user"):
            continue
        msg = e.get("message") or {}
        usage, mid = msg.get("usage"), msg.get("id")
        if usage and mid and mid not in seen:
            seen.add(mid)
            out_tokens += usage.get("output_tokens") or 0
            peak = max(peak, sum(usage.get(k) or 0 for k in ("input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens")))
        content = msg.get("content")
        if not isinstance(content, list):
            continue
        for part in content:
            if part.get("type") == "tool_use":
                name = part.get("name", "")
                if name.startswith("mcp__snag__"):
                    calls[name.removeprefix("mcp__snag__")] += 1
                if name == "Skill":
                    skill = True
            elif part.get("type") == "text" and e["type"] == "assistant":
                answer = part["text"]
    debug = (runs / f"{n}.debug").read_text(errors="replace") if (runs / f"{n}.debug").exists() else ""
    failed = Counter(re.findall(r"Tool '([a-z_]+)' failed[^\n]*?: ([^\n]{0,60})", debug))
    secs = (runs / f"{n}.secs").read_text().strip() if (runs / f"{n}.secs").exists() else "?"
    return {"n": n, "skill": skill, "calls": calls, "failed": failed, "secs": secs, "peak": peak, "out": out_tokens, "answer": answer}


def main() -> None:
    out = Path(sys.argv[1])
    runs = out / "runs"
    ns = sorted({p.stem for p in runs.glob("*.jsonl")}, key=int)
    rows = [task(runs, n) for n in ns]
    print("| Task | Skill | snag calls | Failed | Seconds | Peak context | Output tokens |")
    print("|---|---|---|---|---|---|---|")
    for r in rows:
        calls = ", ".join(f"{k} {v}" for k, v in sorted(r["calls"].items())) or "none"
        failed = ", ".join(f"{t} {why} x{c}" for (t, why), c in r["failed"].items()) or "-"
        print(f"| {r['n']} | {'yes' if r['skill'] else 'no'} | {sum(r['calls'].values())}: {calls} | {failed} | {r['secs']} | {r['peak']} | {r['out']} |")
    total = sum(sum(r["calls"].values()) for r in rows)
    print(f"\n{len(rows)} tasks, {total} snag calls, {sum(sum(r['failed'].values()) for r in rows)} failed.")
    (out / "answers.md").write_text("".join(f"## Task {r['n']}\n\n{(runs / (r['n'] + '.prompt')).read_text()}\n\n{r['answer']}\n\n" for r in rows))


if __name__ == "__main__":
    main()
