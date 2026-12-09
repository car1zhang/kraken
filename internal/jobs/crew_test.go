package jobs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kraken/internal/core"
)

// crew_test.go — zeus' brief content matrix. The brief carries only what no
// skill can know: identity, the cell's real paths, how carl is reached, the
// model tier, the delegation crew, the self-destruction guardrails, and which
// skill governs each phase. Every procedure it used to inline — the artifact
// set's shape, the whole diagram pipeline, the questions write verbs, the
// build report, the PR conventions — now lives in .claude/skills/{info,aim,
// do,dream} (the PR conventions in do's step 8), pinned by
// skills_embed_test.go. So this file asserts two things:
// the brief still says everything only it can say, and it no longer restates
// anything a skill owns (TestZeusBriefDoesNotRestateSkills).
//
// There is no job-level type (Q14) and no skip-doc field: whether Phase 1 runs
// at all, and which of its two paths it takes — the /aim SPEC path or the
// lighter /info EXPLANATION path — is zeus' own call from the job spec text,
// and whether phase 2 happens is carl's call via /do. Every gating paragraph
// therefore rides in every brief variant, gated only by Solo.

func TestZeusBrief(t *testing.T) {
	j := &Job{Slug: "x"}
	brief := zeusBrief(j)
	for _, want := range []string{
		"zeus", "hephaestus", "athena", "AskUserQuestion", "TaskStop",
		// the cell's real paths — the one block of facts a skill cannot
		// derive, and the reason the skills can speak in <cellDir> terms
		"Cell paths", CellArtifacts(j), docFragmentsDir(j),
		"only board-visible directory",
		// both row families change silently and the recall hook delivers
		// each new row; the brief names the two read verbs as the full lists
		// (the every-resume re-read went with Q3 of the simplify-harness job,
		// handoff's resume keeps its own)
		"both change silently", "a kraken hook hands each new feedback row",
		"kraken questions get x", "kraken feedback get x",
		// the two read-and-report verbs every cell may use
		"`kraken problem \"<text>\"`", "`kraken sql \"<query>\"`",
		// only zeus' pane exports KRAKEN_JOB_SLUG, so a teammate's problem
		// row needs the slug passed explicitly
		"tell teammates to add `--slug x`",
		// capital K: the clause now opens a sentence, where before it followed
		// a semicolon
		"Kraken owns feedback entry creation and edits",
		// zeus ACTS on feedback but never closes it: `addressed` is the
		// nightly pass' column alone, and it means a durable fix shipped
		// rather than one artifact patched. Four separate tokens because four
		// separate deletions each break it differently — dropping "ACT on"
		// leaves a cell that ignores its feedback; dropping the prohibition
		// leaves every note closed before the sweep can read it; dropping the
		// "unless the skill" carve-out binds the DREAM cell's own zeus, which
		// would leave the column with no writer anywhere; and dropping the
		// re-read warning leaves a cell re-acting on every note it has already
		// handled on every resume, since the row no longer records that.
		"Act on each feedback entry you have not already handled",
		"Never mark an entry addressed unless the skill you are following for this job",
		"does not stop reading as open once you have handled it",
		".claude/skills/dream/SKILL.md",
		// the one reviewer, named: the review's choreography is
		// do/SKILL.md's, so the brief pins only the name, which is cell
		// identity (Q1 of the simplify-harness job retired the three
		// single-dimension variants)
		"one teammate you name athena reviews the change once against the spec",
		// the crew are teammates: named Agent-tool spawns with real panes, not
		// anonymous in-process subagents
		"delegate real work, it goes to teammates",
		"implementation slices to teammates you name hephaestus",
		// the doc-gating rule: zeus' own call from the spec text, never a job
		// field, with skip as the stated default
		"Doc gating", "/aim or /info", "doc, spec, or explanation", "is the default",
		"the job spec is the contract; implement immediately",
		// Phase 1's two paths, each delegating to its skill by path (a
		// personal skill of the same name would shadow it)
		"Phase 1 has two paths", "EXPLANATION path", "SPEC path", "by path",
		".claude/skills/info/SKILL.md", ".claude/skills/aim/SKILL.md",
		"lighter than /aim", "zero questions rows",
		// the gates themselves are cell policy: /do opens phase 2, and an
		// explanation job never gets one
		"'/do'", "never gets a '/do'", "never opens a PR",
		// phase 2 delegates to the do skill, whose last step is the PR (the
		// pr skill folded into it in job 624): the brief says the PR opens
		// BEFORE the gate and that gate-time revisions are pushed to it
		"Phase 2", ".claude/skills/do/SKILL.md", "the PR it opens",
		"before the manual-test gate", "push them to that same PR",
		// a personal /pr skill would shadow nothing now, but it is still
		// reachable by name, and it carries rules (a branch rename, an
		// interactive prompt) the pipeline forbids — so the brief keeps the
		// ban, in the fewest bytes the ceiling below allows
		"Never invoke a /pr skill by name",
		// no self-polling, and a merge is not completion
		"bumps your pane", "never ends the job",
		// carl's steering (2026-08-04): most generated text goes unread, so
		// the final message's FIRST sentence must be the whole TLDR — the
		// board's detail line is all he reads, and a message whose point sits
		// in paragraph two is a message that never reached him
		"first sentence as the whole TLDR",
	} {
		if !strings.Contains(brief, want) {
			t.Errorf("brief missing %q", want)
		}
	}
	for _, unwanted := range []string{
		"done.md", "hermes pane", "relay", "Success criteria",
		"/send", "/doc skill", "you inherit carl's user skills",
		"invoke /info by name", "type:", "(type:",
		// self-polling is gone (the daemon watches PRs now)
		"flatten", "poll",
		// questions.yaml is retired outright: questions are rows now
		"questions.yaml", "answered-at:", "- id: Q1",
		// there is no more job-level skip-doc field or flag
		"skip-doc", "skip_doc", "SkipDoc",
		// the questions/feedback re-read on every resume is gone (Q3): the
		// recall hook delivers each new row, and handoff's resume keeps its
		// own re-read
		"on every resume", "EVERY resume",
		// the three single-dimension review variants are retired (Q1)
		"athena-style",
	} {
		if strings.Contains(brief, unwanted) {
			t.Errorf("brief still mentions %q", unwanted)
		}
	}
}

// TestZeusBriefDoesNotRestateSkills is the anti-duplication guard, and it is
// the test that would have caught the outage this split fixed.
//
// The brief used to inline the entire /aim pipeline — the diagram-card wrap
// one-liner, the lint loop, the hermes-contract rule, the artifact numbering —
// verbatim from .claude/skills/aim/SKILL.md, which installSkills materializes
// into the very worktree zeus is told to read skills from. It reached 17.5KB,
// which is past tmux's ~16KB command ceiling, and every cell spawn died with
// `command too long`. Staging the brief in a file (spawnCommand) removed that
// ceiling, so size alone can no longer fail loudly — which makes this the only
// thing standing between a small clarifying sentence and a re-duplicated
// pipeline that drifts from the skill zeus actually obeys.
//
// Each token below names a procedure a skill owns. A brief that needs to
// mention one of them is a brief making a decision that belongs in the skill.
func TestZeusBriefDoesNotRestateSkills(t *testing.T) {
	for _, j := range []*Job{{Slug: "dedupe-plain"}, {Slug: "dedupe-solo", Solo: true}} {
		brief := zeusBrief(j)
		for _, owned := range []struct{ token, owner string }{
			// the diagram pipeline, in full — aim/SKILL.md Core Rules
			{"hermes", "aim"},
			{"hermes-contract.md", "aim"},
			{"lint_svg.py", "aim"},
			{"--marker-id", "aim"},
			{"diagram-card.html", "aim"},
			{"{{CARD_TITLE}}", "aim"},
			{"{{CAPTION}}", "aim"},
			{"<!-- DIAGRAM:", "aim"},
			{"str.replace", "aim"},
			{"re.sub", "aim"},
			{"silhouette", "aim"},
			{"sanctioned kind list", "aim"},
			{"box → kind", "aim"},
			{"tunnel card", "aim"},
			{"worked example", "aim"},
			// the artifact set's shape and filenames — aim/SKILL.md
			{"00-overview.md", "aim"},
			{"50-components.md", "aim"},
			{"51-code-map.md", "aim"},
			{"52-testing-plan.md", "aim"},
			{"10-49", "aim"},
			{"spec mode", "aim"},
			{"explain mode", "aim"},
			// the questions WRITE verbs — aim/SKILL.md Core Rules. The read
			// verb and the silent-update rule deliberately stay in the brief.
			{"kraken questions set", "aim"},
			{"kraken questions add", "aim"},
			{"Q<digits>", "aim"},
			{"P0/P1/P2", "aim"},
			// each phase's exact stop line — the skills' cell sections
			{"doc ready for review", "aim"},
			{"explanation ready", "info"},
			{"'go deeper' menu", "info"},
			{"manual test ready", "do"},
			{"90-build-report.md", "do"},
			// the blind-authorship artifact and the test-file naming that goes
			// with it. The brief says "the frozen contract" and stops there;
			// naming the file, its columns, and the per-dimension filenames is
			// procedure, and it lives in do/SKILL.md for the same reason
			// 90-build-report.md's shape does.
			{"50-contract.md", "do"},
			{"symbol · signature · obligations · owner", "do"},
			{"_contract_test.go", "do"},
			{"_edge_test.go", "do"},
			// the crew dispatch/join/arbitration/review choreography, moved
			// out of the brief 2026-08-21 (the brief keeps the classification
			// CORE: the three verdict names, arbitrate-before-review, the
			// both-gates hold). The bans come in pairs where the brief's old
			// wording and do/SKILL.md's differ — Contains is case-sensitive,
			// so banning only the skill's casing ("author but do not run")
			// would wave a verbatim restore of the brief's own sentence
			// ("They author but do NOT run") straight back in, and the
			// review round measured exactly that gap on three tokens. One
			// entry is a drop rather than a move: "gate that judges its
			// output" appears in no skill — the RULE survives reworded in
			// do/SKILL.md's step 10 acceptance sentence (pinned by
			// TestSkillsOwnTheCellContract) — and its ban keeps the
			// elaboration from re-accreting here.
			{"in ONE message", "do"},
			{"In the SAME message that dispatches", "do"},
			{"dispatched in parallel in one message", "do"},
			{"NO test list", "do"},
			{"author but do not run", "do"},
			{"author but do NOT run", "do"},
			{"EVERY implementation slice", "do"},
			{"EVERY hephaestus slice is done", "do"},
			{"ONE new Agent call", "do"},
			{"flagging variant", "do"},
			{"a requirement nobody set", "do"},
			{"a genuine product decision", "do"},
			{"never the failing assertion", "do"},
			{"gate that judges its output", "do"},
			// blind authorship runs only when a job spec asks for it (Q1 of
			// the simplify-harness job), so its author names and its
			// arbitration verdicts are do/SKILL.md's alone now
			{"athena-logic", "do"},
			{"athena-edge", "do"},
			{"contract defect", "do"},
			{"Arbitrate the join", "do"},
			// PR mechanics — do/SKILL.md's step 8 and its cell section, since
			// the pr skill folded into do (job 624)
			{"gh pr create", "do"},
			{"checkout -B", "do"},
			{"git fetch origin", "do"},
			// the feedback WRITE verb — dream/SKILL.md. Same split as the
			// questions verbs above: the brief keeps the read verb and the
			// silent-update rule and states the PROHIBITION in prose, while
			// the one skill allowed to run it owns its spelling. A brief that
			// names the verb is a brief teaching every cell the call it is
			// being told not to make. The binary name is left off for the
			// reason TestOnlyDreamNamesTheFeedbackWriteVerb gives: `k` is a
			// first-class spelling and is the one kraken's own usage strings
			// use, so matching only `kraken ...` leaves the likelier reversal
			// through. (threadBrief does contain this substring, correctly and
			// as a prohibition — this test reads zeusBrief only.)
			{"feedback addressed", "dream"},
			// the one-agent override's rules — direct/SKILL.md. The brief
			// names the skill, when to read it and its scope; what it
			// deletes from each phase skill (the no-crew rule, the delta
			// tables, the review default and its opt-in word) is procedure
			// and lives there.
			{"No crew, no subagents", "direct"},
			{"Under Direct", "direct"},
			{"Review is off by default", "direct"},
			{"review skipped", "direct"},
			// (mind/SKILL.md owns nothing a cell brief could restate: it is
			// the system prompt of a headless mind run, not a cell phase.)
		} {
			if strings.Contains(brief, owned.token) {
				t.Errorf("%s brief restates %q, which .claude/skills/%s/SKILL.md owns — "+
					"the brief must point at the skill, not copy it (a copy drifts, and whichever "+
					"one zeus reads first is the one it obeys)", j.Slug, owned.token, owned.owner)
			}
		}
	}
}

// zeusBriefCeiling is the live ceiling, package-visible so the
// combined-budget mirror (goalctx_contract_test.go)
// references it instead of restating it. Both used to hardcode `13_500 + …`
// with a "shows up here as one number to update" comment, and that mechanism
// had already failed once — at the 14,000 ceiling both mirrors still said
// 13,500, silently TIGHTENING the combined-budget guard: the mirrors bounded
// a budget 500 bytes below the one they claim to mirror, a false-alarm risk
// rather than a hole, but drift either way — exactly the restated-constant
// class the TestZeusBriefStaysLean comment below documents. A shared const
// cannot drift.
const zeusBriefCeiling = 13_500

// TestZeusBriefStaysLean caps the brief well under tmux's ~16KB command limit.
// spawnCommand means that limit no longer applies to the brief at all, so this
// is not a mechanism guard — it is a second, cruder net under
// TestZeusBriefDoesNotRestateSkills, catching bulk that arrives as prose the
// token list does not happen to name.
//
// The ceiling has moved more than once: 10,000 -> 12,000 to admit the
// load-estimate rule (the `kraken load set` paragraph in zeusBrief, which
// measured 1,017 bytes AT THAT TIME, when it spelled its 1-10 scale out inline
// — see the 2026-07-31 restatement below for what it measures now), 12,000 ->
// 13,000 to admit blind test authorship, 13,000 -> 13,500 for the
// feedback-ownership contract, and 13,500 -> 14,000 for the mental-model pull
// (see WHY 14,000 below). That
// number is the ONLY thing this test's failure message tells you not to
// touch, so EACH move is reasoned out below rather than left to the diff.
//
// Deliberately no literal ceiling value appears in the prose from here on as
// a statement of the CURRENT limit: `zeusBriefCeiling` above (which the
// test's local `const ceiling` aliases) is the one place the live number
// lives. Section headings and the history list below do name specific
// values, and they should — they describe a MOVE, which a later raise cannot
// falsify, rather than a state that goes stale the moment one happens. Three separate figures
// in this block went stale across the reviews of one change, which is what
// a restated constant does — so the sections below say "the ceiling" and
// leave the arithmetic to the measured byte counts, which are dated
// observations rather than duplicates of a value the code already holds.
//
// WHY IT BELONGS IN THE BRIEF. zeusBrief's own doc comment sets the split:
// the brief carries what no skill can know. Every-turn enforcement is a
// sub-case of that — what a skill cannot DO — since a SKILL.md is read once
// per phase and this fires at the end of every turn. That is not a criterion
// invented here: the questions/feedback re-read paragraph in crew.go is
// resident for the same stated reason. Moving it into .claude/skills/ would
// also have meant three copies, since /aim, /info and /do each own a different
// phase's cell section and a job can block inside any of them — and three
// copies of one 1-10 ruler is exactly the drift
// TestZeusBriefDoesNotRestateSkills exists to prevent.
//
// WHY IT MEASURES A LONG SLUG. The brief carries the slug ten times: seven
// direct interpolations plus one each inside CellBranch, CellArtifacts and
// docFragmentsDir. (It was ten, then nine once the feedback paragraph
// stopped naming the `kraken feedback addressed <slug>` call — that verb is
// the nightly pass' alone now — and ten again since the simplify-harness job
// gave the `kraken problem` line a `--slug <slug>` for teammates, whose panes
// do not export KRAKEN_JOB_SLUG.) Every extra slug character therefore costs
// ten bytes (nine in the restatements below, which predate that line), and
// for its entire life until this change the input it measured was the 4-character
// "lean" — which is the SHORTEST brief the function can emit, not a
// representative one. Measured this session against ~/Documents/pluto: 25
// live and archived job slugs exceed 23 characters and the longest is
// `monitor-adaptive-capacity-cache-shadowing` at 41, which renders 370 bytes
// more than "lean" does. A ceiling checked at the floor can be green while
// every real cell is over it — which is the same defect the 10,000 -> 12,000
// move rejected a tighter number FOR, so this test was failing its own
// argument for as long as it measured "lean". The input is now a 48-character
// slug — past the longest observed, and the arithmetic above makes any shorter
// slug strictly cheaper, so one measurement bounds them all.
//
// WHY 13,000 RATHER THAN 12,000. Blind test authorship (hephaestus implements
// and writes no spec tests; athena-logic and athena-edge author them from the
// frozen contract; a failing blind test is arbitrated into one of three
// verdicts) is a crew CONTRACT, and the brief is where the crew contract
// lives — the procedure that carries it out is in do/SKILL.md, and
// TestZeusBriefDoesNotRestateSkills pins that split by forbidding this brief
// the artifact filename and the per-dimension test filenames. What is left
// here is irreducible: who authors what, when they run, and how a failure is
// classified, and in what ORDER — the arbitration has to finish before the
// review round, because reviewing means reading the implementation and an
// author cannot un-read it, so that sequencing is a contract clause and not a
// procedure detail. It cost ~1,160 bytes (HEAD's brief renders 11,290 at this
// slug length, this one 12,450), which the 12,000 ceiling could not absorb
// once measured honestly at 48 characters rather than at 4. Raising it while
// simultaneously fixing the input is the only combination that leaves a
// number that actually bounds something: 13,000 against a measured 12,450 at
// 48 characters left 550 bytes at the time — a little under the 710 this ceiling actually
// had at this slug length before the change, and well under the 980 it was
// believed to have. The next crew change is a trim, not another raise.
//
// WHY 13,500 RATHER THAN 13,000, AND WHY THIS RAISE DISOBEYS THE LINE ABOVE.
// The paragraph above ends "the next crew change is a trim, not another
// raise", and this is a raise. That deserves the argument it asked for.
//
// The feedback-ownership change (an ordinary cell reads its feedback, acts on
// it, and never marks a row `addressed` — the column is the nightly pass' and
// means a durable fix shipped) grew one paragraph and added no section. It
// also removed a slug interpolation on the way, which
// is why the count above is NINE and not ten. Measured on one basis — the
// paragraph's changed tail, rendered at a 48-character slug — it went from
// **413** bytes to **828**. Every clause it gained was put there by a DEFECT
// rather than by an author with something to say (not all by a review
// finding: the carve-out below was caught while fixing a different one):
// the "unless the skill you are following" carve-out, without which the
// unified brief binds the DREAM cell's own zeus and the column ends up with no
// writer anywhere; and the read-the-artifact tie-break, without which a cell
// that cannot remember whether it handled a note has a one-directional
// incentive to skip it, silently, which loses carl's input outright. Those are
// contract clauses, and the brief is where the contract lives.
//
// The measurement: **12,865** bytes at a 48-character slug, 12,802 at the
// longest real one (41), 12,469 at "lean". Against the PREVIOUS ceiling that
// left 135 bytes — and 135 is not a bound, it is one sentence away from red,
// which is the exact defect the paragraph above rejected a tighter number FOR.
// I trimmed first and it is in that figure (12,956 before the trim), so this
// is a raise on top of a trim rather than instead of one. The ceiling now in
// `const ceiling` leaves 635, a little over the 550 the previous author sized
// and reasoned about.
//
// RESTATED 2026-07-31 for the anchored load scale, under the standing
// instruction below — every figure in the paragraph above is now history. The
// load-estimate paragraph was rewritten to carry the two pricing rules (price
// carl's ACTUAL move; price only the work the reply buys), a one-line
// `unblock/scope` state map for the recurring block states, the anti-inflation
// line, and a pointer to the then load skill; the twenty anchored ladder rungs
// it would otherwise have had to spell out lived in that skill file (since job
// 814 they live in internal/jobs/loadscale.go, the paragraph is one sentence
// naming the daemon's Jev judgment, and TestZeusBriefLoadEstimate bans the
// rung labels from the brief). Measured on the same
// basis as above — the paragraph rendered at a 48-character slug — it went from
// **1,105** bytes to **1,157**, and the whole brief from 13,417 to **13,469**,
// with 13,406 at the longest real slug (41) and 13,073 at "lean". That leaves
// **31** bytes under the ceiling. Thirty-one is not a bound in any useful
// sense, and it is deliberate: the ceiling was NOT raised for this change, so
// the paragraph was trimmed twice — once to fit the state map, once again to
// fit the legend and the anti-inflation line a review round added — rather than
// the constant being moved a fourth time.
//
// RESTATED 2026-08-04 for the TLDR-first rule, under the same standing
// instruction. carl's steering: most generated text goes unread, so the final
// message's FIRST sentence must be the whole TLDR — an every-turn rule, which
// is what earns it brief residency. The clause cost 98 bytes and was paid for
// by trims rather than a raise: "whatever you write as"/"by"/"plainly"/
// "automatically" dropped from its own paragraph plus "which the job board
// shows as" shortened to "shown on the job board as", "directly" from the
// first clause, "yourself"/"somehow" from the image line, "own" from the
// side-thread line — the ceiling did NOT move. Measured: the brief went from
// 13,469 to **13,487** at the 48-char slug, leaving **13** under the ceiling
// (48-char basis only; the interpolation count is unchanged at nine, so other
// bases follow at 9 bytes per slug character). Thirteen bytes means the
// trim-first rule below is now literal: nothing lands anywhere in zeusBrief
// without a same-size deletion. The artifact half of the same steering (every
// md artifact opens with a one-liner stating its main message) lives in the
// five artifact-shipping skills, pinned by TestSkillsCarryTldrRule — it is
// per-artifact procedure, not per-turn contract, so it takes no brief bytes
// at all.
//
// AND THE CONDITION FOR THE NEXT ONE, because a gate that has never once
// answered no is a ratchet with good prose attached. This number has gone
// 10,000 -> 12,000 -> 13,000 -> 13,500 with three raises and zero refusals,
// and "write a paragraph like this one first" is a bar any competent author
// clears. So: at 14,000 the answer is NOT another raise. It is either a
// second brief-level test that bounds what this one only proxies for
// (procedure creeping back out of the skills — paragraph count, or a budget
// per section), or the accepted conclusion that per-turn contract has
// outgrown a single system prompt and needs somewhere else to live.
//
// WHY 14,000 RATHER THAN 13,500, AND WHY THIS IS THE LAST ONE THE CONDITION
// ABOVE ALLOWS. The condition names 14,000 as the number at which raising
// stops being an answer. This raise lands exactly ON it, which makes it the
// last one available rather than an exception to the rule: the next author who
// needs bytes here has to build the second test or move the contract, because
// the ratchet has no notch left.
//
// What it admits is ONE sentence: before writing anything carl reads, search
// what he already knows about the subject and calibrate to it — abstract what
// he knows, expand what he does not, and carry the same lines into teammate
// briefs. It belongs here on this file's own criterion, and it is the SAME
// criterion the load-estimate paragraph was admitted on: a skill is read once
// per phase, this applies at every carl-facing writing moment in every phase,
// and a job can be in any of them. The alternative was three copies (aim,
// info, do each own a phase), which is the drift
// TestZeusBriefDoesNotRestateSkills exists to prevent. It is a POINTER and
// stays one — which artifacts a phase writes, and when, is procedure and stays
// in the skills, and this test's sibling above bans the tokens that would
// signal otherwise.
//
// Why not paid for by a trim instead. The 13-byte headroom the restatement
// above recorded is smaller than any honest spelling of the sentence, so a
// pure trim would have had to delete a different contract clause to fund a new
// one — trading one obligation for another with no argument about the trade.
// The sentence WAS trimmed rather than merely written: "and calibrate to it"
// folded into the colon, "the brief of every teammate that writes for him"
// shortened to "every teammate brief", 47 bytes, before this number moved.
//
// The measurement, on the standing instruction below: the brief went from
// 13,487 to **13,797** at the 48-character slug (the sentence renders 310
// bytes there; the interpolation count is unchanged at nine, so every other
// basis follows at 9 bytes per slug character). That leaves **203** under the
// ceiling now in `const ceiling` — about the 156 the untrimmed version would
// have left, and in the same range as the 550 and 635 previous authors sized
// and reasoned about, rather than the 13 and 31 that made the last two changes
// arithmetic.
//
// RESTATED 2026-08-21 — THE FIRST RATCHET DOWN, under the standing
// instruction below. The condition two sections up said that at 14,000 the
// answer is not another raise, and it fired: PR #249's mm per-file sentence
// had taken the measured headroom to 40 bytes (13,960 at the 48-char slug),
// one clause from red. The discharge was the third option the condition did
// not name — a TRIM that moves procedure back out, then a ratchet DOWN so the
// space cannot be silently re-spent. What moved: the crew
// dispatch/join/arbitration/review choreography (three paragraphs, ~2.6KB)
// went to do/SKILL.md — whose main body already stated it crew-neutrally and
// whose cell section now binds the names — leaving a ~1.2KB residual core
// (who authors what, the three verdict names, arbitrate-before-review, the
// both-gates hold, teardown-on-acceptance: what zeus must classify a failure
// with WITHOUT re-reading a skill mid-phase); the Explore-roster/heredoc
// researcher mechanics dropped to a pointer (the researcher-spawning skills
// state them); and word-level trims in the lightly-pinned paragraphs
// funded the rest. TestSkillsOwnTheCellContract pins every moved clause in
// do/SKILL.md and TestZeusBriefDoesNotRestateSkills bans the distinctive ones
// from returning, so the move is one-way. Measured: 13,960 -> 11,938 at the
// 48-char slug (11,924 before the review round's fix pass re-pointed the
// researcher pointer at the reader's own skill; interpolation count unchanged
// at nine). The ceiling moved 14,000 -> 13,500: the smallest multiple of 500
// leaving at least 1,500 bytes
// of headroom over the measurement, headroom being the point of the exercise
// — 40 bytes had made every future contract line a forced trade. The WHY
// 13,000 section's judgment that the choreography was "irreducible" brief
// content is hereby revised, not contradicted: what it argued was that the
// crew CONTRACT lives here, and the contract's classification core still
// does; what left is the procedure that had accreted around it, which
// do/SKILL.md had come to state independently anyway — the exact duplication
// this file's sibling test exists to prevent, invisible only because the
// token list did not happen to name those clauses. One of WHY 13,000's four
// named irreducibles did leave with it: "when they run" — the author-run
// barrier — which this revision reclassifies as procedure, since it fires at
// one moment of one phase with do/SKILL.md freshly read.
//
// AND THE CONDITION GOING FORWARD, replacing the discharged one: the ceiling
// only ratchets DOWN from here. A future author who needs bytes trims or
// moves procedure first, exactly as this change did; a RAISE — any raise, to
// any number — requires the second brief-level test the old condition
// described (a structural bound on procedure creep: paragraph count, or a
// per-section budget), built first, in the same change. A third option now
// exists as precedent and should be preferred to both: find the skill that
// already owns the procedure and finish the move.
//
// One practice note, because it cost real confusion here. THREE figures in
// this block had silently drifted before anyone re-measured — TEN
// interpolations when the answer was nine, a 12,450 that was 12,682 by then,
// and a line calling 13,000 the bound after the constant had moved past it —
// all in the safe direction, all invisible. The third was found by a reviewer
// one round AFTER this note was written, which is the strongest evidence the
// note has for itself. Restate the measurement on every change that touches
// the brief; do not trust the last one written down, including this one.
//
// RESTATED 2026-10-28 for the humanizer pass, under the ratchet-down
// condition above: the ceiling did NOT move. One clause joined the
// mental-model sentence (edit the draft against
// .claude/skills/humanizer/SKILL.md with skill-fixed formats kept verbatim,
// and carry that pass into teammate briefs), funded by trims in that same
// sentence — the flag-source parenthetical, and word-level cuts to the
// guardrail aside, the flag clause and the raise clause. Of the two flag sources that
// parenthetical named, aim/info/do still state the teammate report, and the
// recall notes block needs no pointer since its own header labels pending
// flags for the lead to raise or dismiss. Measured: 13,488 -> 13,491 at the
// 48-char slug, leaving **9** under the ceiling, interpolation count
// unchanged at nine. Nine bytes is arithmetic, not headroom: the next clause
// here has to be funded by a trim or a move, as this one was.
//
// RESTATED 2026-11-06 for the humanizer MANDATE (job 803), under the same
// condition: the ceiling did NOT move. The clause's "then edit the draft
// against" became "writing under … (mandatory on every artifact in the set
// root; …)", funded by trims in the same sentence: the texts list lost
// "a report" for "an artifact" (which now names the thing the mandate is
// on), the guardrail aside lost "the full … binary, as", the source rung
// lost "only", the teammate clause lost "edit", and "contradicting" became
// "contradict". The procedure went to the skills, where it belongs.
// Measured: 13,491 -> 13,488 at the 48-char slug, leaving **12** under the
// ceiling, interpolation count unchanged at nine.
//
// RESTATED 2026-12-09 for the simplify-harness job, under the same condition:
// the ceiling did not move. The crew paragraph went to the new default (zeus
// alone, hephaestus when the work splits, blind authorship on request, one
// athena review), the questions/feedback re-read on every resume went (the
// recall hook delivers each row), the mental-model lookup became available
// rather than required, and one line named `kraken problem` (with a
// `--slug <slug>` for teammates) and `kraken sql`. Measured: 12,809 -> 12,471
// at the 48-char slug, interpolation count nine -> ten.
//
// However much headroom the latest restatement records — read the live number
// from the test log, never from prose here — the way to fund a new clause is
// unchanged: look for a trim in the paragraph the clause belongs to first
// (that is how the 2026-07-31 change's own trims were found), and reach for a
// move to the owning skill when a trim is not enough.
//
// What the net still catches is unchanged, and the scale is worth stating
// because it is what makes the ceiling a bound rather than a formality: the
// duplication that caused the original outage was the whole /aim pipeline,
// ~10.6KB of it (zeusBrief measured 17,005 bytes at bf91ca5^ and 6,407 at
// bf91ca5, the commit that staged the brief in a file and deduped it).
// Anyone raising this number again should be able to write a paragraph like
// this one first.
func TestZeusBriefStaysLean(t *testing.T) {
	const ceiling = zeusBriefCeiling
	// Longer than any slug observed on this machine (41), so the nine
	// interpolations make every real brief cheaper than this one.
	slug := strings.Repeat("s", 48)
	brief := zeusBrief(&Job{Slug: slug})
	// Always log the measurement: this line is the ONLY sanctioned way to read
	// the current size
	// (`go test -tags sqlite_fts5 -run TestZeusBriefStaysLean -v ./internal/jobs`).
	// When it printed only inside t.Errorf, five agents in one job independently
	// injected 23 throwaway probe tests into the shared worktree to learn a
	// number this test already computes, and a stale prose copy of it misled a
	// review — so never quote a written-down figure; run this and read the log.
	t.Logf("zeusBrief: %d bytes for a %d-char slug (ceiling %d, headroom %d)",
		len(brief), len(slug), ceiling, ceiling-len(brief))
	if len(brief) > ceiling {
		t.Errorf("brief is %d bytes for a %d-char slug, over the %d-byte ceiling — procedure has "+
			"crept back in from the skills; move it to .claude/skills/ rather than raising this number",
			len(brief), len(slug), ceiling)
	}
}

// TestCrewAssetPathsAreWorktreeRelative pins the three skill-asset paths to
// the shape zeus can actually resolve: its cwd IS the worktree, so a
// home-relative or absolute path would miss. The paths are no longer named in
// the brief (the aim skill spells them out instead), so the presence half of
// this check lives in skills_embed_test.go, which asserts each one both exists
// in the embedded tree and is still referenced by the SKILL.md that uses it.
func TestCrewAssetPathsAreWorktreeRelative(t *testing.T) {
	for _, path := range []string{HermesContractPath(), LintSvgPath(), DiagramCardPath()} {
		if filepath.IsAbs(path) || strings.HasPrefix(path, "~") || !strings.HasPrefix(path, ".claude/skills/") {
			t.Errorf("asset path %q is not worktree-relative under .claude/skills/", path)
		}
	}
}

// TestZeusBriefModelSplit pins the two-tier rule the brief has to state,
// because zeus cannot see its own --model flag and its crew's tier is a
// separate axis it sets per Agent call: zeus itself is spawned on
// core.ZeusModel (Fable), and every agent it names runs on Claude Opus 5. The
// Agent tool takes tier aliases rather than model ids, so the brief must say
// `model: opus` and must never name a cheaper tier for a crew role —
// hephaestus in particular used to be pinned to sonnet, and zeus' own tier
// being the fast one is exactly the pressure that would put it back.
func TestZeusBriefModelSplit(t *testing.T) {
	for _, j := range []*Job{
		{Slug: "model-plain"},
		{Slug: "model-solo", Solo: true},
	} {
		brief := zeusBrief(j)
		// the tier is stated as the RESOLVED id, so this assertion follows
		// core.ZeusModel instead of pinning a spelling that goes stale with it
		if !strings.Contains(brief, "kraken spawned you on `"+core.ZeusModel+"`") ||
			!strings.Contains(brief, "Every other agent in this cell runs on Claude Opus 5") ||
			!strings.Contains(brief, "`model: opus`") {
			t.Errorf("%s brief missing the zeus-ZeusModel/crew-Opus split", j.Slug)
		}
		// Lowercased, because the brief now legitimately contains the word
		// "fable" (zeus' own tier): a case-sensitive haystack would wave
		// through a future "run hephaestus on Fable" or "model: Fable", which
		// is the exact edit this guard exists to catch.
		low := strings.ToLower(brief)
		for _, tier := range []string{"sonnet model", "haiku model", "fable model", "model: sonnet", "model: haiku", "model: fable"} {
			if strings.Contains(low, tier) {
				t.Errorf("%s brief pins a crew role to %q — every agent zeus spawns is Opus 5", j.Slug, tier)
			}
		}
	}
	// a job's model: override is what zeus is actually spawned on, so it is
	// what the brief must state — a hardcoded tier name lies here
	pinned := zeusBrief(&Job{Slug: "model-pinned", Model: "sonnet"})
	if !strings.Contains(pinned, "kraken spawned you on `sonnet`") {
		t.Error("a job with model: set must have its own tier stated in the brief, not core.ZeusModel")
	}
	// a codex cell resolves through codexZeusModel: the pinned codex default
	// with no model:, the job's own model: when set — never the claude id,
	// which a codex zeus is not running on
	codexBrief := zeusBrief(&Job{Slug: "model-codex", Agent: "codex"})
	if !strings.Contains(codexBrief, "kraken spawned you on `"+core.CodexZeusModel+"`") {
		t.Error("a codex cell's brief must state core.CodexZeusModel, not the claude tier")
	}
	codexPinned := zeusBrief(&Job{Slug: "model-codex-pinned", Agent: "codex", Model: "gpt-5.6-sol"})
	if !strings.Contains(codexPinned, "kraken spawned you on `gpt-5.6-sol`") {
		t.Error("a codex job with model: set must have its own model stated in the brief")
	}
	if !strings.Contains(pinned, "Every other agent in this cell runs on Claude Opus 5") {
		t.Error("the crew stays Opus regardless of zeus' own tier")
	}
}

// TestZeusBriefImageHandling asserts the [image: <path>] hardening line
// rides in every brief variant — it's not gated by solo, since carl can
// attach images to any job's spec or a steering message.
func TestZeusBriefImageHandling(t *testing.T) {
	for _, j := range []*Job{
		{Slug: "img-plain"},
		{Slug: "img-solo", Solo: true},
	} {
		brief := zeusBrief(j)
		if !strings.Contains(brief, "[image: <path>]") {
			t.Errorf("%s brief missing the image-handling line", j.Slug)
		}
	}
}

// TestZeusBriefLoadEstimate pins the load-estimate rule into every brief
// variant. Solo is not a reason to skip it: the estimate is about what CARL
// must spend to unblock the cell, which has nothing to do with whether the
// cell delegates.
//
// Since job 814 the estimate is the daemon's Jev judgment on zeus' final
// message (internal/jobs/loadjudge.go), not a pair zeus writes about itself,
// so the rule the brief carries has inverted: it names the judgment, tells
// zeus what a judgeable final message says (what it needs from carl, what the
// reply unlocks), and forbids zeus from writing an estimate. The retired
// `kraken load set|clear <slug>` verbs are asserted ABSENT — the brief's
// spelling of a cell verb interpolates the real slug, so the slug rides inside
// the banned command exactly as it did in the required one — and so are the
// two flags and the rung labels that the old paragraph's state map and ruler
// carried: a brief that priced itself again would be a cell grading its own
// gate, which is what the judge replaced.
func TestZeusBriefLoadEstimate(t *testing.T) {
	t.Setenv("KRAKEN_OPERATOR", "Ada")
	for _, j := range []*Job{
		{Slug: "load-plain"},
		{Slug: "load-solo", Solo: true},
	} {
		brief := zeusBrief(j)
		for _, want := range []string{
			"a Jev judgment lands the board's unblock/scope estimate from what you said",
			"say what you need from them and what their reply unlocks",
			"never write an estimate yourself",
		} {
			if !strings.Contains(brief, want) {
				t.Errorf("%s brief missing %q from the load-estimate rule", j.Slug, want)
			}
		}
		for _, banned := range []string{
			"kraken load set " + j.Slug,
			"kraken load clear " + j.Slug,
			"kraken load set",
			"kraken load clear",
			"--unblock",
			"--scope",
			"1-10 is the effort Ada spends",
			"mid-build question round 3/remaining build",
			UnblockLadder[4].Label,
			ScopeLadder[5].Label,
		} {
			if strings.Contains(brief, banned) {
				t.Errorf("%s brief still carries %q: zeus prices itself again", j.Slug, banned)
			}
		}
	}
}

func TestZeusBriefSolo(t *testing.T) {
	j := &Job{Slug: "z", Solo: true}
	brief := zeusBrief(j)
	if !strings.Contains(brief, "no teammates and no subagents at all") {
		t.Error("solo brief missing the no-teammates/no-subagents sentence")
	}
	// solo means alone: not even the one sanctioned unnamed use (read-only
	// exploration) survives, so the carve-out must be disclaimed here
	if !strings.Contains(brief, "not even a read-only exploration subagent") {
		t.Error("solo brief does not close the read-only-exploration carve-out")
	}
	if strings.Contains(brief, "implementation slices to teammates you name hephaestus") ||
		strings.Contains(brief, "delegate real work, it goes to TEAMMATES") {
		t.Error("solo brief still describes the hephaestus/athena delegation crew")
	}
	// the phase-2 paragraph must not silently re-introduce a crew either —
	// that self-contradiction ("no teammates and no subagents at all" AND
	// delegate here) is exactly what the second, independently-worded
	// delegation sentence used to cause
	for _, crew := range []string{"subagents named hephaestus", "teammates named hephaestus"} {
		if strings.Contains(brief, crew) {
			t.Errorf("solo brief still describes a second hephaestus/athena delegation crew (%q)", crew)
		}
	}
	// solo still gets the full cell-paths and row-reading contract: only the
	// CREW paragraphs are gated on Solo
	for _, want := range []string{
		"Cell paths", CellArtifacts(j), "kraken questions get z", "both change silently",
	} {
		if !strings.Contains(brief, want) {
			t.Errorf("solo brief missing %q", want)
		}
	}
}

// TestZeusBriefDocGatingUnconditional asserts the gating rule and the phase
// pointers ride in the brief regardless of any job field — there is no
// skip-doc flag to gate them on, so a plain job and a solo job see identical
// gating text (only the subagent paragraphs differ, per TestZeusBriefSolo).
func TestZeusBriefDocGatingUnconditional(t *testing.T) {
	for _, j := range []*Job{
		{Slug: "gate-plain"},
		{Slug: "gate-solo", Solo: true},
	} {
		brief := zeusBrief(j)
		for _, want := range []string{
			"Doc gating:", "/aim or /info", "doc, spec, or explanation",
			"skipping the doc phase is the default",
			"the job spec is the contract; implement immediately",
			"Phase 1 has two paths", "EXPLANATION path", "SPEC path",
			".claude/skills/info/SKILL.md", ".claude/skills/aim/SKILL.md",
			"Phase 2", ".claude/skills/do/SKILL.md",
			// each skill's cell section, not the brief, owns the phase's
			// closing line — the brief must send zeus there for it
			"\"Inside A Kraken Cell\" section",
		} {
			if !strings.Contains(brief, want) {
				t.Errorf("%s brief missing gating text %q", j.Slug, want)
			}
		}
	}
}

// TestZeusBriefEscalationDisclaimer asserts every brief variant that
// mentions "escalation" only does so to disclaim it (there is no escalation
// file) — never describes one as an active mechanism.
func TestZeusBriefEscalationDisclaimer(t *testing.T) {
	for _, j := range []*Job{
		{Slug: "esc-plain"},
		{Slug: "esc-solo", Solo: true},
	} {
		brief := zeusBrief(j)
		if strings.Contains(brief, "escalation") && !strings.Contains(brief, "no escalation file") {
			t.Errorf("%s (solo=%v) brief mentions escalation without disclaiming it", j.Slug, j.Solo)
		}
	}
}

func TestZeusBriefSubagentHygiene(t *testing.T) {
	brief := zeusBrief(&Job{Slug: "hygiene"})
	if !strings.Contains(brief, "stop an agent (TaskStop") {
		t.Error("brief missing the crew-hygiene clause")
	}
	// hygiene fires on ACCEPTANCE, not on the agent reporting done. Stopping
	// at "done" kills the teammate one step before the gate that judges it —
	// the lint run, the athena round — and the fix round then has to address
	// an agent that no longer exists, which is exactly what the skills forbid
	// (they require resuming the same one). This clause is what sequences the
	// two rules; without it they contradict each other. (The which-gate
	// elaboration left the brief in two directions: its slice half is
	// do/SKILL.md's both-gates binding, and its rendering-agent half lives in
	// aim's and info's done-test rules — the PRINCIPLE and the both-gates
	// hold stay resident, pinned here and in TestZeusBriefBlindTestAuthorship.)
	for _, want := range []string{
		"the moment its work is accepted, not the moment it reports done",
		"Once accepted, stop it immediately",
	} {
		if !strings.Contains(brief, want) {
			t.Errorf("brief hygiene clause missing %q — teardown must not race the fix round", want)
		}
	}
	// a teammate holds a real tmux pane, so the hygiene clause has to say how
	// TaskStop addresses one — a pane left resident is visible clutter in `k v`
	if !strings.Contains(brief, "a teammate stops by its bare name") {
		t.Error("brief does not say how TaskStop addresses a teammate")
	}
	// solo jobs run no teammates or subagents at all, so the hygiene clause is moot
	solo := zeusBrief(&Job{Slug: "hygiene-solo", Solo: true})
	if strings.Contains(solo, "TaskStop") {
		t.Error("solo brief should not mention TaskStop hygiene — it has no agents to stop")
	}
}

// TestZeusBriefTeammatesNotSubagents pins the distinction the cell depends on:
// every agent that WRITES something or returns a verdict zeus acts on is a
// teammate — an Agent-tool call carrying a `name`, which is what buys it a tmux
// pane, a team-config row core.nestTeams can hang under this cell, and an
// address SendMessage can reach for a second round. Anonymous in-process
// subagents keep exactly one job, read-only exploration, and a brief that blurs
// the two gives carl a cell whose real work happens in panes he cannot see.
func TestZeusBriefTeammatesNotSubagents(t *testing.T) {
	brief := zeusBrief(&Job{Slug: "teammates"})
	for _, want := range []struct{ token, why string }{
		// (a) the crew is named as teammates, not subagents
		{"implementation slices to teammates you name hephaestus", "hephaestus is a teammate"},
		// the one reviewer is a named teammate too
		{"one teammate you name athena", "the reviewer is a named agent"},
		// (b) the mechanism: a `name` on the Agent tool, and what it buys
		{"A teammate is an Agent-tool call that passes a `name`", "the teammate mechanism"},
		{"its own tmux pane", "why naming matters to kraken: a real pane"},
		{"`k ls`/`k v`", "a teammate is visible to carl through kraken"},
		{"SendMessage", "a named teammate is resumable for the fix round"},
		// (c) the single carve-out for unnamed subagents
		{"The one exception is read-only exploration", "the only sanctioned unnamed use"},
		// "read-only" is scoped to the REPO, not the filesystem: an exploration
		// subagent still writes its own report to a scratch path. The brief said
		// "writing nothing" until a dream pass found the cost — several
		// hundred-line findings documents stranded as chat replies, because the
		// teammate->lead channel truncates — so the carve-out has to say which
		// kind of writing it forbids, or it reads as a ban on the report itself.
		{"changing no file in the repo", "an exploration subagent leaves the repo alone"},
		{"it still writes its own report to the scratch path you give it", "…but its findings are not a chat reply"},
		{"If an agent will change a file in the repo or judge someone's output, it is a teammate", "the decision rule"},
		{"a verdict means an accept/reject judgment on work product, not a finding", "the carve-out stays decidable at the margin"},
	} {
		if !strings.Contains(brief, want.token) {
			t.Errorf("brief missing %q (%s)", want.token, want.why)
		}
	}
	// the old wording delegated real work to anonymous subagents; if it comes
	// back, hephaestus and athena lose their panes and their addressability
	for _, stale := range []string{
		"Delegate implementation slices to subagents you name hephaestus",
		"three subagents you name athena-logic",
	} {
		if strings.Contains(brief, stale) {
			t.Errorf("brief still delegates real work to anonymous subagents: %q", stale)
		}
	}
}

// TestZeusBriefBlindTestAuthorship pins Q1 of the simplify-harness job: blind
// test authorship (a frozen contract, authors who never see the
// implementation, a join and an arbitration) is no longer the default, it runs
// only when a job spec asks for blind tests, and its procedure is
// do/SKILL.md's. The brief says when it runs and where the procedure lives;
// it no longer names the authors or the arbitration verdicts, which
// TestZeusBriefDoesNotRestateSkills now bans from returning. The rule this
// test used to pin (hephaestus never writes a spec test on every job) is the
// one Q1 removed, so it is pinned absent: a brief that restored it would put
// every job back on the three-agent split.
func TestZeusBriefBlindTestAuthorship(t *testing.T) {
	brief := zeusBrief(&Job{Slug: "blind"})
	for _, want := range []struct{ token, why string }{
		{"runs only when the job spec asks for blind tests", "blind authorship is opt-in per job"},
		{"By default you work alone and write your own tests", "the default is zeus alone, testing its own work"},
		{"each writes its own slice's tests", "a delegated slice's implementer writes its tests"},
		{"The procedure for all of it is `.claude/skills/do/SKILL.md`'s", "the procedure lives in the skill"},
	} {
		if !strings.Contains(brief, want.token) {
			t.Errorf("brief missing %q (%s)", want.token, want.why)
		}
	}
	for _, gone := range []string{
		"never writes a test for the spec",
		"tests bugs, athena tests requirements",
		"BOTH gates have cleared its slice",
	} {
		if strings.Contains(brief, gone) {
			t.Errorf("brief still carries %q, the always-on blind split Q1 retired", gone)
		}
	}
	// Solo has no crew at all, so the delegation and review clauses are
	// unactionable there.
	solo := zeusBrief(&Job{Slug: "blind-solo", Solo: true})
	for _, crew := range []string{"blind tests", "one teammate you name athena"} {
		if strings.Contains(solo, crew) {
			t.Errorf("solo brief carries crew procedure %q despite having no crew", crew)
		}
	}
}

// TestZeusBriefDelegationIsEarned guards the other half of the teammate rule.
// Insisting on teammates for real work reads, on its own, like an instruction
// to delegate everything — and a zeus that briefs a hephaestus for a two-file
// edit spends more context writing the brief than the edit would have cost.
// The brief must therefore gate delegation on work that genuinely splits or
// would crowd the lead's context, and must keep the one review ungated: it
// runs on zeus' own edits as on a teammate's, at most two fix rounds.
func TestZeusBriefDelegationIsEarned(t *testing.T) {
	brief := zeusBrief(&Job{Slug: "earned"})
	for _, want := range []struct{ token, why string }{
		{"work that actually parallelizes", "delegation is gated on parallelism"},
		{"just make the edit yourself", "small self-contained changes stay with zeus"},
		{"parallelizable implementation slices", "hephaestus takes the splittable work"},
		{"crowd out your own context", "…or work too large for the lead's context"},
		{"reviews the change once against the spec", "one review, once, against the spec"},
		{"at most two fix rounds", "the review's fix rounds are capped"},
		{"on your own edits exactly as on a teammate's", "review is not gated the same way"},
	} {
		if !strings.Contains(brief, want.token) {
			t.Errorf("brief missing %q (%s)", want.token, want.why)
		}
	}
	// solo already forbids the crew outright, so the gate is meaningless there
	// and must not add bulk to a brief that cannot act on it
	if strings.Contains(zeusBrief(&Job{Slug: "earned-solo", Solo: true}), "work that actually parallelizes") {
		t.Error("solo brief carries the delegation gate despite having no crew to gate")
	}
}

// TestZeusBriefNoTerminalQuestions pins carl's steering: he does not watch the
// cell's pane, so an interactive prompt there is invisible AND blocking — the
// cell reads as working while nothing moves. The board's status detail is
// zeus' last message, which makes "default, state it, keep going" the only
// path that actually reaches him. The rule is strictest for spawned agents:
// kraken reads zeus' transcript alone, so a teammate's prompt cannot surface
// anywhere at all.
func TestZeusBriefNoTerminalQuestions(t *testing.T) {
	t.Setenv("KRAKEN_OPERATOR", "Ada")
	for _, j := range []*Job{{Slug: "q-plain"}, {Slug: "q-solo", Solo: true}} {
		brief := zeusBrief(j)
		for _, want := range []struct{ token, why string }{
			{"must not ask Ada questions through an interactive terminal prompt", "the rule itself"},
			{"they do not watch it", "why a prompt is invisible"},
			{"just stalls the cell", "an unseen prompt is not merely useless, it blocks"},
			{"pick the most defensible default", "what to do instead"},
			{"final message", "where an unresolved decision goes"},
			{"last resort", "AskUserQuestion is not a convenience"},
			// the one exception (job 629): a mid-build product decision is a
			// question round, owned by do/SKILL.md — the brief names the
			// skill and the stop, never the verbs or the importance rules
			{"question round", "the mid-build exception to the default rule"},
			{"stop on the P0s until Ada answers on the board", "the round blocks on P0 alone, released by Ada"},
			{"kraken never wakes you for a row", "no automatic wake — Ada prompts the pane"},
		} {
			if !strings.Contains(brief, want.token) {
				t.Errorf("%s brief missing %q (%s)", j.Slug, want.token, want.why)
			}
		}
	}
	// the spawned-agent ban only makes sense where agents can be spawned
	plain := zeusBrief(&Job{Slug: "q-crew"})
	for _, want := range []string{
		"A teammate or subagent must never ask Ada anything at all",
		"decide and report, never to prompt",
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("brief missing spawned-agent question ban %q", want)
		}
	}
	// the rule it replaced invited the prompt as a normal move; a brief
	// carrying both says "don't ask" and "you may ask" in adjacent sentences
	for _, j := range []*Job{{Slug: "q-plain"}, {Slug: "q-solo", Solo: true}} {
		if strings.Contains(zeusBrief(j), "you may use AskUserQuestion") {
			t.Errorf("%s brief re-admits the permissive AskUserQuestion wording", j.Slug)
		}
	}
}

func TestZeusBriefSelfDestructiveGuard(t *testing.T) {
	// every job — solo included — carries the never-target-your-own-slug
	// rule: the status-investigation incident was a zeus confirming a test
	// build's /api/done against its own live job and decapitating itself
	for _, j := range []*Job{
		{Slug: "g-plain"},
		{Slug: "g-solo", Solo: true},
	} {
		brief := zeusBrief(j)
		for _, want := range []string{"own job's slug", "scratch job fixture", "decapitates"} {
			if !strings.Contains(brief, want) {
				t.Errorf("%s (solo=%v) brief missing %q", j.Slug, j.Solo, want)
			}
		}
	}
}

// TestZeusBriefNeverDeclaresDone pins the completion boundary in every
// variant: accepting is carl's move, and a merged PR is not acceptance.
func TestZeusBriefNeverDeclaresDone(t *testing.T) {
	for _, j := range []*Job{
		{Slug: "done-plain"},
		{Slug: "done-solo", Solo: true},
	} {
		brief := zeusBrief(j)
		for _, want := range []string{"Never declare the job done", "never ends the job"} {
			if !strings.Contains(brief, want) {
				t.Errorf("%s (solo=%v) brief missing %q", j.Slug, j.Solo, want)
			}
		}
	}
}

// TestZeusBriefNamesDirect pins the brief's one sentence about the one-agent
// override: that it exists, where it lives, and that it is read FIRST. The
// brief is in context every turn while direct/SKILL.md is read once, so the
// ordering clause has to be here — a cell that reads the phase skill first
// has already spent the tokens the override exists to save. The override's
// SCOPE is pinned too: the brief's own crew paragraph says the athena review
// runs every time, and a direct sentence that overrode only the phase skills
// left that standing instruction in force, so a careful zeus would have run
// the three reviewers on every direct do — round 1 of this change's own
// review caught that, before any direct job had run. Every
// variant carries the sentence, solo included: a solo job can still open with
// `/direct`, and the skill is where solo's interaction with it is stated.
func TestZeusBriefNamesDirect(t *testing.T) {
	for _, j := range []*Job{
		{Slug: "direct-plain"},
		{Slug: "direct-solo", Solo: true},
	} {
		brief := zeusBrief(j)
		for _, want := range []string{
			"`/direct`", ".claude/skills/direct/SKILL.md", "by path first",
			"before the phase skill it modifies",
			"this brief's own crew and review paragraphs",
		} {
			if !strings.Contains(brief, want) {
				t.Errorf("%s (solo=%v) brief missing %q — a `/direct` spec would then be run with the "+
					"full crew, which is the spend the skill exists to avoid", j.Slug, j.Solo, want)
			}
		}
	}
}

// TestZeusBriefNamesHumanizer pins the clause that makes every cell use the
// vendored humanizer skill. The skill's SKILL.md is upstream's, byte for
// byte, so nothing inside it can say when a cell applies it. The brief
// states the RULE — mandatory on every artifact in the set root — and is in
// context every turn, in every phase and in a job that runs none; the
// procedure (read in full before the first artifact, embedded mode, checked
// before it lands) is each artifact-writing skill's, pinned by root's
// TestArtifactSkillsMandateHumanizer. The teammate half is pinned here too,
// since operator prose a teammate writes would otherwise skip the pass.
func TestZeusBriefNamesHumanizer(t *testing.T) {
	for _, j := range []*Job{{Slug: "humanizer-plain"}, {Slug: "humanizer-solo", Solo: true}} {
		brief := zeusBrief(j)
		for _, want := range []string{
			"writing under `.claude/skills/humanizer/SKILL.md`",
			// the mandate, worded on the ARTIFACT: "edit the draft against"
			// read as an optional pass after the fact, and cells skipped it
			"mandatory on every artifact in the set root",
			// the humanizer bans one-line closers, bold labels and dashes,
			// which are exactly the shapes of the skills' fixed closing lines
			// (`manual test ready: …`) and PR titles
			"skill-fixed formats stay verbatim",
			"and that pass into every teammate brief",
		} {
			if !strings.Contains(brief, want) {
				t.Errorf("%s (solo=%v) brief missing %q — cells would ship operator-facing text "+
					"without the humanizer pass", j.Slug, j.Solo, want)
			}
		}
	}
}

// TestZeusBriefNamesTheFlagListVerb pins the read half of the flag rule. The
// brief tells the lead to settle every pending flag before it stops, and
// `kraken mm flag` (singular) only files one: a lead with no list verb in
// front of it cannot check the thing it is asked to report on. The list is
// every job's (the route filters on state alone), so the brief also has to
// say which rows are this lead's to settle.
func TestZeusBriefNamesTheFlagListVerb(t *testing.T) {
	for _, j := range []*Job{{Slug: "flags-plain"}, {Slug: "flags-solo", Solo: true}} {
		brief := zeusBrief(j)
		for _, want := range []string{
			"`kraken mm flags --state pending` lists every job's",
			"settle the rows whose `slug` is this job's",
		} {
			if !strings.Contains(brief, want) {
				t.Errorf("%s (solo=%v) brief missing %q — the lead is told to settle pending flags "+
					"with no way to list its own", j.Slug, j.Solo, want)
			}
		}
	}
}

// TestZeusBriefSkillsPrecedence asserts the worktree .claude/skills/
// precedence sentence rides in every brief variant — it's not gated by
// solo, since kraken materializes its own skills into every cell worktree
// regardless of workflow. With every procedure now living in those skills,
// this sentence is what makes the whole split work.
func TestZeusBriefSkillsPrecedence(t *testing.T) {
	for _, j := range []*Job{
		{Slug: "prec-plain"},
		{Slug: "prec-solo", Solo: true},
	} {
		brief := zeusBrief(j)
		for _, want := range []string{
			".claude/skills/", "kraken-owned and canonical",
			"shadows one of them", "never commit `.claude/` changes",
		} {
			if !strings.Contains(brief, want) {
				t.Errorf("%s (solo=%v) brief missing skills-precedence text %q", j.Slug, j.Solo, want)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// The colour rule, on the skills' side.
//
// The contract (hermes-contract.md) tells HERMES what a treatment looks like and
// what it claims. But hermes never picks one: the brief it is handed assigns the
// treatment and names the glyph, and the brief is written by zeus. So the half of
// the rule that decides WHICH colour a box gets has to live where zeus reads it —
// in the two skills that govern the doc phase — or it lives nowhere, and zeus
// picks by taste.
//
// Both files carry it, and both must: the explanation path reads info/SKILL.md
// INSTEAD of aim/SKILL.md, never both, so a rule present in only one is absent
// from one whole path. Same reason the diagram-teammate naming rule is duplicated
// there (TestSkillsOwnTheCellContract in skills_embed_test.go).
// ---------------------------------------------------------------------------

// treatmentGlyphs is the palette as the skills must state it: six treatments,
// each paired with the glyph that carries its meaning through greyscale, print,
// and red–green CVD. Held as a Go literal because this test asks whether the
// SKILL.md files say the right thing, not whether they agree with each other.
var treatmentGlyphs = []struct{ class, glyph string }{
	{"grey", "∅"},
	{"red", "✗"},
	{"yellow", "⚠"},
	{"green", "✓"},
	{"blue", "+"},
	{"purple", "★"},
}

// readRepoSkill reads a SKILL.md out of the repo's own .claude/skills tree. The
// package's tests run with cwd at internal/jobs, and this file already speaks in
// worktree-relative asset paths (HermesContractPath and friends), so the repo
// root is two levels up from here. Fails loudly rather than skipping: a test that
// silently passes because it could not find the file is the failure mode the
// whole crew-contract suite exists to avoid.
func readRepoSkill(t *testing.T, skill string) string {
	t.Helper()
	path := filepath.Join("..", "..", ".claude", "skills", skill, "SKILL.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v — the skill moved or this test's repo-root-relative path is wrong; fix "+
			"the path rather than leaving the colour-rule check silently dead", path, err)
	}
	return string(data)
}

// TestSkillsCarryColourRule pins the colour rule in both doc-phase skills.
//
// Each treatment must be named WITH its glyph on the same line — a rule that
// lists six class names and a separate pile of glyphs leaves zeus to pair them,
// and a mispaired glyph is worse than none (it asserts the wrong claim in the one
// channel that survives greyscale). Both decisive rules must be stated, because
// they are the two calls zeus actually hesitates over: red vs yellow turns on
// confirmed-AND-critical, blue vs green on provenance-beats-state. And each skill
// must point at the contract's Colour Semantics section, since the bans, the
// exemptions and the decision procedure live there and are deliberately NOT
// copied here.
func TestSkillsCarryColourRule(t *testing.T) {
	for _, skill := range []string{"aim", "info"} {
		src := readRepoSkill(t, skill)
		lines := strings.Split(src, "\n")

		for _, tr := range treatmentGlyphs {
			token := "`" + tr.class + "`"
			named, paired := false, false
			for _, line := range lines {
				if !strings.Contains(line, token) {
					continue
				}
				named = true
				if strings.Contains(line, tr.glyph) {
					paired = true
					break
				}
			}
			if !named {
				t.Errorf(".claude/skills/%s/SKILL.md never names the treatment %s — zeus reads this file to "+
					"decide which colour a box gets, so a treatment it does not list is one zeus will never "+
					"assign (or will assign by taste)", skill, token)
				continue
			}
			if !paired {
				t.Errorf(".claude/skills/%s/SKILL.md names %s but not its glyph %q on the same line — zeus "+
					"assigns the treatment AND names the glyph in the hermes brief, and pairing them by hand "+
					"from two separate lists is how a box ends up asserting the wrong claim in the one channel "+
					"that survives greyscale", skill, token, tr.glyph)
			}
		}

		for _, rule := range []struct{ want, why string }{
			{"red vs yellow", "the first decisive rule, by name"},
			{"confirmed AND critical", "what red actually requires — both halves"},
			{"blue vs green", "the second decisive rule, by name"},
			{"provenance", "blue is about provenance, green about state"},
		} {
			if !strings.Contains(src, rule.want) {
				t.Errorf(".claude/skills/%s/SKILL.md is missing %q (%s) — these are the two calls zeus "+
					"hesitates over, and a skill that lists the six treatments without them leaves both "+
					"undecidable", skill, rule.want, rule.why)
			}
		}

		for _, pointer := range []string{HermesContractPath(), "Colour Semantics"} {
			if !strings.Contains(src, pointer) {
				t.Errorf(".claude/skills/%s/SKILL.md no longer points at %q — the three bans, the two "+
					"exemptions and the decision procedure live in the contract and are deliberately not "+
					"copied here, so dropping the pointer drops them from this path entirely", skill, pointer)
			}
		}
	}
}

// TestSkillsCarryTldrRule pins carl's impactful-generation steering
// (2026-08-04) in every skill that ships a markdown artifact: each md artifact
// opens with a one-liner stating its main message — what it TELLS carl, never
// what it contains — so a reader who stops at line one still leaves with the
// point. The phrase is asserted verbatim in all five because the rule is the
// same rule everywhere, and five paraphrases would drift into five different
// bars (the hard-wrap rule already reads three different ways across the four
// skills that carry it). The match runs on whitespace-normalized text because
// graph/SKILL.md hard-wraps its bullets — a reflow that splits the phrase
// across a line break would otherwise fail this test while the rule is still
// fully present. The brief's half of the same steering (FIRST sentence of the
// final message = the whole TLDR) is pinned in TestZeusBrief; this test owns
// the artifact half.
func TestSkillsCarryTldrRule(t *testing.T) {
	for _, skill := range []string{"aim", "info", "do", "dream", "direct"} {
		src := strings.Join(strings.Fields(readRepoSkill(t, skill)), " ")
		if !strings.Contains(src, "opens with a one-liner stating its main message") {
			t.Errorf(".claude/skills/%s/SKILL.md dropped the artifact TLDR rule — every md artifact "+
				"must open with a one-liner stating its main message (carl reads that line and often "+
				"nothing else; an artifact without it is one that never reached him)", skill)
		}
	}
}

func TestZeusBriefUniquePerJob(t *testing.T) {
	a := zeusBrief(&Job{Slug: "a"})
	b := zeusBrief(&Job{Slug: "b"})
	if a == b {
		t.Error("briefs must be unique per job")
	}
}
