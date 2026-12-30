#!/bin/sh
# lazygitgo-session: notes which conversation runs in a terminal of lazygitGo, so
# that it can be continued after a restart, and what the agent is doing where it
# says so. Does nothing anywhere else.
# lazygitGo wrote this file and replaces it; remove it in its settings.
agent="$1"
state="$2"
if [ -n "$LAZYGITGO_PANE_ID" ] && [ -d "$LAZYGITGO_AGENT_REPORTS" ]; then
  report="$LAZYGITGO_AGENT_REPORTS/$LAZYGITGO_PANE_ID.$agent"
  if tr '\r\n' '  ' | grep -oE '"(session_?[iI]d|conversation_?[iI]d|agent_id)" *: *"[^"\\]*"' >"$report.$$" 2>/dev/null; then
    mv -f "$report.$$" "$report" 2>/dev/null
  fi
  if [ -n "$state" ]; then
    printf '{"state":"%s"}' "$state" >"$report.$$" 2>/dev/null && mv -f "$report.$$" "$report.state" 2>/dev/null
  fi
  rm -f "$report.$$" 2>/dev/null
fi
case "$agent" in cursor | agy) printf '{}\n' ;; esac
exit 0
