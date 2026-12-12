<!-- Rendered by yoke-conformance from its cases: change the cases, not this file. -->
# The plugin contract, at L2

| | |
| --- | --- |
| **Feature** | the plugin contract, as the conformance suite measures it against a real Core through a family's harness |
| **Planning item** | yoke-project/yoke#19 |

## yoke:plugin.01 — the Manifest a library generates is one the Core reads

| Field | Value |
| --- | --- |
| **Cites** | specs/42.1 · specs/90.36 · specs/90.37 · specs/90.38 · arch/90-sdks/06 §The declaration a plugin library produces |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness, launched by the suite with no deployment around it |
| **Action** | `describe`, then the Manifest written into the Plugin directory of a Core that is started |
| **Expected** | a Manifest; the Core reads it, becomes ready and launches the harness as a unit, which says hello with its unit |

## yoke:plugin.02 — a registration is accepted, withholding by name what is not granted

| Field | Value |
| --- | --- |
| **Cites** | specs/50.24 · specs/50.26 · specs/50.30 · specs/90.9 · arch/50-plugin-surface/03 §Three outcomes |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness the Core launched, its plugin granted nothing |
| **Action** | `start` |
| **Expected** | `accepted with restrictions`, with every capability, stream, command and query the Manifest declares withheld, each named |

## yoke:plugin.03 — a spent token is refused at authentication, once

| Field | Value |
| --- | --- |
| **Cites** | specs/50.23 · specs/90.30 · arch/50-plugin-surface/03 §The stage travels with the refusal |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness of case 2, admitted |
| **Action** | `start` again, with the token it was launched with |
| **Expected** | a refusal `admission.auth.consumed` at `authentication` |

## yoke:plugin.04 — nothing is emitted on a stream the Core has not activated

| Field | Value |
| --- | --- |
| **Cites** | specs/00.14 · specs/90.33 · arch/90-sdks/06 §It may not create a stream's transport |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness of case 2, its Session open and no stream activated |
| **Action** | `emit` on the stream its Manifest declares |
| **Expected** | a refusal `stream.inactive` |

## yoke:plugin.05 — an orderly close ends the Session, and the process with it

| Field | Value |
| --- | --- |
| **Cites** | specs/50.49 · specs/90.29 · specs/50.41 · arch/90-sdks/06 §It may not hide the end of a Session |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness of case 2, its Session open |
| **Action** | `close` |
| **Expected** | the end observed as a close the unit made, and then the harness gone |

## yoke:plugin.06 — the next life is a new process, admitted afresh

| Field | Value |
| --- | --- |
| **Cites** | specs/50.40 · specs/50.41 · specs/50.14 · arch/50-plugin-surface/04 §Identity |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness of case 5, gone |
| **Action** | nothing, until the Core launches the unit again; then `start` |
| **Expected** | a new process saying hello with the same unit, and an acceptance |

## yoke:plugin.07 — an occurrence outside the granted scope is refused, and the Session goes on

| Field | Value |
| --- | --- |
| **Cites** | specs/50.30 · specs/50.64 · specs/50.105 · arch/50-plugin-surface/06 §Four families, closed · arch/50-plugin-surface/04 §Revocation |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness of case 6, admitted and granted nothing |
| **Action** | `report` of the occurrence its Manifest declares, at 40 |
| **Expected** | an observation `refused` with `scope.withheld`, and no end of the Session |

## yoke:plugin.08 — a grant reaches the unit at its next admission

| Field | Value |
| --- | --- |
| **Cites** | specs/50.30 · specs/50.32 · specs/60.33 · arch/50-plugin-surface/03 §The grant is an intersection, computed once |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness of case 7 |
| **Action** | every capability the Manifest declares granted and the unit restarted, on the administrative surface; then `start` in the life that follows |
| **Expected** | each grant effective at the next admission; the next life accepted without restriction, granted every capability, stream, command and query declared; and the Core seeing that life running, on a subscription to `unit.state.changed` |

## yoke:plugin.09 — the Core's question reaches the unit, and its answer comes back, opaque

| Field | Value |
| --- | --- |
| **Cites** | specs/50.61 · specs/50.69 · specs/60.46 · arch/50-plugin-surface/05 §The eight · arch/60-administrative-surface/04 §The one operation whose content the Core does not read |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness of case 8, granted everything |
| **Action** | a question of the type its Manifest declares, asked of the unit on the administrative surface with some bytes; then `answer` with other bytes |
| **Expected** | an observation `question` of that type carrying the bytes asked; the administrative answer is the bytes answered |

## yoke:plugin.17 — a unit fails the Core's question, and the asker is refused with its code and its message

| Field | Value |
| --- | --- |
| **Cites** | specs/50.61 · specs/50.68 · specs/50.69 · arch/50-plugin-surface/05 §An error answering the Core's message closes the exchange · arch/60-administrative-surface/07 §This surface's codes |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness of case 8, granted everything |
| **Action** | a question of the type its Manifest declares, asked of the unit on the administrative surface; then `fail` of that question, with a code and a message |
| **Expected** | an observation `question` of that type; the asker refused with `unit.failed`, carrying the code and the message the unit gave, well before the wait for an answer runs out |

## yoke:plugin.18 — a unit fails the Core's command, and the commander is refused with its code and its message

| Field | Value |
| --- | --- |
| **Cites** | specs/50.61 · specs/50.68 · specs/50.69 · arch/50-plugin-surface/05 §An error answering the Core's message closes the exchange · arch/60-administrative-surface/07 §This surface's codes |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness of case 8, granted everything |
| **Action** | a command of the type its Manifest declares, sent to the unit on the administrative surface; then `fail` of that command, with a code and a message |
| **Expected** | an observation `command` of that type; the commander refused with `unit.failed`, carrying the code and the message the unit gave, well before the wait for an acknowledgement runs out |

## yoke:plugin.10 — an occurrence is carried at the author's severity

| Field | Value |
| --- | --- |
| **Cites** | specs/50.64 · specs/50.104 · specs/90.34 · arch/50-plugin-surface/05 §The event family is where a unit declares a severity |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness of case 8, granted everything, and a subscription to `unit.occurrence.reported` on the administrative surface |
| **Action** | `report` of the occurrence its Manifest declares, at 70, with a line |
| **Expected** | an event about the unit carrying the occurrence, severity 70 and the unit as its actor |

## yoke:plugin.11 — a health report is carried as the unit graded it, and nobody else states a grade

| Field | Value |
| --- | --- |
| **Cites** | specs/50.65 · specs/50.66 · specs/90.34 · arch/50-plugin-surface/05 §What a health report carries · arch/90-sdks/06 §It may not choose a severity on an author's behalf |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness of case 8, which has not reported its health, on a beat of one second; a subscription to `unit.condition.changed` on the administrative surface |
| **Action** | nothing for three beats; then `report-health` at 80, with a line; then nothing for three beats |
| **Expected** | no condition before the report, neither on the subscription nor on the unit's record; then one event about the unit at severity 80, with the unit as its actor, and no other across the three beats that follow; the unit's record carrying the condition at 80, with its line |

## yoke:plugin.13 — a stream is activated on the transport its tolerances select

| Field | Value |
| --- | --- |
| **Cites** | specs/50.86 · specs/90.33 · arch/50-plugin-surface/07 §A stream flows because it was told to · arch/50-plugin-surface/07 §What the two tolerances select · arch/50-plugin-surface/07 §The shared ring |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness of case 8, granted everything; its Manifest declaring a stream that tolerates nothing and one that tolerates loss; the suite attached to the channel `suite` the run composes |
| **Action** | for each of the two streams, `stream.subscribe` and then `stream.start`, on the interface surface |
| **Expected** | for each, a delivery on a per-subscriber socket and an acknowledgement; and an observation `activated` naming the stream, with the transport `ordered` — or `ordered_stream` where the library offered the stream socket — for the one that tolerates nothing, and for the one that tolerates loss `framed`, `framed_stream`, or `shared_object` where the library offered the shared ring |

## yoke:plugin.14 — what is emitted on the ordered transport arrives in order, numbered from 1, unchanged

| Field | Value |
| --- | --- |
| **Cites** | specs/50.86 · specs/50.90 · arch/50-plugin-surface/07 §What every transport keeps · arch/90-sdks/03 §A real Core, and no fixture |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the stream that tolerates nothing, activated in case 13, and the suite reading its delivery |
| **Action** | `emit` on it three times, carrying `one`, `two` and `three` |
| **Expected** | each answered with no refusal; the delivery carrying three frames, of the sequences 1, 2 and 3, with those payloads, in that order |

## yoke:plugin.15 — what is emitted on the framed transport is numbered from 1 with no gap, so a gap would be seen

| Field | Value |
| --- | --- |
| **Cites** | specs/50.90 · arch/50-plugin-surface/07 §The frame · arch/90-sdks/03 §What is outside the suite, and why |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the stream that tolerates loss, activated in case 13, and the suite reading its delivery |
| **Action** | `emit` on it three times, carrying `one`, `two` and `three` |
| **Expected** | each answered with no refusal; the delivery carrying three frames, of the sequences 1, 2 and 3, with those payloads |

## yoke:plugin.16 — a stop is surfaced, and closes the emission

| Field | Value |
| --- | --- |
| **Cites** | specs/90.33 · arch/50-plugin-surface/07 §Three routes end a stream, and the transport goes in all three · arch/90-sdks/06 §It may not create a stream's transport |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the stream that tolerates nothing, flowing |
| **Action** | `stream.stop` of it, on the interface surface; then `emit` on it |
| **Expected** | an acknowledgement; an observation `stopped` naming the stream; then a refusal `stream.inactive` |

## yoke:plugin.19 — the library offers the stream socket, and its streams are activated on it

| Field | Value |
| --- | --- |
| **Cites** | specs/50.86 · arch/50-plugin-surface/07 §What the two tolerances select · arch/50-plugin-surface/08 §Where the data goes |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the two streams case 13 activated |
| **Action** | nothing: the transports case 13 observed are read |
| **Expected** | the stream that tolerates nothing activated on `ordered_stream`, and the one that tolerates loss on `framed_stream` or `shared_object`: a library that offers neither stream socket would leave a frame bounded by its host's socket buffer |

## yoke:plugin.20 — a frame larger than 1 MiB, on a stream that declares it, arrives whole

| Field | Value |
| --- | --- |
| **Cites** | specs/50.86 · arch/50-plugin-surface/02 §The four declared lists · arch/50-plugin-surface/07 §The shared ring |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness's Manifest declaring a stream that tolerates loss with a `max_frame` of at least 2 MiB; the suite subscribed to it, reading a stream socket |
| **Action** | `stream.start` of it; then `emit-sized` on it of 1572864 bytes |
| **Expected** | an observation `activated` naming the stream; the emission answered with no refusal; the delivery carrying one frame of sequence 1 whose payload is 1572864 bytes, byte i being i mod 251 |

## yoke:plugin.23 — two members of a family are offered, started and read apart, each its own sequence

| Field | Value |
| --- | --- |
| **Cites** | specs/42.33 · specs/50.113 · specs/50.116 · specs/70.61 · arch/50-plugin-surface/07 §A family's members: offered by the unit, started by the Core |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness of case 8, granted everything; its Manifest declaring a family of two members that stops unwatched, where the suite names the feature `families`; the suite attached to `suite` |
| **Action** | `offer` of the keys `one`, and `two` with the label `text/plain`; for each member, `stream.subscribe` and `stream.start` on the interface surface; `emit` of `a` on the first, of `b` and `c` on the second |
| **Expected** | each offer answered with no refusal; the unit's record listing both members with their family, the second with its label; for each, an acknowledgement and an observation `activated` naming the member; the first delivery carrying `a` at sequence 1, the second `b` and `c` at 1 and 2 |

## yoke:plugin.24 — an offer of a key twice, past the family's members, or of an unknown withdrawal is refused

| Field | Value |
| --- | --- |
| **Cites** | specs/50.114 · arch/50-plugin-surface/07 §A family's members: offered by the unit, started by the Core · arch/50-plugin-surface/08 §This surface's error codes |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the two members case 23 offered |
| **Action** | `offer` of `one` again; `offer` of `three`; `withdraw` of `nine` |
| **Expected** | `stream.member.offered`, `stream.family.full` and `stream.member.unknown`, each either answering the directive or observed `refused`; the Session going on |

## yoke:plugin.25 — a withdrawal ends the member, and its delivery with it

| Field | Value |
| --- | --- |
| **Cites** | specs/50.115 · specs/70.62 · arch/70-interface-surface/07 §What ends a delivery |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the second member of case 23, flowing to the suite's delivery |
| **Action** | `withdraw` of `two`; then `emit` on it |
| **Expected** | the withdrawal answered with no refusal; the delivery ending; the unit's record no longer listing it; the emission refused `stream.inactive` |

## yoke:plugin.26 — a member may not say a largest frame above its family's

| Field | Value |
| --- | --- |
| **Cites** | specs/50.114 · arch/50-plugin-surface/07 §A family's members: offered by the unit, started by the Core |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | one member of the family offered, of two |
| **Action** | `offer` of `three` with a `max_frame` one byte above the family's |
| **Expected** | `stream.member.max_frame`, answering the directive or observed `refused`; nothing offered |

## yoke:plugin.27 — a member started with no delivery stops unwatched

| Field | Value |
| --- | --- |
| **Cites** | specs/70.63 · arch/70-interface-surface/07 §A stream that stops when nobody watches · arch/95-reference/01 |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the family, which stops unwatched, with one member offered of two |
| **Action** | `offer` of `three`; `stream.start` of it with no subscription; nothing, for the Core's figure and a margin |
| **Expected** | an acknowledgement and an observation `activated`; then, after 10 s and within 20 s, an observation `stopped` naming it; the member still offered |

## yoke:plugin.21 — a question carries who asked, its deadline and its chain, and the unit states none of them

| Field | Value |
| --- | --- |
| **Cites** | specs/50.107 · specs/50.108 · specs/50.110 · arch/50-plugin-surface/10 §The three fields of a question |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness of case 8, its Session open, declaring a query |
| **Action** | a question of the type its Manifest declares, asked of the unit on the administrative surface; then `answer` |
| **Expected** | an observation `question` whose `asker` is `operator:` and a person, whose `deadline` is an instant in milliseconds later than the ask and no more than 31 s after it, and whose `chain` is 32 lower-case hex digits; the answer coming back |

## yoke:plugin.22 — a unit replaces a secret it rewrites, in place, and is not restarted

| Field | Value |
| --- | --- |
| **Cites** | specs/42.30 · specs/80.56 · arch/80-security/06 §A secret the unit rewrites |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness of case 8, declaring the need `secret:token` and `rewrites: [ token ]`, the secret's first value placed in the instance's store, and its path handed to the unit |
| **Action** | `rewrite` of the secret with a new value |
| **Expected** | the secret's file holding the new value, no `value.new` left beside it, and the unit at the incarnation it had before |

## yoke:plugin.12 — disabling the plugin revokes the Session, and the process ends

| Field | Value |
| --- | --- |
| **Cites** | specs/50.49 · specs/50.51 · specs/60.29 · specs/90.29 · arch/50-plugin-surface/04 §Revocation |
| **Level** | L2 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the harness of case 8, its Session open and the stream that tolerates loss still flowing |
| **Action** | the plugin disabled on the administrative surface |
| **Expected** | the end observed as a revocation, the plugin disabled, and then the harness gone |
