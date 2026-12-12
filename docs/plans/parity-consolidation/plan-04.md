# Plan 04: Encoder provenance

[Initiative index](README.md) · Stable plan ID 04

## Goal and scope

Build one source-aware encoder pipeline from actual strings and tags to Name/Version/Date and Writing library. Route Matroska General and track tags correctly and preserve repeated values. Read Vorbis/Theora vendors, AVC/HEVC/MPEG user data and MP4 manufacturer metadata; exclude visual compressor labels. Handle #49 with #190. Preserve the raw Matroska Writing application spelling under #273.

## Issue ownership and canonical decisions

| Issue | Accepted work area | Canonical scope and decisions |
| --- | --- | --- |
| [#49](https://github.com/autobrr/go-mediainfo/issues/49) | Audio track "Writing library" formats date in "YYYYMMDD" when mediainfo uses "(YYYY-MM-DD)" | [Discussion](https://github.com/autobrr/go-mediainfo/issues/49#issuecomment-6523077111) |
| [#181](https://github.com/autobrr/go-mediainfo/issues/181) | keep General ENCODER and ENCODER_SETTINGS tags out of the video track | [Discussion](https://github.com/autobrr/go-mediainfo/issues/181#issuecomment-6519024558) |
| [#182](https://github.com/autobrr/go-mediainfo/issues/182) | set `Encoded_Library_Name` for encoder strings that Go does not know | [Discussion](https://github.com/autobrr/go-mediainfo/issues/182#issuecomment-6518987683) |
| [#183](https://github.com/autobrr/go-mediainfo/issues/183) | read every ATEME SEI string with the official name and version split | [Discussion](https://github.com/autobrr/go-mediainfo/issues/183#issuecomment-6518964871) |
| [#184](https://github.com/autobrr/go-mediainfo/issues/184) | read the user data encoder string with the official rule | [Discussion](https://github.com/autobrr/go-mediainfo/issues/184#issuecomment-6518937664) |
| [#185](https://github.com/autobrr/go-mediainfo/issues/185) | keep every video track ENCODER tag | [Discussion](https://github.com/autobrr/go-mediainfo/issues/185#issuecomment-6518906451) |
| [#186](https://github.com/autobrr/go-mediainfo/issues/186) | join every General ENCODER tag to Encoded_Library | [Discussion](https://github.com/autobrr/go-mediainfo/issues/186#issuecomment-6518875520) |
| [#187](https://github.com/autobrr/go-mediainfo/issues/187) | stop reading CodecName as Encoded_Library | [Discussion](https://github.com/autobrr/go-mediainfo/issues/187#issuecomment-6518803073) |
| [#188](https://github.com/autobrr/go-mediainfo/issues/188) | use one official vendor split, with the library table, for Ogg and Matroska | [Discussion](https://github.com/autobrr/go-mediainfo/issues/188#issuecomment-6518777404) |
| [#189](https://github.com/autobrr/go-mediainfo/issues/189) | hide the library name, version and date lines | [Discussion](https://github.com/autobrr/go-mediainfo/issues/189#issuecomment-6518748262) |
| [#190](https://github.com/autobrr/go-mediainfo/issues/190) | build Writing library from Name, Version and Date with the official rule | [Discussion](https://github.com/autobrr/go-mediainfo/issues/190#issuecomment-6518738586) |
| [#192](https://github.com/autobrr/go-mediainfo/issues/192) | fill the General library from the handler manufacturer | [Discussion](https://github.com/autobrr/go-mediainfo/issues/192#issuecomment-6518706707) |
| [#193](https://github.com/autobrr/go-mediainfo/issues/193) | read the vendor string from CodecPrivate | [Discussion](https://github.com/autobrr/go-mediainfo/issues/193#issuecomment-6518678699) |
| [#230](https://github.com/autobrr/go-mediainfo/issues/230) | leave Encoded_Library empty for the visual compressor name | [Discussion](https://github.com/autobrr/go-mediainfo/issues/230#issuecomment-6517371937) |
| [#273](https://github.com/autobrr/go-mediainfo/issues/273) | Preserve the version prefix in Matroska raw Writing application | [Issue body](https://github.com/autobrr/go-mediainfo/issues/273) |

## Acceptance criteria

- [x] Use actual source strings/tags for one Name/Version/Date and Writing library pipeline.
- [x] Preserve ordered repeated/unknown vendor strings and distinct General/track ownership.
- [x] Exclude CodecName/visual-compressor inference and compose numeric dates once; keep codec-specific parsing rules.
- [x] Preserve the v23.04 raw Writing application spelling while retaining the approved structured name/version split and matching friendly behavior.

## Dependencies and non-goals

**Required contracts:** [Plan 01](plan-01.md) and [Plan 02](plan-02.md)'s metadata ownership interfaces.

**Coordination and exclusions:** [Plan 07](plan-07.md)'s HEVC producer ownership; do not duplicate its selection policy.

## Validation and evidence

- [ ] Complete the [acceptance matrix and PR evidence checklist](README.md#acceptance-matrix-and-pr-checklist) for this plan’s existing criteria and the checks below.

[Shared validation requirements](README.md#validation-and-evidence). Test repeated vendors, unknown names, date splits, source/track conflicts and no-encoder controls through every reachable producer and public rebuilding. For #273, compare raw and friendly Writing application plus structured split fields on AV1-001, the two HandBrake controls AV1-002/003, and an unsplit application control.

## Implementation and outcome history

2026-11-02: migrated the approved consolidation grouping; preserved closing ownership and current issue decisions.

2026-11-29: the encoder provenance implementation and review fixes run through [a89b403](https://github.com/autobrr/go-mediainfo/commit/a89b40363e3671c32e01d88e2e62ab5a584715ab) and subsequent review commits through `a25fc68`. The initial 54-input comparison covered 31 originals, nine repository samples and 14 authored or stream-copy controls against the pinned CLIs. Later review checks added 24 playable controls, nine original preservation checks, and three decoded Matroska wildcard TrackUID controls. The broad sweep and the recovered-file follow-up at `ad74b57` (re-verified at `a2fd7e2`) cover all 3,578 active originals: 3,172 October files (including the 21 recovered originals), 403 music files and three AV1 files in six formats, plus the separate ATEME witness C005161. Both Go revisions retain the existing strict output errors tracked in #276.

The initial full run exposed a Matroska header-walk slowdown on ten files. The corrected run preserves their report payloads. C000221 also recovers the AVC settings selected by main and v23.04. The PR records paired timings and the corpus comparison.

The ATEME implementation covers C003219, C000103 and C005161 (freshly verified at `ad74b57` and `a2fd7e2` against MediaInfo v23.04, with HEVC prefix SEI confirming UUID `427fcc9bb89248219561c292e3a1fdf3` and `ATEME Titan KFE 3.7.3 (4.7.3.1003)` for #183). #184 trims the trailing line feed on Apple MPEG-2 DVD records on C001401 and C282590 (`a25fc68`) while keeping the documented full General library string. The C609615 result contributes to [Plan 09](plan-09.md), which owns #165. [Plan 15](plan-15.md) owns the independent MPEG-4 Visual work in #98. The Matroska MuxingApp and WritingApp padding issue remains tracked in #278.
