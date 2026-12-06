---
name: cli-tui-design
description: Design and review clean, emotionally resonant, universally compatible CLI and TUI interfaces (interactive terminal apps, prompts, dashboards, logs, progress states, palettes, typography, and keyboard flows). Use whenever building, styling, refactoring, or auditing a command-line tool or terminal UI (Bubble Tea, Lip Gloss, Huh, Cobra, Ink, Ratatui, Textual, Rich, Click, etc.) — covering terminal color systems, light/dark adaptability, NO_COLOR and ASCII degradation, felt-state timing, anti-slop minimalism, readable line measure, responsive terminal widths, error recovery, and accessibility.
---

# CLI & TUI Design

Approach terminal interfaces as precision instruments: calm, fast, legible on any emulator, and respectful of the user's flow and shell pipeline. Unlike web UIs, you share a fixed-width character grid, inherit the user's terminal theme, and compete directly with Unix pipes and muscle memory.

## 1. Ground the Design Before Styling

Before writing layout or color code, define four constraints in a brief design plan:

1. **Surface mode**: Is this **inline CLI** (preserves scrollback, pipe-friendly, single-shot or streaming logs) or **full-screen TUI** (alt-screen workspace, live navigation, multi-pane)? Never force an alt-screen TUI onto a quick command.
2. **Primary job & emotional state**: What is the operator feeling right now — waiting on a build, triaging an error, scanning status, or choosing a risky action?
3. **Color budget (60-30-10)**:
   - **60% Terminal canvas**: Leave the user's background untouched (`no background fill`) for inline CLIs and most TUI canvases.
   - **30% Structural neutral**: Muted text, hairline dividers, subtle active surface tint (`+4–8%` lightness shift or ANSI dim).
   - **10% Single primary accent**: Active cursor, focused border, primary action key, live status indicator.
4. **Compatibility floor**: Target `TrueColor -> ANSI 256 -> ANSI 16 -> NoColor` and `Unicode -> ASCII` without breaking alignment or meaning.

For deep implementation rules, load the specific reference needed:
- Color theory, adaptive Light/Dark palettes, and emotional timing: [references/color-and-emotion.md](references/color-and-emotion.md)
- Terminal compatibility, `NO_COLOR`, TTY/pipe rules, and accessibility: [references/terminal-compatibility.md](references/terminal-compatibility.md)
- Clean grid spacing, box-drawing restraint, keyboard flows, and responsive widths: [references/tui-layout-and-interaction.md](references/tui-layout-and-interaction.md)

---

## 2. Anti-Slop Rules (Non-Negotiable)

AI-generated terminal UIs converge on loud, fragile clichés. Ban these patterns:

- **No gratuitous ASCII splash banners**: Never print 6-line block-letter logos on routine commands; waste of scrollback breaks scanning and scripting.
- **No box-around-everything**: Use whitespace and indentation (**Law of Proximity**) before borders (**Law of Common Region**). Only border regions that need explicit focus separation or framing. Max **2 nested border levels**.
- **No emoji soup**: Never scatter `🚀✨🔥💡` across headers, bullets, or buttons. Emoji widths vary across terminal emulators (1 vs 2 cells) and misalign tables. Pair status color with **1-cell standard glyphs** (`✓`, `✗`, `!`, `•`, `▸`) and clean ASCII fallbacks (`+`, `x`, `!`, `*`, `>`).
- **No Nerd Font / PUA lock-in**: Never require Private Use Area glyphs (`\uf...`) for core state or navigation. If used as an optional icon theme, always gate behind a flag/config and default to standard Unicode/ASCII.
- **No color-only status**: Every semantic cue (success, warning, error, active, disabled) must remain unambiguous when `NO_COLOR=1`.
- **No raw stack dumps on the primary screen**: Show a concise human diagnosis + exact recovery command first; tuck debug details behind `--verbose` or a log file path.

---

## 3. Colors, Mood & Light/Dark Adaptability

Terminals come in dark (`#121212`, `#1A1A1A`), cream/light (`#F5F0E6`, `#FFFFFF`), and high-contrast themes. Never assume dark background or `#FFFFFF`/`#000000` ink.

- **Use adaptive pairs or ANSI theme slots**:
  - For custom hex palettes (TrueColor/256), always define explicit **Light and Dark** foreground/border pairs (e.g., `lipgloss.LightDark(hasDark)` or `compat.AdaptiveColor`) and avoid harsh pure `#FFFFFF` on dark or `#000000` on light.
  - Desaturate semantic accents slightly on dark backgrounds so text does not vibrate (`10–20%` softer saturation than neon defaults).
  - Reserve **bold** for headers, primary active items, and key emphasis; use **dim/muted** for timestamps, IDs, and secondary hints — never dim critical error text or actionable keys.
- **Map color to emotional temperature**:
  - **Calm / Focused** (dev dashboards, readers, monitors): warm/cool neutral ink + single restrained accent (cobalt, sage, or crimson) + generous breathing room.
  - **High-stakes / Destructive** (deletes, deploys, force pushes): explicit danger accent + named target confirmation (`Delete branch "main"`), never generic `Continue? [y/N]`.
  - **Progress / Active** (builds, agents, syncs): single live hue (`accent`) for active state, neutral muted for queued/done history.

See [references/color-and-emotion.md](references/color-and-emotion.md) for palette recipes and contrast checks.

---

## 4. Emotional Timing, Feedback & Copy

Terminal tools feel fast or sluggish based on latency rhythm (**Doherty Threshold**) and closing clarity (**Peak-End Rule**):

| Wait Duration | CLI / TUI Behavior |
|---|---|
| **`< 100ms`** | **No spinner, no loader.** Print result or update selection immediately; spinners under 100ms cause visual flicker. |
| **`100ms – 1s`** | **Inline spinner + active present-participle verb** (`Checking repository…`, `Resolving dependencies…`) on `stderr` or inline control. |
| **`> 1s`** | **Structured progress** (`[2/5] Building package · 1.4s` or progress bar + elapsed time + current step) to satisfy the **Zeigarnik** open loop. |

- **Blame-free, recovery-first errors**: Keep visible errors under 2–3 lines:
  1. What failed in plain language (never blame the user).
  2. Why it matters or what state was preserved.
  3. Exact copyable recovery command or key (`Retry with: valete resume task-1 --allow "go test"`).
- **Verb-first labels and key hints**: Use specific verb + object (`Enter expand`, `r retry`, `c copy`, `q quit`) — never `OK`, `Submit`, or `Proceed`.
- **Actionable empty states**: Never print `"No items."` alone. State what belongs here and give the exact command or shortcut to create the first item or clear active filters.
- **Deliberate ending (Peak-End)**: End multi-step runs with a calm, scannable summary (outcome glyph, count/scope changed, duration, next step).

---

## 5. Clean Layout, Focus & Keyboard Flows

- **Readable measure**: Cap prose, help descriptions, and error blocks at **`60–75` columns** (`max-width`), even in 200-col terminals.
- **Minimal initial chrome (Hick's & Miller's Laws)**:
  - Group simultaneous choices and dashboard sections into **3–4 meaningful chunks**.
  - Start TUI panels minimal: show primary status/list + 1-line contextual footer (`↑/↓ move • Enter details • ? help • q quit`). Expand details (`Enter`, `Tab`, `?`) on demand.
- **Responsive terminal breakpoints** (handle `WindowSizeMsg` / `SIGWINCH` dynamically):
  - **Narrow (`< 80 cols`)**: single column, hide secondary metadata columns, wrap/truncate paths with `…`, compact footer keys.
  - **Standard (`80–119 cols`)**: primary view + focused metadata or key-value summary.
  - **Wide (`>= 120 cols`)**: optional master-detail split, still capping prose measure at `~72ch`.
  - **Short (`< 24 rows`)**: clamp viewport height cleanly (`max(1, h - chrome)` — never panic on negative height).
- **Universal keyboard ergonomics**:
  - `↑/↓` and `j/k` (when no text input is focused) to navigate; `Enter` to open/confirm; `Esc` to go back/close overlay; `Tab`/`Shift+Tab` to switch panes; `/` to filter; `?` for full help; `q` / `Ctrl+C` to quit cleanly.
  - Focus must be unmistakable without relying solely on color: combine **accent border/foreground** + **leading marker (`▸`)** + **bold label**.

See [references/tui-layout-and-interaction.md](references/tui-layout-and-interaction.md) for layout patterns and Go/Charmbracelet implementation blueprints.

---

## 6. Compatibility & Accessibility Checklist

Verify every item before marking any CLI or TUI complete:

- [ ] **Streams separated**: Primary data/JSON goes to `stdout`; spinners, progress, prompts, and errors go to `stderr`.
- [ ] **Non-TTY safe**: When `stdout` is piped (`!isatty`), automatically disable ANSI color, cursor movement, spinners, and interactive prompts; support `--json` or `--plain` where scriptable.
- [ ] **Env vars honored**: Respect `NO_COLOR` (non-empty disables colors), `FORCE_COLOR` / `CLICOLOR_FORCE`, `TERM=dumb` (zero ANSI/cursor codes), and `ACCESSIBLE=1` (linear screen-reader prompts without redraw loops).
- [ ] **Theme safe**: Tested conceptually or visually on both **dark** and **light** terminal backgrounds (no invisible white-on-cream or black-on-charcoal text).
- [ ] **Graceful symbols**: All borders, trees, and status marks work in standard Unicode and degrade cleanly to ASCII; zero mandatory Nerd Font glyphs.
- [ ] **Responsive resize**: Tested at `< 80`, `80`, `120+` columns and short heights (`< 24` rows) with zero panics or broken wrapping.
- [ ] **Clean exit**: `q`, `Esc`, and `Ctrl+C` always restore cursor visibility, exit alt-screen, and return semantic exit codes (`0` success, `1` runtime/error, `2` usage/CLI args, `130` SIGINT).
- [ ] **Focused & calm**: No splash banners, no decorative boxes around single lines, no emoji clutter, <= 2 nested borders, readable `<= 75ch` prose, and actionable errors/empty states.
