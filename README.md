# Thoth Notes Desktop app

---

## About
The goal of this app is to provide a simple way to take notes and organize them. 
It is built with Wails 2 and Svelte. The notes are saved in a local database,
and the app is designed to be used offline. \

## Future Features
- [X] Add a search bar
- [X] Add tags / topics
- [X] Separate created and updated dates
    - [X] Order by created date
    - [X] Order important notes feed by updated date
- [ ] Add image list
- [ ] Add related notes list
- [ ] Export notes to markdown file or pdf

## Saving and editing

Notes and tags are saved together in `notes.db` in your home directory. An edit
preserves the original creation date. If an older release erased that timestamp,
the reader shows **Unknown**. Tag names are trimmed and matched exactly, including
case. Existing duplicate rows are left in place to preserve older associations.

## Checks

Run `go test ./backend/...` for the SQLite regression tests. In `frontend/`, run
`npm ci`, `npm run check`, and `npm run build`. Once the frontend is built, run
`go test ./...` from the project root.

## Development
### Requirements
- [Wails 2](https://wails.app/gettingstarted/)
- [Node.js](https://nodejs.org/en/download/)
- [Go](https://golang.org/doc/install)

### Setup
1. Clone the repo
2. Run `make dev` to start the app in development mode
- Run `make build` for a debug executable in `build/bin`.

### Building installer for windows
1. Run `make prod` to build the app installer
- installer will be in the `build/bin` folder
- pre-built installer can also be found [here](https://thoth-notes.s3.us-west-2.amazonaws.com/ThothNotes-amd64-installer.exe)

**Note:** The installer is not signed and I have not tested it on a linux or mac machine.