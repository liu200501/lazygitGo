"""lazygitgo-session: notes which conversation runs in a terminal of lazygitGo, so
that it can be continued after a restart. Does nothing anywhere else.
lazygitGo wrote this file and replaces it; remove it in its settings."""

import os
import re


def _note(**said):
    pane = os.environ.get("LAZYGITGO_PANE_ID", "")
    folder = os.environ.get("LAZYGITGO_AGENT_REPORTS", "")
    session = said.get("session_id")
    if said.get("platform") not in ("cli", "tui") or not pane or not os.path.isdir(folder):
        return
    if not isinstance(session, str) or not re.fullmatch(r"[\w.-]+", session):
        return
    try:
        with open(os.path.join(folder, pane + ".hermes"), "w", encoding="utf-8") as out:
            out.write('"session_id":"%s"' % session)
    except OSError:
        pass


def register(ctx):
    for event in ("on_session_start", "on_session_reset", "pre_llm_call"):
        ctx.register_hook(event, _note)
