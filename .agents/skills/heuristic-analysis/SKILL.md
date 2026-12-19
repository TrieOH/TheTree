---
name: heuristic-analysis
description: "Run a Nielsen's 10 Usability Heuristics evaluation on a TrieOH service (identityx, informd, payssage, univents) against a fresh local environment on latest main, using the T3 browser, capturing and annotating screenshots with severity-coded callouts, and writing digest.md + report.md to ~/TrieOHHeuristics (TrieOH/HeuristicsAnalysis). ALWAYS stops to check in and refine scope with the user before starting."
---

# Heuristic Analysis

Structured usability evaluation of a TrieOH service against **Jakob Nielsen's 10 Usability Heuristics (H1–H10)** on a fresh local stack from latest `main`, producing annotated screenshots, a metadata `digest.md`, and a task-by-task `report.md` in `~/TrieOHHeuristics` (synced to private repo `TrieOH/HeuristicsAnalysis`).

## Hard Rule: Never Start Blindly

**Phase 0 is a mandatory stop-and-check-in gate.** Before wiping any database, switching branches, starting containers, or opening a browser:

1. Identify the target service (`identityx`, `informd`, `payssage`, or `univents`).
2. Read the service's sibling skill if one exists (`.agents/skills/<svc>/SKILL.md`) and list its frontend routes (`front/<svc>/src/routes`).
3. Check `~/TrieOHHeuristics/<svc>/` to determine the next analysis number (`analysis-<N>`) and note any prior analyses to compare against.
4. Check `git status -sb`, latest `origin/main` commit, and latest backend/frontend tags (`<svc>/v*`, `<svc>-ui/v*`).
5. Present a **concise proposed plan** to the user and **wait for their confirmation** before executing:
   - Target service, branch/commit (`origin/main`), and next `analysis-<N>` folder.
   - Viewport(s) per the service rule below.
   - Proposed concrete task list (`T1..Tk`) grounded in the actual routes (covering happy paths + empty/error/validation/destructive states).
   - Confirmation that wiping local DB volume(s) for a fresh boot is OK (and note if dependent services need bootstrapping, e.g., IDX before Payssage/Informd/Univents).
   - Any open questions or focus areas the user wants emphasized.

Do **not** proceed to Phase 1 until the user replies and approves (or adjusts) the plan.

---

## Service Viewport Rules

| Service | Viewport(s) |
|---|---|
| `identityx` | Desktop only (`1440×900`) |
| `informd` | Desktop only (`1440×900`) |
| `payssage` | Desktop only (`1440×900`) |
| `univents` | **Desktop (`1440×900`) AND Mobile (`390×844`) as separate evaluations** (e.g., `analysis-<N>-desktop` and `analysis-<N>-mobile`, or separate sub-reports — confirm naming in Phase 0), because organizer and participant features are separated across viewports. |

---

## Output Location & Structure

All deliverables live **outside** `TheTree` in `~/TrieOHHeuristics/` (git repo `TrieOH/HeuristicsAnalysis`, private):

```text
~/TrieOHHeuristics/
  README.md                                # Index table of all analyses across services
  <service>/
    analysis-<N>/
      digest.md                            # Tags, commit SHA, branch, DB version, viewport, severity counts, top systemic issues
      report.md                            # Full evaluation: rubric, summary, task-by-task findings with embedded annotated PNGs, P0/P1/P2 backlog
      annotate.py                          # Reproducible Pillow script that generates screenshots/annotated/ from screenshots/raw/
      screenshots/
        raw/                               # Unannotated PNG captures from T3 browser
        annotated/                         # Annotated PNGs with severity-coded boxes, callout pills, and legend
```

- **`digest.md` must record:** service name, analysis number, date, branch, full commit SHA & message, latest backend tag (`<svc>/v*`), latest frontend tag (`<svc>-ui/v*`), whether unreleased commits exist after those tags, DB migration version, Go/Node toolchain versions, viewport, task scope, severity counts, `[BUG]` count, and top systemic patterns.
- **Never push git tags** in either repo (remember TheTree's no-tag rule).

---

## Execution Workflow (After Phase 0 Approval)

### Phase 1 — Fresh Environment on Latest `main`

1. Fetch and checkout latest `main` (`git fetch origin main --tags && git checkout main && git pull --ff-only origin main`). If the user has uncommitted work on another branch, flag it in Phase 0 before touching git state.
2. Wipe the target service's local DB volume(s) (`docker compose down <containers> -v`), then run `just db <svc>` to recreate and migrate cleanly.
3. Build and start the backend(s) with `tools.versions` sourced so `GO_VERSION` is set:
   ```bash
   set -a && source tools.versions && set +a
   docker compose up --build --detach <svc>
   ```
   *(If the service depends on IdentityX or Payssage, bootstrap those first following their sibling skills in `.agents/skills/`.)*
4. Run `just gen-ts` if OpenAPI specs changed, then start the frontend dev server (`bun run --filter <front-pkg> dev`) as a background daemon and verify both API health and frontend HTTP 200.

### Phase 2 — Explore & Execute Tasks in the T3 Browser

- **Always use the T3 Code shared browser (`preview_*` tools)** so the user can observe and you can click, type, inspect accessibility trees, and capture screenshots freely:
  1. `preview_status` → `preview_open` with `target: { kind: "environment-port", port: <port>, path: "/" }`.
  2. `preview_resize` to `{ mode: "freeform", width: 1440, height: 900 }` (or `390×844` for Univents mobile).
  3. Capture screenshots with `preview_snapshot(save: true)` (without `includeImage: true`, to keep tool output compact), then inspect every captured PNG via `read_file` and copy it to `~/TrieOHHeuristics/<svc>/analysis-<N>/screenshots/raw/<NN>-<slug>.png`.
- **Test beyond the happy path** on every task:
  - Empty states (before creating data)
  - Client-side validation (empty submit, invalid formats)
  - Server-side error states (e.g., weak password, invalid token/key, duplicate slug)
  - Destructive or irreversible actions (edit/delete/revoke menus, one-time secret dismissal)
  - Cross-cutting navigation (breadcrumbs, sidebar active states, browser Back, reload/tab-switch persistence)
- If you discover a relevant task or route not in the initial list, include it as an additional task (`T<k+1>`) and **explicitly tell the user** what you added and why.
- Close your preview tab with `t3_preview_close` when finished.

### Phase 3 — Heuristic Evaluation Rubric

Evaluate every screen and action against **Nielsen's 10 Usability Heuristics**:
- **H1** Visibility of System Status
- **H2** Match Between System and the Real World
- **H3** User Control and Freedom
- **H4** Consistency and Standards
- **H5** Error Prevention
- **H6** Recognition Rather Than Recall
- **H7** Flexibility and Efficiency of Use
- **H8** Aesthetic and Minimalist Design
- **H9** Help Users Recognize, Diagnose, and Recover from Errors
- **H10** Help and Documentation

Assign a **0–4 severity** to each finding (`F01`, `F02`, …):
- **S4 — Catastrophe:** Blocks core workflows or causes irreversible/unrecoverable failure; must fix before release.
- **S3 — Major:** Significantly degrades task completion, trust, or comprehension; high priority.
- **S2 — Minor:** Causes friction or confusion with a workaround; medium priority.
- **S1 — Cosmetic:** Visual polish issue; fix when time permits.
- Tag confirmed functional defects separately as **`[BUG]`** alongside their heuristic violation(s) so UX debt and broken behavior stay distinct.

For every finding, document: **ID**, **Heuristic(s)**, **Severity** (+ `[BUG]` if applicable), **Observation & Why it violates the heuristic**, and a concrete **Suggested Fix**.

### Phase 4 — Annotate Screenshots

Write `~/TrieOHHeuristics/<svc>/analysis-<N>/annotate.py` using Python Pillow (`PIL`) to draw:
- Semi-transparent highlight boxes + crisp 3px borders color-coded by severity:
  - `S4` Red `(220, 38, 38)` · `S3` Orange `(234, 88, 12)` · `S2` Amber `(202, 138, 4)` · `S1` Blue `(37, 99, 235)`
- Numbered callout pills matching the report IDs (`F22 · H1/H3 · S4 [BUG]  Short summary`) with simple collision-avoidance nudging.
- A compact severity legend in the top-right corner.
- Use **normalized coordinates (`0.0..1.0`)** so slight viewport-width variations still align cleanly.
- **Visually spot-check** at least 3–4 of the densest annotated PNGs via `read_file` to verify zero clipped or mispositioned callouts before finalizing.

### Phase 5 — Write Digest, Report & Sync

1. Write `digest.md` and `report.md` (with relative Markdown image links `screenshots/annotated/<file>.png` so they render natively on GitHub).
2. Double-check that severity counts in `digest.md` and `report.md` match the exact finding IDs.
3. Update the index table in `~/TrieOHHeuristics/README.md`.
4. Commit and push to `origin/main` in `~/TrieOHHeuristics` (`TrieOH/HeuristicsAnalysis`) if the user wants it synced (confirm or do so automatically if they asked to publish).
5. Reply with a concise summary: links to `digest.md`, `report.md`, and `screenshots/annotated/`, severity/bug counts, top highlights, any tasks added during exploration, and whether local dev services are still running.
