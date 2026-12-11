---
name: handoff
description: "KRAKEN-LEVEL copy (repo-owned, materialized into cell worktrees). Hand your work over without losing it: write a handoff doc into the set root, then either compact yourself and read it back (default) or spawn the continuation agents the operator describes and keep going. Use when `/handoff` is typed into your pane — by the operator, or by kraken itself once your context passes 75%; `/handoff resume` is the step you type into your own pane and never the operator's. When the arguments say the work goes to a NEW kraken cell or job, the skill files that job itself (`kraken job draft` + `kraken cell submit`) instead of waiting for the operator to."
disable-model-invocation: true
argument-hint: "[resume | how to continue: agents, slices, instructions | hand <slice> to a new cell <slug>]"
---

# Handoff — Compaction With A Written Record

> **Kraken-level copy** — loaded from `.claude/skills/handoff/` in this worktree. If the harness header says `Base directory ... ~/.claude/skills/handoff`, a personal copy shadowed this one (personal beats project on a name collision).

A compaction keeps a summary; a handoff keeps a document. `/handoff` writes the document first, so whoever continues — you after compaction, or fresh teammates — starts from a record you chose rather than one a summarizer chose. It is not a phase: it changes no stage badge and no gate, and after it you are in exactly the phase you left. Four modes, by `$ARGUMENTS`:

| `$ARGUMENTS` | Mode | Who continues |
|---|---|---|
| empty | self | you, compacted |
| `resume` | resume | you, just compacted — read the doc and go on |
| hands work that ships on its own to other agents: one agent per fix, per item or per PR (`to other agents for each of the p0 fixes`), or names a new kraken cell or job (`to a new cell`, `as its own job`) | cell | one kraken cell per item, each FILED by you with `kraken job draft` + `kraken cell submit`; you keep your context and go on |
| names teammates or subagents, or hands out pieces of the change this cell is building, which land on this cell's branch and PR | spawn | the teammates {{operator}} described; you keep your context and wait on them |

When the arguments say only "agents" and either reading fits, take cell mode: a kraken cell has its own worktree, branch, PR and board card, and a teammate has none of them. Work that needs its own worktree or its own PR is never a teammate's.

Who typed it does not change the procedure: kraken's daemon types a bare `/handoff` into zeus' pane when the cell's statusline reports the context at or above 75%, and that runs self mode exactly as {{operator}}'s would.

## 1. Write the handoff doc

Path: `<set root>/80-handoff.md` when you are zeus; `<set root>/80-handoff-<your agent name>.md` when you are a teammate. The set root is the SET ROOT your brief names (in a cell: `<cellDir>/artifacts/`). Overwrite any existing one. Write it with the `Write` tool, never through a Bash heredoc: a heredoc routes the doc's prose through Bash, where a repo's guardrail hooks text-match the whole command string, so a Gotchas sentence that merely NAMES a commit command trips the commit guard and the whole doc is paid for again — two leads in one day, each writing the same gotcha into the same section, each blocked and each re-sent. The doc lives outside the repo, so `/do`'s Edit-tool rule for repo files does not cover it; this rule does. Like every artifact in the set root, it is written under `.claude/skills/humanizer/SKILL.md`: the pass is mandatory on every artifact {{operator}} reads, so Read it in full before writing the first artifact of the session (once per session and again after a compaction: skip the Read when you already read it since your last compaction), write in its embedded mode (final text only), and run its check over the doc before it lands in the set root. It edits wording, never content: every path, SHA, PR, id, agent name and timestamp stays as it is, and the skill-fixed formats stay verbatim (the title line, the numbered sections below, the closing lines). Sections in this order, each paragraph ONE source line (never hard-wrapped), absolute paths, question ids as `Q<n>`, never a secret's value:

1. `# Handoff — <job slug> — <ISO timestamp>` then one sentence: the FIRST thing the continuer must do. The timestamp is the output of `date -u +%FT%TZ`, pasted — never typed from memory: a typed one comes out rounded to a minute that is not the Write's, and the continuer reads it as the moment the doc was true.
2. **Goal** — the job in two sentences.
3. **Where we are** — phase, gate, the last line you put on the board.
4. **Done** — what shipped, with paths, PRs, commit SHAs.
5. **In flight** — every live teammate by name with its report path and what it owes; open question ids; feedback notes not yet acted on; any armed watch and what it waits on.
6. **Next steps** — in order, the first one concrete enough to start cold.
7. **Decisions and why** — what you chose, what would reverse it.
8. **Gotchas** — dead ends, flaky commands, anything that cost a round.
9. **Read first** — the files whose content the continuer needs in context, with line ranges.
10. Spawn mode only: `## Agent: <name>` per continuation agent — its slice, its brief's essentials, its report path.
11. Cell mode only: `## Agent: new cell <slug>` — the slice, the measured facts or evidence it must change, its constraints, and an acceptance test a cold reader can run; this section becomes the new job's spec.

## 2a. Self mode: compact and resume

Type two commands into your own pane with kraken's own send verb, one call each, in this order:

- `kraken s . "/compact Keep one sentence: the handoff doc is <absolute path to 80-handoff.md>; read it before anything else."`
- `kraken s . "/handoff resume"`

Then say the closing line (section 4) and END YOUR TURN with no further tool call. Claude Code holds both commands until the turn ends and runs them in order: the compaction, then this skill in resume mode. Never type the resume as plain prose — a plain message is delivered INSIDE the running turn, before the compaction, and is lost to it (measured 2026-10-08). `kraken s .` resolves the pane you are typing from through `$TMUX_PANE` and refuses while a permission or question prompt is open: answer or dismiss the prompt first, then retry.

## 2b. Spawn mode: hand to teammates and keep going

Read {{operator}}'s `$ARGUMENTS` as the plan: how many agents, their names if given, how the remaining work splits, any instructions. Write the doc with one `## Agent:` section each. Spawn every continuation agent as a TEAMMATE — an Agent call with a `name` and `model: opus` — whose brief is: the doc's absolute path, its own section's name, the file-output contract (its report path, outside the repo), the zsh dialect line, and the `kraken mm get --file` lookup as available for the files it will cite. Names: the one {{operator}} gave; else the crew role the work matches (`hephaestus-<slice>` for code, `hermes-<id>` for a figure); else `relay-<n>`. Record each name and report path in the doc's **In flight** section. You do NOT compact yourself in this mode (the operator's decision, Q2 of job 548): say the closing line, then wait on the report paths per the wait protocol in `.claude/skills/do/SKILL.md` step 4 — one background until-loop over every report path, then end the turn.

## 2c. Cell mode: file the new cell yourself and keep going

{{operator}}'s `$ARGUMENTS` say the remaining work goes to a NEW kraken cell or job ("hand the X fix to a new kraken cell", "spin this off as its own job"), or to other agents for work that ships on its own ("to other agents for each of the p0 fixes"). Several items mean several cells: one `## Agent: new cell <slug>` section, one draft and one submit per item, with steps 1 to 3 run for each. Never build the worktrees yourself and spawn teammates into them; kraken makes a cell's worktree when the cell starts. Submit at most five cells at a time, since each one starts a full crew on {{operator}}'s machine: leave the rest as drafts, name them in the doc's **In flight** and in your final message, and submit the next one as each running cell stops. Do not wait for {{operator}} to file it — a cell that stops at "the operator files the new cell" has measured as a stall (job 570, 2026-10-13: the lead wrote the slice, set a load estimate and went idle; the operator's next message was "do the handoff and amend the skill so that you remember to do so next time"). The procedure:

1. Write the doc with its `## Agent: new cell <slug>` section (section 1, item 11). Pick the slug yourself: `<system>-<slice>`, lowercase kebab, unique among `kraken job list`'s active slugs.
2. Write the job text to a scratch file with the `Write` tool (the heredoc hazard in section 1 applies to it too) — frontmatter then spec — and file it with `kraken job draft <slug> < <file>` (the full `kraken` binary, its own command). The frontmatter is exactly `job: <slug>`, `repo: <repo>`, `solo: false` between `---` lines (the route refuses `state:` and the retired keys). When {{operator}}'s handoff names a model tier for the new cell, add `model: <exact model id>`, the id spelled the way your own brief's "kraken spawned you on" line spells one (`claude-opus-5-5`, never a bare alias): the key is parsed, so a tier left out of the frontmatter silently becomes kraken's default. The spec is the `## Agent: new cell` section rewritten as a job spec: the slice in one paragraph, a "read first" paragraph naming the handoff artifacts — the cell's `artifacts/` dir by ABSOLUTE path AND this job's slug, since the new cell may start after this one is gone and then reads them back from the store with `kraken artifacts get <slug> [name]` (names, or one artifact's bytes; they survive teardown) — the measured facts the fix must change, constraints, and the acceptance test. Never a secret's value; a credential is named by where it lives.
3. Start the cell with `kraken cell submit <slug>` (its own command). If the server refuses with its ladder sentence, record the sentence in the doc's **In flight** and leave the draft for {{operator}} — the draft is still the deliverable.
4. Record the slug and the submit result under **In flight**, then say the closing line (section 4). You do NOT compact yourself; the handoff changed the board, not your context.

## 3. Resume mode

You have just been compacted. Read your handoff doc (zeus: `<set root>/80-handoff.md`; a teammate: the one carrying your name) — a SessionStart hook will also have named every handoff doc in the set root with its age; the doc wins over the compaction summary wherever they differ. Then re-read `kraken questions get <slug>` and `kraken feedback get <slug>`, re-check that every teammate named under **In flight** is still alive (a `SendMessage` to a dead name bounces) and that every armed watch still exists, and continue from **Next steps**. If the doc says you were parked at a gate (the manual-test gate, the `/do` gate, a PR awaiting checks), restate that gate's exact line as your final message (kraken's load judge prices that message, so it must name what you need from {{operator}} and what the reply unlocks), and stop again — the handoff changed your context, not the job's state. If no doc exists, say so in one line and continue from the summary.

## 4. Closing line

Before the turn ends, say exactly one of:

- self mode: `handoff written: <set root>/80-handoff.md; compacting`
- spawn mode: `handoff written: <set root>/80-handoff.md (+N agents spawned); waiting on them`
- cell mode: `handoff written: <set root>/80-handoff.md (+1 cell filed: <slug>); continuing` — or `(+1 cell drafted, submit refused: <slug>)` when the ladder said no; with several cells, `(+N cells filed: <slugs>; M drafted, waiting for a slot)`

It is the board's detail line until your next turn speaks.

## Inside A Kraken Cell

- The set root is the brief's SET ROOT (`<cellDir>/artifacts/`); the doc is an artifact like any other and syncs to the board.
- The cell's `.claude/settings.json` carries a `SessionStart` hook (matcher `compact`, `kraken handoff-hook <slug>`) that lists every `80-handoff*.md` in the set root with its age after ANY compaction, including automatic ones you never asked for: a doc older than the work you remember is history, and the compaction summary is current.
- The same file carries a `statusLine` running `kraken ctx-hook --slug <slug>`, which reports your context fill to `kraken serve`; the daemon types `/handoff` into zeus' pane at 75%, re-arms when the fill drops, retries after 15 minutes if it did not (never while your turn is still running), and after three fires inside two hours stops with one notification until the streak is two hours old. Only zeus is targeted; a teammate is handed off only by {{operator}}.
- Never run `kraken feedback` write verbs here or anywhere: an ordinary cell reads its notes and acts on them, and the column is the nightly pass' alone.
- A teammate {{operator}} hands off reports to its lead as before; the lead's doc, not the teammate's, is the one the lead resumes from.
