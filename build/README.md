# Desktop builds

The root Taskfile installs frontend packages, generates bindings, compiles the
frontend and embeds it in the Go executable under `bin/`. Development uses
`build/config.yml` and Vite. Linux uses the `gtk3` tag for WebKitGTK 4.1.

The Android launcher and splash use the TN paths in `android/res/drawable/tn.xml`.
After changing the artwork, run `bash build/icons.sh` from the project root
with Inkscape and ImageMagick installed. Commit the regenerated `appicon.png`
and `windows/icon.ico` alongside the vector. Normal builds use the checked-in icons.

Windows builds use the ICO file for the executable and NSIS installer. Run
`wails3 package` on Windows with NSIS on PATH to generate the WebView2
bootstrapper and build the installer. After changing product metadata, refresh
the Windows resources from the repository root and review the diff.

```sh
wails3 update build-assets -config build/config.yml -dir build -only windows -name thothnotes-desktop -binaryname thothnotes-desktop
```
