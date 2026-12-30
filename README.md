# Thoth Notes Desktop

An offline Markdown notebook built with Go, Wails 3.2.0, Svelte 5 and SQLite.

## Run from source

Install Go 1.26 or newer, Node.js 24 with npm and a C compiler for SQLite.
For Ubuntu 24.04 or WSL with WSLg, install the GTK 3 and WebKitGTK 4.1 headers.

```sh
sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
```

Install the versioned CLI once. The tasks call the executable named `wails3`
even on systems with another executable called `wails`.

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0
export PATH="$(go env GOPATH)/bin:$PATH"
wails3 version
```

If you set `GOBIN`, put that directory on your PATH instead.
Run the following in the project root.

```sh
wails3 dev
```

The first run installs locked dependencies, generates TypeScript bindings,
builds the frontend and starts Vite on loopback port 9245. The Linux task
selects GTK 3 automatically. Remove the old Wails 2 command and host override
from any local scripts. Set `WAILS_VITE_PORT` to use another port.

## Existing notebooks

Both versions use `~/notes.db`. Close Thoth and copy the database before
trying a new build. On Linux you can run the following while Thoth is closed.

```sh
if [ -f ~/notes.db ]; then cp -n ~/notes.db ~/notes.db.before-wails3; fi
```

Thoth creates tables in an empty database. It checks existing tables without
rewriting them. If required fields are missing, it reports an error and leaves
the notebook in place. Existing duplicate tags and unknown creation dates
remain intact. A failed save leaves the draft open for retry.

## Use

- Press **Ctrl+N** to create a note, **Ctrl+S** to save and **Ctrl+K** to search. Command works on macOS.
- Enter comma-separated tags. Switch between **Write** and **Preview** without saving.
- Start each checklist item on its own line. Both `- [x]` and `-[x]` work.
- Search is local, case-insensitive and updates as you type. All words must match,
  but they can occur in different fields. Title matches rank above tags, summaries
  and note bodies. Clear the search with Escape. **Important** filters the results.
- Save before closing the window. The discard prompt covers navigation inside the app.

## Recall

While you read or pause during writing, Recall looks for up to three other
notes with overlapping terms. On wide windows look above Important notes.
In a narrow window, expand Recall above the editor. The panel stays hidden
when there is no strong match.

Each suggestion shows shared terms and an excerpt. Click it to read the
saved note. Press Escape to return without saving or discarding your draft.

Matching runs locally in memory. It favors titles, tags, summaries and terms
that appear in fewer notes. It also considers note text and image captions.
A single shared word is insufficient. Recall does not interpret image pixels,
generate connections, or modify notes or tags.

## Build and test

| Command | Purpose |
| --- | --- |
| `wails3 build` | Build the executable under `bin/` |
| `wails3 task run` | Launch the last build |
| `wails3 task test` | Build the frontend, check Svelte, run Node and Go tests and run Go vet |
| `go test ./backend/...` | Run SQLite tests independently |
| `wails3 package` | Build a Windows installer on Windows with NSIS, WebView2 and a cgo-compatible compiler |

The Makefile wraps these tasks. Use `make dev`, `make build`, `make test`,
`make run` or `make prod`. Bindings and frontend assets are generated locally.
