#!/usr/bin/env bash
# Runs the agent benchmark: each task in tasks.txt in its own interactive Claude
# Code session (MCP skills load only in interactive sessions, not claude -p),
# with snag-mcp the only MCP server. See README.md.
#
#   scripts/agent-bench/run.sh BINARY OUTDIR [TASK...]
set -euo pipefail
bin=$(realpath "$1"); out=$(realpath -m "$2"); shift 2
here=$(dirname "$(realpath "$0")")
: "${BENCH_CONFIG:?a snag-mcp config.json with a location and a preferred store}"
: "${BENCH_OTHER_STORE:?a nearby store that is not the preferred one, by name}"
model=${BENCH_MODEL:-sonnet} effort=${BENCH_EFFORT:-low} lanes=${BENCH_LANES:-1}
ws=${BENCH_WS:-$out/ws}
mkdir -p "$out/runs" "$ws"
# A copy, so a task that calls set_location changes nothing outside the run.
cp "$BENCH_CONFIG" "$out/config.json"
printf '{"mcpServers":{"snag":{"type":"stdio","command":"%s","args":["-config","%s"],"env":{}}}}\n' "$bin" "$out/config.json" > "$out/mcp.json"
sock=agent-bench-$$

run_task() {
	local n=$1 prompt=$2 sid start settings
	sid=$(cat /proc/sys/kernel/random/uuid)
	rm -f "$out/runs/$n".*
	echo "$sid" > "$out/runs/$n.sid"
	printf '%s' "$prompt" > "$out/runs/$n.prompt"
	settings='{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"touch '"$out/runs/$n.done"'"}]}]}}'
	cat > "$out/runs/$n.sh" <<EOF
cd "$ws"
exec claude --model $model --effort $effort --session-id $sid --setting-sources project,local \\
  --strict-mcp-config --mcp-config "$out/mcp.json" --settings '$settings' \\
  --debug=mcp --debug-file "$out/runs/$n.debug" \\
  --allowedTools=mcp__snag,Skill,ReadMcpResourceTool,ListMcpResourcesTool \\
  --disallowedTools=Bash,Write,Edit,NotebookEdit,WebFetch,WebSearch,Agent \\
  "\$(cat "$out/runs/$n.prompt")"
EOF
	start=$(date +%s)
	env -u TMUX tmux -L "$sock" new-session -d -s "t$n" -x 220 -y 60 "bash -l $out/runs/$n.sh"
	for _ in $(seq 1 96); do # 8 minutes
		[ -e "$out/runs/$n.done" ] && break
		sleep 5
	done
	echo $(( $(date +%s) - start )) > "$out/runs/$n.secs"
	env -u TMUX tmux -L "$sock" capture-pane -p -t "t$n" -S -300 > "$out/runs/$n.pane" 2>/dev/null || true
	env -u TMUX tmux -L "$sock" kill-session -t "t$n" 2>/dev/null || true
	local tr; tr=$(find ~/.claude/projects -name "$sid.jsonl" 2>/dev/null | head -1)
	[ -n "$tr" ] && cp "$tr" "$out/runs/$n.jsonl"
	echo "task $n: $([ -e "$out/runs/$n.done" ] && echo done || echo TIMED OUT) in $(cat "$out/runs/$n.secs") s"
}

mapfile -t lines < <(grep -v '^#' "$here/tasks.txt" | grep .)
want=("$@")
todo=()
for line in "${lines[@]}"; do
	n=${line%%$'\t'*}
	if [ ${#want[@]} -eq 0 ] || printf '%s\n' "${want[@]}" | grep -qx "$n"; then todo+=("$line"); fi
done
# Lanes run side by side; each lane runs its tasks one after another, so at
# most $lanes sessions call the site at once.
for ((lane = 0; lane < lanes; lane++)); do
	(
		for ((i = lane; i < ${#todo[@]}; i += lanes)); do
			line=${todo[i]}
			run_task "${line%%$'\t'*}" "$(printf '%s' "${line#*$'\t'}" | sed "s/\$OTHER_STORE/$BENCH_OTHER_STORE/g")"
		done
	) &
done
wait
env -u TMUX tmux -L "$sock" kill-server 2>/dev/null || true
python3 -I "$here/report.py" "$out"
