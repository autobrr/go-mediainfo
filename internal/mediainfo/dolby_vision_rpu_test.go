package mediainfo

import (
	"bytes"
	"encoding/binary"
	"math/bits"
	"os"
	"path/filepath"
	"testing"
)

// readRPUFixture reads an RPU of dovi_tool's test assets: a four byte start
// code, then the NAL unit payload from its prefix byte on. It returns the NAL
// unit with its header.
func readRPUFixture(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "dolby_vision_rpu", name))
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 5 || string(data[:4]) != "\x00\x00\x00\x01" {
		t.Fatalf("%s: no start code", name)
	}
	return append([]byte{0x7C, 0x01}, data[4:]...)
}

func TestParseDolbyVisionRPU(t *testing.T) {
	tests := []struct {
		file string
		want dolbyVisionRPU
	}{
		{"fel_orig.bin", dolbyVisionRPU{profile: 7, blBitDepth: 10, elBitDepth: 10, vdrBitDepth: 12, elType: dolbyVisionELFull, hasDM: true}},
		{"mel_orig.bin", dolbyVisionRPU{profile: 7, blBitDepth: 10, elBitDepth: 10, vdrBitDepth: 12, elType: dolbyVisionELMinimal, hasDM: true}},
		{"fel_to_mel.bin", dolbyVisionRPU{profile: 7, blBitDepth: 10, elBitDepth: 10, vdrBitDepth: 12, elType: dolbyVisionELMinimal, hasDM: true}},
		{"fel_to_81.bin", dolbyVisionRPU{profile: 8, blBitDepth: 10, elBitDepth: 10, vdrBitDepth: 12, hasDM: true}},
		{"profile4.bin", dolbyVisionRPU{profile: 4, blBitDepth: 10, elBitDepth: 10, vdrBitDepth: 14, elType: dolbyVisionELFull, hasDM: true}},
		{"profile5.bin", dolbyVisionRPU{profile: 5, blBitDepth: 10, elBitDepth: 10, vdrBitDepth: 12, hasDM: true}},
		{"profile8.bin", dolbyVisionRPU{profile: 8, blBitDepth: 10, elBitDepth: 10, vdrBitDepth: 12, hasDM: true}},
		{"profile84.bin", dolbyVisionRPU{profile: 8, blBitDepth: 10, elBitDepth: 10, vdrBitDepth: 12, hasDM: true}},
		{"cmv40_full_rpu.bin", dolbyVisionRPU{profile: 8, blBitDepth: 10, elBitDepth: 10, vdrBitDepth: 12, hasDM: true, cmV40: true, hasL254: true, dmVersionIndex: 2}},
		{"mel_variable_l8_length13.bin", dolbyVisionRPU{profile: 7, blBitDepth: 10, elBitDepth: 10, vdrBitDepth: 12, elType: dolbyVisionELMinimal, hasDM: true, cmV40: true, hasL254: true, dmVersionIndex: 2}},
		{"level253-ext-metadata.bin", dolbyVisionRPU{profile: 5, blBitDepth: 10, elBitDepth: 10, vdrBitDepth: 12, hasDM: true, cmV40: true, hasL254: true, dmVersionIndex: 2}},
		{"profile20_apple.bin", dolbyVisionRPU{profile: 5, blBitDepth: 10, elBitDepth: 10, vdrBitDepth: 12, hasDM: true, cmV40: true, hasL254: true, dmVersionIndex: 2}},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			got, ok := parseDolbyVisionRPUNAL(readRPUFixture(t, tt.file))
			if !ok {
				t.Fatalf("not parsed, got %+v", got)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseDolbyVisionRPURejects(t *testing.T) {
	nal := readRPUFixture(t, "fel_orig.bin")

	corrupt := append([]byte(nil), nal...)
	corrupt[len(corrupt)/2] ^= 0x10
	if _, ok := parseDolbyVisionRPUNAL(corrupt); ok {
		t.Error("parsed an RPU with a wrong CRC")
	}
	// the last byte holds only the RBSP stop bit
	for size := range len(nal) - 1 {
		if _, ok := parseDolbyVisionRPUNAL(nal[:size]); ok {
			t.Errorf("parsed an RPU cut to %d bytes", size)
		}
	}
	other := append([]byte(nil), nal...)
	other[2] = 0x18
	if _, ok := parseDolbyVisionRPUNAL(other); ok {
		t.Error("parsed a NAL unit without the RPU prefix")
	}
}

func TestDolbyVisionRPUInfo(t *testing.T) {
	var info dolbyVisionRPUInfo
	if info.enhancementLayer() != "" || info.cmVersion() != "" {
		t.Errorf("empty info: %q %q", info.enhancementLayer(), info.cmVersion())
	}
	info.add(dolbyVisionRPU{profile: 7, elType: dolbyVisionELMinimal, hasDM: true})
	if info.enhancementLayer() != "MEL" || info.cmVersion() != "2.9" {
		t.Errorf("MEL: %q %q", info.enhancementLayer(), info.cmVersion())
	}
	info.add(dolbyVisionRPU{profile: 7, elType: dolbyVisionELFull, hasDM: true, cmV40: true, hasL254: true, dmVersionIndex: 2})
	if info.enhancementLayer() != "FEL" || info.cmVersion() != "2.9 / 4.0" {
		t.Errorf("mixed: %q %q", info.enhancementLayer(), info.cmVersion())
	}
	if info.first.elType != dolbyVisionELMinimal || !info.hasL254 || info.dmVersionIndex != 2 {
		t.Errorf("info: %+v", info)
	}
}

func TestParseHEVCSampleDolbyVisionRPU(t *testing.T) {
	rpu := readRPUFixture(t, "fel_orig.bin")
	// an access unit delimiter, then the RPU, as length-prefixed NAL units
	aud := []byte{0x46, 0x01, 0x10}
	var sample []byte
	for _, nal := range [][]byte{aud, rpu} {
		sample = append(sample, 0, 0, byte(len(nal)>>8), byte(len(nal)))
		sample = append(sample, nal...)
	}
	var info hevcHDRInfo
	parseHEVCSampleHDR(sample, 4, &info)
	if got := info.dolbyVisionRPU; got.count != 1 || got.enhancementLayer() != "FEL" || got.cmVersion() != "2.9" {
		t.Errorf("length-prefixed: count %d, layer %q, CM version %q", got.count, got.enhancementLayer(), got.cmVersion())
	}

	annexB := append([]byte{0, 0, 0, 1}, aud...)
	annexB = append(annexB, 0, 0, 0, 1)
	annexB = append(annexB, readRPUFixture(t, "mel_orig.bin")...)
	info = hevcHDRInfo{}
	parseHEVCSampleHDR(annexB, 0, &info)
	if got := info.dolbyVisionRPU; got.count != 1 || got.enhancementLayer() != "MEL" {
		t.Errorf("Annex B: count %d, layer %q", got.count, got.enhancementLayer())
	}
}

// rpuBits writes the bits of a synthetic RPU, MSB first.
type rpuBits struct {
	data []byte
	n    int
}

func (w *rpuBits) bits(value uint64, width int) {
	for i := width - 1; i >= 0; i-- {
		if w.n&7 == 0 {
			w.data = append(w.data, 0)
		}
		w.data[w.n>>3] |= byte(value>>uint(i)&1) << (7 - uint(w.n&7))
		w.n++
	}
}

func (w *rpuBits) ue(value uint32) {
	code := uint64(value) + 1
	width := bits.Len64(code)
	w.bits(0, width-1)
	w.bits(code, width)
}

func (w *rpuBits) align() {
	for w.n&7 != 0 {
		w.bits(0, 1)
	}
}

type testRPUBlock struct {
	level   uint8
	payload []byte
}

// testRPU describes a profile 7 RPU with fixed point coefficients for the
// cases dovi_tool's assets don't have. The zero value has a minimal
// enhancement layer and no display management metadata.
type testRPU struct {
	// slopeInt and slopeFrac are the linear dead zone slope of the first
	// component.
	slopeInt, slopeFrac uint32
	hasDM               bool
	// affectedDMID shifts the bit position of the extension block lists.
	affectedDMID uint32
	cmV29        []testRPUBlock
	// cmV40 is the second list, which is only in the RPU when it has blocks.
	cmV40 []testRPUBlock
	// blockLength replaces the length of every extension block when set.
	blockLength uint32
}

// build returns rpu_data(): what follows the prefix byte of the NAL unit.
func (rpu testRPU) build() []byte {
	const coefLog2Denom = 23
	w := &rpuBits{}
	w.bits(2, 6)   // rpu_type
	w.bits(18, 11) // rpu_format
	w.bits(1, 4)   // vdr_rpu_profile
	w.bits(0, 4)   // vdr_rpu_level
	w.bits(1, 1)   // vdr_seq_info_present_flag
	w.bits(0, 1)   // chroma_resampling_explicit_filter_flag
	w.bits(0, 2)   // coefficient_data_type
	w.ue(coefLog2Denom)
	w.bits(1, 2) // vdr_rpu_normalized_idc
	w.bits(0, 1) // BL_video_full_range_flag
	w.ue(2)      // BL_bit_depth_minus8
	w.ue(2)      // EL_bit_depth_minus8
	w.ue(4)      // vdr_bit_depth_minus8
	w.bits(0, 1) // spatial_resampling_filter_flag
	w.bits(1, 3) // dm_compression
	w.bits(1, 1) // el_spatial_resampling_filter_flag
	w.bits(0, 1) // disable_residual_flag
	if rpu.hasDM {
		w.bits(1, 1)
	} else {
		w.bits(0, 1)
	}
	w.bits(0, 1) // use_prev_vdr_rpu_flag
	w.ue(0)      // vdr_rpu_id
	w.ue(0)      // mapping_color_space
	w.ue(0)      // mapping_chroma_format_idc
	for range 3 {
		w.ue(0)       // num_pivots_minus_2
		w.bits(0, 10) // pred_pivot_value
		w.bits(1023, 10)
	}
	w.bits(0, 3)  // nlq_method_idc
	w.bits(0, 20) // nlq_pred_pivot_value
	w.ue(0)       // num_x_partitions_minus1
	w.ue(0)       // num_y_partitions_minus1
	for range 3 {
		w.ue(0)      // mapping_idc
		w.ue(0)      // poly_order_minus1
		w.bits(0, 1) // linear_interp_flag
		for range 2 {
			w.ue(0) // poly_coef_int
			w.bits(0, coefLog2Denom)
		}
	}
	for cmp := range 3 {
		w.bits(0, 10) // nlq_offset
		w.ue(1)       // vdr_in_max_int
		w.bits(0, coefLog2Denom)
		if cmp == 0 {
			w.ue(rpu.slopeInt)
			w.bits(uint64(rpu.slopeFrac), coefLog2Denom)
		} else {
			w.ue(0)
			w.bits(0, coefLog2Denom)
		}
		w.ue(0) // linear_deadzone_threshold_int
		w.bits(0, coefLog2Denom)
	}
	if rpu.hasDM {
		w.ue(rpu.affectedDMID)
		w.ue(0) // current_dm_metadata_id
		w.ue(0) // scene_refresh_flag
		lists := [][]testRPUBlock{rpu.cmV29}
		if len(rpu.cmV40) > 0 {
			lists = append(lists, rpu.cmV40)
		}
		for _, blocks := range lists {
			w.ue(uint32(len(blocks)))
			w.align()
			for _, block := range blocks {
				length := uint32(len(block.payload))
				if rpu.blockLength != 0 {
					length = rpu.blockLength
				}
				w.ue(length)
				w.bits(uint64(block.level), 8)
				for _, b := range block.payload {
					w.bits(uint64(b), 8)
				}
			}
		}
	}
	w.align()
	data := binary.BigEndian.AppendUint32(w.data, crc32MPEG2(w.data))
	return append(data, 0x80)
}

func TestParseDolbyVisionRPUSynthetic(t *testing.T) {
	l254 := []testRPUBlock{{level: 254, payload: []byte{0, 2}}}
	l1 := []testRPUBlock{{level: 1, payload: []byte{0, 0, 0x0F, 0xFF, 0xFF}}}
	base := dolbyVisionRPU{profile: 7, blBitDepth: 10, elBitDepth: 10, vdrBitDepth: 12, elType: dolbyVisionELMinimal}
	withDM := func(rpu dolbyVisionRPU, cmV40 bool) dolbyVisionRPU {
		rpu.hasDM = true
		if cmV40 {
			rpu.cmV40, rpu.hasL254, rpu.dmVersionIndex = true, true, 2
		}
		return rpu
	}
	full := base
	full.elType = dolbyVisionELFull

	tests := []struct {
		name string
		rpu  testRPU
		want dolbyVisionRPU
	}{
		{"neutral NLQ", testRPU{}, base},
		{"slope fraction", testRPU{slopeFrac: 1}, full},
		{"slope integer", testRPU{slopeInt: 1}, full},
		{"slope integer and fraction", testRPU{slopeInt: 1, slopeFrac: 1}, full},
		{"CM v2.9", testRPU{hasDM: true, cmV29: l1}, withDM(base, false)},
		{"CM v2.9 and v4.0", testRPU{hasDM: true, cmV29: l1, cmV40: l254}, withDM(base, true)},
		{"empty CM v2.9", testRPU{hasDM: true}, withDM(base, false)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseDolbyVisionRPU(tt.rpu.build())
			if !ok {
				t.Fatalf("not parsed, got %+v", got)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}

	// the IDs move the lists across every bit position of a byte
	for id := range uint32(32) {
		rpu := testRPU{hasDM: true, affectedDMID: id, cmV40: l254}
		got, ok := parseDolbyVisionRPU(rpu.build())
		if want := withDM(base, true); !ok || got != want {
			t.Errorf("empty CM v2.9 before CM v4.0, affected_dm_metadata_id %d: ok %v, got %+v, want %+v", id, ok, got, want)
		}
	}
}

func TestParseDolbyVisionRPUBlockLength(t *testing.T) {
	// as a signed 32-bit value the length is negative
	for _, length := range []uint32{0x7FFFFFFF, 0x80000000, 0xE0000000, 0xFFFFFF00, 0xFFFFFFFF} {
		rpu := testRPU{hasDM: true, cmV29: []testRPUBlock{{level: 1}}, blockLength: length}
		if got, ok := parseDolbyVisionRPU(rpu.build()); ok {
			t.Errorf("parsed an RPU with a block of %#x bytes: %+v", length, got)
		}
	}
}

// lengthPrefixed frames NAL units as an MP4 or Matroska sample does.
func lengthPrefixed(nals ...[]byte) []byte {
	var sample []byte
	for _, nal := range nals {
		sample = binary.BigEndian.AppendUint32(sample, uint32(len(nal)))
		sample = append(sample, nal...)
	}
	return sample
}

func TestParseHEVCSampleDolbyVisionRPUAnnexB(t *testing.T) {
	aud := []byte{0x46, 0x01, 0x10}
	rpu := readRPUFixture(t, "mel_orig.bin")
	for _, startCode := range [][]byte{{0, 0, 1}, {0, 0, 0, 1}, {0, 0, 0, 0, 1}} {
		// the RPU is not the last NAL unit of the sample
		var sample []byte
		for _, nal := range [][]byte{aud, rpu, aud} {
			sample = append(sample, startCode...)
			sample = append(sample, nal...)
		}
		var info hevcHDRInfo
		parseHEVCSampleHDR(sample, 0, &info)
		if info.dolbyVisionRPU.count != 1 || info.dolbyVisionRPU.enhancementLayer() != "MEL" {
			t.Errorf("start code of %d bytes: count %d, layer %q", len(startCode), info.dolbyVisionRPU.count, info.dolbyVisionRPU.enhancementLayer())
		}
	}
}

// TestParseHEVCSampleDolbyVisionRPUAfterMetadata covers a stream with Dolby
// Vision, HDR10+ and the x265 SEI: the scan has all it looks for before the
// slices, and the RPU comes after them.
func TestParseHEVCSampleDolbyVisionRPUAfterMetadata(t *testing.T) {
	done := hevcHDRInfo{hasMastering: true, maxCLL: 1000, maxFALL: 400, hdr10Plus: true, x265Seen: true}
	sps := buildHEVCSPS(hevcSPSOpts{picWidth: 320, picHeight: 240, chromaLoc: -1})
	slice := []byte{0x26, 0x01, 0xAF, 0x08}
	timeCode := []byte{0x4E, 0x01, 136, 1, 0x00, 0x80}
	rpu := readRPUFixture(t, "fel_orig.bin")

	info := done
	if _, ok := parseHEVCSampleHDR(lengthPrefixed(sps, timeCode, slice, rpu), 4, &info); !ok {
		t.Error("length-prefixed: no SPS")
	}
	if info.dolbyVisionRPU.count != 1 || info.dolbyVisionRPU.enhancementLayer() != "FEL" {
		t.Errorf("length-prefixed: count %d, layer %q", info.dolbyVisionRPU.count, info.dolbyVisionRPU.enhancementLayer())
	}

	info = done
	var annexB []byte
	for _, nal := range [][]byte{sps, slice, rpu} {
		annexB = append(append(annexB, 0, 0, 0, 1), nal...)
	}
	parseHEVCSampleHDR(annexB, 0, &info)
	if info.dolbyVisionRPU.count != 1 || info.dolbyVisionRPU.enhancementLayer() != "FEL" {
		t.Errorf("Annex B: count %d, layer %q", info.dolbyVisionRPU.count, info.dolbyVisionRPU.enhancementLayer())
	}
}

// hevcMetadataDone has what ends the SEI scan of an HEVC stream with HDR10+
// and the x265 SEI.
var hevcMetadataDone = hevcHDRInfo{hasMastering: true, maxCLL: 1000, maxFALL: 400, hdr10Plus: true, x265Seen: true}

// atemeSEI is an SEI NAL unit that names an encoder. The scan takes the name
// from every such message it reads, which shows whether it read this one.
func atemeSEI() []byte {
	body := binary.BigEndian.AppendUint64(nil, atemeUserDataUUIDHi)
	body = append(body, make([]byte, 8)...)
	body = append(body, "ATEME Titan KFE 1.2.3"...)
	return append([]byte{0x4E, 0x01, 0x05, byte(len(body))}, body...)
}

func TestProbeMatroskaVideoDolbyVisionReadsToTheCap(t *testing.T) {
	probe := &matroskaVideoProbe{
		codec:         "HEVC",
		nalLengthSize: 4,
		dolbyVision:   true,
		hdrInfo:       hevcMetadataDone,
		hevcSPS:       h264SPSInfo{Width: 320, Height: 240},
	}
	if !videoProbeNeedsSample(probe) {
		t.Fatal("a Dolby Vision track with complete metadata stopped sampling")
	}
	probes := map[uint64]*matroskaVideoProbe{1: probe}
	probeMatroskaVideo(probes, 1, lengthPrefixed(atemeSEI(), readRPUFixture(t, "mel_orig.bin")))
	probeMatroskaVideo(probes, 1, lengthPrefixed(atemeSEI(), readRPUFixture(t, "fel_orig.bin")))

	rpus := probe.hdrInfo.dolbyVisionRPU
	if rpus.count != 2 || rpus.countMEL != 1 || rpus.countFEL != 1 {
		t.Errorf("RPUs: %+v", rpus)
	}
	if probe.hdrInfo.encoderLibrary != "" {
		t.Errorf("encoder = %q: an SEI was read after the metadata was complete", probe.hdrInfo.encoderLibrary)
	}
	probe.exhausted = true
	if videoProbeNeedsSample(probe) {
		t.Error("an exhausted Dolby Vision probe kept sampling")
	}

	plain := &matroskaVideoProbe{codec: "HEVC", nalLengthSize: 4, hdrInfo: hevcMetadataDone, hevcSPS: probe.hevcSPS}
	if videoProbeNeedsSample(plain) {
		t.Error("a track without Dolby Vision kept sampling after its metadata was complete")
	}
}

func TestProbeMP4HEVCDolbyVisionReadsTheHead(t *testing.T) {
	mastering := hevcHDRInfo{hasMastering: true, maxCLL: 1000, maxFALL: 400}
	samples := [][]byte{
		// the x265 SEI completes the scan
		append(buildHEVCX265LengthPrefixedSample(t), lengthPrefixed(readRPUFixture(t, "mel_orig.bin"))...),
		lengthPrefixed(atemeSEI(), readRPUFixture(t, "mel_orig.bin")),
		lengthPrefixed(atemeSEI(), readRPUFixture(t, "fel_orig.bin")),
	}
	var file []byte
	track := MP4Track{
		hevcNALLengthSize: 4,
		hevcSEI:           mastering,
		chunkOffsetsHead:  []uint64{0},
		sampleToChunk:     []mp4SampleToChunkEntry{{firstChunk: 1, samplesPerChunk: uint32(len(samples))}},
	}
	for _, sample := range samples {
		track.SampleSizeHead = append(track.SampleSizeHead, uint32(len(sample)))
		file = append(file, sample...)
	}

	got := probeMP4HEVC(bytes.NewReader(file), track)
	if got.x265Library != "x265 9.9" || got.encoderLibrary != "" || got.dolbyVisionRPU.count != 1 {
		t.Errorf("without Dolby Vision: x265 %q, encoder %q, %d RPUs", got.x265Library, got.encoderLibrary, got.dolbyVisionRPU.count)
	}

	track.hasDolbyVision = true
	got = probeMP4HEVC(bytes.NewReader(file), track)
	if rpus := got.dolbyVisionRPU; rpus.count != 3 || rpus.countMEL != 2 || rpus.countFEL != 1 {
		t.Errorf("RPUs: %+v", rpus)
	}
	if got.x265Library != "x265 9.9" || got.encoderLibrary != "" {
		t.Errorf("x265 %q, encoder %q: an SEI was read after the metadata was complete", got.x265Library, got.encoderLibrary)
	}
}

// rpuInfo counts the RPUs of dovi_tool's assets as a stream scan does.
func rpuInfo(t *testing.T, files ...string) dolbyVisionRPUInfo {
	t.Helper()
	var info hevcHDRInfo
	for _, file := range files {
		parseHEVCSampleHDR(lengthPrefixed(readRPUFixture(t, file)), 4, &info)
	}
	if info.dolbyVisionRPU.count != len(files) {
		t.Fatalf("%d of %d RPUs parsed", info.dolbyVisionRPU.count, len(files))
	}
	return info.dolbyVisionRPU
}

func TestDolbyVisionRPUExtraMember(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		want  string
	}{
		{"none", nil, ""},
		{"FEL", []string{"fel_orig.bin"}, `[{"EnhancementLayer":"FEL","CMVersion":"2.9"}]`},
		{"MEL with CM v4.0", []string{"mel_variable_l8_length13.bin"}, `[{"EnhancementLayer":"MEL","CMVersion":"4.0"}]`},
		{"no enhancement layer", []string{"profile8.bin"}, `[{"CMVersion":"2.9"}]`},
		{"mixed", []string{"mel_orig.bin", "fel_orig.bin", "mel_variable_l8_length13.bin"}, `[{"EnhancementLayer":"MEL (2) / FEL (1)","CMVersion":"2.9 / 4.0"}]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info := rpuInfo(t, tt.files...)
			member, ok := info.extraMember()
			if !ok {
				if tt.want != "" {
					t.Fatalf("no member, want %s", tt.want)
				}
				return
			}
			if got := renderStructuredNode(member.Value); member.Key != "DolbyVision" || got != tt.want {
				t.Errorf("%s = %s, want DolbyVision = %s", member.Key, got, tt.want)
			}
		})
	}
}

func TestApplyMatroskaVideoProbesDolbyVisionRPU(t *testing.T) {
	apply := func(hasDolbyVision bool) string {
		stream := Stream{
			Kind:              StreamVideo,
			mkvHasDolbyVision: hasDolbyVision,
			mkvDolbyVision: dolbyVisionConfig{
				versionMajor: 1, profile: 7, level: 6,
				rpuPresent: true, elPresent: true, blPresent: true, compatibilityID: 6,
			},
		}
		replaceCanonicalSeedFill(&stream, "ID", "1", "ID", "1")
		info := MatroskaInfo{Tracks: []Stream{stream}}
		probe := &matroskaVideoProbe{codec: "HEVC"}
		probe.hdrInfo.dolbyVisionRPU = rpuInfo(t, "fel_orig.bin")
		applyMatroskaVideoProbes(&info, map[uint64]*matroskaVideoProbe{1: probe})
		node := canonicalSeedStructuredNode(&info.Tracks[0], "extra")
		if node == nil {
			return ""
		}
		return renderStructuredNode(*node)
	}
	if got, want := apply(true), `{"DolbyVision":[{"EnhancementLayer":"FEL","CMVersion":"2.9"}]}`; got != want {
		t.Errorf("extra = %s, want %s", got, want)
	}
	if got := apply(false); got != "" {
		t.Errorf("extra without a Dolby Vision configuration = %s", got)
	}
}

func TestApplyMP4HEVCProbeDolbyVisionRPU(t *testing.T) {
	track := MP4Track{
		hasDolbyVision: true,
		dolbyVision: dolbyVisionConfig{
			versionMajor: 1, profile: 7, level: 6,
			rpuPresent: true, elPresent: true, blPresent: true, compatibilityID: 6,
		},
	}
	extra := func(hdr hevcHDRInfo) string {
		builder := newCanonicalStreamBuilder(StreamVideo)
		builder.Text("Codec configuration box", "hvcC")
		applyMP4HEVCProbe(builder, hdr, track)
		stream := builder.Snapshot(canonicalStreamPolicy{})
		node := canonicalSeedStructuredNode(&stream, "extra")
		if node == nil {
			return ""
		}
		return renderStructuredNode(*node)
	}
	if got, want := extra(hevcHDRInfo{}), `{"CodecConfigurationBox":"hvcC+dvvC"}`; got != want {
		t.Errorf("extra without RPUs = %s, want %s", got, want)
	}
	hdr := hevcHDRInfo{dolbyVisionRPU: rpuInfo(t, "mel_variable_l8_length13.bin")}
	if got, want := extra(hdr), `{"CodecConfigurationBox":"hvcC+dvvC","DolbyVision":[{"EnhancementLayer":"MEL","CMVersion":"4.0"}]}`; got != want {
		t.Errorf("extra = %s, want %s", got, want)
	}
}

// The text output stays as in v23.04, which has no Dolby Vision group.
func TestDolbyVisionExtraHiddenInRawText(t *testing.T) {
	info := rpuInfo(t, "fel_orig.bin")
	member, _ := info.extraMember()
	if rawTextExtraMemberVisible(member) {
		t.Errorf("the %s group has a raw text row", member.Key)
	}
	tag := structuredMember{Key: "DolbyVision", Value: structuredNode{Kind: structuredString, Text: "Yes"}}
	if !rawTextExtraMemberVisible(tag) {
		t.Error("a tag named DolbyVision lost its raw text row")
	}
}
