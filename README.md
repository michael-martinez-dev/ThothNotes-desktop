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

The first frontend build also downloads about 23 MB of pinned MiniLM and
tokenizer files from Hugging Face. The build checks SHA-256 digests and caches
the files in `frontend/public/semantic/`. To build without contacting Hugging
Face, set `THOTH_MODEL_DIR` to a directory containing verified copies of
`model.onnx`, `tokenizer.json` and `tokenizer_config.json` from that cache.
See `frontend/scripts/semantic-assets.mjs` for the upstream filenames and
revision. The model and ONNX Runtime WebAssembly add about 38 MB of assets
before compression. Installed apps use only the bundled files.

## Android phone preview

This experimental build runs the same frontend and Go services on an ARM64
Android phone (Android 7.0 or newer). The launcher name is **Thoth Mobile**.
The package `dev.michaelmartinez.thothnotes.preview.mobile` keeps its own notebook
in app-private storage. Nothing syncs with the desktop. Use sample notes.
Uninstalling the preview removes its notebook.

Build from x86-64 Linux or WSL2 with the Go, Node and Wails versions above.
Install OpenJDK 21 and the [Linux Android command-line tools](https://developer.android.com/tools/sdkmanager).
In WSL, use the Linux SDK and NDK. Windows platform tools can still handle
the USB installation. Adjust `ANDROID_HOME` if your SDK is elsewhere.

```bash
export ANDROID_HOME="$HOME/Android/Sdk"
export PATH="$ANDROID_HOME/cmdline-tools/latest/bin:$ANDROID_HOME/platform-tools:$PATH"
sdkmanager "platform-tools" "platforms;android-36" "build-tools;36.0.0" "ndk;28.2.13676358"
wails3 task android:apk
```

The task builds and verifies `bin/Thoth-Mobile-arm64.apk` using the Android
host and Gradle wrapper from the pinned Wails module. The first build downloads
dependencies. No emulator, connected phone or running dev server is required.

If `adb devices` lists the phone, run `adb install -r bin/Thoth-Mobile-arm64.apk`.
If only Windows sees the phone, run `explorer.exe bin` in WSL and use Windows
ADB from that folder. You can also copy the APK to the phone and open it there.
Keep using the same debug signing key for updates. An APK built on another
machine may use a different key and fail to install over an existing preview.
For a separate install, run `THOTH_SIDE_BY_SIDE=1 wails3 task android:apk`.
This produces `bin/Thoth-Mobile-Test-arm64.apk` with the label **Thoth Mobile Test**
and its own empty notebook. Keep the original app installed to retain its data.

Thoth Mobile can coexist with the earlier Thoth Preview build. The two
notebooks are independent.

### Phone navigation

- Use **Notes** and **Important** to filter the notebook. Tap **+** to write.
- Tap a note to read full screen. Use the star to toggle its importance or
  **Edit note** to make changes. Cancel or Android Back checks for unsaved edits.
- Expand **Recall** or **Discovery** below the summary and tap a match. The back
  arrow and Android Back retrace your steps, restoring the previous reading
  position and expanded section. Revisiting an earlier note resumes that visit.
- **X** returns directly to the notebook, keeping your search, filter and list
  position. While writing, Recall below the editor opens a read-only preview
  so you can return to the same draft.

The single-page layout applies up to 700 CSS pixels wide and on coarse-pointer
devices up to 960 pixels wide. Larger windows retain the desktop layout.

## Notebook storage and upgrades

Close the previous version before launching this one. The default notebook is
`~/.thoth/`. If there is no database there yet and `~/notes.db` exists, Thoth
takes a SQLite snapshot including committed WAL changes, checks its integrity,
foreign keys and required columns, then publishes it as `~/.thoth/notes.db`.
The original remains in place. Existing notebooks take precedence on later
launches. Edits made in the older app after migration do not sync across.

Thoth adds the `assets` and `note_assets` tables without rebuilding note or tag
tables. Original images live under `assets/images/` inside the notebook.
**Close Thoth and copy the entire notebook directory for backups or moves.**
Copying only the SQLite file omits the images.

To try a separate notebook, set `THOTH_HOME` to its directory. A custom
directory opens its own `notes.db` and skips the import from your home folder.
Use a local filesystem that supports SQLite locking and hard links.

```sh
THOTH_HOME="$HOME/thoth-sandbox" wails3 dev
```

## Images

1. Put the cursor in the note body in **Write** mode. Choose **Add image**,
   paste a screenshot or drop image files into the text area.
2. Use **Fit** or choose an image width before insertion. Edit the text
   between the square brackets to give the image a searchable description.
   For an existing image, change the optional `"width=480"` in the Markdown.
3. Open **Preview** to check the image, then save. Click an image in the reader
   or preview to enlarge it. Press Escape to close it.

### Pasting from Windows into WSL

Use **Win + Shift + S** to take a screenshot, then press **Ctrl + V** in the
note body. You can also copy one local image in File Explorer and click
**Paste image**. [WSLg doesn't forward drags from Windows File Explorer](https://github.com/microsoft/wslg/issues/84)
to the Linux editor. If you see a crossed-out cursor, use **Ctrl + C** in
Explorer and **Paste image** in Thoth, or choose **Add image**.
To test drag-and-drop within WSL, drag from a Linux file manager into the
note body in **Write** mode. A dashed outline indicates a recognized target.

On WSL, **Paste image** and paste shortcuts that deliver no usable content
to WebKit use Windows PowerShell to read the image on demand. This requires
WSL interoperability and the default Windows mount at `/mnt/c`. The image
travels through a pipe without a temporary file. Ordinary text paste stays
in the editor.

### Limits and storage

Thoth accepts PNG, JPEG, GIF and WebP images up to 12 MiB and 24 megapixels each,
with up to 48 MiB of unique new images staged per draft. Canceling the draft
discards the staged bytes. If saving fails, you can retry without reattaching.

The `thoth-asset://` references identify the original bytes by SHA-256. Identical
files share one copy even with different filenames. Copying an image reference
works within the same notebook. Removing a reference or deleting a note unlinks
it but retains the original on disk, even after the last link is gone.
External Markdown image URLs remain external.

## Use

- Press **Ctrl+N** to create a note, **Ctrl+S** to save and **Ctrl+K** to search. Command works on macOS.
- Enter comma-separated tags. Switch between **Write** and **Preview** without saving.
- Start each checklist item on its own line. Both `- [x]` and `-[x]` work.
- **Keyword** search is local, case-insensitive and updates as you type. All words must match,
  but they can occur in different fields. Title matches rank above tags, summaries
  and note bodies. Clear the search with Escape. **Important** filters the results.
- Save before closing the window. The discard prompt covers navigation inside the app.

## Transfer a notebook (Phase 4B.1)

With the editor closed, use the archive button next to the theme toggle.
Choose **Export notebook** and save a new `.thoth` file. On Android use the
system document picker. Keep the file private. Backups are unencrypted.

### Taking analysis to another device (Phase 4D.1)

1. On the source device, finish analyzing at least two notes in **Concepts**.
   Wait for the concepts to show **Embedded**. Export with **Include analysis**
   checked. The result shows how many passages, concepts and embeddings were saved.
2. On the receiving device use **Choose .thoth file to import**. Review the
   counts and conflicts. Choose **Import notes and analysis** or, if the
   notes already exist, **Import missing analysis**.
3. Open a transferred note and check **Concepts** and **Discovery**.
   Neither needs Ollama to browse existing results. Generating a new
   explanation or analyzing changed passages still requires a local model.

A copy exported before 4D.1 has no analysis. Export it again from the
device where the concepts were generated. The new reader accepts both
formats. Uncheck **Include analysis** for an older receiver or to leave
out derived data. The exporter also uses the original format if there is
no analysis to transfer.

Import adds notes and fills missing analysis on identical copies without
changing their text, timestamps, tags, Important flag or existing concepts.
A changed note with the same UUID is skipped. If identical text and metadata
match several local copies, only an exact UUID match can receive analysis.
These are manual snapshots. There is no synchronization or deletion propagation.

The original v1 ZIP stores saved notes, dates, tags, Important flags and
stable UUIDs in `notebook.json`, plus one copy of each referenced image
keyed by SHA-256. Version 2 adds `knowledge.json` with completed analysis
runs, model provenance, quoted evidence, concept vectors and any available
semantic search vectors. Only completed work travels. Pending vectors may
still need indexing. Drafts, SQLite schemas, model weights, server settings
and temporary explanations stay on the source device.

Import checks the passage hashes against locally parsed Markdown, verifies
quotes and checks embedding sizes and normalization. These checks cannot
establish the truth of a model suggestion. Import backups from trusted
sources. If the index or encoder version differs, only notes and images
are imported and the preview explains why. Invalid analysis in the current
format fails validation before import. Local index rows are rebuilt with
the destination note IDs in the same transaction as the import.

Original image filenames become content IDs. Export fails if a referenced
image is missing or damaged. Raw `notes.db` files are unsupported. Limits
are 32 MiB for the manifest, 64 MiB for analysis, 512 MiB uncompressed
overall, 10,000 entries and 12 MiB / 24 megapixels per image.

## Recall

While you read or pause during writing, Recall looks for up to three other
notes with overlapping terms. On wide windows look in the right sidebar.
In a narrow desktop window, expand Recall above the editor. The panel stays hidden
when there is no strong match.

Each suggestion shows shared terms and an excerpt. Click it to read the
saved note. Press Escape to return without saving or discarding your draft.

Matching runs locally in memory. It favors titles, tags, summaries and terms
that appear in fewer notes. It also considers note text and image captions.
A single shared word is insufficient. Recall does not interpret image pixels,
generate connections, or modify notes or tags.

### Future exploration history

Consider an optional, local history of the connections a reader chose to
follow through Recall or Discovery suggestions. A reader could retrace
a path across subjects and clear it when finished. Merely displaying a
suggestion should never count as a visit. Today's back stack is temporary
and does not write a history to the notebook.

## Local passage index (Phase 4A)

Keep writing ordinary Markdown. Thoth keeps one note in the editor and stores
derived passages in the same notebook's SQLite database. This takes additional
disk space. Nothing leaves the device. The Go passage index runs independently
of the semantic model. Keyword search and Recall keep their existing logic.

On first open, Thoth queues existing notes. Saves queue changes to the title,
summary or body in the note transaction. The background worker parses one note
at a time, outside the database lock. It keeps heading context, paragraphs,
lists, code and image captions. Long blocks split at up to 800 Unicode code
points, preferring whitespace. This limit is independent of the encoder’s token
limit. The original Markdown, tags and images stay intact.

The `indexing_jobs` table holds one row per note. Version zero means pending.
A completed row identifies the passage format, including notes with no text.
Failed writes retry with backoff. Unfinished work resumes on next open.
Replacing or deleting a note invalidates pending results and removes old
passages. The worker commits a complete set of `note_chunks` only if the
original job is still current. A hash of heading and passage text identifies
unchanged content.

For a local smoke test, save one note with `# TCP` and `# UDP` sections, each
with a paragraph. Inspect a test notebook with SQLite in read-only mode.

```sql
SELECT n.title, j.indexed_version, c.ordinal, c.heading, c.body
FROM notes n JOIN indexing_jobs j ON j.note_id = n.id
LEFT JOIN note_chunks c ON c.note_id = n.id
ORDER BY n.id, c.ordinal;
```

The sections should have separate rows with the same note ID once indexed.
Edit one section and check that the old passage disappears. Delete the test
note and verify its rows disappear. The synthetic examples in
`backend/knowledge/testdata/notebook.json` are retrieval test fixtures. They are never imported into a user's notebook.

## Semantic search (Phase 4B)

Choose **Semantic** below the search box on desktop or mobile. The first time,
leave it selected while Thoth indexes the notebook. Results can be incomplete
until indexing finishes. Try “shortest route between network nodes” against a
note about Dijkstra’s algorithm. The list shows the best matching passage per
note. Open a result to read the original. **Important** limits both search modes.
The selection is remembered on this device. Switching back to **Keyword** stops
the worker. If the WebView cannot run the model, choose **Retry** or **Keyword**.

Thoth uses the quantized English all-MiniLM-L6-v2 encoder with ONNX Runtime
in a single-threaded Web Worker. No Ollama server, account or API key is needed.
Thoth embeds passages and longer individual sentences with their Markdown
heading path. The model reads up to 256 tokens per input. It cannot interpret
image pixels. The Go backend stores normalized 384-element float32 vectors
(1,536 bytes each) in `semantic_passages` in the notebook database. A missing
vector is pending work. Unchanged text and heading pairs retain their vectors
across edits and restarts. Changing the encoder or preprocessing requires
bumping both `semanticModel` and `indexVersion`.

Search compares a query against current passages using exact cosine similarity.
It returns at most ten notes with scores of at least 0.33. The cutoff is provisional.
Scores measure similarity. Related ideas can still be missed. Query vectors
are temporary. No tags, links or explanations are generated.

Run `npm --prefix frontend run evaluate` to check the encoder and print ranks
and scores on the synthetic notebook. This compares full example texts in
isolation. In-app rankings can differ because the app also scores sentences
and heading context. Check progress on a test notebook with SQLite.

```sql
SELECT count(*) AS passages, count(vector) AS embedded
FROM semantic_passages p JOIN indexing_jobs j ON p.job_id = j.id;
```

## Local concepts (Phase 4C)

This optional experiment uses a separate Ollama installation. Keyword,
Semantic and Recall still work without it. To try the default model, install
Ollama and run `ollama pull qwen3:4b`. Start `ollama serve` if the service
is not already running. Check `ollama list` for the exact local model tag.

On desktop, open **Concepts** from the bottom of the reading pane. The glossary
fills the app window. Press Escape or close it to return to your reading position.
On phones and in Recall previews, expand **Concepts** below the note.
Start with **Analyze this note**.
**Analyze all notes** includes every saved note, including future saves and
imports during this session. **Stop analysis** cancels an active request.
Once up to date, Thoth watches the selected note or notebook for saved
changes. **Stop watching** turns off those updates. Semantic search and
opening a result leave that selection alone. To switch, open **Concepts**
on the new note and choose **Analyze this note**. If the previous job is
still running, **Stop and analyze this note** switches to the new note
and keeps completed results. Restarting the app leaves extraction off.

The glossary lists suggestions alphabetically with their source quotes and
embedding status. It lives outside the note and never changes your Markdown.
An exact quote proves where the text came from. Check the model's interpretation
yourself. These suggestions leave tags, Recall and search ranking unchanged.

The app sends one saved passage and its heading at a time to the local
Ollama service at `http://127.0.0.1:11434`. Use a trusted, local-only server.
The adapter rejects redirects and cloud tags and checks for an installed
GGUF model. There is no remote API option or automatic download. On Android,
Ollama must run on the phone itself. A Windows service may be unreachable
from a WSL app if they have separate loopback interfaces.

The model list check has a 15-second timeout. Loading the model and generating
a response can take several minutes on a phone, so Thoth allows up to 20
minutes per passage. The timer shows elapsed time for the current request.
You can stop at any time. If a passage times out, retry the note or select
a smaller installed model. Retrying with the same model reuses completed
passages and resumes with the unfinished ones.

Thoth requests up to two concepts per passage with structured output, thinking
disabled and a 384-token generation cap. Each concept needs a name, a short
abstraction and verbatim evidence of at least three words. The index caches
completed passages (including empty results) by note, heading/text hash,
model tag, weights digest and prompt revision. Editing a passage invalidates
its suggestions. Completed suggestions persist after Stop. MiniLM embeds
the name and abstraction separately from the original passage.

For the opt-in integration test, run
`THOTH_TEST_OLLAMA=qwen3:4b go test -count=1 -v ./backend/knowledge -run TestLocalOllama`.
It uses a fixed synthetic telemetry passage. Other tests use a local test
server or an in-memory extractor.

## Discovery (Phase 4D)

Analyze at least two saved notes in **Concepts**, then open one in reading
mode. Existing embedded concepts work without another analysis run. Look
under **Recall** in the right sidebar, above the reader in a narrow desktop
window, or below the summary on a phone. The **Important** filter remains
in the notes list. Discovery compares the whole notebook even during a search.

Each suggestion pairs the two concept names and their explanations. Select
the card to preview the other note on desktop or follow it on mobile. Open
**Compare passages** to check the source quotes. Browsing uses SQLite and
does not start Ollama. **Explain with Ollama** explicitly sends just those
quotes to the local model selected in Concepts. It asks for a shared mechanism
and a limit of the analogy. The model may decline or misinterpret a link.
Closing the comparison cancels the request. The answer is temporary.

The matcher compares the current note's concept vectors to other notes'
vectors with exact cosine similarity. It ignores deleted or changed passages,
incompatible encoders and identical quotes. It keeps the strongest pair per
note and returns up to three notes. The initial cutoffs are experimental.
Scores from 0.52 up to 0.62 require a shared descriptive term outside the
concept names. At 0.62 or above, paraphrases can match without shared terms.
An empty panel is expected when no pair qualifies. No links or tags are
written to your notes.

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
