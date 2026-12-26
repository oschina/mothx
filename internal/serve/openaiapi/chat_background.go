package openaiapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/oschina/mothx/internal/agentruntime"
	serviceruntime "github.com/oschina/mothx/internal/serve/runtime"
)

func (s *Server) submitChatCompletionBackground(w http.ResponseWriter, r *http.Request, req ChatCompletionRequest, workDir string, parts []RequestContentPart, inputSpec agentruntime.RunInput, ingresses []agentruntime.InputIngress, systemMsgs []string, history []RequestMessage) {
	s.mu.RLock()
	sessionID := s.defaultSessionIDs[workDir]
	s.mu.RUnlock()
	sess, err := s.getOrCreateSession(sessionID, workDir)
	if err != nil || sess == nil {
		if err == nil {
			writeError(w, http.StatusServiceUnavailable, "session pool is at capacity", "server_error")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error(), "server_error")
		return
	}
	sessionID = sess.ID
	runID := newRunID()
	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idempotencyKey != "" && len(ingresses) > 0 {
		eventID := idempotencyKeyFingerprint(idempotencyKey) + ":" + requestFingerprint(parts)
		for index := range ingresses {
			ingresses[index].EventID = eventID
		}
	}
	input, err := sess.Runtime.AcceptInput(r.Context(), runID, inputSpec.Text, ingresses)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "invalid_request_error")
		return
	}
	initialHistory := convertHistoryMessages(history)
	runID, err = s.SubmitExternalResponsesBackground(serviceruntime.BackgroundRequest{
		Context:        r.Context(),
		SessionID:      sessionID,
		WorkDir:        workDir,
		Platform:       "chat-completions",
		ModelID:        req.Model,
		Mode:           "",
		RunID:          runID,
		Input:          input,
		InitialHistory: initialHistory,
		SystemPrompt:   strings.Join(systemMsgs, "\n"),
		Temperature:    req.Temperature,
		TopP:           req.TopP,
		MaxTokens:      req.MaxTokens,
		IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		status := http.StatusInternalServerError
		errType := "server_error"
		if errors.Is(err, ErrIdempotencyKeyConflict) {
			sess.Runtime.DiscardInput(r.Context(), input)
			status = http.StatusConflict
			errType = "idempotency_conflict"
		} else if strings.Contains(err.Error(), "active run") {
			status = http.StatusConflict
		}
		writeError(w, status, err.Error(), errType)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"id": runID, "object": "chat.completion", "status": "queued",
		"sessionId": sessionID, "runId": runID,
	})
}
