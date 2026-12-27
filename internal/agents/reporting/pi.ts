// lazygitgo-session: notes which conversation runs in a terminal of lazygitGo, so
// that it can be continued after a restart, and whether it is at work, asks for
// something or is done. Does nothing anywhere else.
// lazygitGo wrote this file and replaces it; remove it in its settings.
import { existsSync, renameSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const AGENT = "@AGENT@";

export default function (pi: any) {
  const { LAZYGITGO_PANE_ID: pane, LAZYGITGO_AGENT_REPORTS: folder } = process.env;
  if (!pane || !folder || (AGENT === "omp" && process.env.OMPCODE === "1")) return;

  const write = (name: string, text: string): boolean => {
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
  };
  const note = (ctx: any) => {
    try {
      const id = ctx?.sessionManager?.getSessionId?.();
      if (ctx?.hasUI !== false && typeof id === "string" && /^[\w.-]+$/.test(id)) write(AGENT, `"session_id":"${id}"`);
    } catch {}
  };

  // Only one that has the terminal tells its state, not one that another runs.
  let shown = false;
  let working = false;
  let questions = 0;
  let told: string | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const publish = () => {
    const state = questions > 0 ? "blocked" : working ? "working" : "idle";
    if (shown && state !== told && write(`${AGENT}.state`, JSON.stringify({ state, pid: process.pid }))) told = state;
  };
  const busy = (ctx: any): boolean => {
    try {
      return ctx?.isIdle?.() === false;
    } catch {
      return false;
    }
  };
  const rest = (ctx: any, wait: number) => {
    clearTimeout(timer);
    timer = setTimeout(() => {
      if (busy(ctx)) return rest(ctx, 1000);
      working = false;
      questions = 0;
      publish();
    }, wait);
    timer.unref?.();
  };
  const begin = (_event: unknown, ctx: any) => {
    note(ctx);
    shown = ctx?.hasUI !== false && (ctx?.mode === undefined || ctx.mode === "tui");
    clearTimeout(timer);
    working = busy(ctx);
    questions = 0;
    publish();
  };
  const ask = (more: number) => {
    questions = Math.max(0, questions + more);
    publish();
  };

  pi.on("session_start", begin);
  pi.on("session_switch", begin);
  pi.on("agent_start", (_event: unknown, ctx: any) => {
    note(ctx);
    clearTimeout(timer);
    working = true;
    publish();
  });
  pi.on("agent_settled", (_event: unknown, ctx: any) => rest(ctx, 0));
  pi.on("agent_end", (event: any, ctx: any) => {
    if (event?.willContinue === true) return;
    // After an error it may try again by itself.
    const last = Array.isArray(event?.messages) ? event.messages.findLast((one: any) => one?.role === "assistant") : undefined;
    rest(ctx, last?.stopReason === "error" ? 3000 : 300);
  });
  pi.on("tool_approval_requested", () => ask(1));
  pi.on("tool_approval_resolved", () => ask(-1));
  pi.on("tool_execution_start", (event: any) => event?.toolName === "ask" && ask(1));
  pi.on("tool_execution_end", (event: any) => event?.toolName === "ask" && ask(-1));
}
