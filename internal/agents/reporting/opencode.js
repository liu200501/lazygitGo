// lazygitgo-session: notes which conversation runs in a terminal of lazygitGo, so
// that it can be continued after a restart, and whether it is at work, asks for
// something or is done. Does nothing anywhere else.
// lazygitGo wrote this file and replaces it; remove it in its settings.
import { existsSync, renameSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const AGENT = "@AGENT@";

function write(name, text) {
  const { LAZYGITGO_PANE_ID: pane, LAZYGITGO_AGENT_REPORTS: folder } = process.env;
  if (!pane || !folder) return true;
  const file = join(folder, `${pane}.${name}`);
  try {
    if (!existsSync(folder)) return true;
    writeFileSync(`${file}.new`, text);
    renameSync(`${file}.new`, file);
    return true;
  } catch {}
  try {
    writeFileSync(file, text);
    return true;
  } catch {}
  return false;
}

function note(id) {
  if (typeof id === "string" && /^ses_\w+$/.test(id)) write(AGENT, `"session_id":"${id}"`);
}

// The process says whose state it is: a server may be another's.
let told;
function tell(state) {
  if (state !== told && write(`${AGENT}.state`, JSON.stringify({ state, pid: process.pid }))) told = state;
}

export const LazygitGoSession = async () => {
  // The background server of OpenCode 2 has the environment of the terminal that
  // happened to start it, and the conversations of all of them.
  if (process.argv.includes("serve")) return {};
  const children = new Set();
  const busy = new Set();
  const asked = new Map();
  const publish = () => tell(asked.size > 0 ? "blocked" : busy.size > 0 ? "working" : "idle");
  const rests = (id) => {
    busy.delete(id);
    // One that was stopped answers its open questions no more.
    for (const [question, session] of asked) if (session === id) asked.delete(question);
  };
  const at = process.argv.findIndex((word) => word === "--session" || word === "-s");
  if (at > 0) note(process.argv[at + 1]);
  publish();
  return {
    event: async ({ event }) => {
      const said = event?.properties;
      const session = said?.info;
      switch (event?.type) {
        case "session.created":
        case "session.updated":
          if (session?.parentID) children.add(session.id);
          else if (event.type === "session.created") note(session?.id);
          return;
        case "session.status":
          if (said?.status?.type === "idle") rests(said.sessionID);
          else if (said?.status?.type === "busy" || said?.status?.type === "retry") busy.add(said.sessionID);
          break;
        case "session.idle":
          rests(said?.sessionID);
          break;
        case "session.deleted":
          rests(session?.id ?? said?.sessionID);
          break;
        case "permission.asked":
        case "permission.updated":
        case "question.asked":
          if (said?.id) asked.set(said.id, said.sessionID);
          break;
        case "permission.replied":
        case "question.replied":
        case "question.rejected":
          asked.delete(said?.requestID ?? said?.permissionID);
          break;
        default:
          return;
      }
      publish();
    },
    "chat.message": async (input) => {
      if (!children.has(input?.sessionID)) note(input?.sessionID);
      if (input?.sessionID) busy.add(input.sessionID);
      publish();
    },
  };
};
