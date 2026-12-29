---
name: lazygitgo
description: "Work with the terminals of lazygitGo: open splits, tabs and workspaces, run and read commands in them, and start, prompt and wait for other coding agents. Use only when the user asks for this or mentions lazygitGo's terminals, not merely because a task could use a second terminal or run in parallel. Needs LAZYGITGO_PANE_ID to be set."
---

# lazygitGo's terminals

First see that you run in one:

```bash
test -n "$LAZYGITGO_PANE_ID"
```

If not, say so and stop. Then use the `lazygitgo` program. If it is not found, its path is in `$LAZYGITGO_BIN`. In WSL it is `lazygitgo.exe`.

`lazygitgo agent --help` and `lazygitgo pane --help` list every command with its options; `tab`, `workspace` and `integration` have the same. Follow them rather than guess.

## What there is

- A **workspace** (or a repository) has tabs, a **tab** has panes, and a **pane** is one terminal.
- An **agent** is a coding agent that runs in a pane. Its target is its name, its pane's ID, or its kind (`codex`) while only one of that kind runs.
- Your own places are in `$LAZYGITGO_PANE_ID` and `$LAZYGITGO_WORKSPACE_ID`.

Answers are JSON: take IDs from `.result`, and never make one up. `read` prints plain text. The exit code is 0 for done, 1 for a failure (its code is in `.error` on the error output) and 2 for a command said wrong.

## Run something beside you

```bash
pane=$(lazygitgo pane split --direction right | jq -r .result.pane.pane_id)
lazygitgo pane run "$pane" "go test ./..."
lazygitgo pane wait-output "$pane" --regex '^(ok|FAIL)' --timeout 120000
lazygitgo pane read "$pane" --lines 60
```

The command you typed is part of the text, so wait for something it does not contain. A tab of its own comes from `lazygitgo tab create --label tests`, and the terminal in it is `.result.root_pane.pane_id`.

## Work with another agent

```bash
lazygitgo agent list
lazygitgo agent start reviewer --kind codex --pane "$pane"
lazygitgo agent prompt reviewer "Review the last commit" --wait --timeout 600000
lazygitgo agent read reviewer --lines 80
```

`agent start` needs a pane at its prompt, and returns once the agent is ready. After it, use the name you gave. The user sees it below you in the list of agents.

States: `idle` and `done` can take a prompt, `working` is busy, `blocked` waits for an answer or a permission, `unknown` says nothing. When an agent is `blocked`, read its terminal and tell the user what it asks. Answer with `agent send-keys` only if the user told you to decide such things.

## Rules

- Leave what the user looks at alone: do not pass `--focus` unless they ask to see it.
- Send nothing to panes and agents you did not start, unless the user names them.
- Close only what you opened (`pane close`, `tab close`), once its output is no longer needed. Closing does not ask, and ends what runs there.
- Give every wait a `--timeout`, in milliseconds.
