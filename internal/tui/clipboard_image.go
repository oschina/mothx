package tui

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/startvibecoding/mothx-tui"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/platform"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tui/i18n"
)

const pastedImageMaxBytes = 20 << 20

// ClipboardImageSource exposes authenticated clipboard bytes as a one-shot
// Runtime input stream. The TUI never chooses a project cache path.
type ClipboardImageSource interface {
	OpenImage(ctx context.Context) (stream agentruntime.InputStream, ok bool, err error)
}

// ClipboardImageSaver is a compatibility bridge for old tests/integrations.
// Production uses ClipboardImageSource and Runtime.PrepareInput instead.
type ClipboardImageSaver interface {
	SaveImage(ctx context.Context, projectDir string) (path string, ok bool, err error)
}

type FileOpener interface {
	Open(path string) error
}

type systemFileOpener struct{}

func newSystemClipboardImageSource() ClipboardImageSource {
	return systemClipboardImageSource{}
}

func (systemFileOpener) Open(path string) error {
	return platform.OpenFile(path)
}

// clipboardImageReadyMsg carries the result of an asynchronous clipboard image
// read. The session identity is captured when the command starts so a late
// result can never attach to a different session.
type clipboardImageReadyMsg struct {
	sessionID string
	prepared  agentruntime.PreparedInput
	ok        bool
	err       error
}

func (a *App) handlePasteImageCommand() mothxui.Cmd {
	// Keep the old injected saver usable for existing package tests. It is not
	// installed by NewApp and therefore cannot become the production path.
	if a.clipboardImageSaver != nil {
		path, ok, err := a.clipboardImageSaver.SaveImage(context.Background(), a.currentCwd())
		if err != nil {
			a.addCommandError(a.translator.Text(i18n.MsgClipboardPasteFailed, err))
			return nil
		}
		if !ok {
			a.addCommandStatus(a.translator.Text(i18n.MsgClipboardNoPNG))
			return nil
		}
		a.insertPastedImage(path)
		return nil
	}
	if err := a.ensureSession(); err != nil {
		a.addCommandError(a.translator.Text(i18n.MsgClipboardPasteFailed, err))
		return nil
	}
	if err := a.ensureRuntime(); err != nil {
		a.addCommandError(a.translator.Text(i18n.MsgClipboardPasteFailed, err))
		return nil
	}
	if a.clipboardImageSource == nil {
		a.clipboardImageSource = newSystemClipboardImageSource()
	}
	source := a.clipboardImageSource
	rt := a.runtime
	sessionID := a.currentSessionID()
	return func() mothxui.Msg {
		// Clipboard helpers (pngpaste, wl-paste, xclip, PowerShell) can hang;
		// never run them on the UI update loop without a deadline.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		stream, ok, err := source.OpenImage(ctx)
		if err != nil {
			return clipboardImageReadyMsg{sessionID: sessionID, err: err}
		}
		if !ok {
			return clipboardImageReadyMsg{sessionID: sessionID}
		}
		prepared, err := rt.PrepareInput(ctx, agentruntime.InputIngress{
			Origin: "tui", EventID: "tui-paste-" + session.GenerateID(), Kind: agentruntime.AttachmentImage,
			FilenameHint: "clipboard.png", MediaTypeHint: "image/png",
			Open: func(context.Context) (agentruntime.InputStream, error) { return stream, nil },
		})
		if err != nil {
			// PrepareInput did not consume the stream; release it here.
			if stream.Reader != nil {
				_ = stream.Reader.Close()
			}
			return clipboardImageReadyMsg{sessionID: sessionID, err: err}
		}
		return clipboardImageReadyMsg{sessionID: sessionID, prepared: prepared, ok: true}
	}
}

func (a *App) applyClipboardImageReady(msg clipboardImageReadyMsg) {
	if msg.sessionID != a.currentSessionID() {
		// The session changed while the clipboard command was in flight; drop
		// the prepared resource instead of attaching it to the new session.
		if msg.prepared.ResourceID != "" && a.runtime != nil {
			a.runtime.DiscardInput(context.Background(), agentruntime.InputSubmission{Resources: []agentruntime.PreparedInput{msg.prepared}})
		}
		return
	}
	if msg.err != nil {
		a.addCommandError(a.translator.Text(i18n.MsgClipboardPasteFailed, msg.err))
		return
	}
	if !msg.ok {
		a.addCommandStatus(a.translator.Text(i18n.MsgClipboardNoPNG))
		return
	}
	a.pendingInputResources = append(a.pendingInputResources, msg.prepared)
	path := filepath.Join(a.currentCwd(), filepath.FromSlash(msg.prepared.RelativePath))
	a.insertPastedImage(path)
}

func (a *App) insertPastedImage(path string) {
	displayPath := pastedImageDisplayPath(a.currentCwd(), path)
	a.input = a.input.InsertString(a.translator.Text(i18n.MsgClipboardImagePath, displayPath))
	a.lastPastedImagePath = path
	a.updateCommandSuggestions()
	a.scheduleRender()
	a.addCommandStatus(a.translator.Text(i18n.MsgClipboardImagePasted, displayPath), a.translator.Text(i18n.MsgClipboardPreviewHint))
}

func (a *App) previewLastPastedImage() mothxui.Cmd {
	if a.lastPastedImagePath == "" {
		a.addCommandStatus(a.translator.Text(i18n.MsgClipboardNoImage))
		return nil
	}
	if a.fileOpener == nil {
		a.fileOpener = systemFileOpener{}
	}
	if err := a.fileOpener.Open(a.lastPastedImagePath); err != nil {
		a.addCommandError(a.translator.Text(i18n.MsgClipboardOpenFailed, err, a.lastPastedImagePath))
		return nil
	}
	a.addCommandStatus(a.translator.Text(i18n.MsgClipboardOpened, a.lastPastedImagePath))
	return nil
}

func pastedImageDisplayPath(projectDir string, path string) string {
	if rel, err := filepath.Rel(projectDir, path); err == nil && rel != "." && !filepath.IsAbs(rel) {
		return filepath.ToSlash(rel)
	}
	return path
}

type systemClipboardImageSource struct{}

func (systemClipboardImageSource) OpenImage(ctx context.Context) (agentruntime.InputStream, bool, error) {
	var output []byte
	var ok bool
	var err error
	switch runtime.GOOS {
	case "darwin":
		if _, err := exec.LookPath("pngpaste"); err != nil {
			return agentruntime.InputStream{}, false, fmt.Errorf("pngpaste not found; install pngpaste or enter an image path manually")
		}
		output, err = exec.CommandContext(ctx, "pngpaste", "-").Output()
		ok = err == nil
	case "windows":
		output, ok, err = readWindowsClipboardPNG(ctx)
	default:
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			if _, err := exec.LookPath("wl-paste"); err == nil {
				output, ok, err = clipboardCommandOutput(ctx, "wl-paste", "--type", "image/png")
				if ok || err != nil {
					break
				}
			}
		}
		if !ok && err == nil {
			if _, lookErr := exec.LookPath("xclip"); lookErr == nil {
				output, ok, err = clipboardCommandOutput(ctx, "xclip", "-selection", "clipboard", "-t", "image/png", "-o")
			}
		}
		if !ok && err == nil {
			if os.Getenv("WAYLAND_DISPLAY") != "" {
				return agentruntime.InputStream{}, false, fmt.Errorf("wl-paste or xclip not found; install wl-clipboard or xclip, or enter an image path manually")
			}
			return agentruntime.InputStream{}, false, fmt.Errorf("xclip not found; install xclip or enter an image path manually")
		}
	}
	if err != nil {
		if ok {
			return agentruntime.InputStream{}, false, err
		}
		return agentruntime.InputStream{}, false, nil
	}
	if len(output) == 0 {
		return agentruntime.InputStream{}, false, nil
	}
	if len(output) > pastedImageMaxBytes {
		return agentruntime.InputStream{}, false, fmt.Errorf("pasted image too large: %d bytes (max %d)", len(output), pastedImageMaxBytes)
	}
	return agentruntime.InputStream{Reader: io.NopCloser(bytes.NewReader(output)), Filename: "clipboard.png", MediaType: "image/png", ContentSize: int64(len(output))}, true, nil
}

func clipboardCommandOutput(ctx context.Context, name string, args ...string) ([]byte, bool, error) {
	output, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return nil, false, nil
	}
	return output, true, nil
}

func readWindowsClipboardPNG(ctx context.Context) ([]byte, bool, error) {
	powershell, err := exec.LookPath("powershell.exe")
	if err != nil {
		powershell, err = exec.LookPath("powershell")
	}
	if err != nil {
		return nil, false, fmt.Errorf("PowerShell not found; enter an image path manually")
	}
	script := `
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
$image = [System.Windows.Forms.Clipboard]::GetImage()
if ($null -eq $image) { exit 2 }
$stream = New-Object System.IO.MemoryStream
$image.Save($stream, [System.Drawing.Imaging.ImageFormat]::Png)
[Convert]::ToBase64String($stream.ToArray())
`
	output, err := exec.CommandContext(ctx, powershell, "-NoProfile", "-NonInteractive", "-Command", script).Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 2 {
			return nil, false, nil
		}
		return nil, false, err
	}
	data := bytes.TrimSpace(output)
	decoded, err := base64.StdEncoding.DecodeString(string(data))
	if err != nil {
		return nil, false, err
	}
	if len(decoded) > pastedImageMaxBytes {
		return nil, false, fmt.Errorf("pasted image too large: %d bytes (max %d)", len(decoded), pastedImageMaxBytes)
	}
	return decoded, len(decoded) > 0, nil
}
