package mediainfo

import (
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
	if got := info.dolbyVisionRPU.jsonExtras(); info.dolbyVisionRPU.count != 1 || got["DolbyVision_EnhancementLayer"] != "FEL" || got["DolbyVision_CMVersion"] != "2.9" {
		t.Errorf("length-prefixed: count %d, extras %v", info.dolbyVisionRPU.count, got)
	}

	annexB := append([]byte{0, 0, 0, 1}, aud...)
	annexB = append(annexB, 0, 0, 0, 1)
	annexB = append(annexB, readRPUFixture(t, "mel_orig.bin")...)
	info = hevcHDRInfo{}
	parseHEVCSampleHDR(annexB, 0, &info)
	if got := info.dolbyVisionRPU.jsonExtras(); got["DolbyVision_EnhancementLayer"] != "MEL" {
		t.Errorf("Annex B: count %d, extras %v", info.dolbyVisionRPU.count, got)
	}
}
