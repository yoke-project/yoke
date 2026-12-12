package conformance

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"go.yaml.in/yaml/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	administrativev1 "github.com/yoke-project/yoke/proto/yoke/administrative/v1"
)

// FamilyCases are the plugin contract's cases for the families, the capabilities and the grants, which
// run after the next life of case 6 is admitted, with the cases for streams before the last. The suite drives the deployment through the
// administrative contract, as any client does.
func FamilyCases() []Case {
	cases := []Case{
		{Contract: "plugin", ID: "yoke:plugin.07", Title: "an occurrence outside the granted scope is refused, and the Session goes on",
			Cites:        []string{"specs/50.30", "specs/50.64", "specs/50.105", "arch/50-plugin-surface/06 §Four families, closed", "arch/50-plugin-surface/04 §Revocation"},
			Precondition: "the harness of case 6, admitted and granted nothing",
			Issues:       "`report` of the occurrence its Manifest declares, at 40",
			Requires:     "an observation `refused` with `scope.withheld`, and no end of the Session",
			Run:          occurrenceWithheld},
		{Contract: "plugin", ID: "yoke:plugin.08", Title: "a grant reaches the unit at its next admission",
			Cites:        []string{"specs/50.30", "specs/50.32", "specs/60.33", "arch/50-plugin-surface/03 §The grant is an intersection, computed once"},
			Precondition: "the harness of case 7",
			Issues:       "every capability the Manifest declares granted and the unit restarted, on the administrative surface; then `start` in the life that follows",
			Requires:     "each grant effective at the next admission; the next life accepted without restriction, granted every capability, stream, command and query declared; and the Core seeing that life running, on a subscription to `unit.state.changed`",
			Run:          grantedAtNextLife},
		{Contract: "plugin", ID: "yoke:plugin.09", Title: "the Core's question reaches the unit, and its answer comes back, opaque",
			Cites:        []string{"specs/50.61", "specs/50.69", "specs/60.46", "arch/50-plugin-surface/05 §The eight", "arch/60-administrative-surface/04 §The one operation whose content the Core does not read"},
			Precondition: "the harness of case 8, granted everything",
			Issues:       "a question of the type its Manifest declares, asked of the unit on the administrative surface with some bytes; then `answer` with other bytes",
			Requires:     "an observation `question` of that type carrying the bytes asked; the administrative answer is the bytes answered",
			Run:          questionAnswered},
		{Contract: "plugin", ID: "yoke:plugin.17", Title: "a unit fails the Core's question, and the asker is refused with its code and its message",
			Cites:        []string{"specs/50.61", "specs/50.68", "specs/50.69", "arch/50-plugin-surface/05 §An error answering the Core's message closes the exchange", "arch/60-administrative-surface/07 §This surface's codes"},
			Precondition: "the harness of case 8, granted everything",
			Issues:       "a question of the type its Manifest declares, asked of the unit on the administrative surface; then `fail` of that question, with a code and a message",
			Requires:     "an observation `question` of that type; the asker refused with `unit.failed`, carrying the code and the message the unit gave, well before the wait for an answer runs out",
			Run:          questionFailed},
		{Contract: "plugin", ID: "yoke:plugin.18", Title: "a unit fails the Core's command, and the commander is refused with its code and its message",
			Cites:        []string{"specs/50.61", "specs/50.68", "specs/50.69", "arch/50-plugin-surface/05 §An error answering the Core's message closes the exchange", "arch/60-administrative-surface/07 §This surface's codes"},
			Precondition: "the harness of case 8, granted everything",
			Issues:       "a command of the type its Manifest declares, sent to the unit on the administrative surface; then `fail` of that command, with a code and a message",
			Requires:     "an observation `command` of that type; the commander refused with `unit.failed`, carrying the code and the message the unit gave, well before the wait for an acknowledgement runs out",
			Run:          commandFailed},
		{Contract: "plugin", ID: "yoke:plugin.10", Title: "an occurrence is carried at the author's severity",
			Cites:        []string{"specs/50.64", "specs/50.104", "specs/90.34", "arch/50-plugin-surface/05 §The event family is where a unit declares a severity"},
			Precondition: "the harness of case 8, granted everything, and a subscription to `unit.occurrence.reported` on the administrative surface",
			Issues:       "`report` of the occurrence its Manifest declares, at 70, with a line",
			Requires:     "an event about the unit carrying the occurrence, severity 70 and the unit as its actor",
			Run:          occurrenceCarried},
		{Contract: "plugin", ID: "yoke:plugin.11", Title: "a health report is carried as the unit graded it, and nobody else states a grade",
			Cites:        []string{"specs/50.65", "specs/50.66", "specs/90.34", "arch/50-plugin-surface/05 §What a health report carries", "arch/90-sdks/06 §It may not choose a severity on an author's behalf"},
			Precondition: "the harness of case 8, which has not reported its health, on a beat of one second; a subscription to `unit.condition.changed` on the administrative surface",
			Issues:       "nothing for three beats; then `report-health` at 80, with a line; then nothing for three beats",
			Requires:     "no condition before the report, neither on the subscription nor on the unit's record; then one event about the unit at severity 80, with the unit as its actor, and no other across the three beats that follow; the unit's record carrying the condition at 80, with its line",
			Run:          healthCarried},
	}
	cases = append(cases, StreamCases()...)
	cases = append(cases, MemberCases()...)
	cases = append(cases, UsePluginCases()...)
	return append(cases,
		Case{Contract: "plugin", ID: "yoke:plugin.12", Title: "disabling the plugin revokes the Session, and the process ends",
			Cites:        []string{"specs/50.49", "specs/50.51", "specs/60.29", "specs/90.29", "arch/50-plugin-surface/04 §Revocation"},
			Precondition: "the harness of case 8, its Session open and the stream that tolerates loss still flowing",
			Issues:       "the plugin disabled on the administrative surface",
			Requires:     "the end observed as a revocation, the plugin disabled, and then the harness gone",
			Run:          disabledRevoked})
}

// declared is what the described Manifest declares, as lists of names.
type declared struct {
	ID           string
	Capabilities []string
	Streams      []string
	Commands     []string
	Queries      []string
	Occurrences  []string
}

func (r *Run) declared() declared {
	var m struct {
		ID           string                  `yaml:"id"`
		Capabilities []struct{ Name string } `yaml:"capabilities"`
		Streams      []struct{ ID string }   `yaml:"streams"`
		Commands     []any                   `yaml:"commands"`
		Queries      []any                   `yaml:"queries"`
		Occurrences  []any                   `yaml:"occurrences"`
	}
	yaml.Unmarshal([]byte(r.described), &m)
	d := declared{ID: m.ID}
	for _, c := range m.Capabilities {
		d.Capabilities = append(d.Capabilities, c.Name)
	}
	for _, s := range m.Streams {
		d.Streams = append(d.Streams, s.ID)
	}
	names := func(list []any) []string {
		var out []string
		for _, v := range list {
			switch v := v.(type) {
			case string:
				out = append(out, v)
			case map[string]any:
				if id, ok := v["id"].(string); ok {
					out = append(out, id)
				}
			}
		}
		return out
	}
	d.Commands, d.Queries, d.Occurrences = names(m.Commands), names(m.Queries), names(m.Occurrences)
	return d
}

// Operator is the instance's operator projection, which the suite drives the deployment through.
func (r *Run) Operator() (administrativev1.OperatorClient, error) {
	if r.operator == nil {
		conn, err := grpc.NewClient("unix://"+filepath.Join(r.instance, "operator.sock"), grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			return nil, err
		}
		r.operator = administrativev1.NewOperatorClient(conn)
	}
	return r.operator, nil
}

func request(r *administrativev1.Request) *administrativev1.Request {
	r.Version = 1
	return r
}

// observed waits for an observation of a kind, and returns it with every observation before it.
func observed(h *Harness, kind string, within time.Duration) (Observation, []Observation, bool) {
	var before []Observation
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		o, ok := h.Observe(time.Until(deadline))
		if !ok {
			break
		}
		if o.Kind == kind {
			return o, before, true
		}
		before = append(before, o)
	}
	return Observation{}, before, false
}

// std: yoke:plugin.07
func occurrenceWithheld(r *Run) Outcome {
	h, err := r.Unit()
	if err != nil {
		return Fail("`report`", "the harness of case 6", err.Error())
	}
	d := r.declared()
	if len(d.Occurrences) == 0 {
		return Fail("`report`", "a Manifest declaring an occurrence", r.described)
	}
	res := h.Do("report", map[string]any{"occurrence": d.Occurrences[0], "severity": 40, "line": "withheld"})
	if res.Unrecognised {
		return Absent("report")
	}
	// The refusal may reach the harness before the report's result does.
	withheld := func(o Observation) bool { return o.Kind == "refused" && o.Fields["code"] == "scope.withheld" }
	if i := slices.IndexFunc(res.Before, withheld); i >= 0 {
		if h.Gone(time.Second) {
			return Fail("`report` outside the granted scope", "the Session going on", "the harness gone")
		}
		return Pass()
	}
	o, before, ok := observed(h, "refused", 10*time.Second)
	if !ok || o.Fields["code"] != "scope.withheld" {
		return Fail("`report` outside the granted scope", "an observation `refused` with `scope.withheld`", fmt.Sprintf("%v %v", o, before))
	}
	if h.Gone(time.Second) {
		return Fail("`report` outside the granted scope", "the Session going on", "the harness gone")
	}
	return Pass()
}

// std: yoke:plugin.08
func grantedAtNextLife(r *Run) Outcome {
	h, err := r.Unit()
	if err != nil {
		return Fail("grants", "the harness of case 7", err.Error())
	}
	op, err := r.Operator()
	if err != nil {
		return Fail("grants", "the operator projection", err.Error())
	}
	d := r.declared()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	for _, c := range d.Capabilities {
		resp, err := op.Call(ctx, request(&administrativev1.Request{Operation: &administrativev1.Request_PluginGrant{PluginGrant: &administrativev1.PluginGrant{Plugin: d.ID, Capability: c}}}))
		if err != nil || resp.GetPluginGrant().GetEffective() != administrativev1.Changed_EFFECTIVE_AT_NEXT_ADMISSION {
			return Fail("a grant of "+c, "a change effective at the next admission", fmt.Sprintf("%v %v", resp, err))
		}
	}
	unit := h.Hello().Unit
	if _, err := op.Call(ctx, request(&administrativev1.Request{Operation: &administrativev1.Request_UnitRestart{UnitRestart: &administrativev1.UnitAct{Unit: unit}}})); err != nil {
		return Fail("a restart of "+unit, "the unit restarted", err.Error())
	}
	next, err := r.NextUnit(30 * time.Second)
	if err != nil {
		return Fail("a restart of "+unit, "the next life saying hello", err.Error())
	}
	res := next.Do("start", nil)
	if res.Unrecognised {
		return Absent("start")
	}
	granted, _ := res.Value["granted"].(map[string]any)
	if res.Value["outcome"] != "accepted" ||
		!slices.Equal(sorted(stringList(granted["capabilities"])), sorted(d.Capabilities)) ||
		!slices.Equal(sorted(stringList(granted["streams"])), sorted(d.Streams)) ||
		!slices.Equal(sorted(stringList(granted["commands"])), sorted(d.Commands)) ||
		!slices.Equal(sorted(stringList(granted["queries"])), sorted(d.Queries)) {
		return Fail("`start` in the next life", "an acceptance granting everything declared", fmt.Sprintf("%v %s", res.Value, res.Refusal))
	}
	// The library has sent its OPEN, which the Core may not have read: the life is started once the Core
	// sees it running, and what follows asks it things.
	if err := running(ctx, op, unit); err != nil {
		return Fail("`start` in the next life", "the Core seeing the next life running", err.Error())
	}
	return Pass()
}

// running waits until the Core sees the unit running: in a subscription's snapshot, or in the event
// that follows it. A life that ended is no longer in the snapshot as running, so only a live one counts.
func running(ctx context.Context, op administrativev1.OperatorClient, unit string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	stream, err := op.Watch(ctx, request(&administrativev1.Request{Operation: &administrativev1.Request_Subscribe{Subscribe: &administrativev1.Subscribe{
		Filter: &administrativev1.Filter{Type: "unit.state.changed"}}}}))
	if err != nil {
		return err
	}
	for {
		r, err := stream.Recv()
		if err != nil {
			return err
		}
		for _, rec := range r.GetSubscribe().GetSnapshot().GetRecords() {
			if u := rec.GetUnit(); u.GetDeclared().GetIdentity() == unit && u.GetObserved().GetState() == "Running" {
				return nil
			}
		}
		if e := r.GetSubscribe().GetEvent(); e != nil && e.GetSubject().GetIdentity() == unit {
			var moved struct{ To string }
			if json.Unmarshal(e.GetDetail(), &moved) == nil && moved.To == "Running" {
				return nil
			}
		}
	}
}

// std: yoke:plugin.09
func questionAnswered(r *Run) Outcome {
	h, err := r.Unit()
	if err != nil {
		return Fail("a question", "the harness of case 8", err.Error())
	}
	op, err := r.Operator()
	if err != nil {
		return Fail("a question", "the operator projection", err.Error())
	}
	d := r.declared()
	if len(d.Queries) == 0 {
		return Fail("a question", "a Manifest declaring a query", r.described)
	}
	type answered struct {
		resp *administrativev1.Response
		err  error
	}
	got := make(chan answered, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		resp, err := op.Call(ctx, request(&administrativev1.Request{Operation: &administrativev1.Request_UnitAsk{UnitAsk: &administrativev1.UnitAsk{
			Unit: h.Hello().Unit, Type: d.Queries[0], Question: []byte("how are you")}}}))
		got <- answered{resp, err}
	}()
	q, before, ok := observed(h, "question", 10*time.Second)
	if !ok || q.Fields["type"] != d.Queries[0] || q.Fields["payload"] != "how are you" {
		return Fail("a question of "+d.Queries[0], "an observation `question` carrying the bytes asked", fmt.Sprintf("%v %v", q, before))
	}
	if res := h.Do("answer", map[string]any{"question": q.Fields["id"], "payload": "well"}); res.Unrecognised {
		return Absent("answer")
	}
	select {
	case a := <-got:
		if a.err != nil || string(a.resp.GetUnitAsk().GetAnswer()) != "well" {
			return Fail("`answer`", "the administrative answer carrying the bytes answered", fmt.Sprintf("%v %v", a.resp, a.err))
		}
	case <-time.After(30 * time.Second):
		return Fail("`answer`", "the administrative answer", "none within 30 s")
	}
	return Pass()
}

// failedWith is whether a call was refused as the unit's failure, carrying its code and its message.
func failedWith(err error, code, message string) bool {
	st, ok := status.FromError(err)
	if !ok {
		return false
	}
	for _, d := range st.Details() {
		if r, ok := d.(*administrativev1.Refusal); ok {
			return r.GetCode() == "unit.failed" && r.GetItem() == code && r.GetMessage() == message
		}
	}
	return false
}

// failed asks or commands the unit on the administrative surface, waits for the observation of what
// reached it, has the harness fail it, and requires the caller refused with what the unit said.
func (r *Run) failed(kind string, call func(context.Context, administrativev1.OperatorClient, string, string) error) Outcome {
	h, err := r.Unit()
	if err != nil {
		return Fail("a "+kind, "the harness of case 8", err.Error())
	}
	op, err := r.Operator()
	if err != nil {
		return Fail("a "+kind, "the operator projection", err.Error())
	}
	d := r.declared()
	types := map[string][]string{"question": d.Queries, "command": d.Commands}[kind]
	if len(types) == 0 {
		return Fail("a "+kind, "a Manifest declaring one", r.described)
	}
	got := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		got <- call(ctx, op, h.Hello().Unit, types[0])
	}()
	o, before, ok := observed(h, kind, 10*time.Second)
	if !ok || o.Fields["type"] != types[0] {
		return Fail("a "+kind+" of "+types[0], "an observation `"+kind+"` of that type", fmt.Sprintf("%v %v", o, before))
	}
	const code, message = "conformance.declined", "the suite asked this to fail"
	if res := h.Do("fail", map[string]any{"about": o.Fields["id"], "code": code, "message": message}); res.Unrecognised {
		return Absent("fail")
	} else if res.Refusal != "" {
		return Fail("`fail`", "the failure sent", res.Refusal)
	}
	select {
	case err := <-got:
		if !failedWith(err, code, message) {
			return Fail("`fail`", "the caller refused with `unit.failed`, the unit's code and its message", fmt.Sprint(err))
		}
	case <-time.After(20 * time.Second):
		return Fail("`fail`", "the caller refused", "none within 20 s")
	}
	return Pass()
}

// std: yoke:plugin.17
func questionFailed(r *Run) Outcome {
	return r.failed("question", func(ctx context.Context, op administrativev1.OperatorClient, unit, typ string) error {
		_, err := op.Call(ctx, request(&administrativev1.Request{Operation: &administrativev1.Request_UnitAsk{UnitAsk: &administrativev1.UnitAsk{
			Unit: unit, Type: typ, Question: []byte("fail this")}}}))
		return err
	})
}

// std: yoke:plugin.18
func commandFailed(r *Run) Outcome {
	return r.failed("command", func(ctx context.Context, op administrativev1.OperatorClient, unit, typ string) error {
		_, err := op.Call(ctx, request(&administrativev1.Request{Operation: &administrativev1.Request_UnitCommand{UnitCommand: &administrativev1.UnitCommand{
			Unit: unit, Type: typ}}}))
		return err
	})
}

// subscribed subscribes on the operator projection to one type, and returns the stream once its snapshot
// has arrived.
func (r *Run) subscribed(ctx context.Context, typ string) (administrativev1.Operator_WatchClient, error) {
	op, err := r.Operator()
	if err != nil {
		return nil, err
	}
	stream, err := op.Watch(ctx, request(&administrativev1.Request{Operation: &administrativev1.Request_Subscribe{Subscribe: &administrativev1.Subscribe{
		Filter: &administrativev1.Filter{Type: typ}}}}))
	if err != nil {
		return nil, err
	}
	if _, err := stream.Recv(); err != nil {
		return nil, err
	}
	return stream, nil
}

// eventAbout reads the stream until an event about the unit arrives.
func eventAbout(stream administrativev1.Operator_WatchClient, unit string) (*administrativev1.Event, error) {
	for {
		r, err := stream.Recv()
		if err != nil {
			return nil, err
		}
		if e := r.GetSubscribe().GetEvent(); e != nil && e.GetSubject().GetIdentity() == unit {
			return e, nil
		}
	}
}

// std: yoke:plugin.10
func occurrenceCarried(r *Run) Outcome {
	h, err := r.Unit()
	if err != nil {
		return Fail("`report`", "the harness of case 8", err.Error())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	stream, err := r.subscribed(ctx, "unit.occurrence.reported")
	if err != nil {
		return Fail("`report`", "a subscription on the administrative surface", err.Error())
	}
	d := r.declared()
	if res := h.Do("report", map[string]any{"occurrence": d.Occurrences[0], "severity": 70, "line": "drifting"}); res.Unrecognised {
		return Absent("report")
	} else if res.Refusal != "" {
		return Fail("`report` at 70", "the report accepted", res.Refusal)
	}
	e, err := eventAbout(stream, h.Hello().Unit)
	if err != nil || e.GetOccurrence() != d.Occurrences[0] || e.GetSeverity() != 70 || e.GetActor().GetClass() != "unit" {
		return Fail("`report` at 70", "an event carrying the occurrence at 70, with the unit as its actor", fmt.Sprintf("%v %v", e, err))
	}
	return Pass()
}

// std: yoke:plugin.11
func healthCarried(r *Run) Outcome {
	h, err := r.Unit()
	if err != nil {
		return Fail("`report-health`", "the harness of case 8", err.Error())
	}
	op, err := r.Operator()
	if err != nil {
		return Fail("`report-health`", "the operator projection", err.Error())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	stream, err := r.subscribed(ctx, "unit.condition.changed")
	if err != nil {
		return Fail("`report-health`", "a subscription on the administrative surface", err.Error())
	}
	unit := h.Hello().Unit
	changes := eventsAbout(stream, unit)
	if e, ok := within(changes, 3*Beat); ok {
		return Fail("nothing, for three beats", "no condition before the unit reports one", fmt.Sprintf("%v", e))
	}
	if c, err := conditionOf(ctx, op, unit); err != nil || c != nil {
		return Fail("nothing, for three beats", "a record carrying no condition", fmt.Sprintf("%v %v", c, err))
	}
	if res := h.Do("report-health", map[string]any{"grade": 80, "line": "warm"}); res.Unrecognised {
		return Absent("report-health")
	} else if res.Refusal != "" {
		return Fail("`report-health` at 80", "the report accepted", res.Refusal)
	}
	e, ok := within(changes, 10*time.Second)
	if !ok || e.GetSeverity() != 80 || e.GetActor().GetClass() != "unit" {
		return Fail("`report-health` at 80", "an event at 80, with the unit as its actor", fmt.Sprintf("%v", e))
	}
	if e, ok := within(changes, 3*Beat); ok {
		return Fail("nothing, for three beats after the report", "no other change of condition", fmt.Sprintf("%v", e))
	}
	if c, err := conditionOf(ctx, op, unit); err != nil || c.GetGrade() != 80 || c.GetLine() != "warm" {
		return Fail("`report-health` at 80", "a record carrying the condition at 80, with its line", fmt.Sprintf("%v %v", c, err))
	}
	return Pass()
}

// eventsAbout delivers, until the stream ends, every event about the unit the stream brings.
func eventsAbout(stream administrativev1.Operator_WatchClient, unit string) <-chan *administrativev1.Event {
	out := make(chan *administrativev1.Event, 16)
	go func() {
		defer close(out)
		for {
			e, err := eventAbout(stream, unit)
			if err != nil {
				return
			}
			out <- e
		}
	}()
	return out
}

// within is the next event delivered within a span, if one is.
func within(events <-chan *administrativev1.Event, span time.Duration) (*administrativev1.Event, bool) {
	select {
	case e, ok := <-events:
		return e, ok
	case <-time.After(span):
		return nil, false
	}
}

// conditionOf is the condition a unit's record carries, read on the administrative surface.
func conditionOf(ctx context.Context, op administrativev1.OperatorClient, unit string) (*administrativev1.Condition, error) {
	res, err := op.Call(ctx, request(&administrativev1.Request{Operation: &administrativev1.Request_Read{Read: &administrativev1.Read{Kind: "unit", Identity: unit}}}))
	if err != nil {
		return nil, err
	}
	records := res.GetRead().GetRecords()
	if len(records) != 1 || records[0].GetUnit() == nil {
		return nil, fmt.Errorf("the read answered %v", res)
	}
	return records[0].GetUnit().GetObserved().GetCondition(), nil
}

// std: yoke:plugin.12
func disabledRevoked(r *Run) Outcome {
	h, err := r.Unit()
	if err != nil {
		return Fail("a disable", "the harness of case 8", err.Error())
	}
	op, err := r.Operator()
	if err != nil {
		return Fail("a disable", "the operator projection", err.Error())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	id := r.declared().ID
	if _, err := op.Call(ctx, request(&administrativev1.Request{Operation: &administrativev1.Request_PluginDisable{PluginDisable: &administrativev1.PluginPolicy{Plugin: id}}})); err != nil {
		return Fail("a disable of "+id, "the plugin disabled", err.Error())
	}
	o, before, ok := observed(h, "session-ended", 10*time.Second)
	if !ok || o.Fields["closed"] != false || o.Fields["cause"] != "plugin disabled" {
		return Fail("a disable of "+id, "the end observed as a revocation, the plugin disabled", fmt.Sprintf("%v %v", o, before))
	}
	if !h.Gone(10 * time.Second) {
		return Fail("a disable of "+id, "the harness gone", "still there after 10 s")
	}
	return Pass()
}
