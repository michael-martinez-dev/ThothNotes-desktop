# Thoth frontend

Run `wails3 dev` from the repository root to start the desktop app and Vite.
`wails3 task frontend` installs dependencies, generates the Go service bindings
and bundles the app. The bindings directory is generated and ignored by Git.

From this directory, run `npm run check` after generating bindings and `npm test`
to check search and draft behavior. The tests use Node's native TypeScript support.
