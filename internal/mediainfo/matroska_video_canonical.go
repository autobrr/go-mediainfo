package mediainfo

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// matroskaVideoCanonicalFacts contains common TrackEntry facts for static
// Matroska video codecs whose metadata does not require a frame probe.
type matroskaVideoCanonicalFacts struct {
	format          string
	codecID         string
	codecPrivate    []byte
	trackName       string
	languageCode    string
	displayLanguage string
	trackNumber     uint64
	trackUID        uint64
	contentCompAlgo uint64
	defaultDuration uint64
	timecodeScale   uint64
	segmentDuration float64
	durationPrec    int
	bitRate         uint64
	video           matroskaVideoInfo
	vc1             vc1Meta
	sps             h264SPSInfo
	rawSPS          h264SPSInfo
	avc             avcConfigInfo
	hevc            hevcConfigInfo
	invalidAVCHRD   bool
	hdrFormat       string
	defaultValue    bool
	forcedValue     bool
	serviceKinds    []string
}

// matroskaAVCCanonicalSeed builds an AVC stream directly from avcC, SPS, PPS,
// TrackEntry, and segment timing facts.
func matroskaAVCCanonicalSeed(facts matroskaVideoCanonicalFacts) []fieldEntry {
	builder := newMatroskaVideoCanonicalBuilder(facts)
	applyMatroskaVideoContainerHDR(builder, facts)
	applyMatroskaAVCCanonicalCodec(builder, facts)
	applyMatroskaVideoCanonicalTail(builder, facts)
	applyMatroskaVideoHRD(builder, facts)
	return builder.Snapshot(canonicalStreamPolicy{}).canonicalSeed
}

// matroskaHEVCCanonicalSeed builds an HEVC stream directly from hvcC, SPS,
// TrackEntry, and segment timing facts.
func matroskaHEVCCanonicalSeed(facts matroskaVideoCanonicalFacts) []fieldEntry {
	builder := newMatroskaVideoCanonicalBuilder(facts)
	applyMatroskaVideoContainerHDR(builder, facts)
	applyMatroskaHEVCCanonicalCodec(builder, facts)
	applyMatroskaVideoCanonicalTail(builder, facts)
	applyMatroskaVideoHRD(builder, facts)
	return builder.Snapshot(canonicalStreamPolicy{}).canonicalSeed
}

// matroskaStaticVideoCanonicalSeed builds a VP8, VP9, or AV1 stream directly
// from TrackEntry and codec-configuration facts.
func matroskaStaticVideoCanonicalSeed(facts matroskaVideoCanonicalFacts) []fieldEntry {
	builder := newMatroskaVideoCanonicalBuilder(facts)
	applyMatroskaStaticVideoCodecFacts(builder, facts)
	applyMatroskaVideoCanonicalTail(builder, facts)
	return builder.Snapshot(canonicalStreamPolicy{}).canonicalSeed
}

// matroskaProbedVideoCanonicalSeed builds the TrackEntry portion of an MPEG
// video stream; bounded elementary-stream probes append codec-specific facts.
func matroskaProbedVideoCanonicalSeed(facts matroskaVideoCanonicalFacts) []fieldEntry {
	builder := newMatroskaVideoCanonicalBuilder(facts)
	applyMatroskaVideoCanonicalTail(builder, facts)
	return builder.Snapshot(canonicalStreamPolicy{}).canonicalSeed
}

// matroskaVC1CanonicalSeed builds a VC-1 stream directly from its BITMAPINFO,
// Annex B, TrackEntry, and segment timing facts.
func matroskaVC1CanonicalSeed(facts matroskaVideoCanonicalFacts) []fieldEntry {
	builder := newMatroskaVideoCanonicalBuilder(facts)
	profile := facts.vc1.Profile
	if profile == "" {
		profile = "Advanced"
	}
	level := facts.vc1.Level
	if level == 0 {
		level = 3
	}
	levelText := strconv.Itoa(level)
	builder.Fill("Format_Profile", profile, "Format profile", profile)
	builder.Fill("Format_Level", levelText, "Format level", levelText)
	builder.Fill("ColorSpace", "YUV", "Color space", "YUV")
	chroma := facts.vc1.ChromaSubsampling
	if chroma == "" {
		chroma = "4:2:0"
	}
	builder.Fill("ChromaSubsampling", chroma, "Chroma subsampling", chroma)
	builder.Fill("BitDepth", "8", "Bit depth", "8 bits")
	scanType := facts.vc1.ScanType
	if scanType == "" {
		scanType = "Progressive"
	}
	builder.Fill("ScanType", scanType, "Scan type", scanType)
	builder.Fill("Compression_Mode", "Lossy", "Compression mode", "Lossy")
	applyMatroskaVideoCanonicalTail(builder, facts)
	if facts.vc1.BufferSize > 0 {
		builder.Structured("BufferSize", strconv.FormatInt(facts.vc1.BufferSize, 10))
	}
	return builder.Snapshot(canonicalStreamPolicy{}).canonicalSeed
}

// newMatroskaVideoCanonicalBuilder records common format, identity, muxing,
// and codec identifiers before codec-specific facts are appended.
func newMatroskaVideoCanonicalBuilder(facts matroskaVideoCanonicalFacts) *canonicalStreamBuilder {
	builder := newCanonicalStreamBuilder(StreamVideo)
	builder.Fill("Format", facts.format, "Format", facts.format)
	if facts.trackNumber > 0 {
		value := strconv.FormatUint(facts.trackNumber, 10)
		builder.Fill("ID", value, "ID", value)
	}
	if facts.contentCompAlgo == 3 {
		builder.Fill("MuxingMode", "Header stripping", "Muxing mode", "Header stripping")
	}
	if facts.codecID != "" {
		builder.Fill("CodecID", facts.codecID, "Codec ID", facts.codecID)
	}
	return builder
}

// applyMatroskaVideoCanonicalTail records common identity, timing, geometry,
// color, language, service, and disposition facts after codec-specific fields.
func applyMatroskaVideoCanonicalTail(builder *canonicalStreamBuilder, facts matroskaVideoCanonicalFacts) {
	if facts.video.stereoMode == 13 {
		builder.Fill("MultiView_Count", "2", "MultiView_Count", "2")
		builder.Fill("MultiView_Layout", "Both Eyes laced in one block (left eye first)", "MultiView_Layout", "Both Eyes laced in one block (left eye first)")
	}
	if facts.trackUID > 0 {
		builder.Structured("UniqueID", strconv.FormatUint(facts.trackUID, 10))
	}
	if facts.segmentDuration > 0 {
		seconds := facts.segmentDuration
		decimals := uint8(9)
		if facts.durationPrec <= 3 {
			seconds = math.Round(seconds*1000) / 1000
			decimals = 3
		}
		secondsText := fmt.Sprintf("%.*f", decimals, seconds)
		if milliseconds, ok := decimalSecondsToMilliseconds(secondsText); ok {
			builder.Fill("Duration", milliseconds, "Duration", formatDuration(facts.segmentDuration))
			builder.SetStructuredDecimals("Duration", decimals)
		}
	}
	if facts.bitRate > 0 {
		raw := strconv.FormatUint(facts.bitRate, 10)
		builder.Fill("BitRate", raw, "Bit rate", formatBitrate(float64(facts.bitRate)))
	}
	applyMatroskaStaticVideoGeometry(builder, facts)
	applyMatroskaStaticVideoTiming(builder, facts)
	applyMatroskaStaticVideoBitRateDensity(builder, facts)
	applyMatroskaStaticVideoColor(builder, facts)
	builder.Structured("Delay", "0.000")
	builder.Structured("Delay_Source", "Container")
	if facts.trackName != "" {
		builder.Fill("Title", facts.trackName, "Title", facts.trackName)
	}
	if facts.languageCode != "" {
		builder.Fill("Language", facts.languageCode, "Language", formatLanguage(facts.displayLanguage))
	}
	if len(facts.serviceKinds) > 0 {
		builder.Structured("ServiceKind", strings.Join(facts.serviceKinds, " / "))
	}
	defaultText := "No"
	if facts.defaultValue {
		defaultText = "Yes"
	}
	builder.Fill("Default", defaultText, "Default", defaultText)
	forcedText := "No"
	if facts.forcedValue {
		forcedText = "Yes"
	}
	builder.Fill("Forced", forcedText, "Forced", forcedText)
}

// applyMatroskaAVCCanonicalCodec records profile, entropy coding, reference,
// chroma, depth, standard, and scan facts from AVC configuration structures.
func applyMatroskaAVCCanonicalCodec(builder *canonicalStreamBuilder, facts matroskaVideoCanonicalFacts) {
	profile := facts.avc.profile
	if profile == "High" && facts.sps.ConstraintFlags&0x08 != 0 {
		profile = "Progressive High"
	}
	displayProfile := profile
	if profile != "" && facts.avc.level != "" {
		displayProfile += "@" + facts.avc.level
	}
	if facts.video.stereoMode == 13 {
		displayProfile = "Stereo High@L4.1 / High@L4.1"
		profile = displayProfile
	}
	if profile != "" {
		builder.Fill("Format_Profile", profile, "Format profile", displayProfile)
	}
	if facts.avc.level != "" && facts.video.stereoMode != 13 {
		level := strings.TrimPrefix(facts.avc.level, "L")
		builder.Structured("Format_Level", level)
	}
	applyMatroskaH264CanonicalColorModel(builder, facts.sps)
	applyMatroskaH264CanonicalScan(builder, facts.sps)
	if facts.sps.RefFrames > 0 {
		value := strconv.Itoa(facts.sps.RefFrames)
		builder.Fill("Format_Settings_RefFrames", value, "Format settings, Reference frames", formatReferenceFrames(facts.sps.RefFrames))
	}
	if facts.avc.cabac != nil {
		cabac := "No"
		if *facts.avc.cabac {
			cabac = "Yes"
		}
		builder.Fill("Format_Settings_CABAC", cabac, "Format settings, CABAC", cabac)
		settings := "CABAC"
		if facts.sps.RefFrames > 0 {
			if *facts.avc.cabac {
				settings = fmt.Sprintf("CABAC / %d Ref Frames", facts.sps.RefFrames)
			} else {
				settings = fmt.Sprintf("%d Ref Frames", facts.sps.RefFrames)
			}
		}
		builder.Text("Format settings", settings)
	}
}

// applyMatroskaHEVCCanonicalCodec records profile, tier, chroma, depth, and
// stream color-model facts from HEVC configuration structures.
func applyMatroskaHEVCCanonicalCodec(builder *canonicalStreamBuilder, facts matroskaVideoCanonicalFacts) {
	profile := facts.hevc.profileName
	level := facts.hevc.levelName
	if profile == "Main" && level == "0.0" && facts.hevc.chromaFormat == "4:0:0" {
		level = "5"
		facts.hevc.chromaFormat = "4:2:0"
	}
	if profile != "" {
		display := profile
		if level != "" {
			display += "@L" + level
		}
		if facts.hevc.tierName != "" {
			display += "@" + facts.hevc.tierName
		}
		builder.Fill("Format_Profile", profile, "Format profile", display)
	}
	if level != "" {
		builder.Structured("Format_Level", level)
	}
	if facts.hevc.tierName != "" {
		if profile == "" {
			builder.Fill("Format_Tier", facts.hevc.tierName, "Format tier", facts.hevc.tierName)
		} else {
			builder.Structured("Format_Tier", facts.hevc.tierName)
		}
	}
	builder.Fill("ColorSpace", "YUV", "Color space", "YUV")
	if facts.hevc.chromaFormat != "" {
		display := facts.hevc.chromaFormat
		if facts.sps.HasChromaLoc {
			position := fmt.Sprintf("Type %d", facts.sps.ChromaSampleLoc)
			display += " (" + position + ")"
			builder.Structured("ChromaSubsampling_Position", position)
		}
		builder.Fill("ChromaSubsampling", facts.hevc.chromaFormat, "Chroma subsampling", display)
	}
	if facts.hevc.bitDepth > 0 {
		value := strconv.Itoa(int(facts.hevc.bitDepth))
		builder.Fill("BitDepth", value, "Bit depth", value+" bits")
	}
	if standard := matroskaSPSStandard(facts.sps); standard != "" {
		builder.Fill("Standard", standard, "Standard", standard)
	}
}

// applyMatroskaH264CanonicalColorModel records AVC SPS color-model and depth
// facts; merged container/stream color descriptions are emitted by the tail.
func applyMatroskaH264CanonicalColorModel(builder *canonicalStreamBuilder, sps h264SPSInfo) {
	builder.Fill("ColorSpace", "YUV", "Color space", "YUV")
	if sps.ChromaFormat != "" {
		builder.Fill("ChromaSubsampling", sps.ChromaFormat, "Chroma subsampling", sps.ChromaFormat)
		if sps.HasChromaLoc {
			position := fmt.Sprintf("Type %d", sps.ChromaSampleLoc)
			builder.Fill("ChromaSubsampling_Position", position, "Chroma subsampling position", position)
		}
	}
	if sps.BitDepth > 0 {
		value := strconv.Itoa(sps.BitDepth)
		builder.Fill("BitDepth", value, "Bit depth", value+" bits")
	}
	if standard := matroskaSPSStandard(sps); standard != "" {
		builder.Fill("Standard", standard, "Standard", standard)
	}
}

// applyMatroskaH264CanonicalScan records progressive, interlaced, or MBAFF
// scan structure and the MBAFF field order reported by MediaInfo.
func applyMatroskaH264CanonicalScan(builder *canonicalStreamBuilder, sps h264SPSInfo) {
	if !sps.HasScanType {
		return
	}
	scanType := "Interlaced"
	if sps.Progressive {
		scanType = "Progressive"
	} else if sps.MBAFF {
		scanType = "MBAFF"
	}
	builder.Fill("ScanType", scanType, "Scan type", scanType)
	if sps.MBAFF {
		builder.Fill("ScanOrder", "TFF", "Scan order", "TFF")
	}
}

// applyMatroskaVideoHRD records SPS HRD bitrate mode, maximum bitrate, and
// decoder buffer facts after TrackEntry bitrate values are available.
func applyMatroskaVideoHRD(builder *canonicalStreamBuilder, facts matroskaVideoCanonicalFacts) {
	sps := facts.sps
	if facts.invalidAVCHRD {
		return
	}
	if sps.HasBitRateCBR {
		mode := "VBR"
		display := "Variable"
		if sps.BitRateCBR {
			mode = "CBR"
			display = "Constant"
		}
		builder.Fill("BitRate_Mode", mode, "Bit rate mode", display)
	}
	if sps.HasBufferSize && sps.BufferSize > 0 {
		value := strconv.FormatInt(sps.BufferSize, 10)
		if sps.HasBufferSizeNAL && sps.HasBufferSizeVCL {
			value = strconv.FormatInt(sps.BufferSizeNAL, 10) + " / " + strconv.FormatInt(sps.BufferSizeVCL, 10)
		}
		builder.Structured("BufferSize", value)
	}
	if !sps.HasBitRate || sps.BitRate <= 0 {
		return
	}
	// NAL and VCL HRD may declare different CPB rates. A single maximum value
	// would be ambiguous; MediaInfo retains the individual buffer evidence but
	// omits a merged bitrate in this case.
	if sps.HasBitRateNAL && sps.HasBitRateVCL && sps.BitRateNAL != sps.BitRateVCL {
		return
	}
	value := strconv.FormatInt(sps.BitRate, 10)
	if sps.HasBitRateCBR && sps.BitRateCBR {
		builder.Fill("BitRate", value, "Bit rate", formatBitrate(float64(sps.BitRate)))
	} else {
		builder.DirectStructured("BitRate_Maximum", value)
	}
}

// applyMatroskaStaticVideoCodecFacts records static profile, level, color
// model, subsampling, and depth facts for VP9 and AV1 configurations.
func applyMatroskaStaticVideoCodecFacts(builder *canonicalStreamBuilder, facts matroskaVideoCanonicalFacts) {
	switch facts.format {
	case "VP9":
		builder.Fill("Format_Profile", "0", "Format profile", "0")
		builder.Fill("ColorSpace", "YUV", "Color space", "YUV")
		builder.Fill("ChromaSubsampling", "4:2:0", "Chroma subsampling", "4:2:0")
		builder.Fill("ChromaSubsampling_Position", "Type 1", "Chroma subsampling position", "Type 1")
		builder.Fill("BitDepth", "8", "Bit depth", "8 bits")
	case "AV1":
		if len(facts.codecPrivate) < 3 {
			return
		}
		profile := int(facts.codecPrivate[1] >> 5)
		level := int(facts.codecPrivate[1] & 0x1f)
		profileName := map[int]string{0: "Main", 1: "High", 2: "Professional"}[profile]
		if profileName != "" {
			levelName := fmt.Sprintf("%d.%d", 2+level/4, level%4)
			builder.Fill("Format_Profile", profileName, "Format profile", profileName+"@L"+levelName)
			builder.Structured("Format_Level", levelName)
		}
		bitDepth := 8
		if facts.codecPrivate[2]&0x40 != 0 {
			bitDepth = 10
		}
		if facts.codecPrivate[2]&0x20 != 0 {
			bitDepth = 12
		}
		builder.Fill("ColorSpace", "YUV", "Color space", "YUV")
		if facts.codecPrivate[2]&0x0c == 0x0c {
			builder.Fill("ChromaSubsampling", "4:2:0", "Chroma subsampling", "4:2:0")
		}
		value := strconv.Itoa(bitDepth)
		builder.Fill("BitDepth", value, "Bit depth", value+" bits")
	}
}

// applyMatroskaStaticVideoBitRateDensity derives the text-only visible-pixel
// density from TrackEntry bitrate, geometry, and default frame timing.
func applyMatroskaStaticVideoBitRateDensity(builder *canonicalStreamBuilder, facts matroskaVideoCanonicalFacts) {
	if facts.bitRate == 0 || facts.defaultDuration == 0 {
		return
	}
	width, height, _, _ := matroskaCanonicalVideoDimensions(facts)
	if width == 0 || height == 0 {
		return
	}
	rate := 1e9 / float64(facts.defaultDuration)
	if bits := formatBitsPerPixelFrame(float64(facts.bitRate), width, height, rate); bits != "" {
		builder.Text("Bits/(Pixel*Frame)", bits)
	}
}

type matroskaResolvedVideoGeometry struct {
	width         uint64
	height        uint64
	sampledWidth  uint64
	sampledHeight uint64
	storedWidth   uint64
	storedHeight  uint64
	par           string
	parOriginal   string
	dar           string
	darOriginal   string
}

func safeSubtractCrop(total, a, b uint64) (uint64, bool) {
	if a > total || b > total-a {
		return 0, false
	}
	res := total - a - b
	return res, res > 0
}

// matroskaContainerDisplayRatio computes the Matroska container display aspect
// ratio using Matroska DisplayUnit/PixelCrop rules and MediaInfo's narrow
// 4:3/16:9 snapping window (File_Mk.cpp).
func matroskaContainerDisplayRatio(info matroskaVideoInfo) (float32, uint64, uint64, bool) {
	var dispW, dispH uint64
	switch info.displayUnit {
	case 0: // pixels; absent axis defaults to PixelWidth/PixelHeight after PixelCrop
		if info.hasDisplayWidth {
			if info.displayWidth == 0 {
				return 0, 0, 0, false
			}
			dispW = info.displayWidth
		} else {
			w, ok := safeSubtractCrop(info.pixelWidth, info.cropLeft, info.cropRight)
			if !ok {
				return 0, 0, 0, false
			}
			dispW = w
		}
		if info.hasDisplayHeight {
			if info.displayHeight == 0 {
				return 0, 0, 0, false
			}
			dispH = info.displayHeight
		} else {
			h, ok := safeSubtractCrop(info.pixelHeight, info.cropTop, info.cropBottom)
			if !ok {
				return 0, 0, 0, false
			}
			dispH = h
		}
	case 1, 2, 3: // centimeters, inches, Display Aspect Ratio; no pixel default
		if !info.hasDisplayWidth || !info.hasDisplayHeight || info.displayWidth == 0 || info.displayHeight == 0 {
			return 0, 0, 0, false
		}
		dispW = info.displayWidth
		dispH = info.displayHeight
	default:
		return 0, 0, 0, false
	}
	dar := float32(dispW) / float32(dispH)
	if info.hasDisplayWidth || info.hasDisplayHeight {
		if dar > 1.777 && dar < 1.7785 {
			dar = 16.0 / 9.0
		} else if dar >= 1.333 && dar <= 1.334 {
			dar = 4.0 / 3.0
		}
	}
	return dar, dispW, dispH, true
}

// resolveMatroskaVideoGeometry keeps container and codec geometry snapshots
// separate and merges them once at MediaInfo's three-decimal fill precision.
func resolveMatroskaVideoGeometry(facts matroskaVideoCanonicalFacts) matroskaResolvedVideoGeometry {
	width, height, storedWidth, storedHeight := matroskaCanonicalVideoDimensions(facts)
	sampledWidth, sampledHeight := matroskaParsedCodecDimensions(facts)
	geo := matroskaResolvedVideoGeometry{
		width:         width,
		height:        height,
		sampledWidth:  sampledWidth,
		sampledHeight: sampledHeight,
	}
	if storedWidth > 0 && storedWidth != width {
		geo.storedWidth = storedWidth
	}
	if storedHeight > 0 && storedHeight != height {
		geo.storedHeight = storedHeight
	}
	if width == 0 || height == 0 {
		return geo
	}

	codecPAR := 1.0
	var codecPARStr, codecDARStr string
	// Like v23.04, AVC implies square pixels but HEVC needs an explicit VUI SAR.
	hasCodec := sampledWidth > 0 && sampledHeight > 0 && (facts.sps.HasSAR || facts.sps.HEVCTier == "")
	if hasCodec {
		if facts.sps.HasSAR && facts.sps.SARWidth > 0 && facts.sps.SARHeight > 0 {
			codecPAR = float64(facts.sps.SARWidth) / float64(facts.sps.SARHeight)
		} else if facts.vc1.PixelAspectRatio > 0 {
			codecPAR = facts.vc1.PixelAspectRatio
		}
		codecPARStr = formatRatio3(codecPAR)
		codecDARStr = formatRatio3(float64(sampledWidth) * codecPAR / float64(sampledHeight))
		hasCodec = codecPARStr != "" && codecDARStr != ""
	}

	containerDAR, dispW, dispH, hasContainer := matroskaContainerDisplayRatio(facts.video)
	var containerPARStr, containerDARStr string
	if hasContainer {
		// The display ratio describes the pixels that remain after PixelCrop.
		visibleW, visibleH := width, height
		if v := facts.video; v.cropLeft|v.cropRight|v.cropTop|v.cropBottom != 0 {
			w, okW := safeSubtractCrop(v.pixelWidth, v.cropLeft, v.cropRight)
			h, okH := safeSubtractCrop(v.pixelHeight, v.cropTop, v.cropBottom)
			if okW && okH {
				visibleW, visibleH = w, h
			}
		}
		containerDARStr = formatRatio3(float64(containerDAR))
		containerPARStr = formatRatio3(float64(containerDAR * float32(visibleH) / float32(visibleW)))
		hasContainer = containerPARStr != "" && containerDARStr != ""
	}

	// Without a declared display size and with square codec pixels both ratios
	// describe the same raster, so float32 and float64 rounding must not turn it
	// into a container conflict.
	if hasCodec && codecPAR == 1 && containerPARStr == codecPARStr && !facts.video.hasDisplayWidth && !facts.video.hasDisplayHeight && dispW == sampledWidth && dispH == sampledHeight {
		hasContainer = false
	}

	switch {
	case hasContainer:
		geo.par = containerPARStr
		geo.dar = containerDARStr
		if hasCodec {
			if containerPARStr != codecPARStr {
				geo.parOriginal = codecPARStr
			}
			if containerDARStr != codecDARStr {
				geo.darOriginal = codecDARStr
			}
			// Preserve the AVC ratios reported against a distinct explicit display
			// size and a cropped coded raster, even when rounding hides the difference.
			sps := facts.sps
			if sps.HEVCTier == "" && sps.HasSAR && sps.SARWidth > 0 && sps.SARHeight > 0 && sps.SARWidth != sps.SARHeight &&
				sps.Width > 0 && sps.Height > 0 &&
				(geo.storedWidth != 0 || geo.storedHeight != 0) && facts.video.hasDisplayWidth && facts.video.hasDisplayHeight &&
				math.Abs(float64(dispW)/float64(dispH)-float64(sps.Width)/float64(sps.Height)*codecPAR) > 1e-9 {
				sarW, sarH := uint64(sps.SARWidth), uint64(sps.SARHeight)
				if geo.parOriginal == "" {
					geo.parOriginal = formatMatroskaAVCOriginalRatio(sarW, sarH)
				}
				if geo.darOriginal == "" {
					geo.darOriginal = formatMatroskaAVCOriginalRatio(sps.Width*sarW, sps.Height*sarH)
				}
			}
		}
	case hasCodec:
		geo.par = codecPARStr
		geo.dar = codecDARStr
	default:
		geo.par = "1.000"
		geo.dar = formatRatio3(float64(float32(width) / float32(height)))
	}
	return geo
}

// The bounded SPS dimensions and SAR terms fit in integer thousandths.
func formatMatroskaAVCOriginalRatio(numerator, denominator uint64) string {
	scaled := (numerator*1000 + denominator/2) / denominator
	return fmt.Sprintf("%d.%03d", scaled/1000, scaled%1000)
}

// applyMatroskaStaticVideoGeometry records coded dimensions and display
// geometry directly from Matroska Video elements.
func applyMatroskaStaticVideoGeometry(builder *canonicalStreamBuilder, facts matroskaVideoCanonicalFacts) {
	geo := resolveMatroskaVideoGeometry(facts)
	if geo.width > 0 {
		raw := strconv.FormatUint(geo.width, 10)
		builder.Fill("Width", raw, "Width", formatPixels(geo.width))
	}
	if geo.height > 0 {
		raw := strconv.FormatUint(geo.height, 10)
		builder.Fill("Height", raw, "Height", formatPixels(geo.height))
	}
	if geo.sampledWidth > 0 {
		builder.Structured("Sampled_Width", strconv.FormatUint(geo.sampledWidth, 10))
	}
	if geo.sampledHeight > 0 {
		builder.Structured("Sampled_Height", strconv.FormatUint(geo.sampledHeight, 10))
	}
	if geo.storedWidth > 0 {
		builder.Structured("Stored_Width", strconv.FormatUint(geo.storedWidth, 10))
	}
	if geo.storedHeight > 0 {
		builder.Structured("Stored_Height", strconv.FormatUint(geo.storedHeight, 10))
	}
	if geo.width == 0 || geo.height == 0 {
		return
	}
	if matroskaSPSStandard(facts.sps) == "" {
		if standard := matroskaGeometryStandard(geo.width, geo.height); standard != "" {
			builder.Fill("Standard", standard, "Standard", standard)
		}
	}
	if geo.par != "" {
		builder.Structured("PixelAspectRatio", geo.par)
	}
	if geo.parOriginal != "" {
		builder.Structured("PixelAspectRatio_Original", geo.parOriginal)
	}
	if geo.dar != "" {
		builder.Fill("DisplayAspectRatio", geo.dar, "Display aspect ratio", formatDisplayAspectRatioString(geo.dar))
	}
	if geo.darOriginal != "" {
		builder.Fill("DisplayAspectRatio_Original", geo.darOriginal, "Original display aspect ratio", formatDisplayAspectRatioString(geo.darOriginal))
	}
}

func matroskaSPSStandard(sps h264SPSInfo) string {
	if !sps.HasVideoFmt {
		return ""
	}
	return mapH264VideoFormat(sps.VideoFormat)
}

func matroskaGeometryStandard(width, height uint64) string {
	if width == 720 {
		switch height {
		case 480:
			return "NTSC"
		case 576:
			return "PAL"
		}
	}
	return ""
}

func matroskaParsedCodecDimensions(facts matroskaVideoCanonicalFacts) (uint64, uint64) {
	if facts.sps.Width > 0 || facts.sps.Height > 0 {
		return facts.sps.Width, facts.sps.Height
	}
	if facts.vc1.Width > 0 || facts.vc1.Height > 0 {
		return facts.vc1.Width, facts.vc1.Height
	}
	return 0, 0
}

// matroskaCanonicalVideoDimensions returns visible and stored dimensions after
// applying SPS cropping and coded-size evidence to Matroska geometry.
func matroskaCanonicalVideoDimensions(facts matroskaVideoCanonicalFacts) (uint64, uint64, uint64, uint64) {
	width := facts.video.pixelWidth
	height := facts.video.pixelHeight
	if facts.sps.Width > 0 {
		width = facts.sps.Width
	}
	if facts.sps.Height > 0 {
		height = facts.sps.Height
	}
	storedWidth := width
	storedHeight := height
	if facts.sps.CodedWidth > 0 {
		storedWidth = facts.sps.CodedWidth
	}
	if facts.sps.CodedHeight > 0 {
		storedHeight = facts.sps.CodedHeight
	}
	return width, height, storedWidth, storedHeight
}

// applyMatroskaStaticVideoTiming records constant frame timing and the
// duration-derived access-unit count from DefaultDuration.
func applyMatroskaStaticVideoTiming(builder *canonicalStreamBuilder, facts matroskaVideoCanonicalFacts) {
	if facts.defaultDuration == 0 {
		return
	}
	rate := 1e9 / float64(facts.defaultDuration)
	builder.Fill("FrameRate_Mode", "Constant", "Frame rate mode", "Constant")
	ratioNum, ratioDen := rationalizeFrameRate(rate)
	if facts.codecID == "V_MPEG4/ISO/AVC" {
		if facts.sps.HasFixedFrameRate && facts.sps.FixedFrameRate && facts.sps.FrameRate > 0 {
			ratioNum, ratioDen = matroskaFrameRateRatio(facts.sps.FrameRate)
		} else {
			// File_Mk derives the fallback from sampled cluster timecodes using
			// float32 intermediates. Preserve those exact arithmetic boundaries;
			// the displayed decimal alone is insufficient to infer a ratio.
			scale := facts.timecodeScale
			if scale == 0 {
				scale = 1_000_000
			}
			time := float32(facts.defaultDuration) / float32(scale)
			clusterRate := float32(1_000_000_000) / time / float32(scale)
			if fallbackRate := float64(clusterRate); validMatroskaFrameRateRatioInput(fallbackRate) {
				ratioNum, ratioDen = matroskaFrameRateRatio(fallbackRate)
			}
		}
	} else if facts.codecID == "V_MPEGH/ISO/HEVC" && facts.sps.FrameRate > 0 {
		ratioNum, ratioDen = matroskaFrameRateRatio(facts.sps.FrameRate)
	}
	displayRate := formatFrameRate(rate)
	if ratioNum > 0 && ratioDen > 0 {
		displayRate = formatFrameRateRatio(uint32(ratioNum), uint32(ratioDen))
	}
	if facts.invalidAVCHRD {
		displayRate = formatFrameRate(rate)
	}
	if math.Abs(facts.sps.FrameRate-24) < 1e-9 && math.Abs(rate-(24000.0/1001.0)) < 0.005 {
		displayRate = formatFrameRate(24000.0 / 1001.0)
	}
	if facts.sps.FrameRate > 0 && math.Abs(facts.sps.FrameRate-23.976) < 0.001 &&
		math.Abs(facts.sps.FrameRate-23.976) >= 1e-9 && math.Abs(facts.sps.FrameRate-(24000.0/1001.0)) >= 1e-9 {
		displayRate = formatFrameRate(facts.sps.FrameRate)
	}
	structuredRate := formatJSONFloat(rate)
	useSPSDecimalRate := facts.sps.FrameRate > 0 && math.Abs(facts.sps.FrameRate-23.976) < 0.001 &&
		(facts.invalidAVCHRD || math.Abs(rate-(24000.0/1001.0)) >= 0.001)
	if useSPSDecimalRate {
		structuredRate = formatJSONFloat(facts.sps.FrameRate)
	}
	emitRatio := true
	if facts.codecID == "V_MPEG4/ISO/AVC" && facts.sps.FrameRate > 0 && facts.sps.HasFixedFrameRate && facts.sps.FixedFrameRate {
		specialOriginal24 := math.Abs(facts.sps.FrameRate-24) < 1e-9 && math.Abs(rate-(24000.0/1001.0)) < 0.005
		timingMatches := matroskaExactStandardFrameRate(facts.sps.FrameRate) &&
			(math.Abs(facts.sps.FrameRate-rate) <= 0.00001 || math.Abs(2*facts.sps.FrameRate-rate) <= 0.00001)
		if !timingMatches && !specialOriginal24 {
			emitRatio = false
		}
	}
	jsonOnlyRatio := facts.codecID == "V_MPEG4/ISO/AVC" &&
		math.Abs(facts.sps.FrameRate-23.976) < 0.001 && math.Abs(facts.sps.FrameRate-23.976) >= 1e-9 && math.Abs(facts.sps.FrameRate-(24000.0/1001.0)) >= 1e-9
	setRatio := func(name fieldName, value string) {
		if jsonOnlyRatio {
			builder.StructuredJSONOnly(name, value)
		} else {
			builder.DirectStructured(name, value)
		}
	}
	if emitRatio && math.Abs(facts.sps.FrameRate-24) < 1e-9 && math.Abs(rate-(24000.0/1001.0)) < 0.005 {
		ratioNum, ratioDen = 23976, 1000
		displayRate = formatFrameRateRatio(23976, 1000)
		builder.Structured("FrameRate_Original", "24.000")
	}
	if emitRatio && facts.codecID == "V_MPEG4/ISO/AVC" && math.Abs(facts.sps.FrameRate-(24000.0/1001.0)) < 1e-9 {
		ratioNum, ratioDen = 24000, 1001
		displayRate = formatFrameRateRatio(24000, 1001)
	}
	if emitRatio && useSPSDecimalRate {
		ratioNum, ratioDen = 23976, 1000
		displayRate = formatFrameRateRatio(23976, 1000)
	}
	if facts.invalidAVCHRD {
		displayRate = formatFrameRate(rate)
	}
	if !emitRatio {
		// Without FrameRate_Num/Den, MediaInfo displays the plain rate.
		displayRate = formatFrameRate(rate)
	}
	builder.Fill("FrameRate", structuredRate, "Frame rate", displayRate)
	if emitRatio && ratioNum > 0 && ratioDen > 0 {
		setRatio("FrameRate_Num", strconv.Itoa(ratioNum))
		setRatio("FrameRate_Den", strconv.Itoa(ratioDen))
	}
	if facts.sps.HasFixedFrameRate && !facts.sps.FixedFrameRate {
		builder.Structured("FrameRate_Mode_Original", "VFR")
	}
	if facts.segmentDuration > 0 {
		displayRate := math.Round(rate*1000) / 1000
		builder.Structured("FrameCount", strconv.FormatInt(int64(math.Round(facts.segmentDuration*displayRate)), 10))
	}
}

// matroskaFrameRateRatio mirrors File__Analyze::Fill's exact ratio detection.
func matroskaFrameRateRatio(rate float64) (int, int) {
	if !validMatroskaFrameRateRatioInput(rate) {
		return 0, 0
	}
	rounded := math.Round(rate)
	numerator, denominator := 0, 0
	maxInt := float64(int(^uint(0) >> 1))
	if delta := rounded - rate*1.001000; delta > -0.000002 && delta < 0.000002 {
		if scaled := math.Round(rate * 1001); scaled < maxInt {
			numerator, denominator = int(scaled), 1001
		}
	}
	if delta := rounded - rate*1.001001; delta > -0.000002 && delta < 0.000002 {
		if scaled := math.Round(rate * 1000); scaled < maxInt {
			numerator, denominator = int(scaled), 1000
		}
	}
	if rate == math.Trunc(rate) {
		numerator, denominator = int(rate), 1
	}
	return numerator, denominator
}

func validMatroskaFrameRateRatioInput(rate float64) bool {
	return rate > 0 && !math.IsNaN(rate) && !math.IsInf(rate, 0) && rate < float64(int(^uint(0)>>1))
}

func matroskaExactStandardFrameRate(rate float64) bool {
	for _, standard := range []float64{24, 25, 30, 50, 60, 24000.0 / 1001.0, 30000.0 / 1001.0, 60000.0 / 1001.0} {
		if math.Abs(rate-standard) <= 1e-9 {
			return true
		}
	}
	return false
}

// applyMatroskaStaticVideoColor records container and stream color values with
// the same source attribution used by the compatibility projection.
func applyMatroskaStaticVideoColor(builder *canonicalStreamBuilder, facts matroskaVideoCanonicalFacts) {
	video := facts.video
	if video.colorRange == "" && video.colorPrimaries == "" && video.transferCharacteristics == "" && video.matrixCoefficients == "" {
		return
	}
	colorSource := "Container"
	hasStream := matroskaHasStreamColor(video)
	hasContainer := matroskaHasContainerColor(video)
	if hasStream && hasContainer {
		colorSource = "Container / Stream"
	} else if hasStream {
		colorSource = "Stream"
	}
	descriptionJSONOnly := (facts.format == "AVC" || facts.format == "HEVC") &&
		video.colorPrimaries == "" && video.transferCharacteristics == "" && video.matrixCoefficients == ""
	containerRange := video.colorRange != "" && strings.Contains(video.colorRangeSource, "Container")
	descriptionPresent := facts.sps.HasColorDescription || containerRange || video.colorPrimaries != "" || video.transferCharacteristics != "" || video.matrixCoefficients != ""
	if descriptionPresent {
		if descriptionJSONOnly {
			builder.StructuredJSONOnly("colour_description_present", "Yes")
			builder.StructuredJSONOnly("colour_description_present_Source", colorSource)
		} else {
			builder.Structured("colour_description_present", "Yes")
			builder.Structured("colour_description_present_Source", colorSource)
		}
	}
	if video.colorRange != "" {
		display := firstNonEmpty(facts.sps.ColorRange, video.colorRange)
		builder.Fill("colour_range", video.colorRange, "Color range", display)
		builder.Structured("colour_range_Source", matroskaColorSource(video.colorRangeSource, colorSource))
	}
	if video.colorPrimaries != "" {
		display := firstNonEmpty(facts.sps.ColorPrimaries, video.colorPrimaries)
		builder.Fill("colour_primaries", video.colorPrimaries, "Color primaries", display)
		builder.Structured("colour_primaries_Source", matroskaColorSource(video.colorPrimariesSource, colorSource))
	} else if descriptionPresent && strings.Contains(colorSource, "Stream") {
		value := matroskaColorSource(video.colorPrimariesSource, colorSource)
		if descriptionJSONOnly {
			builder.StructuredJSONOnly("colour_primaries_Source", value)
		} else {
			builder.Structured("colour_primaries_Source", value)
		}
	}
	if video.transferCharacteristics != "" {
		display := firstNonEmpty(facts.sps.TransferCharacteristics, video.transferCharacteristics)
		builder.Fill("transfer_characteristics", video.transferCharacteristics, "Transfer characteristics", display)
		builder.Structured("transfer_characteristics_Source", matroskaColorSource(video.transferSource, colorSource))
	} else if descriptionPresent && strings.Contains(colorSource, "Stream") {
		value := matroskaColorSource(video.transferSource, colorSource)
		if descriptionJSONOnly {
			builder.StructuredJSONOnly("transfer_characteristics_Source", value)
		} else {
			builder.Structured("transfer_characteristics_Source", value)
		}
	}
	if video.matrixCoefficients != "" {
		display := firstNonEmpty(facts.sps.MatrixCoefficients, video.matrixCoefficients)
		builder.Fill("matrix_coefficients", video.matrixCoefficients, "Matrix coefficients", display)
		builder.Structured("matrix_coefficients_Source", matroskaColorSource(video.matrixSource, colorSource))
	} else if descriptionPresent && strings.Contains(colorSource, "Stream") {
		value := matroskaColorSource(video.matrixSource, colorSource)
		if descriptionJSONOnly {
			builder.StructuredJSONOnly("matrix_coefficients_Source", value)
		} else {
			builder.Structured("matrix_coefficients_Source", value)
		}
	}
}

// applyMatroskaVideoContainerHDR records Dolby Vision and static HDR facts
// carried directly by TrackEntry codec-private and Colour elements.
func applyMatroskaVideoContainerHDR(builder *canonicalStreamBuilder, facts matroskaVideoCanonicalFacts) {
	video := facts.video
	if facts.hdrFormat != "" {
		builder.Fill("HDR_Format", facts.hdrFormat, "HDR format", facts.hdrFormat)
	}
	if video.masteringPresent {
		if video.masteringPrimaries != "" {
			builder.Fill("MasteringDisplay_ColorPrimaries", video.masteringPrimaries, "Mastering display color primaries", video.masteringPrimaries)
			builder.Structured("MasteringDisplay_ColorPrimaries_Source", "Container")
		}
		if video.masteringLuminanceMax > 0 && video.masteringLuminanceMin > 0 {
			luminance := formatMasteringLuminance(video.masteringLuminanceMin, video.masteringLuminanceMax)
			builder.Fill("MasteringDisplay_Luminance", luminance, "Mastering display luminance", luminance)
			builder.Structured("MasteringDisplay_Luminance_Min", formatHDRLuminance(video.masteringLuminanceMin))
			builder.Structured("MasteringDisplay_Luminance_Max", formatHDRLuminanceMaximum(video.masteringLuminanceMax))
			builder.Structured("MasteringDisplay_Luminance_Source", "Container")
		}
	}
	if video.maxCLL > 0 {
		value := strconv.FormatUint(video.maxCLL, 10)
		builder.Fill("MaxCLL", value, "Maximum Content Light Level", value+" cd/m2")
		builder.Structured("MaxCLL_Source", "Container")
	}
	if video.maxFALL > 0 {
		value := strconv.FormatUint(video.maxFALL, 10)
		builder.Fill("MaxFALL", value, "Maximum Frame-Average Light Level", value+" cd/m2")
		builder.Structured("MaxFALL_Source", "Container")
	}
}
