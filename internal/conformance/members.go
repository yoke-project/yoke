package conformance

import (
	"fmt"
	"slices"
	"time"

	"go.yaml.in/yaml/v3"

	interfacev1 "github.com/yoke-project/yoke/proto/yoke/interface/v1"
)

// MemberCases are the plugin contract's cases for a family of streams, which run once the streams' cases
// have, the life of case 8 granted everything, and before the cases of a use.
func MemberCases() []Case {
	return []Case{
		{Contract: "plugin", ID: "yoke:plugin.23", Title: "two members of a family are offered, started and read apart, each its own sequence",
			Cites:        []string{"specs/42.33", "specs/50.113", "specs/50.116", "specs/70.61", "arch/50-plugin-surface/07 §A family's members: offered by the unit, started by the Core"},
			Precondition: "the harness of case 8, granted everything; its Manifest declaring a family of two members that stops unwatched, where the suite names the feature `families`; the suite attached to `suite`",
			Issues:       "`offer` of the keys `one`, and `two` with the label `text/plain`; for each member, `stream.subscribe` and `stream.start` on the interface surface; `emit` of `a` on the first, of `b` and `c` on the second",
			Requires:     "each offer answered with no refusal; the unit's record listing both members with their family, the second with its label; for each, an acknowledgement and an observation `activated` naming the member; the first delivery carrying `a` at sequence 1, the second `b` and `c` at 1 and 2",
			Run:          membersReadApart},
		{Contract: "plugin", ID: "yoke:plugin.24", Title: "an offer of a key twice, past the family's members, or of an unknown withdrawal is refused",
			Cites:        []string{"specs/50.114", "arch/50-plugin-surface/07 §A family's members: offered by the unit, started by the Core", "arch/50-plugin-surface/08 §This surface's error codes"},
			Precondition: "the two members case 23 offered",
			Issues:       "`offer` of `one` again; `offer` of `three`; `withdraw` of `nine`",
			Requires:     "`stream.member.offered`, `stream.family.full` and `stream.member.unknown`, each either answering the directive or observed `refused`; the Session going on",
			Run:          offersRefused},
		{Contract: "plugin", ID: "yoke:plugin.25", Title: "a withdrawal ends the member, and its delivery with it",
			Cites:        []string{"specs/50.115", "specs/70.62", "arch/70-interface-surface/07 §What ends a delivery"},
			Precondition: "the second member of case 23, flowing to the suite's delivery",
			Issues:       "`withdraw` of `two`; then `emit` on it",
			Requires:     "the withdrawal answered with no refusal; the delivery ending; the unit's record no longer listing it; the emission refused `stream.inactive`",
			Run:          withdrawalEndsTheMember},
		{Contract: "plugin", ID: "yoke:plugin.26", Title: "a member may not say a largest frame above its family's",
			Cites:        []string{"specs/50.114", "arch/50-plugin-surface/07 §A family's members: offered by the unit, started by the Core"},
			Precondition: "one member of the family offered, of two",
			Issues:       "`offer` of `three` with a `max_frame` one byte above the family's",
			Requires:     "`stream.member.max_frame`, answering the directive or observed `refused`; nothing offered",
			Run:          memberFrameBounded},
		{Contract: "plugin", ID: "yoke:plugin.27", Title: "a member started with no delivery stops unwatched",
			Cites:        []string{"specs/70.63", "arch/70-interface-surface/07 §A stream that stops when nobody watches", "arch/95-reference/01"},
			Precondition: "the family, which stops unwatched, with one member offered of two",
			Issues:       "`offer` of `three`; `stream.start` of it with no subscription; nothing, for the Core's figure and a margin",
			Requires:     "an acknowledgement and an observation `activated`; then, after 10 s and within 20 s, an observation `stopped` naming it; the member still offered",
			Run:          memberStopsUnwatched},
	}
}

// family is the described Manifest's first family: its identifier, its members' ceiling and largest frame.
func (r *Run) family() (id string, instances int, maxFrame int64) {
	var m struct {
		Streams []struct {
			ID             string `yaml:"id"`
			Family         bool   `yaml:"family"`
			Instances      int    `yaml:"instances"`
			MaxFrame       int64  `yaml:"max_frame"`
			StopsUnwatched bool   `yaml:"stops_unwatched"`
		} `yaml:"streams"`
	}
	yaml.Unmarshal([]byte(r.described), &m)
	for _, s := range m.Streams {
		if s.Family && s.StopsUnwatched {
			instances, maxFrame = s.Instances, s.MaxFrame
			if instances == 0 {
				instances = 8
			}
			if maxFrame == 0 {
				maxFrame = 1 << 20
			}
			return s.ID, instances, maxFrame
		}
	}
	return "", 0, 0
}

// offered are the members the unit's record lists, read on the interface surface.
func offered(a *Attachment, unit string) ([]*interfacev1.OfferedStream, error) {
	resp, code, err := a.Call(&interfacev1.Request{Operation: &interfacev1.Request_Read{Read: &interfacev1.Read{Kind: "unit", Identity: unit}}})
	if err != nil || code != "" {
		return nil, fmt.Errorf("%q %v", code, err)
	}
	var out []*interfacev1.OfferedStream
	for _, rec := range resp.GetRead().GetRecords() {
		out = append(out, rec.GetUnit().GetObserved().GetOffered()...)
	}
	return out, nil
}

// refusedAs says whether a directive met the code: answering it, observed `refused` before its answer, or
// observed within the bound after it.
func refusedAs(h *Harness, res Result, code string) (bool, string) {
	if res.Refusal == code {
		return true, ""
	}
	if res.Refusal != "" {
		return false, res.Refusal
	}
	if slices.ContainsFunc(res.Before, func(o Observation) bool { return o.Kind == "refused" && o.Fields["code"] == code }) {
		return true, ""
	}
	o, before, ok := observed(h, "refused", 10*time.Second)
	if ok && o.Fields["code"] == code {
		return true, ""
	}
	return false, fmt.Sprintf("%v %v", o, before)
}

// familyCase is what every case here starts from: the harness of case 8, its family, and the attachment.
func (r *Run) familyCase(directive string) (*Harness, string, *Attachment, *Outcome) {
	h, err := r.Unit()
	if err != nil {
		o := Fail(directive, "the harness of case 8", err.Error())
		return nil, "", nil, &o
	}
	family, instances, _ := r.family()
	if family == "" || instances != 2 {
		o := Fail(directive, "a Manifest declaring a family of two members that stops unwatched", r.described)
		return nil, "", nil, &o
	}
	a, err := r.Attach()
	if err != nil {
		o := Fail("the suite attaching to `suite`", "an attachment", err.Error())
		return nil, "", nil, &o
	}
	return h, family, a, nil
}

// std: yoke:plugin.23
func membersReadApart(r *Run) Outcome {
	h, family, a, failed := r.familyCase("`offer`")
	if failed != nil {
		return *failed
	}
	unit := h.Hello().Unit
	for _, offer := range []map[string]any{{"family": family, "key": "one"}, {"family": family, "key": "two", "label": "text/plain"}} {
		res := h.Do("offer", offer)
		if res.Unrecognised {
			return Absent("offer")
		}
		if res.Refusal != "" || slices.ContainsFunc(res.Before, func(o Observation) bool { return o.Kind == "refused" }) {
			return Fail(fmt.Sprintf("`offer` of %v", offer), "no refusal", fmt.Sprintf("%q %v", res.Refusal, res.Before))
		}
	}
	one, two := family+".one", family+".two"
	var listed []*interfacev1.OfferedStream
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		var err error
		if listed, err = offered(a, unit); err != nil {
			return Fail("`read` of the unit", "its record", err.Error())
		}
		if len(listed) == 2 {
			break
		}
	}
	if len(listed) != 2 || listed[0].GetStream() != one || listed[1].GetStream() != two || listed[0].GetFamily() != family ||
		listed[1].GetFamily() != family || listed[1].GetLabel() != "text/plain" {
		return Fail("`read` of the unit", "both members listed, with their family, the second labelled text/plain", fmt.Sprint(listed))
	}
	for _, member := range []string{one, two} {
		subject := &interfacev1.UnitStream{Unit: unit, Stream: member}
		resp, code, err := a.Call(&interfacev1.Request{Operation: &interfacev1.Request_StreamSubscribe{StreamSubscribe: subject}})
		socket := resp.GetStreamSubscribe().GetSocket()
		if err != nil || code != "" || socket == "" {
			return Fail("`stream.subscribe` of "+member, "a delivery on a per-subscriber socket", fmt.Sprintf("%v %q %v", resp, code, err))
		}
		d, err := readDelivery(socket)
		if err != nil {
			return Fail("`stream.subscribe` of "+member, "a socket the suite reaches", err.Error())
		}
		r.held = append(r.held, func() { d.conn.Close() })
		r.deliveries[member] = d
		if resp, code, err := a.Call(&interfacev1.Request{Operation: &interfacev1.Request_StreamStart{StreamStart: subject}}); err != nil || code != "" {
			return Fail("`stream.start` of "+member, "an acknowledgement", fmt.Sprintf("%v %q %v", resp, code, err))
		}
		if o, before, ok := observed(h, "activated", 10*time.Second); !ok || o.Fields["stream"] != member {
			return Fail("`stream.start` of "+member, "an observation `activated` naming it", fmt.Sprintf("%v %v", o, before))
		}
	}
	for _, e := range []struct{ stream, payload string }{{one, "a"}, {two, "b"}, {two, "c"}} {
		res := h.Do("emit", map[string]any{"stream": e.stream, "payload": e.payload})
		if res.Refusal != "" || res.Lost {
			return Fail("`emit` on "+e.stream, "an answer with no refusal", fmt.Sprintf("%q lost=%v", res.Refusal, res.Lost))
		}
	}
	for member, want := range map[string][]string{one: {"a"}, two: {"b", "c"}} {
		for i, payload := range want {
			f, ok := r.deliveries[member].next(10 * time.Second)
			if !ok || f.Sequence != uint64(i+1) || f.Payload != payload {
				return Fail("`emit` on "+member, fmt.Sprintf("%q at sequence %d", payload, i+1), fmt.Sprintf("%q at %d, arrived=%v", f.Payload, f.Sequence, ok))
			}
		}
	}
	return Pass()
}

// std: yoke:plugin.24
func offersRefused(r *Run) Outcome {
	h, family, _, failed := r.familyCase("`offer`")
	if failed != nil {
		return *failed
	}
	for _, c := range []struct {
		verb string
		key  string
		code string
	}{{"offer", "one", "stream.member.offered"}, {"offer", "three", "stream.family.full"}, {"withdraw", "nine", "stream.member.unknown"}} {
		res := h.Do(c.verb, map[string]any{"family": family, "key": c.key})
		if res.Unrecognised {
			return Absent(c.verb)
		}
		if ok, observed := refusedAs(h, res, c.code); !ok {
			return Fail(fmt.Sprintf("`%s` of %s", c.verb, c.key), "`"+c.code+"`", observed)
		}
	}
	if h.Gone(time.Second) {
		return Fail("the refused offers", "the Session going on", "the harness gone")
	}
	return Pass()
}

// std: yoke:plugin.25
func withdrawalEndsTheMember(r *Run) Outcome {
	h, family, a, failed := r.familyCase("`withdraw`")
	if failed != nil {
		return *failed
	}
	two := family + ".two"
	d := r.deliveries[two]
	if d == nil {
		return Fail("`withdraw` of two", "the delivery case 23 opened", "none")
	}
	res := h.Do("withdraw", map[string]any{"family": family, "key": "two"})
	if res.Unrecognised {
		return Absent("withdraw")
	}
	if res.Refusal != "" {
		return Fail("`withdraw` of two", "no refusal", res.Refusal)
	}
	if f, open := d.next(10 * time.Second); open {
		return Fail("`withdraw` of two", "its delivery ending", fmt.Sprintf("a frame %v, or nothing for 10 s", f))
	}
	listed, err := offered(a, h.Hello().Unit)
	if err != nil || slices.ContainsFunc(listed, func(o *interfacev1.OfferedStream) bool { return o.GetStream() == two }) {
		return Fail("`read` of the unit", "two no longer listed", fmt.Sprint(listed, err))
	}
	if res := h.Do("emit", map[string]any{"stream": two, "payload": "late"}); res.Refusal != "stream.inactive" {
		return Fail("`emit` on "+two, "`stream.inactive`", fmt.Sprintf("%q %v", res.Refusal, res.Value))
	}
	return Pass()
}

// std: yoke:plugin.26
func memberFrameBounded(r *Run) Outcome {
	h, family, a, failed := r.familyCase("`offer`")
	if failed != nil {
		return *failed
	}
	_, _, maxFrame := r.family()
	res := h.Do("offer", map[string]any{"family": family, "key": "three", "max_frame": maxFrame + 1})
	if res.Unrecognised {
		return Absent("offer")
	}
	if ok, observed := refusedAs(h, res, "stream.member.max_frame"); !ok {
		return Fail(fmt.Sprintf("`offer` of three, %d bytes", maxFrame+1), "`stream.member.max_frame`", observed)
	}
	listed, err := offered(a, h.Hello().Unit)
	if err != nil || len(listed) != 1 {
		return Fail("`read` of the unit", "one member listed", fmt.Sprint(listed, err))
	}
	return Pass()
}

// std: yoke:plugin.27
func memberStopsUnwatched(r *Run) Outcome {
	h, family, a, failed := r.familyCase("`offer`")
	if failed != nil {
		return *failed
	}
	three := family + ".three"
	if res := h.Do("offer", map[string]any{"family": family, "key": "three"}); res.Unrecognised {
		return Absent("offer")
	} else if res.Refusal != "" {
		return Fail("`offer` of three", "no refusal", res.Refusal)
	}
	time.Sleep(200 * time.Millisecond)
	subject := &interfacev1.UnitStream{Unit: h.Hello().Unit, Stream: three}
	if resp, code, err := a.Call(&interfacev1.Request{Operation: &interfacev1.Request_StreamStart{StreamStart: subject}}); err != nil || code != "" {
		return Fail("`stream.start` of "+three, "an acknowledgement", fmt.Sprintf("%v %q %v", resp, code, err))
	}
	started := time.Now()
	if o, before, ok := observed(h, "activated", 10*time.Second); !ok || o.Fields["stream"] != three {
		return Fail("`stream.start` of "+three, "an observation `activated` naming it", fmt.Sprintf("%v %v", o, before))
	}
	// A stop of another member a library surfaced earlier is passed over.
	var o Observation
	var before []Observation
	ok := false
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline) && !ok; {
		var seen []Observation
		o, seen, ok = observed(h, "stopped", time.Until(deadline))
		before = append(before, seen...)
		if ok && o.Fields["stream"] != three {
			before, ok = append(before, o), false
		}
	}
	if !ok {
		return Fail("nothing, after `stream.start` of "+three, "an observation `stopped` naming it within 20 s", fmt.Sprintf("%v %v", o, before))
	}
	if after := time.Since(started); after < 9*time.Second {
		return Fail("nothing, after `stream.start` of "+three, "the stop after the Core's 10 s", after.String())
	}
	listed, err := offered(a, h.Hello().Unit)
	if err != nil || !slices.ContainsFunc(listed, func(o *interfacev1.OfferedStream) bool { return o.GetStream() == three }) {
		return Fail("`read` of the unit", "three still offered", fmt.Sprint(listed, err))
	}
	return Pass()
}
