// lazygitgo-session: notes which conversation runs in a terminal of lazygitGo, so
// that it can be continued after a restart. Does nothing anywhere else.
// lazygitGo wrote this file and replaces it; remove it in its settings.
import { existsSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const AGENT = "@AGENT@";

export default function (pi: any) {
  const { LAZYGITGO_PANE_ID: pane, LAZYGITGO_AGENT_REPORTS: folder } = process.env;
  if (!pane || !folder || (AGENT === "omp" && process.env.OMPCODE === "1")) return;
  const note = (_event: unknown, ctx: any) => {
    try {
      const id = ctx?.sessionManager?.getSessionId?.();
      if (ctx?.hasUI !== false && typeof id === "string" && /^[\w.-]+$/.test(id) && existsSync(folder)) {
        writeFileSync(join(folder, `${pane}.${AGENT}`), `"session_id":"${id}"`);
      }
    } catch {}
  };
  for (const event of ["session_start", "session_switch", "agent_start"]) pi.on(event, note);
}
