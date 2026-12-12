package mediainfo

import "strings"

type mpeg4VisualInfo struct {
	Profile           string
	Width             uint64
	Height            uint64
	BVOP              *bool
	BVOPCount         int
	QPel              *bool
	GMC               string
	Matrix            string
	MatrixData        string
	BitRateNominal    int64
	BufferSize        int64
	ColorSpace        string
	ChromaSubsampling string
	BitDepth          string
	ScanType          string
	ScanOrder         string
	WritingLibrary    string
	PackedBitstream   bool
}

func parseMPEG4Visual(data []byte) mpeg4VisualInfo {
	info := mpeg4VisualInfo{}
	var volTimeRes uint64
	var volInterlaced bool
	haveVOL := false
	consecutiveBVOPs := 0
	startCodes := findMPEG4StartCodes(data)
	for i, sc := range startCodes {
		if sc.code == 0xB0 && sc.pos+4 < len(data) {
			// Prefer the first Visual Object Sequence Start profile-level indication.
			if info.Profile != "" {
				continue
			}
			if profile := mapMPEG4Profile(data[sc.pos+4]); profile != "" {
				info.Profile = profile
			}
		}
		end := len(data)
		if i+1 < len(startCodes) {
			end = startCodes[i+1].pos
		}
		if sc.code == 0xB2 {
			if sc.pos+4 < end {
				value := string(data[sc.pos+4 : end])
				value = strings.Trim(value, "\x00\r\n\t ")
				if value != "" {
					if strings.HasPrefix(value, "DivX") && strings.HasSuffix(value, "p") {
						info.PackedBitstream = true
					}
					info.WritingLibrary = value
				}
			}
		}
		if sc.code >= 0x20 && sc.code <= 0x2F {
			if !haveVOL && sc.pos+4 < end {
				vol := parseMPEG4VOL(data[sc.pos+4 : end])
				haveVOL = true
				volTimeRes = vol.TimeIncrementResolution
				volInterlaced = vol.Interlaced
				if vol.Width > 0 && vol.Height > 0 {
					info.Width = vol.Width
					info.Height = vol.Height
				}
				if vol.ChromaSubsampling != "" {
					info.ChromaSubsampling = vol.ChromaSubsampling
					info.ColorSpace = "YUV"
				}
				if vol.BitDepth != "" {
					info.BitDepth = vol.BitDepth
				}
				if vol.ScanType != "" {
					info.ScanType = vol.ScanType
				}
				if vol.Matrix != "" {
					info.Matrix = vol.Matrix
				}
				if vol.MatrixData != "" {
					info.MatrixData = vol.MatrixData
				}
				if vol.BitRateNominal > 0 && info.BitRateNominal == 0 {
					info.BitRateNominal = vol.BitRateNominal
				}
				if vol.BufferSize > 0 && info.BufferSize == 0 {
					info.BufferSize = vol.BufferSize
				}
				info.QPel = vol.QPel
				info.GMC = vol.GMC
			}
		}
		if sc.code == 0xB6 && sc.pos+4 < len(data) {
			if volInterlaced && volTimeRes > 0 && info.ScanOrder == "" {
				if top, ok := parseMPEG4VOPTopFieldFirst(data[sc.pos+4:], volTimeRes); ok {
					if top {
						info.ScanOrder = "TFF"
					} else {
						info.ScanOrder = "BFF"
					}
				}
			}
			vopType := (data[sc.pos+4] >> 6) & 0x03
			if vopType == 2 {
				consecutiveBVOPs++
				if consecutiveBVOPs > info.BVOPCount {
					info.BVOPCount = consecutiveBVOPs
				}
			} else {
				consecutiveBVOPs = 0
			}
		}
	}
	if info.BVOP == nil {
		val := info.BVOPCount > 0
		info.BVOP = &val
	}
	if info.QPel == nil {
		val := false
		info.QPel = &val
	}
	if info.GMC == "" {
		info.GMC = "No warppoints"
	}
	if info.Matrix == "" {
		info.Matrix = "Default (H.263)"
	}
	if info.ChromaSubsampling == "" {
		info.ChromaSubsampling = "4:2:0"
		info.ColorSpace = "YUV"
	}
	if info.BitDepth == "" {
		info.BitDepth = "8 bits"
	}
	if info.ScanType == "" {
		info.ScanType = "Progressive"
	}
	return info
}

func parseMPEG4VOPTopFieldFirst(data []byte, timeIncrementResolution uint64) (bool, bool) {
	// MPEG-4 Visual VOP header parsing (subset): extract top_field_first when VOL is interlaced.
	// ISO/IEC 14496-2.
	if len(data) == 0 || timeIncrementResolution == 0 {
		return false, false
	}
	br := newMPEG4BitReader(data)
	vopType := br.readBitsValue(2)
	// modulo_time_base: loop over 1 bits.
	for br.readBitsValue(1) == 1 {
	}
	_ = br.readBitsValue(1) // marker
	bits := bitLength(timeIncrementResolution - 1)
	if bits > 0 {
		_ = br.readBitsValue(uint8(bits)) // vop_time_increment
	}
	_ = br.readBitsValue(1) // marker
	vopCoded := br.readBitsValue(1)
	if vopCoded == 0 {
		return false, false
	}
	// vop_rounding_type is present for P-VOP.
	if vopType == 1 {
		_ = br.readBitsValue(1)
	}
	_ = br.readBitsValue(3) // intra_dc_vlc_thr
	top := br.readBitsValue(1) == 1
	_ = br.readBitsValue(1) // alternate_vertical_scan_flag
	return top, true
}

type mpeg4StartCode struct {
	pos  int
	code byte
}

func findMPEG4StartCodes(data []byte) []mpeg4StartCode {
	codes := []mpeg4StartCode{}
	for i := 0; i+3 < len(data); i++ {
		if data[i] == 0x00 && data[i+1] == 0x00 && data[i+2] == 0x01 {
			codes = append(codes, mpeg4StartCode{pos: i, code: data[i+3]})
		}
	}
	return codes
}

type mpeg4VOLInfo struct {
	Width                   uint64
	Height                  uint64
	ChromaSubsampling       string
	BitDepth                string
	ScanType                string
	Interlaced              bool
	TimeIncrementResolution uint64
	QPel                    *bool
	GMC                     string
	Matrix                  string
	MatrixData              string
	BitRateNominal          int64
	BufferSize              int64
}

func parseMPEG4VOL(data []byte) mpeg4VOLInfo {
	// ISO/IEC 14496-2 Visual Object Layer (VOL) parsing.
	br := newMPEG4BitReader(data)
	_ = br.readBitsValue(1)          // random_accessible_vol
	if br.readBitsValue(8) == 0x12 { // Fine Granularity Scalable uses a different VOL layout.
		return mpeg4VOLInfo{}
	}
	volVerID := uint64(1)
	if br.readBitsValue(1) == 1 { // is_object_layer_identifier
		volVerID = br.readBitsValue(4) // video_object_layer_verid
		_ = br.readBitsValue(3)        // video_object_layer_priority
	}
	aspectRatioInfo := br.readBitsValue(4)
	if aspectRatioInfo == 15 {
		_ = br.readBitsValue(8) // par_width
		_ = br.readBitsValue(8) // par_height
	}
	chromaFormat := uint64(1)
	var bitRateNominal int64
	var bufferSize int64
	if br.readBitsValue(1) == 1 { // vol_control_parameters
		chromaFormat = br.readBitsValue(2)
		_ = br.readBitsValue(1)
		if br.readBitsValue(1) == 1 {
			bitRateHigh := br.readBitsValue(15)
			_ = br.readBitsValue(1)
			bitRateLow := br.readBitsValue(15)
			_ = br.readBitsValue(1)
			bufferHigh := br.readBitsValue(15)
			_ = br.readBitsValue(1)
			bufferLow := br.readBitsValue(3)
			_ = br.readBitsValue(11)
			_ = br.readBitsValue(1)
			_ = br.readBitsValue(15)
			_ = br.readBitsValue(1)
			// MediaInfoLib combines these overlapping-width halves with addition.
			// This intentionally mirrors upstream rather than ISO/IEC 14496-2.
			bitRateNominal = int64((bitRateHigh<<3)+bitRateLow) * 400
			// MediaInfoLib combines the 15-bit first half at bit 15 and the
			// three-bit latter half at bit 0, then converts 2048-bit units.
			bufferSize = int64((bufferHigh<<15)|bufferLow) * 2048
		}
	}
	shape := br.readBitsValue(2) // video_object_layer_shape
	if shape == 3 {              // grayscale
		_ = br.readBitsValue(4)
	}
	_ = br.readBitsValue(1) // marker
	vopTimeIncrementResolution := br.readBitsValue(16)
	_ = br.readBitsValue(1) // marker
	if br.readBitsValue(1) == 1 {
		bits := bitLength(vopTimeIncrementResolution - 1)
		_ = br.readBitsValue(uint8(bits))
	}
	var volWidth, volHeight uint64
	if shape == 0 {
		m1 := br.readBitsValue(1) // marker
		w := br.readBitsValue(13)
		m2 := br.readBitsValue(1) // marker
		h := br.readBitsValue(13)
		m3 := br.readBitsValue(1) // marker
		if m1 == 1 && m2 == 1 && m3 == 1 && w > 0 && h > 0 {
			volWidth = w
			volHeight = h
		}
	}
	interlaced := br.readBitsValue(1) == 1
	_ = br.readBitsValue(1) // obmc_disable
	// sprite_enable is 1-bit for verid==1, else 2-bit.
	spriteEnable := br.readBitsValue(func() uint8 {
		if volVerID == 1 {
			return 1
		}
		return 2
	}())

	// Skip a subset of sprite-related fields (we only need the GMC "warppoints" count heuristically).
	if spriteEnable != 0 {
		_ = br.readBitsValue(13) // sprite_width
		_ = br.readBitsValue(1)
		_ = br.readBitsValue(13) // sprite_height
		_ = br.readBitsValue(1)
		_ = br.readBitsValue(13) // sprite_left
		_ = br.readBitsValue(1)
		_ = br.readBitsValue(13) // sprite_top
		_ = br.readBitsValue(1)
	}

	// Skip not_8_bit and quant precision fields when present.
	not8bit := br.readBitsValue(1) == 1
	if not8bit {
		_ = br.readBitsValue(4) // quant_precision
		_ = br.readBitsValue(4) // bits_per_pixel
	}
	quantType := br.readBitsValue(1) // quant_type

	var intraMatrix string
	var interMatrix string
	loadIntra := false
	loadInter := false
	if quantType == 1 {
		loadIntra = br.readBitsValue(1) == 1
		if loadIntra {
			intraMatrix = readMPEG4QuantMatrix(br)
		}
		loadInter = br.readBitsValue(1) == 1
		if loadInter {
			interMatrix = readMPEG4QuantMatrix(br)
		}
	}
	quarterSample := uint64(0)
	if volVerID != 1 {
		quarterSample = br.readBitsValue(1)
	}

	info := mpeg4VOLInfo{}
	info.ChromaSubsampling = mapMPEG4Chroma(chromaFormat)
	info.Width = volWidth
	info.Height = volHeight
	info.BitDepth = "8 bits"
	info.Interlaced = interlaced
	info.TimeIncrementResolution = vopTimeIncrementResolution
	info.BitRateNominal = bitRateNominal
	info.BufferSize = bufferSize
	if interlaced {
		info.ScanType = "Interlaced"
	} else {
		info.ScanType = "Progressive"
	}
	if spriteEnable == 0 {
		info.GMC = "No warppoints"
	} else {
		info.GMC = "1 warppoint"
	}
	if loadIntra || loadInter {
		info.Matrix = "Custom"
		if intraMatrix != "" && interMatrix != "" {
			info.MatrixData = intraMatrix + " / " + interMatrix
		} else if intraMatrix != "" {
			info.MatrixData = intraMatrix
		}
	} else if quantType == 0 {
		info.Matrix = "Default (H.263)"
	} else {
		info.Matrix = "Default (MPEG)"
	}
	qpel := quarterSample == 1
	info.QPel = &qpel
	return info
}

type mpeg4BitReader struct {
	data []byte
	pos  int
	bit  uint8
}

func newMPEG4BitReader(data []byte) *mpeg4BitReader {
	return &mpeg4BitReader{data: data}
}

func (br *mpeg4BitReader) readBitsValue(n uint8) uint64 {
	var value uint64
	for range n {
		if br.pos >= len(br.data) {
			return 0
		}
		bit := (br.data[br.pos] >> (7 - br.bit)) & 1
		value = (value << 1) | uint64(bit)
		br.bit++
		if br.bit == 8 {
			br.bit = 0
			br.pos++
		}
	}
	return value
}

func bitLength(value uint64) int {
	bits := 0
	for value > 0 {
		bits++
		value >>= 1
	}
	if bits == 0 {
		return 1
	}
	return bits
}

func skipMPEG4QuantMatrix(br *mpeg4BitReader) bool {
	last := 8
	for range 64 {
		if last == 0 {
			return true
		}
		value := int(br.readBitsValue(8))
		last = value
	}
	return true
}

func readMPEG4QuantMatrix(br *mpeg4BitReader) string {
	// Matrices are coded in zig-zag order; values are 8-bit each with early termination:
	// when a value is 0, the remaining entries are set to the last non-zero value.
	//
	// MediaInfo exposes the coded sequence as an uppercase hex string.
	last := 8
	out := make([]byte, 0, 64*2)
	for i := 0; i < 64; i++ {
		value := int(br.readBitsValue(8))
		if value == 0 {
			value = last
			for ; i < 64; i++ {
				out = appendHexByte(out, byte(value))
			}
			return string(out)
		}
		last = value
		out = appendHexByte(out, byte(value))
	}
	return string(out)
}

func appendHexByte(dst []byte, b byte) []byte {
	const hexdigits = "0123456789ABCDEF"
	dst = append(dst, hexdigits[b>>4])
	dst = append(dst, hexdigits[b&0x0F])
	return dst
}

func mapMPEG4Chroma(value uint64) string {
	switch value {
	case 1:
		return "4:2:0"
	case 2:
		return "4:2:2"
	case 3:
		return "4:4:4"
	default:
		return ""
	}
}

func mapMPEG4Profile(value byte) string {
	switch value {
	case 0x01:
		return "Simple@L1"
	case 0x02:
		return "Simple@L2"
	case 0x03:
		return "Simple@L3"
	case 0x04:
		return "Simple@L4a"
	case 0x05:
		return "Simple@L5"
	case 0x06:
		return "Simple@L6"
	case 0x08:
		return "Simple@L0"
	case 0x09:
		return "Simple@L0b"
	case 0xF1:
		return "Advanced Simple@L0"
	case 0xF2:
		return "Advanced Simple@L1"
	case 0xF3:
		return "Advanced Simple@L2"
	case 0xF4:
		return "Advanced Simple@L3"
	case 0xF5:
		return "Advanced Simple@L5"
	case 0xF7:
		return "Advanced Simple@L3b"
	default:
		return ""
	}
}
