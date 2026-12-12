# A stream's transport, and the two acts on it

| | |
| --- | --- |
| **Feature** | a stream flows because it was told to: the Core creates the stream's transport, chosen by the two declared tolerances, listens on it, and only then activates the stream on the Session; the ordered path carries one data envelope per packet, the framed path a 16-byte header and the payload per datagram; the transport is removed, and `unit.stream.stopped` published, on each of the three routes that end a stream; and `unit.stream.start` and `unit.stream.stop` are served on the administrative surface, with `unit.stream.activated` |
| **Planning item** | yoke-project/yoke#137 |

## yoke:a-streams-transport.01 — the transport is chosen by the two tolerances, created and listened on by the Core

| Field | Value |
| --- | --- |
| **Cites** | specs/00.13 · specs/25.25 · specs/25.30 · specs/50.86 · specs/50.88 · specs/50.92 · arch/50-plugin-surface/07 §A stream flows because it was told to · arch/50-plugin-surface/07 §What the two tolerances select · arch/30-core/04 §A stream's socket is the Core's |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | an instance root, and three streams of one unit: one tolerating nothing, one tolerating loss, one tolerating reorder only |
| **Action** | open each stream's transport |
| **Expected** | each is a socket at `plugins/<unit>/streams/<stream>.sock` the Core listens on: an ordered packet socket for the stream that tolerates nothing, a framed datagram socket for the other two; opening an open stream again is refused; the streams open are listed for the unit |

## yoke:a-streams-transport.02 — the ordered path carries one data envelope per packet, in order, from one connection

| Field | Value |
| --- | --- |
| **Cites** | specs/50.90 · specs/50.91 · arch/50-plugin-surface/07 §No stream travels on the Session · arch/50-plugin-surface/08 §The other transports |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | an open ordered transport |
| **Action** | connect, and send three envelopes each carrying a data message, sequences 1 to 3; connect a second time; send a packet that is not a data envelope |
| **Expected** | the three are read in order, each with its sequence and payload unchanged; the second connection is closed at once and the first is untouched; the packet that is not a data envelope is not delivered and is recorded on the Core's side |

## yoke:a-streams-transport.03 — the framed path reads a 16-byte header and the payload, and a gap is a fault only where loss is not tolerated

| Field | Value |
| --- | --- |
| **Cites** | specs/50.87 · arch/50-plugin-surface/07 §The frame · arch/00-system/05 §The encoding, and the framing |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | two open framed transports, one tolerating loss and one tolerating reorder only |
| **Action** | on each, send frames with sequences 1, 2 and 4, each a little-endian header of sequence and clock followed by a payload; and a datagram shorter than the header |
| **Expected** | every whole frame is read with its sequence, clock and payload unchanged; the gap is recorded as a fault on the stream that does not tolerate loss, and not on the other; the short datagram is not delivered and is recorded |

## yoke:a-streams-transport.04 — each of the three routes that end a stream removes its transport, and says why

| Field | Value |
| --- | --- |
| **Cites** | specs/25.31 · specs/25.32 · specs/50.97 · arch/50-plugin-surface/07 §Three routes end a stream, and the transport goes in all three · arch/45-events/06 §The set |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | open transports of one unit, and a transport of another |
| **Action** | close one stream as asked; then close every stream of the unit because its Session ended; then the other unit's because it exited |
| **Expected** | each socket is gone and a connection to it is refused; one `unit.stream.stopped` is published per stream closed, naming the stream and the reason — `asked` at severity 10, `session ended` and `unit exited` at 30; closing a stream that is not open publishes nothing |

## yoke:a-streams-transport.05 — the Session carries the activation and the instruction that stops a stream, and hands back the acknowledgement

| Field | Value |
| --- | --- |
| **Cites** | specs/50.93 · arch/50-plugin-surface/07 §A stream flows because it was told to · arch/50-plugin-surface/05 §The eight |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | an open Session whose unit is granted one stream and not another |
| **Action** | activate the granted stream with a transport and an address; the unit accepts it; stop it, and the unit says it is done; activate the stream not granted |
| **Expected** | the unit receives an activation carrying the stream, the transport and the address, and then a stop naming the stream; each caller is handed the unit's acknowledgement; the stream not granted is refused with `scope.withheld` and nothing reaches the unit |

## yoke:a-streams-transport.06 — unit.stream.start creates the transport, then activates the stream, and answers

| Field | Value |
| --- | --- |
| **Cites** | specs/60.27 · specs/60.34 · arch/60-administrative-surface/04 §Every operation terminates in the Core · arch/60-administrative-surface/04 §What every answer carries · arch/45-events/06 §The set · arch/60-administrative-surface/07 §The shape is the corpus's |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | a running Plugin unit with a Session, whose Manifest declares two streams of which its plugin was granted one |
| **Action** | `unit.stream.start` for a unit nobody declared, for a stream not declared, for the stream not granted, and for the granted one, twice; then for a unit with no Session |
| **Expected** | `subject.unknown`, `stream.undeclared` naming the stream, `scope.withheld` naming it with a message that does not repeat its code, and `unit.no_session`, each leaving no transport and none of them having created one; the granted stream answers a change effective immediately, previously `stopped`, with one consequence for the unit, after the transport existed and before the answer the unit was handed the activation, `unit.stream.activated` is published naming the stream, and the unit's record lists it; the second start answers that it was previously `activated` and changes nothing |

## yoke:a-streams-transport.07 — unit.stream.stop instructs the unit, then removes the transport

| Field | Value |
| --- | --- |
| **Cites** | specs/60.27 · specs/60.34 · arch/60-administrative-surface/04 §Every operation terminates in the Core · arch/50-plugin-surface/07 §Three routes end a stream, and the transport goes in all three |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | a running Plugin unit with one stream flowing |
| **Action** | `unit.stream.stop` for it, twice |
| **Expected** | the unit is handed the instruction that stops the stream; the answer is a change previously `activated`, and the transport is gone; `unit.stream.stopped` is published with the reason `asked`; the unit's record no longer lists the stream; the second stop answers that it was previously `stopped` and changes nothing |

## yoke:a-streams-transport.08 — through the Core, a stream started flows from the unit and stops

| Field | Value |
| --- | --- |
| **Cites** | specs/50.86 · specs/50.90 · arch/50-plugin-surface/07 §A stream flows because it was told to |
| **Level** | L3 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | `yoke-core` built, with a composition running one unit of a program that registers, opens its Session, reports its health, accepts an activation by connecting to the address it names and sending three data messages, and accepts a stop |
| **Action** | on the operator projection, grant the plugin its stream's capability and restart the unit; then `unit.stream.start` for its stream, and `unit.stream.stop` |
| **Expected** | the start is answered as a change and `unit.stream.activated` is published; the stop is answered, the stream's socket is gone, and the Core's output records the stream stopped as asked, with three data messages read |

## yoke:a-streams-transport.09 — a stream that tolerates loss is carried on the shared ring where the unit's library offers it

| Field | Value |
| --- | --- |
| **Cites** | specs/50.94 · specs/50.97 · specs/50.98 · arch/50-plugin-surface/07 §The shared ring · arch/50-plugin-surface/07 §Objects that are not sockets |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | an instance `bench`, and a unit whose library offers the shared object |
| **Action** | open a stream that tolerates loss, one that tolerates reorder only, and one that tolerates nothing; connect to the first's path as its producer, and publish three frames into the ring it is handed |
| **Expected** | the first is opened on the shared ring, the other two as before — framed and ordered; the producer connects to a packet socket and receives one byte carrying a descriptor that maps for writing, labelled `yoke-bench-acquire-<stream>`; the three frames are delivered in order with their clocks and payloads, as from any transport; where the library offers nothing, the stream that tolerates loss is framed |

## yoke:a-streams-transport.10 — the ring's descriptor goes to one producer, and closing its socket ends the stream

| Field | Value |
| --- | --- |
| **Cites** | specs/25.34 · specs/50.97 · arch/50-plugin-surface/07 §The shared ring · arch/50-plugin-surface/07 §Three routes end a stream, and the transport goes in all three |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | a stream opened on the shared ring, its producer connected |
| **Action** | connect a second time; then stop the stream |
| **Expected** | the second connection is closed with no descriptor; on the stop the producer's connection ends, the path is removed, and the stop is published with its reason |

## yoke:a-streams-transport.11 — through the Core, a stream flows on the ring where the unit's library offers it

| Field | Value |
| --- | --- |
| **Cites** | specs/50.94 · specs/50.98 · arch/50-plugin-surface/07 §The shared ring · arch/50-plugin-surface/08 §The registration exchange |
| **Level** | L3 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | a Core running one Plugin unit whose stream tolerates loss and whose library names the shared object at registration |
| **Action** | grant the stream, start it, let the unit publish three frames into the ring it is handed, and stop it |
| **Expected** | the stream is opened on the shared ring; the stop is as asked, with three frames read; the ring's socket is gone |

## yoke:a-streams-transport.12 — a library that offers the stream socket has its stream carried on one, each message after its length

| Field | Value |
| --- | --- |
| **Cites** | arch/50-plugin-surface/07 §What the two tolerances select · arch/50-plugin-surface/08 §Where the data goes |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | a unit whose library offered the ordered and the framed transports on a stream socket |
| **Action** | a stream that tolerates nothing and one that tolerates loss are opened, and on each the unit writes, after its length as a `u32` little-endian, a message whose payload is 600 KiB — beyond what a host's default send buffer lets a packet carry — and then two small ones |
| **Expected** | each is opened as the ordered or framed transport on a stream socket, the activation names it so, and every message is read whole, in order, with its sequence and clock; a length beyond the bound ends the transport rather than being read |

## yoke:a-streams-transport.13 — a library that offers no stream socket keeps the packet sockets

| Field | Value |
| --- | --- |
| **Cites** | arch/50-plugin-surface/07 §What the two tolerances select |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | a unit whose library offered nothing, as a published library of 0.14 offers nothing but the ring |
| **Action** | a stream that tolerates nothing and one that tolerates loss are opened |
| **Expected** | the first is the packet socket, the second the datagram socket, as before: a Core of this release still serves a library that does not know the stream socket |

## yoke:a-streams-transport.14 — a stream's declared largest frame sizes its ring and bounds its stream socket

| Field | Value |
| --- | --- |
| **Cites** | arch/50-plugin-surface/07 §The shared ring · arch/50-plugin-surface/08 §The figures this document sets |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | a stream that tolerates loss declaring 16 MiB, its library offering the ring; another declaring 4 MiB on the framed stream socket; a third declaring nothing on the same |
| **Action** | the first's ring is read from the descriptor handed to the producer; on the second a message of 3 MiB is written, then on the third |
| **Expected** | the ring holds 8 slots of 16 MiB; the second reads its 3 MiB message whole; the third, bounded at 1 MiB, ends its transport rather than read it |

## yoke:a-streams-transport.15 — the Core reads a ring's frame for a delivery it relays, and for nothing else

| Field | Value |
| --- | --- |
| **Cites** | arch/50-plugin-surface/07 §The shared ring · arch/70-interface-surface/07 §The three delivery paths |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | an instance `bench`, and a stream that tolerates loss open on the shared ring, its one consumer reading the ring itself |
| **Action** | the producer publishes three frames, and the stream is stopped; it is opened again with a consumer the Core relays to beside the first, three frames are published, and it is stopped |
| **Expected** | the first stop counts three frames and none relayed; the relayed consumer is given the second activation's three frames in order, and the second stop counts three frames, three relayed |


## yoke:a-streams-transport.16 — a withdrawn member stops, and its deliveries end rather than wait

| Field | Value |
| --- | --- |
| **Cites** | specs/50.115 · specs/70.62 · arch/50-plugin-surface/07 §A family's members: offered by the unit, started by the Core · arch/70-interface-surface/07 §What ends a delivery |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | a member of a family flowing with a delivery, and a second member offered and never started with one |
| **Action** | both are withdrawn |
| **Expected** | the first's transport is gone and its stop published once, reason `withdrawn`, at severity 10; both deliveries are released, where a stopped stream would have kept them; nothing of the unit is open |

## yoke:a-streams-transport.17 — a stream that stops unwatched stops when it flows with no delivery

| Field | Value |
| --- | --- |
| **Cites** | specs/70.63 · arch/70-interface-surface/07 §A stream that stops when nobody watches · arch/95-reference/01 |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the figure shortened for the test; a delivery of `camera.video.usb-2` kept before it flows |
| **Action** | open `camera.video.usb-1` and `camera.video.usb-2`, both declaring `stops_unwatched`, and `station.spectra`, which does not; wait past the figure; end the delivery, grant another before the figure, wait past it; end it and wait past it again; on a service that tells the Core, open such a stream and wait past the figure |
| **Expected** | only `camera.video.usb-1` stops, reason `unwatched`, at severity 10; the delivery granted again clears the clock and nothing more stops; once it ends for good the member stops, reason `unwatched`; the service that tells the Core tells it the stream and closes nothing itself, so the stop goes on the Session |
