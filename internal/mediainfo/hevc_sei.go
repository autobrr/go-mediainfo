package mediainfo

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// hevcHDRInfo accumulates HDR and encoder metadata discovered in HEVC SEI
// messages during bounded sample scans.
type hevcHDRInfo struct {
	masteringPrimaries    string
	masteringLuminanceMin float64
	masteringLuminanceMax float64
	hasMastering          bool
	maxCLL                uint64
	maxFALL               uint64
	hdr10Plus             bool
	hdr10PlusVersion      int
	hdr10PlusToneMapping  bool
	// x265 writes its writing library + encoding settings into an SEI
	// user_data_unregistered message (payloadType 5); captured here.
	x265Library  string // "x265 <version>" (space form, mirrors findX264Info output)
	x265Settings string // encoding options joined with " / "
	x265Seen     bool
	// Non-x265 encoder identity, such as ATEME Titan, carried by the same SEI
	// message type.
	encoderLibrary string
	encoderName    string
	encoderVersion string
	timeCode       string
	// dolbyVisionRPU counts the Dolby Vision RPUs (NAL unit type 62) seen.
	dolbyVisionRPU dolbyVisionRPUInfo
}

func (info *hevcHDRInfo) complete() bool {
	return info.hasMastering && info.maxCLL > 0 && info.maxFALL > 0 && info.hdr10Plus
}

// scanDone reports whether required HEVC metadata has been collected. The x265
// SEI is optional and is bounded by the Matroska video probe packet cap.
func (info *hevcHDRInfo) scanDone() bool {
	return info.complete()
}

// sampleScanDone reports whether parsing the current HEVC sample can stop early:
// all required HDR metadata and the optional x265 encoder SEI were both found.
func (info *hevcHDRInfo) sampleScanDone() bool {
	return info.complete() && info.x265Seen
}

func parseHEVCSampleHDR(sample []byte, nalLengthSize int, info *hevcHDRInfo) (h264SPSInfo, bool) {
	return parseHEVCSample(sample, nalLengthSize, info, false)
}

// parseHEVCSampleDolbyVisionRPU reads only the Dolby Vision RPUs of a sample,
// for a stream whose other metadata is complete.
func parseHEVCSampleDolbyVisionRPU(sample []byte, nalLengthSize int, info *hevcHDRInfo) {
	parseHEVCSample(sample, nalLengthSize, info, true)
}

// parseHEVCSample walks the NAL units of a sample. The RPU is the last one of
// an access unit, after the slices, so when the scan has all it looks for
// before them, the walk goes on for the RPU alone.
func parseHEVCSample(sample []byte, nalLengthSize int, info *hevcHDRInfo, rpuOnly bool) (h264SPSInfo, bool) {
	if len(sample) == 0 || info == nil {
		return h264SPSInfo{}, false
	}
	if nalLengthSize > 0 && nalLengthSize <= 4 {
		return parseHEVCNALUnitsLengthPrefixed(sample, nalLengthSize, info, rpuOnly)
	}
	parseHEVCNALUnitsAnnexB(sample, info, rpuOnly)
	return h264SPSInfo{}, false
}

func parseHEVCNALUnitsLengthPrefixed(sample []byte, nalLengthSize int, info *hevcHDRInfo, rpuOnly bool) (h264SPSInfo, bool) {
	var sps h264SPSInfo
	spsFound := false
	for offset := 0; offset+nalLengthSize <= len(sample); {
		nalSize := readNALSize(sample[offset:], nalLengthSize)
		if nalSize <= 0 {
			break
		}
		offset += nalLengthSize
		if offset+nalSize > len(sample) {
			break
		}
		nal := sample[offset : offset+nalSize]
		offset += nalSize
		if rpuOnly {
			parseHEVCDolbyVisionRPU(nal, info)
			continue
		}
		if !spsFound && len(nal) >= 2 && (nal[0]>>1)&0x3F == 33 {
			parsed := parseHEVCSPS(nal)
			if parsed.Width > 0 && parsed.Height > 0 {
				sps = parsed
				spsFound = true
			}
		}
		parseHEVCNAL(nal, info)
		rpuOnly = info.sampleScanDone() && spsFound
	}
	return sps, spsFound
}

func parseHEVCNALUnitsAnnexB(sample []byte, info *hevcHDRInfo, rpuOnly bool) {
	start, startLen := findAnnexBStartCode(sample, 0)
	for start >= 0 {
		next, nextLen := findAnnexBStartCode(sample, start+startLen)
		end := len(sample)
		if next >= 0 {
			end = next
		}
		// zero bytes before a start code are padding of the byte stream
		nal := bytes.TrimRight(sample[start+startLen:end], "\x00")
		if rpuOnly {
			parseHEVCDolbyVisionRPU(nal, info)
		} else {
			parseHEVCNAL(nal, info)
			rpuOnly = info.sampleScanDone()
		}
		start, startLen = next, nextLen
	}
}

func readNALSize(sample []byte, size int) int {
	if len(sample) < size {
		return 0
	}
	switch size {
	case 1:
		return int(sample[0])
	case 2:
		return int(binary.BigEndian.Uint16(sample[:2]))
	case 3:
		return int(sample[0])<<16 | int(sample[1])<<8 | int(sample[2])
	case 4:
		return int(binary.BigEndian.Uint32(sample[:4]))
	default:
		return 0
	}
}

// hevcNALDolbyVisionRPU is the unspecified NAL unit type that Dolby Vision
// uses for its RPU.
const hevcNALDolbyVisionRPU = 62

// parseHEVCDolbyVisionRPU counts the NAL unit when it is a Dolby Vision RPU
// whose CRC matches.
func parseHEVCDolbyVisionRPU(nal []byte, info *hevcHDRInfo) {
	if len(nal) < 2 || (nal[0]>>1)&0x3F != hevcNALDolbyVisionRPU {
		return
	}
	if rpu, ok := parseDolbyVisionRPUNAL(nal); ok {
		info.dolbyVisionRPU.add(rpu)
	}
}

func parseHEVCNAL(nal []byte, info *hevcHDRInfo) {
	if len(nal) < 2 {
		return
	}
	nalType := (nal[0] >> 1) & 0x3F
	if nalType == hevcNALDolbyVisionRPU {
		parseHEVCDolbyVisionRPU(nal, info)
		return
	}
	if nalType != 39 && nalType != 40 {
		return
	}
	rbsp := nalToRBSPWithHeader(nal, 2)
	parseHEVCSEI(rbsp, info)
}

func parseHEVCSEI(rbsp []byte, info *hevcHDRInfo) {
	for i := 0; i < len(rbsp); {
		payloadType := 0
		for i < len(rbsp) && rbsp[i] == 0xFF {
			payloadType += 255
			i++
		}
		if i >= len(rbsp) {
			break
		}
		payloadType += int(rbsp[i])
		i++
		payloadSize := 0
		for i < len(rbsp) && rbsp[i] == 0xFF {
			payloadSize += 255
			i++
		}
		if i >= len(rbsp) {
			break
		}
		payloadSize += int(rbsp[i])
		i++
		if i+payloadSize > len(rbsp) {
			break
		}
		payload := rbsp[i : i+payloadSize]
		i += payloadSize
		switch payloadType {
		case 5:
			parseHEVCUserDataUnregistered(payload, info)
		case 137:
			parseMasteringDisplayColourVolume(payload, info)
		case 144:
			parseContentLightLevel(payload, info)
		case 136:
			parseHEVCTimeCode(payload, info)
		case 4:
			parseHEVCUserDataRegistered(payload, info)
		}
	}
}

// parseHEVCTimeCode records the first complete clock timestamp from an HEVC
// time_code SEI payload. Truncated payloads and partial clocks are ignored.
func parseHEVCTimeCode(payload []byte, info *hevcHDRInfo) {
	if len(payload) == 0 || info == nil || info.timeCode != "" {
		return
	}
	br := newBitReader(payload)
	clockCount := br.readBitsValue(2)
	if clockCount == ^uint64(0) || clockCount == 0 {
		return
	}
	for range clockCount {
		clockFlag := br.readBitsValue(1)
		if clockFlag == ^uint64(0) {
			return
		}
		if clockFlag == 0 {
			continue
		}
		if br.readBitsValue(1) == ^uint64(0) {
			return
		}
		countingType := br.readBitsValue(5)
		if countingType == ^uint64(0) {
			return
		}
		fullTimestamp := br.readBitsValue(1)
		if fullTimestamp == ^uint64(0) || br.readBitsValue(1) == ^uint64(0) || br.readBitsValue(1) == ^uint64(0) {
			return
		}
		frames := br.readBitsValue(9)
		if frames == ^uint64(0) {
			return
		}
		var seconds, minutes, hours uint64
		completeTimestamp := fullTimestamp == 1
		if fullTimestamp == 1 {
			seconds = br.readBitsValue(6)
			minutes = br.readBitsValue(6)
			hours = br.readBitsValue(5)
		} else {
			secondsFlag := br.readBitsValue(1)
			if secondsFlag == ^uint64(0) {
				return
			}
			if secondsFlag == 1 {
				seconds = br.readBitsValue(6)
				minutesFlag := br.readBitsValue(1)
				if minutesFlag == ^uint64(0) {
					return
				}
				if minutesFlag == 1 {
					minutes = br.readBitsValue(6)
					hoursFlag := br.readBitsValue(1)
					if hoursFlag == ^uint64(0) {
						return
					}
					if hoursFlag == 1 {
						hours = br.readBitsValue(5)
						completeTimestamp = true
					}
				}
			}
		}
		if !completeTimestamp || seconds > 59 || minutes > 59 || hours > 31 || frames > 511 {
			continue
		}
		separator := ":"
		if countingType == 4 {
			separator = ";"
		}
		info.timeCode = fmt.Sprintf("%02d:%02d:%02d%s%02d", hours, minutes, seconds, separator, frames)
		return
	}
}

func parseMasteringDisplayColourVolume(payload []byte, info *hevcHDRInfo) {
	if len(payload) < 24 {
		return
	}
	var primaries [8]uint16
	primaries[0] = binary.BigEndian.Uint16(payload[0:2])   //nolint:gosec // payload length validated
	primaries[1] = binary.BigEndian.Uint16(payload[2:4])   //nolint:gosec // payload length validated
	primaries[2] = binary.BigEndian.Uint16(payload[4:6])   //nolint:gosec // payload length validated
	primaries[3] = binary.BigEndian.Uint16(payload[6:8])   //nolint:gosec // payload length validated
	primaries[4] = binary.BigEndian.Uint16(payload[8:10])  //nolint:gosec // payload length validated
	primaries[5] = binary.BigEndian.Uint16(payload[10:12]) //nolint:gosec // payload length validated
	primaries[6] = binary.BigEndian.Uint16(payload[12:14]) //nolint:gosec // payload length validated
	primaries[7] = binary.BigEndian.Uint16(payload[14:16]) //nolint:gosec // payload length validated
	maxLum := binary.BigEndian.Uint32(payload[16:20])      //nolint:gosec // payload length validated
	minLum := binary.BigEndian.Uint32(payload[20:24])      //nolint:gosec // payload length validated
	if info.masteringPrimaries == "" {
		info.masteringPrimaries = masteringDisplayPrimariesName(primaries)
		if info.masteringPrimaries == "" {
			info.masteringPrimaries = fmt.Sprintf("R: x=%.6f y=%.6f, G: x=%.6f y=%.6f, B: x=%.6f y=%.6f, White point: x=%.6f y=%.6f",
				float64(primaries[4])/50000, float64(primaries[5])/50000,
				float64(primaries[0])/50000, float64(primaries[1])/50000,
				float64(primaries[2])/50000, float64(primaries[3])/50000,
				float64(primaries[6])/50000, float64(primaries[7])/50000)
		}
	}
	info.masteringLuminanceMin = float64(minLum) / 10000.0
	info.masteringLuminanceMax = float64(maxLum) / 10000.0
	info.hasMastering = true
}

func parseContentLightLevel(payload []byte, info *hevcHDRInfo) {
	if len(payload) < 4 {
		return
	}
	if info.maxCLL == 0 {
		info.maxCLL = uint64(binary.BigEndian.Uint16(payload[0:2]))
	}
	if info.maxFALL == 0 {
		info.maxFALL = uint64(binary.BigEndian.Uint16(payload[2:4]))
	}
}

func parseHEVCUserDataRegistered(payload []byte, info *hevcHDRInfo) {
	if len(payload) < 6 {
		return
	}
	if payload[0] != 0xB5 {
		return
	}
	provider := binary.BigEndian.Uint16(payload[1:3])
	if provider != 0x003C {
		return
	}
	oriented := binary.BigEndian.Uint16(payload[3:5])
	if oriented != 0x0001 {
		return
	}
	if payload[5] != 0x04 {
		return
	}
	parseHDR10Plus(payload[6:], info)
}

func parseHDR10Plus(payload []byte, info *hevcHDRInfo) {
	if len(payload) < 1 {
		return
	}
	info.hdr10Plus = true
	info.hdr10PlusVersion = int(payload[0])
	br := newBitReader(payload[1:])
	numWindows := int(br.readBitsValue(2))
	for w := 1; w < numWindows; w++ {
		_ = br.readBitsValue(16)
		_ = br.readBitsValue(16)
		_ = br.readBitsValue(16)
		_ = br.readBitsValue(16)
		_ = br.readBitsValue(16)
		_ = br.readBitsValue(16)
		_ = br.readBitsValue(8)
		_ = br.readBitsValue(16)
		_ = br.readBitsValue(16)
		_ = br.readBitsValue(16)
		_ = br.readBitsValue(1)
	}
	_ = br.readBitsValue(27)
	targetedActualFlag := br.readBitsValue(1) == 1
	if targetedActualFlag {
		rows := int(br.readBitsValue(5))
		cols := int(br.readBitsValue(5))
		for i := 0; i < rows*cols; i++ {
			_ = br.readBitsValue(4)
		}
	}
	for range numWindows {
		for range 3 {
			_ = br.readBitsValue(17)
		}
		_ = br.readBitsValue(17)
		numPercentiles := int(br.readBitsValue(4))
		for range numPercentiles {
			_ = br.readBitsValue(7)
			_ = br.readBitsValue(17)
		}
		_ = br.readBitsValue(10)
	}
	masteringActualFlag := br.readBitsValue(1) == 1
	if masteringActualFlag {
		rows := int(br.readBitsValue(5))
		cols := int(br.readBitsValue(5))
		for i := 0; i < rows*cols; i++ {
			_ = br.readBitsValue(4)
		}
	}
	toneMapping := false
	for range numWindows {
		if br.readBitsValue(1) == 1 {
			toneMapping = true
			_ = br.readBitsValue(12)
			_ = br.readBitsValue(12)
			anchors := int(br.readBitsValue(4))
			for range anchors {
				_ = br.readBitsValue(10)
			}
		}
	}
	info.hdr10PlusToneMapping = toneMapping
	if br.readBitsValue(1) == 1 {
		_ = br.readBitsValue(6)
	}
}

func formatHDR10Plus(info hevcHDRInfo) string {
	if info.hdr10PlusVersion == 0 {
		return "SMPTE ST 2094 App 4, Version 0"
	}
	profile := "HDR10+ Profile A"
	if info.hdr10PlusToneMapping {
		profile = "HDR10+ Profile B"
	}
	return fmt.Sprintf("SMPTE ST 2094 App 4, Version %d, %s compatible", info.hdr10PlusVersion, profile)
}

type masteringDisplayValue struct {
	code   uint8
	values [8]uint16
}

var masteringDisplayValues = []masteringDisplayValue{
	{1, [8]uint16{15000, 30000, 7500, 3000, 32000, 16500, 15635, 16450}},
	{9, [8]uint16{8500, 39850, 6550, 2300, 35400, 14600, 15635, 16450}},
	{11, [8]uint16{13250, 34500, 7500, 3000, 34000, 16000, 15700, 17550}},
	{12, [8]uint16{13250, 34500, 7500, 3000, 34000, 16000, 15635, 16450}},
}

func masteringDisplayPrimariesName(values [8]uint16) string {
	// Try all permutations of mapping the 3 primaries to (G,B,R) so we don't rely on
	// heuristics that can fail on real-world streams.
	perms := [][3]int{
		{0, 1, 2},
		{0, 2, 1},
		{1, 0, 2},
		{1, 2, 0},
		{2, 0, 1},
		{2, 1, 0},
	}
	for _, entry := range masteringDisplayValues {
		for _, perm := range perms {
			gIndex, bIndex, rIndex := perm[0], perm[1], perm[2]
			match := true
			for j := 0; j < 2; j++ {
				gVal, ok := primariesAt(values, gIndex*2+j)
				if !ok || !withinTolerance(gVal, entry.values[0*2+j], 5) {
					match = false
				}
				bVal, ok := primariesAt(values, bIndex*2+j)
				if !ok || !withinTolerance(bVal, entry.values[1*2+j], 5) {
					match = false
				}
				rVal, ok := primariesAt(values, rIndex*2+j)
				if !ok || !withinTolerance(rVal, entry.values[2*2+j], 5) {
					match = false
				}
				wVal, ok := primariesAt(values, 3*2+j)
				if !ok || !withinTolerance(wVal, entry.values[3*2+j], 5) {
					match = false
				}
			}
			if match {
				return masteringDisplayPrimariesLabel(entry.code)
			}
		}
	}
	return ""
}

func masteringDisplayPrimariesLabel(code uint8) string {
	switch code {
	case 1:
		return "BT.709"
	case 9:
		return "BT.2020"
	case 11, 12:
		// MediaInfo reports Display P3 for common HDR mastering display metadata values.
		return "Display P3"
	default:
		return ""
	}
}

func primariesAt(values [8]uint16, index int) (uint16, bool) {
	if index < 0 || index >= len(values) {
		return 0, false
	}
	return values[index], true //nolint:gosec // bounds checked above
}

func withinTolerance(value, target uint16, tolerance uint16) bool {
	if value < target {
		return target-value <= tolerance
	}
	return value-target <= tolerance
}
