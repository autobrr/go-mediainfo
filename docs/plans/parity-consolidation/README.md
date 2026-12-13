# Parity consolidation plans

This directory coordinates the 24 implementation groups and a separate final review-and-cleanup stage in this parity initiative. It applies to PRs and task briefs that explicitly opt into the initiative. Other contributors and unrelated work have no plan-document requirement.

[PR #259](https://github.com/autobrr/go-mediainfo/pull/259) merged this living plan into main. Maintain it through scoped updates based on current main; do not reopen its merged branch. After a verified implementation merge, reconcile the affected plan. Start another stage only within the owner's explicit authorization and existing scope, dependency, validation and hold requirements. Documentation updates do not authorize starting or merging implementation PRs.

The files own grouping, execution order and acceptance mapping. GitHub issues and their current discussions remain authoritative for scope decisions and live state; native issue dependencies remain the actual blockers. Repository [AGENTS guidance](../../../AGENTS.md), [ADR 0001](../../adr/0001-parity-baseline-and-output-scope.md) and [ADR 0002](../../adr/0002-dvd-parity-reference.md) retain their authority, including the existing deliberate-difference registry. This directory does not create another registry or change output policy.

The approved grouping has 176 distinct closing targets, allocated once across 24 stable plan IDs. Cross-plan contributions use ordinary references until the closing owner's full requirements pass. The original target was 23 new implementation PRs plus existing #252. Plan maintenance and the separate final review-and-cleanup PR sit outside that implementation count. Change a grouping only for a documented scope/dependency/review reason.

## Reading a plan and shared rules

A plan is the **closing owner** of its listed issues: it is responsible for their full accepted requirements before using closing references. Other plans can contribute without closing that issue. Linked issue bodies and current discussions are authoritative; a title may describe a superseded proposal.

Every plan's issue-specific acceptance and exclusions remain required. A shared helper alone does not complete an issue. Follow the [scoped workflow](#scoped-workflow) to record full or partial delivery.

**Required contracts** name interfaces or established behavior that an implementation needs. **Coordination** identifies related work that does not block it. Neither category creates native issue-dependency edges. An **owner hold** is an explicit instruction to pause a particular scope; plans do not remove it. Recheck live dependencies and holds before execution.

An **issue witness** is an original corpus file identified by an issue as evidence of its behavior. The **witness union** is the distinct set of those files across a plan's issues. Shared-behavior **controls** exercise neighboring behavior affected by the change. October inventory IDs start with C; the separate music corpus in [#261](https://github.com/autobrr/go-mediainfo/issues/261) uses MUS IDs. The separate [Matroska AV1 corpus](#matroska-av1-corpus) uses AV1 IDs. Supplementary sample IDs start with S. Derivatives and synthetic fixtures remain separate evidence categories.

A plan record and its linked historical evidence do not claim a new implementation or corpus run. Unimplemented groups record scope only; re-read current discussions before starting. Each plan links the shared validation requirements and adds its specific checks.

## Plan index

Issue links provide live state. Plan files record bounded scope, decisions, dependencies, acceptance, validation and outcomes. Implementation links are evidence, not claims that open work has merged.

| Plan | Closing targets | Implementation |
| --- | --- | --- |
| [01 — Report schema and rendering](plan-01.md) | [#50](https://github.com/autobrr/go-mediainfo/issues/50), [#54](https://github.com/autobrr/go-mediainfo/issues/54), [#102](https://github.com/autobrr/go-mediainfo/issues/102), [#107](https://github.com/autobrr/go-mediainfo/issues/107), [#108](https://github.com/autobrr/go-mediainfo/issues/108), [#114](https://github.com/autobrr/go-mediainfo/issues/114), [#117](https://github.com/autobrr/go-mediainfo/issues/117), [#125](https://github.com/autobrr/go-mediainfo/issues/125), [#136](https://github.com/autobrr/go-mediainfo/issues/136), [#149](https://github.com/autobrr/go-mediainfo/issues/149), [#150](https://github.com/autobrr/go-mediainfo/issues/150), [#156](https://github.com/autobrr/go-mediainfo/issues/156), [#170](https://github.com/autobrr/go-mediainfo/issues/170), [#172](https://github.com/autobrr/go-mediainfo/issues/172), [#207](https://github.com/autobrr/go-mediainfo/issues/207), [#212](https://github.com/autobrr/go-mediainfo/issues/212), [#213](https://github.com/autobrr/go-mediainfo/issues/213), [#218](https://github.com/autobrr/go-mediainfo/issues/218), [#221](https://github.com/autobrr/go-mediainfo/issues/221), [#222](https://github.com/autobrr/go-mediainfo/issues/222), [#224](https://github.com/autobrr/go-mediainfo/issues/224), [#225](https://github.com/autobrr/go-mediainfo/issues/225), [#226](https://github.com/autobrr/go-mediainfo/issues/226), [#227](https://github.com/autobrr/go-mediainfo/issues/227), [#246](https://github.com/autobrr/go-mediainfo/issues/246) | [PR #256](https://github.com/autobrr/go-mediainfo/pull/256) |
| [02 — Tags and titles](plan-02.md) | [#24](https://github.com/autobrr/go-mediainfo/issues/24), [#30](https://github.com/autobrr/go-mediainfo/issues/30), [#106](https://github.com/autobrr/go-mediainfo/issues/106), [#145](https://github.com/autobrr/go-mediainfo/issues/145), [#146](https://github.com/autobrr/go-mediainfo/issues/146), [#147](https://github.com/autobrr/go-mediainfo/issues/147), [#148](https://github.com/autobrr/go-mediainfo/issues/148), [#191](https://github.com/autobrr/go-mediainfo/issues/191), [#231](https://github.com/autobrr/go-mediainfo/issues/231), [#233](https://github.com/autobrr/go-mediainfo/issues/233), [#234](https://github.com/autobrr/go-mediainfo/issues/234), [#235](https://github.com/autobrr/go-mediainfo/issues/235) | [PR #263](https://github.com/autobrr/go-mediainfo/pull/263) |
| [03 — Language normalization](plan-03.md) | [#128](https://github.com/autobrr/go-mediainfo/issues/128), [#129](https://github.com/autobrr/go-mediainfo/issues/129), [#130](https://github.com/autobrr/go-mediainfo/issues/130), [#131](https://github.com/autobrr/go-mediainfo/issues/131), [#132](https://github.com/autobrr/go-mediainfo/issues/132), [#133](https://github.com/autobrr/go-mediainfo/issues/133), [#135](https://github.com/autobrr/go-mediainfo/issues/135) | [PR #266](https://github.com/autobrr/go-mediainfo/pull/266) |
| [04 — Encoder provenance](plan-04.md) | [#49](https://github.com/autobrr/go-mediainfo/issues/49), [#181](https://github.com/autobrr/go-mediainfo/issues/181), [#182](https://github.com/autobrr/go-mediainfo/issues/182), [#183](https://github.com/autobrr/go-mediainfo/issues/183), [#184](https://github.com/autobrr/go-mediainfo/issues/184), [#185](https://github.com/autobrr/go-mediainfo/issues/185), [#186](https://github.com/autobrr/go-mediainfo/issues/186), [#187](https://github.com/autobrr/go-mediainfo/issues/187), [#188](https://github.com/autobrr/go-mediainfo/issues/188), [#189](https://github.com/autobrr/go-mediainfo/issues/189), [#190](https://github.com/autobrr/go-mediainfo/issues/190), [#192](https://github.com/autobrr/go-mediainfo/issues/192), [#193](https://github.com/autobrr/go-mediainfo/issues/193), [#230](https://github.com/autobrr/go-mediainfo/issues/230), [#273](https://github.com/autobrr/go-mediainfo/issues/273) | — |
| [05 — Video geometry](plan-05.md) | [#60](https://github.com/autobrr/go-mediainfo/issues/60), [#84](https://github.com/autobrr/go-mediainfo/issues/84), [#85](https://github.com/autobrr/go-mediainfo/issues/85), [#86](https://github.com/autobrr/go-mediainfo/issues/86), [#87](https://github.com/autobrr/go-mediainfo/issues/87), [#88](https://github.com/autobrr/go-mediainfo/issues/88), [#89](https://github.com/autobrr/go-mediainfo/issues/89), [#90](https://github.com/autobrr/go-mediainfo/issues/90) | — |
| [06 — Colour and HDR](plan-06.md) | [#93](https://github.com/autobrr/go-mediainfo/issues/93), [#94](https://github.com/autobrr/go-mediainfo/issues/94), [#96](https://github.com/autobrr/go-mediainfo/issues/96), [#97](https://github.com/autobrr/go-mediainfo/issues/97), [#99](https://github.com/autobrr/go-mediainfo/issues/99), [#100](https://github.com/autobrr/go-mediainfo/issues/100), [#101](https://github.com/autobrr/go-mediainfo/issues/101), [#267](https://github.com/autobrr/go-mediainfo/issues/267), [#268](https://github.com/autobrr/go-mediainfo/issues/268) | — |
| [07 — AVC HEVC video truth](plan-07.md) | [#52](https://github.com/autobrr/go-mediainfo/issues/52), [#109](https://github.com/autobrr/go-mediainfo/issues/109), [#143](https://github.com/autobrr/go-mediainfo/issues/143), [#154](https://github.com/autobrr/go-mediainfo/issues/154), [#155](https://github.com/autobrr/go-mediainfo/issues/155), [#237](https://github.com/autobrr/go-mediainfo/issues/237), [#238](https://github.com/autobrr/go-mediainfo/issues/238), [#240](https://github.com/autobrr/go-mediainfo/issues/240), [#244](https://github.com/autobrr/go-mediainfo/issues/244) | — |
| [08 — MPEG picture clock state](plan-08.md) | [#91](https://github.com/autobrr/go-mediainfo/issues/91), [#95](https://github.com/autobrr/go-mediainfo/issues/95), [#112](https://github.com/autobrr/go-mediainfo/issues/112), [#120](https://github.com/autobrr/go-mediainfo/issues/120), [#137](https://github.com/autobrr/go-mediainfo/issues/137), [#138](https://github.com/autobrr/go-mediainfo/issues/138), [#139](https://github.com/autobrr/go-mediainfo/issues/139), [#140](https://github.com/autobrr/go-mediainfo/issues/140), [#141](https://github.com/autobrr/go-mediainfo/issues/141), [#142](https://github.com/autobrr/go-mediainfo/issues/142), [#144](https://github.com/autobrr/go-mediainfo/issues/144), [#157](https://github.com/autobrr/go-mediainfo/issues/157), [#173](https://github.com/autobrr/go-mediainfo/issues/173), [#174](https://github.com/autobrr/go-mediainfo/issues/174) | — |
| [09 — Matroska identity and timing](plan-09.md) | [#110](https://github.com/autobrr/go-mediainfo/issues/110), [#122](https://github.com/autobrr/go-mediainfo/issues/122), [#164](https://github.com/autobrr/go-mediainfo/issues/164), [#165](https://github.com/autobrr/go-mediainfo/issues/165), [#169](https://github.com/autobrr/go-mediainfo/issues/169), [#208](https://github.com/autobrr/go-mediainfo/issues/208), [#223](https://github.com/autobrr/go-mediainfo/issues/223), [#228](https://github.com/autobrr/go-mediainfo/issues/228), [#245](https://github.com/autobrr/go-mediainfo/issues/245), [#272](https://github.com/autobrr/go-mediainfo/issues/272) | — |
| [10 — MP4 presentation timing](plan-10.md) | [#58](https://github.com/autobrr/go-mediainfo/issues/58), [#103](https://github.com/autobrr/go-mediainfo/issues/103), [#104](https://github.com/autobrr/go-mediainfo/issues/104), [#105](https://github.com/autobrr/go-mediainfo/issues/105), [#121](https://github.com/autobrr/go-mediainfo/issues/121), [#124](https://github.com/autobrr/go-mediainfo/issues/124), [#127](https://github.com/autobrr/go-mediainfo/issues/127) | — |
| [11 — PS duration and complete counts](plan-11.md) | [#118](https://github.com/autobrr/go-mediainfo/issues/118), [#119](https://github.com/autobrr/go-mediainfo/issues/119), [#239](https://github.com/autobrr/go-mediainfo/issues/239) | — |
| [12 — DVD identity and retained facts](plan-12.md) | [#111](https://github.com/autobrr/go-mediainfo/issues/111), [#126](https://github.com/autobrr/go-mediainfo/issues/126), [#134](https://github.com/autobrr/go-mediainfo/issues/134), [#204](https://github.com/autobrr/go-mediainfo/issues/204), [#206](https://github.com/autobrr/go-mediainfo/issues/206), [#214](https://github.com/autobrr/go-mediainfo/issues/214), [#216](https://github.com/autobrr/go-mediainfo/issues/216) | — |
| [13 — Caption discovery and identity](plan-13.md) | [#179](https://github.com/autobrr/go-mediainfo/issues/179), [#201](https://github.com/autobrr/go-mediainfo/issues/201), [#202](https://github.com/autobrr/go-mediainfo/issues/202), [#203](https://github.com/autobrr/go-mediainfo/issues/203), [#210](https://github.com/autobrr/go-mediainfo/issues/210), [#215](https://github.com/autobrr/go-mediainfo/issues/215) | — |
| [14 — MP4 Other and chapter graph](plan-14.md) | [#176](https://github.com/autobrr/go-mediainfo/issues/176), [#205](https://github.com/autobrr/go-mediainfo/issues/205), [#209](https://github.com/autobrr/go-mediainfo/issues/209), [#217](https://github.com/autobrr/go-mediainfo/issues/217), [#219](https://github.com/autobrr/go-mediainfo/issues/219), [#220](https://github.com/autobrr/go-mediainfo/issues/220) | — |
| [15 — MP4 codec sample entries](plan-15.md) | [#92](https://github.com/autobrr/go-mediainfo/issues/92), [#98](https://github.com/autobrr/go-mediainfo/issues/98), [#113](https://github.com/autobrr/go-mediainfo/issues/113), [#123](https://github.com/autobrr/go-mediainfo/issues/123), [#161](https://github.com/autobrr/go-mediainfo/issues/161), [#162](https://github.com/autobrr/go-mediainfo/issues/162) | — |
| [16 — AVI and MPEG audio integration](plan-16.md) | [#159](https://github.com/autobrr/go-mediainfo/issues/159), [#166](https://github.com/autobrr/go-mediainfo/issues/166), [#178](https://github.com/autobrr/go-mediainfo/issues/178) | — |
| [17 — AC3 semantic projection](plan-17.md) | [#53](https://github.com/autobrr/go-mediainfo/issues/53), [#160](https://github.com/autobrr/go-mediainfo/issues/160), [#194](https://github.com/autobrr/go-mediainfo/issues/194), [#195](https://github.com/autobrr/go-mediainfo/issues/195), [#196](https://github.com/autobrr/go-mediainfo/issues/196), [#197](https://github.com/autobrr/go-mediainfo/issues/197), [#198](https://github.com/autobrr/go-mediainfo/issues/198), [#199](https://github.com/autobrr/go-mediainfo/issues/199), [#243](https://github.com/autobrr/go-mediainfo/issues/243) | — |
| [18 — Audio layout evidence and FLAC cadence](plan-18.md) | [#56](https://github.com/autobrr/go-mediainfo/issues/56), [#57](https://github.com/autobrr/go-mediainfo/issues/57), [#115](https://github.com/autobrr/go-mediainfo/issues/115), [#251](https://github.com/autobrr/go-mediainfo/issues/251), [#269](https://github.com/autobrr/go-mediainfo/issues/269), [#270](https://github.com/autobrr/go-mediainfo/issues/270) | — |
| [19 — Relative delay pipeline](plan-19.md) | [#171](https://github.com/autobrr/go-mediainfo/issues/171), [#175](https://github.com/autobrr/go-mediainfo/issues/175), [#177](https://github.com/autobrr/go-mediainfo/issues/177), [#180](https://github.com/autobrr/go-mediainfo/issues/180) | — |
| [20 — Format settings and Vorbis setup](plan-20.md) | [#151](https://github.com/autobrr/go-mediainfo/issues/151), [#152](https://github.com/autobrr/go-mediainfo/issues/152), [#153](https://github.com/autobrr/go-mediainfo/issues/153) | — |
| [21 — MP4 brands and conformance](plan-21.md) | [#163](https://github.com/autobrr/go-mediainfo/issues/163), [#167](https://github.com/autobrr/go-mediainfo/issues/167), [#232](https://github.com/autobrr/go-mediainfo/issues/232) | — |
| [22 — AVC picture analysis](plan-22.md) | [#158](https://github.com/autobrr/go-mediainfo/issues/158), [#236](https://github.com/autobrr/go-mediainfo/issues/236) | — |
| [23 — AVI Type-1 DV demultiplexing](plan-23.md) | [#211](https://github.com/autobrr/go-mediainfo/issues/211) | — |
| [24 — DVD IFO final file-size presentation](plan-24.md) | [#250](https://github.com/autobrr/go-mediainfo/issues/250) | [PR #252](https://github.com/autobrr/go-mediainfo/pull/252) |

After all 24 groups are implemented, the [final follow-up review and repository cleanup](final-review-and-cleanup.md) is a separate PR with its own full-corpus gate. It is not another numbered implementation plan.

## Execution order and dependencies

Implement one plan at a time. A shared contract can be established before a consumer's final integration; coordination is not an instruction to wait for every related plan to merge. Before starting, re-read the affected issues, owner holds, current main, existing work and native blockers. Resolve an apparent conflict on the relevant issue rather than silently removing a dependency or broadening acceptance.

The working sequence preserves the approved contract order:

1. Reuse [Plan 24's existing #252 result](plan-24.md); reuse [Plan 01's merged #256 field/alias/visibility contract](plan-01.md), preserving its documented limits and the merged #260 producer-order follow-up in [PR #262](https://github.com/autobrr/go-mediainfo/pull/262). The linked PRs provide current state.
2. Work through the foundational families sequentially: [02 metadata](plan-02.md), [03 language](plan-03.md), [04 encoder](plan-04.md), [05 geometry](plan-05.md), [06 colour/HDR](plan-06.md), [18 audio layouts and FLAC](plan-18.md), [21 brands/conformance](plan-21.md).
3. Establish [10 source/rate/timing](plan-10.md) before [09 Matroska timing](plan-09.md). Complete [08 MPEG state](plan-08.md) and [07 AVC/HEVC facts](plan-07.md) after their geometry/colour/encoder contracts, then [17 AC-3](plan-17.md) and [20 format settings](plan-20.md).
4. Build [19 relative delay](plan-19.md), [12 DVD identity](plan-12.md), [16 AVI/MPEG audio](plan-16.md) and [22 AVC picture analysis](plan-22.md) on those contracts. Then integrate [13 captions](plan-13.md), [14 Other/timecode/chapters](plan-14.md) and [15 codec sample entries](plan-15.md) using the required timing, addressing and framing interfaces.
5. Finish [11 PS counts/reset duration](plan-11.md) and [23 Type-1 DV](plan-23.md). Verify cross-plan closure, especially #58, #60 and #141, and retain the completed plan records.
6. Once all existing plans are implemented, prepare the separate [final follow-up review-and-cleanup PR](final-review-and-cleanup.md). Perform cumulative review and fresh Go base/candidate runs on every available original in all three corpora before accepting its cleanup gate.

The initiative retains the maximum of two open Audionut PRs, including drafts. Recheck capacity before publication; preserve already-open work and prepare locally when full. A slot becoming available does not authorize unrelated implementation. Finish the active plan's implementation, required validation and substantive review batch before starting another plan. Publication does not authorize merge, automatic merge or release.

The native #53 → #52 blocker is still recorded even though [the design discussion](https://github.com/autobrr/go-mediainfo/issues/53#issuecomment-6522588788) says the shared pattern is resolved. Plan 17 records both facts; do not mistake a design resolution for removal of the live edge.

## Scoped workflow

For this initiative's PRs and task briefs:

1. Reference the relevant stable plan file and the current issue discussions. Link the exact plan revision followed with a commit-pinned permalink; identify proposed changes as unmerged until verified in main.
2. State the full or partial acceptance delivered per issue. Use closing syntax only when the closing owner's complete accepted scope and cross-plan contributions pass. #58 stays partial until Plans 01/03/10 are integrated; shared infrastructure is not closure.
3. Record the tested candidate/base revisions, sanitized evidence, coverage and limits. Keep earlier tested revisions separate from final-delta checks. A merge outcome is not a release.
4. Update the affected plan alongside implementation where practical. Record new evidence, justified scope/dependency revisions and the canonical issue decision that supports each consequential change. Raise ambiguous criteria as a decision rather than quietly changing them.
5. After verified merge, add a concise outcome and implementation link to that plan. Keep completed records until the separate final follow-up PR completes its review, fresh full-corpus gate and cleanup. Keep this index mostly navigation; issue/PR state is not maintained as a second detailed ledger.

Use stable filenames and IDs. Update the existing file and its concise history rather than accumulating separate numbered revision files. Git history preserves revisions. If an issue moves between groups, update both plans and the index together, retaining one closing owner and an explanation. Evidence-only contributions to another plan use ordinary links.

## Matroska AV1 corpus

The separate Matroska AV1 inventory has three original inputs, AV1-001 through AV1-003. It extends targeted validation and the merge-ready and final gates. The October and music inventories and their frozen outputs retain their existing membership and provenance.

| Original | Targeted evidence |
| --- | --- |
| AV1-001 | HDR10 and Dolby Vision, chroma position, multichannel Opus, subtitle percentages and raw Writing application |
| AV1-002 | HDR10, Dolby Vision and HDR10+ together, chroma position and E-AC-3 mix metadata |
| AV1-003 | Static HDR10, chroma position, multichannel Opus and DTS:X supplemental layout |

The private corpus manifest records stable IDs, SHA-256 identities and the media and capture locations. It has frozen friendly text, raw text, raw JSON and raw XML from verified official v23.04 and v26.10 for all three originals. Use v23.04 as the non-DVD baseline. Use v26.10 to confirm newer facts and any explicitly approved scoped corrections. Preserve each reference separately. Use the sample IDs and sanitized observations in public evidence.

## Validation and evidence

Follow the current [AGENTS guidance](../../../AGENTS.md#parity-harness), [ADR 0001](../../adr/0001-parity-baseline-and-output-scope.md), [ADR 0002](../../adr/0002-dvd-parity-reference.md) and accepted issue-specific criteria. These own reference selection, correct measured facts, compatible output and protected differences. Explain any AGENTS/ADR change or why the active diff needs none.

For corpus work in this initiative, follow the owner-approved [#81 corpus-validation policy](https://github.com/autobrr/go-mediainfo/issues/81#issuecomment-6909285169). It governs the checks below, replacing the historical #65 pattern-count gate without requiring a pattern-report rebuild. Apply evidence checks to the PR's accepted changes and affected behavior; this section creates no requirement for unrelated contributor work.

- While an implementation PR is open, compare its issue witnesses and shared-behavior controls from the October, [#261 music](https://github.com/autobrr/go-mediainfo/issues/261) and [Matroska AV1](#matroska-av1-corpus) corpora against saved official outputs where relevant. Recheck affected files after review fixes that change output.
- At the merge-ready head, freshly run both the Go base and candidate on every available original in all three corpora. List each changed file outside the witnesses with a one-line reason; an unexplained change blocks acceptance. Keep inventories and results separate without reducing their counts.
- Reuse frozen official outputs with verified reference identity and compatible options. Recapture affected files only when the reference binary, version or command options change. If saved DVD witness captures used `--File_TestContinuousFileNames=0`, recapture those witnesses once with v26.10 and the current options. Unknown capture options remain an explicit evidence gap until verified.
- Every selected file gets text, raw text, raw JSON and raw XML, including the base/candidate corpus captures. Check HTML, CSV or OLDXML when the PR changes the corresponding rendering behavior. Keep actual argv and normalization explicit; output names alone do not establish equivalent modes.
- For PR work on any plan in this initiative, include the [repository golden samples](#repository-golden-samples) in both targeted and merge-ready corpus checks.

**For every new run, use the current applicable [AGENTS command options](../../../AGENTS.md#parity-harness), including `--ParseSpeed=0.5` for official captures. Do not pass `--File_TestContinuousFileNames=0`; retain the normal DVD title-set joining behavior.** Record these options for base, candidate and any official recapture.

The 12-configuration Plan 01 comparison used TEXT, JSON, XML, OLDXML, HTML and CSV in normal/raw modes with `--ParseSpeed=0.5 --File_TestContinuousFileNames=0`. Keep that and later Plan 02/03 evidence tied to their actual argv and tested revisions. Historical runs with different options do not establish compliance with the newly adopted gate; record new compliant executions separately.

Account for every inventory entry. An absent original remains a reported gap and does not fail the final gate; a present file that cannot be opened blocks it until access is fixed. An available but unexecuted file also blocks acceptance. Preserve source metadata, original inventories, frozen official outputs and unsuccessful receipts; write new candidate results separately. Generated fixtures supplement witnesses, never substitute for unavailable originals.

C592636 remains an unavailable original in the October inventory. `TestMatroskaPreservesLongX264Settings` supplements its saved evidence.

Write issue-specific regressions first, preserve meaningful public reconstruction/mutation/round-trip checks, bound malformed input and fuzz newly exposed parsers. Distinguish original corpus witnesses, playable derivatives, synthetic fixtures and source-only inspection. Missing required evidence or inaccessible witnesses must be reported as unvalidated; do not substitute guessed values. Preserve #248/#249 selection, gap, identity/language, caption-discovery and invalid-RLE protections.

Public evidence consists of sanitized sample IDs, necessary numeric results, tested identities, checks and limitations linked from the owning issue/PR. Media, filenames, paths, release names, private metadata and the sample map remain private. A plan or issue inventory is not a fresh media reproduction. Subset success is not a full-corpus or complete-native-parity claim. The historical October count is 3,173, #261 records 403 music files, and the Matroska AV1 inventory has three originals. Verify each current manifest and report actual execution counts.

Assess substantive automated and maintainer feedback against source, policy and actual evidence; record justified fixes or dispositions. Revalidate affected behavior changes before publication and complete the corpus comparison at the merge-ready head. Manual review scheduling follows current owner instructions; this documentation does not request a bot review or authorize manual review commands.

### Repository golden samples

Use all 11 inputs in the [golden sample inventory](../../../samples/README.md) as supplementary controls. Verify the listed sample SHA-256 identities before capturing and preserve the sample bytes throughout plan work.

[`internal/mediainfo/testdata/golden/`](../../../internal/mediainfo/testdata/golden/) holds existing expectations for all 11 samples and six formats (friendly text, raw text, raw JSON, raw XML, CSV and HTML). Compare them with the applicable verified official CLI (v23.04 for non-DVD, v26.10 for DVD), accounting for documented deliberate differences and harness normalization; do not assume the existing expectations already match upstream.

On the same inputs, capture both the Go base and candidate in all six formats, compare them to each other and to `testdata/golden`, and run `go test ./internal/mediainfo -run '^TestGoldenOutputs$' -count=1`. Record the revision, commands, normalization, passing/failing subtest counts, any pre-existing known mismatches versus regressions, and explained differences in the run record. Justify any expectation change with exact sample, format, field, ordering and reference or accepted measured-fact evidence. Missing fixtures or expectations and unexplained regressions block acceptance. Record the golden results and counts separately from the original October, music and Matroska AV1 inventories.

### Acceptance matrix and PR checklist

For corpus work under this initiative, map the PR's accepted changed behavior to meaningful checks before implementing; extend the map when a review exposes a missing boundary. Trace affected parsing, finalization and projection paths, using `AnalyzeFile` and public reconstruction, edits or lazy render order where those paths change. Helper seeds alone do not establish those boundaries. Assert exact identity, value, presence, count and required order while preserving legitimate duplicates and independent parser/tag facts. Keep the full private matrix with the run receipts.

| Behavior / accepted criterion | Entry point and witness/control | Reference / accepted difference | Formats and exact assertions | Tested candidate and result |
| --- | --- | --- | --- | --- |
| One bounded requirement | Actual parser/API path; original ID or explicitly generated fixture | Pinned version/source and reason for any difference | Identity, value, count, order and preservation case | Source/tree/executable; passed, failed, blocked or unrun |

A row is complete only when its reported checks actually ran on the identified content or carry an explicit gap/disposition. Test names, inventory membership and a green aggregate check are not evidence of every assertion. Expand only meaningful affected combinations, not a product of every input. Keep precise row helpers and small sanitized fixtures in existing tests rather than building another harness solely for this checklist.

Before publishing or updating a plan's PR, record:

- [ ] Accepted scope and meaningful negative/preservation cases map to actual parser/finalization/projection paths; public edits and render order are covered where affected.
- [ ] Selected files have the four required outputs, plus affected renderer formats, with exact identity/value/cardinality/order assertions.
- [ ] Targeted witness/control comparisons use the pinned official results; affected review fixes are rechecked. Merge-ready base/candidate Go captures cover all three available corpora and explain every non-witness change.
- [ ] Golden checks cover the 11 pinned samples in all six formats against `testdata/golden` and the applicable verified upstream reference, with fresh base/candidate captures, exact subtest results and explained changes.
- [ ] Original October, music and Matroska AV1 witness coverage, generated/derived evidence, source/reference/executable identities, actual argv/exits and all access/execution gaps are separate and accurate.
- [ ] Regressions, applicable repository checks and independent review cover the final change; reused evidence and failed/interrupted attempts are clearly identified.
- [ ] AGENTS/ADR changes or unchanged rationale are explained. No new output convention, scope approval, reference policy or native blocker is inferred from passing tests.

Publish one concise PR block with base/candidate commits, executable SHA-256 hashes, reference versions/options, witness/control/full-run counts, explained non-witness changes and missing files. Keep longer sanitized matrices and receipt details in a collapsed section; list inaccessible or unexecuted files as blockers. This implements the accepted corpus policy without automatically closing #81 or changing issue scope.

The separate final follow-up uses the same policy for its [fresh complete-corpus gate](final-review-and-cleanup.md#fresh-complete-corpus-gate). A documentation-only update checks its guidance and links; it does not claim a new parser test or corpus run.

The [Plan 02 trial](plan-02.md#testing-guidance-trial) demonstrated why these boundaries matter: unchanged JSON hid a raw-row duplicate; candidate-only equality retained it; constructed seeds missed actual parser staging; and CLI captures did not exercise edited-report lazy XML. Preserve those distinctions for subsequent plans rather than treating the trial's counts as universal thresholds.

## Coordination outside closing ownership

- [#65](https://github.com/autobrr/go-mediainfo/issues/65), [#81](https://github.com/autobrr/go-mediainfo/issues/81), [#82](https://github.com/autobrr/go-mediainfo/issues/82) and [#229](https://github.com/autobrr/go-mediainfo/issues/229) are context/coordination, not extra closing targets. Preserve the #229 start hold and any later owner instructions.
- [#261](https://github.com/autobrr/go-mediainfo/issues/261) adds the separate music corpus to targeted validation and the final campaign, without adding a closing target, authorizing unrelated fixes or activating #229. Corpus differences remain observations until individually triaged.
- [#81's accepted corpus-validation policy](https://github.com/autobrr/go-mediainfo/issues/81#issuecomment-6909285169) governs targeted checks, base/candidate corpus comparisons and frozen-reference reuse. Recording its adoption does not close #81, activate #229 or authorize unrelated implementation.
- [#253](https://github.com/autobrr/go-mediainfo/issues/253) owns changing-SPS Matroska HRD-selection research split from #244. It does not hold settled Plan 07 projection open.
- [#254](https://github.com/autobrr/go-mediainfo/issues/254) owns route-specific DVD stream/caption merge-order research split from #206; coordinate with #134/#204. It must not silently block retained #206 heuristic removal or authorize universal sorting, caption relabeling or new identity scope.
- [#255](https://github.com/autobrr/go-mediainfo/issues/255) remains separate from the 24 groups. Its [bounded finding](https://github.com/autobrr/go-mediainfo/issues/255#issuecomment-6537180728) did not establish an IFO-only accounting fix or an affected original witness. No implementation/closure is implied.
- [#271](https://github.com/autobrr/go-mediainfo/issues/271) tracks Matroska DTS full-scan frame counts as standalone work outside the consolidation plans.

## Final cleanup acceptance

The separate final follow-up PR owns cleanup after all 24 implementation groups. Keep completed records until then. Its [cleanup acceptance checklist](final-review-and-cleanup.md#cleanup-acceptance) is the single checklist for this stage.

## Revision history

2026-11-02: moved the approved 24-group consolidation into stable repository files, reconciled against main `f8152b167c7112617c109d48038939a03844d90d`, current issue discussions, #252's merge and #256's delivered-but-unmerged state. Added the scoped maintenance workflow and final cleanup requirement. No parser, renderer, global contribution policy or deliberate-difference policy changes are part of this documentation work.

2026-11-02: refined the lifecycle to require a separate final follow-up PR for cumulative review, a completely fresh all-original-files corpus run and repository cleanup. The 24 plan IDs and closing ownership remain unchanged.

2026-11-08: clarified initiative setup and terms, centralized shared rules and cleanup acceptance, and made the issue-required deliberate-difference records explicit. Validation-policy questions remain pending their separate resolution.

2026-11-12: included #261's separate music corpus alongside the October inventory for targeted checks and the final campaign. Existing issue scope, #229's start hold and unresolved #81 gate, reference-recapture and cadence decisions remain unchanged. No new corpus run is claimed by this documentation update.


2026-11-12: adopted PR #259 as the active living plan while it remains open. Reconciled Plan 01 with #256's verified merge at `283023f3b755da7adb2632c655f01f2f4d63d1c2`, retained its bounded validation history and the open #260 follow-up, and recorded the delivered partial #58 contribution in Plan 10. No new implementation, corpus run, issue closure or validation-policy decision is implied.

2026-11-12: linked Plan 02's ready PR #263 and Plan 01's separate draft #262 follow-up, preserving closing ownership, open-PR exceptions and snapshot-specific validation limits. Both implementation PRs remain unmerged; the next numbered stage waits for the owner's Plan 02 merge and fresh reconciliation. No validation-policy decision or final full-corpus gate is implied.

2026-11-12: rolled the approved Plan 02 testing trial into durable output-change guidance, a shared acceptance matrix/checklist and remaining-plan validation links. Reconciled the verified merges of #259/#262. This guidance update did not merge #263, start Plan 03, resolve #81 or run the corpus; subsequent implementation state is recorded below.

2026-11-16: reconciled [Plan 02's #263 merge](plan-02.md#implementation-and-outcome-history) and [Plan 03's open #266](plan-03.md#implementation-and-outcome-history), keeping earlier trial evidence and status entries dated. Removed the inferred standing permission to start another stage; explicit owner authorization and existing holds remain required.

2026-11-16: adopted the owner-approved [#81 corpus-validation policy](https://github.com/autobrr/go-mediainfo/issues/81#issuecomment-6909285169). Removed this PR's broad AGENTS addition and kept evidence guidance within the initiative's affected corpus work. New runs use the current AGENTS options and the accepted checks; historical receipts retain their actual options and limits. No runtime/corpus execution, issue closure or #229 start is claimed.

2026-11-27: added the separate Matroska AV1 corpus to targeted, merge-ready and final validation. Assigned six AV1-corpus findings to existing Plans 04, 06, 09 and 18. The current gate still requires fresh Go base and candidate runs.
