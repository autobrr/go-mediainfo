package mediainfo

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestFindX264InfoAnnexBUsesSEIPayloadBoundary(t *testing.T) {
	text := []byte("x264 - core 164 r3108 - H.264/MPEG-4 AVC codec - options: cabac=1 trellis=2\x00")
	payloadSize := 16 + len(text)
	nal := make([]byte, 0, payloadSize+12)
	nal = append(nal, 0, 0, 1, 0x06, 0x05, byte(payloadSize))
	uuid := append(x264SEIUUIDHigh[:], make([]byte, 8)...)
	nal = append(nal, uuid...)
	nal = append(nal, text...)
	nal = append(nal, 0x80, 0, 0, 1, 0x65, 0xFF)

	library, settings := scanAVCEncoderAnnexB(nal, "", "")
	if library != "x264 - core 164 r3108" {
		t.Fatalf("library=%q", library)
	}
	if settings != "cabac=1 / trellis=2" {
		t.Fatalf("settings=%q", settings)
	}
}

func TestFindX264InfoSEIPayloadPreservesVersionPadding(t *testing.T) {
	for _, tc := range []struct {
		name, text, wantLibrary, wantVersion, wantSettings string
	}{
		{
			name:        "without options",
			text:        "x264 - core 164 r3107 encoded by tool          ",
			wantLibrary: "x264 - core 164 r3107 encoded by tool          ",
			wantVersion: "core 164 r3107 encoded by tool          ",
		},
		{
			name:         "before options",
			text:         "x264 - core 164 r3107 encoded by tool          - options: cabac=1",
			wantLibrary:  "x264 - core 164 r3107 encoded by tool         ",
			wantVersion:  "core 164 r3107 encoded by tool         ",
			wantSettings: "cabac=1",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := append(append([]byte{}, x264SEIUUIDHigh[:]...), make([]byte, 8)...)
			payload = append(append(payload, tc.text...), 0)
			library, settings := findX264InfoSEIPayload(payload)
			if library != tc.wantLibrary || settings != tc.wantSettings {
				t.Fatalf("library=%q settings=%q; want %q, %q", library, settings, tc.wantLibrary, tc.wantSettings)
			}
			parsed := avcEncoderLibrary(library)
			if parsed.name != "x264" || parsed.version != tc.wantVersion {
				t.Fatalf("avcEncoderLibrary = (%q, %q); want (\"x264\", %q)", parsed.name, parsed.version, tc.wantVersion)
			}
		})
	}
}

func TestScanAVCEncoderLengthPrefixedValidatesNALType(t *testing.T) {
	sample := lengthPrefixAVCNAL(buildX264SEINAL("cabac=1 crf=35.0"))
	sample = append(sample, lengthPrefixAVCNAL(buildX264SEINAL("cabac=1 crf=16.0"))...)
	sample = append(sample, lengthPrefixAVCNAL(buildX264SEINAL(""))...)
	library, settings := scanAVCEncoderLengthPrefixed(sample, 4, "", "")
	if library != "x264 - core 164 r3108" || settings != "cabac=1 / crf=16.0" {
		t.Fatalf("valid SEI = library %q settings %q", library, settings)
	}

	forged := lengthPrefixAVCNAL([]byte("\x65x264 - core 164 - options: crf=1.0\x00"))
	if library, settings := scanAVCEncoderLengthPrefixed(forged, 4, "", ""); library != "" || settings != "" {
		t.Fatalf("non-SEI marker accepted: library %q settings %q", library, settings)
	}

	malformed := lengthPrefixAVCNAL(buildX264SEINAL("cabac=1 crf=18.0"))
	binary.BigEndian.PutUint32(malformed, uint32(len(malformed)))
	if library, settings := scanAVCEncoderLengthPrefixed(malformed, 4, "", ""); library != "" || settings != "" {
		t.Fatalf("malformed length accepted: library %q settings %q", library, settings)
	}
}

func lengthPrefixAVCNAL(nal []byte) []byte {
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(nal))), nal...)
}

func buildX264SEINAL(options string) []byte {
	prefix := "x264 - core 164 r3108"
	if options != "" {
		prefix += " - H.264/MPEG-4 AVC codec - options: "
	}
	payloadSize := len(x264SEIUUIDHigh) + 8 + len(prefix) + len(options) + 1
	nal := []byte{0x06, 0x05}
	for range payloadSize / 255 {
		nal = append(nal, 0xff)
	}
	nal = append(nal, byte(payloadSize%255))
	nal = append(nal, x264SEIUUIDHigh[:]...)
	nal = append(nal, make([]byte, 8)...)
	nal = append(nal, prefix...)
	nal = append(nal, options...)
	return append(nal, 0, 0x80)
}

func TestMP4AVCProbeResolvesEncoderEvidenceAcrossSamples(t *testing.T) {
	if !preferAVCEncoder("GenericTool", "", "x264", "") {
		t.Fatal("generic SEI outranked the name-only x264 identity")
	}
	for _, test := range []struct {
		name    string
		headers []string
		wantMP4 string
		wantTS  string
	}{
		{"later empty options", []string{"x264 - core 165 - options: bitrate=5000", "x264 - core 165"}, "bitrate=5000", "bitrate=5000"},
		{"duplicate generic messages", []string{"GenericTool", "GenericTool", "x264 - core 165 - options: bitrate=5000"}, "bitrate=5000", "bitrate=5000"},
		{"name-only x264 can be enriched", []string{"x264", "x264 - core 165 - options: bitrate=5000"}, "bitrate=5000", "bitrate=5000"},
		{"new options", []string{"x264 - core 165 - options: bitrate=5000", "x264 - core 165 - options: bitrate=6000"}, "bitrate=6000", "bitrate=6000"},
		{"MP4 pair followed by a third sample", []string{
			"x264 - core 165 - options: crf=35.0",
			"x264 - core 165 - options: crf=16.0",
			"x264 - core 165 - options: crf=19.0",
		}, "crf=16.0", "crf=19.0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var data []byte
			var sizes []uint32
			var fragments []mp4FragmentSample
			ts := tsStream{kind: StreamVideo, format: "AVC"}
			for _, header := range test.headers {
				nal := []byte{0x06, 0x05, byte(16 + len(header))}
				nal = append(nal, x264SEIUUIDHigh[:]...)
				nal = append(nal, "ZZZZZZZZ"...)
				nal = append(append(nal, header...), 0x80)
				size := uint32(4 + len(nal))
				fragments = append(fragments, mp4FragmentSample{offset: int64(len(data)), size: size})
				sizes = append(sizes, size)
				data = append(binary.BigEndian.AppendUint32(data, uint32(len(nal))), nal...)
				ts.pesData = append([]byte{0, 0, 1}, nal...)
				processPES(&ts)
			}
			for _, track := range []MP4Track{
				{avcNALLengthSize: 4, SampleSizeHead: sizes, chunkOffsetsHead: []uint64{0}},
				{avcNALLengthSize: 4, fragmentSamples: fragments},
			} {
				probe := probeMP4AVC(bytes.NewReader(data), track)
				if probe.writingLibrary != "x264 - core 165" || probe.settings != test.wantMP4 {
					t.Errorf("fragmented %v: library = %q, settings = %q, want %q", len(track.fragmentSamples) > 0, probe.writingLibrary, probe.settings, test.wantMP4)
				}
			}
			if ts.encoder.raw != "x264 - core 165" || ts.encoding != test.wantTS {
				t.Errorf("TS library = %q, settings = %q, want %q", ts.encoder.raw, ts.encoding, test.wantTS)
			}
		})
	}
}

func TestFindX264InfoSEIPayloadRejectsUnknownUUIDAndEmbeddedNull(t *testing.T) {
	for _, text := range []string{"x264 - core 164 - options: crf=18.0", "BiliBili H264 Encoder v2.0"} {
		unknown := append(make([]byte, 16), text...)
		if library, settings := findX264InfoSEIPayload(unknown); library != "" || settings != "" {
			t.Fatalf("unknown UUID accepted %q: library %q settings %q", text, library, settings)
		}
	}
	malformed := append(append(append([]byte{}, x264SEIUUIDHigh[:]...), make([]byte, 8)...), "x264 - core 164 - options: crf=18.0"...)
	malformed = append(malformed, 0, 'x')
	if library, settings := findX264InfoSEIPayload(malformed); library != "" || settings != "" {
		t.Fatalf("embedded null accepted: library %q settings %q", library, settings)
	}
}

func TestFindX264InfoSEIPayloadAcceptsGenericEncoderUnderRecognizedUUID(t *testing.T) {
	for _, tc := range []struct{ text, library, settings string }{
		{"Zencoder Video Encoding System", "Zencoder Video Encoding System", ""},
		{"BiliBili H264 Encoder v2.0", "BiliBili H264 Encoder v2.0", ""},
		{"CustomTool - x264 - core 129 - options: wpp=1", "CustomTool", "wpp=1"},
		{"x264pro - Adobe Exporter - x264 - core 129", "x264pro - Adobe Exporter", ""},
	} {
		payload := append(append([]byte{}, x264SEIUUIDHigh[:]...), make([]byte, 8)...)
		payload = append(append(payload, tc.text...), 0)
		library, settings := findX264InfoSEIPayload(payload)
		if library != tc.library || settings != tc.settings {
			t.Errorf("generic encoder %q = %q, %q", tc.text, library, settings)
		}
		if parsed := avcEncoderLibrary(library); parsed.name != tc.library || parsed.version != "" {
			t.Errorf("generic encoder %q components = (%q, %q)", tc.text, parsed.name, parsed.version)
		}
	}
}

func TestScanAVCEncoderLengthPrefixedRejectsZeroTrailingSEI(t *testing.T) {
	text := []byte("x264 - core 84 - options: bitrate=20000\x00")
	payloadSize := 16 + len(text)
	nal := make([]byte, 0, 3+payloadSize+1)
	nal = append(nal, 0x06, 0x05, byte(payloadSize))
	nal = append(nal, x264SEIUUIDHigh[:]...)
	nal = append(nal, make([]byte, 8)...)
	nal = append(nal, text...)
	nal = append(nal, 0x00)
	framed := make([]byte, 4, len(nal)+4)
	binary.BigEndian.PutUint32(framed, uint32(len(nal)))
	framed = append(framed, nal...)
	if library, settings := scanAVCEncoderLengthPrefixed(framed, 4, "", ""); library != "" || settings != "" {
		t.Fatalf("zero-trailing SEI accepted: library %q settings %q", library, settings)
	}
}
