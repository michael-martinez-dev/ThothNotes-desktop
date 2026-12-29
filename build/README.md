# Desktop builds

The root Taskfile installs frontend packages, generates bindings, compiles the
frontend and embeds it in the Go executable under `bin/`. Development uses
`build/config.yml` and Vite. Linux uses the `gtk3` tag for WebKitGTK 4.1.

Windows builds use the existing icon and Windows resources. Run
`wails3 package` on Windows with NSIS on PATH to generate the WebView2
bootstrapper and build the installer. After changing product metadata, refresh
the Windows resources from the repository root and review the diff.

```sh
wails3 update build-assets -config build/config.yml -dir build -only windows -name thothnotes-desktop -binaryname thothnotes-desktop
```
