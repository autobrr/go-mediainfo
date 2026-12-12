package mediainfo

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMatroskaTheoraEncoderVendor(t *testing.T) {
	for _, test := range []struct {
		vendor, want string
	}{
		{"Xiph.Org libTheora I 20081020 3 2 1", "libTheora 3.2.1 (2008-10-20)"},
		{"unrecognized vendor", "unrecognized vendor"},
		{"Xiph.Org libVorbis-compatible Theora by Acme", "Xiph.Org libVorbis-compatible Theora by Acme"},
		{"Xiph.Org libVorbis I 20230230", "Xiph.Org libVorbis I 20230230"},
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

func TestMatroskaVorbisPrivateKeepsCompleteVendor(t *testing.T) {
	ident := append([]byte("\x01vorbis"), make([]byte, 23)...)
	comment := binary.LittleEndian.AppendUint32([]byte("\x03vorbis"), 3)
	comment = append(comment, "abc"...)
	private := append([]byte{2, byte(len(ident)), byte(len(comment))}, ident...)
	private = append(private, comment...)
	if got, ok := parseMatroskaVorbisPrivate(private); !ok || got.vendor != "abc" {
		t.Fatalf("vendor = %q, ok = %v", got.vendor, ok)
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
		{"café20250101", StreamAudio, "", "", ""},
		{"Vendor I 令和06年春季", StreamAudio, "Vendor", "令和06年春季", "令和06年春季"},
		{"Vendor I 20250308 édition", StreamAudio, "Vendor", "édition", "2025-03-08"},
		{"Acme I firmware", StreamAudio, "Acme", "firmware", ""},
		{"Acme I 20230230", StreamAudio, "Acme", "20230230", ""},
		{"Acme Opus 1.3 20240229", StreamAudio, "Acme Opus", "1.3", "2024-02-29"},
		{"Opaque vendor", StreamVideo, "", "", ""},
		{"Xiph.Org libVorbis I 20050304", StreamVideo, "", "", ""},
	} {
		got := vorbisEncoderLibrary(test.raw, test.kind)
		want := encoderLibrary{raw: test.raw, name: test.name, version: test.version, date: test.date}
		if test.kind == StreamVideo && test.raw == "Xiph.Org libVorbis I 20050304" {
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

func analyzeOggOpusVendorForTest(t *testing.T, vendor string) Report {
	t.Helper()
	head := make([]byte, 19)
	copy(head, "OpusHead")
	head[8], head[9] = 1, 2
	comment := binary.LittleEndian.AppendUint32([]byte("OpusTags"), uint32(len(vendor)))
	comment = binary.LittleEndian.AppendUint32(append(comment, vendor...), 0)
	data := append(buildOggPageForTest(7, 2, 0, head), buildOggPageForTest(7, 0, 0, comment)...)
	path := filepath.Join(t.TempDir(), "vendor.opus")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	report, err := AnalyzeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func TestOggOpusVendorRetainsSupportedComponents(t *testing.T) {
	const vendor = "Acme Opus 1.3 20240229"
	report := analyzeOggOpusVendorForTest(t, vendor)
	track := renderedJSONTrack(t, []Report{report}, StreamAudio)
	assertEncoderLibraryComponents(t, track, vendor, "Acme Opus", "1.3")
	if got := track["Encoded_Library_Date"]; got != "2024-02-29" {
		t.Fatalf("vendor date = %q", got)
	}
}

func TestOpaqueCodecLibrariesPreserveRecordedText(t *testing.T) {
	const vendor = "libopus 1.5.2"
	opus := analyzeOggOpusVendorForTest(t, vendor)
	divx := canonicalAVIVideoStream(&aviStream{writingLib: "DivX412"}, aviMainHeader{}, 0)
	for _, test := range []struct {
		report Report
		kind   StreamKind
		raw    string
	}{
		{opus, StreamAudio, vendor},
		{Report{General: Stream{Kind: StreamGeneral}, Streams: []Stream{divx}}, StreamVideo, "DivX412"},
	} {
		reports := []Report{test.report}
		assertEncoderLibraryComponents(t, renderedJSONTrack(t, reports, test.kind), test.raw, "", "")
		assertMatroskaTextRow(t, RenderText(reports), "Writing library", test.raw)
		assertMatroskaTextRow(t, RenderTextWithOptions(reports, TextRenderOptions{Language: "raw"}), "Encoded_Library/String", test.raw)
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
	path := writeMatroskaEncoderFixture(t, "libmkv v1.23",
		buildMatroskaElement(mkvIDTag, buildMatroskaSimpleTag("ENCODER", "separate General vendor")),
		buildMatroskaEncoderTag(42, "x264 earlier tag", ""),
		buildMatroskaEncoderTag(42, "custom track vendor", "track settings"),
		buildMatroskaEncoderTag(99, "unrelated", "unrelated"))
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
		general, video, _ := strings.Cut(strings.ReplaceAll(raw, "\r\n", "\n"), "\nVideo\n")
		assertMatroskaTextRow(t, general, "Encoded_Library/String", "libmkv 1.23 / separate General vendor")
		assertMatroskaTextRow(t, video, "Encoded_Library/String", "custom track vendor")
	}
}

func TestMatroskaWritingApplicationRawSource(t *testing.T) {
	const app = " mkvmerge v89.0  "
	segment := append(buildMatroskaElement(mkvIDInfo, buildMatroskaElement(mkvIDWritingApp, []byte(app))), buildMatroskaVideoTrackWithUID(42)...)
	path := filepath.Join(t.TempDir(), "application.mkv")
	file := append(buildMatroskaElement(mkvIDEBML, nil), buildMatroskaElement(mkvIDSegment, segment)...)
	if err := os.WriteFile(path, file, 0600); err != nil {
		t.Fatal(err)
	}
	report, err := AnalyzeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, rebuild := range []bool{false, true} {
		if rebuild {
			report.General.Fields = append(report.General.Fields, Field{Name: "Comment", Value: "public edit"})
		}
		raw := RenderTextWithOptions([]Report{report}, TextRenderOptions{Language: "raw"})
		assertMatroskaTextRow(t, raw, "Encoded_Application/String", app)
	}
	if got := RenderJSON([]Report{report}); !strings.Contains(got, `"Encoded_Application_Version":"89.0"`) {
		t.Fatalf("missing split application version: %s", got)
	}

	// Non-Matroska containers also read Encoded_Application directly in raw text
	// without a format check in the renderer.
	mp4General := Stream{Kind: StreamGeneral}
	replaceCanonicalSeedFill(&mp4General, "Format", "MPEG-4", "Format", "MPEG-4")
	replaceCanonicalSeedFill(&mp4General, "Encoded_Application", "DVDFab v12.0", "Writing application", "DVDFab v12.0")
	replaceCanonicalSeedFill(&mp4General, "Encoded_Application_Name", "DVDFab", "", "")
	replaceCanonicalSeedFill(&mp4General, "Encoded_Application_Version", "12.0", "", "")
	mp4Report := Report{General: mp4General}
	attachCanonicalStore(&mp4Report)
	assertMatroskaTextRow(t, RenderTextWithOptions([]Report{mp4Report}, TextRenderOptions{Language: "raw"}), "Encoded_Application/String", "DVDFab v12.0")
}

func writeMatroskaEncoderFixture(t *testing.T, muxingApp string, tags ...[]byte) string {
	t.Helper()
	segment := buildMatroskaElement(mkvIDInfo, buildMatroskaElement(mkvIDMuxingApp, []byte(muxingApp)))
	segment = append(segment, buildMatroskaVideoTrackWithUID(42)...)
	if len(tags) > 0 {
		segment = append(segment, buildMatroskaElement(mkvIDTags, slices.Concat(tags...))...)
	}
	path := filepath.Join(t.TempDir(), "encoder.mkv")
	if err := os.WriteFile(path, append(buildMatroskaElement(mkvIDEBML, nil), buildMatroskaElement(mkvIDSegment, segment)...), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func renderedJSONTrack(t *testing.T, reports []Report, kind StreamKind) map[string]any {
	t.Helper()
	var envelope struct {
		Media struct{ Track []map[string]any }
	}
	if err := json.Unmarshal([]byte(RenderJSON(reports)), &envelope); err != nil {
		t.Fatal(err)
	}
	for _, track := range envelope.Media.Track {
		if track["@type"] == string(kind) {
			return track
		}
	}
	t.Fatalf("missing %s track", kind)
	return nil
}

func renderedTextSection(text string, kind StreamKind) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	general, rest, _ := strings.Cut(text, "\nVideo\n")
	if kind == StreamGeneral {
		return general
	}
	return rest
}

func assertEncoderLibraryComponents(t *testing.T, track map[string]any, raw, name, version string) {
	t.Helper()
	for key, want := range map[string]string{"Encoded_Library": raw, "Encoded_Library_Name": name, "Encoded_Library_Version": version} {
		got, present := track[key]
		if want == "" && present || want != "" && got != want {
			t.Errorf("%s=%v (present %v), want %q", key, got, present, want)
		}
	}
}

func TestEncoderLibraryRebuildKeepsSourceComponents(t *testing.T) {
	analyzed := func(t *testing.T, encoder string) Report {
		report, err := AnalyzeFile(writeMatroskaEncoderFixture(t, "libmkv v1.23", buildMatroskaEncoderTag(42, encoder, "")))
		if err != nil {
			t.Fatal(err)
		}
		return report
	}
	built := func(t *testing.T, encoder string) Report {
		builder := newCanonicalStreamBuilder(StreamVideo)
		avcEncoderLibrary(encoder).fill(builder)
		report := Report{General: Stream{Kind: StreamGeneral}, Streams: []Stream{builder.Snapshot(canonicalStreamPolicy{})}}
		refreshCanonicalCompatibilitySnapshot(&report.Streams[0])
		attachCanonicalStore(&report)
		return report
	}
	for _, test := range []struct {
		name, encoder, componentName string
		report                       func(*testing.T, string) Report
	}{
		{"track tag generic name", "x264pro - Exporter", "", analyzed},
		{"track tag without parsed components", "x264 core 164 r3095", "", analyzed},
		{"generic AVC SEI identity", "x264pro - Exporter", "x264pro - Exporter", built},
	} {
		t.Run(test.name, func(t *testing.T) {
			reports := []Report{test.report(t, test.encoder)}
			public := func(stream Stream) Stream {
				return Stream{Kind: stream.Kind, Fields: stream.Fields, JSON: stream.JSON, JSONRaw: stream.JSONRaw}
			}
			detached := Report{Ref: reports[0].Ref, General: public(reports[0].General), Streams: []Stream{public(reports[0].Streams[0])}}
			assertEncoderLibraryComponents(t, renderedJSONTrack(t, []Report{detached}, StreamVideo), test.encoder, test.componentName, "")
			assertMatroskaTextRow(t, renderedTextSection(RenderText([]Report{detached}), StreamVideo), "Writing library", test.encoder)
			for _, rebuild := range []bool{false, true} {
				if rebuild {
					reports[0].General.Fields = append(reports[0].General.Fields, Field{Name: "Comment", Value: "unrelated edit"})
				}
				assertEncoderLibraryComponents(t, renderedJSONTrack(t, reports, StreamVideo), test.encoder, test.componentName, "")
				assertMatroskaTextRow(t, renderedTextSection(RenderText(reports), StreamVideo), "Writing library", test.encoder)
			}
			video := &reports[0].Streams[0]
			video.JSON["Encoded_Library_Name"] = "Edited"
			video.JSON["Encoded_Library_Version"] = "9"
			for range 2 {
				assertMatroskaTextRow(t, renderedTextSection(RenderText(reports), StreamVideo), "Writing library", "Edited 9")
				assertEncoderLibraryComponents(t, renderedJSONTrack(t, reports, StreamVideo), test.encoder, "Edited", "9")
			}
			delete(video.JSON, "Encoded_Library_Version")
			for range 2 {
				assertEncoderLibraryComponents(t, renderedJSONTrack(t, reports, StreamVideo), test.encoder, "Edited", "")
				assertMatroskaTextRow(t, renderedTextSection(RenderText(reports), StreamVideo), "Writing library", "Edited")
			}
		})
	}
}

func TestLegacyWritingLibraryRecognizesExactEncoderTokens(t *testing.T) {
	for _, test := range []struct{ value, encoded, name, version string }{
		{"x264pro - Exporter", "x264pro - Exporter", "", ""},
		{"x265pro - Exporter", "x265pro - Exporter", "", ""},
		{"x264 core 164 r3095 baf4ffe", "x264 - core 164 r3095 baf4ffe", "x264", "core 164 r3095 baf4ffe"},
		{"x265 3.5+1-f0c1022b6", "x265 - 3.5+1-f0c1022b6", "x265", "3.5+1-f0c1022b6"},
	} {
		reports := []Report{{General: Stream{Kind: StreamGeneral}, Streams: []Stream{{Kind: StreamVideo, Fields: []Field{{Name: "Writing library", Value: test.value}}}}}}
		assertMatroskaTextRow(t, renderedTextSection(RenderText(reports), StreamVideo), "Writing library", test.value)
		assertEncoderLibraryComponents(t, renderedJSONTrack(t, reports, StreamVideo), test.encoded, test.name, test.version)
	}
}

func TestMatroskaCompoundGeneralLibraryReconstruction(t *testing.T) {
	const raw = "libmkv v1.23 / DifferentTool 2.0"
	generalTag := buildMatroskaElement(mkvIDTag, append(buildMatroskaElement(mkvIDTagTargets, nil), buildMatroskaSimpleTag("ENCODER", "DifferentTool 2.0")...))
	path := writeMatroskaEncoderFixture(t, "libmkv v1.23", generalTag)
	for _, test := range []struct {
		name, display, raw, version string
		edit                        func(*Report)
	}{
		{"pristine", "libmkv 1.23 / DifferentTool 2.0", raw, "1.23", func(*Report) {}},
		{"unrelated edit", "libmkv 1.23 / DifferentTool 2.0", raw, "1.23", func(report *Report) {
			report.General.Fields = append(report.General.Fields, Field{Name: "Comment", Value: "unrelated edit"})
		}},
		{"exported only", "libmkv 1.23 / DifferentTool 2.0", raw, "1.23", func(report *Report) {
			general := report.General
			*report = Report{Ref: report.Ref, General: Stream{Kind: general.Kind, Fields: general.Fields, JSON: general.JSON, JSONRaw: general.JSONRaw}, Streams: report.Streams}
		}},
		{"version edit", "libmkv 2.0 / DifferentTool 2.0", raw, "2.0", func(report *Report) {
			report.General.JSON["Encoded_Library_Version"] = "2.0"
		}},
		{"display edit", "Custom display", "Custom display", "", func(report *Report) {
			report.General.Fields = setFieldValue(report.General.Fields, "Writing library", "Custom display")
		}},
		{"raw edit", "libmkv 1.23", "libmkv v1.23", "1.23", func(report *Report) {
			report.General.JSON["Encoded_Library"] = "libmkv v1.23"
		}},
		{"version deleted", "libmkv / DifferentTool 2.0", raw, "", func(report *Report) {
			delete(report.General.JSON, "Encoded_Library_Version")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			report, err := AnalyzeFile(path)
			if err != nil {
				t.Fatal(err)
			}
			test.edit(&report)
			reports := []Report{report}
			for range 2 {
				assertMatroskaTextRow(t, renderedTextSection(RenderTextWithOptions(reports, TextRenderOptions{Language: "raw"}), StreamGeneral), "Encoded_Library/String", test.display)
				assertMatroskaTextRow(t, renderedTextSection(RenderText(reports), StreamGeneral), "Writing library", test.display)
				general := renderedJSONTrack(t, reports, StreamGeneral)
				version, present := general["Encoded_Library_Version"]
				if general["Encoded_Library"] != test.raw || present != (test.version != "") || present && version != test.version {
					t.Errorf("General JSON = %v %v, want %q %q", general["Encoded_Library"], version, test.raw, test.version)
				}
			}
		})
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

func TestMatroskaReadsLateEncoderTagsInSegmentOrder(t *testing.T) {
	const uid = 42
	entry := slices.Concat(
		buildMatroskaElement(mkvIDTrackType, []byte{2}),
		buildMatroskaElement(mkvIDTrackNumber, []byte{1}),
		buildMatroskaElement(mkvIDTrackUID, []byte{uid}),
		buildMatroskaElement(mkvIDTrackLanguage, []byte("eng")),
		buildMatroskaElement(mkvIDCodecID, []byte("A_OPUS")),
	)
	info := buildMatroskaElement(mkvIDInfo, slices.Concat(
		buildMatroskaElement(mkvIDTimecodeScale, encodeMatroskaUint(1_000_000)),
		buildMatroskaElement(mkvIDWritingApp, []byte("mkvmerge v82.0.0")),
	))
	headTags := buildMatroskaElement(mkvIDTags, slices.Concat(
		buildMatroskaTagForStats(uid),
		buildMatroskaGeneralEncoderTag("GeneralTool", ""),
	))
	head := slices.Concat(info, buildMatroskaElement(mkvIDTracks, buildMatroskaElement(mkvIDTrackEntry, entry)), headTags)
	earlyTrack := buildMatroskaElement(mkvIDTags, buildMatroskaEncoderTag(uid, "EarlyTool", "early-settings"))
	nestedTags := buildMatroskaElement(mkvIDTags, buildMatroskaEncoderTag(uid, "NestedTool", "nested-settings"))
	nested := buildMatroskaElement(0xEC, nestedTags)
	for _, gap := range []int64{17 << 20, 33 << 20} {
		tail := buildMatroskaElement(mkvIDTags, buildMatroskaEncoderTag(uid, "", "opus-settings"))
		beforeGap := head
		wantLibrary := "Lavf60.3.100" // encoder recorded by the earlier stats tag
		if gap == 17<<20 {
			beforeGap = slices.Concat(head, earlyTrack)
			tail = buildMatroskaElement(mkvIDTags, slices.Concat(
				buildMatroskaGeneralEncoderTag("LateGeneral", "general-settings"),
				buildMatroskaEncoderTag(uid, "LateTool", "opus-settings"),
			))
			wantLibrary = "LateTool"
		}
		tail = append(tail, nested...)
		voidHeader := append(buildMatroskaID(0xEC), buildMatroskaSize(uint64(gap))...)
		size := uint64(len(beforeGap)+len(voidHeader)+len(tail)) + uint64(gap)
		start := slices.Concat(buildMatroskaElement(mkvIDEBML, nil), buildMatroskaID(mkvIDSegment), buildMatroskaSize(size), beforeGap, voidHeader)
		path := filepath.Join(t.TempDir(), "late-opus-settings.mkv")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(start); err != nil {
			f.Close()
			t.Fatal(err)
		}
		_, err = f.WriteAt(tail, int64(len(start))+gap)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		report, err := AnalyzeFile(path)
		if err != nil {
			t.Fatal(err)
		}
		track := renderedJSONTrack(t, []Report{report}, StreamAudio)
		if got := track["Encoded_Library_Settings"]; got != "opus-settings" {
			t.Errorf("gap %d: settings = %v, want opus-settings", gap, got)
		}
		if got := track["Encoded_Library"]; got != wantLibrary {
			t.Errorf("gap %d: library = %v, want %v", gap, got, wantLibrary)
		}
		if gap == 17<<20 {
			general := renderedJSONTrack(t, []Report{report}, StreamGeneral)
			if general["Encoded_Library"] != "LateGeneral" || general["Encoded_Library_Settings"] != "general-settings" {
				t.Errorf("late General tags missing: %v", general)
			}
		}
	}
}

func TestFragmentedMP4AVCEncoderUsesTrackSample(t *testing.T) {
	var cfg, movie, defaults bytes.Buffer
	writeMP4Box(&cfg, "avcC", []byte{1, 66, 0, 30, 255, 224, 0})
	for id := uint32(1); id <= 2; id++ {
		var track bytes.Buffer
		header := make([]byte, 36)
		binary.BigEndian.PutUint32(header[12:], id)
		writeMP4Box(&track, "tkhd", header)
		track.Write(buildTrackWithStsd("vide", "avc1", cfg.Bytes()))
		writeMP4Box(&movie, "trak", track.Bytes())
		trex := make([]byte, 24)
		binary.BigEndian.PutUint32(trex[4:], id)
		binary.BigEndian.PutUint32(trex[8:], 1)
		writeMP4Box(&defaults, "trex", trex)
	}
	writeMP4Box(&movie, "mvex", defaults.Bytes())

	sample := func(text string) []byte {
		payload := append(append(slices.Clone(x264SEIUUIDHigh[:]), make([]byte, 8)...), text...)
		nal := append(append([]byte{0x06, 0x05, byte(len(payload))}, payload...), 0x80)
		return append(binary.BigEndian.AppendUint32(nil, uint32(len(nal))), nal...)
	}
	first, second := sample("OtherTool"), sample("x264 - core 165 - options: cabac=1")
	fragment := func(dataOffset uint32) []byte {
		var out bytes.Buffer
		for i, size := range []int{len(first), len(second)} {
			var track bytes.Buffer
			// The second track's implicit base follows the first track's data.
			tfhd := binary.BigEndian.AppendUint32(nil, 0)
			tfhd = binary.BigEndian.AppendUint32(tfhd, uint32(i+1))
			writeMP4Box(&track, "tfhd", tfhd)
			flags := uint32(0x200)
			if i == 0 {
				flags |= 1
			}
			run := binary.BigEndian.AppendUint32(nil, flags)
			run = binary.BigEndian.AppendUint32(run, 1)
			if i == 0 {
				run = binary.BigEndian.AppendUint32(run, dataOffset)
			}
			run = binary.BigEndian.AppendUint32(run, uint32(size))
			writeMP4Box(&track, "trun", run)
			writeMP4Box(&out, "traf", track.Bytes())
		}
		return out.Bytes()
	}
	for _, dataBox := range []string{"mdat", "free"} {
		var file bytes.Buffer
		writeMP4Box(&file, "ftyp", []byte("isom"))
		writeMP4Box(&file, "moov", movie.Bytes())
		writeMP4Box(&file, "moof", fragment(uint32(len(fragment(0))+16)))
		writeMP4Box(&file, dataBox, append(slices.Clone(first), second...))
		path := filepath.Join(t.TempDir(), dataBox+".mp4")
		if err := os.WriteFile(path, file.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		report, err := AnalyzeFile(path)
		if err != nil || len(report.Streams) != 2 {
			t.Fatalf("%s: analysis failed: %v", dataBox, err)
		}
		for i, stream := range report.Streams {
			var want, settings string
			if dataBox == "mdat" {
				want = "OtherTool"
				if i == 1 {
					want, settings = "x264 - core 165", "cabac=1"
				}
			}
			gotLibrary, _ := canonicalSeedValue(stream, "Encoded_Library")
			gotSettings, _ := canonicalSeedValue(stream, "Encoded_Library_Settings")
			if gotLibrary != want || gotSettings != settings {
				t.Errorf("%s track %d: library/settings = %q / %q, want %q / %q", dataBox, i+1, gotLibrary, gotSettings, want, settings)
			}
		}
	}
}

func TestMPEGTSAVCEncoderStaysOnSourcePID(t *testing.T) {
	const pmtPID, plainPID, x264PID = 0x1000, 0x0100, 0x0101
	sei := func(text string) []byte {
		payload := append(append(x264SEIUUIDHigh[:], make([]byte, 8)...), text+"\x00"...)
		return append(append([]byte{0, 0, 1, 0x06, 0x05, byte(len(payload))}, payload...), 0x80)
	}
	pes := func(nals ...[]byte) []byte {
		return slices.Concat(append([][]byte{{0, 0, 1, 0xE0, 0, 0, 0x80, 0, 0}}, nals...)...)
	}
	pmt := []byte{0x02, 0, 0, 0, 0x01, 0xC1, 0, 0, 0xE0 | plainPID>>8, plainPID & 0xFF, 0xF0, 0}
	for _, pid := range []uint16{plainPID, x264PID} {
		pmt = append(pmt, 0x1B, byte(0xE0|pid>>8), byte(pid), 0xF0, 0)
	}
	pmt = append(pmt, 0, 0, 0, 0)
	pmt[1], pmt[2] = 0xB0, byte(len(pmt)-3)
	slice := []byte{0, 0, 1, 0x65, 0x88, 0x84}
	data := slices.Concat(
		tsPacket(0, true, buildPATSection(pmtPID)),
		tsPacket(pmtPID, true, append([]byte{0}, pmt...)),
		tsPacket(plainPID, true, pes(slice)),
		tsPacket(0x1FFF, false, []byte("x264 - core 1 r1 - options: cabac=1 bitrate=9000\x00")),
		tsPacket(x264PID, true, pes(sei("GenericTool"), slice)),
		tsPacket(x264PID, true, pes(sei("x264 - core 164 r3108 - H.264/MPEG-4 AVC codec - options: cabac=1 bitrate=5000"), slice)),
		tsPacket(plainPID, true, pes(slice)),
		tsPacket(x264PID, true, pes(slice)),
	)
	path := filepath.Join(t.TempDir(), "avc.ts")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	report, err := AnalyzeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Media struct{ Track []map[string]any }
	}
	if err := json.Unmarshal([]byte(RenderJSON([]Report{report})), &envelope); err != nil {
		t.Fatal(err)
	}
	videos := map[any]map[string]any{}
	for _, track := range envelope.Media.Track {
		if track["@type"] == string(StreamVideo) {
			videos[track["ID"]] = track
		}
	}
	want := map[string]map[string]any{
		"256": {},
		"257": {"Encoded_Library": "x264 - core 164 r3108", "Encoded_Library_Name": "x264", "Encoded_Library_Version": "core 164 r3108", "Encoded_Library_Settings": "cabac=1 / bitrate=5000", "BitRate_Nominal": "5000000"},
	}
	if len(videos) != len(want) {
		t.Fatalf("video tracks = %v", videos)
	}
	for id, fields := range want {
		track := videos[id]
		for _, key := range []string{"Encoded_Library", "Encoded_Library_Name", "Encoded_Library_Version", "Encoded_Library_Settings", "BitRate_Nominal"} {
			got, present := track[key]
			if wantValue, ok := fields[key]; ok != present || ok && got != wantValue {
				t.Errorf("PID %s %s = %v (present %v), want %v", id, key, got, present, wantValue)
			}
		}
	}
}

func TestMPEGTSEncoderInTailSurvivesHeadFreeze(t *testing.T) {
	const pmtPID, videoPID = 0x1000, 0x0100
	pmt := []byte{0, 0x02, 0xB0, 18, 0, 1, 0xC1, 0, 0, 0xE1, 0, 0xF0, 0, 0x02, 0xE1, 0, 0xF0, 0, 0, 0, 0, 0}
	pes := func(payload []byte) []byte {
		header := []byte{0, 0, 1, 0xE0, 0, byte(len(payload) + 3), 0x80, 0, 0}
		return tsPacket(videoPID, true, append(header, payload...))
	}
	seq := append([]byte{0, 0, 1, 0xB3}, makeMPEG2SequenceHeaderWithoutCustomMatrices()...)
	seq = append(seq, 0, 0, 1, 0xB7)
	head := slices.Concat(tsPacket(0, true, buildPATSection(pmtPID)), tsPacket(pmtPID, true, pmt), pes(seq))
	const library = "encoded by TMPGEnc (ver. 7.2)"
	userData := append([]byte{0, 0, 1, 0xB2}, library...)
	tail := pes(append(userData, 0, 0, 1, 0xB7))
	path := filepath.Join(t.TempDir(), "late-encoder.ts")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(head); err != nil {
		f.Close()
		t.Fatal(err)
	}
	// Place the PES beyond the head scan but inside the tail window.
	tailOffset := int64((85 << 20) / 188 * 188)
	_, err = f.WriteAt(tail, tailOffset)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	report, err := AnalyzeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	assertEncoderLibraryComponents(t, renderedJSONTrack(t, []Report{report}, StreamVideo), library, "TMPGEnc", "7.2")
}
