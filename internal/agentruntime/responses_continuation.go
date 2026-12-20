package agentruntime

import (
	"encoding/json"

	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/session"
)

type responseToolOutput struct {
	CallID string `json:"callId"`
	Name   string `json:"name"`
	Kind   string `json:"kind,omitempty"`
}

type responseAcknowledgement struct {
	LocalRunID         string               `json:"responseRunId"`
	ResponseID         string               `json:"responseId"`
	Provider           string               `json:"provider"`
	EndpointID         string               `json:"endpointId"`
	State              string               `json:"state"`
	PreviousLocalRunID string               `json:"previousResponseRunId"`
	PreviousResponseID string               `json:"previousResponseId"`
	ToolProvider       string               `json:"toolProvider"`
	Outputs            []responseToolOutput `json:"toolOutputs"`
}

func ResponsesContinuationData(previous, next *session.ResponseRun, endpointID, toolProvider string, outputs []provider.Message) map[string]any {
	identities := make([]responseToolOutput, 0, len(outputs))
	for _, output := range outputs {
		identities = append(identities, responseToolOutput{CallID: output.ToolCallID, Name: output.ToolName, Kind: output.ToolKind})
	}
	return map[string]any{
		"responseRunId": next.LocalRunID, "responseId": next.ResponseID, "state": next.State,
		"provider": next.Provider, "endpointId": endpointID,
		"previousResponseRunId": previous.LocalRunID, "previousResponseId": previous.ResponseID,
		"toolProvider": toolProvider, "toolOutputs": identities,
	}
}

func verifiedResponsesEndpoint(run session.SessionRun, facts session.SessionExecutionFacts) string {
	if len(facts.ResponseEvents) != len(facts.PriorResponses)+1 {
		return ""
	}
	type callKey struct{ turnID, callID string }
	completed := make(map[callKey]session.ResponseToolFact, len(facts.ResponseTools))
	for _, tool := range facts.ResponseTools {
		key := callKey{tool.LocalTurnID, tool.ProviderCallID}
		if _, exists := completed[key]; exists || tool.ExecutionState != "completed" || !tool.HasResult || tool.ProviderCallID == "" || tool.ToolName == "" {
			return ""
		}
		completed[key] = tool
	}
	seen := make(map[string]bool, len(facts.ResponseEvents))
	var endpointID string
	for index, event := range facts.ResponseEvents {
		remote := facts.RemoteRun
		if index < len(facts.PriorResponses) {
			remote = &facts.PriorResponses[index]
			if remote.State != "completed" || remote.CancelRequested || remote.SessionID != run.SessionID || remote.API != facts.RemoteRun.API || remote.Provider != facts.RemoteRun.Provider {
				return ""
			}
		}
		var ack responseAcknowledgement
		if event.Status != "running" || event.RunID != run.ID || event.SessionID != run.SessionID || event.Source != run.Source || event.Model != run.Model || event.Mode != run.Mode ||
			json.Unmarshal(event.Data, &ack) != nil || ack.LocalRunID == "" || ack.LocalRunID != remote.LocalRunID || ack.ResponseID == "" || ack.ResponseID != remote.ResponseID ||
			seen[ack.ResponseID] || ack.Provider != remote.Provider || ack.EndpointID == "" {
			return ""
		}
		seen[ack.ResponseID] = true
		if index == 0 {
			if event.EventType != "remote_started" || remote.LocalTurnID != run.ID || ack.PreviousLocalRunID != "" || ack.PreviousResponseID != "" || len(ack.Outputs) != 0 {
				return ""
			}
			endpointID = ack.EndpointID
			continue
		}
		previous := facts.PriorResponses[index-1]
		if event.EventType != "remote_continuation" || ack.EndpointID != endpointID || ack.PreviousLocalRunID != previous.LocalRunID ||
			ack.PreviousResponseID != previous.ResponseID || remote.LocalTurnID != run.ID+":"+previous.LocalRunID || ack.ToolProvider == "" || len(ack.Outputs) == 0 ||
			(ack.State != "queued" && ack.State != "in_progress" && ack.State != remote.State) {
			return ""
		}
		for _, output := range ack.Outputs {
			key := callKey{previous.LocalTurnID, output.CallID}
			tool, found := completed[key]
			if !found || tool.Provider != ack.ToolProvider || (tool.ResponseID != "" && tool.ResponseID != previous.ResponseID) || tool.ToolName != output.Name || tool.ToolKind != output.Kind {
				return ""
			}
			delete(completed, key)
		}
	}
	if len(completed) != 0 {
		return ""
	}
	return endpointID
}
