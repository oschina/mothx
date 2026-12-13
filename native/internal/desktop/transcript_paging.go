package desktop

import (
	"encoding/json"
	"sync/atomic"
)

// This file owns transcript paging for the Native chat shell. The Runtime
// returns a bounded page of canonical session updates and an older cursor;
// this client only replays them through the same reducer as live updates.

const transcriptPageSize = 15

// transcriptOlderLoadThreshold is the topmost row index that counts as the top
// of the loaded transcript. The user reaches the top row and the next page
// loads by itself.
const transcriptOlderLoadThreshold = 0

func (a *nativeApp) transcriptPagingEnabled() bool {
	return a.featureEnabled("sessionHistoryPaging")
}

// applyTranscriptPage folds one canonical history page into the transcript.
// The first page is merged into whatever the task already shows; older pages
// are reduced in an isolated shell and prepended, preserving the current
// transcript's newer state and message identity.
func (a *nativeApp) applyTranscriptPage(sessionID string, page *transcriptPageResult, prepend bool) {
	if page == nil || page.SessionID != "" && page.SessionID != a.currentSession && page.SessionID != a.loadingSession {
		return
	}
	if sessionID == "" {
		sessionID = a.currentSession
	}
	if sessionID != a.currentSession {
		return
	}
	if !prepend {
		existing := len(a.messages) > 0
		added := a.mergeInitialTranscriptPage(sessionID, page)
		if !existing || added > 0 {
			// A fresh transcript, or one the newest page extended, takes the
			// page's older boundary.
			a.transcriptNextCursor = page.NextCursor
		}
		// A fully overlapping reload says nothing about older history: keeping
		// the cursor avoids re-fetching already-loaded pages one gesture at a
		// time (the page boundary would otherwise rewind to the newest page's
		// start on every task switch).
		a.transcriptOlderArmed = true
		return
	}
	temp := &nativeApp{
		currentSession:   sessionID,
		messageIndex:     make(map[string]*chatMessage),
		sessionStates:    make(map[string]sessionSnapshot),
		replayingHistory: true,
	}
	for _, update := range page.Updates {
		temp.applyUpdate(sessionUpdateNotification{SessionID: sessionID, Update: update})
	}
	existing := make(map[string]bool, len(a.messages))
	for _, message := range a.messages {
		existing[message.ID] = true
	}
	older := make([]*chatMessage, 0, len(temp.messages))
	for _, message := range temp.messages {
		if existing[message.ID] {
			continue
		}
		// Older pages are entirely history: a reasoning block that ends the
		// page has already finished streaming, even without a following event.
		if message.Kind == messageThought {
			message.Done = true
		}
		older = append(older, message)
	}
	if len(older) > 0 {
		a.messages = append(older, a.messages...)
		a.messageIndex = make(map[string]*chatMessage, len(a.messages))
		for _, message := range a.messages {
			a.messageIndex[message.ID] = message
		}
	}
	a.transcriptNextCursor = page.NextCursor
}

// transcriptMessageUpdate reports whether an update builds a transcript
// message. Anything else a page may carry (plans, artifacts, later additions)
// keeps applying to the visible transcript directly.
func transcriptMessageUpdate(kind string) bool {
	switch kind {
	case "user_message_chunk", "agent_message_chunk", "agent_thought_chunk", "tool_call", "tool_call_update":
		return true
	}
	return false
}

// mergeInitialTranscriptPage folds the canonical first page into a transcript
// that may already show the same turns. A task keeps its cached transcript
// while it is in the background, so the page meets messages that an earlier
// load replayed (same ids, refreshed in place) and messages that streamed live
// (stream ids the page never reuses, adopted under their canonical id). Only
// messages the transcript has never seen are appended, so switching back to a
// task never shows a turn twice.
func (a *nativeApp) mergeInitialTranscriptPage(sessionID string, page *transcriptPageResult) int {
	if sessionID != a.currentSession {
		return 0
	}
	temp := &nativeApp{
		currentSession:   sessionID,
		messageIndex:     make(map[string]*chatMessage),
		sessionStates:    make(map[string]sessionSnapshot),
		replayingHistory: true,
	}
	a.replayingHistory = true
	defer func() { a.replayingHistory = false }()
	for _, update := range page.Updates {
		notification := sessionUpdateNotification{SessionID: sessionID, Update: update}
		if transcriptMessageUpdate(update.SessionUpdate) {
			temp.applyUpdate(notification)
			continue
		}
		a.applyUpdate(notification)
	}

	cursor := 0
	var added []*chatMessage
	for _, message := range temp.messages {
		if prior := a.messageByID(message.ID); prior != nil {
			prior.absorbReplay(message)
			if index := a.messagePosition(prior); index >= cursor {
				cursor = index + 1
			}
			continue
		}
		if index := a.findLiveCounterpart(message, cursor); index >= 0 {
			cursor = index + 1
			continue
		}
		added = append(added, message)
	}
	for _, message := range added {
		a.appendMessage(message)
	}
	return len(added)
}

// messagePosition is the position of one transcript message.
func (a *nativeApp) messagePosition(message *chatMessage) int {
	for index, candidate := range a.messages {
		if candidate == message {
			return index
		}
	}
	return -1
}

// findLiveCounterpart locates the live message a replayed message stands for.
// The Runtime identifies a block one way while it streams and another when it
// is replayed, so identity comes from position and complete text: only a
// finished message that was not itself replayed, after everything matched so
// far, with the same kind and the same text qualifies. The live message then
// takes the canonical id, so later loads and older pages meet it by id.
func (a *nativeApp) findLiveCounterpart(message *chatMessage, from int) int {
	switch message.Kind {
	case messageUser, messageAssistant, messageThought:
	default:
		return -1
	}
	if message.Text == "" {
		return -1
	}
	for index := from; index < len(a.messages); index++ {
		candidate := a.messages[index]
		if candidate.FromHistory || candidate.Kind != message.Kind || !candidate.Done {
			continue
		}
		// The optimistic bubble is still waiting for the server echo.
		if candidate.ID == a.localUserMessageID {
			continue
		}
		if candidate.Text != message.Text {
			continue
		}
		delete(a.messageIndex, candidate.ID)
		candidate.ID = message.ID
		candidate.FromHistory = true
		a.messageIndex[candidate.ID] = candidate
		return index
	}
	return -1
}

// transcriptOlderPageDue reports whether scrolling has reached the top of the
// loaded transcript and another older page should load now. armed is cleared
// when a page starts loading and set again once the list moves away from the
// top, so a loaded page cannot chain into the next one: the user scrolls up
// again for it. A transcript shorter than its view stays at its end and keeps
// filling, so the pages cover the view instead of leaving it half empty.
func transcriptOlderPageDue(first, last int, atEnd, armed bool, cursor string, loading, failed bool) bool {
	if cursor == "" || loading || last < first {
		return false
	}
	if first > transcriptOlderLoadThreshold {
		return false
	}
	if armed {
		return true
	}
	// Filling a transcript shorter than its view is automatic, so a failed
	// page must not be requested again on every frame. The user clears the
	// failure by scrolling away and back or by clicking the retry label.
	return atEnd && !failed
}

// autoloadOlderTranscript loads the next older page once the transcript has
// been scrolled to the top of what is loaded, replacing the old "load older
// messages" button. The list keeps its place by message key when a page is
// prepended, so the rows the user is reading stay put and the page they
// scrolled up for appears above them.
func (a *nativeApp) autoloadOlderTranscript() {
	if !a.transcriptPagingEnabled() || a.transcriptLoading || a.transcriptNextCursor == "" {
		return
	}
	first, last := a.list.Visible()
	atEnd := a.list.AtEnd()
	if last >= first && first > transcriptOlderLoadThreshold {
		// The list moved away from the top: the next arrival arms the load
		// and clears a previous failure so scrolling back retries once.
		a.transcriptOlderArmed = true
		a.transcriptOlderFailed = false
		return
	}
	if !transcriptOlderPageDue(first, last, atEnd, a.transcriptOlderArmed, a.transcriptNextCursor, a.transcriptLoading, a.transcriptOlderFailed) {
		return
	}
	a.transcriptOlderArmed = false
	loading, failed := a.transcriptLoading, a.transcriptOlderFailed
	a.loadOlderTranscript()
	if a.transcriptLoading != loading || a.transcriptOlderFailed != failed {
		// The loading/retry row was built before the list, so the state this
		// frame just changed needs another pass to show. Without it a slow
		// request or a synchronous failure would only appear when something
		// else happens to repaint.
		a.repaint()
	}
}

// retryOlderTranscript clears a failed paging state and requests the same
// older page again. It is the explicit retry behind the transcript's retry
// label and never runs automatically.
func (a *nativeApp) retryOlderTranscript() {
	if a.transcriptLoading || a.transcriptNextCursor == "" {
		return
	}
	a.transcriptOlderFailed = false
	// A retry must not leave the automatic-fill gate armed: if it fails again,
	// the next frame must stay quiet until the person asks again.
	a.transcriptOlderArmed = false
	a.loadOlderTranscript()
}

// clearTranscriptLoadingFor releases the paging loading flag for one session.
// The visible task owns a.transcriptLoading; a background task's flag lives in
// its cached snapshot. The global owner is cleared only when it is this
// session, so a newer request for another task keeps its own loading state.
func (a *nativeApp) clearTranscriptLoadingFor(sessionID string) {
	if sessionID == "" {
		return
	}
	if a.transcriptLoadingSession == sessionID {
		a.transcriptLoadingSession = ""
	}
	if a.currentSession == sessionID {
		a.transcriptLoading = false
		return
	}
	if state, ok := a.sessionStates[sessionID]; ok {
		state.TranscriptLoading = false
		a.sessionStates[sessionID] = state
	}
}

func (a *nativeApp) loadOlderTranscript() {
	sessionID := a.currentSession
	cursor := a.transcriptNextCursor
	if sessionID == "" || cursor == "" || a.transcriptLoading || !a.transcriptPagingEnabled() {
		return
	}
	client := a.client()
	if client == nil {
		// No request can be sent, so mark the page failed and disarm the
		// automatic fill. Otherwise every frame would call this function again
		// while a short transcript stays at its end.
		a.transcriptOlderFailed = true
		a.transcriptOlderArmed = false
		a.status = "尚未连接到 MothX ACP"
		return
	}
	seq := atomic.AddInt64(&a.transcriptSeq, 1)
	a.transcriptLoading = true
	a.transcriptLoadingSession = sessionID
	startReloadSeq := atomic.LoadInt64(&a.reloadSeq)
	go func() {
		raw, err := client.Call("mothx/session/history", map[string]any{
			"sessionId": sessionID,
			"cursor":    cursor,
			"limit":     transcriptPageSize,
		})
		a.dispatch(func() {
			if seq != atomic.LoadInt64(&a.transcriptSeq) {
				// A newer page request owns the loading flag. Only this response's
				// session is stale when the newer request belongs to another task.
				if a.transcriptLoadingSession != sessionID {
					a.clearTranscriptLoadingFor(sessionID)
				}
				return
			}
			if startReloadSeq != atomic.LoadInt64(&a.reloadSeq) || a.currentSession != sessionID {
				// The selection or connection moved on while this page was in
				// flight. Clear the per-session flag so switching back cannot show
				// a permanent loading line.
				a.clearTranscriptLoadingFor(sessionID)
				return
			}
			a.transcriptLoading = false
			a.transcriptLoadingSession = ""
			if err != nil {
				a.transcriptOlderFailed = true
				a.transcriptOlderArmed = false
				a.status = "加载更早消息失败：" + err.Error()
				return
			}
			var page transcriptPageResult
			if err := json.Unmarshal(raw, &page); err != nil {
				a.transcriptOlderFailed = true
				a.transcriptOlderArmed = false
				a.status = "更早消息响应无效：" + err.Error()
				return
			}
			if page.SessionID == "" {
				page.SessionID = sessionID
			}
			a.transcriptOlderFailed = false
			if page.NextCursor == cursor {
				// A cursor that does not advance would reload the same page
				// forever; treat the history as exhausted.
				page.NextCursor = ""
			}
			a.applyTranscriptPage(sessionID, &page, true)
		})
	}()
}
