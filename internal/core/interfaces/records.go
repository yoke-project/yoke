package interfaces

import (
	"slices"

	"google.golang.org/protobuf/types/known/timestamppb"

	interfacev1 "github.com/yoke-project/yoke/proto/yoke/interface/v1"

	"github.com/yoke-project/yoke/internal/core/event"
	"github.com/yoke-project/yoke/internal/core/unit"
)

// records are what the channel observes, as they stand: the instance, every unit, and this channel. A
// read, a snapshot and the opening picture are all made of them.
func (s *Surface) records() []*interfacev1.Record {
	var out []*interfacev1.Record
	for _, kind := range observed {
		records, _ := s.recordsOf(kind, "")
		out = append(out, records...)
	}
	return out
}

// unitRecord is one unit as the channel sees it, and on a Plugin unit what the channel may address: the
// objects its plugin was granted.
func (s *Surface) unitRecord(id string) *interfacev1.UnitRecord {
	kind := s.cfg.Units.Kind(id)
	st := s.cfg.Units.Status(id)
	r := &interfacev1.UnitRecord{
		Declared:  &interfacev1.UnitRecord_Declared{Identity: id, Kind: string(kind)},
		Observed:  &interfacev1.UnitRecord_Observed{State: string(st.State), Incarnation: uint64(st.Incarnation)},
		Addressed: &interfacev1.UnitRecord_Addressed{},
	}
	if !st.Since.IsZero() {
		r.Observed.Since = timestamppb.New(st.Since)
	}
	if st.HasCondition {
		r.Observed.Condition = &interfacev1.Condition{Grade: uint32(st.Condition.Grade), Line: st.Condition.Line, Since: timestamppb.New(st.ConditionSince)}
	}
	if s.cfg.Active != nil {
		r.Observed.Streams = s.cfg.Active(id)
	}
	if s.cfg.Sessions != nil {
		for _, o := range s.cfg.Sessions.Offered(id) {
			r.Observed.Offered = append(r.Observed.Offered, &interfacev1.OfferedStream{Stream: o.Stream, Family: o.Family, Label: o.Label})
		}
	}
	if kind == unit.Plugin && s.cfg.Granted != nil {
		r.Addressed.Streams, r.Addressed.Commands, r.Addressed.Queries = s.cfg.Granted(id)
	}
	return r
}

// channelRecord is this channel: as declared, and as it stands.
func (s *Surface) channelRecord() *interfacev1.ChannelRecord {
	ch := s.cfg.Channel
	class := "local"
	if ch.Address != nil && ch.Address.Class != "" {
		class = ch.Address.Class
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	client := ""
	if len(s.clients) > 0 {
		client = s.clients[len(s.clients)-1]
	}
	r := &interfacev1.ChannelRecord{
		Declared: &interfacev1.ChannelRecord_Declared{Name: ch.Name, Projection: ch.Transport, AddressClass: class, Clients: ch.Clients},
		Observed: &interfacev1.ChannelRecord_Observed{Attached: len(s.clients) > 0, Client: client},
	}
	if s.cfg.Arbiter != nil {
		o := r.Observed
		o.Suspended, o.Grade, o.By, o.Reason = s.cfg.Arbiter.State(ch.Name)
	}
	return r
}

// observes says whether the channel sees an event: every unit, the instance, and itself, and nothing
// about plugins, documents, connections or other channels.
func (s *Surface) observes(e event.Event) bool {
	if s.cfg.Arbiter != nil {
		// A channel suspended dark keeps only its own channel state.
		if suspended, grade, _, _ := s.cfg.Arbiter.State(s.cfg.Channel.Name); suspended && grade == "dark" {
			return e.Subject.Kind == event.Channel && e.Subject.ID == s.cfg.Channel.Name
		}
	}
	switch e.Subject.Kind {
	case event.Unit:
		// A need's channel observes the unit bound and nothing else, as it reads it alone.
		return s.cfg.Use == nil || e.Subject.ID == s.cfg.Use.Bound
	case event.Instance:
		return s.cfg.Use == nil
	case event.Channel:
		return e.Subject.ID == s.cfg.Channel.Name
	}
	return false
}

// eventOf is an event as a channel receives it.
func eventOf(e event.Event) *interfacev1.Event {
	return &interfacev1.Event{Seq: e.Seq, Type: e.Type, Time: timestamppb.New(e.Time), Severity: uint32(e.Severity), Occurrence: e.Occurrence,
		Cause: e.Cause, Detail: e.Detail, Line: e.Line, Subject: &interfacev1.Subject{Kind: string(e.Subject.Kind), Identity: e.Subject.ID, Incarnation: e.Subject.Incarnation},
		Actor: &interfacev1.Actor{Class: string(e.Actor.Class), Person: e.Actor.Person}}
}

func (s *Surface) attach(client string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg.Channel.Clients == "single" && len(s.clients) > 0 {
		return false
	}
	s.clients = append(s.clients, client)
	return true
}

func (s *Surface) detach(client string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := slices.Index(s.clients, client); i >= 0 {
		s.clients = slices.Delete(s.clients, i, i+1)
	}
}
