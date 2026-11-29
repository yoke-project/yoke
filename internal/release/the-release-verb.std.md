# The release verb

| | |
| --- | --- |
| **Feature** | `yoke`'s `release` verb: run where a release's tag is seen, it publishes what the tags on this commit name into this repository's own ecosystems, and emits one line per publication on standard output in the manifest's fixed shape — what was published and its version, the commit, the digests, where and under which mechanism, the licence and the notices, the day; it reads nothing beyond its own tree |
| **Planning item** | yoke-project/yoke#20 |

## yoke:the-release-verb.01 — a programs tag publishes the module, and emits its line

| Field | Value |
| --- | --- |
| **Cites** | prj_structure/85 §The release record · prj_structure/95 §The release command · prj_structure/40 G1 · prj_structure/40 G3 |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | a repository whose root module is `example.com/yk`, with a commit tagged `v0.1.0`, and a module proxy that serves the tagged tree |
| **Action** | run the verb at that commit, on 2026-09-26 |
| **Expected** | the proxy was asked for `example.com/yk@v0.1.0`; standard output is exactly one line, a JSON object naming `example.com/yk` at `v0.1.0`, the commit, the module's `h1:` digest and the `sha256:` of the zip the proxy served, the proxy as where and the checksum database as the mechanism, `Apache-2.0` with no notices, and `2026-09-26` |

## yoke:the-release-verb.02 — a definitions tag publishes the definitions module, at the version the tag carries

| Field | Value |
| --- | --- |
| **Cites** | prj_structure/85 §The release record · prj_structure/85 §The acts · prj_structure/40 B4 |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the same repository, whose `proto/` is the module `example.com/yk/proto`, with the commit tagged both `v0.1.0` and `proto/v0.2.0` |
| **Action** | run the verb at that commit |
| **Expected** | two lines: the root module at `v0.1.0`, and `example.com/yk/proto` at `v0.2.0` with the digest of the definitions' tree alone |

## yoke:the-release-verb.03 — a proxy serving another tree is refused, and no line is emitted

| Field | Value |
| --- | --- |
| **Cites** | prj_structure/85 §The release record |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the repository tagged `v0.1.0`, and a module proxy serving a digest that is not the tagged tree's |
| **Action** | run the verb at that commit |
| **Expected** | it exits non-zero, saying the digest the proxy serves differs from the tree's; standard output holds no line |

## yoke:the-release-verb.04 — a commit no release tag names publishes nothing, and says so

| Field | Value |
| --- | --- |
| **Cites** | prj_structure/95 §The release command |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the repository with a commit carrying no tag, and a tag that is not a release's, `nightly` |
| **Action** | run the verb at each |
| **Expected** | it exits zero, the proxy is asked nothing, standard output holds no line, and its error stream says in one line that nothing is published from this commit |

## yoke:the-release-verb.05 — the notices the tree states are named on the line

| Field | Value |
| --- | --- |
| **Cites** | prj_structure/85 §The release record · prj_structure/40 E3 |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | the repository tagged `v0.1.0`, with a `NOTICE` beside its licence |
| **Action** | run the verb at that commit |
| **Expected** | the module's line names `NOTICE` among its notices |

## yoke:the-release-verb.06 — a run invoked by one tag publishes what that tag names, and nothing the commit's other tags do

| Field | Value |
| --- | --- |
| **Cites** | prj_structure/95 §Continuous integration · prj_structure/85 §The acts |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | a commit tagged both `v0.1.0` and `proto/v0.2.0` |
| **Action** | run the verb told it was invoked by `proto/v0.2.0`; then by `v0.1.0`; then by `v9.9.9`, which does not name the commit |
| **Expected** | the first publishes the definitions module alone; the second the programs module alone; the third publishes nothing, exits non-zero and names the tag |

## yoke:the-release-verb.07 — a module's line carries the zip the proxy served, beside its h1:

| Field | Value |
| --- | --- |
| **Cites** | prj_structure/85 §The release record · prj_structure/85 §The acts |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | a commit tagged both `v0.1.0` and `proto/v0.2.0`, and a module proxy that serves each tagged tree as a zip of a known sha256; then the same proxy serving the programs module with no zip |
| **Action** | run the verb at that commit; then again against the second proxy |
| **Expected** | each module's line carries two digests, its `h1:` first and `sha256:` of the zip that proxy served second; the second run publishes no line for the programs module, exits non-zero and says the proxy served no zip |

## yoke:the-release-verb.08 — a release not yet made is made with the files

| Field | Value |
| --- | --- |
| **Cites** | prj_structure/85 §The release record · prj_structure/85 §The acts |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | a forge on which the tag `v0.1.0` of `o/yk` has no release, and one file built |
| **Action** | hand the file over to `v0.1.0` |
| **Expected** | the forge was asked for that tag's release in `o/yk`, and told to make it with the file |

## yoke:the-release-verb.09 — a file the release holds with the same bytes is left, and the others handed over

| Field | Value |
| --- | --- |
| **Cites** | prj_structure/85 §The release record |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | a release of `v0.1.0` that holds a source archive of a known `sha256:`; that archive built again with the same bytes, and a template archive it does not hold |
| **Action** | hand both over; then the source archive alone |
| **Expected** | the first uploads the template archive alone, and replaces nothing; the second hands nothing over and succeeds |

## yoke:the-release-verb.10 — a file the release holds with other bytes is refused, and nothing is handed over

| Field | Value |
| --- | --- |
| **Cites** | prj_structure/85 §The release record |
| **Level** | L1 |
| **Method** | test |
| **Not applicable in** | — |
| **Label** | blocking |
| **Precondition** | a release of `v0.1.0` that holds a source archive under a `sha256:` other than the one built now; then the same release stating no digest for it |
| **Action** | hand over a template archive it does not hold and the source archive, in that order, against each |
| **Expected** | each refuses, naming the source archive and saying a published file is not replaced, and hands nothing over, the template archive included |
