# Plan 05: Video geometry

[Initiative index](README.md) · Stable plan ID 05

## Goal and scope

Keep separate geometry evidence for container, coded and visible dimensions. Apply container-specific merge rules to primary/Original/Sampled/Stored sizes, SAR/DAR, rotation and display names. Include #60's Theora visibility, named ratios and pixel density derived from the selected bitrate.

## Issue ownership and canonical decisions

| Issue | Accepted work area | Canonical scope and decisions |
| --- | --- | --- |
| [#60](https://github.com/autobrr/go-mediainfo/issues/60) | raw field names, aspect ratio, and frame rate differ from official | [Discussion](https://github.com/autobrr/go-mediainfo/issues/60#issuecomment-6522818926) |
| [#84](https://github.com/autobrr/go-mediainfo/issues/84) | use the container display size for the aspect ratio | [Discussion](https://github.com/autobrr/go-mediainfo/issues/84#issuecomment-6522406477) |
| [#85](https://github.com/autobrr/go-mediainfo/issues/85) | calculate the aspect ratio from the SAR, `pasp` and the `tkhd` size | [Discussion 1](https://github.com/autobrr/go-mediainfo/issues/85#issuecomment-6522366029), [Discussion 2](https://github.com/autobrr/go-mediainfo/issues/85#issuecomment-6540256978) |
| [#86](https://github.com/autobrr/go-mediainfo/issues/86) | read the rotation from the `tkhd` matrix | [Discussion](https://github.com/autobrr/go-mediainfo/issues/86#issuecomment-6522323287) |
| [#87](https://github.com/autobrr/go-mediainfo/issues/87) | put the container size and the stream size in the correct fields | [Discussion 1](https://github.com/autobrr/go-mediainfo/issues/87#issuecomment-6522297302), [Discussion 2](https://github.com/autobrr/go-mediainfo/issues/87#issuecomment-6540255759) |
| [#88](https://github.com/autobrr/go-mediainfo/issues/88) | Write `Sampled_Width` and `Sampled_Height` only from a stream parser | [Discussion](https://github.com/autobrr/go-mediainfo/issues/88#issuecomment-6522260704) |
| [#89](https://github.com/autobrr/go-mediainfo/issues/89) | hide the pixel aspect ratio line and use the ratio name for AVI and Ogg | [Discussion](https://github.com/autobrr/go-mediainfo/issues/89#issuecomment-6522212779). The ratio names stand. [ADR 0003](../../adr/0003-visible-video-pixel-aspect-ratio.md) supersedes the hidden line: text formats show the primary PAR. |
| [#90](https://github.com/autobrr/go-mediainfo/issues/90) | print "Original display aspect ratio" and use the ratio names in raw text | [Discussion 1](https://github.com/autobrr/go-mediainfo/issues/90#issuecomment-6522195045), [Discussion 2](https://github.com/autobrr/go-mediainfo/issues/90#issuecomment-6540258089) |

## Acceptance criteria

- [x] Keep coded, container, visible, Sampled and Stored evidence distinct; honor valid pasp and matrix rotation semantics.
- [x] Do not manufacture Sampled dimensions from codec names or alter measured values to fit a display.
- [ ] Close #60 only with named DAR, selected-bitrate density, hidden components and the Plan 01 FPS/display contribution verified together.

## Dependencies and non-goals

**Required contracts:** [Plan 01](plan-01.md)'s Theora/display contribution; supplies geometry to Plans 07/15.

**Coordination and exclusions:** [Plan 08](plan-08.md) owns MPEG sequence geometry. Matrix rotation does not swap encoded dimensions.

## Validation and evidence

- [ ] Complete the [acceptance matrix and PR evidence checklist](README.md#acceptance-matrix-and-pr-checklist) for this plan’s existing criteria and the checks below.

[Shared validation requirements](README.md#validation-and-evidence). Test square/non-square pasp, rotation, dimension conflicts and absent density prerequisites. Recompare C000232/Theora plus geometry controls without changing selected bitrate to fit text.

## Implementation and outcome history

2026-11-02: migrated the approved consolidation grouping; preserved closing ownership and current issue decisions.

### Targeted validation on 2026-12-12

The first review fixes were tested against base `6ee7ef3` on 31 issue witnesses and three Matroska AV1 controls. All 34 produced friendly and raw text, JSON, XML, CSV and HTML from both Go builds and the applicable official CLI (v23.04 outside DVD, v26.10 for DVD). These are targeted captures. The merge-ready corpus comparison remains pending.

| Issues | Evidence and limits |
| --- | --- |
| #60, #89, #90 | C000232 shows 4:3, 30.000 FPS on General and Video, and density 0.132 from the selected 474 Kbps rather than the 512 Kbps nominal rate. |
| #84 | Container and codec ratios are compared at three decimals. Of 219 authored ratio controls, 217 matched v23.04. The two absent-display cases follow the DisplayUnit 0 default recorded in AGENTS.md. C282701 is a DVD control with unchanged DAR 1.333 versus 1.778 in v26.10. |
| #85–#87 | MP4 controls exercise square and non-square pasp, matrix rotation and independent container and stream sizes. Rotation leaves encoded dimensions unchanged. |
| #88 | C609018, C609038 and C609044 exercise VP8 omission. The first-frame header on AV1-001 establishes the 3840×1604 Sampled pair reported by v23.04. The same evidence gives 3840×2160 on AV1-002 and 3840×1600 on AV1-003, where v23.04 omits the pair. |

The final focused checks cover cropped HEVC with the same 720×480 visible picture and 720×576 stored raster in both header locations. At 1 Mb/s and 25 FPS both report 0.116 bits per pixel per frame. An authored AV1 control with private-only header stripping matches v23.04 on the JSON and text muxing mode. The subtitle regression test also checks private-only zlib reporting. The full Go suite, vet and changed-code lint passed after these fixes.

### Visible pixel aspect ratio on 2026-12-12

The maintainer superseded the #89 decision to hide the Video PAR row. Slightly non-square pixels can make PAR-corrected screenshot dimensions differ from the reported width × height, and the row explains the difference. [ADR 0003](../../adr/0003-visible-video-pixel-aspect-ratio.md) records the exception.

C629648 (1024×466), C003438 (1920×1038) and C000171 (704×528) show PAR 0.999, 1.002 and 1.000 directly before DAR in friendly text, raw text, CSV and HTML. That row is the only difference from the previous candidate captures, and JSON and XML are unchanged. The verified v23.04 and v26.10 binaries print the same values, names and order with `--Full`. These are focused checks on three samples.
