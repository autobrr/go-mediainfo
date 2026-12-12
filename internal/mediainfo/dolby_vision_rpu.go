package mediainfo

import "fmt"

// dolbyVisionRPUPrefix is the first payload byte of a Dolby Vision RPU NAL
// unit, after the NAL unit header.
const dolbyVisionRPUPrefix = 0x19

type dolbyVisionELType uint8

const (
	dolbyVisionELNone dolbyVisionELType = iota
	// dolbyVisionELUnknown is an enhancement layer whose NLQ method is not
	// the linear dead zone, so the MEL condition can't be checked.
	dolbyVisionELUnknown
	dolbyVisionELMinimal
	dolbyVisionELFull
)

// dolbyVisionRPU is what one Dolby Vision reference processing unit says
// about the stream.
type dolbyVisionRPU struct {
	// profile is guessed from the RPU header, 0 when the header fits none.
	profile     uint8
	blBitDepth  uint8
	elBitDepth  uint8
	vdrBitDepth uint8
	elType      dolbyVisionELType
	// hasDM is set when the RPU carries display management metadata, which
	// always has the CM v2.9 extension blocks. cmV40 adds the CM v4.0 ones.
	hasDM          bool
	cmV40          bool
	hasL254        bool
	dmVersionIndex uint8
	// hasL15 marks Dolby Vision 2: the level 15 syntax is not public, its
	// presence is the signal.
	hasL15 bool
}

// dolbyVisionRPUInfo accumulates the RPUs of one video stream.
type dolbyVisionRPUInfo struct {
	count      int
	first      dolbyVisionRPU
	countMEL   int
	countFEL   int
	countCMv29 int
	countCMv40 int
	hasL254    bool
	// dmVersionIndex is from the first level 254 block.
	dmVersionIndex uint8
	hasL15         bool
}

func (info *dolbyVisionRPUInfo) add(rpu dolbyVisionRPU) {
	if info.count == 0 {
		info.first = rpu
	}
	info.count++
	switch rpu.elType {
	case dolbyVisionELMinimal:
		info.countMEL++
	case dolbyVisionELFull:
		info.countFEL++
	}
	if rpu.hasDM {
		info.countCMv29++
	}
	if rpu.cmV40 {
		info.countCMv40++
	}
	if rpu.hasL254 && !info.hasL254 {
		info.hasL254 = true
		info.dmVersionIndex = rpu.dmVersionIndex
	}
	if rpu.hasL15 {
		info.hasL15 = true
	}
}

// enhancementLayer is "FEL" when any RPU has a full enhancement layer,
// "MEL" when all checked ones are minimal, and empty without one.
func (info *dolbyVisionRPUInfo) enhancementLayer() string {
	switch {
	case info.countFEL > 0:
		return "FEL"
	case info.countMEL > 0:
		return "MEL"
	default:
		return ""
	}
}

// cmVersion is the content mapping version of the RPUs: "2.9", "4.0", or
// "2.9 / 4.0" when only some RPUs carry the CM v4.0 blocks.
func (info *dolbyVisionRPUInfo) cmVersion() string {
	switch {
	case info.countCMv29 == 0:
		return ""
	case info.countCMv40 == 0:
		return "2.9"
	case info.countCMv40 == info.countCMv29:
		return "4.0"
	default:
		return "2.9 / 4.0"
	}
}

// extraMember is the "DolbyVision" member the RPUs add to a video stream's
// "extra" object. MediaInfoLib after v26.10 fills a "DolbyVision" group of
// fields, which its JSON and XML outputs nest under that name: JSON as an
// array with one object. This is the part of the group the RPUs are read
// for, in the order of DolbyVision_Streams_Fill. ok is false without a value.
func (info *dolbyVisionRPUInfo) extraMember() (member structuredMember, ok bool) {
	var fields []structuredMember
	add := func(key, value string) {
		if value != "" {
			fields = append(fields, structuredMember{Key: key, Value: structuredNode{Kind: structuredString, Text: value}})
		}
	}
	layer := info.enhancementLayer()
	if info.countMEL > 0 && info.countFEL > 0 {
		layer = fmt.Sprintf("MEL (%d) / FEL (%d)", info.countMEL, info.countFEL)
	}
	add("EnhancementLayer", layer)
	add("CMVersion", info.cmVersion())
	if len(fields) == 0 {
		return structuredMember{}, false
	}
	group := structuredNode{Kind: structuredObject, Object: fields}
	return structuredMember{Key: "DolbyVision", Value: structuredNode{Kind: structuredArray, Array: []structuredNode{group}}}, true
}

// parseDolbyVisionRPUNAL parses an HEVC NAL unit of type 62, header
// included. It reports false for anything but a complete RPU whose CRC
// matches.
func parseDolbyVisionRPUNAL(nal []byte) (dolbyVisionRPU, bool) {
	rbsp := nalToRBSPWithHeader(nal, 2)
	if len(rbsp) == 0 || rbsp[0] != dolbyVisionRPUPrefix {
		return dolbyVisionRPU{}, false
	}
	return parseDolbyVisionRPU(rbsp[1:])
}

// rpuBitReader reads bits MSB first. A read past the end sets failed and
// returns zero, so the parser checks once at the end of each section.
type rpuBitReader struct {
	data   []byte
	pos    int // in bits
	failed bool
}

func (r *rpuBitReader) remaining() int {
	return len(r.data)*8 - r.pos
}

func (r *rpuBitReader) bits(n int) uint64 {
	if n < 0 || n > 64 || r.failed || r.remaining() < n {
		r.failed = true
		return 0
	}
	var value uint64
	for range n {
		value = value<<1 | uint64(r.data[r.pos>>3]>>(7-uint(r.pos&7))&1)
		r.pos++
	}
	return value
}

func (r *rpuBitReader) flag() bool {
	return r.bits(1) == 1
}

func (r *rpuBitReader) skip(n int) {
	if n < 0 || r.failed || r.remaining() < n {
		r.failed = true
		return
	}
	r.pos += n
}

func (r *rpuBitReader) ue() uint32 {
	zeros := 0
	for !r.failed && r.bits(1) == 0 {
		zeros++
		if zeros > 32 {
			r.failed = true
		}
	}
	if r.failed {
		return 0
	}
	value := uint64(1)<<uint(zeros) - 1 + r.bits(zeros)
	if value > 0xFFFFFFFF {
		r.failed = true
		return 0
	}
	return uint32(value)
}

func (r *rpuBitReader) align() {
	r.skip((8 - r.pos&7) & 7)
}

// parseDolbyVisionRPU parses rpu_data(): the RBSP of the NAL unit after its
// prefix byte, up to and including the trailing bits. The syntax follows
// MediaInfoLib's Get_DolbyVision_ReferenceProcessingUnit and the
// dolby_vision crate of dovi_tool.
func parseDolbyVisionRPU(data []byte) (dolbyVisionRPU, bool) {
	r := &rpuBitReader{data: data}
	var rpu dolbyVisionRPU

	rpuType := r.bits(6)
	rpuFormat := r.bits(11)
	if r.failed || rpuType != 2 {
		return rpu, false
	}
	vdrRPUProfile := r.bits(4)
	r.skip(4) // vdr_rpu_level
	if !r.flag() {
		// without vdr_seq_info_present_flag the bit depths are unknown
		return rpu, false
	}
	r.skip(1) // chroma_resampling_explicit_filter_flag
	coefficientDataType := r.bits(2)
	coefLog2Denom := 0
	switch coefficientDataType {
	case 0:
		denom := r.ue()
		if denom > 32 {
			return rpu, false
		}
		coefLog2Denom = int(denom)
	case 1:
	default:
		return rpu, false
	}
	r.skip(2) // vdr_rpu_normalized_idc
	blFullRange := r.flag()
	if rpuFormat&0x700 != 0 {
		return rpu, false
	}
	blBitDepthMinus8 := r.ue()
	// ext_mapping_idc sits in the upper bits of EL_bit_depth_minus8
	elBitDepthMinus8 := r.ue() & 0xFF
	vdrBitDepthMinus8 := r.ue()
	if r.failed || blBitDepthMinus8 > 8 || elBitDepthMinus8 > 8 || vdrBitDepthMinus8 > 8 {
		return rpu, false
	}
	r.skip(1) // spatial_resampling_filter_flag
	dmCompression := r.bits(3)
	elSpatialResampling := r.flag()
	disableResidual := r.flag()
	hasDM := r.flag()
	usePrev := r.flag()
	if r.failed {
		return rpu, false
	}

	blBits := int(blBitDepthMinus8) + 8
	// coef skips one coefficient. Its integer part is se(v) or ue(v), which
	// have the same length.
	coef := func() {
		if coefficientDataType == 0 {
			r.ue()
			r.skip(coefLog2Denom)
			return
		}
		r.skip(32)
	}

	if usePrev {
		r.ue() // prev_vdr_rpu_id
	} else {
		r.ue() // vdr_rpu_id
		r.ue() // mapping_color_space
		r.ue() // mapping_chroma_format_idc
		var numPivotsMinus2 [3]uint32
		for cmp := range 3 {
			numPivotsMinus2[cmp] = r.ue()
			if r.failed || numPivotsMinus2[cmp] > 7 {
				return rpu, false
			}
			r.skip(blBits * int(numPivotsMinus2[cmp]+2))
		}
		useNLQ := !disableResidual
		var nlqMethod uint64
		if useNLQ {
			nlqMethod = r.bits(3)
			r.skip(blBits * 2) // nlq_pred_pivot_value
		}
		r.ue() // num_x_partitions_minus1
		r.ue() // num_y_partitions_minus1

		for cmp := range 3 {
			for pivot := uint32(0); pivot <= numPivotsMinus2[cmp]; pivot++ {
				switch r.ue() {
				case 0: // polynomial
					orderMinus1 := r.ue()
					if r.failed || orderMinus1 > 1 {
						return rpu, false
					}
					linearInterp := orderMinus1 == 0 && r.flag()
					if linearInterp {
						coef()
						if pivot == numPivotsMinus2[cmp] {
							coef()
						}
					} else {
						for range orderMinus1 + 2 {
							coef()
						}
					}
				case 1: // MMR
					orderMinus1 := r.bits(2)
					coef()
					for range (orderMinus1 + 1) * 7 {
						coef()
					}
				}
				if r.failed {
					return rpu, false
				}
			}
		}

		if useNLQ {
			minimal := true
			elBits := int(elBitDepthMinus8) + 8
			for range 3 {
				offset := r.bits(elBits)
				if coefficientDataType == 0 {
					vdrInMaxInt := r.ue()
					vdrInMax := r.bits(coefLog2Denom)
					if offset != 0 || vdrInMaxInt != 1 || vdrInMax != 0 {
						minimal = false
					}
				} else if vdrInMax := r.bits(32); offset != 0 || vdrInMax != 0x3F800000 {
					// 0x3F800000 is 1.0 in IEEE 754 single precision
					minimal = false
				}
				if nlqMethod == 0 { // linear dead zone
					for range 2 { // slope, threshold
						if coefficientDataType == 0 {
							integer := r.ue()
							fraction := r.bits(coefLog2Denom)
							if integer != 0 || fraction != 0 {
								minimal = false
							}
						} else if r.bits(32) != 0 {
							minimal = false
						}
					}
				}
			}
			switch {
			case nlqMethod != 0:
				rpu.elType = dolbyVisionELUnknown
			case minimal:
				rpu.elType = dolbyVisionELMinimal
			default:
				rpu.elType = dolbyVisionELFull
			}
		}
	}
	if r.failed {
		return rpu, false
	}

	if hasDM {
		rpu.hasDM = true
		r.ue() // affected_dm_metadata_id
		r.ue() // current_dm_metadata_id
		r.ue() // scene_refresh_flag
		if dmCompression > 1 {
			return rpu, false
		}
		if dmCompression == 0 {
			// YCCtoRGB coefficients and offsets, RGBtoLMS coefficients,
			// signal EOTF and its parameters, signal format, source PQ
			// range and diagonal
			r.skip(9*16 + 3*32 + 9*16 + 3*16 + 32 + 5 + 2 + 2 + 2 + 12 + 12 + 10)
		}
		if !parseDolbyVisionExtBlocks(r, false, &rpu) {
			return rpu, false
		}
		// 56 bits: at least a CRC and the trailing byte follow the count
		// and one block
		if r.remaining() >= 56 {
			if !parseDolbyVisionExtBlocks(r, true, &rpu) {
				return rpu, false
			}
		}
	}

	r.align()
	// some encoders add a zero byte before the CRC of an aligned payload
	if r.remaining() == 48 && !r.failed && r.data[r.pos>>3] == 0 {
		r.skip(8)
	}
	r.skip(32) // rpu_data_crc32
	if r.failed {
		return rpu, false
	}
	// the CRC of the data followed by its own CRC is zero
	if crc32MPEG2(data[:r.pos>>3]) != 0 {
		return rpu, false
	}

	switch vdrRPUProfile {
	case 0:
		if blFullRange {
			rpu.profile = 5
		}
	case 1:
		switch {
		case !elSpatialResampling || disableResidual:
			rpu.profile = 8
		case vdrBitDepthMinus8 == 4:
			rpu.profile = 7
		default:
			rpu.profile = 4
		}
	}
	rpu.blBitDepth = uint8(blBitDepthMinus8 + 8)
	rpu.elBitDepth = uint8(elBitDepthMinus8 + 8)
	rpu.vdrBitDepth = uint8(vdrBitDepthMinus8 + 8)
	return rpu, true
}

// dolbyVisionExtBlockMaxCount is far above the count of defined extension
// block levels.
const dolbyVisionExtBlockMaxCount = 16

// parseDolbyVisionExtBlocks walks one list of extension metadata blocks, the
// CM v2.9 list or the CM v4.0 list after it. Blocks are skipped by their
// length, apart from the levels the report reads.
//
// The count is followed by padding to the next byte in an empty list too, as
// dovi_tool and FFmpeg read and write it. MediaInfoLib pads only a list with
// blocks, and then takes the padding of an empty CM v2.9 list for the count
// of the CM v4.0 list.
func parseDolbyVisionExtBlocks(r *rpuBitReader, cmV40 bool, rpu *dolbyVisionRPU) bool {
	count := r.ue()
	if r.failed || count > dolbyVisionExtBlockMaxCount {
		return false
	}
	r.align()
	if count == 0 {
		return !r.failed
	}
	if cmV40 {
		rpu.cmV40 = true
	}
	for range count {
		length := r.ue()
		level := r.bits(8)
		// compared unsigned: a length above the int range of a 32-bit
		// platform would be negative as an int
		if r.failed || uint64(length) > uint64(r.remaining()/8) {
			return false
		}
		end := r.pos + int(length)*8
		if cmV40 {
			switch {
			case level == 254 && length >= 2:
				r.skip(8) // dm_mode
				index := uint8(r.bits(8))
				if !rpu.hasL254 {
					rpu.hasL254 = true
					rpu.dmVersionIndex = index
				}
			case level == 15 && length >= 11:
				rpu.hasL15 = true
			}
		}
		r.pos = end
	}
	return !r.failed
}

// crc32MPEG2 is CRC-32/MPEG-2: polynomial 0x04C11DB7, MSB first, initial
// value all ones, no final XOR.
func crc32MPEG2(data []byte) uint32 {
	crc := uint32(0xFFFFFFFF)
	for _, b := range data {
		crc ^= uint32(b) << 24
		for range 8 {
			if crc&0x80000000 != 0 {
				crc = crc<<1 ^ 0x04C11DB7
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}
