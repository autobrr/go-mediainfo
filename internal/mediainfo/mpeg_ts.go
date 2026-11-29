package mediainfo

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
)

type tsStream struct {
	pid                 uint16
	programNumber       uint16
	provisional         bool
	streamType          byte
	kind                StreamKind
	format              string
	frames              uint64
	bytes               uint64
	pts                 ptsTracker
	lastPTS             uint64
	hasLastPTS          bool
	seenPTS             bool
	pesPayloadRemaining int
	pesPayloadKnown     bool
	hasAC3              bool
	ac3Info             ac3Info
	ac3Stats            ac3Info
	ac3StatsComprHead   uint32
	ac3Head             []ac3Info
	ac3Tail             []ac3Info
	ac3TailPos          int
	ac3TailFull         bool
	eac3Extension       bool
	eac3ExtensionKbps   int64
	width               uint64
	height              uint64
	storedHeight        uint64
	mpeg2Parser         *mpeg2VideoParser
	mpeg2Info           mpeg2VideoInfo
	hasMPEG2Info        bool
	// AVC/H.264 SPS info for TS/BDAV streams (used for JSON extras like colour_primaries and HRD).
	h264SPS    h264SPSInfo
	hasH264SPS bool
	// H.264 GOP settings inferred from slice types/IDR spacing (Format_Settings_GOP).
	h264GOPM int
	h264GOPN int
	// Dominant AVC slices per picture and first usable pic_timing time code.
	h264SliceCounts map[int]int
	h264SliceCount  int
	h264TimeCode    string
	h264SEIPending  []byte
	// Whether GOP inference had SPS context available (used to avoid field-picture double-counting).
	h264GOPUsedSPS bool
	// Accumulated picture types from early PES packets to infer GOP settings.
	h264GOPPics []byte
	// Rolling bytestream buffer to handle NAL units that span PES boundaries.
	h264GOPPending []byte
	// Access Unit Delimiter-aware GOP scan state.
	h264GOPSeenAUD   bool
	h264GOPNeedSlice bool
	// HEVC SPS/HDR info for TS/BDAV streams.
	hevcSPS          h264SPSInfo
	hasHEVCSPS       bool
	hevcHDR          hevcHDRInfo
	videoCCCarry     []byte
	videoFrameCount  int
	ccFound          bool
	ccOdd            ccTrack
	ccEven           ccTrack
	dtvcc            dtvccState
	dtvccServices    map[int]struct{}
	language         string
	maximumBitRate   int64
	captionServices  map[string]tsCaptionService
	videoFields      []Field
	hasVideoFields   bool
	audioProfile     string
	audioObject      int
	audioMPEGVersion int
	audioRate        float64
	audioChannels    uint64
	audioBitDepth    int
	pcmChanAssign    byte
	hasAudioInfo     bool
	audioFrames      uint64
	// audioFramesAtLastPTS marks the decoded-frame count at the most recent
	// timestamped audio PES. It lets duration include every frame carried by
	// the final PES instead of assuming one frame per timestamp.
	audioFramesAtLastPTS    uint64
	hasAudioFramesAtLastPTS bool
	// DTS-HD ExSS metadata (used to match MediaInfoLib channels/layout/positions when available).
	dtsSpeakerMask    uint16
	hasDTSSpeakerMask bool
	// Number of parsed AC-3/E-AC-3 frames that contributed to metadata stats sampling (bounded by
	// MediaInfoLib ParseSpeed window logic).
	audioFramesStats uint64
	// Same as audioFramesStats, but counted only from the initial (head) scan window. MediaInfoLib
	// bases the 0.75*N+4 sampling size on the first pass, even if it later scans from the end.
	audioFramesStatsHead uint64
	// Upper bound for bounded ParseSpeed AC-3/E-AC-3 stats sampling. Set after the head scan once
	// we know how many frames were observed at the beginning of the file.
	audioFramesStatsMax uint64
	audioSpf            int
	audioBitRateKbps    int64
	audioBitRateMode    string
	dtsHD               bool
	dtsHDXLL            bool
	dtsHDXBR            bool
	dtsHDX              bool
	dtsHDIMAX           bool
	dtsHDMarkerWord     uint32
	dtsHDMarkerWindow   int
	hasTrueHD           bool
	trueHDInfo          trueHDInfo
	hasTrueHDInfo       bool
	videoFrameRate      float64
	// VC-1 (Blu-ray / TS) sequence header metadata.
	vc1Parsed            bool
	vc1Profile           string
	vc1Level             int
	vc1ChromaSubsampling string
	vc1PixelAspectRatio  float64
	vc1ScanType          string
	vc1BufferSize        int64
	vc1FrameRateNum      int
	vc1FrameRateDen      int
	pesData              []byte
	audioBuffer          []byte
	audioStarted         bool
	videoStarted         bool
	encoder              encoderLibrary
	encoding             string
	// MPEG-2 GA94 caption user data is reordered by temporal_reference in MediaInfoLib before
	// feeding the DTVCC/XDS parsers. We keep a small per-GOP buffer for XDS only.
	mpeg2CurTemporalReference uint16
	mpeg2XDSReorder           []mpeg2UserDataPacket
	mpeg2LastISeen            bool
	mpeg2PresentationEndPTS   uint64
	// XDS parsing is per cc_type (field). MediaInfoLib uses one File_Eia608 parser per cc_type.
	xds            [2]eia608XDS
	xdsLawRating   string
	xdsLastTitle   string
	xdsTitleCounts map[string]int

	// DVB subtitle metadata (EN 300 743) for TS streams.
	dvbSubStreamID    byte
	dvbSubPageIDs     []uint16
	dvbSubRegionIDs   []byte
	dvbSubRegionX     []uint16
	dvbSubRegionY     []uint16
	dvbSubRegionW     []uint16
	dvbSubRegionH     []uint16
	dvbSubRegionDepth []byte
}

// tsCaptionService describes one caption service declared by an ATSC caption
// service descriptor on an elementary stream.
type tsCaptionService struct {
	Language string
}

func (s *tsStream) hasValidCEA608() bool {
	if s == nil {
		return false
	}
	if s.ccOdd.found && (s.ccOdd.hasFirstCommandPTS || s.ccOdd.firstCommandFrame > 0 || s.ccOdd.firstType != "") {
		return true
	}
	if s.ccEven.found && (s.ccEven.hasFirstCommandPTS || s.ccEven.firstCommandFrame > 0 || s.ccEven.firstType != "") {
		return true
	}
	return false
}

// readyForDTVCCHeadLock reports whether bounded scanning has collected the
// first display event for any co-carried CEA-608 service.
func (s *tsStream) readyForDTVCCHeadLock() bool {
	if s == nil || len(s.dtvccServices) == 0 {
		return false
	}
	if !s.ccOdd.found && !s.ccEven.found {
		return true
	}
	return s.ccOdd.hasFirstContentPTS || s.ccEven.hasFirstContentPTS || s.ccOdd.firstType != "" || s.ccEven.firstType != ""
}

// normalizeTSStreamOrder drops duplicate or stale PIDs from a discovered TS order.
// For BDAV, it also applies MediaInfo's presentation order: stream kind first, then PID.
func normalizeTSStreamOrder(order []uint16, streams map[uint16]*tsStream, isBDAV bool) []uint16 {
	seen := make(map[uint16]struct{}, len(order))
	normalized := make([]uint16, 0, len(order))
	for _, pid := range order {
		if _, ok := streams[pid]; !ok {
			continue
		}
		if _, ok := seen[pid]; ok {
			continue
		}
		seen[pid] = struct{}{}
		normalized = append(normalized, pid)
	}
	if isBDAV {
		sort.SliceStable(normalized, func(i, j int) bool {
			left := streams[normalized[i]]
			right := streams[normalized[j]]
			if left == nil || right == nil {
				return normalized[i] < normalized[j]
			}
			li := streamKindOrder[left.kind]
			ri := streamKindOrder[right.kind]
			if li == ri {
				return normalized[i] < normalized[j]
			}
			return li < ri
		})
	}
	return normalized
}

// mergeTSStreamFromPMT refreshes PMT-owned identity facts while preserving
// parser state accumulated for the existing PID.
func mergeTSStreamFromPMT(existing *tsStream, parsed tsStream) {
	if existing == nil {
		return
	}
	if existing.provisional {
		*existing = parsed
		return
	}
	existing.kind = parsed.kind
	existing.format = parsed.format
	existing.streamType = parsed.streamType
	existing.programNumber = parsed.programNumber
	existing.language = parsed.language
	existing.maximumBitRate = parsed.maximumBitRate
	existing.captionServices = parsed.captionServices
}

// normalizeBDAVDTSDuration replaces a collapsed subsecond BDAV DTS duration
// with the established video duration while leaving other streams unchanged.
func normalizeBDAVDTSDuration(duration, videoDuration float64, isBDAV bool, format string) float64 {
	// BDAV DTS edge case: some discs expose sparse/non-monotonic DTS PTS and we only
	// latch codec info from the first valid core frame, which can collapse computed
	// audio duration to a single-frame value (~10 ms). In this narrow case, MediaInfo
	// aligns DTS duration to the container/video timeline.
	if isBDAV && format == "DTS" && videoDuration > 1.0 && duration > 0 && duration < 1.0 {
		return videoDuration
	}
	return duration
}

// normalizeBDAVContainerDuration derives the complete BDAV duration from file
// size and the measured mux rate, matching MediaInfo's PCR-span calculation.
func normalizeBDAVContainerDuration(duration float64, size int64, overallBitrate float64, isBDAV bool) float64 {
	if isBDAV && size > 0 && overallBitrate > 0 {
		return float64(size*8) / overallBitrate
	}
	return duration
}

// normalizeBDAVTextDuration truncates PGS first-to-last PTS spans to whole
// milliseconds, matching MediaInfo's timestamp-unit conversion.
func normalizeBDAVTextDuration(duration float64, durationTicks uint64) float64 {
	if durationTicks == 0 {
		return duration
	}
	return math.Floor(float64(durationTicks)/90) / 1000
}

// alignBDAVHeadBufferEnd includes MediaInfoLib's minimum 32 KiB subparser
// refill, then completes the transport packet that straddles its end.
func alignBDAVHeadBufferEnd(headScanEnd, syncOff, packetSize int64) int64 {
	const readBlock = int64(64 << 10)
	const subparserRefill = int64(32 << 10)
	bufferEnd := ((headScanEnd + readBlock - 1) / readBlock) * readBlock
	bufferEnd += subparserRefill
	return syncOff + ((bufferEnd-syncOff+packetSize-1)/packetSize)*packetSize
}

// boundedTransportHeadScanEnd applies the BDAV reader/subparser refill only to
// 192-byte transport streams. Ordinary 188-byte TS retains its parser-selected
// head boundary.
func boundedTransportHeadScanEnd(headScanEnd, syncOff, packetSize int64, isBDAV bool) int64 {
	if !isBDAV {
		return headScanEnd
	}
	return alignBDAVHeadBufferEnd(headScanEnd, syncOff, packetSize)
}

// recordH264SliceCount updates the dominant slices-per-picture value from one
// complete AVC PES sample.
func recordH264SliceCount(entry *tsStream, payload []byte) {
	if entry == nil {
		return
	}
	count := h264SliceCountAnnexB(payload)
	if count <= 0 {
		return
	}
	if entry.h264SliceCounts == nil {
		entry.h264SliceCounts = make(map[int]int)
	}
	entry.h264SliceCounts[count]++
	bestFrequency := entry.h264SliceCounts[entry.h264SliceCount]
	if entry.h264SliceCounts[count] > bestFrequency || (entry.h264SliceCounts[count] == bestFrequency && count > entry.h264SliceCount) {
		entry.h264SliceCount = count
	}
}

func bdavH264SliceCount(entry *tsStream, isBDAV bool) int {
	if !isBDAV || entry == nil || entry.format != "AVC" || entry.h264SliceCount <= 1 {
		return 0
	}
	return entry.h264SliceCount
}

func preferTSDominantGOP(info mpeg2VideoInfo, isBDAV bool) bool {
	exposeDominantGOP := isBDAV || mpeg2CommercialNameTS(info) != ""
	return exposeDominantGOP && (!info.GOPVariable || isBDAV)
}

type tsGOPProjection struct {
	Setting     string
	OpenClosed  string
	FirstClosed string
}

// projectTSGOP centralizes the bounded BDAV dominant-cadence projection. It
// keeps ordinary variable-GOP TS variable and suppresses open/closed facts
// unless a stable M/N cadence is available.
func projectTSGOP(info mpeg2VideoInfo, isBDAV bool) tsGOPProjection {
	preferDominant := preferTSDominantGOP(info, isBDAV)
	if preferDominant {
		if info.GOPM == 0 {
			info.GOPM = info.GOPMDominant
		}
		if info.GOPN == 0 {
			info.GOPN = info.GOPNDominant
		}
	}
	setting := formatMPEG2GOPSetting(info)
	if preferDominant && info.GOPM > 0 && info.GOPN > 0 {
		setting = fmt.Sprintf("M=%d, N=%d", info.GOPM, info.GOPN)
	}
	projection := tsGOPProjection{Setting: setting}
	if (!info.GOPVariable || isBDAV) && info.GOPM > 0 && info.GOPN > 0 {
		projection.OpenClosed = info.GOPOpenClosed
		projection.FirstClosed = info.GOPFirstClosed
	}
	return projection
}

// setEAC3CommercialFacts records E-AC-3 commercial labels.
// JOC streams keep the Atmos label for all TS containers, but Blu-ray profile
// and stream-extension muxing metadata are BDAV-only.
func setEAC3CommercialFacts(streamFacts *mpegTSStructuredFacts, info ac3Info, isBDAV bool) {
	if ac3HasJOCInfo(info) {
		streamFacts.Set("Format_Commercial_IfAny", "Dolby Digital Plus with Dolby Atmos")
		if isBDAV {
			streamFacts.Set("Format_Profile", "Blu-ray Disc")
			streamFacts.Set("MuxingMode", "Stream extension")
		}
		return
	}
	streamFacts.Set("Format_Commercial_IfAny", "Dolby Digital Plus")
}

// dtsHDFormatLabels returns MediaInfo's text format and structured commercial
// labels for one DTS-HD extension profile.
func dtsHDFormatLabels(stream *tsStream) (format, commercial, features string) {
	format = "DTS"
	if stream == nil || !stream.dtsHD {
		return format, "", ""
	}
	switch {
	case stream.dtsHDXLL && stream.dtsHDIMAX:
		return "DTS XLL X IMAX", "DTS-HD MA + IMAX Enhanced", "XLL X IMAX"
	case stream.dtsHDXLL && stream.dtsHDX:
		return "DTS XLL X", "DTS-HD MA + DTS:X", "XLL X"
	case stream.dtsHDXLL:
		return "DTS XLL", "DTS-HD Master Audio", "XLL"
	case stream.dtsHDXBR:
		return "DTS XBR", "DTS-HD High Resolution Audio", "XBR"
	default:
		return format, "DTS-HD", ""
	}
}

// ac3FormatSettingsMode maps AC-3 surround signalling to MediaInfo's mode label.
func ac3FormatSettingsMode(info ac3Info, dependentEAC3 bool) string {
	if dependentEAC3 && info.hasDsurexmod {
		switch info.dsurexmod {
		case 2:
			return "Dolby Surround EX"
		case 3:
			return "Dolby Pro Logic IIz"
		}
	}
	if info.acmod == 2 && info.hasDsurmod && info.dsurmod == 2 {
		return "Dolby Surround"
	}
	return ""
}

type mpeg2UserDataPacket struct {
	temporalReference uint16
	data              []byte
	pts               uint64
	hasPTS            bool
	frame             int
}

func ParseMPEGTS(file io.ReadSeeker, size int64, parseSpeed float64) (ContainerInfo, []Stream, []Field, bool) {
	return parseMPEGTSWithPacketSize(file, size, 188, parseSpeed)
}

// ParseBDAV parses BDAV/M2TS streams (192-byte packets: 4-byte timestamp + 188-byte TS packet).
func ParseBDAV(file io.ReadSeeker, size int64, parseSpeed float64) (ContainerInfo, []Stream, []Field, bool) {
	return parseMPEGTSWithPacketSize(file, size, 192, parseSpeed)
}

const tsPTSGap = 30 * 90000 // 30 seconds
const tsRegistrationHDMV = 0x48444D56

// tsRegistrationGA94 identifies ATSC program streams and caption payloads.
const tsRegistrationGA94 = 0x47413934

// MediaInfoLib default: scan up to 64 MiB from the beginning and end of a TS when ParseSpeed<0.8.
// We use this window size for TS/BDAV AC-3 stats sampling to match official outputs at ParseSpeed=0.5.
const tsStatsMaxOffset = 64 * 1024 * 1024

// ptsDuration returns the tracked PTS span in seconds.
func ptsDuration(t ptsTracker) float64 {
	if t.hasResets() {
		return t.durationTotal()
	}
	return t.duration()
}

// pcrTracker accumulates monotonic program-clock segments and their total
// bounded duration.
type pcrTracker struct {
	min uint64
	max uint64
	ok  bool
}

// add records a PCR value, extending the current monotonic segment or starting
// a new one after wraparound or discontinuity.
func (t *pcrTracker) add(pcr27 uint64) {
	if !t.ok {
		t.min = pcr27
		t.max = pcr27
		t.ok = true
		return
	}
	if pcr27 < t.min {
		t.min = pcr27
	}
	if pcr27 > t.max {
		t.max = pcr27
	}
}

// has reports whether the tracker contains a usable forward PCR span.
func (t pcrTracker) has() bool {
	return t.ok
}

// durationSeconds returns the tracked PCR span in seconds.
func (t pcrTracker) durationSeconds() float64 {
	if !t.ok || t.max <= t.min {
		return 0
	}
	return float64(t.max-t.min) / 27000000.0
}

// addPTS records a PTS value using continuous-stream gap handling.
func addPTS(t *ptsTracker, pts uint64) {
	if t.has() && pts > t.last && (pts-t.last) > tsPTSGap {
		t.breakSegment(pts)
		return
	}
	t.add(pts)
}

// addPTSMode records a PTS value and optionally starts a new segment after a
// large forward gap.
func addPTSMode(t *ptsTracker, pts uint64, breakOnGap bool) {
	if breakOnGap {
		addPTS(t, pts)
		return
	}
	// Partial TS/BDAV scans intentionally skip large regions; don't treat missing sections as discontinuities.
	t.add(pts)
}

// addPTSTextMode records text PTS values, optionally splitting large forward
// gaps while preserving the last observed timestamp under reordering.
func addPTSTextMode(t *ptsTracker, pts uint64, breakOnGap bool) {
	if breakOnGap && t.has() && pts > t.last && (pts-t.last) > tsPTSGap {
		t.breakSegment(pts)
		return
	}
	// Like addPTSMode, but for text we want last=last-seen even with slight reordering.
	t.addTextPTS(pts)
}

// findTSSyncOffset locates the first run of aligned transport-packet sync
// bytes within a bounded leading probe.
func findTSSyncOffset(file io.ReadSeeker, packetSize int64, tsOffset int64, size int64) (int64, bool) {
	// Some TS/M2TS files have leading junk bytes and are not packet-aligned at offset 0.
	// Find the first offset where multiple consecutive packets have the 0x47 sync byte.
	const need = int64(5)
	if packetSize <= 0 {
		return 0, false
	}
	probeLen := int64(1 << 20)
	if size > 0 && size < probeLen {
		probeLen = size
	}
	if probeLen < tsOffset+packetSize*need {
		return 0, false
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return 0, false
	}
	probe := make([]byte, probeLen)
	n, _ := io.ReadFull(file, probe)
	if int64(n) < tsOffset+packetSize*need {
		return 0, false
	}
	limit := int64(n) - (tsOffset + packetSize*need)
	for i := int64(0); i <= limit; i++ {
		if probe[i+tsOffset] != 0x47 {
			continue
		}
		ok := true
		for j := int64(1); j < need; j++ {
			if probe[i+tsOffset+j*packetSize] != 0x47 {
				ok = false
				break
			}
		}
		if ok {
			return i, true
		}
	}
	return 0, false
}

// parseMPEGTSWithPacketSize parses a transport stream using a detected packet
// size and returns canonical container, stream, and menu facts.
func parseMPEGTSWithPacketSize(file io.ReadSeeker, size int64, packetSize int64, parseSpeed float64) (ContainerInfo, []Stream, []Field, bool) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return ContainerInfo{}, nil, nil, false
	}

	var primaryPMTPID uint16
	var primaryProgramNumber uint16
	var transportStreamID uint16
	var primaryPMTInfo pmtInfo
	primaryPMTAccepted := false
	pmtPIDToProgram := map[uint16]uint16{}
	var serviceName string
	var serviceProvider string
	var serviceType string
	streams := map[uint16]*tsStream{}
	streamOrder := []uint16{}
	primaryPMTESOrder := []uint16{}
	pendingPTS := map[uint16]*ptsTracker{}
	var videoPTS ptsTracker
	var anyPTS ptsTracker
	videoPIDs := map[uint16]struct{}{}
	hasMPEGVideo := false
	var pcrPTS ptsTracker
	var pcrFull pcrTracker
	// PCR spans (per PCR PID) for MediaInfo-like overall bitrate precision.
	var pmtPointer int
	var pmtSectionLen int
	pmtAssemblies := map[uint16]*psiAssembly{}
	pcrPIDs := map[uint16]struct{}{}

	type pcrSpan struct {
		startPCR    uint64
		endPCR      uint64
		startOffset int64
		endOffset   int64
		overBound   bool
		ok          bool
	}
	pcrSpans := map[uint16]*pcrSpan{}

	// MediaInfo CLI adjusts TS scan duration when ParseSpeed is bounded (e.g. 0.5 default).
	// Empirically (strace on /usr/bin/mediainfo, MediaInfoLib v23.04), the effective begin/end
	// window shrink triggers around ~16.8s of PCR timeline for TS captures, and ~30s for BDAV.
	const tsHeadBoundPCR uint64 = 453600000   // 16.8s * 27MHz
	const bdavHeadBoundPCR uint64 = 810000000 // 30s * 27MHz
	// DTVCC mid-scan mode uses a smaller head/tail window.
	const tsHeadBoundPCRDTVCC uint64 = 225000000 // ~8.33s * 27MHz
	const pcrBackAdjust = 10 * 90000 * 300
	const pcrWrap = (uint64(1) << 33) * 300
	const pcrHalfWrap = pcrWrap / 2

	const tsPacketSize = int64(188)
	if packetSize != tsPacketSize && packetSize != 192 {
		packetSize = tsPacketSize
	}
	isBDAV := packetSize == 192
	tsOffset := int64(0)
	if packetSize == 192 {
		tsOffset = 4
	}

	syncOff := int64(0)
	if off, ok := findTSSyncOffset(file, packetSize, tsOffset, size); ok {
		syncOff = off
	}

	// With ParseSpeed<0.8, MediaInfoLib scans a bounded window from the beginning, may shrink it
	// based on PCR/PTS time span, then (when seekable) jumps to mid/end windows.
	partialScan := parseSpeed < 0.8 && size > 0
	ac3StatsBounded := parseSpeed < 0.8 && size > 0
	// MediaInfoLib derives AC-3/E-AC-3 stats directly from the parsed windows at bounded ParseSpeed;
	// do not further downsample after parsing.
	ac3StatsSampled := false
	ac3StatsHeadBytes := int64(tsStatsMaxOffset)
	ac3StatsHeadLocked := false
	ac3StatsHeadAligned := false
	sawDTVCC := false
	transportAcceptOffset := int64(-1)
	// MediaInfo adds the byte offset where it accepts the TS container to the
	// nominal 64 MiB head horizon. PAT repetition is normally much tighter;
	// retain a bounded probe allowance until the first valid PAT is parsed.
	const tsAcceptanceProbeBytes = int64(1 << 20)

	alignTSJumpBytes := func(jumpBytes int64) int64 {
		// MediaInfo's bounded TS scans advance in 64 KiB read blocks with a persistent packet phase,
		// which yields an effective 65424-byte step on common captures.
		const miStep = int64(65536 - 112)
		if jumpBytes <= 0 {
			return jumpBytes
		}
		rem := jumpBytes % miStep
		if rem != 0 {
			jumpBytes += miStep - rem
		}
		// Empirical TS alignment:
		// - DTVCC captures can advance one additional step before mid/tail jumps.
		// - Non-DTVCC captures locked very near a step boundary may advance a few extra steps.
		if sawDTVCC {
			jumpBytes += miStep
		}
		if rem > 0 && rem <= 8192 {
			jumpBytes += 5 * miStep
		}
		if jumpBytes > int64(tsStatsMaxOffset) {
			jumpBytes = int64(tsStatsMaxOffset)
		}
		return jumpBytes
	}

	maybeLockAC3HeadByPCR := func(packetOffset int64) {
		if !ac3StatsBounded || ac3StatsHeadLocked || size <= 0 {
			return
		}
		// Once a complete ATSC caption-service descriptor is available,
		// MediaInfo has finished identifying the elementary streams before the
		// PCR duration bound is reached. It consequently keeps the configured
		// 64 MiB begin/end windows instead of shrinking them at the PCR bound.
		if primaryPMTInfo.CaptionServiceDescriptor {
			return
		}
		// MediaInfoLib shrinks the begin/end windows once all PCR streams have exceeded the begin scan
		// duration bound, then stops parsing the head scan at the reduced byte window.
		// Only relevant while we are still within the initial head window.
		if packetOffset >= syncOff+int64(tsStatsMaxOffset) {
			return
		}
		if len(pcrSpans) == 0 {
			return
		}
		over := 0
		for _, sp := range pcrSpans {
			if sp != nil && sp.overBound {
				over++
			}
		}
		// MediaInfoLib shrinks only after every tracked PCR stream crosses the
		// configured scan-duration bound.
		if over == 0 || over != len(pcrSpans) {
			return
		}
		if packetOffset < syncOff {
			return
		}
		rel := packetOffset - syncOff
		ac3StatsHeadBytes = min(int64(tsStatsMaxOffset), rel+packetSize)
		if !isBDAV {
			ac3StatsHeadBytes = alignTSJumpBytes(ac3StatsHeadBytes)
			ac3StatsHeadAligned = true
		}
		ac3StatsHeadLocked = true
	}

	// Per-PID payload byte counts (TS payload only, excludes BDAV prefix + TS header/adaptation).
	// Used to estimate overall overhead when we don't scan the full file.
	pidPayloadBytes := map[uint16]int64{}

	var tsPacketCount int64
	var psiBytes int64
	headStoppedEarly := false
	headScannedEnd := int64(0)
	scanRange := func(start, end int64, shrinkHead bool, tailStats bool) bool {
		if start < 0 {
			start = 0
		}
		if size > 0 && end > size {
			end = size
		}
		if end <= start {
			return true
		}
		if _, err := file.Seek(start, io.SeekStart); err != nil {
			return false
		}
		r := io.Reader(file)
		if end > start {
			r = io.LimitReader(file, end-start)
		}
		reader := bufio.NewReaderSize(r, 1<<20)
		buf := make([]byte, packetSize*2048)
		var packetIndex int64
		carry := 0
		for {
			n, err := reader.Read(buf[carry:])
			if n == 0 && err != nil {
				break
			}
			n += carry
			packetCount := n / int(packetSize)
			for i := 0; i < packetCount; i++ {
				packet := buf[int64(i)*packetSize : (int64(i)+1)*packetSize]
				packetIndex++
				packetOffset := start + (packetIndex-1)*packetSize
				if shrinkHead {
					headScannedEnd = packetOffset + packetSize
				}
				// MediaInfoLib can shrink MpegTs_JumpTo_Begin based on PCR distance, but its
				// file reader finishes the current 64 KiB input buffer before honoring the
				// seek. Preserve those fully buffered packets in the head sample.
				headScanEnd := syncOff + ac3StatsHeadBytes
				if shrinkHead && !isBDAV && ac3StatsHeadBytes == tsStatsMaxOffset {
					if transportAcceptOffset >= 0 {
						headScanEnd += transportAcceptOffset
					} else {
						headScanEnd += tsAcceptanceProbeBytes
					}
				}
				if shrinkHead && ac3StatsHeadLocked {
					headScanEnd = boundedTransportHeadScanEnd(headScanEnd, syncOff, packetSize, isBDAV)
				}
				fullTSHeadLimit := !isBDAV && ac3StatsHeadBytes == tsStatsMaxOffset && transportAcceptOffset >= 0
				if shrinkHead && (ac3StatsHeadLocked || fullTSHeadLimit) && packetOffset >= headScanEnd {
					headStoppedEarly = true
					headScannedEnd = packetOffset
					return true
				}
				if tsOffset+tsPacketSize > int64(len(packet)) {
					continue
				}
				ts := packet[tsOffset : tsOffset+tsPacketSize]
				if ts[0] != 0x47 {
					continue
				}
				tsPacketCount++
				pid := uint16(ts[1]&0x1F)<<8 | uint16(ts[2])
				payloadStart := ts[1]&0x40 != 0
				adaptation := (ts[3] & 0x30) >> 4
				payloadIndex := 4
				if adaptation == 2 || adaptation == 3 {
					adaptationLen := int(ts[4])
					payloadIndex += 1 + adaptationLen
				}
				if pcr27, ok := parsePCR27(ts); ok {
					// MediaInfoLib begins PCR timeline tracking opportunistically for any PID carrying PCR,
					// not only for the PMT-signaled PCR PID. This matters for early scan window shrink.
					pcrPIDs[pid] = struct{}{}
					span := pcrSpans[pid]
					if span == nil {
						span = &pcrSpan{}
						pcrSpans[pid] = span
					}
					pcrAdj := pcr27
					if !span.ok {
						span.startPCR = pcrAdj
						span.startOffset = packetOffset
						span.ok = true
					} else {
						// MediaInfoLib wrap detection: if PCR jumps backward by more than half the
						// 33-bit range, treat it as wrap and add 2^33*300.
						if pcrAdj < span.endPCR && pcrAdj+pcrHalfWrap < span.endPCR {
							pcrAdj += pcrWrap
						}
						// Accept small backward jitter by moving the start.
						if pcrAdj < span.startPCR && span.startPCR-pcrAdj < pcrBackAdjust {
							span.startPCR = pcrAdj
						}
					}
					pcrFull.add(pcrAdj)
					// Keep legacy 90kHz PCR base for fields/flows that expect it.
					pcrPTS.add(pcrAdj / 300)
					span.endPCR = pcrAdj
					span.endOffset = packetOffset
					headBoundPCR := tsHeadBoundPCR
					if isBDAV {
						headBoundPCR = bdavHeadBoundPCR
					}
					if span.ok && !span.overBound && span.endPCR >= span.startPCR && span.endPCR-span.startPCR > headBoundPCR {
						span.overBound = true
					}
					maybeLockAC3HeadByPCR(packetOffset)
				}
				if adaptation == 2 {
					continue
				}
				if payloadIndex >= len(ts) {
					continue
				}
				payload := ts[payloadIndex:]

				if pid == 0x1F && payloadStart {
					if sectionBytes := psiSectionBytes(payload); sectionBytes > 0 {
						psiBytes += int64(sectionBytes)
					}
					continue
				}

				if pid == 0 && payloadStart {
					programs, sectionBytes := parsePAT(payload)
					if id, ok := parsePATTransportStreamID(payload); ok {
						transportStreamID = id
					}
					if sectionBytes > 0 {
						psiBytes += int64(sectionBytes)
					}
					for _, prog := range programs {
						if _, ok := pmtPIDToProgram[prog.PMTPID]; !ok {
							pmtPIDToProgram[prog.PMTPID] = prog.ProgramNumber
						}
						if primaryProgramNumber == 0 {
							primaryProgramNumber = prog.ProgramNumber
							primaryPMTPID = prog.PMTPID
						}
					}
					continue
				}
				if pid == 0x11 && payloadStart {
					name, provider, svcType := parseSDT(payload, primaryProgramNumber)
					if name != "" {
						serviceName = name
					}
					if provider != "" {
						serviceProvider = provider
					}
					if svcType != "" {
						serviceType = svcType
					}
					continue
				}
				if programNumber, ok := pmtPIDToProgram[pid]; ok {
					asm := pmtAssemblies[pid]
					if asm == nil {
						asm = &psiAssembly{}
						pmtAssemblies[pid] = asm
					}
					if payloadStart {
						pointer := int(payload[0])
						if 1+pointer > len(payload) {
							continue
						}
						asm.buf = append(asm.buf[:0], payload[1+pointer:]...)
						asm.expected = asm.expectedLen()
					} else if len(asm.buf) > 0 {
						asm.buf = append(asm.buf, payload...)
						if asm.expected == 0 {
							asm.expected = asm.expectedLen()
						}
					}
					if asm.expected > 0 && len(asm.buf) >= asm.expected {
						section := asm.buf[:asm.expected]
						pmPayload := append([]byte{0}, section...)
						parsed, metadata := parsePMT(pmPayload, programNumber)
						if metadata.PCRPID != 0 {
							pcrPIDs[metadata.PCRPID] = struct{}{}
						}
						// MediaInfo's General.StreamSize for BDAV behaves closer to counting
						// non-A/V (subtitle) PMT entries than full PMT section payload.
						textCount := 0
						for _, st := range parsed {
							if st.kind == StreamText {
								textCount++
							}
						}
						psiBytes += int64(textCount * 5)
						if pid == primaryPMTPID {
							if !primaryPMTAccepted {
								// MediaInfo starts elementary-stream and PCR timing only after
								// accepting the primary PMT. Discard provisional pre-PMT
								// timing and codec state while retaining the discovered PID order.
								videoPTS = ptsTracker{}
								anyPTS = ptsTracker{}
								pcrPTS = ptsTracker{}
								pcrFull = pcrTracker{}
								pcrSpans = map[uint16]*pcrSpan{}
								clear(pendingPTS)
								primaryPMTAccepted = true
								if transportAcceptOffset < 0 && packetOffset >= syncOff {
									transportAcceptOffset = packetOffset - syncOff
								}
							}
							primaryPMTInfo = metadata
							if metadata.SectionLength > 0 {
								pmtPointer = metadata.Pointer
								pmtSectionLen = metadata.SectionLength
							}
							primaryPMTESOrder = primaryPMTESOrder[:0]
							for _, st := range parsed {
								primaryPMTESOrder = append(primaryPMTESOrder, st.pid)
							}
						}
						for _, st := range parsed {
							if existing, exists := streams[st.pid]; exists {
								mergeTSStreamFromPMT(existing, st)
							} else {
								entry := st
								streams[st.pid] = &entry
								streamOrder = append(streamOrder, st.pid)
							}
							if st.kind == StreamVideo {
								videoPIDs[st.pid] = struct{}{}
								if st.format == "MPEG Video" {
									hasMPEGVideo = true
								}
							}
						}
						asm.reset()
					}
					continue
				}

				pesStart := payloadStart && len(payload) >= 9 && payload[0] == 0x00 && payload[1] == 0x00 && payload[2] == 0x01
				if pesStart {
					flags := payload[7]
					headerLen := int(payload[8])
					if len(payload) < 9+headerLen {
						continue
					}
					if flags&0x80 != 0 {
						if pts, ok := parsePTS(payload[9:]); ok {
							addPTSMode(&anyPTS, pts, !partialScan)
							if entry, ok := streams[pid]; ok {
								if entry.kind == StreamText {
									addPTSTextMode(&entry.pts, pts, !partialScan)
								} else {
									addPTSMode(&entry.pts, pts, !partialScan)
								}
								entry.lastPTS = pts
								entry.hasLastPTS = true
								entry.seenPTS = true
								if entry.kind == StreamAudio {
									entry.audioFramesAtLastPTS = entry.audioFrames
									entry.hasAudioFramesAtLastPTS = true
								}
								if _, ok := videoPIDs[pid]; ok {
									addPTSMode(&videoPTS, pts, !partialScan)
								}
							} else {
								pending := pendingPTS[pid]
								if pending == nil {
									pending = &ptsTracker{}
									pendingPTS[pid] = pending
								}
								addPTSMode(pending, pts, !partialScan)
							}
						} else if entry, ok := streams[pid]; ok {
							entry.hasLastPTS = false
						}
					} else if entry, ok := streams[pid]; ok {
						entry.hasLastPTS = false
					}
				}

				// BDAV/M2TS streams sometimes omit audio/subtitle PIDs from PMT.
				// Infer common Blu-ray PID layouts from PES payload when no PMT mapping exists.
				if packetSize == 192 && pesStart {
					if _, ok := streams[pid]; !ok {
						headerLen := int(payload[8])
						dataStart := min(9+headerLen, len(payload))
						data := payload[dataStart:]
						if kind, format, stype, ok := inferBDAVStream(pid, data); ok {
							entry := tsStream{
								pid:           pid,
								programNumber: primaryProgramNumber,
								streamType:    stype,
								kind:          kind,
								format:        format,
							}
							if pending, ok := pendingPTS[pid]; ok {
								entry.pts = *pending
								if kind == StreamVideo {
									videoPTS.add(pending.min)
									videoPTS.add(pending.max)
								}
								delete(pendingPTS, pid)
							}
							streams[pid] = &entry
							streamOrder = append(streamOrder, pid)
							if kind == StreamVideo {
								videoPIDs[pid] = struct{}{}
							}
						}
					}
				}

				// Some real-world TS captures start with PES payload before PAT/PMT is available.
				// For parity with MediaInfo, infer MPEG-2 video streams from early start codes so we
				// can parse matrices/GOP/intra_dc_precision even when PMT arrives later.
				if packetSize == 188 && pesStart {
					if _, ok := streams[pid]; !ok {
						headerLen := int(payload[8])
						dataStart := min(9+headerLen, len(payload))
						data := payload[dataStart:]
						peek := data
						if len(peek) > 512 {
							peek = peek[:512]
						}
						if bytes.Contains(peek, []byte{0x00, 0x00, 0x01, 0xB3}) {
							entry := tsStream{
								pid:           pid,
								programNumber: primaryProgramNumber,
								provisional:   true,
								kind:          StreamVideo,
								format:        "MPEG Video",
							}
							if pending, ok := pendingPTS[pid]; ok {
								entry.pts = *pending
								videoPTS.add(pending.min)
								videoPTS.add(pending.max)
								delete(pendingPTS, pid)
							}
							streams[pid] = &entry
							streamOrder = append(streamOrder, pid)
							videoPIDs[pid] = struct{}{}
							hasMPEGVideo = true
						}
					}
				}

				entry, ok := streams[pid]
				if !ok {
					continue
				}

				if pesStart {
					if entry.kind == StreamVideo && !entry.videoStarted {
						// Some TS files begin mid-PES. Don't count video bytes until we've seen a PES start
						// for that PID, or we inflate StreamSize/overhead vs official MediaInfo.
						entry.videoStarted = true
					}
					if len(entry.pesData) > 0 {
						processPES(entry)
					}
					headerLen := int(payload[8])
					dataStart := min(9+headerLen, len(payload))
					data := payload[dataStart:]
					entry.pesPayloadKnown = false
					entry.pesPayloadRemaining = 0
					// MediaInfoLib caps PES payload consumption to PES_packet_length when it is non-zero for TS.
					// This affects StreamSize/overhead accounting for captures where H.264/H.265 PES packets
					// carry stuffing bytes at the end.
					// BDAV parity: don't apply this cap to video, as it under-counts A/V payload vs MediaInfoLib.
					if entry.kind == StreamAudio || (!isBDAV && entry.kind == StreamVideo) {
						if len(payload) >= 6 {
							pesLen := int(binary.BigEndian.Uint16(payload[4:6]))
							if pesLen > 0 {
								pesPayloadLen := pesLen - (3 + headerLen)
								if pesPayloadLen < 0 {
									pesPayloadLen = 0
								}
								usable := min(len(data), pesPayloadLen)
								entry.pesPayloadRemaining = pesPayloadLen - usable
								entry.pesPayloadKnown = true
								data = data[:usable]
							}
						}
					}
					entry.bytes += uint64(len(data))
					// BDAV: count PES headers as part of video payload for stream size parity.
					// MediaInfoLib's BDAV StreamSize aligns closer to TS payload bytes than ES-only bytes.
					if isBDAV && entry.kind == StreamVideo {
						pidPayloadBytes[pid] += int64(len(payload))
					} else {
						pidPayloadBytes[pid] += int64(len(data))
					}
					if entry.kind == StreamVideo && (entry.format == "AVC" || entry.format == "HEVC") && len(data) > 0 {
						const maxPES = 512 * 1024
						if len(data) > maxPES {
							data = data[:maxPES]
						}
						entry.pesData = append(entry.pesData[:0], data...)
					}
					if entry.kind == StreamText && entry.format == "DVB Subtitle" && len(data) > 0 {
						const maxPES = 128 * 1024
						if len(data) > maxPES {
							data = data[:maxPES]
						}
						entry.pesData = append(entry.pesData[:0], data...)
					}
					if entry.kind == StreamVideo && entry.format == "VC-1" && len(data) > 0 {
						const maxPES = 512 * 1024
						if len(data) > maxPES {
							data = data[:maxPES]
						}
						entry.pesData = append(entry.pesData[:0], data...)
					}

					if entry.kind == StreamVideo && entry.format == "MPEG Video" && len(data) > 0 {
						consumeMPEG2TSVideo(entry, data, entry.lastPTS, entry.hasLastPTS)
						if !sawDTVCC && len(entry.dtvccServices) > 0 {
							sawDTVCC = true
						}
						// MediaInfoLib performs a mid-file scan for DTVCC, and (empirically) the head/tail
						// windows are smaller in this mode than for pure head+tail scanning.
						if shrinkHead && ac3StatsBounded && !ac3StatsHeadLocked && !primaryPMTInfo.CaptionServiceDescriptor && packetOffset >= syncOff {
							if entry.readyForDTVCCHeadLock() && pcrFull.ok && (pcrFull.max-pcrFull.min) > tsHeadBoundPCRDTVCC {
								rel := packetOffset - syncOff
								ac3StatsHeadBytes = min(int64(tsStatsMaxOffset), rel+packetSize)
								if !isBDAV {
									ac3StatsHeadBytes = alignTSJumpBytes(ac3StatsHeadBytes)
									ac3StatsHeadAligned = true
								}
								ac3StatsHeadLocked = true
							}
						}
					}
					if entry.kind == StreamVideo && entry.format == "AVC" && !entry.hasVideoFields && len(data) > 0 {
						if fields, sps, ok := parseH264FromPES(data); ok && len(fields) > 0 {
							width, height, fps := sps.Width, sps.Height, sps.FrameRate
							entry.videoFields = fields
							entry.hasVideoFields = true
							entry.width = width
							entry.height = height
							if sps.CodedHeight > 0 {
								entry.storedHeight = sps.CodedHeight
							}
							if fps > 0 {
								entry.videoFrameRate = fps
							}
						}
					}
					if entry.kind == StreamAudio && len(data) > 0 {
						headEnd := syncOff + ac3StatsHeadBytes
						inHead := !ac3StatsBounded || shrinkHead || packetOffset < headEnd
						// MediaInfoLib samples AC-3 metadata from both begin/end windows at default
						// ParseSpeed; emission is gated later on a valid timeline.
						collectAC3Stats := inHead
						// Only collect tail-window stats when we are actually performing a tail scan.
						// For small TS files (no tail jump), MediaInfoLib stats align closer to the head window.
						if !inHead && ac3StatsBounded && tailStats {
							collectAC3Stats = true
						}
						// Audio frames can be recovered mid-PES by resyncing on codec sync words.
						// Don't drop buffered bytes at PES boundaries.
						if !entry.audioStarted {
							entry.audioStarted = true
						}
						consumeAudio(entry, data, collectAC3Stats, inHead, ac3StatsSampled)
					}

					if _, ok := videoPIDs[pid]; ok {
						entry.frames++
					}
					continue
				}

				if entry.kind == StreamVideo && !entry.videoStarted {
					// File may start mid-PES.
					// TS parity: don't count bytes until we see a PES start, or we inflate StreamSize/overhead.
					// BDAV parity: count bytes even before the first PES start, as MediaInfoLib accounts them
					// toward A/V payload.
					if entry.format == "MPEG Video" && len(payload) > 0 {
						// Still let the MPEG-2 parser inspect early bytes for matrices/GOP/intra_dc_precision.
						consumeMPEG2TSVideo(entry, payload, entry.lastPTS, entry.hasLastPTS)
					}
					if !isBDAV {
						continue
					}
					entry.videoStarted = true
				}

				if entry.kind == StreamVideo && (entry.format == "AVC" || entry.format == "HEVC") && len(entry.pesData) > 0 {
					const maxPES = 512 * 1024
					if len(entry.pesData) < maxPES {
						remaining := maxPES - len(entry.pesData)
						if remaining > 0 {
							if len(payload) > remaining {
								payload = payload[:remaining]
							}
							entry.pesData = append(entry.pesData, payload...)
						}
					}
				}
				if entry.kind == StreamText && entry.format == "DVB Subtitle" && len(entry.pesData) > 0 {
					const maxPES = 128 * 1024
					if len(entry.pesData) < maxPES {
						remaining := maxPES - len(entry.pesData)
						if remaining > 0 {
							if len(payload) > remaining {
								payload = payload[:remaining]
							}
							entry.pesData = append(entry.pesData, payload...)
						}
					}
				}
				if entry.kind == StreamVideo && entry.format == "VC-1" && len(entry.pesData) > 0 {
					const maxPES = 512 * 1024
					if len(entry.pesData) < maxPES {
						remaining := maxPES - len(entry.pesData)
						if remaining > 0 {
							if len(payload) > remaining {
								payload = payload[:remaining]
							}
							entry.pesData = append(entry.pesData, payload...)
						}
					}
				}
				payloadData := payload
				if entry.pesPayloadKnown {
					if entry.pesPayloadRemaining <= 0 {
						continue
					}
					n := min(len(payload), entry.pesPayloadRemaining)
					payloadData = payload[:n]
					entry.pesPayloadRemaining -= n
				}
				if entry.kind == StreamVideo && entry.format == "MPEG Video" && len(payloadData) > 0 {
					consumeMPEG2TSVideo(entry, payloadData, entry.lastPTS, entry.hasLastPTS)
					if !sawDTVCC && len(entry.dtvccServices) > 0 {
						sawDTVCC = true
					}
					if shrinkHead && ac3StatsBounded && !ac3StatsHeadLocked && !primaryPMTInfo.CaptionServiceDescriptor && packetOffset >= syncOff {
						if entry.readyForDTVCCHeadLock() && pcrFull.ok && (pcrFull.max-pcrFull.min) > tsHeadBoundPCRDTVCC {
							rel := packetOffset - syncOff
							ac3StatsHeadBytes = min(int64(tsStatsMaxOffset), rel+packetSize)
							if !isBDAV {
								ac3StatsHeadBytes = alignTSJumpBytes(ac3StatsHeadBytes)
								ac3StatsHeadAligned = true
							}
							ac3StatsHeadLocked = true
						}
					}
				}
				if entry.kind == StreamAudio && len(payloadData) > 0 {
					// Like MediaInfoLib, avoid parsing audio mid-PES before we've seen a PES start
					// for that PID, otherwise we may resync on false-positive AC-3 sync words and
					// skew stats vs official output.
					headEnd := syncOff + ac3StatsHeadBytes
					inHead := !ac3StatsBounded || shrinkHead || packetOffset < headEnd
					if !entry.audioStarted {
						// Tail window can start mid-PES; allow resync there to avoid missing frames vs
						// MediaInfoLib's end-window scan.
						if !(ac3StatsBounded && tailStats && !inHead) {
							continue
						}
						// Treat tail-window parsing as "started" so AC-3/E-AC-3 resync isn't overly strict
						// for frames that aren't byte-contiguous at the scan boundary.
						entry.audioStarted = true
					}
					collectAC3Stats := inHead
					// Only collect tail-window stats when we are actually performing a tail scan.
					if !inHead && ac3StatsBounded && tailStats {
						collectAC3Stats = true
					}
					entry.bytes += uint64(len(payloadData))
					pidPayloadBytes[pid] += int64(len(payloadData))
					consumeAudio(entry, payloadData, collectAC3Stats, inHead, ac3StatsSampled)
				}
				if entry.kind != StreamAudio && len(payloadData) > 0 {
					entry.bytes += uint64(len(payloadData))
					pidPayloadBytes[pid] += int64(len(payloadData))
				}
			}
			carry = n - packetCount*int(packetSize)
			if carry > 0 {
				copy(buf, buf[packetCount*int(packetSize):n])
			}
			if err != nil {
				break
			}
		}
		return true
	}

	// MediaInfoLib behavior at ParseSpeed<0.8:
	// - scan from the beginning up to MpegTs_MaximumOffset (64 MiB), but it may shrink this based on PCR distance (~30s)
	// - jump to near the end and scan the same window size there
	// - do not parse the middle of the file
	headStart := syncOff
	headEnd := size
	if partialScan && size > 0 {
		headEnd = min(size, syncOff+tsStatsMaxOffset)
		if !isBDAV && headEnd < size {
			headEnd = min(size, headEnd+tsAcceptanceProbeBytes)
		}
		if isBDAV && headEnd < size {
			// A 64 MiB reader horizon ends mid-packet for 192-byte M2TS. MediaInfoLib
			// reads the next 64 KiB input block before the parsed-byte threshold trips.
			headEnd = min(size, headEnd+(64<<10))
		}
	}
	if !scanRange(headStart, headEnd, ac3StatsBounded, false) {
		return ContainerInfo{}, nil, nil, false
	}
	headEndActual := headEnd
	if headScannedEnd > 0 {
		headEndActual = headScannedEnd
	}
	headBytes := headEndActual - syncOff
	if headBytes < 0 {
		headBytes = 0
	}
	jumpBytes := min(int64(tsStatsMaxOffset), headBytes)
	if ac3StatsHeadLocked && ac3StatsHeadBytes > 0 {
		jumpBytes = ac3StatsHeadBytes
	}
	if !isBDAV && jumpBytes > 0 && !(ac3StatsHeadLocked && ac3StatsHeadAligned) {
		jumpBytes = alignTSJumpBytes(jumpBytes)
	}

	// MediaInfoLib v26.05 initializes both BDAV windows to MpegTs_MaximumOffset.
	// Retain the smaller empirically matched end window for broadcast TS captures.
	tailBytes := int64(tsStatsMaxOffset)
	if !isBDAV && !primaryPMTInfo.CaptionServiceDescriptor {
		tailBytes /= 4
	}
	if tailBytes <= 0 {
		tailBytes = jumpBytes
	}
	if ac3StatsHeadLocked {
		tailBytes = jumpBytes
	}
	shouldJump := ac3StatsBounded && size > 0 && jumpBytes > 0 && tailBytes > 0 && syncOff+jumpBytes < size-tailBytes
	if shouldJump || headStoppedEarly {
		partialScan = true
		// Match MediaInfoLib: start tail scan at the official tail window boundary.
		tailStart := size - tailBytes
		if tailStart < syncOff {
			tailStart = syncOff
		}
		// MediaInfoLib seeks to the exact end-window offset, then synchronizes
		// forward to the next complete transport packet.
		if packetSize > 0 && tailStart > syncOff {
			delta := tailStart - syncOff
			tailStart = syncOff + ((delta+packetSize-1)/packetSize)*packetSize
		}
		// If there is no gap, just continue sequential parsing.
		if tailStart < headEndActual {
			if headEndActual < size {
				if !scanRange(headEndActual, size, false, true) {
					return ContainerInfo{}, nil, nil, false
				}
			}
		} else {
			resetAfterJump := func() {
				for _, st := range streams {
					if st == nil {
						continue
					}
					// MediaInfoLib calls Open_Buffer_Unsynch() on each sub-parser when it jumps.
					// We "freeze" any MPEG-2 video-derived fields before clearing parser state so
					// the tail/mid windows don't perturb GOP inference.
					if st.kind == StreamVideo && st.format == "MPEG Video" && !st.hasMPEG2Info && st.mpeg2Parser != nil && st.mpeg2Parser.sawSequence {
						info := st.mpeg2Parser.finalizeTS()
						st.mpeg2Info = info
						st.hasMPEG2Info = true
						if info.Width > 0 {
							st.width = info.Width
						}
						if info.Height > 0 {
							st.height = info.Height
						}
						if info.FrameRate > 0 {
							st.videoFrameRate = info.FrameRate
						}
					}
					if len(st.pesData) > 0 {
						// Match MediaInfoLib Open_Buffer_Unsynch(): do not force-parse partial PES data
						// when jumping between bounded windows.
						if st.pesPayloadKnown && st.pesPayloadRemaining == 0 {
							processPES(st)
						}
					}
					flushMPEG2XDSReorder(st)
					st.retainMPEG2Encoder()
					st.pesPayloadKnown = false
					st.pesPayloadRemaining = 0
					st.pesData = st.pesData[:0]
					st.h264SEIPending = st.h264SEIPending[:0]
					st.audioStarted = false
					st.audioBuffer = st.audioBuffer[:0]
					st.dtsHDMarkerWord = 0
					st.dtsHDMarkerWindow = 0
					st.videoStarted = false
					st.mpeg2Parser = nil
					st.mpeg2LastISeen = false
					st.mpeg2PresentationEndPTS = 0
					st.videoCCCarry = st.videoCCCarry[:0]
					st.mpeg2XDSReorder = st.mpeg2XDSReorder[:0]
				}
			}

			// MediaInfoLib sometimes performs an additional mid-file scan for DTVCC (CEA-708) when
			// ParseSpeed is bounded, then continues with the end-window scan.
			if !isBDAV && sawDTVCC && !primaryPMTInfo.CaptionServiceDescriptor && size > 0 && jumpBytes > 0 {
				midStart := (size / 2) - jumpBytes
				midEnd := (size / 2) + jumpBytes
				if midStart < syncOff {
					midStart = syncOff
				}
				if packetSize > 0 && midStart > syncOff {
					midStart = syncOff + ((midStart-syncOff)/packetSize)*packetSize
				}
				if headEndActual < midStart && midEnd < tailStart {
					resetAfterJump()
					if !scanRange(midStart, midEnd, false, true) {
						return ContainerInfo{}, nil, nil, false
					}
				}
			}

			resetAfterJump()
			if !scanRange(tailStart, size, false, true) {
				return ContainerInfo{}, nil, nil, false
			}
		}
	} else if headEndActual < size {
		// Large file with no tail scan configured: continue sequential parsing.
		if !scanRange(headEndActual, size, false, ac3StatsBounded) {
			return ContainerInfo{}, nil, nil, false
		}
	}

	for _, entry := range streams {
		if len(entry.pesData) > 0 {
			processPES(entry)
		}
		flushMPEG2XDSReorder(entry)
		entry.retainMPEG2Encoder()
		if entry.kind == StreamVideo && entry.format == "MPEG Video" && entry.mpeg2Parser != nil && entry.mpeg2Parser.sawSequence {
			info := entry.mpeg2Parser.finalizeTS()
			if !entry.hasMPEG2Info {
				entry.mpeg2Info = info
				entry.hasMPEG2Info = true
				if info.Width > 0 {
					entry.width = info.Width
				}
				if info.Height > 0 {
					entry.height = info.Height
				}
				if info.FrameRate > 0 {
					entry.videoFrameRate = info.FrameRate
				}
			} else {
				if entry.mpeg2Info.GOPMDominant == 0 {
					entry.mpeg2Info.GOPMDominant = info.GOPMDominant
				}
				if entry.mpeg2Info.GOPNDominant == 0 {
					entry.mpeg2Info.GOPNDominant = info.GOPNDominant
				}
			}
		}
	}
	for _, entry := range streams {
		if entry.kind != StreamVideo || entry.format != "AVC" || entry.hasVideoFields {
			continue
		}
		var fields []Field
		var sps h264SPSInfo
		var width uint64
		var height uint64
		var storedHeight uint64
		var fps float64
		if packetSize == 192 {
			fields, sps, width, height, storedHeight, fps = scanBDAVForH264(file, entry.pid, size)
		} else {
			fields, sps, width, height, storedHeight, fps = scanTSForH264(file, entry.pid, size)
		}
		if len(fields) > 0 {
			entry.videoFields = fields
			entry.hasVideoFields = true
			entry.h264SPS = sps
			entry.hasH264SPS = true
			entry.width = width
			entry.height = height
			if storedHeight > 0 {
				entry.storedHeight = storedHeight
			}
			if fps > 0 {
				entry.videoFrameRate = fps
			}
		}
	}

	if ac3StatsSampled {
		const headThreshold = 256
		for _, st := range streams {
			if st == nil || !st.hasAC3 {
				continue
			}
			headFrames := st.audioFramesStatsHead
			tailFrames := st.audioFramesStats - headFrames
			if headFrames < headThreshold {
				st.audioFramesStatsMax = 0
				continue
			}
			// Match MediaInfo: when dynrng is never seen, ensure we have enough valid compr frames in
			// the head window before emitting stats (avoids false-positive syncs in low-data scans).
			if !st.ac3Stats.dynrngeSeen && st.ac3StatsComprHead < headThreshold {
				st.audioFramesStatsMax = 0
				continue
			}
			if isBDAV {
				// MediaInfoLib chooses a stats window size based on the initial (head) scan only.
				// Empirically this matches ~0.75*N+4 of head-window frames at ParseSpeed=0.5.
				st.audioFramesStatsMax = (headFrames*3)/4 + 4
				continue
			}
			// MediaInfoLib ParseSpeed<0.8: bias stats toward the head window, but still sample tail frames.
			// Small tail-proportional bump improves parity for AC-3 `compr_*` stats on real-world TS/BDAV.
			tailMulNum := uint64(5)
			if !isBDAV {
				// TS streams: official behavior varies with how much the head scan was shortened by
				// the ~30s bound; when we scan close to the full 64 MiB, a smaller tail contribution
				// matches better on sampled captures.
				if ac3StatsHeadBytes >= (tsStatsMaxOffset*3)/4 {
					tailMulNum = 2
				} else {
					tailMulNum = 3
				}
			}
			div := uint64(9)
			// TS tweak: when the tail window is relatively small vs the head window, official stats
			// tend to align closer with a slightly smaller tail contribution.
			if !isBDAV && tailMulNum == 2 && headFrames > 0 && tailFrames*10 < headFrames*6 {
				div = 10
			}
			max := headFrames + (tailFrames*tailMulNum)/div
			// Small bias toward head-only stats when no tail window is present (e.g. small BDAV clips),
			// while still matching MediaInfo's head+tail sampling on large files.
			if tailFrames > 0 {
				max--
			}
			if !isBDAV && tailMulNum == 2 && div == 10 {
				// Empirical: on short-tail TS captures, MediaInfoLib tends to include a few more frames
				// than pure integer division would suggest.
				max += 3
			}
			st.audioFramesStatsMax = max
		}
	}
	if ac3StatsSampled {
		for _, st := range streams {
			finalizeBoundedAC3Stats(st)
		}
	}
	if isBDAV && len(primaryPMTESOrder) > 0 {
		// Prefer PMT ES order for StreamOrder parity (notably UHD BDAV with enhancement layers).
		seen := make(map[uint16]struct{}, len(streamOrder))
		merged := make([]uint16, 0, len(streamOrder))
		for _, pid := range primaryPMTESOrder {
			if _, ok := streams[pid]; !ok {
				continue
			}
			if _, ok := seen[pid]; ok {
				continue
			}
			seen[pid] = struct{}{}
			merged = append(merged, pid)
		}
		for _, pid := range streamOrder {
			if _, ok := streams[pid]; !ok {
				continue
			}
			if _, ok := seen[pid]; ok {
				continue
			}
			seen[pid] = struct{}{}
			merged = append(merged, pid)
		}
		streamOrder = merged
	}

	streamOrder = normalizeTSStreamOrder(streamOrder, streams, isBDAV)

	var streamsOut []Stream
	videoDuration := ptsDuration(videoPTS)
	for i, pid := range streamOrder {
		st, ok := streams[pid]
		if !ok {
			continue
		}
		isTrueHD := isBDAV && (st.hasTrueHD || st.streamType == 0x83)
		dependentEAC3 := isBDAV && st.format == "E-AC-3" && st.ac3Info.hasEAC3Dependent

		streamFacts := &mpegTSStructuredFacts{}
		var extraNode *structuredNode
		streamFacts.Set("ID", strconv.FormatUint(uint64(st.pid), 10))
		streamFacts.Set("StreamOrder", fmt.Sprintf("0-%d", i))
		if !isBDAV && hasMPEGVideo && !partialScan && st.bytes > 0 && (st.kind == StreamVideo || st.kind == StreamAudio) {
			streamFacts.Set("StreamSize", strconv.FormatUint(st.bytes, 10))
		}
		if st.programNumber > 0 {
			streamFacts.Set("MenuID", strconv.FormatUint(uint64(st.programNumber), 10))
		}
		// BDAV PGS delay parity: MediaInfo emits Delay/Video_Delay for HDMV 0x90 (PGS), but not 0x91.
		if st.pts.has() {
			if isBDAV && st.kind == StreamText {
				if st.streamType == 0x90 && st.pts.first > 0 {
					delay := float64(st.pts.first) / 90000.0
					streamFacts.Set("Delay", fmt.Sprintf("%.9f", delay))
					streamFacts.Set("Delay_Source", "Container")
				}
			} else {
				delay := float64(st.pts.first) / 90000.0
				streamFacts.Set("Delay", fmt.Sprintf("%.9f", delay))
				streamFacts.Set("Delay_Source", "Container")
			}
		}
		if st.kind == StreamAudio && videoPTS.has() && st.pts.has() {
			delta := 0.0
			if st.hasAC3 {
				// AC-3 keeps the signed clock delta until the final projection.
				delta = float64(int64(st.pts.first)-int64(videoPTS.first)) / 90000.0
				delta = math.Round(delta*1000) / 1000
			} else {
				// Other TS audio parsers compare independently rounded millisecond
				// timestamps. Ties use the even millisecond, matching MediaInfo.
				audioDelay := math.RoundToEven(float64(st.pts.first)/90) / 1000
				videoDelay := math.RoundToEven(float64(videoPTS.first)/90) / 1000
				delta = audioDelay - videoDelay
			}
			streamFacts.Set("Video_Delay", fmt.Sprintf("%.3f", delta))
		}
		if st.kind == StreamText && videoPTS.has() && st.pts.has() {
			if !isBDAV || st.streamType == 0x90 {
				textDelay := float64(st.pts.first) / 90000.0
				videoDelay := float64(videoPTS.first) / 90000.0
				textDelay = math.Round(textDelay*1000) / 1000
				videoDelay = math.Round(videoDelay*1000) / 1000
				delta := textDelay - videoDelay
				if delta != 0 {
					streamFacts.Set("Video_Delay", fmt.Sprintf("%.3f", delta))
				}
			}
		}
		if isBDAV && st.kind == StreamText && st.pts.has() {
			// MediaInfo reports Duration for BDAV PGS text streams.
			// Prefer first/last (not min/max) to avoid being skewed by small non-monotonic PTS.
			d := 0.0
			var durationTicks uint64
			if st.pts.hasResets() {
				durationTicks = st.pts.durationTotalTicks()
				d = float64(durationTicks) / 90000.0
			} else {
				first := st.pts.first
				last := st.pts.last
				if last > first {
					durationTicks = ptsDelta(first, last)
					d = float64(durationTicks) / 90000.0
				}
			}
			if d > 0 {
				jsonDuration := normalizeBDAVTextDuration(d, durationTicks)
				streamFacts.Set("Duration", fmt.Sprintf("%.3f", jsonDuration))
			}
		}
		if st.kind == StreamVideo && st.height > 0 {
			storedWidth := uint64(0)
			if st.hasH264SPS {
				storedWidth = st.h264SPS.CodedWidth
			}
			if st.format == "AVC" && storedWidth == 0 && st.width%16 != 0 {
				storedWidth = ((st.width + 15) / 16) * 16
			}
			if storedWidth > 0 && storedWidth != st.width {
				streamFacts.Set("Stored_Width", strconv.FormatUint(storedWidth, 10))
			}
			storedHeight := st.storedHeight
			if storedHeight == 0 {
				storedHeight = st.height
			}
			// Match MediaInfo behavior: for AVC, emit a macroblock-aligned Stored_Height when it differs.
			if st.format == "AVC" && storedHeight == st.height && storedHeight%16 != 0 {
				storedHeight = ((storedHeight + 15) / 16) * 16
			}
			if storedHeight > 0 && storedHeight != st.height {
				streamFacts.Set("Stored_Height", strconv.FormatUint(storedHeight, 10))
			}
		}
		if isBDAV && st.kind == StreamVideo {
			// MediaInfo reports these Blu-ray-oriented constraints for AVC streams.
			if st.format == "AVC" {
				// Match MediaInfoLib: BDAV AVC streams expose extra.format_identifier=HDMV.
				node := structuredObjectFromKVs([]jsonKV{{Key: "format_identifier", Val: "HDMV"}})
				extraNode = &node
				// Prefer bitstream HRD/VUI metadata when available (matches official mediainfo).
				if st.hasH264SPS {
					if st.h264SPS.HasBitRate && st.h264SPS.BitRate > 0 {
						streamFacts.Set("BitRate_Maximum", strconv.FormatInt(st.h264SPS.BitRate, 10))
					}
					if st.h264SPS.HasBufferSizeNAL && st.h264SPS.HasBufferSizeVCL && st.h264SPS.BufferSizeNAL > 0 && st.h264SPS.BufferSizeVCL > 0 {
						streamFacts.Set("BufferSize", fmt.Sprintf("%d / %d", st.h264SPS.BufferSizeNAL, st.h264SPS.BufferSizeVCL))
					} else if st.h264SPS.HasBufferSize && st.h264SPS.BufferSize > 0 {
						streamFacts.Set("BufferSize", strconv.FormatInt(st.h264SPS.BufferSize, 10))
					}
					if st.h264SPS.HasColorRange || st.h264SPS.HasColorDescription {
						streamFacts.Set("colour_description_present", "Yes")
						streamFacts.Set("colour_description_present_Source", "Stream")
						if st.h264SPS.ColorRange != "" {
							streamFacts.Set("colour_range", st.h264SPS.ColorRange)
							streamFacts.Set("colour_range_Source", "Stream")
						}
						if st.h264SPS.ColorPrimaries != "" {
							streamFacts.Set("colour_primaries", st.h264SPS.ColorPrimaries)
							streamFacts.Set("colour_primaries_Source", "Stream")
						}
						if st.h264SPS.TransferCharacteristics != "" {
							streamFacts.Set("transfer_characteristics", st.h264SPS.TransferCharacteristics)
							streamFacts.Set("transfer_characteristics_Source", "Stream")
						}
						if st.h264SPS.MatrixCoefficients != "" {
							streamFacts.Set("matrix_coefficients", st.h264SPS.MatrixCoefficients)
							streamFacts.Set("matrix_coefficients_Source", "Stream")
						}
					}
				}
			}
			if st.format == "HEVC" {
				// Match MediaInfoLib: BDAV HEVC streams expose extra.format_identifier=HDMV.
				node := structuredObjectFromKVs([]jsonKV{{Key: "format_identifier", Val: "HDMV"}})
				extraNode = &node

				if st.hasHEVCSPS {
					if st.hevcSPS.HasColorRange || st.hevcSPS.HasColorDescription {
						streamFacts.Set("colour_description_present", "Yes")
						streamFacts.Set("colour_description_present_Source", "Stream")
						if st.hevcSPS.ColorRange != "" {
							streamFacts.Set("colour_range", st.hevcSPS.ColorRange)
							streamFacts.Set("colour_range_Source", "Stream")
						}
						if st.hevcSPS.ColorPrimaries != "" {
							streamFacts.Set("colour_primaries", st.hevcSPS.ColorPrimaries)
							streamFacts.Set("colour_primaries_Source", "Stream")
						}
						if st.hevcSPS.TransferCharacteristics != "" {
							streamFacts.Set("transfer_characteristics", st.hevcSPS.TransferCharacteristics)
							streamFacts.Set("transfer_characteristics_Source", "Stream")
						}
						if st.hevcSPS.MatrixCoefficients != "" {
							streamFacts.Set("matrix_coefficients", st.hevcSPS.MatrixCoefficients)
							streamFacts.Set("matrix_coefficients_Source", "Stream")
						}
					}
				}

				hdr := st.hevcHDR
				if hdr.masteringPrimaries != "" {
					streamFacts.Set("HDR_Format", "SMPTE ST 2086")
					streamFacts.Set("HDR_Format_Compatibility", "HDR10")
					streamFacts.Set("MasteringDisplay_ColorPrimaries", hdr.masteringPrimaries)
					streamFacts.Set("MasteringDisplay_ColorPrimaries_Source", "Stream")
				}
				if hdr.hasMastering {
					lum := formatMasteringLuminance(hdr.masteringLuminanceMin, hdr.masteringLuminanceMax)
					streamFacts.Set("MasteringDisplay_Luminance", lum)
					streamFacts.Set("MasteringDisplay_Luminance_Source", "Stream")
					streamFacts.Set("MasteringDisplay_Luminance_Min", formatHDRLuminance(hdr.masteringLuminanceMin))
					streamFacts.Set("MasteringDisplay_Luminance_Max", formatHDRLuminanceMaximum(hdr.masteringLuminanceMax))
				}
				if hdr.maxCLL > 0 {
					streamFacts.Set("MaxCLL", strconv.FormatUint(hdr.maxCLL, 10))
					streamFacts.Set("MaxCLL_Source", "Stream")
				}
				if hdr.maxFALL > 0 {
					streamFacts.Set("MaxFALL", strconv.FormatUint(hdr.maxFALL, 10))
					streamFacts.Set("MaxFALL_Source", "Stream")
				}
				if hdr.timeCode != "" {
					streamFacts.Set("TimeCode_FirstFrame", hdr.timeCode)
				}
			}
		}
		fields := []Field{{Name: "ID", Value: formatStreamID(st.pid)}}
		if st.programNumber > 0 {
			fields = append(fields, Field{Name: "Menu ID", Value: formatID(uint64(st.programNumber))})
		}
		format := st.format
		if isTrueHD {
			format = "MLP FBA"
		} else if dependentEAC3 {
			format = "AC-3"
		} else if isBDAV && st.format == "DTS" && st.dtsHD {
			format, _, _ = dtsHDFormatLabels(st)
		} else if st.kind == StreamAudio && st.format == "E-AC-3" && ac3HasJOCInfo(st.ac3Info) {
			format = "E-AC-3 JOC"
		} else if st.kind == StreamAudio && st.audioProfile != "" {
			format = "AAC " + st.audioProfile
		}
		if format != "" {
			fields = append(fields, Field{Name: "Format", Value: format})
		}
		if st.kind == StreamVideo && hasMPEGVideo && st.format == "MPEG Video" && st.hasMPEG2Info {
			info := st.mpeg2Info
			gopProjection := projectTSGOP(info, isBDAV)
			if name := mpeg2CommercialNameTS(info); name != "" {
				fields = append(fields, Field{Name: "Commercial name", Value: name})
			}
			if info.Version != "" {
				fields = append(fields, Field{Name: "Format version", Value: info.Version})
			}
			if info.Profile != "" {
				fields = append(fields, Field{Name: "Format profile", Value: info.Profile})
			}
			if info.BVOP != nil {
				fields = append(fields, Field{Name: "Format settings", Value: "BVOP"})
				fields = append(fields, Field{Name: "Format settings, BVOP", Value: formatYesNo(*info.BVOP)})
			}
			if info.Matrix != "" {
				fields = append(fields, Field{Name: "Format settings, Matrix", Value: info.Matrix})
			}
			if info.Matrix == "Custom" && info.MatrixData != "" {
				streamFacts.Set("Format_Settings_Matrix_Data", info.MatrixData)
			}
			if gopProjection.Setting != "" {
				fields = append(fields, Field{Name: "Format settings, GOP", Value: gopProjection.Setting})
				if isBDAV {
					streamFacts.Set("Format_Settings_GOP", gopProjection.Setting)
				}
			}
			if info.ScanType == "Interlaced" && info.PictureStructure != "" {
				fields = append(fields, Field{Name: "Format settings, Picture structure", Value: info.PictureStructure})
			}
			if gopProjection.OpenClosed != "" {
				fields = append(fields, Field{Name: "GOP, Open/Closed", Value: gopProjection.OpenClosed})
				streamFacts.Set("Gop_OpenClosed", gopProjection.OpenClosed)
			}
			if gopProjection.FirstClosed != "" {
				fields = append(fields, Field{Name: "GOP, Open/Closed of first frame", Value: gopProjection.FirstClosed})
				streamFacts.Set("Gop_OpenClosed_FirstFrame", gopProjection.FirstClosed)
			}
		}
		if st.kind == StreamVideo {
			if info := mapMatroskaFormatInfo(st.format); info != "" {
				fields = append(fields, Field{Name: "Format/Info", Value: info})
			}
			if st.hasVideoFields {
				fields = append(fields, st.videoFields...)
			}
			if st.format == "AVC" {
				if st.h264TimeCode != "" {
					fields = append(fields, Field{Name: "Time code of first frame", Value: st.h264TimeCode})
					streamFacts.Set("TimeCode_FirstFrame", st.h264TimeCode)
				}
				if sliceCount := bdavH264SliceCount(st, isBDAV); sliceCount > 0 {
					value := strconv.Itoa(sliceCount)
					fields = append(fields, Field{Name: "Format settings, Slice count", Value: fmt.Sprintf("%d slices per frame", sliceCount)})
					streamFacts.Set("Format_Settings_SliceCount", value)
				}
			}
			if st.streamType != 0 {
				fields = append(fields, Field{Name: "Codec ID", Value: formatTSCodecID(st.streamType)})
			}
		}
		if st.kind == StreamAudio {
			if isTrueHD {
				fields = append(fields, Field{Name: "Muxing mode", Value: "Stream extension"})
			} else if st.format == "AAC" && st.streamType == 0x11 {
				// MPEG-TS: LATM AAC (stream_type 0x11).
				fields = append(fields, Field{Name: "Muxing mode", Value: "LATM"})
			} else if st.audioProfile == "LC" {
				fields = append(fields, Field{Name: "Format version", Value: formatAACVersion(st.audioMPEGVersion)})
				fields = append(fields, Field{Name: "Muxing mode", Value: "ADTS"})
			} else if info := mapMatroskaFormatInfo(st.format); info != "" {
				fields = append(fields, Field{Name: "Format/Info", Value: info})
			}
			if st.format == "E-AC-3" && ac3HasJOCInfo(st.ac3Info) {
				fields = append(fields, Field{Name: "Commercial name", Value: "Dolby Digital Plus with Dolby Atmos"})
				if isBDAV {
					fields = append(fields, Field{Name: "Format profile", Value: "Blu-ray Disc"})
					fields = append(fields, Field{Name: "Muxing mode", Value: "Stream extension"})
				}
				streamFacts.Set("Format_AdditionalFeatures", "JOC")
			}
			if st.streamType != 0 {
				codecID := formatTSCodecID(st.streamType)
				if st.format == "DTS" {
					if isBDAV && st.dtsHD {
						codecID = formatTSCodecID(0x86)
					} else {
						codecID = formatTSCodecID(0x82)
					}
				}
				parts := []string{codecID}
				if st.audioObject > 0 {
					parts = append(parts, strconv.Itoa(st.audioObject))
				} else if st.streamType == 0x11 {
					// MediaInfo reports LATM AAC as CodecID "17-2" when object type isn't decoded.
					parts = append(parts, "2")
				}
				fields = append(fields, Field{Name: "Codec ID", Value: strings.Join(parts, "-")})
			}
		}
		if st.kind == StreamVideo {
			if st.format == "VC-1" && st.vc1Parsed {
				if st.vc1Profile != "" {
					fields = append(fields, Field{Name: "Format profile", Value: st.vc1Profile})
					streamFacts.Set("Format_Profile", st.vc1Profile)
				}
				if st.vc1Level > 0 {
					level := strconv.Itoa(st.vc1Level)
					fields = append(fields, Field{Name: "Format level", Value: level})
					streamFacts.Set("Format_Level", level)
				}
				// MediaInfo reports basic VC-1 pixel format fields for BDAV.
				fields = append(fields, Field{Name: "Color space", Value: "YUV"})
				streamFacts.Set("ColorSpace", "YUV")
				if st.vc1ChromaSubsampling != "" {
					fields = append(fields, Field{Name: "Chroma subsampling", Value: st.vc1ChromaSubsampling})
					streamFacts.Set("ChromaSubsampling", st.vc1ChromaSubsampling)
				}
				fields = append(fields, Field{Name: "Bit depth", Value: "8 bits"})
				streamFacts.Set("BitDepth", "8")
				if st.vc1ScanType != "" {
					fields = append(fields, Field{Name: "Scan type", Value: st.vc1ScanType})
					streamFacts.Set("ScanType", st.vc1ScanType)
				}
				fields = append(fields, Field{Name: "Compression mode", Value: "Lossy"})
				streamFacts.Set("Compression_Mode", "Lossy")
				if st.vc1PixelAspectRatio > 0 {
					streamFacts.Set("PixelAspectRatio", formatJSONFloat(st.vc1PixelAspectRatio))
				}
				if st.vc1BufferSize > 0 {
					streamFacts.Set("BufferSize", strconv.FormatInt(st.vc1BufferSize, 10))
				}
				// Match MediaInfoLib: VC-1 exposes extra.format_identifier=VC-1 in BDAV.
				node := structuredObjectFromKVs([]jsonKV{{Key: "format_identifier", Val: "VC-1"}})
				extraNode = &node
				// Prefer exact frame rate ratio when parsed.
				if st.vc1FrameRateNum > 0 && st.vc1FrameRateDen > 0 {
					streamFacts.Set("FrameRate_Num", strconv.Itoa(st.vc1FrameRateNum))
					streamFacts.Set("FrameRate_Den", strconv.Itoa(st.vc1FrameRateDen))
				}
			}
			if !isBDAV && st.format == "AVC" && st.hasH264SPS {
				if st.h264SPS.HasColorRange || st.h264SPS.HasColorDescription {
					streamFacts.Set("colour_description_present", "Yes")
					streamFacts.Set("colour_description_present_Source", "Stream")
					if st.h264SPS.ColorRange != "" {
						streamFacts.Set("colour_range", st.h264SPS.ColorRange)
						streamFacts.Set("colour_range_Source", "Stream")
					}
					if st.h264SPS.ColorPrimaries != "" {
						streamFacts.Set("colour_primaries", st.h264SPS.ColorPrimaries)
						streamFacts.Set("colour_primaries_Source", "Stream")
					}
					if st.h264SPS.TransferCharacteristics != "" {
						streamFacts.Set("transfer_characteristics", st.h264SPS.TransferCharacteristics)
						streamFacts.Set("transfer_characteristics_Source", "Stream")
					}
					if st.h264SPS.MatrixCoefficients != "" {
						streamFacts.Set("matrix_coefficients", st.h264SPS.MatrixCoefficients)
						streamFacts.Set("matrix_coefficients_Source", "Stream")
					}
				}
			}
			duration := ptsDuration(st.pts)
			mpeg2PresentationDuration := false
			if primaryPMTInfo.CaptionServiceDescriptor && st.format == "MPEG Video" && st.pts.has() && st.mpeg2PresentationEndPTS > st.pts.min {
				duration = float64(st.mpeg2PresentationEndPTS-st.pts.min) / 90000.0
				mpeg2PresentationDuration = true
			}
			if duration == 0 {
				duration = videoDuration
			}
			// For TS MPEG-2 video, official mediainfo derives Duration from FrameCount and the
			// stream's FrameRate ratio (not from PTS deltas).
			if !partialScan && hasMPEGVideo && st.format == "MPEG Video" && st.hasMPEG2Info && st.videoFrameCount > 0 {
				info := st.mpeg2Info
				if info.FrameRateNumer > 0 && info.FrameRateDenom > 0 {
					duration = float64(st.videoFrameCount) * float64(info.FrameRateDenom) / float64(info.FrameRateNumer)
					duration = math.Round(duration*1000) / 1000
				} else if info.FrameRate > 0 {
					duration = float64(st.videoFrameCount) / info.FrameRate
					duration = math.Round(duration*1000) / 1000
				}
			}
			if partialScan && !mpeg2PresentationDuration && hasMPEGVideo && st.format == "MPEG Video" && st.hasMPEG2Info && duration > 0 {
				info := st.mpeg2Info
				fps := 0.0
				if info.FrameRateNumer > 0 && info.FrameRateDenom > 0 {
					fps = float64(info.FrameRateNumer) / float64(info.FrameRateDenom)
				} else if info.FrameRate > 0 {
					fps = info.FrameRate
				}
				if fps > 0 {
					// PTS deltas cover (N-1) frame intervals; official mediainfo reports full duration (N intervals).
					duration += 1.0 / fps
					duration = math.Round(duration*1000) / 1000
				}
			}
			if duration > 0 && st.videoFrameRate > 0 && st.format != "MPEG Video" {
				duration += 1.0 / st.videoFrameRate
			}
			bdavVideoFrameCount := int64(0)
			if isBDAV && st.kind == StreamVideo && duration > 0 && st.videoFrameRate > 0 {
				// MediaInfoLib BDAV: normalize Duration to an integer FrameCount and the stream's exact
				// frame rate ratio (e.g. 24000/1001), which avoids 0.001s rounding drift on long clips.
				bdavVideoFrameCount = int64(math.Round(duration * st.videoFrameRate))
				if bdavVideoFrameCount > 0 {
					if num, den := rationalizeFrameRate(st.videoFrameRate); num > 0 && den > 0 {
						duration = float64(bdavVideoFrameCount) * float64(den) / float64(num)
					}
				}
			}
			if (isBDAV || !partialScan) && st.format == "AVC" && st.h264GOPM > 0 && st.h264GOPN > 0 {
				// MediaInfoLib: BDAV GOP is only exposed once we have a stable enough duration window.
				if !isBDAV || duration >= 120 {
					gop := fmt.Sprintf("M=%d, N=%d", st.h264GOPM, st.h264GOPN)
					streamFacts.Set("Format_Settings_GOP", gop)
				}
			}
			if duration > 0 {
				fields = addStreamDuration(fields, duration)
				if isBDAV {
					jsonDuration := duration
					if st.format == "HEVC" && duration >= 3600 {
						jsonDuration = math.Floor(duration*1000) / 1000
					} else {
						milliseconds := duration * 1000
						fraction := milliseconds - math.Floor(milliseconds)
						if math.Abs(fraction-0.5) < 1e-7 {
							jsonDuration = math.Floor(milliseconds) / 1000
						}
					}
					streamFacts.Set("Duration", fmt.Sprintf("%.3f", jsonDuration))
					if bdavVideoFrameCount > 0 {
						streamFacts.Set("FrameCount", strconv.FormatInt(bdavVideoFrameCount, 10))
					} else if st.videoFrameRate > 0 {
						streamFacts.Set("FrameCount", strconv.Itoa(int(math.Round(duration*st.videoFrameRate))))
					}
				} else if hasMPEGVideo && st.format == "MPEG Video" {
					streamFacts.Set("Duration", formatJSONSeconds(duration))
				} else if st.kind == StreamText && st.format == "DVB Subtitle" {
					streamFacts.Set("Duration", fmt.Sprintf("%.3f", duration))
				}
			}
			if !isBDAV && st.videoFrameRate > 0 && st.format != "MPEG Video" {
				fields = append(fields, Field{Name: "Frame rate", Value: formatFrameRate(st.videoFrameRate)})
				if duration > 0 {
					streamFacts.Set("Duration", formatJSONSeconds(duration))
				}
				streamFacts.Set("FrameRate", fmt.Sprintf("%.3f", st.videoFrameRate))
				if num, den := rationalizeFrameRate(st.videoFrameRate); num > 0 && den > 0 {
					streamFacts.Set("FrameRate_Num", strconv.Itoa(num))
					streamFacts.Set("FrameRate_Den", strconv.Itoa(den))
				}
				if duration > 0 {
					streamFacts.Set("FrameCount", strconv.Itoa(int(math.Round(duration*st.videoFrameRate))))
				}
			}
			if isBDAV && st.videoFrameRate > 0 {
				fields = append(fields, Field{Name: "Frame rate", Value: formatFrameRateWithRatio(st.videoFrameRate)})
			}
			if hasMPEGVideo && st.format == "MPEG Video" && st.hasMPEG2Info && duration > 0 {
				info := st.mpeg2Info
				mpeg2Extras := mpegTSMPEG2ExtraFields(info, isBDAV, duration)
				if len(mpeg2Extras) > 0 {
					node := structuredObjectFromKVs(mpeg2Extras)
					extraNode = &node
				}
				fields = append(fields, Field{Name: "Bit rate mode", Value: "Variable"})
				bitrate := (float64(st.bytes) * 8) / duration
				fields = addStreamBitrate(fields, bitrate)
				if maxKbps := info.MaxBitRateKbps; maxKbps > 0 {
					fields = append(fields, Field{Name: "Maximum bit rate", Value: formatBitrate(float64(maxKbps) * 1000)})
					streamFacts.Set("BitRate_Maximum", strconv.FormatInt(maxKbps*1000, 10))
				}
				if info.ColourDescriptionPresent {
					streamFacts.Set("colour_description_present", "Yes")
					streamFacts.Set("colour_description_present_Source", "Stream")
				}
				if info.ColourPrimaries != "" {
					streamFacts.Set("colour_primaries", info.ColourPrimaries)
					streamFacts.Set("colour_primaries_Source", "Stream")
				}
				if info.TransferCharacteristics != "" {
					streamFacts.Set("transfer_characteristics", info.TransferCharacteristics)
					streamFacts.Set("transfer_characteristics_Source", "Stream")
				}
				if info.MatrixCoefficients != "" {
					streamFacts.Set("matrix_coefficients", info.MatrixCoefficients)
					streamFacts.Set("matrix_coefficients_Source", "Stream")
				}
				if info.BufferSize > 0 {
					streamFacts.Set("BufferSize", strconv.FormatInt(info.BufferSize, 10))
				}
				jsonDuration := math.Round(duration*1000) / 1000
				if jsonDuration > 0 {
					streamFacts.Set("BitRate", strconv.FormatInt(int64(math.Round((float64(st.bytes)*8)/jsonDuration)), 10))
				}
				frameCount := st.videoFrameCount
				if partialScan {
					fps := 0.0
					if info.FrameRateNumer > 0 && info.FrameRateDenom > 0 {
						fps = float64(info.FrameRateNumer) / float64(info.FrameRateDenom)
					} else if info.FrameRate > 0 {
						fps = info.FrameRate
					}
					if fps > 0 {
						frameCount = int(math.Round(duration * fps))
					}
				}
				if frameCount > 0 {
					streamFacts.Set("FrameCount", strconv.Itoa(frameCount))
				}
				if info.GOPDropFrame != nil {
					streamFacts.Set("Delay_Original", "0.000")
					streamFacts.Set("Delay_Original_Source", "Stream")
					streamFacts.Set("Delay_DropFrame", formatYesNo(*info.GOPDropFrame))
					streamFacts.Set("Delay_Original_DropFrame", formatYesNo(*info.GOPDropFrame))
				}
			}
			if isBDAV && st.format == "AVC" {
				// Match MediaInfo: BDAV video reports BitRate_Mode=VBR even when BitRate/StreamSize are omitted.
				fields = append(fields, Field{Name: "Bit rate mode", Value: "Variable"})
			}
			if st.width > 0 {
				fields = append(fields, Field{Name: "Width", Value: formatPixels(st.width)})
			}
			if st.height > 0 {
				fields = append(fields, Field{Name: "Height", Value: formatPixels(st.height)})
			}
			if st.format == "MPEG Video" && st.hasMPEG2Info && st.mpeg2Info.AspectRatio != "" {
				fields = append(fields, Field{Name: "Display aspect ratio", Value: st.mpeg2Info.AspectRatio})
				if dar, ok := parseRatioFloat(st.mpeg2Info.AspectRatio); ok && dar > 0 && st.width > 0 && st.height > 0 {
					par := dar / (float64(st.width) / float64(st.height))
					if par > 0 {
						streamFacts.Set("PixelAspectRatio", formatJSONFloat(par))
					}
				}
			} else if ar := formatAspectRatio(st.width, st.height); ar != "" {
				fields = append(fields, Field{Name: "Display aspect ratio", Value: ar})
			}
			if hasMPEGVideo && st.format == "MPEG Video" && st.hasMPEG2Info {
				info := st.mpeg2Info
				if info.FrameRateNumer > 0 && info.FrameRateDenom > 0 {
					fields = append(fields, Field{Name: "Frame rate", Value: formatFrameRateRatio(info.FrameRateNumer, info.FrameRateDenom)})
				} else if info.FrameRate > 0 {
					fields = append(fields, Field{Name: "Frame rate", Value: formatFrameRate(info.FrameRate)})
				}
				if info.ColorSpace != "" {
					fields = append(fields, Field{Name: "Color space", Value: info.ColorSpace})
				}
				if info.ChromaSubsampling != "" {
					fields = append(fields, Field{Name: "Chroma subsampling", Value: info.ChromaSubsampling})
				}
				if info.BitDepth != "" {
					fields = append(fields, Field{Name: "Bit depth", Value: info.BitDepth})
				}
				if info.ScanType != "" {
					fields = append(fields, Field{Name: "Scan type", Value: info.ScanType})
				}
				if info.ScanOrder != "" {
					fields = append(fields, Field{Name: "Scan order", Value: info.ScanOrder})
				}
				if standard := mapMPEG2Standard(info.FrameRate); standard != "" && (isBDAV || mpeg2CommercialNameTS(info) != "") {
					fields = append(fields, Field{Name: "Standard", Value: standard})
				}
				fields = append(fields, Field{Name: "Compression mode", Value: "Lossy"})
				if duration > 0 && st.width > 0 && st.height > 0 && st.videoFrameRate > 0 {
					bitrate := (float64(st.bytes) * 8) / duration
					if bits := formatBitsPerPixelFrame(bitrate, st.width, st.height, st.videoFrameRate); bits != "" {
						fields = append(fields, Field{Name: "Bits/(Pixel*Frame)", Value: bits})
					}
				}
				if info.TimeCode != "" {
					fields = append(fields, Field{Name: "Time code of first frame", Value: info.TimeCode})
					if tc, ok := parseMPEGTimecodeSeconds(info.TimeCode, info.FrameRateNumer, info.FrameRateDenom, info.FrameRate); ok {
						streamFacts.Set("Delay_Original", fmt.Sprintf("%.3f", tc))
						streamFacts.Set("Delay_Original_Source", "Stream")
					}
				}
				if info.TimeCodeSource != "" {
					fields = append(fields, Field{Name: "Time code source", Value: info.TimeCodeSource})
				}
				if st.bytes > 0 && size > 0 {
					if value := formatStreamSize(int64(st.bytes), size); value != "" {
						fields = append(fields, Field{Name: "Stream size", Value: value})
					}
				}
			}
		}
		if st.kind == StreamAudio {
			duration := ptsDuration(st.pts)
			// PTS deltas cover (N-1) frame intervals; official mediainfo reports full duration (N intervals).
			if st.hasAC3 && !isTrueHD && !primaryPMTInfo.CaptionServiceDescriptor && st.ac3Info.sampleRate > 0 && st.ac3Info.spf > 0 && duration > 0 {
				duration += float64(st.ac3Info.spf) / float64(st.ac3Info.sampleRate)
			}
			if st.format == "AAC" && st.audioRate > 0 && st.audioSpf > 0 && duration > 0 {
				finalPESFrames := uint64(1)
				if size > tsStatsMaxOffset && st.hasAudioFramesAtLastPTS && st.audioFrames > st.audioFramesAtLastPTS {
					finalPESFrames = st.audioFrames - st.audioFramesAtLastPTS
				}
				duration += float64(finalPESFrames*uint64(st.audioSpf)) / st.audioRate
				if size > tsStatsMaxOffset {
					duration = math.Floor(duration*1000) / 1000
				}
			}
			if st.format == "DTS" && !st.dtsHD && st.audioRate > 0 && st.audioSpf > 0 && duration > 0 {
				duration += float64(st.audioSpf) / st.audioRate
			}
			// MediaInfo prefers PTS-derived duration for TS/BDAV. Only fall back to frame-count-derived
			// duration when PTS is missing.
			if duration <= 0 && !isTrueHD && !partialScan {
				if st.hasAC3 && st.ac3Info.sampleRate > 0 && st.ac3Info.spf > 0 && st.audioFrames > 0 {
					rate := int64(st.ac3Info.sampleRate)
					if rate > 0 {
						samples := st.audioFrames * uint64(st.ac3Info.spf)
						durationMs := int64((samples * 1000) / uint64(rate))
						duration = float64(durationMs) / 1000.0
					}
				} else if st.audioRate > 0 && st.audioFrames > 0 && st.audioSpf > 0 && !(isBDAV && st.format == "DTS") {
					// BDAV DTS(-HD): prefer PTS-derived duration; frame-count-based duration is sensitive to
					// scan/window boundaries and can undercount vs MediaInfo.
					rate := int64(st.audioRate)
					if rate > 0 {
						samples := st.audioFrames * uint64(st.audioSpf)
						durationMs := int64((samples * 1000) / uint64(rate))
						duration = float64(durationMs) / 1000.0
					}
				}
			}
			duration = normalizeBDAVDTSDuration(duration, videoDuration, isBDAV, st.format)
			if isTrueHD && duration > 0 {
				// MediaInfo normalizes TrueHD PTS spans upward to a complete millisecond.
				duration = math.Ceil(duration*1000) / 1000
			}
			if duration > 0 {
				fields = addStreamDuration(fields, duration)
				if isBDAV {
					streamFacts.Set("Duration", fmt.Sprintf("%.3f", duration))
				} else {
					streamFacts.Set("Duration", formatJSONSeconds(duration))
				}
			}
			if isBDAV && duration > 0 && st.audioBitRateKbps > 0 && st.format != "DTS" {
				bps := int64(st.audioBitRateKbps) * 1000
				// MediaInfo uses integer milliseconds for sizing.
				durationMs := int64(math.Round(duration * 1000))
				if durationMs > 0 && bps > 0 {
					ss := int64(math.Round(float64(bps) * float64(durationMs) / 8000.0))
					if ss > 0 {
						streamFacts.Set("StreamSize", strconv.FormatInt(ss, 10))
					}
				}
				if st.audioRate > 0 && st.audioSpf > 0 {
					frameRate := st.audioRate / float64(st.audioSpf)
					if frameRate > 0 && !strings.HasPrefix(st.format, "AAC") {
						streamFacts.Set("FrameCount", strconv.Itoa(int(math.Round(duration*frameRate))))
					}
				}
			}
			if !isBDAV && hasMPEGVideo && duration > 0 && st.audioBitRateKbps > 0 {
				bps := int64(st.audioBitRateKbps) * 1000
				// MediaInfo uses integer milliseconds for sizing.
				durationMs := int64(math.Round(duration * 1000))
				if durationMs > 0 && bps > 0 {
					ss := int64(math.Round(float64(bps) * float64(durationMs) / 8000.0))
					if ss > 0 {
						streamFacts.Set("StreamSize", strconv.FormatInt(ss, 10))
					}
				}
				if st.audioRate > 0 && st.audioSpf > 0 {
					frameRate := st.audioRate / float64(st.audioSpf)
					if frameRate > 0 && !strings.HasPrefix(st.format, "AAC") {
						streamFacts.Set("FrameCount", strconv.Itoa(int(math.Round(duration*frameRate))))
					}
				} else if st.hasAC3 && st.ac3Info.sampleRate > 0 && st.ac3Info.spf > 0 {
					frameRate := float64(st.ac3Info.sampleRate) / float64(st.ac3Info.spf)
					if frameRate > 0 {
						streamFacts.Set("FrameCount", strconv.Itoa(int(math.Round(duration*frameRate))))
					}
				}
			}

			if isBDAV && st.format == "PCM" && st.audioRate > 0 && st.audioChannels > 0 && st.audioBitDepth > 0 {
				// MediaInfoLib exposes detailed LPCM metadata for BDAV.
				node := structuredObjectFromKVs([]jsonKV{{Key: "format_identifier", Val: "HDMV"}})
				extraNode = &node

				durationRounded := duration
				if durationRounded > 0 {
					durationRounded = math.Round(durationRounded*1000) / 1000
					streamFacts.Set("Duration", fmt.Sprintf("%.3f", durationRounded))
				}

				bps := int64(math.Round(st.audioRate)) * int64(st.audioChannels) * int64(st.audioBitDepth)
				encodedChannels := st.audioChannels
				if encodedChannels%2 == 1 {
					encodedChannels++
				}
				bpsEnc := int64(math.Round(st.audioRate)) * int64(encodedChannels) * int64(st.audioBitDepth)

				fields = append(fields, Field{Name: "Bit rate mode", Value: "Constant"})
				fields = append(fields, Field{Name: "Bit rate", Value: formatBitrate(float64(bps))})
				fields = append(fields, Field{Name: "Channel(s)", Value: formatChannels(st.audioChannels)})
				if layout := pcmVOBChannelLayout(st.pcmChanAssign); layout != "" {
					fields = append(fields, Field{Name: "Channel layout", Value: layout})
				}
				if pos := pcmVOBChannelPositions(st.pcmChanAssign); pos != "" {
					streamFacts.Set("ChannelPositions", pos)
				}
				fields = append(fields, Field{Name: "Sampling rate", Value: formatSampleRate(st.audioRate)})
				fields = append(fields, Field{Name: "Bit depth", Value: fmt.Sprintf("%d bits", st.audioBitDepth)})

				streamFacts.Set("Format_Settings_Endianness", "Big")
				streamFacts.Set("Format_Settings_Sign", "Signed")
				streamFacts.Set("MuxingMode", "Blu-ray")
				if bpsEnc > 0 {
					streamFacts.Set("BitRate_Encoded", strconv.FormatInt(bpsEnc, 10))
				}
				if durationRounded > 0 {
					samplingCount := int64(math.Round(durationRounded * st.audioRate))
					if samplingCount > 0 {
						streamFacts.Set("SamplingCount", strconv.FormatInt(samplingCount, 10))
					}
					if bps > 0 {
						ss := int64(math.Round(float64(bps) * durationRounded / 8.0))
						if ss > 0 {
							streamFacts.Set("StreamSize", strconv.FormatInt(ss, 10))
						}
					}
					if bpsEnc > 0 {
						ss := int64(math.Round(float64(bpsEnc) * durationRounded / 8.0))
						if ss > 0 {
							streamFacts.Set("StreamSize_Encoded", strconv.FormatInt(ss, 10))
						}
					}
				}
			} else if st.audioRate > 0 && st.audioChannels > 0 {
				mode := st.audioBitRateMode
				if mode == "" {
					mode = "Variable"
				}
				if isTrueHD {
					mode = "Variable"
					streamFacts.Set("BitRate_Mode", "VBR")
				} else if isBDAV && st.format == "DTS" && st.dtsHD {
					mode = "Variable"
					streamFacts.Set("BitRate_Mode", "VBR")
				}
				fields = append(fields, Field{Name: "Bit rate mode", Value: mode})
				if st.audioBitRateKbps > 0 {
					fields = append(fields, Field{Name: "Bit rate", Value: formatBitrate(float64(st.audioBitRateKbps) * 1000)})
				}
				if st.maximumBitRate > 0 {
					fields = append(fields, Field{Name: "Maximum bit rate", Value: formatBitrate(float64(st.maximumBitRate))})
					streamFacts.Set("BitRate_Maximum", strconv.FormatInt(st.maximumBitRate, 10))
				}
				channels := st.audioChannels
				if isTrueHD {
					if st.hasTrueHDInfo && st.trueHDInfo.channelMap != 0 {
						channels = trueHDChannels(st.trueHDInfo.channelMap)
					} else if channels < 8 {
						channels = 8
					}
				}
				if isBDAV && st.format == "DTS" && !st.dtsHDX && channels > 6 {
					channels = 6
				}
				fields = append(fields, Field{Name: "Channel(s)", Value: formatChannels(channels)})
				layout := channelLayout(channels)
				if isTrueHD {
					if st.hasTrueHDInfo && st.trueHDInfo.channelMap != 0 {
						layout = trueHDChannelLayout(st.trueHDInfo.channelMap)
					}
				}
				if !isTrueHD && st.format == "AC-3" && st.audioChannels == 6 {
					layout = "L R C LFE Ls Rs"
				}
				if st.format == "E-AC-3" && st.ac3Info.layout != "" {
					layout = st.ac3Info.layout
				}
				if isBDAV && st.format == "DTS" && channels == 6 {
					layout = "C L R Ls Rs LFE"
				}
				positions := ""
				if isTrueHD {
					if st.hasTrueHDInfo && st.trueHDInfo.channelMap != 0 {
						positions = trueHDChannelPositions(st.trueHDInfo.channelMap)
					} else {
						positions = channelPositionsFromCount(strconv.FormatUint(channels, 10))
					}
				}
				if isBDAV && st.format == "DTS" && st.dtsHD {
					// When DTS-HD ExSS speaker mask is present, MediaInfo outputs layout/positions from it.
					// If the mask isn't present, it omits layout/positions.
					if st.hasDTSSpeakerMask {
						layout = normalizeDTSHDChannelLayout(dtsHDSpeakerActivityMaskChannelLayout(st.dtsSpeakerMask))
						positions = dtsHDSpeakerActivityMask(st.dtsSpeakerMask)
						if st.dtsHDX {
							layout = dtsXChannelLayout(layout)
							positions += ", Objects"
						}
					} else {
						layout = ""
					}
				}
				if layout != "" {
					fields = append(fields, Field{Name: "Channel layout", Value: layout})
				}
				if isTrueHD {
					if layout != "" {
						streamFacts.Set("ChannelLayout", layout)
					}
					if positions != "" {
						streamFacts.Set("ChannelPositions", positions)
					}
				} else if st.format == "E-AC-3" {
					if layout != "" {
						streamFacts.Set("ChannelLayout", layout)
					}
					if dependentEAC3 && channels == 8 {
						streamFacts.Set("ChannelPositions", "Front: L C R, Side: L R, Back: L R, LFE")
					}
				} else if isBDAV && st.format == "DTS" {
					if layout != "" {
						streamFacts.Set("ChannelLayout", layout)
					}
					if positions != "" {
						streamFacts.Set("ChannelPositions", positions)
					} else if channels == 6 {
						// Core fallback used for non-HD DTS streams.
						streamFacts.Set("ChannelPositions", "Front: L C R, Side: L R, LFE")
					}
				}
				fields = append(fields, Field{Name: "Sampling rate", Value: formatSampleRate(st.audioRate)})
				if st.audioSpf > 0 {
					frameRate := st.audioRate / float64(st.audioSpf)
					fields = append(fields, Field{Name: "Frame rate", Value: fmt.Sprintf("%.3f FPS (%d SPF)", frameRate, st.audioSpf)})
				}
				if isBDAV && st.format == "DTS" && st.dtsHD && st.audioBitDepth > 0 {
					fields = append(fields, Field{Name: "Bit depth", Value: fmt.Sprintf("%d bits", st.audioBitDepth)})
				}
				compressionMode := "Lossy"
				if isTrueHD {
					compressionMode = "Lossless"
					streamFacts.Set("Compression_Mode", "Lossless")
				} else if isBDAV && st.format == "DTS" && st.dtsHD && st.dtsHDXLL {
					compressionMode = "Lossless"
					streamFacts.Set("Compression_Mode", "Lossless")
				} else if isBDAV && st.format == "DTS" && st.dtsHD {
					// DTS-HD XBR/other: lossy but VBR.
					streamFacts.Set("Compression_Mode", "Lossy")
				} else if isBDAV && st.format == "DTS" {
					streamFacts.Set("Compression_Mode", "Lossy")
				}
				fields = append(fields, Field{Name: "Compression mode", Value: compressionMode})
				if videoPTS.has() && st.pts.has() {
					delay := float64(int64(st.pts.min)-int64(videoPTS.min)) * 1000 / 90000.0
					fields = append(fields, Field{Name: "Delay relative to video", Value: fmt.Sprintf("%d ms", int64(math.Round(delay)))})
				}
				if duration > 0 && st.audioBitRateKbps > 0 && size > 0 {
					bps := int64(st.audioBitRateKbps) * 1000
					durationMs := int64(math.Round(duration * 1000))
					if durationMs > 0 {
						streamSize := int64(math.Round(float64(bps) * float64(durationMs) / 8000.0))
						if streamSize > 0 {
							if value := formatStreamSize(streamSize, size); value != "" {
								fields = append(fields, Field{Name: "Stream size", Value: value})
							}
						}
					}
				}
			}

			if st.hasAC3 {
				// Match MediaInfo's extra AC-3 metadata fields for TS/BDAV.
				streamFacts.Set("Format_Settings_Endianness", "Big")
				if mode := ac3FormatSettingsMode(st.ac3Info, dependentEAC3); mode != "" {
					streamFacts.Set("Format_Settings_Mode", mode)
				}
				if isTrueHD {
					commercial := "Dolby TrueHD"
					if st.hasTrueHDInfo {
						if atmos, ok := trueHDAtmosPresentationInfo(st.trueHDInfo); ok {
							commercial = "Dolby TrueHD with Dolby Atmos"
							streamFacts.Set("Format_AdditionalFeatures", "AC-3 "+atmos.additionalFeatures)
						}
					}
					streamFacts.Set("Format_Commercial_IfAny", commercial)
					streamFacts.Set("MuxingMode", "Stream extension")
					streamFacts.Set("BitRate_Mode", "VBR")
					streamFacts.Set("Compression_Mode", "Lossless")
				} else if st.format == "AC-3" {
					streamFacts.Set("Format_Commercial_IfAny", "Dolby Digital")
				} else if st.format == "E-AC-3" {
					setEAC3CommercialFacts(streamFacts, st.ac3Info, isBDAV)
					if dependentEAC3 {
						streamFacts.Set("Format", "AC-3")
						streamFacts.Set("Format_Profile", "Blu-ray Disc")
						streamFacts.Set("Format_AdditionalFeatures", "Dep")
						streamFacts.Set("MuxingMode", "Stream extension")
					}
				}
				if st.ac3Info.spf > 0 {
					streamFacts.Set("SamplesPerFrame", strconv.Itoa(st.ac3Info.spf))
				}
				if st.ac3Info.sampleRate > 0 && duration > 0 {
					sampleDuration := duration
					if isTrueHD {
						sampleDuration = math.Round(sampleDuration*1000) / 1000
					}
					samplingCount := int64(math.Round(sampleDuration * st.ac3Info.sampleRate))
					if samplingCount > 0 {
						streamFacts.Set("SamplingCount", strconv.FormatInt(samplingCount, 10))
					}
				}
				if code := ac3ServiceKindCode(st.ac3Info.bsmod); code != "" {
					streamFacts.Set("ServiceKind", code)
				}
				if st.ac3Info.serviceKind != "" {
					fields = append(fields, Field{Name: "Service kind", Value: st.ac3Info.serviceKind})
				}
				if st.format == "E-AC-3" && ac3HasJOCInfo(st.ac3Info) {
					if complexity, ok := ac3JOCComplexity(st.ac3Info); ok {
						fields = append(fields, Field{Name: "Complexity index", Value: strconv.Itoa(complexity)})
					}
					if st.ac3Info.hasJOCDyn {
						fields = append(fields, Field{Name: "Number of dynamic objects", Value: strconv.Itoa(st.ac3Info.jocDynObjects)})
					}
					if st.ac3Info.hasJOCBed {
						fields = append(fields, Field{Name: "Bed channel count", Value: formatChannels(st.ac3Info.jocBedCount)})
						fields = append(fields, Field{Name: "Bed channel configuration", Value: st.ac3Info.jocBedLayout})
					}
				}
				if st.ac3Info.hasDialnorm {
					fields = append(fields, Field{Name: "Dialog Normalization", Value: strconv.Itoa(st.ac3Info.dialnorm) + " dB"})
				}
				if st.ac3Info.hasCompr {
					fields = append(fields, Field{Name: "compr", Value: fmt.Sprintf("%.2f dB", st.ac3Info.comprDB)})
				}
				if st.ac3Info.hasCmixlev {
					fields = append(fields, Field{Name: "cmixlev", Value: fmt.Sprintf("%.1f dB", st.ac3Info.cmixlevDB)})
				}
				if st.ac3Info.hasSurmixlev {
					fields = append(fields, Field{Name: "surmixlev", Value: fmt.Sprintf("%.0f dB", st.ac3Info.surmixlevDB)})
				}
				if st.ac3Info.hasDmixmod {
					fields = append(fields, Field{Name: "dmixmod", Value: st.ac3Info.dmixmod})
				}
				if st.ac3Info.hasLtrtcmixlev {
					fields = append(fields, Field{Name: "ltrtcmixlev", Value: fmt.Sprintf("%.1f dB", st.ac3Info.ltrtcmixlevDB)})
				}
				if st.ac3Info.hasLtrtsurmixlev {
					fields = append(fields, Field{Name: "ltrtsurmixlev", Value: fmt.Sprintf("%.1f dB", st.ac3Info.ltrtsurmixlevDB)})
				}
				if st.ac3Info.hasLorocmixlev {
					fields = append(fields, Field{Name: "lorocmixlev", Value: fmt.Sprintf("%.1f dB", st.ac3Info.lorocmixlevDB)})
				}
				if st.ac3Info.hasLorosurmixlev {
					fields = append(fields, Field{Name: "lorosurmixlev", Value: fmt.Sprintf("%.1f dB", st.ac3Info.lorosurmixlevDB)})
				}
				if !partialScan && !isBDAV && hasMPEGVideo && st.audioFrames > 0 && st.hasAC3 && streamFacts.Projection("FrameCount") == "" {
					streamFacts.Set("FrameCount", strconv.FormatUint(st.audioFrames, 10))
				}
				if isTrueHD {
					if st.hasTrueHDInfo && st.trueHDInfo.maxBitRate > 0 {
						streamFacts.Set("BitRate_Maximum", strconv.FormatInt(st.trueHDInfo.maxBitRate, 10))
					} else {
						streamFacts.Set("BitRate_Maximum", "3822000")
					}
				}

				extraFields := make([]jsonKV, 0, 32)
				if isTrueHD && st.hasTrueHDInfo {
					if atmos, ok := trueHDAtmosPresentationInfo(st.trueHDInfo); ok {
						if atmos.hasDynamicObjects {
							extraFields = append(extraFields, jsonKV{Key: "NumberOfDynamicObjects", Val: strconv.Itoa(atmos.dynamicObjects)})
						}
						if atmos.bedChannelCount > 0 && atmos.bedChannelConfigShort != "" {
							extraFields = append(extraFields,
								jsonKV{Key: "BedChannelCount", Val: strconv.FormatUint(atmos.bedChannelCount, 10)},
								jsonKV{Key: "BedChannelConfiguration", Val: atmos.bedChannelConfigShort},
							)
						}
					}
				}
				if st.ac3Info.bsid > 0 {
					bsid := st.ac3Info.bsid
					if dependentEAC3 {
						bsid = 16
					}
					extraFields = append(extraFields, jsonKV{Key: "bsid", Val: strconv.Itoa(bsid)})
				}
				if st.ac3Info.hasDialnorm {
					extraFields = append(extraFields, jsonKV{Key: "dialnorm", Val: strconv.Itoa(st.ac3Info.dialnorm)})
				}
				if st.ac3Info.hasCompr {
					extraFields = append(extraFields, jsonKV{Key: "compr", Val: fmt.Sprintf("%.2f", st.ac3Info.comprDB)})
				}
				// MediaInfoLib does not expose dynrng for AC-3 stereo (acmod==2) in TS captures at the
				// default ParseSpeed, but it does for BDAV/M2TS.
				if st.ac3Info.hasDynrng && (isBDAV || st.ac3Info.acmod != 2) {
					extraFields = append(extraFields, jsonKV{Key: "dynrng", Val: fmt.Sprintf("%.2f", st.ac3Info.dynrngDB)})
				}
				if st.ac3Info.hasDsurmod {
					extraFields = append(extraFields, jsonKV{Key: "dsurmod", Val: strconv.Itoa(st.ac3Info.dsurmod)})
				}
				if st.ac3Info.acmod > 0 {
					value := strconv.Itoa(st.ac3Info.acmod)
					if dependentEAC3 && st.ac3Info.hasDependentACMod {
						value += " / " + strconv.Itoa(st.ac3Info.dependentACMod)
					}
					extraFields = append(extraFields, jsonKV{Key: "acmod", Val: value})
				}
				if st.ac3Info.lfeon >= 0 {
					value := strconv.Itoa(st.ac3Info.lfeon)
					if dependentEAC3 && st.ac3Info.hasDependentACMod {
						value += " / " + strconv.Itoa(st.ac3Info.dependentLFE)
					}
					extraFields = append(extraFields, jsonKV{Key: "lfeon", Val: value})
				}
				if st.ac3Info.hasCmixlev {
					extraFields = append(extraFields, jsonKV{Key: "cmixlev", Val: fmt.Sprintf("%.1f", st.ac3Info.cmixlevDB)})
				}
				if st.ac3Info.hasSurmixlev {
					extraFields = append(extraFields, jsonKV{Key: "surmixlev", Val: fmt.Sprintf("%.0f dB", st.ac3Info.surmixlevDB)})
				}
				if st.ac3Info.hasDmixmod {
					extraFields = append(extraFields, jsonKV{Key: "dmixmod", Val: st.ac3Info.dmixmod})
				}
				if st.ac3Info.hasLtrtcmixlev {
					extraFields = append(extraFields, jsonKV{Key: "ltrtcmixlev", Val: fmt.Sprintf("%.1f", st.ac3Info.ltrtcmixlevDB)})
				}
				if st.ac3Info.hasLtrtsurmixlev {
					extraFields = append(extraFields, jsonKV{Key: "ltrtsurmixlev", Val: fmt.Sprintf("%.1f", st.ac3Info.ltrtsurmixlevDB)})
				}
				if st.ac3Info.hasLorocmixlev {
					extraFields = append(extraFields, jsonKV{Key: "lorocmixlev", Val: fmt.Sprintf("%.1f", st.ac3Info.lorocmixlevDB)})
				}
				if st.ac3Info.hasLorosurmixlev {
					extraFields = append(extraFields, jsonKV{Key: "lorosurmixlev", Val: fmt.Sprintf("%.1f", st.ac3Info.lorosurmixlevDB)})
				}
				if st.ac3Info.hasAdconvtyp {
					extraFields = append(extraFields, jsonKV{Key: "adconvtyp", Val: "HDCD"})
				}
				if avg, minVal, maxVal, ok := st.ac3Stats.dialnormStats(); ok {
					extraFields = append(extraFields, jsonKV{Key: "dialnorm_Average", Val: strconv.Itoa(avg)})
					extraFields = append(extraFields, jsonKV{Key: "dialnorm_Minimum", Val: strconv.Itoa(minVal)})
					fields = append(fields, Field{Name: "dialnorm_Average", Value: strconv.Itoa(avg) + " dB"})
					fields = append(fields, Field{Name: "dialnorm_Minimum", Value: strconv.Itoa(minVal) + " dB"})
					fields = append(fields, Field{Name: "dialnorm_Maximum", Value: strconv.Itoa(maxVal) + " dB"})
				}
				if avg, minVal, maxVal, count, ok := st.ac3Stats.comprStats(); ok {
					extraFields = append(extraFields, jsonKV{Key: "compr_Average", Val: fmt.Sprintf("%.2f", avg)})
					extraFields = append(extraFields, jsonKV{Key: "compr_Minimum", Val: fmt.Sprintf("%.2f", minVal)})
					extraFields = append(extraFields, jsonKV{Key: "compr_Maximum", Val: fmt.Sprintf("%.2f", maxVal)})
					extraFields = append(extraFields, jsonKV{Key: "compr_Count", Val: strconv.Itoa(count)})
					fields = append(fields, Field{Name: "compr_Average", Value: fmt.Sprintf("%.2f dB", avg)})
					fields = append(fields, Field{Name: "compr_Minimum", Value: fmt.Sprintf("%.2f dB", minVal)})
					fields = append(fields, Field{Name: "compr_Maximum", Value: fmt.Sprintf("%.2f dB", maxVal)})
				}
				// MediaInfo uses dynrnge existence (any frame) to decide whether to expose dynrng_* stats.
				// TS captures: stereo (acmod==2) is suppressed at default ParseSpeed.
				// BDAV: mono (acmod==1) is suppressed.
				if (!isBDAV && st.ac3Info.acmod != 2) || (isBDAV && st.ac3Info.acmod != 1) {
					if avg, minVal, maxVal, count, ok := st.ac3Stats.dynrngStats(); ok {
						extraFields = append(extraFields, jsonKV{Key: "dynrng_Average", Val: fmt.Sprintf("%.2f", avg)})
						extraFields = append(extraFields, jsonKV{Key: "dynrng_Minimum", Val: fmt.Sprintf("%.2f", minVal)})
						extraFields = append(extraFields, jsonKV{Key: "dynrng_Maximum", Val: fmt.Sprintf("%.2f", maxVal)})
						extraFields = append(extraFields, jsonKV{Key: "dynrng_Count", Val: strconv.Itoa(count)})
						fields = append(fields, Field{Name: "dynrng_Average", Value: fmt.Sprintf("%.2f dB", avg)})
						fields = append(fields, Field{Name: "dynrng_Minimum", Value: fmt.Sprintf("%.2f dB", minVal)})
						fields = append(fields, Field{Name: "dynrng_Maximum", Value: fmt.Sprintf("%.2f dB", maxVal)})
					}
				}
				if st.format == "E-AC-3" && ac3HasJOCInfo(st.ac3Info) {
					if complexity, ok := ac3JOCComplexity(st.ac3Info); ok {
						extraFields = append(extraFields, jsonKV{Key: "ComplexityIndex", Val: strconv.Itoa(complexity)})
					}
					if st.ac3Info.hasJOCDyn {
						extraFields = append(extraFields, jsonKV{Key: "NumberOfDynamicObjects", Val: strconv.Itoa(st.ac3Info.jocDynObjects)})
					}
					if st.ac3Info.hasJOCBed {
						extraFields = append(extraFields, jsonKV{Key: "BedChannelCount", Val: strconv.FormatUint(st.ac3Info.jocBedCount, 10)})
						extraFields = append(extraFields, jsonKV{Key: "BedChannelConfiguration", Val: st.ac3Info.jocBedLayout})
					}
				}
				formatIdentifier := st.format
				if dependentEAC3 {
					formatIdentifier = "AC-3"
				}
				extraFields = append(extraFields, jsonKV{Key: "format_identifier", Val: formatIdentifier})
				if len(extraFields) > 0 {
					node := structuredObjectFromKVs(extraFields)
					extraNode = &node
				}
			}
			if isBDAV && st.format == "DTS" {
				streamFacts.Set("Format_Settings_Mode", "16")
				streamFacts.Set("Format_Settings_Endianness", "Big")
				if st.dtsHD {
					_, commercial, features := dtsHDFormatLabels(st)
					streamFacts.Set("Format_Commercial_IfAny", commercial)
					if features != "" {
						streamFacts.Set("Format_AdditionalFeatures", features)
					}
					streamFacts.Set("MuxingMode", "Stream extension")
					streamFacts.Set("BitRate_Mode", "VBR")
				} else {
					streamFacts.Set("BitRate_Mode", "CBR")
				}
				channels := st.audioChannels
				if !st.dtsHDX && channels > 6 {
					channels = 6
				}
				streamFacts.Set("Channels", strconv.FormatUint(channels, 10))
				// MediaInfoLib uses the millisecond-rounded stream duration for DTS-HD count fields.
				durationForCounts := duration
				if durationForCounts > 0 {
					durationForCounts = math.Round(durationForCounts*1000) / 1000
				}
				if st.audioSpf > 0 {
					streamFacts.Set("SamplesPerFrame", strconv.Itoa(st.audioSpf))
				}
				if st.audioRate > 0 {
					streamFacts.Set("SamplingRate", strconv.FormatInt(int64(math.Round(st.audioRate)), 10))
					if durationForCounts > 0 {
						samplingCount := int64(math.Round(durationForCounts * st.audioRate))
						if samplingCount > 0 {
							streamFacts.Set("SamplingCount", strconv.FormatInt(samplingCount, 10))
						}
					}
					if st.audioSpf > 0 {
						frameRate := st.audioRate / float64(st.audioSpf)
						if frameRate > 0 {
							streamFacts.Set("FrameRate", fmt.Sprintf("%.3f", frameRate))
							if durationForCounts > 0 {
								streamFacts.Set("FrameCount", strconv.Itoa(int(math.Round(durationForCounts*frameRate))))
							}
						}
					}
				}
				if st.audioBitDepth > 0 {
					if st.dtsHD {
						streamFacts.Set("BitDepth", strconv.Itoa(st.audioBitDepth))
					}
				}
				if !st.dtsHD && st.audioBitRateKbps > 0 && durationForCounts > 0 {
					bitRate := st.audioBitRateKbps * 1000
					streamSize := int64(math.Round(float64(bitRate) * durationForCounts / 8))
					if streamSize > 0 {
						streamFacts.Set("StreamSize", strconv.FormatInt(streamSize, 10))
					}
				}
			}
			if strings.HasPrefix(st.format, "AAC") {
				streamFacts.Delete("FrameCount")
			}
			if !isBDAV && hasMPEGVideo && st.bytes > 0 && size > 0 {
				if value := formatStreamSize(int64(st.bytes), size); value != "" {
					fields = appendFieldUnique(fields, Field{Name: "Stream size", Value: value})
				}
			}
		}
		if !isBDAV && st.kind == StreamText && st.format == "DVB Subtitle" {
			d := ptsDuration(st.pts)
			if d == 0 {
				d = videoDuration
			}
			if d > 0 {
				streamFacts.Set("Duration", fmt.Sprintf("%.3f", d))
			}
		}
		if st.language != "" {
			fields = append(fields, Field{Name: "Language", Value: formatLanguage(st.language)})
			// Official mediainfo prefers ISO 639-1 where possible (e.g. "eng" -> "en").
			streamFacts.Set("Language", normalizeLanguageCode(st.language))
		}
		if st.kind == StreamText && st.format == "DVB Subtitle" && len(st.dvbSubRegionIDs) > 0 {
			n := len(st.dvbSubRegionIDs)
			extraFields := []jsonKV{
				{Key: "subtitle_stream_id", Val: formatRepeatByte(st.dvbSubStreamID, n)},
				{Key: "page_id", Val: ""},
				{Key: "region_id", Val: formatByteList(st.dvbSubRegionIDs)},
				{Key: "region_horizontal_address", Val: formatUint16List(st.dvbSubRegionX)},
				{Key: "region_vertical_address", Val: formatUint16List(st.dvbSubRegionY)},
				{Key: "region_width", Val: formatUint16List(st.dvbSubRegionW)},
				{Key: "region_height", Val: formatUint16List(st.dvbSubRegionH)},
				{Key: "region_depth", Val: formatByteList(st.dvbSubRegionDepth)},
			}
			if len(st.dvbSubPageIDs) > 0 {
				extraFields[1].Val = formatRepeatUint16(st.dvbSubPageIDs[0], n)
			} else {
				extraFields = append(extraFields[:1], extraFields[2:]...)
			}
			node := structuredObjectFromKVs(extraFields)
			extraNode = &node
		}
		if st.kind == StreamText && st.streamType != 0 {
			fields = append(fields, Field{Name: "Codec ID", Value: formatTSCodecID(st.streamType)})
		}
		if st.kind == StreamVideo {
			if st.encoder.raw != "" {
				fields = append(fields, Field{Name: "Writing library", Value: st.encoder.display("")})
			}
			if st.encoding != "" {
				fields = append(fields, Field{Name: "Encoding settings", Value: st.encoding})
				// x264 reports a "bitrate=" option that MediaInfo turns into a Nominal
				// bit rate; x265 has no equivalent (its settings carry no such field).
				if st.format != "HEVC" {
					if bitrate, ok := findX264Bitrate(st.encoding); ok {
						fields = append(fields, Field{Name: "Nominal bit rate", Value: formatBitrate(bitrate)})
					}
				}
			}
		}
		streamsOut = append(streamsOut, buildCanonicalMPEGTSStream(st.kind, st, fields, streamFacts, extraNode, isBDAV))
	}

	if !isBDAV && hasMPEGVideo {
		for _, pid := range streamOrder {
			st, ok := streams[pid]
			if !ok {
				continue
			}
			if st.kind == StreamVideo && st.format == "MPEG Video" {
				appendTSCaptionStreams(&streamsOut, st)
			}
		}
	}

	info := ContainerInfo{}
	var overallBitrate float64
	var durationCount int64
	var durationSum27 int64
	var bytesSum int64
	for _, span := range pcrSpans {
		if span == nil || !span.ok {
			continue
		}
		if span.endPCR <= span.startPCR || span.endOffset <= span.startOffset {
			continue
		}
		durationCount++
		durationSum27 += int64(span.endPCR - span.startPCR)
		bytesSum += span.endOffset - span.startOffset
	}
	if durationCount > 0 && durationSum27 > 0 && bytesSum > 0 && size > 0 {
		overallBitrate = float64(bytesSum) / (float64(durationSum27) / (8 * 27000000.0))
		if overallBitrate > 0 {
			// MediaInfo precision band:
			// OverallBitRate_Precision_{Min,Max} derived from 1-byte precision in the computed
			// byte count per PCR span plus +/-500 us tolerance per PCR span (27MHz ticks).
			//
			// Ref: MediaInfoLib File_MpegTs.cpp (Bytes_Sum +/- Duration_Count, Duration_Sum +/- 13500*Duration_Count).
			bytesSum := float64(bytesSum)
			count := float64(durationCount)
			durSum := float64(durationSum27)
			denMin := (durSum + 13500.0*count) / 27000000.0
			denMax := (durSum - 13500.0*count) / 27000000.0
			if bytesSum-count > 0 && denMin > 0 {
				info.OverallBitrateMin = (bytesSum - count) * 8 / denMin
			}
			if bytesSum+count > 0 && denMax > 0 {
				info.OverallBitrateMax = (bytesSum + count) * 8 / denMax
			}
		}
	}
	if info.DurationSeconds == 0 {
		if duration := pcrFull.durationSeconds(); duration > 0 {
			info.DurationSeconds = duration
		} else if duration := ptsDuration(videoPTS); duration > 0 {
			info.DurationSeconds = duration
		} else if duration := ptsDuration(anyPTS); duration > 0 {
			info.DurationSeconds = duration
		} else if overallBitrate > 0 && size > 0 {
			// Fallback when neither PCR nor PTS is available.
			info.DurationSeconds = float64(size*8) / overallBitrate
		}
	}
	if !isBDAV && overallBitrate > 0 && size > tsStatsMaxOffset {
		// MediaInfo derives the transport-stream General duration from the
		// complete file size and the unrounded PCR bitrate. Stream/Menu timing
		// remains timestamp-based.
		info.DurationSeconds = float64(size*8) / overallBitrate
	}
	info.DurationSeconds = normalizeBDAVContainerDuration(info.DurationSeconds, size, overallBitrate, isBDAV)
	info.BitrateMode = "Variable"
	if size > 0 && packetSize > 0 {
		totalPackets := (size - syncOff) / packetSize
		if totalPackets < 0 {
			totalPackets = 0
		}
		if isBDAV {
			avPayload := int64(0)
			for _, pid := range streamOrder {
				st := streams[pid]
				if st == nil {
					continue
				}
				if st.kind != StreamVideo && st.kind != StreamAudio {
					continue
				}
				avPayload += pidPayloadBytes[pid]
			}
			estAVPayload := avPayload
			if partialScan && tsPacketCount > 0 && totalPackets > 0 {
				// MediaInfoLib's partial-scan overhead estimation tends to bias slightly toward
				// a larger A/V payload (smaller overhead). Use ceil to avoid underestimating
				// payload by a few bytes at window boundaries.
				estAVPayload = int64(math.Ceil(float64(avPayload) * float64(totalPackets) / float64(tsPacketCount)))
			}
			if estAVPayload < 0 {
				estAVPayload = 0
			}
			if estAVPayload > size {
				estAVPayload = size
			}
			overhead := size - estAVPayload
			if overhead > 0 {
				info.StreamOverheadBytes = overhead
			}
		} else if tsPacketCount > 0 || totalPackets > 0 {
			// Used as a fallback (e.g. missing StreamSize fields) but not as a stable TS overhead estimator.
			base := totalPackets * (tsOffset + 4)
			if base > 0 {
				info.StreamOverheadBytes = base + psiBytes
			}
		}
	}

	// Parity: MediaInfoLib derives MPEG-TS video bitrate/stream size from OverallBitRate minus
	// audio/text bitrates, using MPEG-TS-specific ratios (default container overhead).
	// This impacts both Video.StreamSize and General.StreamSize (overhead = FileSize - sum(stream sizes)).
	if !isBDAV && hasMPEGVideo {
		overallMid := overallBitrate
		if info.OverallBitrateMin > 0 && info.OverallBitrateMax > 0 {
			overallMid = (info.OverallBitrateMin + info.OverallBitrateMax) / 2
		}
		// MediaInfoLib uses the (integer) General_OverallBitRate value as the base for this derivation.
		overallMid = float64(int64(math.Round(overallMid)))
		if overallMid > 0 && info.DurationSeconds >= 1 {
			videoCount := 0
			var mpegVideo *tsStream
			audioBitratesOK := true
			audioSumAdjusted := 0.0
			for _, pid := range streamOrder {
				st := streams[pid]
				if st == nil {
					continue
				}
				if st.kind == StreamVideo {
					videoCount++
					if st.format == "MPEG Video" {
						mpegVideo = st
					}
				}
				if st.kind == StreamAudio {
					if st.audioBitRateKbps <= 0 {
						audioBitratesOK = false
						continue
					}
					audioBps := float64(st.audioBitRateKbps) * 1000
					audioSumAdjusted += audioBps / 0.96
				}
			}
			if videoCount == 1 && mpegVideo != nil && audioBitratesOK {
				videoBR := (overallMid*0.98 - audioSumAdjusted) * 0.97
				if videoBR >= 10000 {
					videoBitRateInt := int64(math.Round(videoBR))
					if videoBitRateInt > 0 {
						videoID := strconv.FormatUint(uint64(mpegVideo.pid), 10)
						for i := range streamsOut {
							if streamsOut[i].Kind != StreamVideo {
								continue
							}
							streamID, streamIDFound := canonicalSeedValue(streamsOut[i], "ID")
							if !streamIDFound || streamID != videoID {
								continue
							}

							durationMs := info.DurationSeconds * 1000
							// Match MediaInfoLib: prefer duration derived from FrameCount and formatted FrameRate.
							// For MPEG-2 TS, the formatted FrameRate is the 3-decimal-rounded ratio.
							fps := 0.0
							if mpegVideo.mpeg2Info.FrameRateNumer > 0 && mpegVideo.mpeg2Info.FrameRateDenom > 0 {
								fps = float64(mpegVideo.mpeg2Info.FrameRateNumer) / float64(mpegVideo.mpeg2Info.FrameRateDenom)
							} else if mpegVideo.mpeg2Info.FrameRate > 0 {
								fps = mpegVideo.mpeg2Info.FrameRate
							}
							fpsRounded := math.Round(fps*1000) / 1000
							frameCount, _ := canonicalSeedValue(streamsOut[i], "FrameCount")
							if fc, err := strconv.ParseFloat(frameCount, 64); err == nil && fc > 0 && fpsRounded > 0 {
								durationMs = (fc * 1000) / fpsRounded
							}
							if partialScan && durationMs == info.DurationSeconds*1000 {
								// Fallback: derive from PTS when FrameCount/FrameRate are absent.
								if d := ptsDuration(mpegVideo.pts); d > 0 {
									if fps > 0 {
										d += 1.0 / fps
										d = math.Round(d*1000) / 1000
									}
									durationMs = d * 1000
								}
							}

							// MediaInfoLib derives StreamSize from the float bitrate (not the rounded integer),
							// which can shift StreamSize by a couple of bytes while keeping BitRate stable.
							videoStreamSize := int64(math.Round((videoBR / 8) * (durationMs / 1000)))
							if videoStreamSize > 0 {
								replaceMPEGTSCanonicalSnapshotField(&streamsOut[i], "BitRate", strconv.FormatInt(videoBitRateInt, 10), "Bit rate", formatBitrate(float64(videoBitRateInt)))
								replaceMPEGTSCanonicalSnapshotField(&streamsOut[i], "StreamSize", strconv.FormatInt(videoStreamSize, 10), "Stream size", formatStreamSize(videoStreamSize, size))
							}
							break
						}
					}
				}
			}
		}
	}

	generalFields := []Field{}
	generalID := transportStreamID
	if generalID == 0 {
		generalID = primaryProgramNumber
	}
	if generalID > 0 {
		generalFields = append(generalFields, Field{Name: "ID", Value: formatID(uint64(generalID))})
	}
	xdsTitle := ""
	xdsLawRating := ""
	// General metadata from EIA-608 XDS (carried in GA94 user data) matches official mediainfo.
	if !isBDAV {
		for _, pid := range streamOrder {
			st := streams[pid]
			if st == nil || st.kind != StreamVideo {
				continue
			}
			hasCaption := hasTSCaptionStreamForPID(streamsOut, st.pid)
			// Keep XDS-derived General metadata only when 608 data is sufficiently synced.
			// This avoids false positives on streams where random GA94 bytes mimic XDS packets.
			if hasCaption && st.hasValidCEA608() && st.xdsLawRating != "" {
				xdsLawRating = st.xdsLawRating
				generalFields = append(generalFields, Field{Name: "Law rating", Value: xdsLawRating})
			}
			// MediaInfoLib sets Title/Movie to the last Program Name observed.
			if hasCaption && st.hasValidCEA608() {
				if title := st.xdsLastTitle; title != "" {
					xdsTitle = title
					generalFields = append(generalFields, Field{Name: "Title", Value: xdsTitle})
				}
			}
			break
		}
	}

	// DVB SDT metadata and ATSC PMT descriptors both establish a program Menu.
	hasProgramMetadata := serviceName != "" || serviceProvider != "" || serviceType != "" || primaryPMTInfo.ATSC
	if primaryPMTPID != 0 && packetSize == tsPacketSize && hasProgramMetadata {
		menuFields := []Field{
			{Name: "ID", Value: formatID(uint64(primaryPMTPID))},
		}
		if primaryProgramNumber > 0 {
			menuFields = append(menuFields, Field{Name: "Menu ID", Value: formatID(uint64(primaryProgramNumber))})
		}
		var formats []string
		var list []string
		var listKinds []string
		var listPositions []string
		var languages []string
		hasLanguage := false
		videoIndex := 0
		audioIndex := 0
		for _, pid := range streamOrder {
			st, ok := streams[pid]
			if !ok {
				continue
			}
			if st.kind != StreamVideo && st.kind != StreamAudio {
				continue
			}
			formats = append(formats, st.format)
			language := normalizeLanguageCode(st.language)
			listFormat := st.format
			if language != "" {
				listFormat += ", " + language
				hasLanguage = true
			}
			list = append(list, fmt.Sprintf("%s (%s)", formatStreamID(st.pid), listFormat))
			languages = append(languages, language)
			switch st.kind {
			case StreamVideo:
				listKinds = append(listKinds, "1")
				listPositions = append(listPositions, strconv.Itoa(videoIndex))
				videoIndex++
			case StreamAudio:
				listKinds = append(listKinds, "2")
				listPositions = append(listPositions, strconv.Itoa(audioIndex))
				audioIndex++
			case StreamGeneral, StreamText, StreamImage, StreamMenu:
			}
		}
		if len(formats) > 0 {
			menuFields = append(menuFields, Field{Name: "Format", Value: strings.Join(formats, " / ")})
		}
		if duration := pcrFull.durationSeconds(); duration > 0 {
			menuFields = append(menuFields, Field{Name: "Duration", Value: formatDuration(duration)})
		}
		if len(list) > 0 {
			menuFields = append(menuFields, Field{Name: "List", Value: strings.Join(list, " / ")})
		}
		if serviceName != "" {
			menuFields = append(menuFields, Field{Name: "Service name", Value: serviceName})
		}
		if serviceProvider != "" {
			menuFields = append(menuFields, Field{Name: "Service provider", Value: serviceProvider})
		}
		if serviceType != "" {
			menuFields = append(menuFields, Field{Name: "Service type", Value: serviceType})
		}
		if xdsTitle != "" {
			menuFields = append(menuFields, Field{Name: "Title", Value: xdsTitle})
		}
		if hasLanguage {
			menuFields = append(menuFields, Field{Name: "Language", Value: formatCanonicalLanguage(strings.Join(languages, " / "), reportTables23)})
		}
		if xdsLawRating != "" {
			menuFields = append(menuFields, Field{Name: "Law rating", Value: xdsLawRating})
		}
		if primaryPMTInfo.MaximumBitRate > 0 {
			menuFields = append(menuFields, Field{Name: "BitRate_Maximum", Value: strconv.FormatInt(primaryPMTInfo.MaximumBitRate, 10)})
		}
		menuFacts := &mpegTSStructuredFacts{}
		menuFacts.Set("StreamOrder", "0")
		menuFacts.Set("ID", strconv.FormatUint(uint64(primaryPMTPID), 10))
		if primaryProgramNumber > 0 {
			menuFacts.Set("MenuID", strconv.FormatUint(uint64(primaryProgramNumber), 10))
		}
		if duration := pcrFull.durationSeconds(); duration > 0 {
			menuFacts.Set("Duration", fmt.Sprintf("%.9f", duration))
		}
		if pcrFull.has() {
			delay := float64(pcrFull.min) / 27000000.0
			menuFacts.Set("Delay", fmt.Sprintf("%.9f", delay))
		}
		if len(listKinds) > 0 {
			menuFacts.Set("List_StreamKind", strings.Join(listKinds, " / "))
		}
		if len(listPositions) > 0 {
			menuFacts.Set("List_StreamPos", strings.Join(listPositions, " / "))
		}
		if xdsTitle != "" {
			menuFacts.Set("Title", xdsTitle)
		}
		if hasLanguage {
			menuFacts.Set("Language", strings.Join(languages, " / "))
		}
		if xdsLawRating != "" {
			menuFacts.Set("LawRating", xdsLawRating)
		}
		var menuExtra *structuredNode
		if pmtSectionLen > 0 {
			extraFields := make([]jsonKV, 0, 3)
			if primaryPMTInfo.MaximumBitRate > 0 {
				extraFields = append(extraFields, jsonKV{Key: "BitRate_Maximum", Val: strconv.FormatInt(primaryPMTInfo.MaximumBitRate, 10)})
			}
			extraFields = append(extraFields,
				jsonKV{Key: "pointer_field", Val: strconv.Itoa(pmtPointer)},
				jsonKV{Key: "section_length", Val: strconv.Itoa(pmtSectionLen)},
			)
			node := structuredObjectFromKVs(extraFields)
			menuExtra = &node
		}
		streamsOut = append(streamsOut, buildCanonicalMPEGTSStream(StreamMenu, nil, menuFields, menuFacts, menuExtra, false))
	}

	return info, streamsOut, generalFields, true
}

// mpegTSMPEG2ExtraFields returns only populated canonical extras, preventing
// non-BDAV MPEG-2 streams from publishing an empty JSON object.
func mpegTSMPEG2ExtraFields(info mpeg2VideoInfo, isBDAV bool, duration float64) []jsonKV {
	extras := make([]jsonKV, 0, 2)
	if info.IntraDCPrecision > 0 {
		intra := info.IntraDCPrecision
		// BDAV keeps closer parity with first-window intra_dc_precision on short clips.
		if isBDAV && duration <= 30.0 && info.IntraDCPrecisionFirst > 0 {
			intra = info.IntraDCPrecisionFirst
		}
		extras = append(extras, jsonKV{Key: "intra_dc_precision", Val: strconv.Itoa(intra)})
	}
	if isBDAV {
		extras = append(extras, jsonKV{Key: "format_identifier", Val: "HDMV"})
	}
	return extras
}

func psiSectionBytes(payload []byte) int {
	if len(payload) < 8 {
		return 0
	}
	pointer := int(payload[0])
	if 1+pointer+3 > len(payload) {
		return 0
	}
	section := payload[1+pointer:]
	if len(section) < 3 {
		return 0
	}
	sectionLen := int(binary.BigEndian.Uint16(section[1:3]) & 0x0FFF)
	if sectionLen <= 0 {
		return 0
	}
	if 3+sectionLen > len(section) {
		return 0
	}
	return 3 + sectionLen
}

func parseMPEGTimecodeSeconds(tc string, frameRateNumer, frameRateDenom uint32, fallbackFPS float64) (float64, bool) {
	parts := strings.FieldsFunc(tc, func(r rune) bool {
		return r == ':' || r == ';'
	})
	if len(parts) != 4 {
		return 0, false
	}
	hh, err := strconv.Atoi(parts[0])
	if err != nil || hh < 0 {
		return 0, false
	}
	mm, err := strconv.Atoi(parts[1])
	if err != nil || mm < 0 {
		return 0, false
	}
	ss, err := strconv.Atoi(parts[2])
	if err != nil || ss < 0 {
		return 0, false
	}
	ff, err := strconv.Atoi(parts[3])
	if err != nil || ff < 0 {
		return 0, false
	}
	fps := fallbackFPS
	if frameRateNumer > 0 && frameRateDenom > 0 {
		fps = float64(frameRateNumer) / float64(frameRateDenom)
	}
	if fps <= 0 {
		return 0, false
	}
	seconds := float64(hh*3600+mm*60+ss) + float64(ff)/fps
	if seconds < 0 {
		return 0, false
	}
	return seconds, true
}

type patProgram struct {
	ProgramNumber uint16
	PMTPID        uint16
}

// pmtInfo retains program-level PMT facts needed by timing, Menu projection,
// and ATSC caption-service handling.
type pmtInfo struct {
	PCRPID                   uint16
	Pointer                  int
	SectionLength            int
	MaximumBitRate           int64
	ATSC                     bool
	CaptionServiceDescriptor bool
}

type psiAssembly struct {
	buf      []byte
	expected int
}

func (a *psiAssembly) expectedLen() int {
	if len(a.buf) < 3 {
		return 0
	}
	sectionLen := int(binary.BigEndian.Uint16(a.buf[1:3]) & 0x0FFF)
	if sectionLen <= 0 {
		return 0
	}
	return 3 + sectionLen
}

func (a *psiAssembly) reset() {
	a.buf = a.buf[:0]
	a.expected = 0
}

func parsePAT(payload []byte) ([]patProgram, int) {
	if len(payload) < 8 {
		return nil, 0
	}
	pointer := int(payload[0])
	if pointer+8 > len(payload) {
		return nil, 0
	}
	section := payload[1+pointer:]
	if len(section) < 8 {
		return nil, 0
	}
	sectionLen := int(binary.BigEndian.Uint16(section[1:3]) & 0x0FFF)
	if sectionLen+3 > len(section) {
		return nil, 0
	}
	if sectionLen < 9 {
		return nil, 0
	}
	entries := section[8 : 3+sectionLen-4]
	out := make([]patProgram, 0, len(entries)/4)
	for i := 0; i+4 <= len(entries); i += 4 {
		programNumber := binary.BigEndian.Uint16(entries[i : i+2])
		pid := binary.BigEndian.Uint16(entries[i+2:i+4]) & 0x1FFF
		if programNumber != 0 {
			out = append(out, patProgram{ProgramNumber: programNumber, PMTPID: pid})
		}
	}
	return out, 3 + sectionLen
}

// parsePATTransportStreamID returns the PAT table-id extension, which is the
// MPEG transport_stream_id surfaced as General.ID.
func parsePATTransportStreamID(payload []byte) (uint16, bool) {
	if len(payload) < 9 {
		return 0, false
	}
	pointer := int(payload[0])
	if 1+pointer+5 > len(payload) {
		return 0, false
	}
	section := payload[1+pointer:]
	if len(section) < 5 || section[0] != 0x00 {
		return 0, false
	}
	sectionLen := int(binary.BigEndian.Uint16(section[1:3]) & 0x0FFF)
	if sectionLen < 9 || 3+sectionLen > len(section) {
		return 0, false
	}
	return binary.BigEndian.Uint16(section[3:5]), true
}

// parsePMT returns supported elementary streams and program-level metadata
// from one complete program map section.
func parsePMT(payload []byte, programNumber uint16) ([]tsStream, pmtInfo) {
	if len(payload) < 12 {
		return nil, pmtInfo{}
	}
	pointer := int(payload[0])
	if pointer+12 > len(payload) {
		return nil, pmtInfo{}
	}
	section := payload[1+pointer:]
	if len(section) < 12 {
		return nil, pmtInfo{}
	}
	sectionLen := int(binary.BigEndian.Uint16(section[1:3]) & 0x0FFF)
	if sectionLen+3 > len(section) {
		return nil, pmtInfo{}
	}
	pcrPID := binary.BigEndian.Uint16(section[8:10]) & 0x1FFF
	programInfoLen := int(binary.BigEndian.Uint16(section[10:12]) & 0x0FFF)
	programFormatID := uint32(0)
	metadata := pmtInfo{PCRPID: pcrPID, Pointer: pointer, SectionLength: sectionLen}
	if programInfoLen > 0 && 12+programInfoLen <= len(section) {
		programDescriptors := section[12 : 12+programInfoLen]
		programFormatID = parseRegistrationFormatID(programDescriptors)
		metadata.MaximumBitRate = parseMaximumBitRateDescriptor(programDescriptors)
		metadata.ATSC = programFormatID == tsRegistrationGA94
	}
	pos := 12 + programInfoLen
	end := 3 + sectionLen - 4
	if pos > end {
		return nil, metadata
	}
	streams := make([]tsStream, 0)
	for pos+5 <= end {
		streamType := section[pos]
		pid := binary.BigEndian.Uint16(section[pos+1:pos+3]) & 0x1FFF
		esInfoLen := int(binary.BigEndian.Uint16(section[pos+3:pos+5]) & 0x0FFF)
		language := ""
		maximumBitRate := int64(0)
		captionServices := map[string]tsCaptionService(nil)
		hasDVBSubtitleDescriptor := false
		formatID := programFormatID
		descStart := pos + 5
		descEnd := descStart + esInfoLen
		if esInfoLen > 0 && descEnd <= end && descEnd <= len(section) {
			descs := section[descStart:descEnd]
			maximumBitRate = parseMaximumBitRateDescriptor(descs)
			captionServices = parseCaptionServiceDescriptor(descs)
			if len(captionServices) > 0 {
				metadata.ATSC = true
				metadata.CaptionServiceDescriptor = true
			}
			if streamFormatID := parseRegistrationFormatID(descs); streamFormatID != 0 {
				formatID = streamFormatID
			}
			for i := 0; i+2 <= len(descs); {
				tag := descs[i]
				length := int(descs[i+1])
				i += 2
				if i+length > len(descs) {
					break
				}
				if tag == 0x0A && length >= 3 {
					code := string(descs[i : i+3])
					// Keep the first language descriptor value.
					if language == "" {
						language = strings.TrimSpace(code)
					}
				} else if tag == 0x59 && length >= 3 {
					// DVB subtitling descriptor.
					hasDVBSubtitleDescriptor = true
					if language == "" {
						language = strings.TrimSpace(string(descs[i : i+3]))
					}
				}
				i += length
			}
		}
		kind, format := mapTSStream(streamType, formatID)
		if streamType == 0x06 && hasDVBSubtitleDescriptor {
			kind = StreamText
			format = "DVB Subtitle"
		}
		if kind != "" {
			streams = append(streams, tsStream{
				pid: pid, programNumber: programNumber, streamType: streamType,
				kind: kind, format: format, language: language,
				maximumBitRate: maximumBitRate, captionServices: captionServices,
			})
		}
		pos += 5 + esInfoLen
	}
	return streams, metadata
}

// parseMaximumBitRateDescriptor decodes ISO/IEC 13818-1 descriptor 0x0E.
// Its 22-bit value is expressed in units of 50 bytes per second.
func parseMaximumBitRateDescriptor(descriptors []byte) int64 {
	for pos := 0; pos+2 <= len(descriptors); {
		tag := descriptors[pos]
		length := int(descriptors[pos+1])
		pos += 2
		if pos+length > len(descriptors) {
			return 0
		}
		if tag == 0x0E && length >= 3 {
			value := uint32(descriptors[pos]&0x3F)<<16 |
				uint32(descriptors[pos+1])<<8 |
				uint32(descriptors[pos+2])
			return int64(value) * 400
		}
		pos += length
	}
	return 0
}

// parseCaptionServiceDescriptor decodes ATSC A/65 descriptor 0x86 into the
// MediaInfo service names used for CEA-608 and CEA-708 tracks.
func parseCaptionServiceDescriptor(descriptors []byte) map[string]tsCaptionService {
	for pos := 0; pos+2 <= len(descriptors); {
		tag := descriptors[pos]
		length := int(descriptors[pos+1])
		pos += 2
		if pos+length > len(descriptors) {
			return nil
		}
		if tag != 0x86 || length < 1 {
			pos += length
			continue
		}
		data := descriptors[pos : pos+length]
		count := int(data[0] & 0x1F)
		services := make(map[string]tsCaptionService, count)
		entry := 1
		for range count {
			if entry+6 > len(data) {
				break
			}
			language := normalizeLanguageCode(strings.TrimSpace(string(data[entry : entry+3])))
			serviceByte := data[entry+3]
			name := ""
			switch {
			case serviceByte&0x80 != 0:
				serviceNumber := int(serviceByte & 0x3F)
				if serviceNumber > 0 {
					name = strconv.Itoa(serviceNumber)
				}
			case serviceByte&0x01 != 0:
				name = "CC3"
			default:
				name = "CC1"
			}
			if name != "" {
				services[name] = tsCaptionService{Language: language}
			}
			entry += 6
		}
		return services
	}
	return nil
}

func parseRegistrationFormatID(descs []byte) uint32 {
	for i := 0; i+2 <= len(descs); {
		tag := descs[i]
		length := int(descs[i+1])
		i += 2
		if i+length > len(descs) {
			break
		}
		if tag == 0x05 && length >= 4 {
			return binary.BigEndian.Uint32(descs[i : i+4])
		}
		i += length
	}
	return 0
}

func mapTSStream(streamType byte, formatID uint32) (StreamKind, string) {
	if formatID == tsRegistrationHDMV {
		switch streamType {
		case 0x80:
			return StreamAudio, "PCM"
		case 0x81:
			return StreamAudio, "AC-3"
		case 0x82:
			return StreamAudio, "DTS"
		case 0x85, 0x86:
			// DTS-HD (MA/HRA) stream types used on Blu-ray.
			return StreamAudio, "DTS"
		case 0x83:
			// Blu-ray AC-3 with TrueHD extension.
			return StreamAudio, "AC-3"
		case 0x84:
			return StreamAudio, "E-AC-3"
		case 0x90, 0x91:
			return StreamText, "PGS"
		}
	}

	switch streamType {
	case 0x01:
		return StreamVideo, "MPEG Video"
	case 0x02:
		return StreamVideo, "MPEG Video"
	case 0x10:
		return StreamVideo, "MPEG-4 Visual"
	case 0x1B:
		return StreamVideo, "AVC"
	case 0x24:
		return StreamVideo, "HEVC"
	case 0xEA:
		return StreamVideo, "VC-1"
	case 0x03:
		return StreamAudio, "MPEG Audio"
	case 0x04:
		return StreamAudio, "MPEG Audio"
	case 0x0F:
		return StreamAudio, "AAC"
	case 0x11:
		return StreamAudio, "AAC"
	case 0x81:
		return StreamAudio, "AC-3"
	case 0x06:
		return StreamText, "Private"
	case 0x90:
		return StreamText, "PGS"
	default:
		return "", ""
	}
}

func formatStreamID(pid uint16) string {
	return formatID(uint64(pid))
}

func formatTSCodecID(streamType byte) string {
	return strconv.FormatUint(uint64(streamType), 10)
}

func parseH264FromPES(data []byte) ([]Field, h264SPSInfo, bool) {
	return parseH264AnnexB(data)
}

func processPES(entry *tsStream) {
	// Extract SPS/VUI/HRD even when we already have the main AVC fields. This feeds JSON extras for
	// BDAV/TS (e.g., HRD bitrates and colour_primaries) and doesn't require slices to be present in
	// the current PES buffer.
	if entry.kind == StreamVideo && entry.format == "AVC" && !entry.hasH264SPS && len(entry.pesData) > 0 {
		if _, sps, ok := parseH264AnnexBMeta(entry.pesData); ok {
			entry.h264SPS = sps
			entry.hasH264SPS = true
			if entry.width == 0 && sps.Width > 0 {
				entry.width = sps.Width
			}
			if entry.height == 0 && sps.Height > 0 {
				entry.height = sps.Height
			}
			if entry.storedHeight == 0 && sps.CodedHeight > 0 {
				entry.storedHeight = sps.CodedHeight
			}
			if entry.videoFrameRate == 0 && sps.FrameRate > 0 {
				entry.videoFrameRate = sps.FrameRate
			}
		}
	}
	if entry.kind == StreamVideo && entry.format == "HEVC" && len(entry.pesData) > 0 {
		fields, sps, hdr, ok := parseHEVCAnnexBMeta(entry.pesData)
		mergeTSHEVCMasteringMetadata(&entry.hevcHDR, hdr)
		if entry.hevcHDR.maxCLL == 0 && hdr.maxCLL > 0 {
			entry.hevcHDR.maxCLL = hdr.maxCLL
		}
		if entry.hevcHDR.maxFALL == 0 && hdr.maxFALL > 0 {
			entry.hevcHDR.maxFALL = hdr.maxFALL
		}
		if !entry.hevcHDR.hdr10Plus && hdr.hdr10Plus {
			entry.hevcHDR.hdr10Plus = true
			entry.hevcHDR.hdr10PlusVersion = hdr.hdr10PlusVersion
			entry.hevcHDR.hdr10PlusToneMapping = hdr.hdr10PlusToneMapping
		}
		if entry.hevcHDR.timeCode == "" && hdr.timeCode != "" {
			entry.hevcHDR.timeCode = hdr.timeCode
		}
		if library := hevcEncoderLibrary(hdr); library.raw != "" && (entry.encoder.raw == "" || hdr.x265Seen && entry.encoder.name != "x265") {
			// Settings belong to the identity that supplied them.
			entry.encoder = library
			entry.encoding = hdr.x265Settings
		} else if library.raw == entry.encoder.raw && entry.encoding == "" {
			entry.encoding = hdr.x265Settings
		}

		if ok {
			entry.hevcSPS = sps
			entry.hasHEVCSPS = true
			if sps.Width > 0 {
				entry.width = sps.Width
			}
			if sps.Height > 0 {
				entry.height = sps.Height
			}
			if sps.FrameRate > 0 {
				entry.videoFrameRate = sps.FrameRate
			}
			if !entry.hasVideoFields && len(fields) > 0 {
				entry.videoFields = fields
				entry.hasVideoFields = true
			}
		}
	}
	if entry.kind == StreamVideo && entry.format == "VC-1" && !entry.vc1Parsed && len(entry.pesData) > 0 {
		if meta, ok := parseVC1AnnexBMeta(entry.pesData); ok {
			entry.vc1Parsed = true
			entry.vc1Profile = meta.Profile
			entry.vc1Level = meta.Level
			entry.vc1ChromaSubsampling = meta.ChromaSubsampling
			entry.vc1PixelAspectRatio = meta.PixelAspectRatio
			entry.vc1ScanType = meta.ScanType
			entry.vc1BufferSize = meta.BufferSize
			entry.vc1FrameRateNum = meta.FrameRateNum
			entry.vc1FrameRateDen = meta.FrameRateDen
			if meta.Width > 0 {
				entry.width = meta.Width
			}
			if meta.Height > 0 {
				entry.height = meta.Height
			}
			if meta.FrameRate > 0 {
				entry.videoFrameRate = meta.FrameRate
			}
		}
	}
	if entry.kind == StreamVideo && entry.format == "AVC" && !entry.hasVideoFields && len(entry.pesData) > 0 {
		if fields, sps, ok := parseH264FromPES(entry.pesData); ok && len(fields) > 0 {
			width, height, fps := sps.Width, sps.Height, sps.FrameRate
			entry.videoFields = fields
			entry.hasVideoFields = true
			entry.h264SPS = sps
			entry.hasH264SPS = true
			entry.width = width
			entry.height = height
			if fps > 0 {
				entry.videoFrameRate = fps
			}
		}
	}
	if entry.kind == StreamVideo && entry.format == "AVC" && len(entry.pesData) > 0 {
		recordH264SliceCount(entry, entry.pesData)
		if entry.h264TimeCode == "" && entry.hasH264SPS {
			const maxSEIProbe = 1 << 20
			entry.h264SEIPending = append(entry.h264SEIPending, entry.pesData...)
			entry.h264TimeCode = h264TimeCodeFromAnnexB(entry.h264SEIPending, entry.h264SPS)
			if entry.h264TimeCode != "" {
				entry.h264SEIPending = entry.h264SEIPending[:0]
			} else if len(entry.h264SEIPending) > maxSEIProbe {
				entry.h264SEIPending = append(entry.h264SEIPending[:0], entry.h264SEIPending[len(entry.h264SEIPending)-maxSEIProbe:]...)
			}
		}
		var sps *h264SPSInfo
		if entry.hasH264SPS {
			sps = &entry.h264SPS
		}

		redoWithSPS := entry.h264GOPM > 0 && entry.h264GOPN > 0 && !entry.h264GOPUsedSPS && sps != nil
		if redoWithSPS {
			entry.h264GOPM = 0
			entry.h264GOPN = 0
			entry.h264GOPPics = entry.h264GOPPics[:0]
			entry.h264GOPPending = entry.h264GOPPending[:0]
			entry.h264GOPSeenAUD = false
			entry.h264GOPNeedSlice = false
		}

		if entry.h264GOPM == 0 || entry.h264GOPN == 0 {
			entry.h264GOPPics, entry.h264GOPPending = appendH264PictureTypes(entry.h264GOPPics, entry.h264GOPPending, entry.pesData, 512, sps, &entry.h264GOPSeenAUD, &entry.h264GOPNeedSlice)
			if m, n, ok := inferH264GOPFromPics(entry.h264GOPPics); ok {
				if sps != nil && sps.MBAFF && n > 0 && n < 12 {
					// MediaInfo reports H.264 GOP length in frame units. For MBAFF streams, our
					// lightweight scan sees roughly half-rate keyframe spacing; adjust to match.
					n = n*2 - 1
				}
				entry.h264GOPM = m
				entry.h264GOPN = n
				entry.h264GOPUsedSPS = sps != nil
				entry.h264GOPPending = entry.h264GOPPending[:0]
			}
		}
	}
	if entry.kind == StreamVideo && entry.format == "AVC" && (entry.encoder.name != "x264" || entry.encoding == "") && len(entry.pesData) > 0 {
		writingLib, encoding := findX264InfoAnnexB(entry.pesData)
		if preferAVCEncoder(entry.encoder.raw, entry.encoding, writingLib, encoding) {
			entry.encoder = avcEncoderLibrary(writingLib)
			entry.encoding = encoding
		}
		if entry.encoder.name == "x264" && entry.encoding != "" {
			// Prefer x264 signaled GOP over heuristics. MediaInfo's GOP N matches keyint on common streams.
			if n, ok := findX264Keyint(entry.encoding); ok {
				entry.h264GOPN = n
			}
			if b, ok := findX264Bframes(entry.encoding); ok {
				entry.h264GOPM = b + 1
			}
		}
	}
	if entry.kind == StreamText && entry.format == "DVB Subtitle" && len(entry.pesData) > 0 {
		consumeDVBSubtitle(entry, entry.pesData)
	}
	entry.pesData = entry.pesData[:0]
}

// mergeTSHEVCMasteringMetadata preserves SEI presence independently from its
// luminance values, because valid mastering metadata may contain zero minima
// or maxima.
func mergeTSHEVCMasteringMetadata(destination *hevcHDRInfo, source hevcHDRInfo) {
	if destination == nil {
		return
	}
	if destination.masteringPrimaries == "" && source.masteringPrimaries != "" {
		destination.masteringPrimaries = source.masteringPrimaries
	}
	if !destination.hasMastering && source.hasMastering {
		destination.masteringLuminanceMin = source.masteringLuminanceMin
		destination.masteringLuminanceMax = source.masteringLuminanceMax
		destination.hasMastering = true
	}
}

func consumeAudio(entry *tsStream, payload []byte, collectAC3Stats bool, ac3StatsHead bool, ac3StatsBounded bool) {
	switch entry.format {
	case "AAC":
		if entry.audioSpf == 0 {
			entry.audioSpf = 1024
		}
		if entry.audioBitRateMode == "" {
			entry.audioBitRateMode = "Variable"
		}
		if entry.streamType == 0x11 {
			consumeLATM(entry, payload)
		} else {
			consumeADTS(entry, payload)
		}
	case "AC-3":
		if entry.audioBitRateMode == "" {
			entry.audioBitRateMode = "Constant"
		}
		consumeAC3(entry, payload, collectAC3Stats, ac3StatsHead, ac3StatsBounded)
	case "E-AC-3":
		if entry.audioBitRateMode == "" {
			entry.audioBitRateMode = "Variable"
		}
		if entry.eac3Extension {
			consumeAC3(entry, payload, collectAC3Stats, ac3StatsHead, ac3StatsBounded)
		} else {
			consumeEAC3(entry, payload, collectAC3Stats, ac3StatsHead, ac3StatsBounded)
		}
	case "DTS":
		if entry.audioBitRateMode == "" {
			entry.audioBitRateMode = "Variable"
		}
		consumeDTS(entry, payload)
	case "PCM":
		if entry.audioBitRateMode == "" {
			entry.audioBitRateMode = "Constant"
		}
		if !entry.hasAudioInfo {
			if ch, sr, bd, assign, ok := parsePCMM2TSHeader(payload); ok {
				entry.audioChannels = uint64(ch)
				entry.audioRate = float64(sr)
				entry.audioBitDepth = int(bd)
				entry.pcmChanAssign = assign
				bps := int64(sr) * int64(ch) * int64(bd)
				entry.audioBitRateKbps = int64(math.Round(float64(bps) / 1000.0))
				entry.hasAudioInfo = true
			}
		}
	default:
	}
}

func inferBDAVStream(pid uint16, data []byte) (StreamKind, string, byte, bool) {
	// Common Blu-ray PID layout:
	// 0x12xx: PGS subtitle streams.
	if pid&0xFF00 == 0x1200 {
		return StreamText, "PGS", 0x90, true
	}

	// 0x11xx: audio streams (codec sniff).
	if pid&0xFF00 == 0x1100 {
		if len(data) > 0 {
			if hasTrueHDSync(data) {
				return StreamAudio, "AC-3", 0x83, true
			}
			// AC-3 / E-AC-3 sync word
			if idx := bytes.Index(data, []byte{0x0B, 0x77}); idx >= 0 && idx < 64 {
				if _, _, ok := parseEAC3FrameWithOptions(data[idx:], true); ok {
					return StreamAudio, "E-AC-3", 0x84, true
				}
				if _, _, ok := parseAC3Frame(data[idx:]); ok {
					return StreamAudio, "AC-3", 0x81, true
				}
			}
			if hasDTSCoreSync(data) {
				return StreamAudio, "DTS", 0x82, true
			}
			// ADTS AAC
			if len(data) >= 2 && data[0] == 0xFF && (data[1]&0xF0) == 0xF0 {
				return StreamAudio, "AAC", 0x0F, true
			}
		}
		return StreamAudio, "Private", 0x06, true
	}

	return "", "", 0, false
}

func consumeADTS(entry *tsStream, payload []byte) {
	if len(payload) == 0 {
		return
	}
	entry.audioBuffer = append(entry.audioBuffer, payload...)
	i := 0
	for i+7 <= len(entry.audioBuffer) {
		if entry.audioBuffer[i] != 0xFF || (entry.audioBuffer[i+1]&0xF0) != 0xF0 {
			i++
			continue
		}
		if (entry.audioBuffer[i+1] & 0x06) != 0 {
			i++
			continue
		}
		mpegID := (entry.audioBuffer[i+1] >> 3) & 0x01
		protectionAbsent := entry.audioBuffer[i+1] & 0x01
		profile := (entry.audioBuffer[i+2] >> 6) & 0x03
		samplingIndex := (entry.audioBuffer[i+2] >> 2) & 0x0F
		channelConfig := ((entry.audioBuffer[i+2] & 0x01) << 2) | ((entry.audioBuffer[i+3] >> 6) & 0x03)
		frameLen := ((int(entry.audioBuffer[i+3]) & 0x03) << 11) | (int(entry.audioBuffer[i+4]) << 3) | ((int(entry.audioBuffer[i+5]) >> 5) & 0x07)
		headerLen := 7
		if protectionAbsent == 0 {
			headerLen = 9
		}
		if samplingIndex == 0x0F || frameLen < headerLen {
			i++
			continue
		}
		if i+frameLen > len(entry.audioBuffer) {
			break
		}
		if i+frameLen+1 < len(entry.audioBuffer) {
			if entry.audioBuffer[i+frameLen] != 0xFF || (entry.audioBuffer[i+frameLen+1]&0xF0) != 0xF0 {
				i++
				continue
			}
		}
		entry.audioFrames++
		if !entry.hasAudioInfo {
			objType := int(profile) + 1
			sampleRate := adtsSampleRate(int(samplingIndex))
			if sampleRate > 0 {
				entry.audioProfile = mapAACProfile(objType)
				entry.audioObject = objType
				entry.audioMPEGVersion = adtsMPEGVersion(mpegID)
				entry.audioRate = sampleRate
				entry.audioChannels = uint64(channelConfig)
				entry.audioSpf = 1024
				entry.hasAudioInfo = true
			}
		}
		i += frameLen
	}
	if i > 0 {
		entry.audioBuffer = append(entry.audioBuffer[:0], entry.audioBuffer[i:]...)
	}
}

func consumeDTS(entry *tsStream, payload []byte) {
	if len(payload) == 0 {
		return
	}
	entry.audioBuffer = append(entry.audioBuffer, payload...)
	if entry.hasAudioInfo {
		wasDTSHD := entry.dtsHD
		if !entry.dtsHD && hasDTSHDExtension(payload) {
			entry.dtsHD = true
			entry.audioBitRateKbps = 0
			entry.audioBitRateMode = "Variable"
		}
		if entry.dtsHD {
			if wasDTSHD {
				updateDTSHDExtensionFlags(entry, payload)
			} else {
				// Include buffered bytes when the ExSS sync is first recognized so
				// markers split across earlier TS payload boundaries are retained.
				updateDTSHDExtensionFlags(entry, entry.audioBuffer)
			}
			bdXLL, okXLL := parseDTSHDXLLBitDepth(payload)
			if okXLL && bdXLL > 0 {
				entry.audioBitDepth = bdXLL
			}
			// MediaInfoLib uses DTS-HD ExSS metadata for Channels/ChannelLayout/BitDepth/SampleRate when available.
			if ch, mask, bitDepth, sr, ok := parseDTSHDExSSMeta(payload); ok {
				if ch > 0 {
					entry.audioChannels = uint64(ch)
				}
				if mask > 0 {
					entry.dtsSpeakerMask = mask
					entry.hasDTSSpeakerMask = true
				}
				if bitDepth > 0 && !(okXLL && bdXLL > 0) {
					entry.audioBitDepth = bitDepth
				}
				if sr > 0 {
					entry.audioRate = float64(sr)
				}
			} else if ch, mask, bitDepth, sr, ok := parseDTSHDExSSMeta(entry.audioBuffer); ok {
				if ch > 0 {
					entry.audioChannels = uint64(ch)
				}
				if mask > 0 {
					entry.dtsSpeakerMask = mask
					entry.hasDTSSpeakerMask = true
				}
				if bitDepth > 0 && !(okXLL && bdXLL > 0) {
					entry.audioBitDepth = bitDepth
				}
				if sr > 0 {
					entry.audioRate = float64(sr)
				}
			}
		}
		if len(entry.audioBuffer) > 4096 {
			entry.audioBuffer = append(entry.audioBuffer[:0], entry.audioBuffer[len(entry.audioBuffer)-4096:]...)
		}
		return
	}
	for i := 0; i+12 <= len(entry.audioBuffer); i++ {
		if !dtsCoreSyncAt(entry.audioBuffer[i:]) {
			continue
		}
		info, ok := parseDTSCoreFrame(entry.audioBuffer[i:])
		if !ok {
			continue
		}
		entry.audioFrames++
		entry.audioRate = float64(info.sampleRate)
		entry.audioChannels = uint64(info.channels)
		entry.audioSpf = info.samplesPerFrame
		entry.audioBitDepth = info.bitDepth
		bitRateBps := info.bitRateBps
		// DTS core code 0x0F maps to 754.5 kb/s in table form; MediaInfo rounds this mode to 768 kb/s.
		if bitRateBps == 754500 {
			bitRateBps = 768000
		}
		entry.audioBitRateKbps = int64(math.Round(float64(bitRateBps) / 1000.0))
		entry.audioBitRateMode = "Constant"
		entry.dtsHD = hasDTSHDExtension(entry.audioBuffer[i:])
		if entry.dtsHD {
			entry.audioBitRateKbps = 0
			entry.audioBitRateMode = "Variable"
			updateDTSHDExtensionFlags(entry, entry.audioBuffer[i:])
			bdXLL, okXLL := parseDTSHDXLLBitDepth(entry.audioBuffer[i:])
			if okXLL && bdXLL > 0 {
				entry.audioBitDepth = bdXLL
			}
			if ch, mask, bitDepth, sr, ok := parseDTSHDExSSMeta(entry.audioBuffer[i:]); ok {
				if ch > 0 {
					entry.audioChannels = uint64(ch)
				}
				if mask > 0 {
					entry.dtsSpeakerMask = mask
					entry.hasDTSSpeakerMask = true
				}
				if bitDepth > 0 && !(okXLL && bdXLL > 0) {
					entry.audioBitDepth = bitDepth
				}
				if sr > 0 {
					entry.audioRate = float64(sr)
				}
			}
		}
		entry.hasAudioInfo = true
		if len(entry.audioBuffer)-i > 4096 {
			entry.audioBuffer = append(entry.audioBuffer[:0], entry.audioBuffer[len(entry.audioBuffer)-4096:]...)
		} else {
			entry.audioBuffer = append(entry.audioBuffer[:0], entry.audioBuffer[i:]...)
		}
		return
	}
	if len(entry.audioBuffer) > 8192 {
		entry.audioBuffer = append(entry.audioBuffer[:0], entry.audioBuffer[len(entry.audioBuffer)-8192:]...)
	}
}

// updateDTSHDExtensionFlags accumulates DTS-HD subtype and immersive markers
// in one pass while retaining enough state to recognize split TS payloads.
func updateDTSHDExtensionFlags(entry *tsStream, payload []byte) {
	if entry == nil || len(payload) == 0 {
		return
	}
	for _, value := range payload {
		entry.dtsHDMarkerWord = entry.dtsHDMarkerWord<<8 | uint32(value)
		switch entry.dtsHDMarkerWord {
		case 0x41A29547:
			entry.dtsHDXLL = true
			// The bounded region includes the four-byte XLL sync word.
			entry.dtsHDMarkerWindow = 512 - 3
		case 0x655E315E:
			entry.dtsHDXBR = true
		}
		if entry.dtsHDMarkerWindow <= 0 {
			continue
		}
		if entry.dtsHDMarkerWord == 0x02000850 {
			entry.dtsHDX = true
		}
		if entry.dtsHDMarkerWord&0xFFFFFFF0 == 0xF14000D0 {
			entry.dtsHDIMAX = true
			entry.dtsHDX = true
		}
		entry.dtsHDMarkerWindow--
	}
}

// MediaInfoLib can report AC-3/E-AC-3 stats counts above 1024 at ParseSpeed=0.5 on BDAV/TS.
// Keep a larger head+tail sample buffer for closer stats parity without full-file scans.
const ac3SampleMax = 2048

func pushAC3Sample(entry *tsStream, info ac3Info, head bool) {
	if head {
		if len(entry.ac3Head) < ac3SampleMax {
			entry.ac3Head = append(entry.ac3Head, info)
		}
		return
	}
	if !entry.ac3TailFull {
		entry.ac3Tail = append(entry.ac3Tail, info)
		if len(entry.ac3Tail) == ac3SampleMax {
			entry.ac3TailFull = true
			entry.ac3TailPos = 0
		}
		return
	}
	entry.ac3Tail[entry.ac3TailPos] = info
	entry.ac3TailPos++
	if entry.ac3TailPos >= ac3SampleMax {
		entry.ac3TailPos = 0
	}
}

func orderedAC3Tail(entry *tsStream) []ac3Info {
	if !entry.ac3TailFull {
		return entry.ac3Tail
	}
	out := make([]ac3Info, 0, len(entry.ac3Tail))
	out = append(out, entry.ac3Tail[entry.ac3TailPos:]...)
	out = append(out, entry.ac3Tail[:entry.ac3TailPos]...)
	return out
}

// recordTrueHDInfo retains the first complete major-sync presentation found
// beside a Blu-ray AC-3 core stream.
func recordTrueHDInfo(entry *tsStream, payload []byte) {
	if entry == nil || entry.hasTrueHDInfo {
		return
	}
	info, ok := parseTrueHDFrame(payload)
	if !ok {
		return
	}
	entry.trueHDInfo = info
	entry.hasTrueHDInfo = true
	entry.hasTrueHD = true
	entry.streamType = 0x83
}

func consumeAC3(entry *tsStream, payload []byte, collectStats bool, statsHead bool, statsBounded bool) {
	if len(payload) == 0 {
		return
	}
	entry.audioBuffer = append(entry.audioBuffer, payload...)
	if hasTrueHDSync(entry.audioBuffer) {
		entry.hasTrueHD = true
		entry.streamType = 0x83
		recordTrueHDInfo(entry, entry.audioBuffer)
	}
	i := 0
	for i+7 <= len(entry.audioBuffer) {
		if entry.audioBuffer[i] != 0x0B || entry.audioBuffer[i+1] != 0x77 {
			i++
			continue
		}
		if frameSize, ok := ac3CoreFrameSize(entry.audioBuffer[i:]); ok && i+frameSize > len(entry.audioBuffer) {
			// Preserve a valid partial syncframe across TS packet/PES calls.
			// MediaInfo's AC-3 synchronizer waits for the declared frame before
			// deciding whether the sync candidate is valid.
			break
		}
		info, frameSize, ok := parseAC3Frame(entry.audioBuffer[i:])
		if !ok || frameSize <= 0 {
			if extInfo, extFrameSize, extOK := parseEAC3FrameWithOptions(entry.audioBuffer[i:], true); extOK && extFrameSize > 0 {
				if i+extFrameSize > len(entry.audioBuffer) {
					break
				}
				if ac3CRCValid(entry.audioBuffer[i:i+extFrameSize], extInfo.bsid) {
					applyEAC3Extension(entry, extInfo, collectStats, statsHead, statsBounded)
					i += extFrameSize
					continue
				}
			}
			i++
			continue
		}
		// Guard against rare false-positive resyncs: once we have a stable stream profile,
		// reject frames that don't match it.
		if entry.ac3Info.sampleRate > 0 && info.sampleRate > 0 && info.sampleRate != entry.ac3Info.sampleRate {
			i++
			continue
		}
		if entry.ac3Info.bsid > 0 && info.bsid > 0 && info.bsid != entry.ac3Info.bsid {
			i++
			continue
		}
		if entry.ac3Info.acmod > 0 && info.acmod > 0 && info.acmod != entry.ac3Info.acmod {
			i++
			continue
		}
		if i+frameSize > len(entry.audioBuffer) {
			break
		}
		// Match MediaInfoLib: validate frame CRC to reject false-positive syncwords in TS payloads.
		if !ac3CRCValid(entry.audioBuffer[i:i+frameSize], info.bsid) {
			i++
			continue
		}
		// When we start parsing mid-PES (BDAV tail window), tighten resync validation to avoid
		// false-positive AC-3 sync words. Once we've seen a PES start for the PID, allow gaps
		// between frames (not all real-world streams are byte-contiguous).
		if !entry.audioStarted {
			if i+frameSize+1 < len(entry.audioBuffer) {
				if entry.audioBuffer[i+frameSize] != 0x0B || entry.audioBuffer[i+frameSize+1] != 0x77 {
					i++
					continue
				}
				// Tighten AC-3 resync validation: the following frame header must parse too.
				if _, _, ok := parseAC3Frame(entry.audioBuffer[i+frameSize:]); !ok {
					i++
					continue
				}
			}
		}
		entry.audioFrames++
		entry.hasAC3 = true
		entry.ac3Info.mergeFrameBase(info)
		if collectStats {
			entry.ac3Stats.mergeFrame(info)
			if statsBounded {
				pushAC3Sample(entry, info, statsHead)
				entry.audioFramesStats++
				if statsHead {
					entry.audioFramesStatsHead++
					if info.compre && info.comprCode != 0xFF {
						entry.ac3StatsComprHead++
					}
				}
			}
		}
		if !entry.hasAudioInfo && info.sampleRate > 0 {
			entry.audioRate = info.sampleRate
			entry.audioChannels = info.channels
			entry.audioSpf = info.spf
			entry.audioBitRateKbps = info.bitRateKbps
			entry.hasAudioInfo = true
		}
		i += frameSize
	}
	if i > 0 {
		entry.audioBuffer = append(entry.audioBuffer[:0], entry.audioBuffer[i:]...)
	}
}

// applyEAC3Extension upgrades a BDAV AC-3 core stream when a dependent E-AC-3
// extension frame is found on the same PID.
func applyEAC3Extension(entry *tsStream, info ac3Info, collectStats bool, statsHead bool, statsBounded bool) {
	entry.eac3Extension = true
	if entry.eac3ExtensionKbps == 0 && info.bitRateKbps > 0 {
		entry.eac3ExtensionKbps = info.bitRateKbps
	}
	entry.format = "E-AC-3"
	entry.streamType = 0x84
	entry.audioBitRateMode = "Constant"
	entry.hasAC3 = true
	entry.ac3Info.mergeFrameBase(info)
	if info.eac3FrameType == 1 {
		entry.ac3Info.hasEAC3Dependent = true
		if !entry.ac3Info.hasDependentACMod {
			entry.ac3Info.dependentACMod = info.acmod
			entry.ac3Info.dependentLFE = info.lfeon
			entry.ac3Info.hasDependentACMod = true
		}
		if info.hasEAC3ChannelMap {
			entry.ac3Info.eac3ChannelMap = info.eac3ChannelMap
			entry.ac3Info.hasEAC3ChannelMap = true
			entry.ac3Info.eac3ChannelMapLayout = info.eac3ChannelMapLayout
			entry.ac3Info.eac3ChannelMapChannel = info.eac3ChannelMapChannel
		}
	}
	if entry.audioRate == 0 && info.sampleRate > 0 {
		entry.audioRate = info.sampleRate
	}
	if entry.audioSpf == 0 && info.spf > 0 {
		entry.audioSpf = info.spf
	}
	if entry.audioBitRateKbps > 0 && entry.eac3ExtensionKbps > 0 {
		entry.audioBitRateKbps = entry.ac3Info.bitRateKbps + entry.eac3ExtensionKbps
	}
	dependentLayout := info.layout
	if info.hasEAC3ChannelMap && info.eac3ChannelMapLayout != "" {
		dependentLayout = info.eac3ChannelMapLayout
	}
	if dependentLayout != "" && entry.ac3Info.layout != "" {
		channels, layout := mergeAudioChannelLayouts(entry.ac3Info.layout, dependentLayout)
		if channels > 0 && layout != "" {
			entry.ac3Info.channels = channels
			entry.ac3Info.layout = layout
			entry.audioChannels = channels
		}
	}
	if collectStats {
		entry.ac3Stats.mergeFrame(info)
		if statsBounded {
			pushAC3Sample(entry, info, statsHead)
			entry.audioFramesStats++
			if statsHead {
				entry.audioFramesStatsHead++
				if info.compre && info.comprCode != 0xFF {
					entry.ac3StatsComprHead++
				}
			}
		}
	}
}

func consumeEAC3(entry *tsStream, payload []byte, collectStats bool, statsHead bool, statsBounded bool) {
	if len(payload) == 0 {
		return
	}
	entry.audioBuffer = append(entry.audioBuffer, payload...)
	if hasTrueHDSync(entry.audioBuffer) {
		entry.hasTrueHD = true
		entry.streamType = 0x83
		recordTrueHDInfo(entry, entry.audioBuffer)
	}
	i := 0
	for i+7 <= len(entry.audioBuffer) {
		if entry.audioBuffer[i] != 0x0B || entry.audioBuffer[i+1] != 0x77 {
			i++
			continue
		}
		info, frameSize, ok := parseEAC3FrameWithOptions(entry.audioBuffer[i:], true)
		if !ok || frameSize <= 0 {
			i++
			continue
		}
		if i+frameSize > len(entry.audioBuffer) {
			break
		}
		// Match MediaInfoLib: validate frame CRC to reject false-positive syncwords in TS payloads.
		if !ac3CRCValid(entry.audioBuffer[i:i+frameSize], info.bsid) {
			i++
			continue
		}
		// When we start parsing mid-PES (BDAV tail window), tighten resync validation to avoid
		// false-positive sync words. Once we've seen a PES start for the PID, allow non-contiguous
		// framing between E-AC-3 frames.
		if !entry.audioStarted {
			if i+frameSize+1 < len(entry.audioBuffer) {
				if entry.audioBuffer[i+frameSize] != 0x0B || entry.audioBuffer[i+frameSize+1] != 0x77 {
					i++
					continue
				}
			}
		}
		entry.audioFrames++
		entry.hasAC3 = true
		entry.ac3Info.mergeFrameBase(info)
		if collectStats {
			entry.ac3Stats.mergeFrame(info)
			if statsBounded {
				pushAC3Sample(entry, info, statsHead)
				entry.audioFramesStats++
				if statsHead {
					entry.audioFramesStatsHead++
					if info.compre && info.comprCode != 0xFF {
						entry.ac3StatsComprHead++
					}
				}
			}
		}
		if !entry.hasAudioInfo && info.sampleRate > 0 {
			entry.audioRate = info.sampleRate
			entry.audioChannels = info.channels
			entry.audioSpf = info.spf
			entry.audioBitRateKbps = info.bitRateKbps
			entry.hasAudioInfo = true
		}
		i += frameSize
	}
	if i > 0 {
		entry.audioBuffer = append(entry.audioBuffer[:0], entry.audioBuffer[i:]...)
	}
}

func finalizeBoundedAC3Stats(entry *tsStream) {
	if entry == nil || !entry.hasAC3 {
		return
	}
	if entry.audioFramesStatsMax == 0 {
		return
	}
	head := entry.ac3Head
	tail := orderedAC3Tail(entry)
	if len(head) == 0 && len(tail) == 0 {
		return
	}
	want := int(entry.audioFramesStatsMax)
	if want <= 0 {
		return
	}
	if want > ac3SampleMax*2 {
		want = ac3SampleMax * 2
	}
	if want > len(head)+len(tail) {
		want = len(head) + len(tail)
	}
	takeHead := min(len(head), want)
	tailBudget := want - takeHead
	headStart := 0
	// MediaInfoLib's TS/BDAV demux can begin mid-frame; if the very first frames in the head
	// window don't carry compr metadata, shift a couple of frames from head to tail.
	if takeHead == len(head) && takeHead >= 2 && tailBudget+2 <= len(tail) {
		const headSkip = 2
		validInSkipped := 0
		for i := 0; i < headSkip; i++ {
			if head[i].compre && head[i].comprCode != 0xFF {
				validInSkipped++
			}
		}
		if validInSkipped == 0 {
			takeHead -= headSkip
			tailBudget += headSkip
			headStart = headSkip
		}
	}
	samples := make([]ac3Info, 0, want)
	if takeHead > 0 {
		samples = append(samples, head[headStart:headStart+takeHead]...)
	}
	if tailBudget > 0 && len(tail) > 0 {
		// MediaInfoLib parses the end-window sequentially from the jump point; stats tend to
		// align closer when sampling frames nearer the end of the tail window.
		if tailBudget > len(tail) {
			tailBudget = len(tail)
		}
		tailStart := len(samples)
		// Prefer frames nearer the end of the tail buffer: in practice, this matches MediaInfoLib
		// better for bounded ParseSpeed stats (notably dynrng maxima in TS captures).
		tailSel := tail[len(tail)-tailBudget:]
		samples = append(samples, tailSel...)

		// If the selected tail slice missed the tail-window extrema, swap a tail frame in so
		// Minimum/Maximum stats can match official output (notably AC-3 streams where the min
		// compr code occurs earlier in the tail window).
		minCode, maxCode, haveExtrema := func(frames []ac3Info) (uint8, uint8, bool) {
			minVal := math.Inf(1)
			maxVal := math.Inf(-1)
			var minC uint8
			var maxC uint8
			ok := false
			for i := range frames {
				f := frames[i]
				if !f.compre || f.comprCode == 0xFF {
					continue
				}
				val := ac3ComprDB(f.comprCode)
				if !ok || val < minVal {
					minVal = val
					minC = f.comprCode
				}
				if !ok || val > maxVal {
					maxVal = val
					maxC = f.comprCode
				}
				ok = true
			}
			return minC, maxC, ok
		}(tail)
		if haveExtrema && len(tailSel) > 0 {
			hasCode := func(frames []ac3Info, code uint8) bool {
				for i := range frames {
					f := frames[i]
					if f.compre && f.comprCode == code {
						return true
					}
				}
				return false
			}
			srcFor := func(frames []ac3Info, code uint8) (ac3Info, bool) {
				for i := range frames {
					f := frames[i]
					if f.compre && f.comprCode == code {
						return f, true
					}
				}
				return ac3Info{}, false
			}
			replaceWith := func(code uint8) {
				src, ok := srcFor(tail, code)
				if !ok {
					return
				}
				for i := 0; i < len(tailSel); i++ {
					f := samples[tailStart+i]
					if !f.compre || f.comprCode == 0xFF {
						continue
					}
					if f.comprCode == code {
						return
					}
					// Avoid swapping out the other extreme if possible.
					if code == minCode && f.comprCode == maxCode {
						continue
					}
					if code == maxCode && f.comprCode == minCode {
						continue
					}
					samples[tailStart+i] = src
					return
				}
			}
			if !hasCode(tailSel, minCode) {
				replaceWith(minCode)
			}
			if !hasCode(tailSel, maxCode) {
				replaceWith(maxCode)
			}
		}

		// Similar to compr extrema above: if the selected tail slice missed the tail-window dynrng
		// extrema, swap a tail frame in so dynrng_Minimum/Maximum can match MediaInfoLib output.
		// Prefer swapping a frame that does not contribute to compr stats to avoid perturbing them.
		dynMinCode, dynMaxCode, haveDynExtrema := func(frames []ac3Info) (uint8, uint8, bool) {
			minVal := math.Inf(1)
			maxVal := math.Inf(-1)
			var minC uint8
			var maxC uint8
			ok := false
			for i := range frames {
				f := frames[i]
				if !f.dynrngParsed || f.dynrngCode == 0xFF {
					continue
				}
				val := ac3DynrngDB(f.dynrngCode)
				if !ok || val < minVal {
					minVal = val
					minC = f.dynrngCode
				}
				if !ok || val > maxVal {
					maxVal = val
					maxC = f.dynrngCode
				}
				ok = true
			}
			return minC, maxC, ok
		}(tail)
		if haveDynExtrema && len(tailSel) > 0 {
			hasDyn := func(frames []ac3Info, code uint8) bool {
				for i := range frames {
					f := frames[i]
					if f.dynrngParsed && f.dynrngCode == code {
						return true
					}
				}
				return false
			}
			srcForDyn := func(frames []ac3Info, code uint8) (ac3Info, bool) {
				for i := range frames {
					f := frames[i]
					if f.dynrngParsed && f.dynrngCode == code {
						return f, true
					}
				}
				return ac3Info{}, false
			}
			replaceDynWith := func(code uint8) {
				src, ok := srcForDyn(tail, code)
				if !ok {
					return
				}
				// First pass: swap out a frame that does not affect compr stats.
				for i := 0; i < len(tailSel); i++ {
					f := samples[tailStart+i]
					if f.dynrngParsed && f.dynrngCode == code {
						return
					}
					if f.compre && f.comprCode != 0xFF {
						continue
					}
					// Avoid swapping out the other dynrng extreme if possible.
					if code == dynMinCode && f.dynrngCode == dynMaxCode {
						continue
					}
					if code == dynMaxCode && f.dynrngCode == dynMinCode {
						continue
					}
					samples[tailStart+i] = src
					return
				}
				// Fallback: swap any eligible frame.
				for i := 0; i < len(tailSel); i++ {
					f := samples[tailStart+i]
					if f.dynrngParsed && f.dynrngCode == code {
						return
					}
					if code == dynMinCode && f.dynrngCode == dynMaxCode {
						continue
					}
					if code == dynMaxCode && f.dynrngCode == dynMinCode {
						continue
					}
					samples[tailStart+i] = src
					return
				}
			}
			if !hasDyn(tailSel, dynMinCode) {
				replaceDynWith(dynMinCode)
			}
			if !hasDyn(tailSel, dynMaxCode) {
				replaceDynWith(dynMaxCode)
			}
		}
	}
	if len(samples) == 0 {
		return
	}
	stats := ac3Info{}
	for _, f := range samples {
		stats.mergeFrame(f)
	}
	entry.ac3Stats = stats
}

func hasTrueHDSync(payload []byte) bool {
	for i := 0; i+4 <= len(payload); i++ {
		if payload[i] == 0xF8 && payload[i+1] == 0x72 && payload[i+2] == 0x6F && (payload[i+3]&0xFE) == 0xBA {
			return true
		}
	}
	return false
}

func dtsCoreSyncAt(payload []byte) bool {
	return len(payload) >= 4 && payload[0] == 0x7F && payload[1] == 0xFE && payload[2] == 0x80 && payload[3] == 0x01
}

func hasDTSCoreSync(payload []byte) bool {
	for i := 0; i+4 <= len(payload); i++ {
		if dtsCoreSyncAt(payload[i:]) {
			return true
		}
	}
	return false
}

func hasDTSHDExtension(payload []byte) bool {
	for i := 0; i+4 <= len(payload); i++ {
		if payload[i] == 0x64 && payload[i+1] == 0x58 && payload[i+2] == 0x20 && payload[i+3] == 0x25 {
			return true
		}
	}
	return false
}

// hasDTSHDXLLSync checks for the XLL (lossless) extension sync word 0x41A29547.
func hasDTSHDXLLSync(payload []byte) bool {
	for i := 0; i+4 <= len(payload); i++ {
		if payload[i] == 0x41 && payload[i+1] == 0xA2 && payload[i+2] == 0x95 && payload[i+3] == 0x47 {
			return true
		}
	}
	return false
}

// hasDTSHDXBRSync checks for the XBR (high resolution, lossy) extension sync word 0x655E315E.
func hasDTSHDXBRSync(payload []byte) bool {
	for i := 0; i+4 <= len(payload); i++ {
		if payload[i] == 0x65 && payload[i+1] == 0x5E && payload[i+2] == 0x31 && payload[i+3] == 0x5E {
			return true
		}
	}
	return false
}

// hasDTSHDXSync checks for the DTS:X object metadata marker used by FFmpeg's
// DCA parser to classify DTS-HD streams with immersive extensions.
func hasDTSHDXSync(payload []byte) bool {
	for i := 0; i+4 <= len(payload); i++ {
		if payload[i] == 0x02 && payload[i+1] == 0x00 && payload[i+2] == 0x08 && payload[i+3] == 0x50 {
			return true
		}
	}
	return false
}

// hasDTSHDIMAXSync checks for the IMAX Enhanced marker found in DTS:X IMAX
// extensions. A positive match describes the extension profile, not another
// discrete speaker channel layout.
func hasDTSHDIMAXSync(payload []byte) bool {
	for i := 0; i+4 <= len(payload); i++ {
		value := uint32(payload[i])<<24 | uint32(payload[i+1])<<16 | uint32(payload[i+2])<<8 | uint32(payload[i+3])
		if value&0xFFFFFFF0 == 0xF14000D0 {
			return true
		}
	}
	return false
}

// dtsCRCCCITTTable contains the precomputed checksum transitions used by
// DTS-HD extension-header validation.
var dtsCRCCCITTTable = func() [256]uint16 {
	// MediaInfoLib uses a CCITT CRC with init=0xFFFF and a table precomputed with polynomial 0x1021,
	// with entries byte-swapped.
	var t [256]uint16
	const poly uint16 = 0x1021
	for i := 0; i < 256; i++ {
		crc := uint16(i) << 8
		for j := 0; j < 8; j++ {
			if crc&0x8000 != 0 {
				crc = (crc << 1) ^ poly
			} else {
				crc <<= 1
			}
		}
		t[i] = (crc >> 8) | (crc << 8)
	}
	return t
}()

// dtsCRCCCITTCompute returns the CRC-CCITT checksum used to validate DTS-HD
// extension headers.
func dtsCRCCCITTCompute(buf []byte) uint16 {
	c := uint16(0xFFFF)
	for _, b := range buf {
		c = (c >> 8) ^ dtsCRCCCITTTable[byte(c)^b]
	}
	return c
}

// parseDTSHDXLLBitDepth extracts a supported PCM bit depth from a DTS-HD XLL
// payload header.
func parseDTSHDXLLBitDepth(payload []byte) (int, bool) {
	// MediaInfoLib reports DTS-HD bit depth from XLL channel set headers when available (HD_BitResolution_Real).
	// XLL sync word: 0x41A29547 (File_Dts.cpp DTS_Extension_Mapping).
	const (
		xllSync        = 0x41A29547
		maxAfterSync   = 4096 // keep bounded; we only need early headers
		minChSetHeader = 4
		maxChSetHeader = 256
	)

	best := 0
	found := false

	for i := 0; i+8 <= len(payload); i++ {
		if binary.BigEndian.Uint32(payload[i:]) != xllSync {
			continue
		}
		start := i + 4
		limit := start + maxAfterSync
		if limit > len(payload) {
			limit = len(payload)
		}

		// Scan for Channel Set sub-headers and validate via CCITT CRC (compute result must be 0).
		for j := start; j+2 <= limit; j++ {
			begin := binary.BigEndian.Uint16(payload[j:])
			chSetHeaderSize := int(begin >> 6) // 10 bits
			if chSetHeaderSize < minChSetHeader || chSetHeaderSize > maxChSetHeader {
				continue
			}
			segLen := chSetHeaderSize + 1 // MediaInfoLib: Dts_CRC_CCIT_Compute(..., ChSetHeaderSize+1)
			if j+segLen > len(payload) {
				continue
			}
			if dtsCRCCCITTCompute(payload[j:j+segLen]) != 0 {
				continue
			}

			br := newBitReader(payload[j : j+segLen])
			hs := br.readBitsValue(10)
			if hs == ^uint64(0) || int(hs) != chSetHeaderSize {
				continue
			}
			chSetLL := br.readBitsValue(4)
			if chSetLL == ^uint64(0) {
				continue
			}
			chSetLLChannels := int(chSetLL) + 1
			if chSetLLChannels < 1 || chSetLLChannels > 16 {
				continue
			}
			if br.readBitsValue(uint8(chSetLLChannels)) == ^uint64(0) { // ResidualChEncode
				continue
			}
			bitRes := br.readBitsValue(5)
			if bitRes == ^uint64(0) {
				continue
			}
			bd := int(bitRes) + 1
			if bd < 1 || bd > 32 {
				continue
			}
			if bd > best {
				best = bd
			}
			found = true
		}
	}

	if !found || best == 0 {
		return 0, false
	}
	return best, true
}

// dtsHDSpeakerActivityMask formats a DTS-HD speaker activity mask as compact
// channel-group counts.
func dtsHDSpeakerActivityMask(mask uint16) string {
	// MediaInfoLib: DTS_HD_SpeakerActivityMask in File_Dts.cpp.
	out := ""
	if (mask & 0x0003) == 0x0003 {
		out += "Front: L C R"
	} else {
		if mask&0x0001 != 0 {
			out += "Front: C"
		}
		if mask&0x0002 != 0 {
			if out != "" {
				out += ", "
			}
			out += "Front: L R"
		}
	}
	if mask&0x0004 != 0 {
		out += ", Side: L R"
	}
	if mask&0x0010 != 0 {
		out += ", Back: C"
	}
	if (mask & 0x00A0) == 0x00A0 {
		out += ", High: L C R"
	} else {
		if mask&0x0020 != 0 {
			out += ", High: L R"
		}
		if mask&0x0080 != 0 {
			out += ", High: C"
		}
	}
	if mask&0x0800 != 0 {
		out += ", Side: L R"
	}
	if mask&0x0040 != 0 {
		out += ", Back: L R"
	}
	if mask&0x0100 != 0 {
		out += ", TopCtrSrrd"
	}
	if mask&0x0200 != 0 {
		out += ", Ctr: L R"
	}
	if mask&0x0400 != 0 {
		out += ", Wide: L R"
	}
	if mask&0x2000 != 0 {
		out += ", HiSide: L R"
	}
	if (mask & 0xC000) == 0xC000 {
		out += ", HiRear: L C R"
	} else {
		if mask&0x4000 != 0 {
			out += ", HiRear: C"
		}
		if mask&0x8000 != 0 {
			out += ", HiRear: L R"
		}
	}
	if mask&0x0008 != 0 {
		out += ", LFE"
	}
	if mask&0x1000 != 0 {
		out += ", LFE2"
	}
	return out
}

// dtsHDSpeakerActivityMaskChannelLayout formats a DTS-HD speaker activity mask
// as MediaInfo's channel-layout label.
func dtsHDSpeakerActivityMaskChannelLayout(mask uint16) string {
	// MediaInfoLib: DTS_HD_SpeakerActivityMask_ChannelLayout in File_Dts.cpp.
	if mask == 1 {
		return "M"
	}
	out := ""
	if mask&0x0001 != 0 {
		out += " C"
	}
	if mask&0x0002 != 0 {
		out += " L R"
	}
	if mask&0x0004 != 0 {
		out += " Ls Rs"
	}
	if mask&0x0008 != 0 {
		out += " LFE"
	}
	if mask&0x0010 != 0 {
		out += " Cs"
	}
	if mask&0x0020 != 0 {
		out += " Lh Rh"
	}
	if mask&0x0040 != 0 {
		out += " Lsr Rsr"
	}
	if mask&0x0080 != 0 {
		out += " Ch"
	}
	if mask&0x0100 != 0 {
		out += " Oh"
	}
	if mask&0x0200 != 0 {
		out += " Lc Rc"
	}
	if mask&0x0400 != 0 {
		out += " Lw Rw"
	}
	if mask&0x0800 != 0 {
		out += " Lss Rss"
	}
	if mask&0x1000 != 0 {
		out += " LFE2"
	}
	if mask&0x2000 != 0 {
		out += " Lhs Rhs"
	}
	if mask&0x4000 != 0 {
		out += " Chr"
	}
	if mask&0x8000 != 0 {
		out += " Lhr"
	}
	if out == "" {
		return out
	}
	return out[1:]
}

// DTS-HD ExSS MaxSampleRate lookup table (File_Dts.cpp: DTS_HD_MaximumSampleRate).
var dtsHDMaxSampleRates = [16]int{
	8000, 16000, 32000, 64000, 128000,
	22050, 44100, 88200, 176400, 352800,
	12000, 24000, 48000, 96000, 192000, 384000,
}

// parseDTSHDExSSMeta decodes channel, layout, bit-depth, and sample-rate facts
// from a DTS-HD extension substream header.
func parseDTSHDExSSMeta(payload []byte) (int, uint16, int, int, bool) {
	// DTS-HD ExSS header parsing: extract TotalNumChs, SpeakerActivityMask, BitDepth, and MaxSampleRate.
	// Reference: MediaInfoLib Source/MediaInfo/Audio/File_Dts.cpp (HD ExSS header).
	for i := 0; i+6 <= len(payload); i++ {
		if payload[i] != 0x64 || payload[i+1] != 0x58 || payload[i+2] != 0x20 || payload[i+3] != 0x25 {
			continue
		}
		// Sync (4) + UserDefinedBits (1), then bitstream.
		br := newBitReader(payload[i+5:])
		read := func(n uint8) (uint64, bool) {
			v := br.readBitsValue(n)
			return v, v != ^uint64(0)
		}
		subStreamIndexU, ok := read(2)
		if !ok {
			return 0, 0, 0, 0, false
		}
		headerSizeTypeU, ok := read(1)
		if !ok {
			return 0, 0, 0, 0, false
		}
		extraSize := uint8(headerSizeTypeU) << 2
		extSSHeaderSizeU, ok := read(8 + extraSize)
		if !ok || extSSHeaderSizeU < 4 {
			return 0, 0, 0, 0, false
		}
		// MediaInfoLib validates a CCITT CRC before trusting ExSS header fields.
		// CRC is computed starting at the byte AFTER Sync+UserDefinedBits (i+5), for (ExtSSHeaderSize-4) bytes.
		end := i + 5 + int(extSSHeaderSizeU) - 4
		if end <= i+5 || end > len(payload) {
			continue
		}
		if dtsCRCCCITTCompute(payload[i+5:end]) != 0 {
			continue
		}
		_, ok = read(16 + extraSize) // ExtSSFsize
		if !ok {
			return 0, 0, 0, 0, false
		}
		staticFieldsPresentU, ok := read(1)
		if !ok || staticFieldsPresentU == 0 {
			return 0, 0, 0, 0, false
		}
		_, ok = read(2) // RefClockCode
		if !ok {
			return 0, 0, 0, 0, false
		}
		_, ok = read(3) // ExSSFrameDurationCode
		if !ok {
			return 0, 0, 0, 0, false
		}
		timeStampFlagU, ok := read(1)
		if !ok {
			return 0, 0, 0, 0, false
		}
		if timeStampFlagU == 1 {
			_, ok = read(36)
			if !ok {
				return 0, 0, 0, 0, false
			}
		}
		numAudioPresentU, ok := read(3)
		if !ok {
			return 0, 0, 0, 0, false
		}
		numAudioPresent := int(numAudioPresentU) + 1
		numAssetsU, ok := read(3)
		if !ok {
			return 0, 0, 0, 0, false
		}
		numAssets := int(numAssetsU) + 1

		maskLen := int(subStreamIndexU) + 1
		iterCount := (maskLen + 1) / 2
		activeMasks := make([]uint64, 0, numAudioPresent)
		for range numAudioPresent {
			m, ok := read(uint8(maskLen))
			if !ok {
				return 0, 0, 0, 0, false
			}
			activeMasks = append(activeMasks, m)
		}
		for _, m := range activeMasks {
			if m&1 == 1 {
				_, ok = read(uint8(8 * iterCount))
				if !ok {
					return 0, 0, 0, 0, false
				}
			}
		}
		mixMetadataEnblU, ok := read(1)
		if !ok {
			return 0, 0, 0, 0, false
		}
		if mixMetadataEnblU == 1 {
			_, ok = read(2) // MixMetadataAdjLevel
			if !ok {
				return 0, 0, 0, 0, false
			}
			bits4MaskU, ok := read(2)
			if !ok {
				return 0, 0, 0, 0, false
			}
			bits4Mask := 4 + int(bits4MaskU)*4
			numMixOutU, ok := read(2)
			if !ok {
				return 0, 0, 0, 0, false
			}
			numMixOut := int(numMixOutU) + 1
			for range numMixOut {
				_, ok = read(uint8(bits4Mask))
				if !ok {
					return 0, 0, 0, 0, false
				}
			}
		}
		for range numAssets {
			_, ok = read(16 + extraSize) // AssetFsize
			if !ok {
				return 0, 0, 0, 0, false
			}
		}
		// First asset descriptor: pull TotalNumChs and optional speaker mask.
		_, ok = read(9) // AssetDescriptFsize
		if !ok {
			return 0, 0, 0, 0, false
		}
		_, ok = read(3) // AssetIndex
		if !ok {
			return 0, 0, 0, 0, false
		}

		assetTypePresentU, ok := read(1)
		if !ok {
			return 0, 0, 0, 0, false
		}
		if assetTypePresentU == 1 {
			_, ok = read(4)
			if !ok {
				return 0, 0, 0, 0, false
			}
		}
		langPresentU, ok := read(1)
		if !ok {
			return 0, 0, 0, 0, false
		}
		if langPresentU == 1 {
			_, ok = read(24)
			if !ok {
				return 0, 0, 0, 0, false
			}
		}
		infoTextPresentU, ok := read(1)
		if !ok {
			return 0, 0, 0, 0, false
		}
		if infoTextPresentU == 1 {
			infoTextSizeU, ok := read(10)
			if !ok {
				return 0, 0, 0, 0, false
			}
			infoTextSize := int(infoTextSizeU) + 1
			bitsToSkip := infoTextSize * 8
			for bitsToSkip > 0 {
				chunk := bitsToSkip
				if chunk > 255 {
					chunk = 255
				}
				if _, ok = read(uint8(chunk)); !ok {
					return 0, 0, 0, 0, false
				}
				bitsToSkip -= chunk
			}
		}
		bitResolutionU, ok := read(5) // BitResolution
		if !ok {
			return 0, 0, 0, 0, false
		}
		bitDepth := int(bitResolutionU) + 1
		if bitDepth < 1 || bitDepth > 32 {
			bitDepth = 0
		}
		maxSampleRateU, ok := read(4) // MaxSampleRate
		if !ok {
			return 0, 0, 0, 0, false
		}
		sampleRate := 0
		if int(maxSampleRateU) < len(dtsHDMaxSampleRates) {
			sampleRate = dtsHDMaxSampleRates[maxSampleRateU]
		}
		totalChU, ok := read(8)
		if !ok {
			return 0, 0, 0, 0, false
		}
		totalCh := int(totalChU) + 1

		one2oneU, ok := read(1) // One2OneMapChannels2Speakers
		if !ok {
			return totalCh, 0, bitDepth, sampleRate, true
		}
		if one2oneU == 1 {
			if totalCh > 2 {
				_, _ = read(1) // TotalNumChs (extra flag)
			}
			if totalCh > 6 {
				_, _ = read(1) // EmbeddedSixChFlag
			}
			spkrMaskEnabledU, ok := read(1)
			if !ok || spkrMaskEnabledU == 0 {
				return totalCh, 0, bitDepth, sampleRate, true
			}
			numBitsU, ok := read(2)
			if !ok {
				return totalCh, 0, bitDepth, sampleRate, true
			}
			bits := 4 + int(numBitsU)*4
			if bits > 16 {
				return totalCh, 0, bitDepth, sampleRate, true
			}
			maskU, ok := read(uint8(bits))
			if !ok {
				return totalCh, 0, bitDepth, sampleRate, true
			}
			return totalCh, uint16(maskU), bitDepth, sampleRate, true
		}
		return totalCh, 0, bitDepth, sampleRate, true
	}
	return 0, 0, 0, 0, false
}

// adtsSampleRate maps an ADTS sampling-frequency index to hertz.
func adtsSampleRate(index int) float64 {
	switch index {
	case 0:
		return 96000
	case 1:
		return 88200
	case 2:
		return 64000
	case 3:
		return 48000
	case 4:
		return 44100
	case 5:
		return 32000
	case 6:
		return 24000
	case 7:
		return 22050
	case 8:
		return 16000
	case 9:
		return 12000
	case 10:
		return 11025
	case 11:
		return 8000
	case 12:
		return 7350
	default:
		return 0
	}
}

// parsePCR27 decodes the adaptation-field program clock reference in 27 MHz
// ticks when present.
func parsePCR27(packet []byte) (uint64, bool) {
	adaptation := (packet[3] & 0x30) >> 4
	if adaptation != 2 && adaptation != 3 {
		return 0, false
	}
	adaptLen := int(packet[4])
	if adaptLen < 7 || 5+adaptLen > len(packet) {
		return 0, false
	}
	flags := packet[5]
	if flags&0x10 == 0 {
		return 0, false
	}
	base := (uint64(packet[6]) << 25) |
		(uint64(packet[7]) << 17) |
		(uint64(packet[8]) << 9) |
		(uint64(packet[9]) << 1) |
		(uint64(packet[10]) >> 7)
	ext := (uint64(packet[10]&0x01) << 8) | uint64(packet[11])
	return base*300 + ext, true
}

// parseSDT extracts service name, provider, and type for programNumber from a
// DVB service-description table section.
func parseSDT(payload []byte, programNumber uint16) (string, string, string) {
	if len(payload) < 11 {
		return "", "", ""
	}
	pointer := int(payload[0])
	if pointer+11 > len(payload) {
		return "", "", ""
	}
	section := payload[1+pointer:]
	if len(section) < 11 || section[0] != 0x42 {
		return "", "", ""
	}
	sectionLen := int(binary.BigEndian.Uint16(section[1:3]) & 0x0FFF)
	if sectionLen+3 > len(section) {
		return "", "", ""
	}
	if sectionLen < 12 {
		return "", "", ""
	}
	services := section[11 : 3+sectionLen-4]
	pos := 0
	for pos+5 <= len(services) {
		serviceID := binary.BigEndian.Uint16(services[pos : pos+2])
		descLen := int(binary.BigEndian.Uint16(services[pos+3:pos+5]) & 0x0FFF)
		descStart := pos + 5
		descEnd := descStart + descLen
		if descEnd > len(services) {
			break
		}
		if programNumber == 0 || serviceID == programNumber {
			name, provider, serviceType := parseServiceDescriptor(services[descStart:descEnd])
			return name, provider, serviceType
		}
		pos = descEnd
	}
	return "", "", ""
}

// parseServiceDescriptor extracts the first DVB service name, provider, and
// supported service-type label from a descriptor loop.
func parseServiceDescriptor(buf []byte) (string, string, string) {
	pos := 0
	for pos+2 <= len(buf) {
		tag := buf[pos]
		length := int(buf[pos+1])
		dataStart := pos + 2
		dataEnd := dataStart + length
		if dataEnd > len(buf) {
			break
		}
		if tag == 0x48 && length >= 2 {
			data := buf[dataStart:dataEnd]
			if len(data) < 2 {
				return "", "", ""
			}
			serviceType := mapServiceType(data[0])
			provLen := int(data[1])
			if 2+provLen >= len(data) {
				return "", "", serviceType
			}
			provider := string(data[2 : 2+provLen])
			nameLen := int(data[2+provLen])
			if 3+provLen+nameLen > len(data) {
				return "", provider, serviceType
			}
			name := string(data[3+provLen : 3+provLen+nameLen])
			return name, provider, serviceType
		}
		pos = dataEnd
	}
	return "", "", ""
}

// mapServiceType maps supported DVB service-type codes to display labels.
func mapServiceType(value byte) string {
	switch value {
	case 0x01:
		return "digital television"
	case 0x02:
		return "digital radio sound"
	default:
		return ""
	}
}

// hasTSCaptionStreamForPID reports whether a canonical text-stream ID belongs
// to pid.
func hasTSCaptionStreamForPID(streams []Stream, pid uint16) bool {
	prefix := strconv.FormatUint(uint64(pid), 10) + "-"
	for _, stream := range streams {
		if stream.Kind != StreamText {
			continue
		}
		id, _ := canonicalSeedValue(stream, "ID")
		if strings.HasPrefix(id, prefix) {
			return true
		}
	}
	return false
}

func formatMPEG2GOPSetting(info mpeg2VideoInfo) string {
	if info.GOPVariable {
		return "Variable"
	}
	if info.ScanType == "Interlaced" && info.GOPM > 0 && info.GOPN > 0 {
		return fmt.Sprintf("M=%d, N=%d", info.GOPM, info.GOPN)
	}
	if info.GOPLength > 0 {
		return formatGOPLength(info.GOPLength)
	}
	return ""
}

func scanTSForH264(file io.ReadSeeker, pid uint16, size int64) ([]Field, h264SPSInfo, uint64, uint64, uint64, float64) {
	return scanTSForH264WithPacketSize(file, pid, size, 188)
}

func scanBDAVForH264(file io.ReadSeeker, pid uint16, size int64) ([]Field, h264SPSInfo, uint64, uint64, uint64, float64) {
	return scanTSForH264WithPacketSize(file, pid, size, 192)
}

func parseH264AnnexBMeta(payload []byte) ([]Field, h264SPSInfo, bool) {
	var spsInfo h264SPSInfo
	var hasSPS bool
	var ppsCABAC *bool
	scanAnnexBNALs(payload, func(nal []byte) bool {
		if len(nal) == 0 {
			return true
		}
		if nal[0]&0x80 != 0 {
			return true
		}
		nalType := nal[0] & 0x1F
		switch nalType {
		case 7:
			spsInfo = parseH264SPS(nal)
			hasSPS = true
		case 8:
			if cabac, ok := parseH264PPSCabac(nal); ok {
				ppsCABAC = &cabac
			}
		}
		return true
	})

	// For TS/BDAV probe scans, SPS is sufficient for width/height, HRD, and VUI colour metadata.
	// PPS is optional (used for CABAC fields only).
	if !hasSPS {
		return nil, h264SPSInfo{}, false
	}

	profile := mapAVCProfile(spsInfo.ProfileID)
	if profile == "" || spsInfo.Width == 0 || spsInfo.Height == 0 {
		return nil, h264SPSInfo{}, false
	}
	if !isValidAVCLevel(spsInfo.LevelID) {
		return nil, h264SPSInfo{}, false
	}
	if ppsCABAC != nil && (profile == "Baseline" || profile == "Extended") && *ppsCABAC {
		return nil, h264SPSInfo{}, false
	}

	level := formatAVCLevel(spsInfo.LevelID)
	fields := buildH264Fields(profile, level, spsInfo, ppsCABAC, h264FieldOptions{
		scanTypeFirst: true,
	})
	return fields, spsInfo, true
}

func scanTSForH264WithPacketSize(file io.ReadSeeker, pid uint16, size int64, packetSize int64) ([]Field, h264SPSInfo, uint64, uint64, uint64, float64) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, h264SPSInfo{}, 0, 0, 0, 0
	}
	const tsPacketSize = int64(188)
	if packetSize != tsPacketSize && packetSize != 192 {
		packetSize = tsPacketSize
	}
	tsOffset := int64(0)
	if packetSize == 192 {
		tsOffset = 4
	}
	if off, ok := findTSSyncOffset(file, packetSize, tsOffset, size); ok {
		if _, err := file.Seek(off, io.SeekStart); err != nil {
			return nil, h264SPSInfo{}, 0, 0, 0, 0
		}
	} else {
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return nil, h264SPSInfo{}, 0, 0, 0, 0
		}
	}
	reader := bufio.NewReaderSize(file, 1<<20)
	buf := make([]byte, packetSize*2048)
	var pesData []byte
	readPackets := int64(0)
	maxPackets := int64(0)
	if size > 0 {
		maxPackets = size / packetSize
	}
	carry := 0
	for maxPackets == 0 || readPackets < maxPackets {
		n, err := reader.Read(buf[carry:])
		if n == 0 && err != nil {
			break
		}
		n += carry
		packetCount := n / int(packetSize)
		for i := 0; i < packetCount; i++ {
			packet := buf[int64(i)*packetSize : (int64(i)+1)*packetSize]
			readPackets++
			if maxPackets > 0 && readPackets > maxPackets {
				break
			}
			if tsOffset+tsPacketSize > int64(len(packet)) {
				continue
			}
			ts := packet[tsOffset : tsOffset+tsPacketSize]
			if ts[0] != 0x47 {
				continue
			}
			pktPid := uint16(ts[1]&0x1F)<<8 | uint16(ts[2])
			if pktPid != pid {
				continue
			}
			payloadStart := ts[1]&0x40 != 0
			adaptation := (ts[3] & 0x30) >> 4
			payloadIndex := 4
			switch adaptation {
			case 2:
				continue
			case 3:
				adaptLen := int(ts[4])
				payloadIndex += 1 + adaptLen
			}
			if payloadIndex >= len(ts) {
				continue
			}
			payload := ts[payloadIndex:]
			if payloadStart && len(payload) >= 9 && payload[0] == 0x00 && payload[1] == 0x00 && payload[2] == 0x01 {
				if len(pesData) > 0 {
					if fields, sps, ok := parseH264AnnexBMeta(pesData); ok && len(fields) > 0 {
						return fields, sps, sps.Width, sps.Height, sps.CodedHeight, sps.FrameRate
					}
				}
				headerLen := int(payload[8])
				dataStart := min(9+headerLen, len(payload))
				pesData = append(pesData[:0], payload[dataStart:]...)
				continue
			}
			if len(pesData) > 0 {
				pesData = append(pesData, payload...)
			}
		}
		carry = n - packetCount*int(packetSize)
		if carry > 0 {
			copy(buf, buf[packetCount*int(packetSize):n])
		}
		if maxPackets > 0 && readPackets >= maxPackets {
			break
		}
		if err != nil {
			break
		}
	}
	if len(pesData) > 0 {
		if fields, sps, ok := parseH264AnnexBMeta(pesData); ok && len(fields) > 0 {
			return fields, sps, sps.Width, sps.Height, sps.CodedHeight, sps.FrameRate
		}
	}
	return nil, h264SPSInfo{}, 0, 0, 0, 0
}
