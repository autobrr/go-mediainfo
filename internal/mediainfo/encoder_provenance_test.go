package mediainfo

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMatroskaTheoraEncoderVendor(t *testing.T) {
	for _, test := range []struct {
		vendor, want string
	}{
		{"Xiph.Org libTheora I 20081020 3 2 1", "libTheora 3.2.1 (2008-10-20)"},
		{"unrecognized vendor", "unrecognized vendor"},
	} {
		ident := append([]byte("\x80theora"), make([]byte, 270)...)
		comment := binary.LittleEndian.AppendUint32([]byte("\x81theora"), uint32(len(test.vendor)))
		comment = append(comment, test.vendor...)
		comment = binary.LittleEndian.AppendUint32(comment, 0)
		private := append([]byte{2, 255, byte(len(ident) - 255), byte(len(comment))}, ident...)
		private = append(private, comment...)
		entry := buildMatroskaElement(mkvIDTrackType, []byte{1})
		entry = append(entry, buildMatroskaElement(mkvIDTrackNumber, []byte{1})...)
		entry = append(entry, buildMatroskaElement(mkvIDCodecID, []byte("V_THEORA\x00"))...)
		entry = append(entry, buildMatroskaElement(mkvIDCodecPrivate, private)...)
		entry = append(entry, buildMatroskaElement(mkvIDCodecName, []byte("Lavc fake codec name"))...)
		track := buildMatroskaElement(mkvIDTracks, buildMatroskaElement(mkvIDTrackEntry, entry))
		path := filepath.Join(t.TempDir(), "theora.mkv")
		if err := os.WriteFile(path, append(buildMatroskaElement(mkvIDEBML, nil), buildMatroskaElement(mkvIDSegment, track)...), 0600); err != nil {
			t.Fatal(err)
		}
		report, err := AnalyzeFile(path)
		if err != nil {
			t.Fatal(err)
		}
		reports := []Report{report}
		json := RenderJSON(reports)
		if !strings.Contains(json, `"Format":"Theora"`) || !strings.Contains(json, `"Encoded_Library":"`+test.vendor+`"`) || strings.Contains(json, "Lavc fake") {
			t.Errorf("incorrect Theora library facts: %s", json)
		}
		assertMatroskaTextRow(t, RenderText(reports), "Writing library", test.want)
	}
}

func TestVorbisEncoderLibraryInterpretation(t *testing.T) {
	for _, test := range []struct {
		raw                 string
		kind                StreamKind
		name, version, date string
	}{
		{"Xiph.Org libVorbis I 20050304", StreamAudio, "libVorbis", "1.1.1/1.1.2", "2005-03-04"},
		{"Xiphophorus libVorbis I 20010615", StreamAudio, "libVorbis", "1.0 RC1", ""},
		{"Xiphophorus libVorbis I 20010813", StreamAudio, "libVorbis", "1.0 RC2", ""},
		{"Xiph.Org libVorbis I 20200704 (Reducing Environment)", StreamAudio, "libVorbis", "(Reducing Environment)", "20200704 (Reducing Environment)"},
		{"AO; aoTuV in progress [20250308]", StreamAudio, "aoTuV", "in progress ", "2025-03-08"},
		{"BS; Lancer test [20250308]", StreamAudio, "Lancer", "20250308", "2025-03-08"},
		{"Other Vendor 3.2 20250308", StreamAudio, "Other Vendor", "3.2", "2025-03-08"},
		{"Opaque vendor", StreamVideo, "", "", ""},
		{"Xiph.Org libVorbis I 20050304", StreamVideo, "", "", ""},
	} {
		got := vorbisEncoderLibrary(test.raw, test.kind)
		want := encoderLibrary{raw: test.raw, name: test.name, version: test.version, date: test.date}
		if test.kind == StreamVideo && strings.HasPrefix(test.raw, "Xiph.Org libVorbis") {
			want.raw = ""
		}
		if got != want {
			t.Errorf("%q (%s): got %+v, want %+v", test.raw, test.kind, got, want)
		}
	}
}

func TestEncoderLibraryReportPresentation(t *testing.T) {
	for _, test := range []struct {
		raw, company, name, version, date, want string
	}{
		{"reference libFLAC 1.3.2 20190804", "", "libFLAC", "1.3.2", "2019-08-04", "libFLAC 1.3.2 (2019-08-04)"},
		{"opaque vendor", "Company", "Library", "", "2019-08-04", "Company Library (2019-08-04)"},
		{"opaque vendor", "", "Library", "2", "", "Library 2"},
		{"opaque vendor", "", "Library", "", "", "Library"},
		{"opaque vendor", "Company", "", "2", "2019-08-04", "opaque vendor"},
	} {
		t.Run(test.want, func(t *testing.T) {
			builder := newCanonicalStreamBuilder(StreamAudio)
			builder.Fill("Encoded_Library", test.raw, "Writing library", test.raw)
			builder.Structured("Encoded_Library_CompanyName", test.company)
			builder.Structured("Encoded_Library_Name", test.name)
			builder.Structured("Encoded_Library_Version", test.version)
			builder.Structured("Encoded_Library_Date", test.date)
			report := Report{Streams: []Stream{builder.Snapshot(canonicalStreamPolicy{})}}
			for _, raw := range []bool{false, true} {
				text := RenderText([]Report{report})
				label := "Writing library"
				if raw {
					text = RenderTextWithOptions([]Report{report}, TextRenderOptions{Language: "raw"})
					label = "Encoded_Library/String"
				}
				if strings.Count(text, label) != 1 || !strings.Contains(strings.ReplaceAll(text, "\r\n", "\n"), ": "+test.want+"\n") {
					t.Errorf("%s = %q, want %q", label, text, test.want)
				}
			}
			if !strings.Contains(RenderJSON([]Report{report}), `"Encoded_Library":"`+test.raw+`"`) {
				t.Fatal("structured library lost its source spelling")
			}
		})
	}
}

func TestEncoderLibraryComponentsAfterPublicRebuild(t *testing.T) {
	builder := newCanonicalStreamBuilder(StreamAudio)
	encoderLibrary{raw: "reference libFLAC 1.3.2 20190804", name: "libFLAC", version: "1.3.2", date: "2019-08-04"}.fill(builder)
	report := Report{General: Stream{Kind: StreamGeneral}, Streams: []Stream{builder.Snapshot(canonicalStreamPolicy{})}}
	refreshCanonicalCompatibilitySnapshot(&report.Streams[0])
	attachCanonicalStore(&report)
	assertMatroskaTextRow(t, RenderTextWithOptions([]Report{report}, TextRenderOptions{Language: "raw"}), "Encoded_Library/String", "libFLAC 1.3.2 (2019-08-04)")
	report.Streams[0].JSON["Encoded_Library_Version"] = "2.0"
	rendered := []Report{report}
	assertMatroskaTextRow(t, RenderText(rendered), "Writing library", "libFLAC 2.0 (2019-08-04)")
	assertMatroskaTextRow(t, RenderTextWithOptions(rendered, TextRenderOptions{Language: "raw"}), "Encoded_Library/String", "libFLAC 2.0 (2019-08-04)")
	if !strings.Contains(RenderXML(rendered), "<Encoded_Library>reference libFLAC 1.3.2 20190804</Encoded_Library>") {
		t.Fatal("library source value lost during rebuild")
	}
}

func TestProgramStreamEncoderFollowsDVDReference(t *testing.T) {
	video := append([]byte{0, 0, 1, 0xb3}, makeMPEG2SequenceHeaderWithoutCustomMatrices()...)
	video = append(video, "\x00\x00\x01\xb2encoded by TMPGEnc (ver. 7.2)"...)
	video = append(video, 0, 0, 1, 0, 0, 0x0f, 0xff, 0xf8, 0, 0, 1, 0xb7)
	pack := makeMPEGPSPackHeader(true, 20000)
	pack = append(pack, testMPEGPSPTS(0xe0, 90_000, video)...)
	pack = append(pack, testMPEGPSPTS(0xe0, 180_000, video)...)
	for _, test := range []struct{ name, want string }{
		{"generic.mpg", "encoded by TMPGEnc (ver. 7.2)"},
		{"VIDEO_TS/VTS_01_1.VOB", "TMPGEnc (ver. 7.2)"},
	} {
		path := filepath.Join(t.TempDir(), test.name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, pack, 0600); err != nil {
			t.Fatal(err)
		}
		report, err := AnalyzeFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := report.General.JSON["Encoded_Library"]; got != test.want || report.General.JSON["Encoded_Library_Name"] != "" {
			t.Errorf("%s: General library = %q, want %q without split fields", test.name, got, test.want)
		}
		if len(report.Streams) != 1 || report.Streams[0].JSON["Encoded_Library"] != "encoded by TMPGEnc (ver. 7.2)" || report.Streams[0].JSON["Encoded_Library_Version"] != "7.2" {
			t.Errorf("%s: Video library source or version lost", test.name)
		}
	}
}

func TestMatroskaEncoderTagProvenance(t *testing.T) {
	segment := buildMatroskaElement(mkvIDInfo, buildMatroskaElement(mkvIDMuxingApp, []byte("libmkv v1.23")))
	segment = append(segment, buildMatroskaVideoTrackWithUID(42)...)
	tags := buildMatroskaElement(mkvIDTag, buildMatroskaSimpleTag("ENCODER", "separate General vendor"))
	tags = append(tags, buildMatroskaEncoderTag(42, "x264 earlier tag", "")...)
	tags = append(tags, buildMatroskaEncoderTag(42, "custom track vendor", "track settings")...)
	tags = append(tags, buildMatroskaEncoderTag(99, "unrelated", "unrelated")...)
	segment = append(segment, buildMatroskaElement(mkvIDTags, tags)...)
	path := filepath.Join(t.TempDir(), "encoder.mkv")
	if err := os.WriteFile(path, append(buildMatroskaElement(mkvIDEBML, nil), buildMatroskaElement(mkvIDSegment, segment)...), 0600); err != nil {
		t.Fatal(err)
	}
	report, err := AnalyzeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	reports := []Report{report}
	json := RenderJSON(reports)
	for _, pair := range []string{
		`"Encoded_Library":"libmkv v1.23 / separate General vendor"`,
		`"Encoded_Library_Version":"1.23"`,
		`"Encoded_Library":"custom track vendor"`,
		`"Encoded_Library_Settings":"track settings"`,
	} {
		if strings.Count(json, pair) != 1 {
			t.Errorf("expected one %s in %s", pair, json)
		}
	}
	for _, rebuild := range []bool{false, true} {
		if rebuild {
			reports[0].General.Fields = append(reports[0].General.Fields, Field{Name: "Comment", Value: "public edit"})
		}
		raw := RenderTextWithOptions(reports, TextRenderOptions{Language: "raw"})
		general, video, _ := strings.Cut(raw, "\r\nVideo\r\n")
		assertMatroskaTextRow(t, general, "Encoded_Library/String", "libmkv 1.23 / separate General vendor")
		assertMatroskaTextRow(t, video, "Encoded_Library/String", "custom track vendor")
	}
}

func TestMatroskaWritingApplicationRawSource(t *testing.T) {
	report := Report{General: Stream{Kind: StreamGeneral}}
	replaceCanonicalSeedFill(&report.General, "Format", "Matroska", "Format", "Matroska")
	replaceCanonicalSeedFill(&report.General, "Encoded_Application", "mkvmerge v89.0", "Writing application", "mkvmerge v89.0")
	replaceCanonicalSeedFill(&report.General, "Encoded_Application_Name", "mkvmerge", "", "")
	replaceCanonicalSeedFill(&report.General, "Encoded_Application_Version", "89.0", "", "")
	refreshCanonicalCompatibilitySnapshot(&report.General)
	attachCanonicalStore(&report)
	raw := RenderTextWithOptions([]Report{report}, TextRenderOptions{Language: "raw"})
	if !strings.Contains(raw, ": mkvmerge v89.0\r\n") || !strings.Contains(RenderJSON([]Report{report}), `"Encoded_Application_Version":"89.0"`) {
		t.Fatalf("raw spelling and split version should coexist: %s", raw)
	}
}

func TestMP4VisualCompressorIsNotEncoderEvidence(t *testing.T) {
	entry := make([]byte, 86)
	entry[50] = byte(len("x264 Core"))
	copy(entry[51:], "x264 Core")
	result := parseVisualSampleEntry(entry, "avc1")
	if got := findField(result.Fields, "Writing library"); got != "" {
		t.Errorf("compressor produced a library: %q", got)
	}
}
