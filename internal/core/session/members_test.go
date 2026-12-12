package session_test

import (
	"slices"
	"testing"
	"time"

	pluginv1 "github.com/yoke-project/yoke/proto/yoke/plugin/v1"

	"github.com/yoke-project/yoke/internal/core/event"
	"github.com/yoke-project/yoke/internal/core/scope"
	"github.com/yoke-project/yoke/internal/core/session"
)

// withFamilies is a Session whose Plugin declares the families camera.video (2 members, 4 MiB, image/jpeg)
// and camera.audio, and is granted camera.video alone.
func withFamilies(t *testing.T, h *harness) *stream {
	t.Helper()
	h.mu.Lock()
	h.families = map[string]session.Family{
		"camera.video": {Instances: 2, MaxFrame: 4 << 20, Label: "image/jpeg"},
		"camera.audio": {Instances: 8, MaxFrame: 1 << 20},
	}
	h.mu.Unlock()
	return openedWith(t, h, scopeOf(scoped(scope.Stream, "camera.video+", "camera.audio")))
}

func offer(family, key string, maxFrame uint64, label string) func(e *pluginv1.Envelope) {
	return func(e *pluginv1.Envelope) {
		e.Payload = &pluginv1.Envelope_Session{Session: &pluginv1.SessionMessage{Kind: &pluginv1.SessionMessage_StreamOffer_{
			StreamOffer: &pluginv1.SessionMessage_StreamOffer{Family: family, Key: key, MaxFrame: maxFrame, Label: label}}}}
	}
}

func withdraw(family, key string) func(e *pluginv1.Envelope) {
	return func(e *pluginv1.Envelope) {
		e.Payload = &pluginv1.Envelope_Session{Session: &pluginv1.SessionMessage{Kind: &pluginv1.SessionMessage_StreamWithdraw_{
			StreamWithdraw: &pluginv1.SessionMessage_StreamWithdraw{Family: family, Key: key}}}}
	}
}

// eventually waits for a condition the Session reaches on its own.
func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); !done(); {
		if time.Now().After(deadline) {
			t.Fatalf("%s did not happen", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func typesOf(events []event.Event) []string {
	var out []string
	for _, e := range events {
		out = append(out, e.Type)
	}
	return out
}

// std: yoke:the-members.01
func TestAnOfferMakesAMemberAndIsAnnounced(t *testing.T) {
	h := newHarness(t)
	st := withFamilies(t, h)
	st.send(t, offer("camera.video", "usb-1-2", 0, ""))
	st.send(t, offer("camera.video", "usb-1-3", 1<<20, "video/h264"))
	eventually(t, "two offers", func() bool { return len(h.svc.Offered("acquire")) == 2 })
	st.quiet(t, 100*time.Millisecond)
	got := h.svc.Offered("acquire")
	want := []session.Offered{
		{Stream: "camera.video.usb-1-2", Family: "camera.video", Key: "usb-1-2", MaxFrame: 4 << 20, Label: "image/jpeg"},
		{Stream: "camera.video.usb-1-3", Family: "camera.video", Key: "usb-1-3", MaxFrame: 1 << 20, Label: "video/h264"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("offered %+v, want %+v", got, want)
	}
	if o, ok := h.svc.Member("acquire", "camera.video.usb-1-3"); !ok || o.Label != "video/h264" {
		t.Errorf("the member reads as %+v, %v", o, ok)
	}
	if streams, _, _ := h.svc.Granted("acquire"); !slices.Contains(streams, "camera.video.usb-1-2") || !slices.Contains(streams, "camera.video") {
		t.Errorf("what a channel may address is %v", streams)
	}
	if got := typesOf(h.publishedEvents()); !slices.Equal(got, []string{"unit.stream.offered", "unit.stream.offered"}) {
		t.Errorf("published %v", got)
	}
	if d := string(h.publishedEvents()[0].Detail); d != `{"family":"camera.video","label":"image/jpeg","stream":"camera.video.usb-1-2"}` {
		t.Errorf("the first offer's detail is %s", d)
	}
}

// std: yoke:the-members.02
func TestAnOfferIsCheckedInOrder(t *testing.T) {
	h := newHarness(t)
	st := withFamilies(t, h)
	st.send(t, offer("camera.video", "usb-1", 0, ""))
	eventually(t, "the first offer", func() bool { return len(h.svc.Offered("acquire")) == 1 })
	for _, c := range []struct {
		send func(*pluginv1.Envelope)
		code string
	}{
		{offer("camera.still", "usb-1", 0, ""), "scope.undeclared"},
		{offer("camera.audio", "mic-1", 0, ""), "scope.withheld"},
		{offer("camera.video", "USB_1", 0, ""), "stream.member.key"},
		{offer("camera.video", "usb-1", 0, ""), "stream.member.offered"},
		{offer("camera.video", "usb-2", 4<<20+1, ""), "stream.member.max_frame"},
		{offer("camera.video", "usb-2", 0, "image\tjpeg"), "stream.member.label"},
		{withdraw("camera.video", "usb-9"), "stream.member.unknown"},
	} {
		id := st.send(t, c.send)
		errorFor(t, st, c.code, id)
	}
	st.send(t, offer("camera.video", "usb-2", 0, ""))
	eventually(t, "the second offer", func() bool { return len(h.svc.Offered("acquire")) == 2 })
	id := st.send(t, offer("camera.video", "usb-3", 0, ""))
	errorFor(t, st, "stream.family.full", id)
	if n := len(h.svc.Offered("acquire")); n != 2 {
		t.Errorf("%d members offered, want 2", n)
	}
}

// std: yoke:the-members.03
func TestAWithdrawalEndsAMember(t *testing.T) {
	h := newHarness(t)
	st := withFamilies(t, h)
	st.send(t, offer("camera.video", "usb-1", 0, ""))
	eventually(t, "the offer", func() bool { return len(h.svc.Offered("acquire")) == 1 })
	st.send(t, withdraw("camera.video", "usb-1"))
	eventually(t, "the withdrawal", func() bool { return len(h.svc.Offered("acquire")) == 0 })
	h.mu.Lock()
	withdrawn := slices.Clone(h.withdrawn)
	h.mu.Unlock()
	if !slices.Equal(withdrawn, []string{"acquire camera.video.usb-1"}) {
		t.Errorf("told of %v", withdrawn)
	}
	events := h.publishedEvents()
	if got := typesOf(events); !slices.Equal(got, []string{"unit.stream.offered", "unit.stream.withdrawn"}) {
		t.Fatalf("published %v", got)
	}
	if d := string(events[1].Detail); d != `{"family":"camera.video","reason":"withdrawn","stream":"camera.video.usb-1"}` {
		t.Errorf("the withdrawal's detail is %s", d)
	}
	_, err := h.svc.Send("sid-1", activate("camera.video.usb-1"))
	refusedWith(t, err, pluginv1.Code_CODE_SCOPE_UNDECLARED, "an activation of a member withdrawn")
}

// std: yoke:the-members.04
func TestTheCoreActivatesAMemberOfAGrantedFamilyOnlyWhileOffered(t *testing.T) {
	h := newHarness(t)
	st := withFamilies(t, h)
	_, err := h.svc.Send("sid-1", activate("camera.video.usb-1"))
	refusedWith(t, err, pluginv1.Code_CODE_SCOPE_UNDECLARED, "an activation of a member not yet offered")
	st.send(t, offer("camera.video", "usb-1", 0, ""))
	eventually(t, "the offer", func() bool { return len(h.svc.Offered("acquire")) == 1 })
	sent(t, h, st, activate("camera.video.usb-1"))
}

// std: yoke:the-members.05
func TestASessionThatEndsWithdrawsEveryMember(t *testing.T) {
	h := newHarness(t)
	st := withFamilies(t, h)
	st.send(t, offer("camera.video", "usb-2", 0, ""))
	st.send(t, offer("camera.video", "usb-1", 0, ""))
	eventually(t, "two offers", func() bool { return len(h.svc.Offered("acquire")) == 2 })
	st.send(t, closing)
	eventually(t, "the withdrawals", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(h.withdrawn) == 2
	})
	h.mu.Lock()
	withdrawn := slices.Clone(h.withdrawn)
	h.mu.Unlock()
	if !slices.Equal(withdrawn, []string{"acquire camera.video.usb-1", "acquire camera.video.usb-2"}) {
		t.Errorf("told of %v", withdrawn)
	}
	var reasons []string
	for _, e := range h.publishedEvents() {
		if e.Type == "unit.stream.withdrawn" {
			reasons = append(reasons, string(e.Detail))
		}
	}
	if len(reasons) != 2 || !slices.ContainsFunc(reasons, func(d string) bool {
		return d == `{"family":"camera.video","reason":"session","stream":"camera.video.usb-1"}`
	}) {
		t.Errorf("the withdrawals were %v", reasons)
	}
	if n := len(h.svc.Offered("acquire")); n != 0 {
		t.Errorf("%d members still offered", n)
	}
}
