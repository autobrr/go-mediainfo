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
| #88 | The initial check found VP8 omissions on C609018, C609038 and C609044. The first-frame header on AV1-001 establishes 3840×1604. AV1-002 and AV1-003 establish 3840×2160 and 3840×1600 where v23.04 omits the pair. |

The final focused checks cover cropped HEVC with the same 720×480 visible picture and 720×576 stored raster in both header locations. At 1 Mb/s and 25 FPS both report 0.116 bits per pixel per frame. An authored AV1 control with private-only header stripping matches v23.04 on the JSON and text muxing mode. The subtitle regression test also checks private-only zlib reporting. The full Go suite, vet and changed-code lint passed after these fixes.

### Visible pixel aspect ratio on 2026-12-12

The maintainer superseded the #89 decision to hide the Video PAR row. Slightly non-square pixels can make PAR-corrected screenshot dimensions differ from the reported width × height, and the row explains the difference. [ADR 0003](../../adr/0003-visible-video-pixel-aspect-ratio.md) records the exception.

C629648 (1024×466), C003438 (1920×1038) and C000171 (704×528) show PAR 0.999, 1.002 and 1.000 directly before DAR in friendly text, raw text, CSV and HTML. That row is the only difference from the previous candidate captures, and JSON and XML are unchanged. The verified v23.04 and v26.10 binaries print the same values, names and order with `--Full`. These are focused checks on three samples.

### Retention against main and both MediaInfo versions

The comparison of `2734116` with main `6ee7ef3` identified 89 missing pairs of Video `Sampled_Width` and `Sampled_Height`. The fixes retain all 89 using evidence from the video stream. The counts below refer to those pairs only.

| Stream evidence | Files | Go and main | v23.04 | v26.10 |
| --- | ---: | --- | --- | --- |
| Matroska VP9 keyframes, MP4 MPEG-4 Visual VOL, AVI AVC SPS or JPEG SOF | 23 | Same pair | Same pair | Same pair |
| Matroska VP8 keyframes and MP4 VP9 keyframes | 62 | Same pair | Absent | Same pair |
| Bottom-up AVI BI_RGB format and matching frame payloads within the scan | 4 | Same pair | Absent | Absent |

The four uncompressed AVI streams are C608393 (805×453), C608397 (853×480), C608624 (920×518) and C608649 (700×394). Their 24-bit rows occupy 2,416, 2,560, 2,760 and 2,100 bytes including padding. Independent checks confirmed every packet size and decoded all 137 frames. The parser checks packets within its existing scan budget.

| Sample and field | Main | Fixed Go | v23.04 | v26.10 | Evidence |
| --- | --- | --- | --- | --- | --- |
| C610837 DAR | 1.777 | 1.777 | 1.777 | 1.777 | No explicit display axes. The VP9 frame and pixel dimensions are 2538×1428. |
| C608279 DAR | 1.850 | 1.838 | 1.779 | 1.838 | Both MP4 headers give 864×470. The cropped AVC picture is 854×480 and signals no SAR. |
| C608798 friendly bits per pixel per frame | 0.131 | 0.133 | 0.130 | 0.130 | 1,543,425 bytes across 101 frames of 1280×720. |
| C608799 friendly bits per pixel per frame | 0.209 | 0.199 | 0.207 | 0.207 | 1,204,062 bytes across 134 frames of 800×452. |

All 58 changed AVC-in-MP4 density values agree with the measured sample bytes multiplied by eight and divided by visible pixels and frame count. The text PAR row described above is a visibility difference. Both CLIs already supply the structured value.

The density audit also found existing limitations. Seven DVD title sets have reset timestamps that can inflate the selected bitrate. Four VOB inputs (C000067, C278344, C282590 and C633497) can use different bitrate stages for friendly and raw density. Agreement with a CLI or a calculation from the reported bitrate does not establish a reliable duration for these files.

### AVC geometry field retention

The maintainer approved restoring 32 values that `7f9bf63` removed relative to main `6ee7ef3`. On those tracks, both saved MediaInfo versions omit the restored fields. The current geometry stays primary. Fallbacks fill only missing fields and leave existing Original and Sampled values intact.

| Container and field | Values | Rule and evidence |
| --- | ---: | --- |
| MP4 `DisplayAspectRatio_Original` | 20 | Multiply the sample-entry width-to-height ratio by the exact non-square SPS SAR. Nineteen values also appear as the current primary DAR. C608321 combines 864×470 and 1280:1281 to retain `1.837`, alongside primary `1.778` from the visible 854×480 SPS raster. |
| MP4 `Stored_Height` | 3 | Use the positive SPS coded height when it differs from the sample-entry height. C608279 and C608321 retain `480` against `stsd` height `470`. C608715 retains `720` against `stsd` height `736`. Each also reports the same number in `Height_Original`. |
| Matroska `DisplayAspectRatio_Original` / `PixelAspectRatio_Original` | 4 / 5 | Retain ratios from the visible SPS raster and its non-square SAR when the coded raster differs and both explicit display axes give a distinct exact DAR. Retain values that round to the primary ratio, including C633550's Original PAR `1.000`. C003438 retains Original PAR `1.002` alongside the existing Original DAR `1.853`. |

All 27 inputs were compared in JSON, XML, friendly and raw text, CSV and HTML. JSON and XML retain the 32 numeric values. The 24 restored Original DAR values use the existing Original display aspect ratio row in the four row-based formats. Original PAR and Stored Height stay in structured output. Golden samples `sample.mp4`, `sample.mkv` and `sample.ts` still report `Stored_Height=368` in JSON and XML, as on main.
