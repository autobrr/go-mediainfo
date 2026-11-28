package mediainfo

import (
	"bytes"
	"strconv"
	"strings"
)

var (
	x264SEIUUIDHigh = [8]byte{0xDC, 0x45, 0xE9, 0xBD, 0xE6, 0xD9, 0x48, 0xB7}
	eavcSEIUUIDHigh = [8]byte{0xFB, 0x57, 0x4A, 0x60, 0xAC, 0x92, 0x4E, 0x68}
)

func findX264Info(data []byte) (string, string) {
	idx := strings.Index(string(data), "x264 - core")
	if idx == -1 {
		return "", ""
	}
	s := string(data[idx:])
	end := strings.IndexByte(s, 0)
	if end != -1 {
		s = s[:end]
	}

	writingLib := ""
	if after, ok := strings.CutPrefix(s, "x264 - "); ok {
		rest := after
		parts := strings.SplitN(rest, " - ", 2)
		if len(parts) > 0 {
			version := strings.TrimLeft(parts[0], " \t\r\n")
			writingLib = "x264 " + version
		}
	}

	encoding := ""
	if _, after, ok := strings.Cut(s, "options:"); ok {
		opts := strings.TrimSpace(after)
		if opts != "" {
			tokens := strings.Fields(opts)
			encoding = strings.Join(tokens, " / ")
		}
	}

	return writingLib, encoding
}

// findX264InfoSEIPayload validates the unregistered-SEI UUID and text payload
// exactly as File_Avc does before exposing x264/eavc encoder metadata.
func findX264InfoSEIPayload(payload []byte) (string, string) {
	if len(payload) <= 16 {
		return "", ""
	}
	var uuidHigh [8]byte
	copy(uuidHigh[:], payload[:8])
	if uuidHigh != x264SEIUUIDHigh && uuidHigh != eavcSEIUUIDHigh {
		return "", ""
	}
	text := payload[16:]
	if null := bytes.IndexByte(text, 0); null >= 0 {
		if null != len(text)-1 {
			return "", ""
		}
		text = text[:null]
	}
	if int64(len(text)) > embeddedAssetMaxStringBytes {
		return "", ""
	}
	library, settings := findAVCEncoderInfo(text)
	return sanitizeMatroskaTagValue(library), sanitizeMatroskaTagValue(settings)
}

// findAVCEncoderInfo mirrors File_Avc's handling of recognized x264/eavc UUID
// payloads whose encoder name is not itself x264 (for example a transcoding
// service name). The UUID and complete text boundary are validated by the
// caller before this generic encoder string is accepted.
func findAVCEncoderInfo(text []byte) (string, string) {
	var library, settings string
	index := 0
	for part := range strings.SplitSeq(string(text), " - ") {
		if options, ok := strings.CutPrefix(part, "options: "); ok {
			settings = strings.Join(strings.Fields(options), " / ")
			break
		}
		switch {
		case index == 0:
			library = trimBytesBelow(part, 0x30)
		case index == 1 && strings.HasPrefix(library, "x264"):
			library += " - " + part
		}
		index++
	}
	return library, settings
}

func avcEncoderLibrary(value string) encoderLibrary {
	library := encoderLibrary{raw: value, name: value}
	if version, ok := strings.CutPrefix(value, "x264 - "); ok {
		library.name, library.version = "x264", version
	} else if version, ok := strings.CutPrefix(value, "eavc "); ok {
		library.name, library.version = "eavc", version
	} else if strings.HasPrefix(value, "SUPER(C) by eRightSoft ") {
		library.name = "SUPER(C) by eRightSoft"
		if _, suffix, ok := strings.Cut(value, "2000-"); ok {
			library.date, _, _ = strings.Cut(suffix, " ")
		}
	}
	return library
}

func trimH264NALTrailingZeroes(nal []byte) []byte {
	for len(nal) > 1 && nal[len(nal)-1] == 0 {
		nal = nal[:len(nal)-1]
	}
	return nal
}

func scanSEIPayloads(rbsp []byte, visit func(payloadType int, payload []byte) bool) bool {
	for pos := 0; pos < len(rbsp); {
		payloadType := 0
		for pos < len(rbsp) && rbsp[pos] == 0xFF {
			payloadType += 255
			pos++
		}
		if pos >= len(rbsp) {
			break
		}
		payloadType += int(rbsp[pos])
		pos++

		payloadSize := 0
		for pos < len(rbsp) && rbsp[pos] == 0xFF {
			payloadSize += 255
			pos++
		}
		if pos >= len(rbsp) {
			break
		}
		payloadSize += int(rbsp[pos])
		pos++
		if payloadSize > len(rbsp)-pos {
			break
		}
		if !visit(payloadType, rbsp[pos:pos+payloadSize]) {
			return false
		}
		pos += payloadSize
	}
	return true
}

// findX264InfoAnnexB extracts x264's unregistered SEI payload without mixing
// adjacent encoded bytes into the null-terminated options string.
func findX264InfoAnnexB(data []byte) (string, string) {
	var writingLibrary, encoding string
	scanAnnexBNALs(data, func(nal []byte) bool {
		if len(nal) == 0 || nal[0]&0x1F != 6 {
			return true
		}
		rbsp := nalToRBSP(trimH264NALTrailingZeroes(nal))
		return scanSEIPayloads(rbsp, func(payloadType int, payload []byte) bool {
			if payloadType == 5 && len(payload) > 16 {
				writingLibrary, encoding = findX264InfoSEIPayload(payload)
				if writingLibrary != "" {
					return false
				}
			}
			return true
		})
	})
	return writingLibrary, encoding
}

// findLastX264InfoLengthPrefixed validates MP4 AVC NAL framing before reading
// x264 user_data_unregistered SEI. This keeps non-SEI marker bytes inert while
// retaining the complete SEI payload rather than the abbreviated Annex-B probe.
func findLastX264InfoLengthPrefixed(data []byte, lengthSize int) (string, string) {
	if lengthSize < 1 || lengthSize > 4 {
		return "", ""
	}
	var writingLibrary, encoding string
	for pos := 0; pos+lengthSize <= len(data); {
		size := 0
		for i := range lengthSize {
			size = size<<8 | int(data[pos+i])
		}
		pos += lengthSize
		if size <= 0 || size > len(data)-pos {
			break
		}
		nal := data[pos : pos+size]
		pos += size
		if len(nal) == 0 || nal[0]&0x1F != 6 {
			continue
		}
		rbsp := nalToRBSP(trimH264NALTrailingZeroes(nal))
		scanSEIPayloads(rbsp, func(payloadType int, payload []byte) bool {
			if payloadType == 5 && len(payload) > 16 {
				if library, settings := findX264InfoSEIPayload(payload); library != "" || settings != "" {
					writingLibrary, encoding = library, settings
				}
			}
			return true
		})
	}
	return writingLibrary, encoding
}

func findX264Bitrate(encoding string) (float64, bool) {
	idx := strings.Index(encoding, "bitrate=")
	if idx == -1 {
		return 0, false
	}
	start := idx + len("bitrate=")
	end := start
	for end < len(encoding) {
		ch := encoding[end]
		if (ch >= '0' && ch <= '9') || ch == '.' {
			end++
			continue
		}
		break
	}
	if end == start {
		return 0, false
	}
	value, err := strconv.ParseFloat(encoding[start:end], 64)
	if err != nil || value <= 0 {
		return 0, false
	}
	return value * 1000, true
}

func findX264ParamKbps(encoding string, key string) (float64, bool) {
	idx := strings.Index(encoding, key+"=")
	if idx == -1 {
		return 0, false
	}
	start := idx + len(key) + 1
	end := start
	for end < len(encoding) {
		ch := encoding[end]
		if (ch >= '0' && ch <= '9') || ch == '.' {
			end++
			continue
		}
		break
	}
	if end == start {
		return 0, false
	}
	value, err := strconv.ParseFloat(encoding[start:end], 64)
	if err != nil || value <= 0 {
		return 0, false
	}
	return value, true
}

func findX264VbvMaxrate(encoding string) (float64, bool) {
	return findX264ParamKbps(encoding, "vbv_maxrate")
}

func findX264VbvBufsize(encoding string) (float64, bool) {
	return findX264ParamKbps(encoding, "vbv_bufsize")
}

func findX264ParamInt(encoding string, key string) (int, bool) {
	idx := strings.Index(encoding, key+"=")
	if idx == -1 {
		return 0, false
	}
	start := idx + len(key) + 1
	end := start
	for end < len(encoding) {
		ch := encoding[end]
		if ch >= '0' && ch <= '9' {
			end++
			continue
		}
		break
	}
	if end == start {
		return 0, false
	}
	value, err := strconv.Atoi(encoding[start:end])
	if err != nil || value < 0 {
		return 0, false
	}
	return value, true
}

func findX264Keyint(encoding string) (int, bool) {
	value, ok := findX264ParamInt(encoding, "keyint")
	if !ok || value <= 0 {
		return 0, false
	}
	return value, true
}

func findX264Bframes(encoding string) (int, bool) {
	return findX264ParamInt(encoding, "bframes")
}
