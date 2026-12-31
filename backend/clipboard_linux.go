//go:build !android && !server

package backend

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"time"
)

// Use the Windows system executable only, never a script from the notebook
// or PATH. Neither Markdown nor clipboard text is interpolated into the command.
const windowsPowerShell = "/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe"

func (h *NotesHandler) WindowsClipboardAvailable() bool {
	return os.Getenv("WSL_DISTRO_NAME") != "" || os.Getenv("WSL_INTEROP") != ""
}

// Windows Forms provides pixels for Snipping Tool and a file list for Explorer.
// Return only the image bytes over stdout, without a temporary screenshot.
const readClipboard = `
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
if ([Windows.Forms.Clipboard]::ContainsFileDropList()) {
    $files = [Windows.Forms.Clipboard]::GetFileDropList()
    if ($files.Count -ne 1) { exit 3 }
    $path = $files[0]
    if ($path -notmatch '^[A-Za-z]:[\\/].+\.(png|jpe?g|gif|webp)$') { exit 2 }
    $file = [IO.File]::OpenRead($path)
    try {
        if ($file.Length -gt 12MB) { exit 4 }
        $file.CopyTo([Console]::OpenStandardOutput())
    } finally { $file.Dispose() }
} elseif ([Windows.Forms.Clipboard]::ContainsImage()) {
    $image = [Windows.Forms.Clipboard]::GetImage()
    if ($null -eq $image) { exit 2 }
    $buffer = [IO.MemoryStream]::new()
    try {
        if ([long]$image.Width * $image.Height -gt 24000000) { exit 4 }
        $image.Save($buffer, [Drawing.Imaging.ImageFormat]::Png)
        if ($buffer.Length -gt 12MB) { exit 4 }
        $buffer.WriteTo([Console]::OpenStandardOutput())
    } finally { $buffer.Dispose(); $image.Dispose() }
} else { exit 2 }
`

func (h *NotesHandler) StageClipboardImage() (string, error) {
	if !h.WindowsClipboardAvailable() {
		return "", errors.New("Windows clipboard unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, windowsPowerShell, "-NoProfile", "-NonInteractive", "-STA", "-Command", readClipboard)
	cmd.Dir = "/mnt/c/Windows"
	data, err := cmd.Output()
	if err != nil {
		var status *exec.ExitError
		if errors.As(err, &status) {
			switch status.ExitCode() {
			case 2:
				return "", errors.New("copy a screenshot or a PNG, JPEG, GIF or WebP file first")
			case 3:
				return "", errors.New("copy one image at a time, or use Add image for multiple files")
			case 4:
				return "", errors.New("choose an image up to 12 MiB and 24 megapixels")
			}
		}
		return "", errors.New("could not read the Windows clipboard. Check WSL interoperability or use Add image")
	}
	return h.stageBytes("Pasted image", data)
}
