package wechat

import (
	"log"
	"sync"
)

// cursorAcks keeps an ordered list of batches still awaiting admission.
// A later batch that completes first folds its cursor into its predecessor.
// Even empty polls can advance the cursor without overtaking pending input.
type cursorAcks struct {
	mu    sync.Mutex
	bot   *Bot
	creds *Credentials
	tail  *cursorBatch
}

type cursorBatch struct {
	previous, next *cursorBatch
	cursor         string
	remaining      int
}

func (a *cursorAcks) begin(cursor string, count int) *cursorBatch {
	a.mu.Lock()
	defer a.mu.Unlock()
	batch := &cursorBatch{previous: a.tail, cursor: cursor, remaining: count}
	if a.tail != nil {
		a.tail.next = batch
	}
	a.tail = batch
	if count == 0 {
		a.finish(batch)
	}
	return batch
}

func (a *cursorAcks) accept(batch *cursorBatch) {
	a.mu.Lock()
	defer a.mu.Unlock()
	batch.remaining--
	if batch.remaining == 0 {
		a.finish(batch)
	}
}

func (a *cursorAcks) finish(batch *cursorBatch) {
	if batch.next != nil {
		batch.next.previous = batch.previous
	} else {
		a.tail = batch.previous
	}
	if batch.previous != nil {
		batch.previous.next = batch.next
		if batch.cursor != "" {
			batch.previous.cursor = batch.cursor
		}
	} else if batch.cursor != "" {
		a.bot.persistCursor(a.creds, batch.cursor)
	}
	batch.next, batch.previous = nil, nil
}

func (b *Bot) persistCursor(creds *Credentials, cursor string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopped || b.creds != creds || creds == nil || cursor == "" {
		return
	}
	next := *creds
	next.GetUpdatesBuf = cursor
	if saved, err := updateCurrentCredentials(b.credPath, *creds, &next); err != nil {
		log.Printf("[wechat] save getupdates cursor: %v", err)
	} else if saved {
		creds.GetUpdatesBuf = cursor
	}
}
