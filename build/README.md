# Desktop builds

The root Taskfile installs frontend packages, generates bindings, compiles the
frontend and embeds it in the Go executable under `bin/`. Development uses
`build/config.yml` and Vite. Linux uses the `gtk3` tag for WebKitGTK 4.1.

The Android launcher and splash use the TN paths in `android/res/drawable/tn.xml`.
After changing the artwork, run `bash build/icons.sh` from the project root
with Inkscape and ImageMagick installed. Commit the regenerated `appicon.png`,
`linux/icon.png` and `windows/icon.ico` alongside the vector. Normal builds use
the checked-in icons.

Linux uses a 96×96 PNG because GTK 3 can omit the X11 window icon for the
1024×1024 artwork. To check the running app under WSLg, start it with
`GDK_BACKEND=x11 wails3 dev`, then run `xprop _NET_WM_ICON` in another
terminal and click the Thoth window. Look for `Icon (96 x 96)`.

Windows builds use the ICO file for the executable and NSIS installer. Run
`wails3 package` on Windows with NSIS on PATH to generate the WebView2
bootstrapper and build the installer. After changing product metadata, refresh
the Windows resources from the repository root and review the diff.

```sh
wails3 update build-assets -config build/config.yml -dir build -only windows -name thothnotes-desktop -binaryname thothnotes-desktop
```
