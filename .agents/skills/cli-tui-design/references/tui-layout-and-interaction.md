# TUI Layout, Spatial Rhythm & Keyboard Interaction

A terminal grid has no subpixel margins or font-size hierarchy — you communicate structure solely through **alignment, whitespace, weight/color contrast, and restrained box drawing**.

## 1. Spatial Rhythm on a Character Cell Grid

- **Use indentation and blank lines before borders (Law of Proximity)**:
  - `1 blank line` between distinct sections.
  - `2 spaces` of left indent for child items under a heading.
  - `1–2 spaces` horizontal padding inside bordered panes (`Padding(0, 1)` or `Padding(1, 2)` in Lip Gloss).
- **Use borders sparingly (Law of Common Region)**:
  - Draw borders only to delimit a focused pane, a modal/overlay, or a compact summary card.
  - Never wrap every list row or every single-line alert in its own box.
  - Maximum nesting depth: **2 borders** (e.g., outer panel + focused sub-pane or modal).
- **Readable Measure (`45–75ch`)**:
  - Wrap descriptions, help text, and error explanations to **`max 65–72 columns`**.
  - Tables and logs may span wider columns, while prose paragraphs stay capped so lines stay effortless to scan.
- **Visual Hierarchy Tiers**:
  1. **Primary**: Bold + accent or crisp high-contrast foreground (view title, selected row, active status).
  2. **Secondary**: Regular foreground (row labels, primary columns, section headers).
  3. **Tertiary**: Muted/dim foreground (timestamps, IDs, token counts, key hints).

## 2. Progressive Disclosure (Hick's & Miller's Laws)

- **Keep initial panels minimal**: Show only what answers *"What is happening right now, and what key can I press next?"*
- **Group into 3–4 chunks**: Group help items, status rows, and dashboard metrics into small named clusters (`Status`, `Active Task`, `Usage`) rather than a 20-line wall of ungrouped fields.
- **Expand on demand**:
  - Collapsed summary row by default: `▸ Task #2  RUNNING  dev  (12s)`
  - Press `Enter` to expand inline details (`▾`) or open a detail pane (`Session ID`, `Tokens`, `Last output`).
  - Keep footer shortcuts to **3–5 primary keys**; tuck the full shortcut table behind `?`.

## 3. Responsive Terminal Breakpoints

Always react to terminal resize events (`tea.WindowSizeMsg` in Bubble Tea / `SIGWINCH`), including **initial startup dimensions**:

| Terminal Width | Layout Strategy |
|---|---|
| **`< 80 cols` (Narrow / split pane)** | Single-column stack; hide secondary table columns (timestamps, IDs); truncate paths in the middle (`.../internal/tui/model.go`); wrap help footer or keep only top 3 keys. |
| **`80 – 119 cols` (Standard)** | Primary content + concise 1-line header/status bar + compact key footer; keep wrapped prose `<= 72ch`. |
| **`>= 120 cols` (Wide)** | Optional 2-column master/detail split (e.g., 35% list / 65% detail, capping detail prose at `~72ch`). |
| **`< 24 rows` (Short terminal)** | Dynamically compute viewport height (`max(1, height - headerHeight - footerHeight)`), never assume fixed row counts or pass negative heights to `viewport`/`table`. |

## 4. Universal Keyboard Ergonomics & Focus

Follow terminal muscle memory (**Jakob's Law**):

| Key | Standard Action |
|---|---|
| `↑` / `↓` (and `k` / `j` outside text inputs) | Move cursor / scroll |
| `←` / `→` (and `h` / `l` outside text inputs) | Collapse/expand tree or switch tabs |
| `Enter` / `Space` | Activate selection, expand/collapse detail, toggle item |
| `Tab` / `Shift+Tab` | Cycle focus between panes or form fields |
| `/` | Enter filter / search mode (show `Esc clear` when active) |
| `?` | Toggle compact vs full keybinding help overlay |
| `Esc` | Close overlay, clear active filter, or return one level (never silently lose unsaved input) |
| `q` / `Ctrl+C` | Quit cleanly (ignore `q` while typing in a text input!) |

- **Unmistakable focus**: Highlight the focused pane/item using **3 redundant signals**: accent border/color + leading indicator (`▸`) + bold text. Unfocused panes dim their borders.
- **Inline vs Alt-Screen**:
  - Use **normal scrollback** for short commands, streaming builds, and linear prompts (so users can scroll up and copy output naturally).
  - Use **alt-screen** (`view.AltScreen = true` in Bubble Tea v2 / `tea.WithAltScreen()` in v1) for interactive dashboards, multi-pane explorers, and pagers.

## 5. Bubble Tea / Lip Gloss Implementation Blueprint

```go
// Responsive viewport sizing (Bubble Tea v2 View + WindowSizeMsg)
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		chrome := lipgloss.Height(m.headerView()) + lipgloss.Height(m.footerView())
		vpHeight := max(1, msg.Height-chrome)
		m.viewport.SetWidth(msg.Width)
		m.viewport.SetHeight(vpHeight)
		m.help.Width = msg.Width
	}
	return m, nil
}

func (m model) View() tea.View {
	v := tea.NewView(lipgloss.JoinVertical(lipgloss.Left,
		m.headerView(),
		m.viewport.View(),
		m.footerView(),
	))
	v.AltScreen = true
	return v
}
```
