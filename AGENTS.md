# AGENTS

## Goal

go-mediainfo must be accurate. Official MediaInfo is the reference we diff against because it is usually right.

- A measured fact (a size, count, duration, bit rate, stream presence, metadata value, or error) must be correct. When official MediaInfo reports a wrong fact, fix the value in go-mediainfo. Do not port the bug. "MediaInfoLib does it this way" does not close a correctness issue.
- A reporting convention (rounding, frame-rate snapping, num/den display, units, names, the stream that General takes a value from) follows official v26.10 for DVD output and v23.04 otherwise. See `docs/adr/0001-parity-baseline-and-output-scope.md` and its DVD-specific successor, `docs/adr/0002-dvd-parity-reference.md`.
- Prove each deliberate difference with a real file before you ship it. Say why in the commit and pin it with a test.
- Keep the output shape compatible. Field names, JSON schema, text labels, and field order come from official MediaInfo, because tools such as upbrr parse this output. A field comes from v23.04, or from v26.10 where ADR 0001 or the DVD-specific ADR 0002 allows it. Never invent a field or a label.
- Pure Go, no CGO, cross-platform.
- Not implemented yet: ARIB/ISDB metadata and captions in TS, `.mpls` playlists, HDR10 and Dolby Vision metadata for HEVC in MP4, raw `.hevc` elementary streams.

## Workflow

- Loop to done: fix, verify, commit. Do not ask "continue?".
- Write the test first in `internal/mediainfo/*_test.go`. Run `gofmt -w` on touched `.go` files before you commit.
- A new parser gets a fuzz target in `internal/mediainfo/fuzz_parsers_test.go`. `scripts/fuzz.sh` discovers every `Fuzz*` function, so CI needs no other change.
- Verify a parser or formatter change against real files before you push, using either a verified local reference binary or the media host described below.
- Report labels, visibility and per-kind ordering come from the pinned tables in `internal/mediainfo/report_tables`. Regenerate them with `python3 scripts/generate-report-tables.py <v23.04 MediaInfoLib root> <v26.10 MediaInfoLib root>` using the revisions recorded in the adjacent source manifests. Keep the source hashes and licenses; there are no runtime downloads. Codec table lookups use the parser's container namespace and exact key. Keep dynamic extras in producer order and keep media interpretation out of the renderers.

## Privacy

Never put release names or media-library paths in anything that lands on GitHub: issues, PRs, commits, this file. Refer to parity samples by ID. The ID to path map is `docs/agents/parity-samples.md`, kept out of git by `.git/info/exclude`.

## Parity harness

- Reference: official MediaInfo CLI with MediaInfoLib v26.10 for all DVD output, and v23.04 otherwise. Run the selected binary with `--Version` and verify the applicable version before comparing. Record its official artifact URL, platform, SHA-256, runtime version and applicable source revision as described in ADR 0002. A matching local binary on Windows, Linux, or macOS satisfies the reference requirement; it need not be on `PATH`. Do not substitute another version without explicitly recording and resolving the baseline difference.
- Local validation: invoke the verified reference binary by its full path and build go-mediainfo for the local platform. Compare both binaries against the same real files with the JSON and text options below. Record the reference version, sample IDs, commands, and results. Successful local validation satisfies the pre-push requirement; SSH access is not additionally required.
- Media host alternative: `root@media` is an environment-specific SSH destination, not a universal hostname or a prerequisite for local validation. When configured, connect with `ssh -o RemoteCommand=none -T root@media`. The `-o RemoteCommand=none -T` part is required for this route.
- Remote deployment only: `GOOS=linux GOARCH=amd64 go build -o /tmp/go-mediainfo-linux-amd64 ./cmd/mediainfo`, then copy the binary to `/tmp/go-mediainfo` on the host.
- Compare JSON: official `mediainfo --Output=JSON --Language=raw --ParseSpeed=0.5` against `go-mediainfo --output=JSON --language=raw`. Normalize both with `jq -S 'del(.creatingLibrary)|del(.media.track[]?.File_Created_Date)|del(.media.track[]?.File_Created_Date_Local)'`, then `diff -u`.
- Compare text: official `mediainfo --ParseSpeed=0.5` against `go-mediainfo`, with the `ReportBy` line removed from ours.
- Media-host scripts and sample lists live outside the repo in `~/.local/share/go-mediainfo-parity/scripts/`. Local validation may use equivalent commands without this directory.
- The per-sample text-diff baseline and the known gaps per sample are in `docs/agents/parity-samples.md`. Update it when a commit moves a number. Do not copy it here.
- Disk politeness on the media host: `ionice -c3 nice -n10`, `timeout 300`, sample a few files per type, no full-tree scans. UHD and BDAV probes have stalled the host in kernel D state before.
- MediaInfoLib source is checked out at `~/github/oss/MediaInfoLib`. It is newer than the v23.04 binary. Read it to settle what official does. It is faster than running the binary and works offline.

## Deliberate differences from official v23.04

Do not change these back to official. Each line is a measured fact, a newer upstream convention, or a safety rule, except the specific maintainer-approved DVD gap convention in ADR 0002. Before you add a line, read `docs/adr/0001-parity-baseline-and-output-scope.md`: it sets when v26.10 behavior wins and which outputs count.

DVD uses the reference in `docs/adr/0002-dvd-parity-reference.md`. Keep evidence-backed corrections and safety rules even when that reference disagrees.

- Measured fact: MP4 cover kind 27 with a validated BMP header is recognized without decoding pixels, rather than reporting an unknown cover kind. The issue #24 maintainer-approved ffmpeg fixture contains a 64×48 BMP with a 9270-byte payload; its header and successful decoding establish the format, while official v23.04 reports the unknown-kind fallback. JPEG/PNG handling is unchanged. Issue #24.
- Measured fact: MP4 Macintosh `mdhd` languages follow [Apple's explicit numeric mapping](https://developer.apple.com/documentation/quicktime-file-format/language_code_values): code 50 has Azerbaijani primary `az`, and codes 128–138 are `cy`, `eu`, `ca`, `la`, `qu`, `gn`, `ay`, `tt`, `ug`, `dz`, `jv`. Official v23.04 gives `hy-az` for 50 and shifts 128–139 by one table entry; Apple's table leaves 139 unmapped, so omit it. The verified 5,428-byte real-payload code-128 control and 13 independently decoded authored AAC controls with identical payloads and inspected numeric codes establish these metadata corrections. Exact-code regressions pin 50 and 128–139; authored controls supplement the original corpus evidence. Keep other reserved/unmapped codes omitted. Issue #131.
- Measured fact: the exact language names `Luba-Katanga` and `Raeto-Romance` resolve to `lu` and `rm` before suffix parsing. Decoded authored Vorbis controls carry the complete names. The pinned language table maps them to those codes, while v23.04 interprets the parts after the hyphens as suffixes and leaves the names as text in JSON. Issue #128.
- Measured fact: Ogg language lists retain every recorded member and its position. Decoded authored Vorbis controls contain `language= / en / ` and `language= / English [en] / French [fr] / `. v23.04 drops the trailing empty member of the first and reduces the second to `en`. Split before extracting bracketed codes so the second retains `  / en / fr /  `. Empty or whitespace-only brackets stay opaque: a decoded authored Vorbis control contains `language=English [ ]`; retain that literal value while v23.04 reports only the bracket's space. Repeated comments and duplicate values remain ordered. A control with `language= Director's cut` stays in `Language` as in v23.04. The shared language normalizer trims the leading space that v23.04 reports. Issues #128, #129 and #58.
- Measured fact: three aligned MPEG-TS sync bytes take precedence over an apparent MP4 atom header. Two authored controls prepend a valid null TS packet whose payload starts with `moov` or `mdat` to an independently decoded MPEG-2 transport stream. v23.04 misidentifies them as QuickTime; retain the TS format and its measured streams. The encoded video payload is unchanged from the correctly detected control.
- Measured fact: MPEG elementary video can start with a sequence header whose dimension and timing bytes spell `mdat` or `moov`. Independently decoded MPEG-1 controls establish the video format and dimensions. v23.04 reports QuickTime with no video track for the `mdat` control. Recognize the corroborated elementary stream while preserving QuickTime when the file has a corroborating atom chain.
- Newer upstream convention: MP4 Android version metadata uses the v26.10 operating-system fields, and recognized ISO 6709 locations use its hemisphere display convention. Malformed location values remain raw; capture frame rate is separate from measured timing. Issue #233.
- Safety: hostile input gets the limits, omissions and escaping in the "Embedded metadata safety" section of `README.md`. These protect against denial of service and output injection, and `output_safety_test.go` pins them.
- Newer upstream convention: all DVD output uses the v26.10 reference, including title-set joining and IFO reports. v26.10 preserves IFO stream languages after VOB merge. Wrong upstream facts are still corrected with evidence and tests; this is a reference decision, not a claim of completed parity. ADR 0002, issue #248.
- Maintainer-approved convention: for incomplete DVD title sets, continuation retains existing numbered members after a gap. v26.10 sometimes stops before a gap and sometimes selects later members; its sizes are accurate for its selection. Keep go-mediainfo's existing selection rather than reproducing that inconsistent convention. ADR 0002, issue #248.
- Measured fact: MPEG-PS RLE `Duration` is omitted when resets or ambiguous 33-bit PTS steps do not establish a coherent timeline, for DVD and generic MPEG-PS. Verified v23.04 and v26.10 binaries can report unsupported long spans for crafted forward jumps. Known-invalid RLE timing also cannot supply container duration or its global fallback, or infer video duration/frame count without independent timing evidence; overall bitrate follows the remaining supported duration. Keep ordinary spans and continuously observed wraps. PR #249.
- Measured fact: AAC `Errors: Missing ID_END` on sample `mkv-07`: official reports it, but its SBR parser overruns the fill element. Our walk consumes each frame bit-exactly and finds `ID_END`. Issue #34, PR #35.
- Newer upstream convention: `Encoded_Application_Name` and `Encoded_Application_Version` are split, as in newer MediaInfo. The Matroska General `Encoded_Library` (MuxingApp) is split into name and version the same way. Issue #83.
- Measured fact: a Matroska cover attachment produces an Image track, and General shows `Cover_Description`, `Cover_Mime`, `Cover_Type` and `ImageCount`. Official v23.04 has none.
- Measured fact: Ogg FLAC General keeps `Writing application` and `Title` from the FLAC Vorbis comments. Official v23.04 drops them for Ogg FLAC only, and keeps them for standalone FLAC and Ogg Vorbis. Issue #55.
- Measured fact: Ogg FLAC General has no `Format/Info`. Official v23.04 shows the FLAC description there, but `Format/Info` describes the General format, which is Ogg, so the FLAC description is a wrong value. Issue #55.
- Measured fact: leave the encoder date empty for the pinned Vorbis vendor table's RC1 and RC2 entries. Decoded authored Ogg controls S-P04-RC1 and S-P04-RC2 establish the exact vendor strings. The v23.04 table supplies impossible calendar dates `2000-16-15` and `2000-18-13`. Preserve the vendor and release version, and omit the unsupported date. Issue #188.
- Measured fact: keep a recorded Theora vendor even when its text starts with the Vorbis name. The decoded S-P04-CR-THEORA control records a compatible-vendor description that v23.04 omits. Keep the description without inferring Vorbis components. Issue #193.
- Measured fact: omit a date when the eight-character vendor date candidate cannot be a calendar date. Decoded S-P04-CR-FIRMWARE and S-P04-CR-INVALID-DATE carry firmware text and an impossible February date. v23.04 reports both as dates. Keep the source vendor and omit the unsupported date. Issue #188.
- Measured fact: QuickTime software metadata accepts Apple's header-inclusive localized record length and decodes type 3 text as Shift-JIS. The decoded S-P04-CR-INCLUSIVE and S-P04-CR-SJIS controls carry those respective forms. v23.04 omits both software values. Retain the payload-only record length used by other files. Issue #192.
- Measured fact: a bare eight-digit Vorbis vendor date requires a space before the digits. The decoded S-P04-VORBIS-UTF8 control records `café20250101` as one string. v23.04 reports a truncated name and a date. Keep the recorded vendor without splitting it.
- Measured fact: derive Matroska General `Encoded_Library_Version` from MuxingApp before joining General ENCODER tags. On the verified S-P04-186-Split control, the muxer declares `1.23` and the separate tag records `DifferentTool 2.0`. Keep both values in the combined library without appending the tag to the muxer version as v26.10 does. Issue #186.
- Newer upstream convention: compose the Matroska General Writing library display from the split muxer name and version where applicable. v26.10 omits the source version prefix in the composed libmakemkv display on C000070 and C531302. Preserve the source spelling in Encoded_Library and retain the full combined value when a separate General ENCODER tag is joined. Issue #186.
- Measured fact: a Matroska encoder tag whose TrackUID crosses the initial scan boundary still belongs to that track. In S-P04-MKV-BOUNDARY, v23.04 reports the scoped encoder on General. Wait for the complete target before routing the tag. Issues #181 and #185.
- Measured fact: Matroska tags apply to every distinct explicit TrackUID in their Targets. On the decoded S-P04-MULTI-UID control, one ENCODER tag names both audio tracks and v23.04 reports it on only one. The decoded S-P04-LONG-CLUSTER control records an unindexed audio ENCODER tag after 33,792 blocks in unknown-sized Clusters. v23.04 omits it. Recover the tag by following element boundaries and keep it scoped to its recorded TrackUID. Issues #181 and #185.
- Measured fact: keep MPEG Video encoder metadata from qualifying user data, including a later scanned TS window. The decoded S-P04-MPEG-SHORT control preserves the earlier encoder across unrelated short user data. S-P04-MPEG-ORPHAN has a build continuation without an encoder and supplies no library. S-P04-MPEG-TS-LATE carries the first qualifying encoder in the bounded tail, where v23.04 omits it. Issue #184.
- Measured fact: DVD Video encoder metadata can come from a later VOB member. C000006 and C000008 carry the reported TMPGEnc string in MPEG Video user data in the final joined member. v26.10 omits it at the reference parse speed. Issue #184.
- Measured fact: bounded Matroska analysis can recover timing fields omitted by v23.04. On C609234, FFprobe independently decodes 8,902 VP8 frames at 60 FPS and packet timing corroborates the reported 148.367-second video duration. Retain the measured Video/General frame count and Video duration.
- Measured fact: keep HEVC settings with the encoder that supplied them. S-P04-TS-HEVC-REPLACEMENT carries generic settings before a different encoder with no settings. S-P04-MKV-HEVC-TAG-HEAD and S-P04-MKV-HEVC-TAG-TAIL also carry an independent TrackUID settings tag. v23.04 reports the superseded generic settings. Omit those settings and retain the independent tag when present. Issue #182.
- Measured fact: a validated AVC SEI in a fragmented MP4 belongs to the track referenced by its sample run. The decoded two-track S-P04-MP4-FRAG-IMPLICIT control carries x264 encoder data at the sample offset derived from the previous track fragment. v23.04 omits the library and settings on this control. Preserve both from the track-owned SEI. Issue #182.
- Measured fact: MP4 audio `SamplingCount` (AAC, AC-3, FLAC) comes from the exact track duration. Official v23.04 rounds the duration to milliseconds first, so a 44.1 kHz track of 132304 samples shows 132300. PR #59.
- Measured fact: Ogg with Theora and FLAC shows the measured video bit rate and stream size. FLAC has no nominal bit rate, and official v23.04 shows no video bit rate. PR #59.
- Measured fact: for MPEG Audio in AVI, a validated MPEG header supplies `SamplesPerFrame` and `FrameRate` without a LAME/Xing tag. C000167 independently confirms 48 kHz and 1152 samples per frame (41.667 FPS); v23.04 omits these fields. AVI's tag-derived total `FrameCount` remains separate. Issue #107.
- Measured fact: raw bit rate and bit density use parser-owned measured values, not a nearby encoder target. C000204's matching payload size and duration establish 7.90 Mb/s rather than the 8.00 Mb/s target shown by v23.04. Keep declared and nominal values separate. Issue #54.
- Newer upstream convention: HDR fields have the v26 form. JSON `MaxCLL` and `MaxFALL` are numbers with no unit, raw text uses `MaxCLL/String` and `MaxFALL/String`, and Dolby Vision text shows the profile as "8.1". A number is the better JSON value, and "8.1" is the real profile name. Issue #67.
- Measured fact: HDR fields that v23.04 does not fill: `MasteringDisplay_Luminance_Min`, `MasteringDisplay_Luminance_Max`, `HDR_Format_Compression`, and `HDR_Format_Compatibility` on MP4. Issue #67.
- Measured fact: AC-3 metadata (dialnorm, compr, dynrng and the others) shows in text, and JSON has `cmixlev`, `surmixlev`, `mixlevel`, `roomtyp`, `dmixmod`, the `loro` and `ltrt` mix levels, `dialnorm_Count` and `adconvtyp`. v23.04 hides these values, and v26 shows them. Issue #78.
- Newer upstream convention: aspect ratio names `2.39:1` (v23.04 shows `2.40:1` for 2.37 to 2.45) and `9:16`. These are the standard names. Issue #68.
- Newer upstream convention: Vorbis comment DISCNUMBER is `Part_Position`, not `Part`, for standalone FLAC, Ogg FLAC and Ogg Vorbis. Disc totals use `Part_Position_Total`; preserve textual leading zeros. Issue #234.
- Newer upstream convention: titles are not joined as "X / X" when the two values are equal, and spaces at the start and the end are trimmed. Issue #73.
- Measured fact: `vp09` in MP4 shows as VP9, and Matroska text shows AV1 film grain. v23.04 shows the raw code and skips the film grain line. Issue #71.
- Measured fact: `ServiceKind` comes from the Matroska hearing impaired, original and commentary flags. v23.04 does not read the flags, and v26.05 does. Issue #75.
- Measured fact: the Matroska tag `ENCODER_OPTIONS` shows as `Encoded_Library_Settings`, and `DATE`, `ARTIST`, `GENRE` and `SYNOPSIS` map to `Recorded_Date`, `Performer`, `Genre` and `Synopsis`. v23.04 shows the raw tag names, and v26 maps them. Issue #83.
- Newer upstream convention: DVD IFO stream IDs use the "189-128" form, which names the private stream and the sub-stream, as v26.05 does. Issue #77.
- Measured fact: DVD menus. go-mediainfo makes one Menu per title and drops a menu shorter than half of the longest one (v26.05 rule). It reads all program chains where v23.04 has a parse error, and it adds NTSC cell times in exact 90 kHz ticks before it rounds. Raw text subtitle labels follow the newer upstream convention, the v26 short form. Issue #79.
- Newer upstream convention: Matroska `DATE` and `DATE_RECORDED` both go through the v26.10 General date adapter, which also converts colon dates such as `2026:11:12` and `+hhmm` offsets such as `+0000`. v23.04 keeps both forms in every General date, and MP4 General dates follow v23.04.
- Measured fact: a Matroska or MP4 General date that the adapter would turn into a different calendar date keeps its tag text: a slash date with a short year (official reads `05/01/26` as 1926), a slash date with a month part of 12 (official reads `05/12/2026` as 12 May but `05/11/2026` as 5 November), a text date with trailing text (official drops the text), and a comma date with no clock such as `Thu, Nov 12, 2026`, which stays a date (official adds `00:00:00` that the tag does not state, but not when the value ends in a space).
- Measured fact: an MP4 metadata key that has the name of a parser field (for example `Format`) gets its own text row and its own `extra` member. v23.04 writes the tag text over the parser value, so a General `Format` tag replaces `MPEG-4`. Track metadata outside the track's schema (for example `Copyright` on Video) stays on the track in `extra`.
- Measured fact: TS captions show `Duration_End` and `Duration_Start2End` from the caption timestamps, as in v26. Issue #83.

## Agent skills

### Issue tracker

Issues live as GitHub issues in `autobrr/go-mediainfo`, managed with the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

The six canonical triage roles, using the default label strings. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` + `docs/adr/` at the repo root. See `docs/agents/domain.md`.
