package session

import (
	"errors"
	"os"

	"github.com/oschina/mothx/internal/provider"
)

// GetRunMessages returns the conversation messages attributed to a run, in
// commit order, read from the canonical EventStore.
//
// EventRecord carries RunID while the flattened MessageEntry/agent.Message
// replay projection does not, so background replay must query the EventStore
// instead of slicing the transcript by length heuristics. A session without an
// EventStore (or a run without committed records) yields no messages; callers
// should surface "replay unavailable" rather than guess message ownership.
func GetRunMessages(sessionDir, sessionID, runID string) ([]provider.Message, error) {
	if sessionDir == "" || sessionID == "" || runID == "" {
		return nil, nil
	}
	store, err := NewEventStore(sessionDir, sessionID)
	if err != nil {
		return nil, err
	}
	batches, err := store.Inspect()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var messages []provider.Message
	for _, batch := range batches {
		for _, record := range batch.Events {
			if record.RunID != runID || EntryType(record.Kind) != EntryMessage {
				continue
			}
			decoded, err := DecodeEventRecord(record)
			if err != nil {
				return nil, err
			}
			var message provider.Message
			// DecodeEventRecord returns the value form via entryValue; tolerate
			// the pointer form as well.
			switch entry := decoded.(type) {
			case MessageEntry:
				message = entry.Message
			case *MessageEntry:
				message = entry.Message
			default:
				continue
			}
			messages = append(messages, message)
		}
	}
	return messages, nil
}
