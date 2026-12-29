package desktop

import (
	"strings"
	"time"
)

func (a *nativeApp) queueDecision(client *acpClient, d decision) {
	d.client = client
	a.postUI(func() {
		if client != a.client() {
			return
		}
		add := func() {
			id := "decision:" + decisionIDString(d.ID)
			if id == "decision:" {
				id = a.nextLocalMessageID("decision")
			}
			message := a.upsertMessage(id, messageDecision)
			copy := d
			if copy.Multi {
				copy.Choices = make(map[string]*bool, len(copy.Options))
				for _, option := range copy.Options {
					copy.Choices[option.ID] = new(bool)
				}
			}
			message.Decision = &copy
			message.Done = false
		}
		if d.Session != "" && d.Session != a.currentSession && d.Session != a.loadingSession {
			a.withSessionState(d.Session, add)
			a.showErrorToast("后台会话需要确认，切换到该任务处理")
			a.repaint()
			return
		}
		add()
		if a.visibleRows != nil {
			a.visibleRows.Set(a.transcriptRows())
		} else {
			a.repaint()
		}
	})
}

func (a *nativeApp) decisionMessage(d *decision) *chatMessage {
	for _, message := range a.messages {
		if message.Decision == d {
			return message
		}
	}
	return nil
}

func (a *nativeApp) answerDecision(d *decision, optionID string) {
	if d == nil || d.Resolved {
		return
	}
	client := d.client
	answer := strings.TrimSpace(d.Answer)
	if optionID != "" {
		answer = optionID
		if !d.Multi {
			d.Answer = optionID
		}
	}
	response, cancelled, resolved := any(nil), false, ""
	switch d.Kind {
	case "permission":
		if client == nil {
			a.failDecisionResponse(d, "尚未连接到 MothX ACP")
			return
		}
		if optionID == "" {
			response = map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}
		} else {
			response = map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": optionID}}
		}
		resolved = T("已取消")
		for _, option := range d.Options {
			if optionID != "" && option.ID == optionID {
				resolved = Tf("已选择：%s", option.Label)
				break
			}
		}
	case "elicitation":
		content := elicitationContent(d)
		if client == nil {
			a.failDecisionResponse(d, "尚未连接到 MothX ACP")
			return
		}
		if len(content) == 0 {
			response = map[string]any{"action": "decline"}
		} else {
			response = map[string]any{"action": "accept", "content": content}
			resolved = Tf("已提交：%s", elicitationResolvedLabel(d, content))
		}
		if resolved == "" {
			resolved = T("已取消")
		}
	default:
		if client == nil {
			a.failDecisionResponse(d, "尚未连接到 MothX ACP")
			return
		}
		multiAnswered := false
		var answers []string
		if d.Multi {
			for _, option := range d.Options {
				if ptr := d.Choices[option.ID]; ptr != nil && *ptr {
					answers = append(answers, option.ID)
					multiAnswered = true
				}
			}
			if answer != "" {
				answers = append(answers, answer)
				multiAnswered = true
			}
			cancelled = !multiAnswered
			response = map[string]any{"answers": answers}
		} else {
			cancelled = answer == ""
			response = map[string]any{"answer": answer}
		}
		resolved = T("已取消")
		if d.Multi && multiAnswered {
			resolved = Tf("已回答：%s", strings.Join(answers, "、"))
		} else if answer != "" {
			resolved = Tf("已回答：%s", answer)
		}
	}
	if cancelled {
		response = map[string]any{"cancelled": true}
	}
	a.sendDecision(d, response, resolved)
}

func (a *nativeApp) cancelDecision(d *decision) {
	if d == nil || d.Resolved {
		return
	}
	client := d.client
	if client == nil {
		a.failDecisionResponse(d, "尚未连接到 MothX ACP")
		return
	}
	var response any
	switch d.Kind {
	case "permission":
		response = map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}
	case "elicitation":
		response = map[string]any{"action": "decline"}
	default:
		response = map[string]any{"cancelled": true}
	}
	a.sendDecision(d, response, T("已取消"))
}

func (a *nativeApp) sendDecision(d *decision, response any, resolved string) {
	client := d.client
	if d.sending || client != a.client() || client == nil || client.Closed() {
		return
	}
	d.sending = true
	d.touchView()
	go func() {
		err := client.Respond(d.ID, response)
		a.dispatch(func() {
			d.sending = false
			d.touchView()
			if client != a.client() {
				return
			}
			if err != nil {
				if !d.Resolved {
					a.failDecisionResponse(d, err.Error())
				}
				return
			}
			// A fast run may have closed the card while this write completed.
			// Preserve the choice we successfully sent on this connection.
			d.Error = ""
			d.Resolved = true
			d.ResolvedValue = resolved
			d.touchView()
			if message := a.decisionMessage(d); message != nil {
				message.Done = true
			}
		})
	}()
}

func approvalTakeoverRequest(sessionID, requestID string) map[string]any {
	return map[string]any{"sessionId": sessionID, "requestId": requestID}
}

func (a *nativeApp) takeoverApproval(d *decision) {
	if d == nil || d.Resolved || d.takingOver {
		return
	}
	client := d.client
	if client == nil || client != a.client() || client.Closed() {
		a.showErrorToast(T("接管审批失败：") + T("尚未连接到 MothX ACP"))
		return
	}
	sessionID := d.Session
	if sessionID == "" {
		sessionID = a.currentSession
	}
	d.takingOver = true
	d.touchView()
	go func() {
		_, err := client.Call("mothx/approval/takeover", approvalTakeoverRequest(sessionID, decisionIDString(d.ID)))
		a.dispatch(func() {
			d.takingOver = false
			d.touchView()
			if client != a.client() || client.Closed() {
				return
			}
			if err != nil {
				a.showErrorToast(T("接管审批失败：") + err.Error())
				return
			}
			if !d.Resolved {
				d.ReviewStatus = "manual"
				d.touchView()
			}
		})
	}()
}

func (a *nativeApp) failDecisionResponse(d *decision, detail string) {
	d.Error = T("确认回复失败：") + detail
	d.touchView()
	a.showErrorToast(d.Error)
}

// cancelDecisionCardByRequestID resolves any pending card for a request the
// Runtime cancelled (session/cancel, run timeout, or session close). The
// Runtime is first-response-wins, so the card must become non-interactive and
// must not send a late response.
func (a *nativeApp) cancelDecisionCardByRequestID(requestID string) {
	requestID = strings.TrimSpace(requestID)
	if requestID == "" {
		return
	}
	mark := func(messages []*chatMessage) {
		for _, message := range messages {
			if message == nil || message.Decision == nil || message.Decision.Resolved {
				continue
			}
			if decisionIDString(message.Decision.ID) != requestID {
				continue
			}
			message.Decision.Resolved = true
			message.Decision.ResolvedValue = T("已取消")
			message.Decision.Deadline = time.Time{}
			message.Decision.Error = ""
			message.Done = true
			message.Decision.touchView()
		}
	}
	mark(a.messages)
	for _, state := range a.sessionStates {
		mark(state.Messages)
	}
	a.repaint()
}
