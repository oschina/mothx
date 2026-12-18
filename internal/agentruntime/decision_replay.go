package agentruntime

import "time"

// ReplayDecisions reconstructs the latest pending decision set from durable
// request/resolution records. It is intentionally protocol-neutral; adapters
// remain responsible for decoding their payload fields.
func ReplayDecisions(records []DecisionRecord) map[string]DecisionRecord {
	return ReplayDecisionsAt(records, time.Now())
}

// ReplayDecisionsAt reconstructs pending decisions at a stable clock instant.
// Expired records are omitted so callers can terminalize them durably.
func ReplayDecisionsAt(records []DecisionRecord, now time.Time) map[string]DecisionRecord {
	pending := openDecisions(records)
	for id, record := range pending {
		if record.expiredAt(now) {
			delete(pending, id)
		}
	}
	return pending
}

func (record DecisionRecord) expiredAt(now time.Time) bool {
	return !record.ExpiresAt.IsZero() && !now.Before(record.ExpiresAt)
}

func openDecisions(records []DecisionRecord) map[string]DecisionRecord {
	pending := make(map[string]DecisionRecord)
	closed := make(map[string]bool)
	for _, record := range records {
		if record.ID == "" || closed[record.ID] {
			continue
		}
		if record.Status != DecisionStatusPending && record.Status != DecisionStatusRequested {
			delete(pending, record.ID)
			closed[record.ID] = true
			continue
		}
		if original, ok := pending[record.ID]; ok {
			if original.RunID != record.RunID || original.SessionID != record.SessionID || original.Kind != record.Kind {
				continue
			}
			if original.ManualTakeover == nil {
				original.ManualTakeover = record.ManualTakeover
			}
			if !record.ExpiresAt.IsZero() && (original.ExpiresAt.IsZero() || record.ExpiresAt.Before(original.ExpiresAt)) {
				original.ExpiresAt = record.ExpiresAt
			}
			record = original
		}
		pending[record.ID] = record
	}
	return pending
}

func ReplayApproval(records []DecisionRecord, match func(DecisionRecord) bool) (DecisionRecord, DecisionRecord) {
	var request, terminal DecisionRecord
	seen := make(map[string]bool)
	for _, record := range records {
		if record.Kind != DecisionApproval || record.ID == "" {
			continue
		}
		if record.Status != DecisionStatusPending && record.Status != DecisionStatusRequested {
			seen[record.ID] = true
			if request.ID == record.ID && terminal.ID == "" {
				terminal = record
			}
			continue
		}
		if !seen[record.ID] && match(record) {
			request, terminal = record, DecisionRecord{}
		}
		seen[record.ID] = true
	}
	if request.ID != "" && terminal.ID == "" {
		request = openDecisions(records)[request.ID]
	}
	return request, terminal
}

func ExpiredDecisions(records []DecisionRecord, now time.Time) []DecisionRecord {
	result := make([]DecisionRecord, 0)
	for _, record := range openDecisions(records) {
		if record.expiredAt(now) {
			result = append(result, record)
		}
	}
	return result
}
