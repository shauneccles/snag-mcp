# Agent benchmark

Fourteen shopping tasks, each put to its own Claude Code session with snag-mcp as
the only MCP server, to see how an agent gets on with the tools and the
skills: how many calls a task takes, which fail, how long it runs
and what it answers. Run it before and after a change to the tools, their
descriptions or the skill, and compare.

The sessions are interactive, in a detached tmux, because Claude Code loads
skills from MCP servers only in interactive sessions (not `claude -p`). A Stop
hook marks each one done. The tasks call the live site, one session at a time by
default. Fourteen tasks is a few hundred requests: a run with two lanes, one task of
which checked 28 stores one by one, brought on 429s with a five-minute
Retry-After that were still coming half an hour later. Leave it at one lane, and
leave an hour between runs.

```sh
go build -o /tmp/snag-mcp ./cmd/snag-mcp
BENCH_CONFIG=~/.config/snag-mcp/config.json BENCH_OTHER_STORE=Mentone \
  scripts/agent-bench/run.sh /tmp/snag-mcp /tmp/bench          # all fourteen
scripts/agent-bench/run.sh /tmp/snag-mcp /tmp/bench 7 10       # some
python3 scripts/agent-bench/report.py /tmp/bench               # the table again
```

- `BENCH_CONFIG`: a config with a location and a preferred store (`snag-mcp
  -set-location 3194 -set-store Mentone` writes one). The run uses a copy.
- `BENCH_OTHER_STORE`: a nearby store that is not the preferred one, for the
  task that names another store.
- `BENCH_MODEL` (`sonnet`), `BENCH_EFFORT` (`low`), `BENCH_LANES` (1).
- `BENCH_WS`: the directory the sessions run in (`OUTDIR/ws`). Claude Code
  asks once whether to trust a new directory: open `claude` there by hand
  first, or point this at one it already trusts.

Needs `claude`, `tmux` and `python3`. `OUTDIR/runs` keeps each task's
transcript (`N.jsonl`), MCP debug log, final screen and time; `answers.md`
has the answers to read. The transcripts and answers hold real stores and
prices: keep them out of the repo.
