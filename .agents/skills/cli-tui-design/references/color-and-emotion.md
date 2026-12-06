# Color Systems, Mood & Emotional Timing for CLI/TUI

Terminal interfaces feel cold and robotic when they treat output as raw debug logs, or exhausting when they look like a neon slot machine. Great CLI/TUI design pairs restrained color with deliberate emotional timing and human microcopy.

## 1. The 60-30-10 Terminal Color Budget

Because you do not own the user's terminal wallpaper/theme, apply 60-30-10 like this:

- **60% Native Terminal Canvas**: Leave background `unset` on primary output and root layouts so the user's terminal theme shines through seamlessly. (Only paint a custom full-screen background when explicitly building a self-contained themed workspace.)
- **30% Structural Neutral**: Muted text (`subtext`), subtle hairlines (`─`, `│`), table headers, and subtle active-row highlight (`L1` surface tint or reverse/dim).
- **10% Single Primary Accent**: The active cursor (`▸`), focused pane border, active tab, live running badge, or highlighted keybinding hint.

### Hard Rules for Terminal Contrast

- **Avoid pure `#FFFFFF` and `#000000`**: On dark themes use warm/cool off-white (`#E4E2DD` or `#D8DEE9`); on light themes use charcoal ink (`#1A1A1A` or `#24292F`) to reduce halation and eye fatigue.
- **Desaturate accents on dark terminals**: Pure `#FF0000` or `#00FF00` vibrates painfully on `#0D1117`. Lower saturation 10–20% (e.g., `#E05A6D` or `#C8102E` crimson, `#4E9A6F` sage, `#D99B26` amber, `#4B8BBE` cobalt).
- **No `dim` on dark-gray tiny text or critical errors**: `SGR 2` (faint/dim) stacks unpredictably across terminal themes; test that muted text stays legible on both dark and light backgrounds.
- **Pair every hue with a 1-cell glyph**: Color never carries meaning alone.

## 2. Mood Archetypes (Pick One Deliberate Voice)

Choose an aesthetic direction that fits the tool's job before picking hex codes:

| Archetype | Ideal For | Palette Direction | Structural Cue |
|---|---|---|---|
| **Precision Instrument** | Compilers, linters, orchestrators, test runners | Monochrome charcoal/off-white + 1 sharp accent (crimson `#C8102E` or cobalt `#3B82F6`) | Thin `│` left rules, tabular alignment, clean counts |
| **Calm Editorial / Reader** | Docs viewers, AI assistants, notes, diffs | Warm cream/slate neutrals + muted terracotta or slate blue | Generous vertical breathing room, `68ch` measure, minimal borders |
| **Ops / High-Trust Monitor** | Deploys, infra, security scanners, DB tools | Neutral slate + strict semantic traffic states (sage green, ochre amber, crimson red) | Explicit `[ACTIVE]` / `[WAITING]` / `[FAILED]` pills + durations |

## 3. Emotional Timing (Doherty, Zeigarnik & Peak-End)

Latency is experienced emotionally. Design feedback around human perceptual thresholds:

### A. Wait Bands (Doherty Threshold)

1. **`< 100ms` (Instant)**: Show **no spinner**. Printing a spinner for 40ms causes an ugly flicker that makes the CLI *feel* slower. Execute and output directly.
2. **`100ms – 1000ms` (Short Wait)**: Show one quiet inline spinner + present-participle verb (`Checking git status…`, `Connecting to daemon…`). Keep it on one line and overwrite/replace it cleanly when finished.
3. **`> 1000ms` (Sustained Work)**: Never leave a lone spinning dot for 15 seconds. Surface **Zeigarnik progress**:
   - Step counters: `[2/4] Running test suite…`
   - Elapsed time (`3.4s`) and/or percentage bar (`━━━━━━━━──── 64%`)
   - Current sub-operation so the user knows the tool is alive and making measurable headway.
4. **Interactive TUI responsiveness**: Keystrokes (`j`, `k`, `Tab`, `Enter`, `/`) must visually respond within **`< 50ms`**. Dispatch network/disk/subprocess calls via async `tea.Cmd` or worker threads; never block `Update()` or `View()`.

### B. Peak-End Rule for Command Runs

Users judge a CLI run by its **hardest moment** (error or bottleneck) and its **final lines**:

- **Finish cleanly**: End multi-step runs with a 2–4 line summary block:
  - Outcome glyph + clear result (`✓ Built 3 binaries in 2.4s`)
  - Concise diff/artifact/summary lines (what changed)
  - Next logical command (`Run next: valete status`) when appropriate.
- **Own failures gracefully**: Never dump 80 lines of stack trace as the final impression unless `--verbose` was requested. End with a calm diagnosis + exact recovery command.

## 4. Microcopy Voice Matrix by State

| State | Rule | Bad Example | Good Example |
|---|---|---|---|
| **Loading** | Active verb + specific object | `Loading...` | `Reading workspace config…` |
| **Empty (First Run)** | Name what belongs + exact setup command | `No tasks.` | `No tasks queued yet. Run: valete run "Add tests"` |
| **Empty (Filtered)** | Explain filter mismatch + reset key | `0 results` | `No tasks match "auth". Press Esc or / to clear filter.` |
| **User / Config Error** | Blame-free + expected format + recovery | `Error: invalid input` | `Unknown target "foo". Available: dev, qa. Try: valete run --to dev` |
| **System / External Error** | Own failure + state preserved + exact retry | `panic: exit status 3` | `Agent stopped (exit 3); task state saved. Retry: valete resume task-2` |
| **Destructive Confirm** | Verb + named entity (never generic `OK`/`Yes`) | `Proceed? [y/N]` | `Delete 3 stale sessions? [Delete sessions / Cancel]` |
| **Success** | Brief, warm, concrete | `Done.` | `✓ Saved config to ~/.gemini/config/plugins/my-plugin` |
