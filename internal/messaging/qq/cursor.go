package qq

import "sync"

type eventReceipt struct {
	sequence int64
	running  bool
	accepted bool
}

// gatewayCursor advances RESUME only past messages acknowledged by Runtime.
// Out-of-order admissions and replayed frames cannot skip a pending input.
type gatewayCursor struct {
	mu         sync.Mutex
	sequence   int64
	pending    []*eventReceipt
	bySequence map[int64]*eventReceipt
}

func (c *gatewayCursor) checkpoint() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sequence
}
func (c *gatewayCursor) begin(sequence int64) (func(bool), bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if sequence <= c.sequence {
		return nil, false
	}
	if c.bySequence == nil {
		c.bySequence = make(map[int64]*eventReceipt)
	}
	receipt := c.bySequence[sequence]
	if receipt != nil && (receipt.running || receipt.accepted) {
		return nil, false
	}
	if receipt == nil {
		receipt = &eventReceipt{sequence: sequence}
		c.pending = append(c.pending, receipt)
		c.bySequence[sequence] = receipt
	}
	receipt.running = true
	return func(accepted bool) {
		c.mu.Lock()
		defer c.mu.Unlock()
		receipt.running = false
		receipt.accepted = receipt.accepted || accepted
		for len(c.pending) > 0 && c.pending[0].accepted {
			head := c.pending[0]
			c.sequence = head.sequence
			delete(c.bySequence, head.sequence)
			c.pending[0] = nil
			c.pending = c.pending[1:]
		}
	}, true
}
