package agentruntime

import (
	"fmt"
	"strings"
)

const EndlessUsage = "/endless [on|off|status]"
const ConfigOptionEndless = "endless"

func (r *SessionRuntime) EndlessEnabled() bool {
	if r == nil {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.endless
}

func (r *SessionRuntime) ApplyEndlessCommand(args []string) (enabled, changed bool, err error) {
	if r == nil {
		return false, false, fmt.Errorf("no active session")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return false, false, fmt.Errorf("agent runtime is closed")
	}
	previous := r.endless
	switch {
	case len(args) == 0:
		r.endless = !previous
	case len(args) == 1 && strings.EqualFold(args[0], "on"):
		r.endless = true
	case len(args) == 1 && strings.EqualFold(args[0], "off"):
		r.endless = false
	case len(args) == 1 && strings.EqualFold(args[0], "status"):
	default:
		return previous, false, fmt.Errorf("usage: %s", EndlessUsage)
	}
	return r.endless, previous != r.endless, nil
}
