# hunsu

[한국어](README.md) | English

A local, HTML-native design tool: edit pages by hand or have an LLM build and refine them, live in your browser.

![hunsu demo: select a heading, ask to make it amber and larger, check at mobile width, then undo](docs/demo.gif)

- **Build and edit by talking**: create pages and a design system from an empty folder, then refine with "make this button bigger".
- **Select elements**: click in the render view to say "this"; double-click to edit text in place.
- **Design system**: `DESIGN.md` (rules) and `design.css` (values), shared by every page and the LLM.
- **Assets**: drop in images and fonts; the LLM uses them in pages.
- **External agents (MCP)**: MCP clients such as Claude Code or Codex see your selection and edit files directly.
- **Undo and versions**: roll back a whole request in one step, or return to any thumbnailed version.
- **Export**: folder ZIP, single-file HTML per page, PNG.
- **Variants**: make 2–3 takes on one request at once, compare side by side, pick one.

The UI is in English by default; switch to Korean from the language menu above the file panel.

## Requirements

- macOS
- LLM for the browser chat: [Claude Code](https://claude.com/claude-code) CLI (`claude`) or [Codex](https://github.com/openai/codex) CLI (`codex`), logged in
- Chrome (optional): lets the LLM look at the rendered result. Chromium, Edge and Brave work too; without one, only this feature is off
- Go 1.27+: to build (`brew install go`)

## Install

Clone and build from GitHub.

```bash
git clone https://github.com/zzzinho/hunsu.git
cd hunsu
go build -o hunsu .
sudo mv hunsu /usr/local/bin/   # to run hunsu from anywhere
```

To update, run `git pull` in the cloned folder, then build and move it again.

## Run

```bash
hunsu                # without a folder, opens ./design (created if missing)
hunsu ~/designs      # opens that folder; `hunsu .` opens the current directory. Flags may go before or after the folder
```

Serves at the folder's own port and opens your browser. The first folder you open gets `http://127.0.0.1:7777`, the next ones 7778, 7779…, and each folder keeps its port across runs (`~/Library/Application Support/hunsu/ports.json`). You can run several folders at once; running a folder that is already open opens its page. `-port 8888` uses another port for that run only, `-no-open` skips the browser. `-provider codex` picks the LLM (by default the first installed of claude, codex). If it is not installed or logged in, the terminal and the chat tell you which command to run.

## Usage

![hunsu screen: file panel, mobile render at 75% with a heading selected, editor and chat](docs/screenshot.png)

The screen has a file panel, render view, and editor & chat panel. Drag borders to resize (double-click to reset); collapse panels from the toolbar.

**Chat**

- Ask "make a café landing page", "add a menu page with the same design", "round the buttons on every page". New pages open automatically.
- Progress shows like "Writing index.html · 12.4KB · 23s". While running, Send becomes Cancel.
- The conversation continues per project. New chat starts over.
- Choose Compare 2 or Compare 3 before sending to build takes in different directions (faithful, bold, restrained) at once. Compare them side by side; Pick this one makes it the current state and keeps the others as versions. Your files stay untouched until you pick.
- Undo restores the state before the last request; repeat to go further back.
- Versions lists the versions saved after every request and before every undo, with thumbnails. Restore any of them (Undo reverts a restore too), or save one yourself with Save current state. The last 100 are kept.
- Models come from the provider. The claude provider defaults to opus, with sonnet and haiku. A new page takes about 1 min 40 s with opus, about 30 s with haiku.

**Select an element**

Click an element with the select tool (V); a selection chip appears above the input. Ask "make this red". The selection survives page reloads; clear it with Esc or ×.

| Tool | Behavior |
|---|---|
| Select (V) | Click to select, double-click to edit text. Links and buttons don't fire |
| Hand (H) | Drag to move inside the page. A click without dragging works normally |
| Mobile / Desktop | 390px / full render width |
| − 100% + | Zoom 25–300% |

**Edit text in place**

Double-click an element that holds only text (headings, buttons, links) to edit it. Enter or clicking elsewhere saves to the source; Esc cancels. Text the source doesn't contain, such as text written by page JavaScript, is not saved and you are told why. Like editor saves, this is not part of Undo.

**Design system**

| File | Contents |
|---|---|
| `design.css` | CSS variables and shared classes, linked by every page |
| `DESIGN.md` | Rules in prose, followed by the LLM |

Both are pinned at the top of the file panel (click to create if missing) and sent to the LLM on the first request of a conversation and whenever they change.

**Assets**

Drop images (png, jpg, gif, webp, avif, svg) or fonts (woff, woff2, ttf, otf) anywhere on the screen, or pick them with Upload images or fonts, to save them in `assets/`. Up to 10 MB per file; existing names are rejected. The list is sent to the LLM with every request. Assets are not part of undo; delete them in Finder.

**Export**

Download from Export in the toolbar.

| Item | Contents |
|---|---|
| This page · single HTML file | HTML with `design.css` and assets inlined. Opens the same anywhere |
| This page · PNG | Full page at the width you are viewing (mobile 390px, desktop 1280px). Needs Chrome |
| Whole folder · ZIP | Design system, pages, assets (without `.hunsu/`) |

**Edit directly**: edit in the source editor and press ⌘S. Edits from other editors show up within 0.5 s and are reported to the LLM on the next request.

## External agents (MCP)

hunsu runs a standard MCP (Streamable HTTP) server. Agents read the browser state and edit files directly; hunsu redraws immediately.

1. On startup hunsu prints the folder's MCP URL and token: `http://127.0.0.1:<folder port>/mcp`, `Authorization: Bearer <token>`. All folders share the token.
2. Register it once per folder in your MCP client. In Claude Code, registering from the design folder scopes it to that folder:
   ```bash
   cd ~/designs
   claude mcp add --transport http hunsu http://127.0.0.1:7777/mcp -H "Authorization: Bearer <token>"
   ```
   If you registered it earlier with `-s user`, remove that: `claude mcp remove -s user hunsu`. For clients without per-folder registration, register each folder under its own name (such as `hunsu-landing`).
3. Ask your agent from the design folder: "change the element I selected in hunsu to red, then make an about page and open it"

| Tool | Behavior |
|---|---|
| `get_context` | Folder path, pages, assets, design system, visible page, selected element |
| `checkpoint` | Save before editing; restorable with the browser's Undo |
| `undo` | Restore the last checkpoint |
| `open_page` | Open a page in the browser |
| `screenshot` | Rendered image of a page (when Chrome is available) |

You can keep editing in hunsu while the agent works. New pages show up in the file list right away. If the agent changes a file that has unsaved edits in the editor, you choose Reload or Overwrite.

The token is created once at `~/Library/Application Support/hunsu/mcp-token` (0600) and reused.

## v3: run as a service (in development)

`hunsu serve` is a new screen that treats a design as components and frames. Click an element on the screen, tell your agent "make this bigger", and only that part changes. hunsu calls no LLM here. The agent connected over MCP makes the edits.

```bash
export HUNSU_MCP_TOKEN=$(openssl rand -hex 24)
hunsu serve ~/designs-v3                        # http://127.0.0.1:7790. The folder must exist
claude mcp add --transport http hunsu http://127.0.0.1:7790/mcp -H "Authorization: Bearer $HUNSU_MCP_TOKEN"
```

- The folder holds `tokens.css`, `components/<name>.html`, `frames/<name>.html`, and `INSTRUCTIONS.md` (rules for the agent). The agent reads the file format with `guide`. It differs from the v2 folder.
- Without `HUNSU_MCP_TOKEN`, the screen runs but `/mcp` stays closed.
- The right panel shows the selected element's address, size, and style, and the list of changes. Undo goes back one change at a time.

| Tool | What it does |
|---|---|
| `guide` | Project rules, file format, and file list |
| `selection` | The clicked element: address, files, frames that use it, and measured values |
| `read` | Read files |
| `inspect` | Real position, size, and style of an element and what is inside it |
| `apply` | Edit files. One call is one undo step. Answers with the problems found after redrawing |
| `undo` | Undo the last change |

Plan and order: [`PLAN.md`](PLAN.md) 12 (Korean).

## Shortcuts

| Key | Action |
|---|---|
| V / H | Select / hand |
| Esc | Clear selection |
| ⌘+ / ⌘− / ⌘0, pinch | Zoom in / out / 100% |
| ⌘\\ | Render view only |
| ⌘S | Save |
| Enter / Shift+Enter | Send / new line |

## Design folder

```
designs/
  DESIGN.md, design.css   # design system
  *.html                  # pages (root .html files only)
  assets/                 # images and fonts
  .hunsu/                 # conversation ID, undo snapshots, versions
```

Pages keep CSS and JS inline and link only `design.css` and assets.

## LLM provider

The browser chat's LLM sits behind the `llm.Provider` interface. The provider is chosen only in `main.go`; the Anthropic API and others are added by implementing this interface ([`PLAN.md`](PLAN.md) section 5, Korean).

With Chrome available, the provider gets an MCP server holding only the `screenshot` tool (`/mcp/render`). After creating or substantially changing a page, the LLM looks at the render itself and fixes what it sees.

| Provider | Runs | Isolation | Models |
|---|---|---|---|
| claude | `claude -p` per request | Keeps your settings, hooks, and MCP servers out; runs no commands; only touches files in the folder | opus (default), sonnet, haiku. A small edit with haiku costs under a cent |
| codex | `codex exec` per request | Keeps your config, rules, and project AGENTS.md out; runs commands in a sandbox that can only write to the folder. Your global `~/.codex/AGENTS.md` is still loaded | gpt-5.6-sol (default), terra, luna. A small edit with luna takes about 14 s |

Measurements: [`PLAN.md`](PLAN.md) section 11.

## Development

```bash
go test ./... && node --test web/ studio/
```

| Path | Responsibility |
|---|---|
| `main.go` | Composition: flags, provider choice, server start |
| `internal/project` | Design folder access, blocking outside paths, assets, templates, design rules |
| `internal/watch` | File and file list change detection |
| `internal/llm` | Provider contract |
| `internal/claude`, `internal/codex` | Providers (`claude -p`, `codex exec`) |
| `internal/history` | Snapshots and undo |
| `internal/render` | Headless Chrome screenshots |
| `internal/export` | ZIP, single-file HTML and PNG export |
| `internal/chat` | Request handling: one run at a time, prompt assembly, conversation |
| `internal/server` | HTTP API for the browser |
| `internal/ui` | Browser screen state and commands |
| `internal/mcp`, `internal/mcptools` | MCP server and auth, hunsu tools |
| `web/` | Browser UI (plain JS modules, no build) |
| `serve.go`, `internal/studio`, `studio/` | v3: wiring, HTTP, and screen |
| `internal/workspace`, `internal/atomicfile`, `internal/changes` | v3: project files, safe writes, change history and undo |
| `internal/screen`, `internal/agent` | v3: selection and measured values, MCP tools for agents |

No external dependencies. Coding rules: [`CLAUDE.md`](CLAUDE.md); decisions and measurements: [`PLAN.md`](PLAN.md) (both Korean).

## Limitations

- The render view (iframe) shares hunsu's origin, so JavaScript in a design page can call hunsu's API. Do not open untrusted HTML.
- Pages an agent creates without `open_page` appear in the list on the next interaction.
- Tested on macOS only. Only root `.html` files are pages.
- Classes or ids added by page JavaScript at runtime may end up in the selection path, so an LLM edit may not apply.
