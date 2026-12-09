---
paths:
  - "internal/api/spawn*.go"
  - "internal/jobs/jobspawn*.go"
  - "internal/store/jobspawn*.go"
  - "internal/store/goals*.go"
  - "internal/store/jobgoals*.go"
  - "internal/jobs/goalctx*.go"
  - "internal/api/goal*.go"
  - "internal/api/jobgoal*.go"
  - "cmd/kraken/qfclient.go"
  - "cmd/kraken/cmd_goals*.go"
  - "web/_ui/src/lib/goals*"
---

# Spawn links and goals

**Spawn links** (internal/api/spawn.go, `stampSpawn`; internal/jobs/jobspawn.go) record which cell filed which job. A claude zeus runs with `KRAKEN_JOB_SLUG` exported, and the `kraken job draft` and `kraken cell submit` verbs send it as the `X-Kraken-From-Cell` header the cross-node steer already uses (`fromCellHeaders`, cmd/kraken/qfclient.go). `/api/job/draft` (on create) and `/api/queue` (after a successful start) record the first such cell as the new job's parent in `job_spawns` (schema v38, one row per child, keyed on immutable ids, bumping neither `rev` nor `updated_at`). The stamp never changes a route's answer — a refused submit, a header naming no active job or the job itself, and a child that already has a parent all record nothing. The board resolves the rows once per build into the additive `webJob.spawned` array and `spawned_by` object (`{slug, state}`), rendered as `↳ <slug>` / `↰ <slug>` chips under the stack row on the card and in the steer modal; the rows are history like `prs` and go only with a hard delete. Codex cells and side threads export no slug, so cells they file are unlinked.

**Goals** (schema v23, `internal/store/goals.go`) are carl's weekly and daily intentions — scope `week`|`day`, period keyed to a local calendar date (a week goal's period is its Monday; `store.GoalPeriods` is the one place either is derived), text, done, position, and for a day goal an optional `parent_id` naming the week goal it serves — written from the board's goals panel through `/api/goals`, linked to jobs many-to-many through schema v27's `job_goals` join table (`internal/store/jobgoals.go`: composite PK, a `position` column, `ON DELETE CASCADE` on both sides) and its own `/api/job/goal` route, and read back by every cell through `kraken goals get [slug]`, read-only on purpose: an agent that could write them could quietly rewrite what it is measured against. That route takes a per-goal op — `{"slug", "goal_id", "op":"add"|"remove"}`, with `goal_id: 0` still the clear-all every pre-multi-goal client sends — rather than a list of ids: a client sends what it wants changed, never the set it believes is current, so a stale board cannot silently unlink a goal it has not seen. Three store verbs (`AddJobGoal` appending at `MAX(position)+1` and no-opping on an existing link, `RemoveJobGoal`, `ClearJobGoals`) replace v23's `SetJobGoal`, each bumping neither `rev` nor `updated_at`. `store.Job.GoalIDs` carries the links in position order, filled by one attach helper from every job loader — including `GetJobByFormerSlug` in rename.go, the one that gets forgotten. The wire is additive: `webJob.goals` is the ordered array, the retained `webJob.goal` is `goals[0]` (built from the same slice by one function), `GET /api/goals?slug=` gains `job_goals` beside `job_goal`, and an archived card carries both. Deleting a week goal degrades its day children to unassigned (`ON DELETE SET NULL` on `goals.parent_id`), and deleting any goal removes the link rows of every job serving it — both from the schema. Every cell sees them through two injection points: `goalContext(j)` (internal/jobs/goalctx.go) is appended after `zeusBrief` (the `zeusLaunchBrief` composition) at all three spawn sites (`StartCell`, `ReactivateJob`, the limit-rescue resume), and the same renderer feeds a goals block onto the recall channel on `UserPromptSubmit` firings, emitted only when the rendered goal state differs from the last one that session saw (a per-session fingerprint), because goals are state to re-deliver on change, not notes to deliver once.
