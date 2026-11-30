package mediainfo

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestPSStreamParserAcceptsMPEG1PackAndPESHeaders(t *testing.T) {
	data := []byte{
		0x00, 0x00, 0x01, 0xBA,
		0x21, 0x00, 0x01, 0x00, 0x01, 0x80, 0x1B, 0x91,
		0x00, 0x00, 0x01, 0xE0, 0x00, 0x09,
		0x21, 0x00, 0x01, 0x00, 0x01,
		0x00, 0x00, 0x01, 0xB3,
	}
	parser := newPSStreamParser(mpegPSOptions{})
	if !parser.parseReader(bytes.NewReader(data)) {
		t.Fatal("parseReader() = false, want MPEG-1 payload")
	}
	stream := parser.streams[psStreamKey(0xE0, psSubstreamNone)]
	if stream == nil {
		t.Fatal("MPEG-1 video stream was not registered")
	}
	if !stream.pts.has() || !parser.videoPTS.has() {
		t.Fatal("MPEG-1 PTS was not recorded")
	}
	if len(parser.streams) != 1 {
		t.Fatalf("streams = %d, want 1", len(parser.streams))
	}
}

func TestPSStreamParserRejectsMalformedMPEG1PESHeaders(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{
			name: "declared packet end exceeds input",
			data: []byte{0, 0, 1, 0xE0, 0, 16, 0x0F, 0, 0, 1, 0xB3},
		},
		{
			name: "more than sixteen stuffing bytes",
			data: append(append([]byte{0, 0, 1, 0xE0, 0, 22}, bytes.Repeat([]byte{0xFF}, 17)...), 0x0F, 0, 0, 1, 0xB3),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			parser := newPSStreamParser(mpegPSOptions{})
			if parser.parseReader(bytes.NewReader(test.data)) {
				t.Fatal("parseReader() accepted malformed MPEG-1 PES")
			}
			if len(parser.streams) != 0 || parser.anyPTS.has() {
				t.Fatalf("malformed PES produced %d streams, PTS=%v", len(parser.streams), parser.anyPTS.has())
			}
		})
	}
}

func TestPSStreamParserRejectsTruncatedMPEG1PESSTDHeader(t *testing.T) {
	data := []byte{0, 0, 1, 0xE0, 0, 2, 0x40, 0}
	result := make(chan bool, 1)
	parser := newPSStreamParser(mpegPSOptions{})
	go func() {
		result <- parser.parseReader(bytes.NewReader(data))
	}()

	select {
	case parsed := <-result:
		if parsed {
			t.Fatal("parseReader() accepted truncated MPEG-1 PES")
		}
		if len(parser.streams) != 0 || parser.anyPTS.has() {
			t.Fatalf("truncated PES produced %d streams, PTS=%v", len(parser.streams), parser.anyPTS.has())
		}
	case <-time.After(time.Second):
		t.Fatal("parseReader() did not terminate for truncated MPEG-1 PES")
	}
}

func TestPSStreamParserRejectsEveryTruncatedMPEG1PESHeaderPrefix(t *testing.T) {
	packet := []byte{
		0x00, 0x00, 0x01, 0xE0, 0x00, 0x0B,
		0x40, 0x00,
		0x21, 0x00, 0x01, 0x00, 0x01,
		0x00, 0x00, 0x01, 0xB3,
	}
	type parseResult struct {
		parsed  bool
		streams int
		hasPTS  bool
	}
	for cut := range len(packet) {
		t.Run(fmt.Sprintf("cut_%02d", cut), func(t *testing.T) {
			result := make(chan parseResult, 1)
			go func() {
				parser := newPSStreamParser(mpegPSOptions{})
				parsed := parser.parseReader(bytes.NewReader(packet[:cut]))
				result <- parseResult{parsed: parsed, streams: len(parser.streams), hasPTS: parser.anyPTS.has()}
			}()

			select {
			case got := <-result:
				if got.parsed || got.streams != 0 || got.hasPTS {
					t.Fatalf("prefix %d accepted: %+v", cut, got)
				}
			case <-time.After(time.Second):
				t.Fatalf("prefix %d did not terminate", cut)
			}
		})
	}

	parser := newPSStreamParser(mpegPSOptions{})
	if !parser.parseReader(bytes.NewReader(packet)) {
		t.Fatal("complete MPEG-1 PES packet was rejected")
	}
	if parser.streams[psStreamKey(0xE0, psSubstreamNone)] == nil {
		t.Fatal("complete MPEG-1 PES packet did not register video")
	}
}

func TestMPEG1SequenceHeaderUsesMPEG1DisplaySemantics(t *testing.T) {
	parser := &mpeg2VideoParser{}
	header := append([]byte{0x16, 0x00, 0xF0, 0xC4, 0x02, 0x8A, 0xE0, 0x96}, make([]byte, 128)...)
	parser.parseSequenceHeader(header)
	info := parser.finalize()
	if info.Version != "Version 1" {
		t.Fatalf("Version = %q, want Version 1", info.Version)
	}
	if info.AspectRatio != "1.304" {
		t.Fatalf("AspectRatio = %q, want 1.304", info.AspectRatio)
	}
	if info.ScanType != "Progressive" {
		t.Fatalf("ScanType = %q, want Progressive", info.ScanType)
	}
}

func parseMPEGVideoWritingLibrary(data []byte) (library, name, version string) {
	var parser mpeg2VideoParser
	parser.consumeEncoderUserData(data)
	info := parser.finalize()
	return info.EncodedLibrary, info.EncodedLibraryName, info.EncodedLibraryVersion
}

func TestParseMPEGVideoWritingLibrary(t *testing.T) {
	library, name, version := parseMPEGVideoWritingLibrary([]byte("\x00\x87\x81\x00%encoded by TMPGEnc (ver. 2.59.47.155)\x00"))
	if library != "encoded by TMPGEnc (ver. 2.59.47.155)" || name != "TMPGEnc" || version != "2.59.47.155" {
		t.Fatalf("TMPGEnc = %q, %q, %q", library, name, version)
	}
	library, name, version = parseMPEGVideoWritingLibrary([]byte("(c)2004 Saar Software\x00"))
	if library != "(c)2004 Saar Software" || name != library || version != "" {
		t.Fatalf("Saar = %q, %q, %q", library, name, version)
	}
}

func TestParseMPEGVideoWritingLibraryUsesFirstRecognizedRun(t *testing.T) {
	const apple = "Apple MPEG-2 Encoder v259.2-20031027 [7500000 211 R8000000 w3 e2s E2 s0x10002 V0x7fffffff]"
	tests := []struct {
		name        string
		data        string
		wantLibrary string
		wantName    string
		wantVersion string
	}{
		{
			name:        "TMPGEnc before longer unrelated run",
			data:        "encoded by TMPGEnc (ver. 2.59.47.155)\x00this unrelated printable run is deliberately much longer than the encoder string",
			wantLibrary: "encoded by TMPGEnc (ver. 2.59.47.155)",
			wantName:    "TMPGEnc",
			wantVersion: "2.59.47.155",
		},
		{
			name:        "Saar before longer unrelated run",
			data:        "(c)2004 Saar Software\x00this unrelated printable run is deliberately much longer than the encoder string",
			wantLibrary: "(c)2004 Saar Software",
			wantName:    "(c)2004 Saar Software",
		},
		{
			name:        "generic encoder",
			data:        "unrelated encoder\x00another longer unrelated printable run",
			wantLibrary: "unrelated encoder",
			wantName:    "unrelated encoder",
		},
		{
			name:        "Apple record ending in line feed and padding",
			data:        "@(#)" + apple + "\n\xff\xff",
			wantLibrary: apple,
			wantName:    apple,
		},
		{name: "short run before longer one", data: "short\x00another encoder"},
		{name: "caption payload", data: "GA94caption masquerading as a library"},
		{name: "Nero", data: "Created with Nero 7", wantLibrary: "Created with Nero 7", wantName: "Ahead Nero"},
		{name: "avi2mpg1", data: "encoded by avi2mpg1 ver 1.2", wantLibrary: "encoded by avi2mpg1 ver 1.2", wantName: "avi2mpg1", wantVersion: "1.2"},
		{name: "XPress", data: "encoded by TMPGEnc 4.0 XPress Version. 1.2", wantLibrary: "encoded by TMPGEnc 4.0 XPress Version. 1.2", wantName: "TMPGEnc XPress", wantVersion: "1.2"},
		{name: "MPEG Editor", data: "encoded by TMPGEnc MPEG Editor Version. 1.2", wantLibrary: "encoded by TMPGEnc MPEG Editor Version. 1.2", wantName: "TMPGEnc MPEG Editor", wantVersion: "1.2"},
		{name: "Tristan Savatier", data: "MPEG Encoder v1.2 by Tristan Savatier", wantLibrary: "MPEG Encoder v1.2 by Tristan Savatier", wantName: "MPEG Encoder by Tristan Savatier", wantVersion: "1.2"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			library, name, version := parseMPEGVideoWritingLibrary([]byte(test.data))
			if library != test.wantLibrary || name != test.wantName || version != test.wantVersion {
				t.Fatalf("library = %q, %q, %q; want %q, %q, %q", library, name, version, test.wantLibrary, test.wantName, test.wantVersion)
			}
		})
	}
}

func TestMPEGVideoEncoderUserDataContinuesAcrossPackets(t *testing.T) {
	var parser mpeg2VideoParser
	parser.sequenceFactsFrozen = true
	parser.consume([]byte("\x00\x00\x01\xb2initial vendor\x00\x00\x01\xb2encod"))
	parser.consume([]byte("ed by TMPGEnc 7\x00\x00\x01\xb2build 19\x00\x00\x01\xb7"))
	info := parser.finalize()
	if info.EncodedLibrary != "encoded by TMPGEnc 7 build 19" || info.EncodedLibraryName != "TMPGEnc" || info.EncodedLibraryVersion != "7 build 19" {
		t.Fatalf("unexpected library: %q, %q, %q", info.EncodedLibrary, info.EncodedLibraryName, info.EncodedLibraryVersion)
	}
}

func TestMPEGVideoStreamReadsEncoderAtEOF(t *testing.T) {
	const library = "encoded by TMPGEnc (ver. 7.2)"
	var parser mpeg2VideoParser
	input := strings.NewReader("\x00\x00\x01\xb3\x00\x00\x01\xb2" + library)
	if _, ok := parseMPEGVideoStream(input, &parser); !ok {
		t.Fatal("parse failed")
	}
	if got := parser.finalize().EncodedLibrary; got != library {
		t.Fatalf("library = %q, want %q", got, library)
	}
}

func TestMPEGVideoEncoderUserDataKeepsAcceptedLibrary(t *testing.T) {
	const full = "encoded by TMPGEnc (ver. 7.2)"
	tests := []struct {
		name        string
		packets     []string
		wantLibrary string
		wantVersion string
	}{
		{name: "short packet after library", packets: []string{full, "ABCD"}, wantLibrary: full, wantVersion: "7.2"},
		{name: "orphan build", packets: []string{"build 1"}},
		{name: "short packet before orphan build", packets: []string{"ABCD", "build 1"}},
		{name: "repeated build", packets: []string{full, "build 530", "build 530", "build 530"}, wantLibrary: full + " build 530 build 530 build 530", wantVersion: "7.2"},
		{name: "distinct builds", packets: []string{full, "build 530", "build 600"}, wantLibrary: full + " build 530 build 600", wantVersion: "7.2"},
		{name: "replacement after short packet", packets: []string{full, "ABCD", "encoded by TMPGEnc 7", "build 19"}, wantLibrary: "encoded by TMPGEnc 7 build 19", wantVersion: "7 build 19"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var parser mpeg2VideoParser
			var stream []byte
			for _, packet := range test.packets {
				stream = append(append(stream, 0, 0, 1, 0xB2), packet...)
			}
			parser.consume(append(stream, 0, 0, 1, 0xB7))
			info := parser.finalize()
			wantName := ""
			if test.wantLibrary != "" {
				wantName = "TMPGEnc"
			}
			if info.EncodedLibrary != test.wantLibrary || info.EncodedLibraryName != wantName || info.EncodedLibraryVersion != test.wantVersion {
				t.Fatalf("library = %q, %q, %q; want %q, %q, %q", info.EncodedLibrary, info.EncodedLibraryName, info.EncodedLibraryVersion, test.wantLibrary, wantName, test.wantVersion)
			}
		})
	}
}

func TestMPEGVideoEncoderBuildContinuationKeepsRetainedBound(t *testing.T) {
	base := "encoded by " + strings.Repeat("x", int(embeddedAssetMaxStringBytes)-len("encoded by ")-len(" build 1")-1)
	var parser mpeg2VideoParser
	parser.consumeEncoderUserData([]byte(base))
	parser.consumeEncoderUserData([]byte("build 1"))
	parser.consumeEncoderUserData([]byte("build 2"))
	info := parser.finalize()
	if want := base + " build 1"; info.EncodedLibrary != want {
		t.Fatalf("library length = %d, suffix %q; want length %d", len(info.EncodedLibrary), info.EncodedLibrary[max(0, len(info.EncodedLibrary)-16):], len(want))
	}
}

func TestFinalizeMPEGPSFallsBackToDerivedVideoDuration(t *testing.T) {
	streams := map[uint16]*psStream{
		psStreamKey(0xE0, psSubstreamNone): {
			id:              0xE0,
			subID:           psSubstreamNone,
			kind:            StreamVideo,
			format:          "MPEG Video",
			derivedDuration: 0.033,
		},
	}
	streamOrder := []uint16{psStreamKey(0xE0, psSubstreamNone)}

	info, _, ok := finalizeMPEGPS(streams, streamOrder, nil, ptsTracker{}, ptsTracker{}, 8<<10, mpegPSOptions{dvdParsing: true, parseSpeed: 0.5})
	if !ok {
		t.Fatalf("expected ok")
	}
	if info.DurationSeconds == 0 {
		t.Fatalf("expected DurationSeconds > 0")
	}
	if info.DurationSeconds < 0.032 || info.DurationSeconds > 0.034 {
		t.Fatalf("DurationSeconds = %f, want ~0.033", info.DurationSeconds)
	}
}

func TestDecimalSecondsToMilliseconds(t *testing.T) {
	for _, test := range []struct {
		seconds string
		want    string
		ok      bool
	}{
		{seconds: "4.008", want: "4008", ok: true},
		{seconds: "0.000001", want: "0.001", ok: true},
		{seconds: "-0.005", want: "-5", ok: true},
		{seconds: "12", want: "12000", ok: true},
		{seconds: ".", ok: false},
		{seconds: "bad", ok: false},
	} {
		got, ok := decimalSecondsToMilliseconds(test.seconds)
		if ok != test.ok || got != test.want {
			t.Fatalf("decimalSecondsToMilliseconds(%q) = %q, %v; want %q, %v", test.seconds, got, ok, test.want, test.ok)
		}
	}
}
