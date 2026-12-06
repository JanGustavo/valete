# Terminal Compatibility & Accessibility

Terminal software runs across vastly different emulators (Ghostty, Kitty, WezTerm, Alacritty, iTerm2, GNOME Terminal, Windows Terminal, tmux, SSH, CI logs, `TERM=dumb`) and pipes (`| jq`, `| grep`). Compatibility is a core design constraint, not an afterthought.

## 1. Stream Separation (`stdout` vs `stderr`)

- **`stdout`**: Primary data output only (tables, records, JSON, `--plain`, generated text).
- **`stderr`**: Spinners, progress bars, interactive prompts, warnings, diagnostics, and error messages.
- **Why**: Users piping `mycli list --json | jq .` or `mycli status > out.txt` expect clean data on `stdout` without spinner escape sequences corrupting the stream.

## 2. TTY Detection & Scripting Contract

Check `isatty` on **both** `stdout` and `stderr` (and `stdin` before reading interactive input):

| Condition | Behavior |
|---|---|
| `!isatty(stdout)` | Disable colors (unless `FORCE_COLOR`), disable column padding tricks if `--plain`/`--json`, never emit alt-screen or cursor movement on `stdout`. |
| `!isatty(stdin)` | Never block on interactive prompts (`confirm`, `select`); accept flags/stdin or fail fast with exit code `2` + exact non-interactive flag hint. |
| CI environment (`CI=true`) | Prefer linear step logs (`[1/4] ...`) over animated spinners that spam carriage returns (`\r`) into CI log viewers. |

## 3. Color Profiles & Environment Variables

Follow the standard precedence order when resolving color support:

1. **`TERM=dumb`**: Disable **all** ANSI escapes, colors, bold/dim SGR codes, spinners, and cursor control. Emit plain text.
2. **`NO_COLOR` (set and non-empty, `no-color.org`)**: Disable all foreground/background color codes. Keep clean structural spacing and optionally minimal non-color emphasis (or plain ASCII if strict).
3. **`CLICOLOR=0`**: Same as disabling color when not forced.
4. **`FORCE_COLOR` / `CLICOLOR_FORCE` (non-empty and != `0`)**: Enable color output even when piped.
5. **Detected Color Profile**: Degrade gracefully across tiers:
   - **TrueColor (24-bit `#RRGGBB`)** -> **ANSI 256 (`0–255`)** -> **ANSI 16 (`0–15`)** -> **NoColor / Ascii**.

### Go / Charmbracelet Pattern (Lip Gloss v2 + `colorprofile`)

```go
profile := colorprofile.Detect(os.Stdout, os.Environ())
complete := lipgloss.Complete(profile)
accent := complete(
    lipgloss.Color("1"),       // ANSI 16 fallback
    lipgloss.Color("160"),     // ANSI 256 fallback
    lipgloss.Color("#C8102E"), // TrueColor
)
```

For light/dark background detection in Lip Gloss v2:

```go
hasDark := lipgloss.HasDarkBackground(os.Stdin, os.Stdout)
lightDark := lipgloss.LightDark(hasDark)
ink := lightDark(lipgloss.Color("#1A1A1A"), lipgloss.Color("#E6E1D8"))
```

*(In Lip Gloss v1, `lipgloss.AdaptiveColor{Light: "...", Dark: "..."}` and `lipgloss.CompleteAdaptiveColor{...}` handle the same pairing automatically.)*

## 4. Glyph & Border Degradation (Unicode vs ASCII)

Never depend on Nerd Fonts (`\uf...` Private Use Area) or wide multi-codepoint emojis (`🚀`, `⚠️`) for core UI structure — they render as `□` tofu on minimal terminals or misalign tables due to ambiguous East Asian / variation-selector cell widths.

| Role | Standard Unicode (Default) | ASCII Fallback (`--plain` / `TERM=dumb` / non-UTF8) |
|---|---|---|
| Box corners / edges | `╭─╮ │ ╰─╯` or `┌─┐ │ └─┘` | `+-+ \| +-+` |
| Active / selected item | `▸` | `>` |
| Success | `✓` | `+` or `[ok]` |
| Error / fail | `✗` | `x` or `[err]` |
| Warning | `!` | `!` |
| Pending / bullet | `•` or `○` | `*` or `-` |
| Progress bar | `━` / `─` or `█` / `░` | `#` / `-` |
| Expanded / collapsed | `▾` / `▸` | `v` / `>` |
| Truncation | `…` | `...` |

## 5. Screen Readers & Accessible Mode

Live ANSI cursor-redrawing loops confuse screen readers (VoiceOver, NVDA, Orca) because every frame re-announces the whole region.

- Honor **`ACCESSIBLE=1`** (or `--accessible`): switch interactive forms/wizards to linear line-by-line prompting without cursor redraws.
- In Charmbracelet `huh` (v2):
  ```go
  accessible := os.Getenv("ACCESSIBLE") != ""
  form := huh.NewForm(groups...).WithAccessible(accessible)
  ```
- Provide a `--no-color`, `--plain`, or `--json` flag so assistive scripts and automation can parse output cleanly.

## 6. Clean Signals, Terminal State & Exit Codes

- **Always restore terminal state** on exit, panic, or `SIGINT`/`SIGTERM`: show cursor (`\x1b[?25h`), exit alt-screen (`\x1b[?1049l`), disable mouse tracking, restore cooked mode. (Bubble Tea handles this automatically when using `tea.Program` and avoiding `os.Exit` inside `Update`.)
- **Respect standard exit codes**:
  - `0`: Success
  - `1`: General runtime / operational failure
  - `2`: Invalid CLI flags, arguments, or usage error
  - `130`: Interrupted by `SIGINT` (`Ctrl+C`)
