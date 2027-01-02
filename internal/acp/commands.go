package acp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/esm"
	"github.com/oschina/mothx/internal/mcp"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/systeminit"
)

// ACP answers the same slash commands TUI and Serve expose for capabilities and
// ESM. Every command is a thin projection of a Runtime/ESM service: the command
// text is recognized here, ownership of the state stays in agentruntime and
// internal/esm, and the result is reported as a session message plus the
// canonical config/event projections.

// acpLocalCommand is the result of one locally handled command.
type acpLocalCommand struct {
	// handled reports that this text was a command ACP owns. An unhandled
	// command falls through to skill activation and the normal prompt path.
	handled bool
	// message is the human-readable result rendered as a session message.
	message string
	// failure marks a command that was recognized but could not be applied.
	failure bool
}

// commandUsage is shared by every command so the wire text stays stable.
const (
	browserCommandUsage  = "/browser [on|off|status]"
	subagentCommandUsage = "/subagent [on|off|status]"
	esmCommandUsage      = "/esm [objective|status|edit <objective>|pause|resume|clear|guide <text>]"
)

// acpBuiltinCommand is one command ACP answers itself. The catalog is the
// single source for both the available_commands_update projection and the
// prompt-path dispatcher, so a client never sees a command ACP will not run.
type acpBuiltinCommand struct {
	name        string
	description string
}

var acpBuiltinCommands = []acpBuiltinCommand{
	{name: systeminit.Command, description: "Initialize project guidance"},
	{name: "/browser", description: "Toggle the browser tool for this session"},
	{name: "/subagent", description: "Toggle sub-agent delegation for this session"},
	{name: "/esm", description: "Enable Supervisor Mode objective and lifecycle controls"},
}

// handleLocalCommand recognizes the slash commands ACP owns for one session.
// Unknown text, or a command with attachments, returns handled=false so the
// shared prompt path decides what it means.
func (s *server) handleLocalCommand(rt *sessionRuntime, text string) acpLocalCommand {
	if s == nil || rt == nil || rt.runtime == nil {
		return acpLocalCommand{}
	}
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "/") {
		return acpLocalCommand{}
	}
	// Multi-line content is prompt text even when it starts with "/", matching
	// the TUI command-input rule.
	if strings.ContainsAny(trimmed, "\r\n") {
		return acpLocalCommand{}
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return acpLocalCommand{}
	}
	switch fields[0] {
	case "/browser":
		return s.handleBrowserCommand(rt, fields[1:])
	case "/subagent":
		return s.handleSubagentCommand(rt, fields[1:])
	case "/esm":
		return s.handleESMCommand(rt, trimmed)
	}
	return acpLocalCommand{}
}

// capabilityCommandState projects a boolean capability as ON/OFF for display.
func capabilityCommandState(enabled bool) string {
	if enabled {
		return "ON"
	}
	return "OFF"
}

// handleBrowserCommand toggles the Runtime-owned browser capability. The tool
// and its skill are reconciled by the shared Runtime path, never by ACP.
func (s *server) handleBrowserCommand(rt *sessionRuntime, args []string) acpLocalCommand {
	if len(args) > 1 {
		return acpLocalCommand{handled: true, failure: true, message: "Usage: " + browserCommandUsage}
	}
	action := "status"
	if len(args) == 1 {
		action = strings.ToLower(args[0])
	}
	switch action {
	case "status":
		_, browserEnabled, _ := rt.runtime.CapabilitySnapshot()
		return acpLocalCommand{handled: true, message: "Browser: " + capabilityCommandState(browserEnabled) + "\nUsage: " + browserCommandUsage}
	case "on", "off":
		enabled := action == "on"
		if err := s.setSessionCapability(rt, agentruntime.ConfigOptionBrowser, enabled); err != nil {
			return acpLocalCommand{handled: true, failure: true, message: "Failed to change browser capability: " + err.Error()}
		}
		_, browserEnabled, _ := rt.runtime.CapabilitySnapshot()
		return acpLocalCommand{handled: true, message: "Browser: " + capabilityCommandState(browserEnabled)}
	default:
		return acpLocalCommand{handled: true, failure: true, message: "Usage: " + browserCommandUsage}
	}
}

// handleSubagentCommand toggles the Runtime-owned sub-agent capability. A bound
// team expert still forces the tool set on, so the reported state uses the
// shared predicate rather than the stored value.
func (s *server) handleSubagentCommand(rt *sessionRuntime, args []string) acpLocalCommand {
	if len(args) > 1 {
		return acpLocalCommand{handled: true, failure: true, message: "Usage: " + subagentCommandUsage}
	}
	action := "status"
	if len(args) == 1 {
		action = strings.ToLower(args[0])
	}
	state := func() string {
		return "Subagent mode: " + capabilityCommandState(agentruntime.SubAgentToolsEnabled(rt.runtime, s.sessionSubAgentEnabled(rt.runtime)))
	}
	switch action {
	case "status":
		return acpLocalCommand{handled: true, message: state() + "\nUsage: " + subagentCommandUsage}
	case "on", "off":
		enabled := action == "on"
		if err := s.setSessionCapability(rt, agentruntime.ConfigOptionSubAgent, enabled); err != nil {
			return acpLocalCommand{handled: true, failure: true, message: "Failed to change subagent mode: " + err.Error()}
		}
		return acpLocalCommand{handled: true, message: state()}
	default:
		return acpLocalCommand{handled: true, failure: true, message: "Usage: " + subagentCommandUsage}
	}
}

// setSessionCapability applies one boolean capability through the same session
// mutation lease and tool reconciliation used by session/set_config_option.
func (s *server) setSessionCapability(rt *sessionRuntime, configID string, enabled bool) error {
	if s == nil || rt == nil || rt.runtime == nil {
		return fmt.Errorf("session runtime is unavailable")
	}
	if err := s.withSessionMutationLease(rt.id, func() error {
		if err := rt.runtime.SetCapabilityOption(configID, enabled); err != nil {
			return err
		}
		if configID == agentruntime.ConfigOptionSubAgent {
			return s.refreshSessionManagerTools(rt)
		}
		if configID == agentruntime.ConfigOptionBrowser {
			// The browser capability owns its skill context, so a toggle must
			// reload resources through the shared Runtime path.
			return s.refreshSessionBrowserResources(rt)
		}
		return nil
	}); err != nil {
		return err
	}
	s.notify(rt.id, sessionUpdate{SessionUpdate: "config_option_update", ConfigOptions: s.sessionConfigOptions(rt.id)})
	return nil
}

// refreshSessionBrowserResources reloads the session's context resources so the
// browser skill follows the Runtime-owned capability.
func (s *server) refreshSessionBrowserResources(rt *sessionRuntime) error {
	if rt == nil || rt.runtime == nil {
		return fmt.Errorf("session runtime is unavailable")
	}
	settings := s.currentSettings()
	if settings == nil {
		return nil
	}
	_, browserEnabled, _ := rt.runtime.CapabilitySnapshot()
	return rt.runtime.RefreshResources(settings, agentruntime.RefreshOptions{
		Workflows: s.workflows, Browser: browserEnabled,
	})
}

// handleESMCommand applies the shared ESM lifecycle to this session. Objective
// text and guidance keep their raw spacing; the command line itself is only
// trimmed.
func (s *server) handleESMCommand(rt *sessionRuntime, input string) acpLocalCommand {
	store := s.esmStore()
	if store == nil {
		return acpLocalCommand{handled: true, failure: true, message: "ESM storage is unavailable."}
	}
	sessionID := rt.id
	raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(input), "/esm"))
	ctx := context.Background()
	if raw == "" || raw == "status" {
		obj, err := store.Get(ctx, sessionID)
		if errors.Is(err, esm.ErrNotFound) {
			return acpLocalCommand{handled: true, message: "Enable Supervisor Mode\nStatus: none\n\nCreate one with /esm <objective>."}
		}
		if err != nil {
			return acpLocalCommand{handled: true, failure: true, message: esmCommandErrorText(err)}
		}
		return acpLocalCommand{handled: true, message: formatESMCommandStatus(obj)}
	}

	sub, rest := splitESMCommand(raw)
	var (
		err   error
		note  string
		start bool
	)
	switch sub {
	case "edit":
		if rest == "" {
			return acpLocalCommand{handled: true, failure: true, message: "Usage: /esm edit <objective>"}
		}
		_, err = store.Edit(ctx, sessionID, rest)
		start = true
	case "pause":
		if rest != "" {
			return acpLocalCommand{handled: true, failure: true, message: "Usage: /esm pause"}
		}
		err = s.pauseESM(sessionID)
	case "resume":
		if rest != "" {
			return acpLocalCommand{handled: true, failure: true, message: "Usage: /esm resume"}
		}
		if err = s.requireESMControlIdle(sessionID, false); err == nil {
			_, err = store.Resume(ctx, sessionID)
		}
		start = true
	case "clear":
		if rest != "" {
			return acpLocalCommand{handled: true, failure: true, message: "Usage: /esm clear"}
		}
		if err = s.clearESM(sessionID); err == nil {
			s.publishESM(sessionID)
			return acpLocalCommand{handled: true, message: "Enable Supervisor Mode cleared."}
		}
	case "guide":
		if rest == "" {
			return acpLocalCommand{handled: true, failure: true, message: "Usage: /esm guide <text>"}
		}
		_, err = store.AddGuidance(ctx, sessionID, rest)
		note = "Guidance queued for the next ESM role run."
		start = true
	default:
		_, err = store.Create(ctx, sessionID, raw)
		start = true
	}
	if err != nil {
		return acpLocalCommand{handled: true, failure: true, message: esmCommandErrorText(err)}
	}
	if start {
		s.startESM(sessionID)
	}
	s.publishESM(sessionID)
	obj, getErr := store.Get(ctx, sessionID)
	if getErr != nil {
		return acpLocalCommand{handled: true, failure: true, message: esmCommandErrorText(getErr)}
	}
	message := formatESMCommandStatus(obj)
	if note != "" {
		message = note + "\n" + message
	}
	return acpLocalCommand{handled: true, message: message}
}

// pauseESM stops this process's continuation before pausing the objective, and
// re-checks canonical execution state before persisting the transition.
func (s *server) pauseESM(sessionID string) error {
	if err := s.requireESMControlIdle(sessionID, true); err != nil {
		return err
	}
	if err := s.stopESMForControl(sessionID); err != nil {
		return err
	}
	if err := s.requireESMControlIdle(sessionID, false); err != nil {
		return err
	}
	store := s.esmStore()
	if store == nil {
		return fmt.Errorf("ESM storage is unavailable")
	}
	_, err := store.Pause(context.Background(), sessionID)
	return err
}

// clearESM stops this process's continuation before deleting the objective. It
// never clears an objective underneath an unrelated foreground or remote run.
func (s *server) clearESM(sessionID string) error {
	if err := s.requireESMControlIdle(sessionID, true); err != nil {
		return err
	}
	if err := s.stopESMForControl(sessionID); err != nil {
		return err
	}
	if err := s.requireESMControlIdle(sessionID, false); err != nil {
		return err
	}
	store := s.esmStore()
	if store == nil {
		return fmt.Errorf("ESM storage is unavailable")
	}
	return store.Clear(context.Background(), sessionID)
}

func splitESMCommand(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	idx := strings.IndexAny(raw, " \t")
	if idx < 0 {
		return raw, ""
	}
	return raw[:idx], strings.TrimSpace(raw[idx+1:])
}

func formatESMCommandStatus(obj *esm.Objective) string {
	return esm.FormatObjective(obj) + "\n\nCommands: " + esmCommandUsage
}

func esmCommandErrorText(err error) string {
	switch {
	case errors.Is(err, esm.ErrNotFound):
		return "No ESM objective. Create one with /esm <objective>."
	case errors.Is(err, esm.ErrObjectiveExists):
		return "An unfinished ESM objective already exists. Use /esm edit <objective> or /esm clear."
	case errors.Is(err, esm.ErrInvalidObjective):
		return "ESM objective cannot be empty."
	case errors.Is(err, esm.ErrInvalidTransition):
		return "ESM status cannot be changed that way."
	case errors.Is(err, esmControlRequiresIdle):
		return "Only /esm <objective>, /esm edit, and /esm guide may update an active run. Pause, resume, and clear require the current run to finish or be cancelled."
	default:
		return err.Error()
	}
}

// respondLocalCommand answers a locally handled command with the same
// foreground lifecycle a model prompt uses: the command text is echoed as the
// user message, the result is projected as a session message, and the prompt
// request completes without creating a durable Run.
func (s *server) respondLocalCommand(rt *sessionRuntime, userText string, command acpLocalCommand, respond func(any, *mcp.RPCError)) {
	if s == nil || rt == nil {
		return
	}
	messageID := "acp_command_" + session.GenerateID()
	_ = s.notify(rt.id, sessionUpdate{SessionUpdate: "user_message_chunk", MessageID: messageID, Content: &contentBlock{Type: "text", Text: userText}})
	if command.message != "" {
		_ = s.notify(rt.id, sessionUpdate{
			SessionUpdate: "agent_message_chunk",
			MessageID:     messageID + "_result",
			Content:       &contentBlock{Type: "text", Text: command.message},
		})
	}
	if s.isV2() {
		respond(v2PromptAcceptedResult(messageID), nil)
		_ = s.notifyV2StateUpdate(rt.id, "running", "", nil)
		_ = s.notifyV2StateUpdate(rt.id, "idle", "end_turn", nil)
		return
	}
	respond(promptResult{StopReason: "end_turn"}, nil)
}
