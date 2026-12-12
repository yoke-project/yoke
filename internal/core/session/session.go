// Package session is the accepted context everything after admission happens in: one bidirectional
// stream that is the Session.
//
// Its first envelope is a session OPEN carrying the identity admission issued, and anything else closes
// the stream with nothing sent; an identity is used once. Validity is a live property the Core governs:
// heartbeats within the terms admission set keep it, too many misses revoke it. An orderly close is the
// unit's and a revocation the Core's, and they stay distinguishable; a lost stream is neither, and what
// follows it comes from the heartbeat window. Every message carries four header fields and one payload,
// and a receiver validates in order, stopping at the first failure.
//
// Eight families travel in it, each in one direction only, except errors: the Core sends control,
// questions and errors, and the unit everything else. An acknowledgement answers an instruction and an
// answer a question; an acceptance is followed by at most one final answer, which ends the exchange,
// and whoever asked is handed the first answer.
package session

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	pluginv1 "github.com/yoke-project/yoke/proto/yoke/plugin/v1"

	"github.com/yoke-project/yoke/internal/core/event"
	"github.com/yoke-project/yoke/internal/core/scope"
	"github.com/yoke-project/yoke/internal/core/unit"
	"github.com/yoke-project/yoke/internal/gate"
)

// Admitted is what admission issued with a Session identity: whose it is, the heartbeat terms, and the
// scope the unit was granted.
type Admitted struct {
	Unit string
	// Incarnation is the life the Session belongs to, which what the Core concludes from it names.
	Incarnation uint64
	Interval    time.Duration
	Tolerance   uint32
	Scope       *scope.Scope
	// Families are the Manifest's families, by identifier: what an offer is checked against.
	Families map[string]Family
}

// Family is what a family declares that an offer is checked against.
type Family struct {
	Instances int
	MaxFrame  int64
	Label     string
}

// Offered is a member of a family a unit offered: <family>.<key>, and what it carries for this member.
type Offered struct {
	Stream, Family, Key string
	// MaxFrame is the member's: the family's, or the smaller one the offer named.
	MaxFrame int64
	// Label is the member's: the offer's, or the family's.
	Label string
}

// Refused is a sending the Core declined where it was asked for, with the code a unit would have been
// answered with had it sent the same.
type Refused struct {
	Code   pluginv1.Code
	Reason string
}

func (r *Refused) Error() string { return codeName(r.Code) + ": " + r.Reason }

// UnitFailed is a unit's error answering the Core's message: its own code, which names a failure in the
// unit's terms, and its message.
type UnitFailed struct {
	Code, Message string
}

func (u *UnitFailed) Error() string { return "the unit failed it, " + u.Code + ": " + u.Message }

// permitted checks what the Core would send against the unit's grant: a command, a question, and a
// stream's activation or stop each name an object a capability governs. A family's member is in scope by
// two memberships: its family granted, and the member offered.
func permitted(l *live, e *pluginv1.Envelope) error {
	sc := l.terms.Scope
	var kind scope.Kind
	var id string
	switch c, q := e.GetControl(), e.GetQuery().GetQuestion(); {
	case c.GetCommand() != nil:
		kind, id = scope.Command, c.GetCommand().GetType()
	case c.GetActivate() != nil:
		kind, id = scope.Stream, c.GetActivate().GetStream()
	case c.GetStop() != nil:
		kind, id = scope.Stream, c.GetStop().GetStream()
	case q != nil:
		kind, id = scope.Query, q.GetType()
	default:
		return nil
	}
	if kind == scope.Stream {
		if o, offered := l.offered[id]; offered {
			id = o.Family
		}
	}
	if code := sc.Check(kind, id); code != pluginv1.Code_CODE_UNSPECIFIED {
		return &Refused{Code: code, Reason: fmt.Sprintf("the unit's grant does not cover the %s %s", kind, id)}
	}
	return nil
}

// Config is what the Session service reads and whom it tells.
type Config struct {
	// Lookup resolves an identity admission issued, and ok false for one it did not.
	Lookup func(id string) (Admitted, bool)
	// Observe hands the unit's lifecycle machine what the Session concluded.
	Observe func(unitID string, in unit.Input)
	// Publish is told what the Core concludes from a unit's report. Optional.
	Publish func(event.Event)
	// Withdrawn is told a member the unit withdrew, before the withdrawal is announced: whatever carries it
	// ends. Optional.
	Withdrawn func(unitID, stream string)
	Log       *slog.Logger
}

// Service serves Sessions.
type Service struct {
	pluginv1.UnimplementedSessionServer
	cfg Config

	mu   sync.Mutex
	used map[string]bool
	open map[string]*live
}

// New is the Session service over cfg.
func New(cfg Config) *Service {
	return &Service{cfg: cfg, used: map[string]bool{}, open: map[string]*live{}}
}

// live is one open Session.
type live struct {
	id    string
	terms Admitted
	out   chan *pluginv1.Envelope
	done  chan struct{}

	// Held under Service.mu.
	seen      map[string]bool      // the unit's message identities
	sent      map[string]bool      // the Core's, which a message may answer
	exchanges map[string]*exchange // the Core's instructions and questions still awaiting an answer
	next      int
	timer     *time.Timer
	ended     bool
	lost      bool
	// The members of the unit's families it has offered and not withdrawn, by stream identifier.
	offered map[string]Offered
	// The unit's condition, as its health reports last graded it; none until it reports.
	reported bool
	grade    int
	line     string
}

// exchange is one instruction or question the Core sent, until its final answer: an acknowledgement
// answers an instruction and an answer a question, and whoever asked is handed the first.
type exchange struct {
	instruction bool
	accepted    bool
	handed      bool
	waiter      chan *pluginv1.Envelope // nil once nobody is waiting
	// For a question: its chain and its deadline, which a question it causes is derived from.
	chain    string
	deadline uint64
}

// Open serves one stream.
func (s *Service) Open(stream pluginv1.Session_OpenServer) error {
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	l, ok := s.opening(first)
	if !ok {
		// An anonymous connection whose first envelope attributes it to nothing: closed, nothing sent.
		return nil
	}
	lost := make(chan struct{})
	go func() {
		defer close(lost)
		for {
			e, err := stream.Recv()
			if err != nil {
				return
			}
			s.receive(l, e)
		}
	}()
	for {
		select {
		case e := <-l.out:
			stream.Send(e)
		case <-l.done:
			for {
				select {
				case e := <-l.out:
					stream.Send(e)
				default:
					return nil
				}
			}
		case <-lost:
			// The transport failed: an observation, not an intention. The heartbeat window decides.
			s.mu.Lock()
			l.lost = true
			s.mu.Unlock()
			return nil
		}
	}
}

// opening accepts a first envelope that is a session OPEN carrying an identity admission issued and
// nobody has used.
func (s *Service) opening(e *pluginv1.Envelope) (*live, bool) {
	if e.GetSession().GetOpen() == nil || e.MessageId == "" {
		return nil, false
	}
	admitted, issued := s.cfg.Lookup(e.SessionId)
	s.mu.Lock()
	if !issued || s.used[e.SessionId] {
		s.mu.Unlock()
		return nil, false
	}
	s.used[e.SessionId] = true
	l := &live{id: e.SessionId, terms: admitted, out: make(chan *pluginv1.Envelope, 64), done: make(chan struct{}),
		seen: map[string]bool{e.MessageId: true}, sent: map[string]bool{}, exchanges: map[string]*exchange{}, offered: map[string]Offered{}}
	s.open[l.id] = l
	l.timer = time.AfterFunc(window(admitted), func() {
		s.end(l, "revoked", pluginv1.SessionMessage_Revoked_CAUSE_LIVENESS_LOST, "no heartbeat arrived within the terms admission set")
	})
	s.mu.Unlock()
	// The machine is told outside the lock: the supervisor may be telling this service something at the
	// same moment, holding its own.
	s.cfg.Log.Info("session", "unit", admitted.Unit, "event", "opened")
	s.observe(admitted.Unit, unit.SessionOpened{})
	return l, true
}

// window is how long the Core waits for a heartbeat before concluding: the interval, times the misses
// it tolerates.
func window(a Admitted) time.Duration {
	tolerance := a.Tolerance
	if tolerance < 1 {
		tolerance = 1
	}
	return a.Interval * time.Duration(tolerance)
}

func (s *Service) observe(unitID string, in unit.Input) {
	if s.cfg.Observe != nil {
		s.cfg.Observe(unitID, in)
	}
}

// receive validates one envelope from the unit, in order, and acts on it.
func (s *Service) receive(l *live, e *pluginv1.Envelope) {
	refuse := func(code pluginv1.Code, correlation, format string, args ...any) {
		s.cfg.Log.Warn("session", "unit", l.terms.Unit, "refused", codeName(code), "message", e.MessageId)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.queue(l, &pluginv1.Envelope{CorrelationId: correlation, Payload: &pluginv1.Envelope_Error{Error: &pluginv1.Error{Code: codeName(code), Message: fmt.Sprintf(format, args...)}}})
	}
	// 1 · structural
	if e.Payload == nil || e.MessageId == "" || e.SessionId == "" {
		refuse(pluginv1.Code_CODE_SESSION_MESSAGE_MALFORMED, e.MessageId, "an envelope carries a message identity, a Session identity and exactly one payload")
		return
	}
	// 2 · Session resolution: a message this Session cannot attribute has nowhere to be answered.
	if e.SessionId != l.id {
		s.cfg.Log.Warn("session", "unit", l.terms.Unit, "event", "dropped", "reason", "the envelope names another Session")
		return
	}
	s.mu.Lock()
	// 3 · validity
	if l.ended {
		s.mu.Unlock()
		refuse(pluginv1.Code_CODE_SESSION_REVOKED, e.MessageId, "the Session has ended")
		return
	}
	// 4 · uniqueness
	if l.seen[e.MessageId] {
		s.mu.Unlock()
		refuse(pluginv1.Code_CODE_SESSION_MESSAGE_DUPLICATE, e.MessageId, "the message identity %s was already used in this Session", e.MessageId)
		return
	}
	l.seen[e.MessageId] = true
	sent := l.sent[e.CorrelationId]
	ex := l.exchanges[e.CorrelationId]
	s.mu.Unlock()
	// 5 · direction: an instruction from a unit is refused for being one, whatever it says.
	switch {
	case e.GetControl() != nil, e.GetQuery().GetQuestion() != nil, e.GetSession().GetRevoked() != nil:
		refuse(pluginv1.Code_CODE_SESSION_DIRECTION, e.MessageId, "a unit does not originate this family")
		return
	}
	// 6 · correlation, where the family requires it.
	answers := e.GetAck() != nil || e.GetQuery().GetAnswer() != nil
	switch {
	case answers && e.CorrelationId == "":
		refuse(pluginv1.Code_CODE_SESSION_CORRELATION_MISSING, e.MessageId, "an answer names the message it answers")
		return
	case (answers || e.GetError() != nil && e.CorrelationId != "") && (!sent || e.CorrelationId == e.MessageId):
		refuse(pluginv1.Code_CODE_SESSION_CORRELATION_UNKNOWN, e.MessageId, "the correlation %s names no message the Core sent in this Session", e.CorrelationId)
		return
	// An acknowledgement answers an instruction and an answer a question, while it awaits one.
	case e.GetAck() != nil && (ex == nil || !ex.instruction), e.GetQuery().GetAnswer() != nil && (ex == nil || ex.instruction):
		refuse(pluginv1.Code_CODE_SESSION_CORRELATION_UNKNOWN, e.MessageId, "the correlation %s names nothing of the Core's awaiting this answer", e.CorrelationId)
		return
	}
	// 7 · semantics
	switch {
	case e.GetHealth() != nil:
		// A grade off the scale is read as its top, and still counts as a heartbeat.
		grade := int(onTheScale(s.cfg.Log, l.terms.Unit, "grade", e.GetHealth().GetGrade()))
		line := e.GetHealth().GetLine()
		s.mu.Lock()
		l.timer.Reset(window(l.terms))
		// The condition is a level: it changes when the grade or its line does, and not at every beat.
		var from *int
		if l.reported {
			former := l.grade
			from = &former
		}
		changed := !l.reported || l.grade != grade || l.line != line
		l.reported, l.grade, l.line = true, grade, line
		s.mu.Unlock()
		if changed {
			// The machine holds the condition the unit's record carries, and is told outside the lock.
			s.observe(l.terms.Unit, unit.Reported{Grade: grade, Line: line})
		}
		if changed && s.cfg.Publish != nil {
			s.cfg.Publish(event.ConditionChanged(l.terms.Unit, l.terms.Incarnation, from, grade, line))
		}
	case e.GetSession().GetClose() != nil:
		s.end(l, "closed", 0, "")
	case e.GetSession().GetOpen() != nil:
		s.end(l, "revoked", pluginv1.SessionMessage_Revoked_CAUSE_PROTOCOL_FAILURE, "a Session is opened once")
	case e.GetSession().GetStreamOffer() != nil:
		o, code, reason := s.offer(l, e.GetSession().GetStreamOffer())
		if code != pluginv1.Code_CODE_UNSPECIFIED {
			refuse(code, e.MessageId, "%s", reason)
			return
		}
		s.cfg.Log.Info("session", "unit", l.terms.Unit, "offered", o.Stream)
		if s.cfg.Publish != nil {
			s.cfg.Publish(event.StreamOffered(l.terms.Unit, l.terms.Incarnation, o.Stream, o.Family, o.Label))
		}
	case e.GetSession().GetStreamWithdraw() != nil:
		w := e.GetSession().GetStreamWithdraw()
		stream := gate.Member(w.GetFamily(), w.GetKey())
		s.mu.Lock()
		o, offered := l.offered[stream]
		delete(l.offered, stream)
		s.mu.Unlock()
		if !offered {
			refuse(pluginv1.Code_CODE_STREAM_MEMBER_UNKNOWN, e.MessageId, "the member %s is not offered", stream)
			return
		}
		s.withdrawn(l, o, "withdrawn")
	case e.GetData() != nil:
		refuse(pluginv1.Code_CODE_STREAM_INACTIVE, e.MessageId, "data travels on its stream's own transport, never on the Session")
	case e.GetAck() != nil:
		switch outcome := e.GetAck().GetOutcome(); {
		case outcome == pluginv1.Ack_OUTCOME_UNSPECIFIED:
			refuse(pluginv1.Code_CODE_SESSION_MESSAGE_MALFORMED, e.MessageId, "an acknowledgement is accepted, done or failed")
		case outcome == pluginv1.Ack_OUTCOME_ACCEPTED && ex.accepted:
			refuse(pluginv1.Code_CODE_SESSION_MESSAGE_MALFORMED, e.MessageId, "an acceptance is followed by one final answer and nothing else")
		default:
			s.answered(l, e, outcome != pluginv1.Ack_OUTCOME_ACCEPTED)
		}
	case e.GetQuery().GetAnswer() != nil:
		s.answered(l, e, true)
	case e.GetError() != nil && e.CorrelationId != "":
		// An error that answers the Core's message answers it: the exchange closes, and whoever asked is
		// told rather than left to wait.
		s.answered(l, e, true)
	case e.GetEvent() != nil:
		// The severity a unit attaches widens nothing: what it may report is its grant.
		if code := l.terms.Scope.Check(scope.Occurrence, e.GetEvent().GetOccurrence()); code != pluginv1.Code_CODE_UNSPECIFIED {
			refuse(code, e.MessageId, "the unit's grant does not cover the occurrence %s", e.GetEvent().GetOccurrence())
			return
		}
		reported := event.OccurrenceReported(l.terms.Unit, l.terms.Incarnation, e.GetEvent())
		reported.Severity = int(onTheScale(s.cfg.Log, l.terms.Unit, "severity", e.GetEvent().GetSeverity()))
		if s.cfg.Publish != nil {
			s.cfg.Publish(reported)
		}
	}
}

// onTheScale is a grade a unit declared, read as the top of the scale where it is above it — the one
// restatement there is, recorded as a warning naming the value declared. The unit is told nothing:
// its report was accepted.
func onTheScale(log *slog.Logger, unitID, what string, declared uint32) uint32 {
	if declared <= 99 {
		return declared
	}
	log.Warn("session", "unit", unitID, "event", "off the scale", what, declared, "read as", 99)
	return 99
}

// answered hands an answer to whoever asked, if it is the first and somebody still waits, and ends the
// exchange if the answer is final. What reaches no caller is recorded.
func (s *Service) answered(l *live, e *pluginv1.Envelope, final bool) {
	s.mu.Lock()
	ex := l.exchanges[e.CorrelationId]
	if ex == nil {
		s.mu.Unlock()
		if e.GetError() != nil {
			s.cfg.Log.Info("session", "unit", l.terms.Unit, "event", "error", "correlation", e.CorrelationId, "code", e.GetError().GetCode(),
				"reached", "nothing awaiting it")
		}
		return
	}
	first := !ex.handed
	ex.handed, ex.accepted = true, ex.accepted || !final
	waiter := ex.waiter
	if final {
		delete(l.exchanges, e.CorrelationId)
	}
	if first && waiter != nil {
		ex.waiter = nil
		waiter <- e
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	attrs := []any{"unit", l.terms.Unit, "event", "answer", "correlation", e.CorrelationId, "reached", "no caller"}
	if ack := e.GetAck(); ack != nil {
		attrs = append(attrs, "outcome", ack.GetOutcome().String(), "line", ack.GetLine())
	}
	if failure := e.GetError(); failure != nil {
		attrs = append(attrs, "code", failure.GetCode())
	}
	s.cfg.Log.Info("session", attrs...)
}

// queue sends an envelope from the Core, filling its header. Lock held.
func (s *Service) queue(l *live, e *pluginv1.Envelope) string {
	l.next++
	e.MessageId, e.SessionId, e.SentAtUnixNano = fmt.Sprintf("c-%d", l.next), l.id, time.Now().UnixNano()
	l.sent[e.MessageId] = true
	if q := e.GetQuery().GetQuestion(); e.GetControl() != nil || q != nil {
		l.exchanges[e.MessageId] = &exchange{instruction: e.GetControl() != nil, chain: q.GetChain(), deadline: q.GetDeadline()}
	}
	select {
	case l.out <- e:
	default:
	}
	return e.MessageId
}

// Send sends an envelope from the Core on an open Session and returns its message identity. The Core
// originates control, questions and errors, and nothing else: a revocation goes by Revoke.
func (s *Service) Send(id string, e *pluginv1.Envelope) (string, error) {
	if e.GetControl() == nil && e.GetQuery().GetQuestion() == nil && e.GetError() == nil {
		return "", &Refused{Code: pluginv1.Code_CODE_SESSION_DIRECTION, Reason: "the Core does not originate this family"}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.open[id]
	if !ok || l.ended {
		return "", errors.New("no such Session is open")
	}
	if err := permitted(l, e); err != nil {
		return "", err
	}
	return s.queue(l, e), nil
}

// Command sends a command on an open Session and hands back the first acknowledgement the unit sends,
// or the context's error when the caller's wait runs out first. The exchange outlives the wait: an
// acknowledgement arriving later is received, and reaches no caller.
func (s *Service) Command(ctx context.Context, id string, c *pluginv1.Control_Command) (*pluginv1.Ack, error) {
	got, err := s.issue(ctx, id, &pluginv1.Envelope{Payload: &pluginv1.Envelope_Control{Control: &pluginv1.Control{Kind: &pluginv1.Control_Command_{Command: c}}}})
	return got.GetAck(), err
}

// Instruct sends a control instruction and waits for the unit's first acknowledgement.
func (s *Service) Instruct(ctx context.Context, id string, c *pluginv1.Control) (*pluginv1.Ack, error) {
	got, err := s.issue(ctx, id, &pluginv1.Envelope{Payload: &pluginv1.Envelope_Control{Control: c}})
	return got.GetAck(), err
}

// Ask sends a question on an open Session and hands back the unit's answer, or the context's error when
// the caller's wait runs out first.
func (s *Service) Ask(ctx context.Context, id string, q *pluginv1.Query_Question) (*pluginv1.Query_Answer, error) {
	got, err := s.issue(ctx, id, &pluginv1.Envelope{Payload: &pluginv1.Envelope_Query{Query: &pluginv1.Query{Kind: &pluginv1.Query_Question_{Question: q}}}})
	return got.GetQuery().GetAnswer(), err
}

// issue sends an instruction or a question and waits for the first answer.
func (s *Service) issue(ctx context.Context, id string, e *pluginv1.Envelope) (*pluginv1.Envelope, error) {
	s.mu.Lock()
	l, ok := s.open[id]
	if !ok || l.ended {
		s.mu.Unlock()
		return nil, errors.New("no such Session is open")
	}
	if err := permitted(l, e); err != nil {
		s.mu.Unlock()
		return nil, err
	}
	waiter := make(chan *pluginv1.Envelope, 1)
	sentAs := s.queue(l, e)
	l.exchanges[sentAs].waiter = waiter
	s.mu.Unlock()
	select {
	case got := <-waiter:
		return got, failedBy(got)
	case <-l.done:
		return nil, errors.New("the Session ended before the unit answered")
	case <-ctx.Done():
		s.mu.Lock()
		if ex := l.exchanges[sentAs]; ex != nil {
			ex.waiter = nil
		}
		s.mu.Unlock()
		// An answer handed over while the wait ran out is still the caller's.
		select {
		case got := <-waiter:
			return got, failedBy(got)
		default:
			return nil, ctx.Err()
		}
	}
}

// failedBy is the unit's failure where its answer was an error, and nil otherwise.
func failedBy(got *pluginv1.Envelope) error {
	if f := got.GetError(); f != nil {
		return &UnitFailed{Code: f.GetCode(), Message: f.GetMessage()}
	}
	return nil
}

// Revoke ends a Session on the Core's authority, naming which of the four triggers it was.
func (s *Service) Revoke(id string, cause pluginv1.SessionMessage_Revoked_Cause, line string) error {
	s.mu.Lock()
	l, ok := s.open[id]
	s.mu.Unlock()
	if !ok {
		return errors.New("no such Session is open")
	}
	s.end(l, "revoked", cause, line)
	return nil
}

// Of is the Session a unit holds now, by its identity, and false where it holds none.
func (s *Service) Of(unitID string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, l := range s.open {
		if l.terms.Unit == unitID && !l.ended {
			return id, true
		}
	}
	return "", false
}

// offer checks an offer in the order the contract gives and records it, or says the first check it failed.
func (s *Service) offer(l *live, o *pluginv1.SessionMessage_StreamOffer) (Offered, pluginv1.Code, string) {
	family, key := o.GetFamily(), o.GetKey()
	f, declared := l.terms.Families[family]
	switch {
	case !declared:
		return Offered{}, pluginv1.Code_CODE_SCOPE_UNDECLARED, fmt.Sprintf("the unit's Plugin declares no family %s", family)
	case l.terms.Scope.Check(scope.Stream, family) != pluginv1.Code_CODE_UNSPECIFIED:
		return Offered{}, pluginv1.Code_CODE_SCOPE_WITHHELD, fmt.Sprintf("the family %s is declared and not granted", family)
	case !gate.KeyOK(key):
		return Offered{}, pluginv1.Code_CODE_STREAM_MEMBER_KEY, fmt.Sprintf("the key %q is not [a-z0-9-], 1 to %d bytes", key, gate.KeyWidth)
	}
	member := Offered{Stream: gate.Member(family, key), Family: family, Key: key, MaxFrame: f.MaxFrame, Label: f.Label}
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, other := range l.offered {
		if other.Family == family {
			count++
		}
	}
	switch {
	case l.offered[member.Stream].Stream != "":
		return Offered{}, pluginv1.Code_CODE_STREAM_MEMBER_OFFERED, fmt.Sprintf("the member %s is already offered", member.Stream)
	case count >= f.Instances:
		return Offered{}, pluginv1.Code_CODE_STREAM_FAMILY_FULL, fmt.Sprintf("the family %s already has its %d members", family, f.Instances)
	case o.GetMaxFrame() > uint64(f.MaxFrame):
		return Offered{}, pluginv1.Code_CODE_STREAM_MEMBER_MAX_FRAME, fmt.Sprintf("the member's largest frame, %d bytes, is above the family's %d", o.GetMaxFrame(), f.MaxFrame)
	case !gate.LabelOK(o.GetLabel()):
		return Offered{}, pluginv1.Code_CODE_STREAM_MEMBER_LABEL, fmt.Sprintf("the label %q is not printable ASCII of at most %d bytes", o.GetLabel(), gate.LabelCeiling)
	}
	if o.GetMaxFrame() > 0 {
		member.MaxFrame = int64(o.GetMaxFrame())
	}
	if o.GetLabel() != "" {
		member.Label = o.GetLabel()
	}
	l.offered[member.Stream] = member
	return member, pluginv1.Code_CODE_UNSPECIFIED, ""
}

// withdrawn ends a member: what carries it first, then the announcement.
func (s *Service) withdrawn(l *live, o Offered, reason string) {
	if s.cfg.Withdrawn != nil {
		s.cfg.Withdrawn(l.terms.Unit, o.Stream)
	}
	s.cfg.Log.Info("session", "unit", l.terms.Unit, "withdrawn", o.Stream, "reason", reason)
	if s.cfg.Publish != nil {
		s.cfg.Publish(event.StreamWithdrawn(l.terms.Unit, l.terms.Incarnation, o.Stream, o.Family, reason))
	}
}

// withdrawAll ends every member a Session held, which ended: in the order of their identities.
func (s *Service) withdrawAll(l *live) {
	s.mu.Lock()
	var all []Offered
	for _, o := range l.offered {
		all = append(all, o)
	}
	l.offered = map[string]Offered{}
	s.mu.Unlock()
	slices.SortFunc(all, func(a, b Offered) int { return strings.Compare(a.Stream, b.Stream) })
	for _, o := range all {
		s.withdrawn(l, o, "session")
	}
}

// Member is a member a unit's open Session has offered, by its stream identifier, and false for any other.
func (s *Service) Member(unitID, stream string) (Offered, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.open {
		if l.terms.Unit == unitID && !l.ended {
			o, ok := l.offered[stream]
			return o, ok
		}
	}
	return Offered{}, false
}

// Offered are the members a unit's open Session has offered, in the order of their identities.
func (s *Service) Offered(unitID string) []Offered {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Offered
	for _, l := range s.open {
		if l.terms.Unit == unitID && !l.ended {
			for _, o := range l.offered {
				out = append(out, o)
			}
		}
	}
	slices.SortFunc(out, func(a, b Offered) int { return strings.Compare(a.Stream, b.Stream) })
	return out
}

// Granted are the streams, commands and queries a unit's open Session was granted at its admission:
// what a channel may address on it. A unit with no Session is granted nothing.
func (s *Service) Granted(unitID string) (streams, commands, queries []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.open {
		if l.terms.Unit == unitID && !l.ended {
			sc := l.terms.Scope
			streams = sc.Granted(scope.Stream)
			// A member offered is addressable where its family was granted.
			for id, o := range l.offered {
				if sc.Check(scope.Stream, o.Family) == pluginv1.Code_CODE_UNSPECIFIED {
					streams = append(streams, id)
				}
			}
			slices.Sort(streams)
			return streams, sc.Granted(scope.Command), sc.Granted(scope.Query)
		}
	}
	return nil, nil, nil
}

// NewChain is a chain's identity: 16 bytes from the host's random source, as 32 lower-case hex digits.
func NewChain() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Outstanding is the chain and the deadline of a question a unit was delivered on its open Session and
// has not answered, named by the question's message identity.
func (s *Service) Outstanding(unitID, messageID string) (chain string, deadline uint64, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.open {
		if l.terms.Unit == unitID && !l.ended {
			if ex := l.exchanges[messageID]; ex != nil && !ex.instruction {
				return ex.chain, ex.deadline, true
			}
			return "", 0, false
		}
	}
	return "", 0, false
}

// UseGranted says whether a unit's open Session was granted a use: the query or stream of the unit its
// need is bound to. A unit with no Session is granted nothing.
func (s *Service) UseGranted(unitID, need, of, id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.open {
		if l.terms.Unit == unitID && !l.ended {
			return l.terms.Scope.Check(scope.Use, scope.UseKey(need, of, id)) == pluginv1.Code_CODE_UNSPECIFIED
		}
	}
	return false
}

// Forget ends a unit's Session because its incarnation ended: the machine has already concluded, and
// nothing is told to it.
func (s *Service) Forget(unitID string) {
	s.mu.Lock()
	var forgotten []*live
	for id, l := range s.open {
		if l.terms.Unit == unitID && !l.ended {
			l.ended = true
			l.timer.Stop()
			delete(s.open, id)
			close(l.done)
			forgotten = append(forgotten, l)
		}
	}
	s.mu.Unlock()
	// The members it offered go with it.
	for _, l := range forgotten {
		s.withdrawAll(l)
	}
}

// end ends a Session once: closed by the unit, or revoked by the Core. A revocation is sent if the
// stream is still there; a withdrawal by decision is told to the machine as one, and the machine is told
// before the stream closes.
func (s *Service) end(l *live, how string, cause pluginv1.SessionMessage_Revoked_Cause, line string) {
	s.mu.Lock()
	if l.ended {
		s.mu.Unlock()
		return
	}
	l.ended = true
	l.timer.Stop()
	delete(s.open, l.id)
	if how == "revoked" && !l.lost {
		l.next++
		e := &pluginv1.Envelope{MessageId: fmt.Sprintf("c-%d", l.next), SessionId: l.id, SentAtUnixNano: time.Now().UnixNano(),
			Payload: &pluginv1.Envelope_Session{Session: &pluginv1.SessionMessage{Kind: &pluginv1.SessionMessage_Revoked_{Revoked: &pluginv1.SessionMessage_Revoked{Cause: cause, Line: line}}}}}
		select {
		case l.out <- e:
		default:
		}
	}
	s.mu.Unlock()
	attrs := []any{"unit", l.terms.Unit, "ended", how}
	if how == "revoked" {
		attrs = append(attrs, "cause", cause.String(), "line", line)
	}
	s.cfg.Log.Info("session", attrs...)
	s.observe(l.terms.Unit, unit.SessionEnded{Withdrawn: how == "revoked" && cause == pluginv1.SessionMessage_Revoked_CAUSE_PLUGIN_DISABLED})
	// A Session that ends withdraws every member it offered.
	s.withdrawAll(l)
	// The stream closes once the machine has concluded, so whoever sees it close sees the conclusion.
	close(l.done)
}

// codeName is a code as it travels: its dotted name.
func codeName(c pluginv1.Code) string {
	value := c.Descriptor().Values().ByNumber(c.Number())
	name, _ := proto.GetExtension(value.Options(), pluginv1.E_Code).(string)
	return name
}
