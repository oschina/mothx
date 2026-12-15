package kit

import (
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
)

// OpenExternalURL opens an http(s) URL in the user's default browser. Native
// has no embedded webview, so this is the only presentation-level way to
// follow a management-provided site link.
func OpenExternalURL(raw string) error {
	raw = strings.TrimSpace(raw)
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("unsupported URL %q", raw)
	}
	var candidates [][]string
	switch runtime.GOOS {
	case "darwin":
		candidates = [][]string{{"open", raw}}
	case "windows":
		candidates = [][]string{{"rundll32", "url.dll,FileProtocolHandler", raw}}
	default:
		candidates = [][]string{{"xdg-open", raw}, {"gio", "open", raw}, {"sensible-browser", raw}}
	}
	for _, candidate := range candidates {
		if _, err := exec.LookPath(candidate[0]); err != nil {
			continue
		}
		return exec.Command(candidate[0], candidate[1:]...).Start()
	}
	return fmt.Errorf("no browser opener found")
}
