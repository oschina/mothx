package agentruntime

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

// DecisionKind identifies an interactive decision that can pause a run.
type DecisionKind string

const (
	DecisionApproval DecisionKind = "approval"
	DecisionQuestion DecisionKind = "question"
)

// DecisionRequest is the adapter-neutral identity of a pending decision.
type DecisionRequest struct {
	ID         string
	RunID      string
	SessionID  string
	Kind       DecisionKind
	Resolve    func(string) error
	review     *approvalReservation
	target     approvalTarget
	manual     *ApprovalReviewAudit
	projection any
	rehydrated bool
	expiry     *time.Timer
}

func (s *DecisionService) dropPendingLocked(id string) {
	if timer := s.pending[id].expiry; timer != nil {
		timer.Stop()
	}
	delete(s.pending, id)
	delete(s.resolvers, id)
}

// DecisionResolution is the adapter-neutral result of resolving a decision.
type DecisionResolution struct {
	ID             string
	Kind           DecisionKind
	Status         string
	Value          string
	Review         *ApprovalReviewAudit
	ReviewFallback bool
}

func (resolution DecisionResolution) Payload() map[string]any {
	payload := map[string]any{"value": resolution.Value}
	if resolution.Review != nil {
		payload["review"] = resolution.Review
	}
	return payload
}

func (request DecisionRequest) ResolutionPayload(resolution DecisionResolution) map[string]any {
	payload := resolution.Payload()
	if resolution.Review == nil {
		if attempt := request.ReviewAttempt(); attempt != nil {
			payload["reviewAttempt"] = attempt
		}
	}
	return payload
}

// DecisionService owns pending decision identity and first-response-wins
// semantics. Protocol-specific payloads and rendering remain in adapters.
type DecisionService struct {
	mu        sync.Mutex
	pending   map[string]DecisionRequest
	resolvers map[string]func(string) error
	resolving map[string]*DecisionResolution
	resolved  map[string]DecisionResolution
	// resolvedRequests retains identity for idempotent retries after commit.
	resolvedRequests map[string]DecisionRequest
}

// Rehydrate restores the latest pending durable decisions without binding
// protocol callbacks. Adapters may bind callbacks after reconnect/restore.
// Rehydration is idempotent for an already identical pending decision.
func (s *DecisionService) Rehydrate(records []DecisionRecord) ([]DecisionRequest, error) {
	return s.rehydrate(records, "")
}

func (s *DecisionService) rehydrate(records []DecisionRecord, completeSession string) ([]DecisionRequest, error) {
	if s == nil {
		return nil, fmt.Errorf("decision service is nil")
	}
	pending := ReplayDecisions(records)
	ids := make([]string, 0, len(pending))
	for id := range pending {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil {
		s.pending = make(map[string]DecisionRequest)
	}
	if s.resolvers == nil {
		s.resolvers = make(map[string]func(string) error)
	}
	if s.resolving == nil {
		s.resolving = make(map[string]*DecisionResolution)
	}
	if s.resolved == nil {
		s.resolved = make(map[string]DecisionResolution)
	}
	if s.resolvedRequests == nil {
		s.resolvedRequests = make(map[string]DecisionRequest)
	}
	result := make([]DecisionRequest, 0, len(ids))
	for _, id := range ids {
		record := pending[id]
		request := DecisionRequest{ID: record.ID, RunID: record.RunID, SessionID: record.SessionID, Kind: record.Kind, rehydrated: true}
		if _, resolved := s.resolved[id]; resolved {
			continue
		}
		if record.Kind == DecisionApproval {
			request.target.deadline = record.ExpiresAt
			request.manual = record.ManualTakeover
		}
		if existing, ok := s.pending[id]; ok {
			if existing.RunID != request.RunID || existing.SessionID != request.SessionID || existing.Kind != request.Kind {
				return nil, fmt.Errorf("rehydrated decision conflicts with pending decision: %s", id)
			}
			if _, resolving := s.resolving[id]; !resolving && existing.manual == nil && request.manual != nil {
				existing.review.stop()
				existing.manual = request.manual
				s.pending[id] = existing
			}
			result = append(result, existing)
			continue
		}
		s.pending[id] = request
		result = append(result, request)
	}
	if completeSession != "" {
		for id, request := range s.pending {
			if !request.rehydrated || request.SessionID != completeSession || s.resolvers[id] != nil || request.review != nil {
				continue
			}
			_, active := pending[id]
			_, resolving := s.resolving[id]
			if !active && !resolving {
				delete(s.pending, id)
			}
		}
	}
	return result, nil
}
func (s *DecisionService) Register(request DecisionRequest) error {
	return s.RegisterWithPersist(request, nil)
}

// RegisterWithPersist registers a pending decision and commits its durable
// pending record as one operation: the in-memory reservation is rolled back
// when persistence fails, so an agent can never be left waiting on a decision
// that has neither a UI request nor a durable record.
//
// Migration bridge: the old Register entry (no persist hook) remains for
// callers that persist pending events separately. Owner: agentruntime
// DecisionService. Removal condition: every TUI/Serve/Channel/ESM-worker call
// site is migrated and the architecture guard rejects new Register-only calls.
func (s *DecisionService) RegisterWithPersist(request DecisionRequest, persist func(DecisionRequest) error) error {
	if s == nil {
		return fmt.Errorf("decision service is nil")
	}
	if request.ID == "" || request.RunID == "" {
		return fmt.Errorf("decision ID and run ID are required")
	}
	if request.Kind != DecisionApproval && request.Kind != DecisionQuestion {
		return fmt.Errorf("unsupported decision kind: %s", request.Kind)
	}
	s.mu.Lock()
	if s.pending == nil {
		s.pending = make(map[string]DecisionRequest)
	}
	if s.resolvers == nil {
		s.resolvers = make(map[string]func(string) error)
	}
	if s.resolving == nil {
		s.resolving = make(map[string]*DecisionResolution)
	}
	if s.resolved == nil {
		s.resolved = make(map[string]DecisionResolution)
	}
	if s.resolvedRequests == nil {
		s.resolvedRequests = make(map[string]DecisionRequest)
	}
	if _, ok := s.pending[request.ID]; ok {
		s.mu.Unlock()
		return fmt.Errorf("decision already pending: %s", request.ID)
	}
	if prior, ok := s.resolved[request.ID]; ok {
		s.mu.Unlock()
		return fmt.Errorf("decision was already resolved: %s (%s)", request.ID, prior.Status)
	}
	// Reserve the identity before persisting so a concurrent duplicate cannot
	// slip in; roll the reservation back if the durable write fails.
	s.pending[request.ID] = request
	s.mu.Unlock()

	if persist == nil {
		return nil
	}
	if err := persist(request); err != nil {
		s.mu.Lock()
		if current, ok := s.pending[request.ID]; ok && current.RunID == request.RunID && current.Kind == request.Kind {
			delete(s.pending, request.ID)
		}
		s.mu.Unlock()
		return err
	}
	return nil
}

// Bind associates an adapter-owned resume callback with a registered decision.
// The callback must succeed before Resolve consumes the pending decision.
func (s *DecisionService) Bind(id string, resolve func(string) error) error {
	if s == nil {
		return fmt.Errorf("decision service is nil")
	}
	if id == "" || resolve == nil {
		return fmt.Errorf("decision ID and resolve callback are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.pending[id]; !ok {
		return fmt.Errorf("decision is not pending: %s", id)
	}
	if s.resolvers == nil {
		s.resolvers = make(map[string]func(string) error)
	}
	s.resolvers[id] = resolve
	return nil
}

func (s *DecisionService) Resolve(resolution DecisionResolution) (DecisionRequest, error) {
	return s.ResolveWith(resolution, nil)
}

// ResolveWith performs the adapter persistence commit before consuming the
// pending request. A callback or commit failure leaves the request retryable.
func (s *DecisionService) ResolveWith(resolution DecisionResolution, commit func(DecisionRequest) error) (DecisionRequest, error) {
	return s.resolveWith(resolution, commit, true)
}

func (service *DecisionService) ResolvePendingWith(resolution DecisionResolution, commit func(DecisionRequest) error) (DecisionRequest, error) {
	return service.resolveWith(resolution, commit, false)
}

// Discard removes a pending decision without resolving it. It is used when a
// caller has already recorded a terminal outcome in the durable ledger but the
// service could not commit that resolution: leaving the in-memory pending entry
// would let a reconnect project a decision the ledger says is finished.
//
// Discard never removes a resolved decision and never invokes a resolver.
func (s *DecisionService) Discard(id string) {
	if s == nil || id == "" {
		return
	}
	s.mu.Lock()
	s.pending[id].review.stop()
	// A resolution already in flight owns this decision state; let it finish
	// instead of allowing a second resolver to run.
	if cleanup, inFlight := s.resolving[id]; !inFlight {
		s.dropPendingLocked(id)
	} else if cleanup == nil {
		s.resolving[id] = &DecisionResolution{}
	}
	s.mu.Unlock()
}

func (s *DecisionService) resolutionFailedLocked(request DecisionRequest) {
	cleanup := s.resolving[request.ID]
	delete(s.resolving, request.ID)
	if cleanup == nil {
		return
	}
	s.dropPendingLocked(request.ID)
	if cleanup.ID != "" {
		request.projection = nil
		s.resolved[request.ID] = *cleanup
		s.resolvedRequests[request.ID] = request
	}
}

func (s *DecisionService) resolveWith(resolution DecisionResolution, commit func(DecisionRequest) error, allowReplay bool) (DecisionRequest, error) {
	if s == nil {
		return DecisionRequest{}, fmt.Errorf("decision service is nil")
	}
	if resolution.Status == "" {
		resolution.Status = "resolved"
	}
	s.mu.Lock()
	request, ok := s.pending[resolution.ID]
	if resolution.ReviewFallback && (!ok || request.manual != nil) {
		s.mu.Unlock()
		return DecisionRequest{}, fmt.Errorf("automatic review no longer owns approval: %s", resolution.ID)
	}
	if ok && request.Kind == DecisionApproval && resolution.Status == DecisionStatusResolved && request.target.expired() {
		s.mu.Unlock()
		return DecisionRequest{}, fmt.Errorf("approval expired: %s", resolution.ID)
	}
	if resolution.Review != nil && (!ok || request.target.expired() || !request.review.accepts(resolution)) {
		s.mu.Unlock()
		return DecisionRequest{}, fmt.Errorf("approval review is no longer active: %s", resolution.ID)
	}
	if !ok {
		if prior, resolved := s.resolved[resolution.ID]; resolved {
			if allowReplay && (resolution.Kind == "" || resolution.Kind == prior.Kind) && resolution.Status == prior.Status && resolution.Value == prior.Value {
				if priorRequest, exists := s.resolvedRequests[resolution.ID]; exists {
					s.mu.Unlock()
					return priorRequest, nil
				}
				s.mu.Unlock()
				return DecisionRequest{ID: resolution.ID, Kind: prior.Kind}, nil
			}
			s.mu.Unlock()
			return DecisionRequest{}, fmt.Errorf("decision was already resolved: %s", resolution.ID)
		}
		s.mu.Unlock()
		return DecisionRequest{}, fmt.Errorf("decision is no longer pending: %s", resolution.ID)
	}
	if resolution.Kind != "" && resolution.Kind != request.Kind {
		s.mu.Unlock()
		return DecisionRequest{}, fmt.Errorf("decision kind mismatch: %s", resolution.ID)
	}
	if _, ok := s.resolving[resolution.ID]; ok {
		s.mu.Unlock()
		return DecisionRequest{}, fmt.Errorf("decision resolution is already in progress: %s", resolution.ID)
	}
	resolver := s.resolvers[resolution.ID]
	if s.resolving == nil {
		s.resolving = make(map[string]*DecisionResolution)
	}
	s.resolving[resolution.ID] = nil
	var report func(ApprovalReviewAudit)
	var feedback ApprovalReviewAudit
	if resolution.Review != nil && request.review.issued.Verdict == "deny" {
		report = request.review.report
		feedback = request.review.issued
	}
	request.review.stop()
	s.mu.Unlock()
	if request.Kind == DecisionApproval && commit != nil {
		err := commit(request)
		s.mu.Lock()
		cleanup := s.resolving[resolution.ID]
		if err == nil && cleanup != nil {
			err = fmt.Errorf("approval cancelled during persistence: %s", resolution.ID)
		}
		if err != nil {
			s.resolutionFailedLocked(request)
			s.mu.Unlock()
			if cleanup != nil && cleanup.Status == DecisionStatusCancelled && resolver != nil {
				_ = resolver("")
			}
			return request, err
		}
		s.mu.Unlock()
		commit = nil
	}
	if report != nil {
		report(feedback)
	}
	if resolver != nil {
		if err := resolver(resolution.Value); err != nil {
			s.mu.Lock()
			s.resolutionFailedLocked(request)
			s.mu.Unlock()
			return request, err
		}
	}
	if commit != nil {
		if err := commit(request); err != nil {
			s.mu.Lock()
			s.resolutionFailedLocked(request)
			s.mu.Unlock()
			return request, err
		}
	}
	s.mu.Lock()
	delete(s.resolving, resolution.ID)
	if current, stillPending := s.pending[resolution.ID]; stillPending {
		s.dropPendingLocked(resolution.ID)
		if s.resolved == nil {
			s.resolved = make(map[string]DecisionResolution)
		}
		if s.resolvedRequests == nil {
			s.resolvedRequests = make(map[string]DecisionRequest)
		}
		s.resolved[resolution.ID] = resolution
		current.projection = nil
		s.resolvedRequests[resolution.ID] = current
		s.mu.Unlock()
		return current, nil
	}
	prior, alreadyResolved := s.resolved[resolution.ID]
	s.mu.Unlock()
	if alreadyResolved {
		return DecisionRequest{}, fmt.Errorf("decision was already resolved: %s (%s)", resolution.ID, prior.Status)
	}
	return DecisionRequest{}, fmt.Errorf("decision is no longer pending: %s", resolution.ID)
}

// ClearRunWithValue removes all decisions for a Run and invokes their resolver
// callbacks with the supplied value. It is used for cancellation and timeout
// paths where no protocol resolution is available.
func (s *DecisionService) ClearRunWithValue(runID, value string) []DecisionRequest {
	if s == nil || runID == "" {
		return nil
	}
	s.mu.Lock()
	var requests []DecisionRequest
	var callbacks = make(map[string]func(string) error)
	for id, request := range s.pending {
		if request.RunID != runID {
			continue
		}
		request.review.stop()
		if _, inFlight := s.resolving[id]; inFlight {
			s.resolving[id] = &DecisionResolution{ID: id, Kind: request.Kind, Status: "cancelled", Value: value}
			continue
		}
		requests = append(requests, request)
		callbacks[id] = s.resolvers[id]
		if s.resolving == nil {
			s.resolving = make(map[string]*DecisionResolution)
		}
		s.resolving[id] = nil
	}
	s.mu.Unlock()
	var cleared []DecisionRequest
	for _, request := range requests {
		callbackErr := error(nil)
		if callback := callbacks[request.ID]; callback != nil {
			callbackErr = callback(value)
		}
		s.mu.Lock()
		if callbackErr == nil {
			delete(s.resolving, request.ID)
			if _, stillPending := s.pending[request.ID]; !stillPending {
				s.mu.Unlock()
				continue
			}
			s.dropPendingLocked(request.ID)
			if s.resolved == nil {
				s.resolved = make(map[string]DecisionResolution)
			}
			if s.resolvedRequests == nil {
				s.resolvedRequests = make(map[string]DecisionRequest)
			}
			s.resolved[request.ID] = DecisionResolution{ID: request.ID, Kind: request.Kind, Status: "cancelled", Value: value}
			request.projection = nil
			s.resolvedRequests[request.ID] = request
			cleared = append(cleared, request)
		} else {
			s.resolutionFailedLocked(request)
		}
		s.mu.Unlock()
	}
	return cleared
}
func (s *DecisionService) ClearRun(runID string) []DecisionRequest {
	if s == nil || runID == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var cleared []DecisionRequest
	for id, request := range s.pending {
		if request.RunID != runID {
			continue
		}
		request.review.stop()
		if _, inFlight := s.resolving[id]; inFlight {
			if s.resolving[id] == nil {
				s.resolving[id] = &DecisionResolution{ID: id, Kind: request.Kind, Status: "cancelled"}
			}
			continue
		}
		cleared = append(cleared, request)
		s.dropPendingLocked(id)
		if s.resolved == nil {
			s.resolved = make(map[string]DecisionResolution)
		}
		if s.resolvedRequests == nil {
			s.resolvedRequests = make(map[string]DecisionRequest)
		}
		s.resolved[id] = DecisionResolution{ID: id, Kind: request.Kind, Status: "cancelled"}
		request.projection = nil
		s.resolvedRequests[id] = request
	}
	return cleared
}

func (s *DecisionService) Pending() []DecisionRequest {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]DecisionRequest, 0, len(s.pending))
	for _, request := range s.pending {
		result = append(result, request)
	}
	return result
}
