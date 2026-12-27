// lazygitgo-session: notes which conversation runs in a terminal of lazygitGo, so
// that it can be continued after a restart. Does nothing anywhere else.
// lazygitGo wrote this file and replaces it; remove it in its settings.
import { existsSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const AGENT = "@AGENT@";

function note(id) {
  const { LAZYGITGO_PANE_ID: pane, LAZYGITGO_AGENT_REPORTS: folder } = process.env;
  if (!pane || !folder || typeof id !== "string" || !/^ses_\w+$/.test(id)) return;
  try {
    if (existsSync(folder)) writeFileSync(join(folder, `${pane}.${AGENT}`), `"session_id":"${id}"`);
  } catch {}
}

export const LazygitGoSession = async () => {
  const children = new Set();
  const at = process.argv.findIndex((word) => word === "--session" || word === "-s");
  if (at > 0) note(process.argv[at + 1]);
  return {
    event: async ({ event }) => {
      const session = event?.properties?.info;
      if (event?.type !== "session.created" && event?.type !== "session.updated") return;
      if (session?.parentID) children.add(session.id);
      else if (event.type === "session.created") note(session?.id);
    },
    "chat.message": async (input) => {
      if (!children.has(input?.sessionID)) note(input?.sessionID);
    },
  };
};
