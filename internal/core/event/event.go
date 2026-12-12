// Package event is what the Core publishes when it observed something or decided something: eight
// fields, the same on every event, with a subject that is a kind and an identity, an actor the Core
// establishes, the Core's own clock, and a severity on one ordered scale.
//
// The Core grades its own conclusions; a unit's report carries the grade the unit declared, and nobody
// restates it. Every type is declared with its class: a level announces that a current value changed,
// and an edge an occurrence that leaves nothing current behind.
package event

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	pluginv1 "github.com/yoke-project/yoke/proto/yoke/plugin/v1"

	"github.com/yoke-project/yoke/internal/core/unit"
)

// Kind is what a subject is: one of six, closed.
type Kind string

const (
	Instance   Kind = "instance"
	Unit       Kind = "unit"
	Plugin     Kind = "plugin"
	Channel    Kind = "channel"
	Document   Kind = "document"
	Connection Kind = "connection"
)

// Subject is what an event is about. A unit's names one of its lives; zero is a life the Core did not
// launch, whose number it does not know.
type Subject struct {
	Kind        Kind
	ID          string
	Incarnation uint64
}

// ActorClass is who caused an event: one of four, closed, and established by the Core.
type ActorClass string

const (
	ByCore     ActorClass = "core"
	ByOperator ActorClass = "operator"
	ByUnit     ActorClass = "unit"
	ByHost     ActorClass = "host"
)

// Actor is who caused an event; an operator's carries the person the surface established.
type Actor struct {
	Class  ActorClass
	Person string
}

// The four anchors of the scale, placed apart so that values can be inserted between them.
const (
	Routine  = 10
	Notable  = 30
	Serious  = 50
	Critical = 70
)

// Class is how an event is recovered: a level by resynchronising, an edge by reading.
type Class string

const (
	Level Class = "level"
	Edge  Class = "edge"
)

// Event is one conclusion the Core reached.
type Event struct {
	// Seq numbers the event within one life of the instance. It is assigned at publication.
	Seq        uint64
	Type       string
	Subject    Subject
	Time       time.Time
	Actor      Actor
	Severity   int
	Occurrence string
	// Cause is the sequence of the event this one follows from, zero where there is none.
	Cause  uint64
	Detail []byte
	// Line is the sentence a unit's report carried for a person, where it wrote one. Both surfaces carry it,
	// and the durable counterpart keeps it as its message; nothing filters on it.
	Line string
}

// declared is every type a producer in this Core emits, with its class and, where the Core grades its
// own conclusion, nothing more: the grading is the constructor's.
var declared = map[string]Class{
	"instance.ready":             Level,
	"instance.stopping":          Level,
	"unit.state.changed":         Level,
	"unit.condition.changed":     Level,
	"unit.occurrence.reported":   Edge,
	"unit.command.issued":        Edge,
	"unit.use.refused":           Edge,
	"unit.question.chained":      Edge,
	"unit.stream.activated":      Level,
	"unit.stream.stopped":        Level,
	"unit.stream.offered":        Level,
	"unit.stream.withdrawn":      Level,
	"document.resolved":          Level,
	"document.rejected":          Edge,
	"connection.opened":          Level,
	"channel.attached":           Level,
	"channel.detached":           Level,
	"channel.suspended":          Level,
	"channel.resumed":            Level,
	"channel.subscription.stale": Level,
	"channel.delivery.failed":    Edge,
	"connection.closed":          Level,
	"plugin.policy.changed":      Level,
}

// InRegistry is the one type whose durable counterpart is not a log entry: a decision about authority,
// kept as the Registry's decision row beside what it changed.
const InRegistry = "plugin.policy.changed"

// occurrenceType is the one type that carries an occurrence.
const occurrenceType = "unit.occurrence.reported"

// ClassOf is the class a type was declared with, and false for a type nobody declared.
func ClassOf(typ string) (Class, bool) {
	c, ok := declared[typ]
	return c, ok
}

// Check refuses an event that does not fit its eight fields, naming the field.
func (e Event) Check() error {
	switch {
	case e.Type == "":
		return fmt.Errorf("an event has a type")
	case !declaredType(e.Type):
		return fmt.Errorf("the type %s is declared by no producer", e.Type)
	case strings.SplitN(e.Type, ".", 2)[0] != string(e.Subject.Kind):
		return fmt.Errorf("the type %s is about a %s, and the subject is a %s", e.Type, strings.SplitN(e.Type, ".", 2)[0], e.Subject.Kind)
	case !slices.Contains([]Kind{Instance, Unit, Plugin, Channel, Document, Connection}, e.Subject.Kind):
		return fmt.Errorf("the subject is of the kind %q, which is none of the six", e.Subject.Kind)
	case e.Subject.ID == "":
		return fmt.Errorf("the subject has an identity")
	case e.Subject.Kind != Unit && e.Subject.Incarnation != 0:
		return fmt.Errorf("the subject is a %s, and only a unit's identity has an incarnation", e.Subject.Kind)
	case !slices.Contains([]ActorClass{ByCore, ByOperator, ByUnit, ByHost}, e.Actor.Class):
		return fmt.Errorf("the actor is of the class %q, which is none of the four", e.Actor.Class)
	case e.Severity < 0 || e.Severity > 99:
		return fmt.Errorf("the severity %d is outside 0–99", e.Severity)
	case e.Time.IsZero():
		return fmt.Errorf("the time is the Core's, and was not taken")
	case e.Type == occurrenceType && e.Occurrence == "":
		return fmt.Errorf("an occurrence reported names its occurrence")
	case e.Type != occurrenceType && e.Occurrence != "":
		return fmt.Errorf("only %s carries an occurrence", occurrenceType)
	}
	return nil
}

func declaredType(typ string) bool {
	_, ok := declared[typ]
	return ok
}

// UnitSubject is a unit's subject, in one of its lives.
func UnitSubject(id string, incarnation uint64) Subject {
	return Subject{Kind: Unit, ID: id, Incarnation: incarnation}
}

// concluded is an event the Core reached on its own, stamped now.
func concluded(typ string, subject Subject, severity int, detail map[string]any) Event {
	e := Event{Type: typ, Subject: subject, Time: time.Now(), Actor: Actor{Class: ByCore}, Severity: severity}
	if detail != nil {
		e.Detail, _ = json.Marshal(detail)
	}
	return e
}

// StateChanged is the Core's conclusion that a unit's life moved between two states; from is empty for a
// life that has just begun. It grades the change by where it went: into Failed serious, into Refused
// notable, and anything else routine.
func StateChanged(unitID string, incarnation uint64, from, to unit.State) Event {
	return StateChangedOf(unitID, "", incarnation, from, to)
}

// SkippedOf is a unit that runs to completion passing straight to Completed, never launched, because its
// `migrates_from` range does not admit the version that last ran — `none` where nothing did. It names no
// incarnation, since none was begun.
func SkippedOf(unitID, migratesFrom, version string) Event {
	return concluded("unit.state.changed", UnitSubject(unitID, 0), Routine,
		map[string]any{"to": unit.Completed, "skipped": map[string]string{"range": migratesFrom, "version": version}})
}

// DeclinedOf is a Plugin unit passing straight to Refused, never launched, because its plugin is disabled.
// It names no incarnation, since none was begun, and carries the plugin as every change of a copy does.
func DeclinedOf(unitID, plugin string) Event {
	return concluded("unit.state.changed", UnitSubject(unitID, 0), Notable,
		map[string]any{"to": unit.Refused, "plugin": plugin, "declined": map[string]string{"reason": "plugin.disabled"}})
}

// StateChangedOf is StateChanged for a unit that is a copy of plugin, which its detail names, so that the
// event carries all three names. A unit of no plugin passes none.
func StateChangedOf(unitID, plugin string, incarnation uint64, from, to unit.State) Event {
	severity := Routine
	switch to {
	case unit.Failed:
		severity = Serious
	case unit.Refused:
		severity = Notable
	}
	detail := map[string]any{"to": to}
	if from != "" {
		detail["from"] = from
	}
	if plugin != "" {
		detail["plugin"] = plugin
	}
	return concluded("unit.state.changed", UnitSubject(unitID, incarnation), severity, detail)
}

// CommandIssued is the edge a command given on the administrative surface leaves: who gave it and its type,
// never its payload, and no outcome.
func CommandIssued(unitID string, incarnation uint64, command string, actor Actor) Event {
	e := concluded("unit.command.issued", UnitSubject(unitID, incarnation), Routine, map[string]any{"command": command})
	e.Actor = actor
	return e
}

// UseRefused is the edge a use refused on a need's channel leaves, on the using unit: the need, the object
// and the code — never a payload.
func UseRefused(unitID string, incarnation uint64, need, of, object, code string) Event {
	return concluded("unit.use.refused", UnitSubject(unitID, incarnation), Notable, map[string]any{"need": need, of: object, "code": code})
}

// QuestionChained is the edge a question caused by another leaves, on the unit asked: the chain, who asked
// and the type — never the payload, never the answer.
func QuestionChained(unitID string, incarnation uint64, chain, asker, query string) Event {
	return concluded("unit.question.chained", UnitSubject(unitID, incarnation), Routine, map[string]any{"chain": chain, "asker": asker, "query": query})
}

// StreamActivated is the Core's conclusion that a stream of a unit's life was activated: its transport
// exists and the unit accepted the activation.
func StreamActivated(unitID string, incarnation uint64, stream string) Event {
	return concluded("unit.stream.activated", UnitSubject(unitID, incarnation), Routine, map[string]any{"stream": stream})
}

// StreamStopped is the Core's conclusion that a stream of a unit's life stopped and its transport went,
// and why: routine where it was asked, notable where the life or its Session took it.
func StreamStopped(unitID string, incarnation uint64, stream, reason string, asked bool) Event {
	severity := Notable
	if asked {
		severity = Routine
	}
	return concluded("unit.stream.stopped", UnitSubject(unitID, incarnation), severity, map[string]any{"stream": stream, "reason": reason})
}

// StreamOffered is the Session's conclusion that a unit offered a member of one of its families: the member
// may now be started. The label is carried where the member has one, and never read.
func StreamOffered(unitID string, incarnation uint64, stream, family, label string) Event {
	d := map[string]any{"stream": stream, "family": family}
	if label != "" {
		d["label"] = label
	}
	return concluded("unit.stream.offered", UnitSubject(unitID, incarnation), Routine, d)
}

// StreamWithdrawn is the Session's conclusion that a member no longer exists: withdrawn by the unit, or by
// its Session ending.
func StreamWithdrawn(unitID string, incarnation uint64, stream, family, reason string) Event {
	return concluded("unit.stream.withdrawn", UnitSubject(unitID, incarnation), Routine, map[string]any{"stream": stream, "family": family, "reason": reason})
}

// InstanceReady is the trunk's conclusion that the instance became observable.
func InstanceReady(name string) Event {
	return concluded("instance.ready", Subject{Kind: Instance, ID: name}, Routine, nil)
}

// InstanceStopping is the trunk's conclusion that the instance began to stop.
func InstanceStopping(name string) Event {
	return concluded("instance.stopping", Subject{Kind: Instance, ID: name}, Routine, nil)
}

// OccurrenceReported is a unit's report of an occurrence in its own domain, as the Core carries it: at
// the grade the unit declared, with the class in its own field and the detail as it arrived, stamped
// when the Core received it.
func OccurrenceReported(unitID string, incarnation uint64, r *pluginv1.Event) Event {
	return Event{Type: occurrenceType, Subject: UnitSubject(unitID, incarnation), Time: time.Now(),
		Actor: Actor{Class: ByUnit}, Severity: int(r.GetSeverity()), Occurrence: r.GetOccurrence(), Detail: r.GetDetail(), Line: r.GetLine()}
}

// ConditionChanged is a unit's report of how well it is, as the Core carries it: at the grade the unit
// reported. from is nil where the unit had not reported before.
func ConditionChanged(unitID string, incarnation uint64, from *int, to int, line string) Event {
	detail := map[string]any{"to": to, "message": line}
	if from != nil {
		detail["from"] = *from
	}
	e := concluded("unit.condition.changed", UnitSubject(unitID, incarnation), to, detail)
	e.Actor, e.Line = Actor{Class: ByUnit}, line
	return e
}

// Unobservable is the Core's conclusion that a unit's backend went quiet: the unit carries the condition
// that it is not currently observable, the one condition the Core grades itself. from is the grade the
// unit had reported, nil where it had not.
func Unobservable(unitID string, incarnation uint64, from *int, line string) Event {
	detail := map[string]any{"to": Notable, "message": line}
	if from != nil {
		detail["from"] = *from
	}
	e := concluded("unit.condition.changed", UnitSubject(unitID, incarnation), Notable, detail)
	e.Line = line
	return e
}

// Observable is the Core's conclusion that a unit's backend returned: the condition is the unit's own
// again, or none where it never reported.
func Observable(unitID string, incarnation uint64, to *unit.Condition) Event {
	detail := map[string]any{"from": Notable}
	if to != nil {
		detail["to"], detail["message"] = to.Grade, to.Line
	}
	e := concluded("unit.condition.changed", UnitSubject(unitID, incarnation), Routine, detail)
	if to != nil {
		e.Line = to.Line
	}
	return e
}

// Names are the types a producer in this Core emits.
func Names() []string {
	names := make([]string, 0, len(declared))
	for name := range declared {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// DocumentResolved is discovery's conclusion that a document it read resolved to something, at a digest.
func DocumentResolved(path, resolved, digest string) Event {
	return concluded("document.resolved", Subject{Kind: Document, ID: path}, Routine, map[string]any{"resolved": resolved, "digest": digest})
}

// DocumentRejected is the Core's conclusion that a document it read is refused, with one finding: its
// code and its place, in the validator's vocabulary.
func DocumentRejected(path, code, place string) Event {
	return concluded("document.rejected", Subject{Kind: Document, ID: path}, Notable, map[string]any{"finding": map[string]string{"code": code, "place": place}})
}

// ConnectionOpened is the administrative surface's conclusion that a connection opened on one of its
// projections, attributed to the operator the channel established.
func ConnectionOpened(id, projection string, actor Actor) Event {
	e := concluded("connection.opened", Subject{Kind: Connection, ID: id}, Routine, map[string]any{"projection": projection})
	e.Actor = actor
	return e
}

// ConnectionClosed is the surface's conclusion that a connection closed, and why: its caller ended it,
// or its transport went.
func ConnectionClosed(id, projection, reason string, actor Actor) Event {
	e := concluded("connection.closed", Subject{Kind: Connection, ID: id}, Routine, map[string]any{"projection": projection, "reason": reason})
	e.Actor = actor
	return e
}

// ChannelAttached is the Core's conclusion that a client attached to a channel: the client the channel
// established, never one it stated.
func ChannelAttached(name, client string) Event {
	return concluded("channel.attached", Subject{Kind: Channel, ID: name}, Routine, map[string]any{"client": client})
}

// ChannelDetached is the Core's conclusion that a client's attachment ended, and why: closed by the
// client, or lost.
func ChannelDetached(name, client, reason string) Event {
	return concluded("channel.detached", Subject{Kind: Channel, ID: name}, Routine, map[string]any{"client": client, "reason": reason})
}

// ChannelSuspended is the Core's conclusion that a channel was suspended, why, by which channel, and what
// it keeps meanwhile.
func ChannelSuspended(name, reason, by, retains string) Event {
	return concluded("channel.suspended", Subject{Kind: Channel, ID: name}, Notable, map[string]any{"reason": reason, "by": by, "retains": retains})
}

// DeliveryFailed is the Core's conclusion that it could not write a stream's data to a client of a channel,
// and released the delivery: the client learns it by its socket closing, and anybody watching learns why.
func DeliveryFailed(channel, unitID, stream, delivery, reason string) Event {
	return concluded("channel.delivery.failed", Subject{Kind: Channel, ID: channel}, Notable,
		map[string]any{"unit": unitID, "stream": stream, "delivery": delivery, "reason": reason})
}

// ChannelResumed is the Core's conclusion that a suspended channel is no longer suspended.
func ChannelResumed(name string) Event {
	return concluded("channel.resumed", Subject{Kind: Channel, ID: name}, Routine, nil)
}

// SubscriptionStale is the Core's conclusion that a channel's confirmed subscription stopped being
// confirmed, and when it last was.
func SubscriptionStale(name string, since time.Time) Event {
	return concluded("channel.subscription.stale", Subject{Kind: Channel, ID: name}, Serious, map[string]any{"since": since})
}

// PolicyChanged is an operator's decision about a plugin's authority, attributed to them: its enablement
// where that changed, and the capabilities granted and withdrawn.
func PolicyChanged(plugin string, actor Actor, enabled *bool, granted, withdrawn []string) Event {
	detail := map[string]any{}
	if enabled != nil {
		detail["enabled"] = *enabled
	}
	if granted != nil {
		detail["granted"] = granted
	}
	if withdrawn != nil {
		detail["withdrawn"] = withdrawn
	}
	e := concluded("plugin.policy.changed", Subject{Kind: Plugin, ID: plugin}, Notable, detail)
	e.Actor = actor
	return e
}

// Filter selects events on four independent axes; an axis left empty selects everything on it.
type Filter struct {
	SubjectKind      Kind
	SubjectID        string
	Floor            int
	Type             string
	TypePrefix       bool
	Occurrence       string
	OccurrencePrefix bool
}

// Selects says whether the event satisfies every axis the filter states. Its detail is never read, so a
// type the filter's owner has never seen is selected on what every event carries.
func (f Filter) Selects(e Event) bool {
	switch {
	case f.SubjectKind != "" && e.Subject.Kind != f.SubjectKind,
		f.SubjectID != "" && e.Subject.ID != f.SubjectID,
		e.Severity < f.Floor,
		f.Type != "" && !named(e.Type, f.Type, f.TypePrefix),
		f.Occurrence != "" && !named(e.Occurrence, f.Occurrence, f.OccurrencePrefix):
		return false
	}
	return true
}

// named says whether a name is the one wanted or, as a prefix, begins with its segments: a prefix reads
// segments and never characters.
func named(name, want string, prefix bool) bool {
	if !prefix {
		return name == want
	}
	return name == want || strings.HasPrefix(name, strings.TrimSuffix(want, ".")+".")
}
