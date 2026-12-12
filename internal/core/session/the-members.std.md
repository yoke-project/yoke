# The members of a family of streams

| | |
| --- | --- |
| **Feature** | a unit offers and withdraws the members of the families its Plugin declares, on its Session: an offer checked in the contract's order and announced, a member in scope by two memberships — its family granted and itself offered — a withdrawal ending it, and a Session that ends withdrawing them all |
| **Planning item** | yoke-project/yoke#525 |

## yoke:the-members.01 — an offer makes a member, and is announced

| Field | Value |
| --- | --- |
| **Cites** | specs/50.113 · specs/50.116 · arch/50-plugin-surface/07 §A family's members: offered by the unit, started by the Core · arch/45-events/06 |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | an open Session whose Plugin declares the family `camera.video`, two members of 4 MiB labelled `image/jpeg`, granted |
| **Action** | the unit offers `usb-1-2` with nothing else, and `usb-1-3` with a largest frame of 1 MiB and the label `video/h264` |
| **Expected** | no answer; both are offered, the first with the family's frame and label, the second with its own; both are addressable beside the family; each is announced `unit.stream.offered`, naming the member, its family and its label |

## yoke:the-members.02 — an offer is checked in order, and refused at the first that fails

| Field | Value |
| --- | --- |
| **Cites** | specs/50.114 · arch/50-plugin-surface/07 §A family's members: offered by the unit, started by the Core · arch/50-plugin-surface/08 §This surface's error codes |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the same Session, with `camera.audio` declared and not granted, and `usb-1` offered |
| **Action** | the unit offers a member of a family not declared, of `camera.audio`, with the key `USB_1`, `usb-1` again, one of 4 MiB and a byte, one labelled with a tab; withdraws `usb-9`; offers `usb-2`, then `usb-3` |
| **Expected** | `scope.undeclared`, `scope.withheld`, `stream.member.key`, `stream.member.offered`, `stream.member.max_frame`, `stream.member.label` and `stream.member.unknown`, each correlated; `usb-2` is offered; `usb-3` is refused `stream.family.full`; two members remain and the Session stays open |

## yoke:the-members.03 — a withdrawal ends a member

| Field | Value |
| --- | --- |
| **Cites** | specs/50.115 · arch/50-plugin-surface/07 §A family's members: offered by the unit, started by the Core |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the same Session, `usb-1` offered |
| **Action** | the unit withdraws it; the Core is asked to activate it |
| **Expected** | the member is gone; whatever carries it is told first, then `unit.stream.withdrawn` is announced with the reason `withdrawn`; the activation is refused `scope.undeclared` |

## yoke:the-members.04 — the Core activates a member only while it is offered

| Field | Value |
| --- | --- |
| **Cites** | specs/50.113 · specs/50.116 · arch/50-plugin-surface/06 §A group expands when the policy is written rather than when it is checked |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the same Session, nothing offered |
| **Action** | the Core is asked to activate `camera.video.usb-1`; the unit offers it; the Core is asked again |
| **Expected** | the first is refused `scope.undeclared` and nothing reaches the unit; the second arrives: a member is in scope by its family granted and itself offered |

## yoke:the-members.05 — a Session that ends withdraws every member

| Field | Value |
| --- | --- |
| **Cites** | specs/50.115 · arch/50-plugin-surface/07 §A family's members: offered by the unit, started by the Core |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the same Session, `usb-2` and `usb-1` offered |
| **Action** | the unit closes its Session |
| **Expected** | both are withdrawn, in the order of their identities, each announced with the reason `session`; nothing remains offered |
