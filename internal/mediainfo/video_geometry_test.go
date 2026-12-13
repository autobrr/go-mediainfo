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

func TestDisplayAspectRatioNamedIntervalsAndBoundaries(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"0", ""},
		{"-1.500", ""},
		{"abc", ""},
		{"0.539", "0.539"},
		{"0.540", "9:16"},
		{"0.563", "9:16"},
		{"0.579", "9:16"},
		{"0.580", "0.580"},
		{"1.229", "1.229"},
		{"1.230", "5:4"},
		{"1.269", "5:4"},
		{"1.270", "1.270"},
		{"1.299", "1.299"},
		{"1.300", "4:3"},
		{"1.313", "4:3"},
		{"1.369", "4:3"},
		{"1.370", "1.370"},
		{"1.449", "1.449"},
		{"1.450", "3:2"},
		{"1.549", "3:2"},
		{"1.550", "16:10"},
		{"1.649", "16:10"},
		{"1.650", "5:3"},
		{"1.699", "5:3"},
		{"1.700", "1.700"},
		{"1.739", "1.739"},
		{"1.740", "16:9"},
		{"1.742", "16:9"},
		{"1.743", "16:9"},
		{"1.777", "16:9"},
		{"1.819", "16:9"},
		{"1.820", "1.85:1"},
		{"1.853", "1.85:1"},
		{"1.879", "1.85:1"},
		{"1.880", "1.880"},
		{"2.149", "2.149"},
		{"2.150", "2.2:1"},
		{"2.195", "2.2:1"},
		{"2.197", "2.2:1"},
		{"2.219", "2.2:1"},
		{"2.220", "2.220"},
		{"2.229", "2.229"},
		{"2.230", "2.25:1"},
		{"2.299", "2.25:1"},
		{"2.300", "2.35:1"},
		{"2.369", "2.35:1"},
		{"2.370", "2.39:1"},
		{"2.395", "2.39:1"},
		{"2.400", "2.39:1"},
		{"2.449", "2.39:1"},
		{"2.450", "2.450"},
		{"1.200", "1.200"},
	}
	for _, tc := range cases {
		if got := formatDisplayAspectRatioString(tc.in); got != tc.want {
			t.Errorf("formatDisplayAspectRatioString(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestDisplayAspectRatioOriginalProjectionAllRenderersAndLegacy(t *testing.T) {
	cases := []struct {
		name        string
		container   string
		dar         string
		origDAR     string
		wantDisplay string
		wantOrig    string
	}{
		{"C007228_equal_16_9", "Matroska", "1.742", "1.743", "16:9", "16:9"},
		{"C629648_equal_2_2_1", "Matroska", "2.195", "2.197", "2.2:1", "2.2:1"},
		{"C608222_mp4_equal_16_9", "MPEG-4", "1.777", "1.778", "16:9", "16:9"},
		{"distinct_named_and_decimal", "Matroska", "1.313", "1.853", "4:3", "1.85:1"},
		{"adopted_2_39_1_range", "Matroska", "2.400", "1.200", "2.39:1", "1.200"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := newCanonicalStreamBuilder(StreamVideo)
			b.Fill("Format", "AVC", "Format", "AVC")
			b.Fill("Width", "1920", "Width", "1 920 pixels")
			b.Fill("Height", "1080", "Height", "1 080 pixels")
			b.Structured("PixelAspectRatio", "1.000")
			b.Fill("DisplayAspectRatio", tc.dar, "Display aspect ratio", tc.dar)
			b.Structured("DisplayAspectRatio_Original", tc.origDAR)
			report := Report{
				General: Stream{Kind: StreamGeneral, Fields: []Field{{Name: "Format", Value: tc.container}}},
				Streams: []Stream{b.Snapshot(canonicalStreamPolicy{})},
			}
			attachCanonicalStore(&report)

			checkAll := func(label string, r Report) {
				t.Helper()
				friendly := normalizeText(RenderText([]Report{r}))
				wantPrimary := padRight("Display aspect ratio", textLabelWidth) + ": " + tc.wantDisplay + "\n"
				wantOriginal := padRight("Original display aspect ratio", textLabelWidth) + ": " + tc.wantOrig + "\n"
				assertRowOrder(t, friendly, wantPrimary, wantOriginal)
				if strings.Count(friendly, padRight("Display aspect ratio", textLabelWidth)+": ") != 1 {
					t.Fatalf("%s: duplicate Display aspect ratio row:\n%s", label, friendly)
				}
				if strings.Count(friendly, padRight("Original display aspect ratio", textLabelWidth)+": ") != 1 {
					t.Fatalf("%s: duplicate Original display aspect ratio row:\n%s", label, friendly)
				}
				raw := normalizeText(RenderTextWithOptions([]Report{r}, TextRenderOptions{Language: "raw"}))
				wantRawPrimary := padRawTextLabel("DisplayAspectRatio/String", 33) + ": " + tc.wantDisplay + "\n"
				wantRawOriginal := padRawTextLabel("DisplayAspectRatio_Original/Stri", 33) + ": " + tc.wantOrig + "\n"
				assertRowOrder(t, raw, wantRawPrimary, wantRawOriginal)
				if strings.Count(raw, "DisplayAspectRatio_Original/Stri") != 1 {
					t.Fatalf("%s: duplicate raw Original DAR:\n%s", label, raw)
				}
				csv := RenderCSV([]Report{r})
				if !strings.Contains(csv, "Display aspect ratio,"+tc.wantDisplay+"\n") || !strings.Contains(csv, "Original display aspect ratio,"+tc.wantOrig+"\n") {
					t.Fatalf("%s: CSV missing named DAR rows:\n%s", label, csv)
				}
				html := RenderHTML([]Report{r})
				if !strings.Contains(html, "<td>Display aspect ratio</td><td>"+tc.wantDisplay+"</td>") || !strings.Contains(html, "<td>Original display aspect ratio</td><td>"+tc.wantOrig+"</td>") {
					t.Fatalf("%s: HTML missing named DAR rows:\n%s", label, html)
				}
				jsonOut := RenderJSON([]Report{r})
				if !strings.Contains(jsonOut, `"DisplayAspectRatio":"`+tc.dar+`"`) || !strings.Contains(jsonOut, `"DisplayAspectRatio_Original":"`+tc.origDAR+`"`) {
					t.Fatalf("%s: JSON numeric DAR changed:\n%s", label, jsonOut)
				}
				xmlOut := RenderXML([]Report{r})
				if !strings.Contains(xmlOut, "<DisplayAspectRatio>"+tc.dar+"</DisplayAspectRatio>") || !strings.Contains(xmlOut, "<DisplayAspectRatio_Original>"+tc.origDAR+"</DisplayAspectRatio_Original>") {
					t.Fatalf("%s: XML numeric DAR changed:\n%s", label, xmlOut)
				}
			}

			checkAll("canonical", report)
			// Mutate an unrelated field to trigger legacy/public Report rebuild.
			mutated := report
			mutated.Streams = append([]Stream(nil), report.Streams...)
			mutated.Streams[0].Fields = append(append([]Field(nil), report.Streams[0].Fields...), Field{Name: "Title", Value: "Edited"})
			checkAll("legacy-rebuild", mutated)
		})
	}
}

// assertVideoPAR requires one primary PAR row directly before DAR in every
// row-based format, or no PAR row when want is empty.
func assertVideoPAR(t *testing.T, label string, r Report, want string) {
	t.Helper()
	const next = "Display aspect ratio"
	for _, f := range []struct{ name, out, label, row string }{
		{"friendly", normalizeText(RenderText([]Report{r})), "Pixel aspect ratio", padRight("Pixel aspect ratio", textLabelWidth) + ": " + want + "\n" + next},
		{"raw", normalizeText(RenderTextWithOptions([]Report{r}, TextRenderOptions{Language: "raw"})), "\nPixelAspectRatio", "\n" + padRawTextLabel("PixelAspectRatio", 33) + ": " + want + "\nDisplayAspectRatio/String"},
		{"csv", normalizeText(RenderCSV([]Report{r})), "Pixel aspect ratio", "Pixel aspect ratio," + want + "\n" + next},
		{"html", normalizeText(RenderHTML([]Report{r})), "Pixel aspect ratio", "<tr><td>Pixel aspect ratio</td><td>" + want + "</td></tr><tr><td>" + next},
	} {
		count := strings.Count(strings.ToLower(f.out), strings.ToLower(f.label))
		if want == "" && count != 0 || want != "" && (count != 1 || !strings.Contains(f.out, f.row)) {
			t.Errorf("%s %s: want PAR %q once before DAR:\n%s", label, f.name, want, f.out)
		}
	}
}

func TestVideoPixelAspectRatioVisible(t *testing.T) {
	for _, container := range []string{"Matroska", "MPEG-4", "DVD Video"} {
		for _, par := range []string{"1.000", "0.999", "1.002", "1.067", ""} {
			b := newCanonicalStreamBuilder(StreamVideo)
			if par != "" {
				b.Structured("PixelAspectRatio", par)
			}
			b.Structured("PixelAspectRatio_Original", "1.250")
			b.Fill("DisplayAspectRatio", "2.195", "Display aspect ratio", "2.2:1")
			image := newCanonicalStreamBuilder(StreamImage)
			image.Structured("PixelAspectRatio", "1.000")
			report := Report{
				General: Stream{Kind: StreamGeneral, Fields: []Field{{Name: "Format", Value: container}}},
				Streams: []Stream{b.Snapshot(canonicalStreamPolicy{}), image.Snapshot(canonicalStreamPolicy{})},
			}
			attachCanonicalStore(&report)
			assertVideoPAR(t, container+" canonical", report, par)
			report.Streams = slices.Clone(report.Streams)
			report.Streams[0].Fields = append(slices.Clone(report.Streams[0].Fields), Field{Name: "Title", Value: "Edited"})
			assertVideoPAR(t, container+" rebuild", report, par)
		}
	}
}

func TestAVIVideoUsesSharedNamedDAR(t *testing.T) {
	cases := []struct {
		name      string
		w, h      uint32
		wantDAR   string
		wantLabel string
	}{
		{"4_3_witness", 640, 480, "1.333", "4:3"},
		{"near_16_9_witness", 853, 480, "1.777", "16:9"},
		{"unnamed_decimal", 600, 500, "1.200", "1.200"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := &aviStream{index: 0, kind: StreamVideo, compression: "XVID", width: tc.w, height: tc.h, scale: 1, rate: 25, length: 25, bytes: 100000}
			stream := canonicalAVIVideoStream(st, aviMainHeader{microSecPerFrame: 40000}, 120000)
			report := Report{
				General: Stream{Kind: StreamGeneral, Fields: []Field{{Name: "Format", Value: "AVI"}}},
				Streams: []Stream{stream},
			}
			attachCanonicalStore(&report)

			friendly := normalizeText(RenderText([]Report{report}))
			raw := normalizeText(RenderTextWithOptions([]Report{report}, TextRenderOptions{Language: "raw"}))
			assertVideoPAR(t, tc.name, report, "1.000")
			if !strings.Contains(friendly, padRight("Display aspect ratio", textLabelWidth)+": "+tc.wantLabel+"\n") {
				t.Errorf("friendly missing DAR %q:\n%s", tc.wantLabel, friendly)
			}
			if !strings.Contains(raw, padRawTextLabel("DisplayAspectRatio/String", 33)+": "+tc.wantLabel+"\n") {
				t.Errorf("raw missing DAR %q:\n%s", tc.wantLabel, raw)
			}
			jsonOut := RenderJSON([]Report{report})
			if !strings.Contains(jsonOut, `"PixelAspectRatio":"1.000"`) || !strings.Contains(jsonOut, `"DisplayAspectRatio":"`+tc.wantDAR+`"`) {
				t.Errorf("JSON missing numeric PAR/DAR:\n%s", jsonOut)
			}
			xmlOut := RenderXML([]Report{report})
			if !strings.Contains(xmlOut, "<PixelAspectRatio>1.000</PixelAspectRatio>") || !strings.Contains(xmlOut, "<DisplayAspectRatio>"+tc.wantDAR+"</DisplayAspectRatio>") {
				t.Errorf("XML missing numeric PAR/DAR:\n%s", xmlOut)
			}
		})
	}

	// An explicit legacy row and its JSON value produce one row.
	legacy := Report{
		General: Stream{Kind: StreamGeneral, Fields: []Field{{Name: "Format", Value: "AVI"}}},
		Streams: []Stream{{
			Kind: StreamVideo,
			Fields: []Field{
				{Name: "Format", Value: "MPEG-4 Visual"},
				{Name: "Width", Value: "640 pixels"},
				{Name: "Height", Value: "480 pixels"},
				{Name: "Pixel aspect ratio", Value: "1.000"},
				{Name: "Display aspect ratio", Value: "1.333"},
			},
			JSON: map[string]string{"PixelAspectRatio": "1.000", "DisplayAspectRatio": "1.333"},
		}},
	}
	assertVideoPAR(t, "legacy", legacy, "1.000")
	if !strings.Contains(RenderJSON([]Report{legacy}), `"PixelAspectRatio":"1.000"`) {
		t.Fatalf("legacy JSON dropped PixelAspectRatio")
	}
}

func TestOggTheoraIntegratedOutputContractIssue60(t *testing.T) {
	// C000232-like facts: 400x300, 30 FPS, selected bitrate 473683 vs nominal 512000 -> density 0.132 (not 0.142).
	stream := canonicalOggVideoStream(&oggLogicalStream{
		serial:         12345,
		format:         "Theora",
		width:          400,
		height:         300,
		pixelAspectNum: 1,
		pixelAspectDen: 1,
		frameRateNum:   30,
		frameRateDen:   1,
		derivedBitRate: 473683,
		nominalBitRate: 512000,
		payloadBytes:   592104,
		vendor:         "Xiph.Org libTheora I 20090822 3 2 1",
	}, 10.0, 300)
	report := Report{
		General: Stream{Kind: StreamGeneral, Fields: []Field{{Name: "Format", Value: "Ogg"}, {Name: "Frame rate", Value: "30.000 FPS"}}},
		Streams: []Stream{stream},
	}
	attachCanonicalStore(&report)

	verify := func(label string, r Report) {
		t.Helper()
		friendly := normalizeText(RenderText([]Report{r}))
		_, videoText, ok := strings.Cut(friendly, "\nVideo\n")
		if !ok {
			t.Fatalf("%s: missing Video section:\n%s", label, friendly)
		}
		for _, want := range []string{
			padRight("Display aspect ratio", textLabelWidth) + ": 4:3\n",
			padRight("Frame rate", textLabelWidth) + ": 30.000 FPS\n",
			padRight("Bits/(Pixel*Frame)", textLabelWidth) + ": 0.132\n",
		} {
			if !strings.Contains(videoText, want) {
				t.Errorf("%s friendly Video missing %q:\n%s", label, want, videoText)
			}
		}
		for _, forbidden := range []string{
			"PixelAspectRatio",
			"FrameRate_Num", "FrameRate_Den", "FrameCount",
			"Encoded_Library_Name", "Encoded_Library_Version", "Encoded_Library_Date",
		} {
			if strings.Contains(videoText, forbidden) {
				t.Errorf("%s friendly Video leaked %q:\n%s", label, forbidden, videoText)
			}
		}
		raw := normalizeText(RenderTextWithOptions([]Report{r}, TextRenderOptions{Language: "raw"}))
		_, rawVideo, _ := strings.Cut(raw, "\nVideo\n")
		for _, want := range []string{
			padRawTextLabel("DisplayAspectRatio/String", 33) + ": 4:3\n",
			padRawTextLabel("FrameRate/String", 33) + ": 30.000 fps\n",
			padRawTextLabel("Bits-(Pixel*Frame)", 33) + ": 0.132\n",
		} {
			if !strings.Contains(rawVideo, want) {
				t.Errorf("%s raw Video missing %q:\n%s", label, want, rawVideo)
			}
		}
		assertVideoPAR(t, label, r, "1.000")
		csv := RenderCSV([]Report{r})
		if !strings.Contains(csv, "Display aspect ratio,4:3\n") || !strings.Contains(csv, "Bits/(Pixel*Frame),0.132\n") {
			t.Errorf("%s CSV missing DAR or density:\n%s", label, csv)
		}
		if strings.Contains(csv, "PixelAspectRatio") || strings.Contains(csv, "FrameRate_Num") {
			t.Errorf("%s CSV leaked hidden field:\n%s", label, csv)
		}
		html := RenderHTML([]Report{r})
		if !strings.Contains(html, "<td>Display aspect ratio</td><td>4:3</td>") || !strings.Contains(html, "<td>Bits/(Pixel*Frame)</td><td>0.132</td>") {
			t.Errorf("%s HTML missing DAR or density:\n%s", label, html)
		}
		if strings.Contains(html, "PixelAspectRatio") || strings.Contains(html, "FrameRate_Num") {
			t.Errorf("%s HTML leaked hidden field:\n%s", label, html)
		}
		jsonOut := RenderJSON([]Report{r})
		var parsed struct {
			Media struct {
				Track []map[string]any `json:"track"`
			} `json:"media"`
		}
		if err := json.Unmarshal([]byte(jsonOut), &parsed); err != nil {
			t.Fatalf("%s invalid JSON: %v", label, err)
		}
		vTrack := parsed.Media.Track[1]
		for k, want := range map[string]string{
			"BitRate": "473683", "BitRate_Nominal": "512000",
			"PixelAspectRatio": "1.000", "DisplayAspectRatio": "1.333",
			"FrameRate": "30.000", "FrameRate_Num": "30", "FrameRate_Den": "1",
			"FrameCount": "300", "Encoded_Library_Name": "libTheora",
			"Encoded_Library_Version": "3.2.1", "Encoded_Library_Date": "2009-08-22",
		} {
			if got, _ := vTrack[k].(string); got != want {
				t.Errorf("%s JSON %s = %q, want %q", label, k, got, want)
			}
		}
		for _, absent := range []string{"Sampled_Width", "Sampled_Height"} {
			if _, ok := vTrack[absent]; ok {
				t.Errorf("%s JSON unexpectedly synthesized %s", label, absent)
			}
		}
		xmlOut := RenderXML([]Report{r})
		if !strings.Contains(xmlOut, "<PixelAspectRatio>1.000</PixelAspectRatio>") || !strings.Contains(xmlOut, "<DisplayAspectRatio>1.333</DisplayAspectRatio>") {
			t.Errorf("%s XML missing structured geometry:\n%s", label, xmlOut)
		}
	}

	verify("canonical", report)
	mutated := report
	mutated.Streams = append([]Stream(nil), report.Streams...)
	mutated.Streams[0].Fields = append(append([]Field(nil), report.Streams[0].Fields...), Field{Name: "Title", Value: "Edited"})
	verify("legacy-rebuild", mutated)

	// A scalar edit refreshes its unchanged row and the density row in every row output.
	const rate, bitRate = "30.000 FPS", "474 kb/s"
	for _, tc := range []struct {
		name, rate, bitRate, density string
		mutate                       func(*Stream)
	}{
		{"width_json", rate, bitRate, "0.066", func(s *Stream) { s.JSON["Width"] = "800" }},
		{"width_raw", rate, bitRate, "0.066", func(s *Stream) { s.JSONRaw = map[string]string{"Width": "800"} }},
		{"height_row", rate, bitRate, "0.066", func(s *Stream) { s.Fields = setFieldValue(s.Fields, "Height", "600 pixels") }},
		{"bitrate_json", rate, "947 kb/s", "0.263", func(s *Stream) { s.JSON["BitRate"] = "947366" }},
		{"bitrate_raw", rate, "947 kb/s", "0.263", func(s *Stream) { s.JSONRaw = map[string]string{"BitRate": "947366"} }},
		{"rate_json", "60.000 FPS", bitRate, "0.066", func(s *Stream) { s.JSON["FrameRate"] = "60.000" }},
		{"rate_raw", "60.000 FPS", bitRate, "0.066", func(s *Stream) { s.JSONRaw = map[string]string{"FrameRate": `"60.000"`} }},
		{"rate_fraction", "23.976 (24000/1001) FPS", bitRate, "0.165", func(s *Stream) {
			s.JSON["FrameRate"], s.JSON["FrameRate_Num"], s.JSON["FrameRate_Den"] = "23.976", "24000", "1001"
		}},
		// Formats other than Theora divide density by the fraction; the decimal rate gives 513.229.
		{"rate_fraction_raw", "23.976 (24000/1001) FPS", "3 150 kb/s", "513.228", func(s *Stream) {
			s.JSON["Format"] = "AVC"
			s.JSONRaw = map[string]string{
				"Width": "16", "Height": "16", "BitRate": "3150124",
				"FrameRate": "23.976", "FrameRate_Num": "24000", "FrameRate_Den": `"1001"`,
			}
		}},
		{"replacement_parser_override", rate, bitRate, "0.133", func(s *Stream) {
			s.JSON["BitRate"] = "474100"
			s.canonicalPolicy.CanonicalScalarOverrides = map[string]legacyCanonicalScalar{"BitRate": {Value: "478000", Override: "474100"}}
		}},
		{"deleted_input", rate, bitRate, "0.132", func(s *Stream) { delete(s.JSON, "Width"); delete(s.JSON, "BitRate") }},
		{"explicit_rows", "50.000 FPS", "900 kb/s", "0.500", func(s *Stream) {
			s.JSON["FrameRate"], s.JSON["BitRate"] = "60.000", "947366"
			s.Fields = setFieldValue(s.Fields, "Frame rate", "50.000 FPS")
			s.Fields = setFieldValue(s.Fields, "Bit rate", "900 kb/s")
			s.Fields = setFieldValue(s.Fields, "Bits/(Pixel*Frame)", "0.500")
		}},
	} {
		edited := report
		edited.Streams = []Stream{cloneLegacyStream(report.Streams[0])}
		tc.mutate(&edited.Streams[0])
		_, friendly, _ := strings.Cut(normalizeText(RenderText([]Report{edited})), "\nVideo\n")
		csv, html := RenderCSV([]Report{edited}), RenderHTML([]Report{edited})
		for label, want := range map[string]string{"Frame rate": tc.rate, "Bit rate": tc.bitRate, "Bits/(Pixel*Frame)": tc.density} {
			if !strings.Contains(friendly, padRight(label, textLabelWidth)+": "+want+"\n") ||
				!strings.Contains(csv, label+","+want+"\n") || !strings.Contains(html, "<td>"+label+"</td><td>"+want+"</td>") {
				t.Errorf("%s: friendly, CSV or HTML missing %s %q:\n%s\n%s", tc.name, label, want, friendly, csv)
			}
		}
		// Raw text always derives density and has never shown an edited row.
		raw := normalizeText(RenderTextWithOptions([]Report{edited}, TextRenderOptions{Language: "raw"}))
		if tc.name != "explicit_rows" && !strings.Contains(raw, padRawTextLabel("Bits-(Pixel*Frame)", 33)+": "+tc.density+"\n") {
			t.Errorf("%s: raw text missing density %q:\n%s", tc.name, tc.density, raw)
		}
	}

	// Missing prerequisites (including nominal-only bitrate without selected BitRate) must produce no guessed density.
	for _, tc := range []struct {
		name string
		st   oggLogicalStream
	}{
		{"nominal_only_no_bitrate", oggLogicalStream{serial: 1, format: "Theora", width: 400, height: 300, frameRateNum: 30, frameRateDen: 1, nominalBitRate: 512000}},
		{"nominal_only_rounded_rate", oggLogicalStream{serial: 4, format: "Theora", width: 400, height: 300, frameRateNum: 25025, frameRateDen: 1000, nominalBitRate: 512000}},
		{"missing_dimensions", oggLogicalStream{serial: 2, format: "Theora", frameRateNum: 30, frameRateDen: 1, derivedBitRate: 473683}},
		{"missing_frame_rate", oggLogicalStream{serial: 3, format: "Theora", width: 400, height: 300, derivedBitRate: 473683}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := canonicalOggVideoStream(&tc.st, 0, 0)
			r := Report{General: Stream{Kind: StreamGeneral, Fields: []Field{{Name: "Format", Value: "Ogg"}}}, Streams: []Stream{s}}
			normalizeVideoFrameRates(&r.General, r.Streams)
			attachCanonicalStore(&r)
			friendly := RenderText([]Report{r})
			if tc.name == "nominal_only_rounded_rate" && !strings.Contains(friendly, padRight("Frame rate", textLabelWidth)+": 25.000 FPS\n") {
				t.Fatalf("expected normalized 25.000 FPS for %s:\n%s", tc.name, friendly)
			}
			if strings.Contains(friendly, "Bits/(Pixel*Frame)") {
				t.Fatalf("friendly text invented density for %s", tc.name)
			}
			if strings.Contains(RenderTextWithOptions([]Report{r}, TextRenderOptions{Language: "raw"}), "Bits-(Pixel*Frame)") {
				t.Fatalf("raw text invented density for %s", tc.name)
			}
		})
	}

	// Like v23.04, density uses the reported decimal rate. The exact 80/3 gives
	// 0.132, and the reported 24000/1001 fraction gives 513.228.
	for _, tc := range []struct {
		stream oggLogicalStream
		want   string
	}{
		{oggLogicalStream{serial: 5, format: "Theora", width: 400, height: 300, frameRateNum: 80, frameRateDen: 3, derivedBitRate: 420801}, "0.131"},
		{oggLogicalStream{serial: 6, format: "Theora", width: 16, height: 16, frameRateNum: 24000, frameRateDen: 1001, derivedBitRate: 3150124}, "513.229"},
	} {
		rounded := Report{
			General: Stream{Kind: StreamGeneral, Fields: []Field{{Name: "Format", Value: "Ogg"}}},
			Streams: []Stream{canonicalOggVideoStream(&tc.stream, 0, 0)},
		}
		attachCanonicalStore(&rounded)
		if want := padRight("Bits/(Pixel*Frame)", textLabelWidth) + ": " + tc.want + "\n"; !strings.Contains(normalizeText(RenderText([]Report{rounded})), want) {
			t.Errorf("rounded rate friendly text missing %q", want)
		}
		if want := padRawTextLabel("Bits-(Pixel*Frame)", 33) + ": " + tc.want + "\n"; !strings.Contains(normalizeText(RenderTextWithOptions([]Report{rounded}, TextRenderOptions{Language: "raw"})), want) {
			t.Errorf("rounded rate raw text missing %q", want)
		}
	}

	// Non-square PAR Theora through public AnalyzeFile: 320x240 with PAR 4:3 -> DAR 1.778 (16:9).
	packet := make([]byte, 42)
	packet[0] = 0x80
	copy(packet[1:7], "theora")
	// picWidth (24 bits at [14:17]) = 320, picHeight (24 bits at [17:20]) = 240
	packet[14], packet[15], packet[16] = 0, 1, 0x40
	packet[17], packet[18], packet[19] = 0, 0, 0xF0
	binary.BigEndian.PutUint32(packet[22:26], 30)
	binary.BigEndian.PutUint32(packet[26:30], 1)
	// aspect num (24 bits at [30:33]) = 4, aspect den (24 bits at [33:36]) = 3
	packet[32] = 4
	packet[35] = 3
	data := buildOggPageForTest(1, 0x02, 0, packet)
	data = append(data, buildOggPageForTest(1, 0x04, 30, make([]byte, 200))...)
	path := filepath.Join(t.TempDir(), "theora-nonsquare.ogv")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	analyzed, err := AnalyzeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(RenderText([]Report{analyzed}), padRight("Display aspect ratio", textLabelWidth)+": 16:9\n") {
		t.Fatalf("AnalyzeFile non-square Theora missing 16:9 DAR:\n%s", RenderText([]Report{analyzed}))
	}
	if !strings.Contains(RenderJSON([]Report{analyzed}), `"PixelAspectRatio":"1.333"`) || !strings.Contains(RenderJSON([]Report{analyzed}), `"DisplayAspectRatio":"1.778"`) {
		t.Fatalf("AnalyzeFile non-square Theora JSON mismatch:\n%s", RenderJSON([]Report{analyzed}))
	}
}

func TestSampledDimensionsRequireStreamParserEvidenceIssue88(t *testing.T) {
	t.Run("container_only_vp8_omits_sampled_keeps_par_and_framecount", func(t *testing.T) {
		payload := buildMatroskaElement(mkvIDTrackNumber, encodeMatroskaUint(1))
		payload = append(payload, buildMatroskaElement(mkvIDTrackUID, encodeMatroskaUint(88))...)
		payload = append(payload, buildMatroskaElement(mkvIDTrackType, encodeMatroskaUint(1))...)
		payload = append(payload, buildMatroskaElement(mkvIDCodecID, []byte("V_VP8"))...)
		payload = append(payload, buildMatroskaElement(mkvIDDefaultDuration, encodeMatroskaUint(40_000_000))...)
		payload = append(payload, buildMatroskaVideoSettings(1186, 720)...)

		stream, ok := parseMatroskaTrackEntry(payload, 2.0, 3)
		if !ok {
			t.Fatal("VP8 TrackEntry did not parse")
		}
		report := Report{
			General: Stream{Kind: StreamGeneral, Fields: []Field{{Name: "Format", Value: "WebM"}}},
			Streams: []Stream{stream},
		}
		attachCanonicalStore(&report)

		check := func(label string, r Report) {
			t.Helper()
			jsonOut := RenderJSON([]Report{r})
			xmlOut := RenderXML([]Report{r})
			for _, forbidden := range []string{`"Sampled_Width"`, `"Sampled_Height"`, "<Sampled_Width>", "<Sampled_Height>"} {
				if strings.Contains(jsonOut, forbidden) || strings.Contains(xmlOut, forbidden) {
					t.Errorf("%s synthesized %s:\nJSON: %s\nXML: %s", label, forbidden, jsonOut, xmlOut)
				}
			}
			for _, want := range []string{`"Width":"1186"`, `"Height":"720"`, `"PixelAspectRatio":"1.000"`, `"FrameCount":"50"`} {
				if !strings.Contains(jsonOut, want) {
					t.Errorf("%s lost adjacent fact %s:\n%s", label, want, jsonOut)
				}
			}
		}
		check("canonical", report)
		mutated := report
		mutated.Streams = append([]Stream(nil), report.Streams...)
		mutated.Streams[0].Fields = append(append([]Field(nil), report.Streams[0].Fields...), Field{Name: "Title", Value: "Edited"})
		check("legacy-rebuild", mutated)

		// A caller's timing edit invalidates the derived count but not an explicit one.
		for _, tc := range []struct {
			name string
			edit func(*Stream)
			want string
		}{
			{"duration_row", func(s *Stream) { s.Fields = setFieldValue(s.Fields, "Duration", "4 s 0 ms") }, `"FrameCount":"100"`},
			{"duration_map", func(s *Stream) { s.JSON["Duration"] = "4.000" }, `"FrameCount":"100"`},
			{"frame_rate_map", func(s *Stream) { s.JSON["FrameRate"] = "30.000" }, "\"FrameRate\":\"30.000\",\n\"FrameCount\":\"60\""},
			{"duration_raw", func(s *Stream) { s.JSONRaw = map[string]string{"Duration": "4.000"} }, `"FrameCount":"100"`},
			{"duration_raw_quoted", func(s *Stream) { s.JSONRaw = map[string]string{"Duration": `"4.000"`} }, `"FrameCount":"100"`},
			{"frame_rate_raw", func(s *Stream) { s.JSONRaw = map[string]string{"FrameRate": "30.000"} }, "\"FrameRate\":30.000,\n\"FrameCount\":\"60\""},
			{"frame_rate_raw_quoted", func(s *Stream) { s.JSONRaw = map[string]string{"FrameRate": `"30.000"`} }, "\"FrameRate\":\"30.000\",\n\"FrameCount\":\"60\""},
			{"raw_duration_explicit_count", func(s *Stream) {
				s.JSONRaw = map[string]string{"Duration": `"4.000"`}
				s.JSON["FrameCount"] = "99"
			}, `"FrameCount":"99"`},
			{"raw_duration_explicit_raw_count", func(s *Stream) { s.JSONRaw = map[string]string{"Duration": "4.000", "FrameCount": "50"} }, `"FrameCount":50`},
			{"explicit_count", func(s *Stream) {
				s.Fields = setFieldValue(s.Fields, "Duration", "4 s 0 ms")
				s.JSON["FrameCount"] = "99"
			}, `"FrameCount":"99"`},
		} {
			edited := report
			edited.Streams = []Stream{cloneLegacyStream(report.Streams[0])}
			tc.edit(&edited.Streams[0])
			if jsonOut := RenderJSON([]Report{edited}); !strings.Contains(jsonOut, tc.want) {
				t.Errorf("%s lost %s:\n%s", tc.name, tc.want, jsonOut)
			}
			_, count, _ := strings.Cut(tc.want, `"FrameCount":`)
			if want := "<FrameCount>" + strings.Trim(count, `"`) + "</FrameCount>"; !strings.Contains(RenderXML([]Report{edited}), want) {
				t.Errorf("%s XML lost %s", tc.name, want)
			}
		}
	})

	t.Run("rate_edit_replaces_the_row_fraction", func(t *testing.T) {
		stream, ok := parseMatroskaTrackEntry(slices.Concat(
			buildMatroskaElement(mkvIDTrackNumber, encodeMatroskaUint(1)),
			buildMatroskaElement(mkvIDTrackType, encodeMatroskaUint(1)),
			buildMatroskaElement(mkvIDCodecID, []byte("V_VP8")),
			buildMatroskaElement(mkvIDDefaultDuration, encodeMatroskaUint(41_708_333)),
			buildMatroskaVideoSettings(1186, 720),
		), 2.0, 3)
		if !ok {
			t.Fatal("VP8 TrackEntry did not parse")
		}
		report := Report{
			General: Stream{Kind: StreamGeneral, Fields: []Field{{Name: "Format", Value: "Matroska"}}},
			Streams: []Stream{stream},
		}
		attachCanonicalStore(&report)
		if row := findField(report.Streams[0].Fields, "Frame rate"); row != "23.976 (24000/1001) FPS" {
			t.Fatalf("starting row = %q", row)
		}
		raw := func(pairs ...string) func(*Stream) {
			return func(s *Stream) {
				s.JSONRaw = map[string]string{}
				for i := 0; i < len(pairs); i += 2 {
					s.JSONRaw[pairs[i]] = pairs[i+1]
				}
			}
		}
		for _, tc := range []struct {
			name                  string
			edit                  func(*Stream)
			rate, count, num, den string
		}{
			{"unrelated", func(s *Stream) { s.JSON["Title"] = "Edited" }, "23.976", "48", "24000", "1001"},
			{"same_rate_raw", raw("FrameRate", "23.976"), "23.976", "48", "24000", "1001"},
			{"map", func(s *Stream) { s.JSON["FrameRate"] = "30.000" }, "30.000", "60", "30", "1"},
			{"raw_number", raw("FrameRate", "30.000"), "30.000", "60", "30", "1"},
			{"raw_quoted", raw("FrameRate", `"30.000"`), "30.000", "60", "30", "1"},
			{"no_matching_fraction", func(s *Stream) { s.JSON["FrameRate"] = "23.500" }, "23.500", "47", "", ""},
			{"map_explicit_ratio", func(s *Stream) {
				s.JSON["FrameRate"], s.JSON["FrameRate_Num"], s.JSON["FrameRate_Den"] = "30.000", "90", "3"
			}, "30.000", "60", "90", "3"},
			{"shared_denominator", func(s *Stream) {
				s.JSON["FrameRate"], s.JSON["FrameRate_Num"], s.JSON["FrameRate_Den"] = "29.970", "30000", "1001"
			}, "29.970", "60", "30000", "1001"},
			{"shared_numerator", raw("FrameRate", `"30.000"`, "FrameRate_Den", "800"), "30.000", "60", "24000", "800"},
			{"raw_explicit_ratio", raw("FrameRate", "30.000", "FrameRate_Num", "90", "FrameRate_Den", `"3"`), "30.000", "60", "90", "3"},
		} {
			edited := report
			edited.Streams = []Stream{cloneLegacyStream(report.Streams[0])}
			tc.edit(&edited.Streams[0])
			// Raw numbers are unquoted, so compare the JSON without quotes.
			jsonOut := strings.ReplaceAll(RenderJSON([]Report{edited}), `"`, "")
			xmlOut := RenderXML([]Report{edited})
			for _, want := range [][2]string{{"FrameRate", tc.rate}, {"FrameCount", tc.count}, {"FrameRate_Num", tc.num}, {"FrameRate_Den", tc.den}} {
				if want[1] == "" {
					if strings.Contains(jsonOut, want[0]+":") || strings.Contains(xmlOut, "<"+want[0]+">") {
						t.Errorf("%s invented %s:\n%s", tc.name, want[0], jsonOut)
					}
					continue
				}
				if !strings.Contains(jsonOut, want[0]+":"+want[1]+",") {
					t.Errorf("%s JSON lost %s=%s:\n%s", tc.name, want[0], want[1], jsonOut)
				}
				if !strings.Contains(xmlOut, "<"+want[0]+">"+want[1]+"</") {
					t.Errorf("%s XML lost %s=%s:\n%s", tc.name, want[0], want[1], xmlOut)
				}
			}
		}
	})

	t.Run("declared_avc_hevc_without_parsed_sps_omits_sampled", func(t *testing.T) {
		for _, codecID := range []string{"V_MPEG4/ISO/AVC", "V_MPEGH/ISO/HEVC"} {
			payload := buildMatroskaElement(mkvIDTrackNumber, encodeMatroskaUint(1))
			payload = append(payload, buildMatroskaElement(mkvIDTrackType, encodeMatroskaUint(1))...)
			payload = append(payload, buildMatroskaElement(mkvIDCodecID, []byte(codecID))...)
			payload = append(payload, buildMatroskaElement(mkvIDCodecPrivate, []byte{0x01, 0x02})...) // invalid/truncated
			payload = append(payload, buildMatroskaVideoSettings(1280, 720)...)
			stream, ok := parseMatroskaTrackEntry(payload, 1.0, 3)
			if !ok {
				t.Fatalf("%s did not parse", codecID)
			}
			report := Report{
				General: Stream{Kind: StreamGeneral, Fields: []Field{{Name: "Format", Value: "Matroska"}}},
				Streams: []Stream{stream},
			}
			attachCanonicalStore(&report)
			jsonOut := RenderJSON([]Report{report})
			if strings.Contains(jsonOut, `"Sampled_Width"`) || strings.Contains(jsonOut, `"Sampled_Height"`) {
				t.Errorf("%s without valid SPS synthesized Sampled:\n%s", codecID, jsonOut)
			}
		}
	})

	t.Run("inband_hevc_sps_and_pure_ifo_vs_mpeg_stream", func(t *testing.T) {
		// hvcC declares the NAL length size but carries no SPS, so only the cluster SPS establishes Sampled.
		private := buildHVCCRecord(nil, nil)
		settings := buildMatroskaVideoSettings(320, 240)
		if v := analyzeMatroskaGeometryForTest(t, "V_MPEGH/ISO/HEVC", private, settings, nil); v.JSON["Sampled_Width"] != "" || v.JSON["Sampled_Height"] != "" {
			t.Fatalf("Sampled %sx%s set without an SPS", v.JSON["Sampled_Width"], v.JSON["Sampled_Height"])
		}
		if v := analyzeMatroskaGeometryForTest(t, "V_MPEGH/ISO/HEVC", private, settings, hevcSPS8bit); v.JSON["Sampled_Width"] != "320" || v.JSON["Sampled_Height"] != "240" {
			t.Fatalf("in-band HEVC Sampled = %sx%s, want 320x240", v.JSON["Sampled_Width"], v.JSON["Sampled_Height"])
		}

		// Pure DVD IFO has no codec stream parser -> omits Sampled_Width/Sampled_Height.
		ifoStream := buildCanonicalDVDVideoStream(nil, &dvdStructuredFacts{}, dvdVideoAttrs{Width: 720, Height: 480, AspectRatio: "16:9", FrameRate: 29.97}, 10.0)
		ifoReport := Report{
			General: Stream{Kind: StreamGeneral, Fields: []Field{{Name: "Format", Value: "DVD Video"}}},
			Streams: []Stream{ifoStream},
		}
		attachCanonicalStore(&ifoReport)
		if jsonOut := RenderJSON([]Report{ifoReport}); strings.Contains(jsonOut, `"Sampled_Width"`) || strings.Contains(jsonOut, `"Sampled_Height"`) {
			t.Fatalf("pure DVD IFO synthesized Sampled:\n%s", jsonOut)
		}
	})

	t.Run("legacy_report_preserves_explicit_sampled_and_omits_when_absent", func(t *testing.T) {
		absent := Report{
			General: Stream{Kind: StreamGeneral, Fields: []Field{{Name: "Format", Value: "Matroska"}}},
			Streams: []Stream{{
				Kind: StreamVideo,
				Fields: []Field{
					{Name: "Format", Value: "VP8"},
					{Name: "Width", Value: "640 pixels"},
					{Name: "Height", Value: "480 pixels"},
					{Name: "Display aspect ratio", Value: "4:3"},
					{Name: "Duration", Value: "2 s 0 ms"},
					{Name: "Frame rate", Value: "25.000 FPS"},
				},
			}},
		}
		jsonAbsent := RenderJSON([]Report{absent})
		if strings.Contains(jsonAbsent, `"Sampled_Width"`) || strings.Contains(jsonAbsent, `"Sampled_Height"`) {
			t.Fatalf("legacy absent synthesized Sampled:\n%s", jsonAbsent)
		}
		if !strings.Contains(jsonAbsent, `"PixelAspectRatio":"1.000"`) || !strings.Contains(jsonAbsent, `"FrameCount":"50"`) {
			t.Fatalf("legacy absent dropped PAR or FrameCount:\n%s", jsonAbsent)
		}

		explicit := Report{
			General: Stream{Kind: StreamGeneral, Fields: []Field{{Name: "Format", Value: "MPEG-4"}}},
			Streams: []Stream{{
				Kind: StreamVideo,
				Fields: []Field{
					{Name: "Format", Value: "AVC"},
					{Name: "Width", Value: "864 pixels"},
					{Name: "Height", Value: "470 pixels"},
				},
				JSON: map[string]string{"Sampled_Width": "854", "Sampled_Height": "480"},
			}},
		}
		jsonExplicit := RenderJSON([]Report{explicit})
		if !strings.Contains(jsonExplicit, `"Sampled_Width":"854"`) || !strings.Contains(jsonExplicit, `"Sampled_Height":"480"`) {
			t.Fatalf("legacy explicit Sampled overwritten:\n%s", jsonExplicit)
		}
	})
}

func TestMatroskaVideoGeometryCanonicalMergeIssue84(t *testing.T) {
	t.Run("uncropped_720x480_sar_40_33_container_2_1", func(t *testing.T) {
		stream := Stream{Kind: StreamVideo, canonicalSeed: matroskaAVCCanonicalSeed(matroskaVideoCanonicalFacts{
			format: "AVC", codecID: "V_MPEG4/ISO/AVC",
			video: matroskaVideoInfo{
				pixelWidth: 720, pixelHeight: 480,
				displayWidth: 960, displayHeight: 480, hasDisplayWidth: true, hasDisplayHeight: true,
			},
			sps: h264SPSInfo{
				Width: 720, Height: 480, CodedWidth: 720, CodedHeight: 480,
				HasSAR: true, SARWidth: 40, SARHeight: 33,
			},
		})}
		report := Report{
			General: Stream{Kind: StreamGeneral, Fields: []Field{{Name: "Format", Value: "Matroska"}}},
			Streams: []Stream{stream},
		}
		attachCanonicalStore(&report)
		for key, want := range map[fieldName]string{
			"PixelAspectRatio":            "1.333",
			"PixelAspectRatio_Original":   "1.212",
			"DisplayAspectRatio":          "2.000",
			"DisplayAspectRatio_Original": "1.818",
		} {
			if got, ok := canonicalSeedValue(stream, key); !ok || got != want {
				t.Errorf("%s = %q (%v), want %q", key, got, ok, want)
			}
		}
		friendly := normalizeText(RenderText([]Report{report}))
		assertRowOrder(t, friendly,
			padRight("Display aspect ratio", textLabelWidth)+": 2.000\n",
			padRight("Original display aspect ratio", textLabelWidth)+": 16:9\n",
		)
	})

	t.Run("C629648_small_deliberate_diff_same_display_name", func(t *testing.T) {
		stream := Stream{Kind: StreamVideo, canonicalSeed: matroskaAVCCanonicalSeed(matroskaVideoCanonicalFacts{
			format: "AVC", codecID: "V_MPEG4/ISO/AVC",
			video: matroskaVideoInfo{
				pixelWidth: 1024, pixelHeight: 466,
				displayWidth: 1023, displayHeight: 466, hasDisplayWidth: true, hasDisplayHeight: true,
			},
			sps: h264SPSInfo{Width: 1024, Height: 466, CodedWidth: 1024, CodedHeight: 480},
		})}
		report := Report{
			General: Stream{Kind: StreamGeneral, Fields: []Field{{Name: "Format", Value: "Matroska"}}},
			Streams: []Stream{stream},
		}
		attachCanonicalStore(&report)
		for key, want := range map[fieldName]string{
			"PixelAspectRatio":            "0.999",
			"PixelAspectRatio_Original":   "1.000",
			"DisplayAspectRatio":          "2.195",
			"DisplayAspectRatio_Original": "2.197",
		} {
			if got, ok := canonicalSeedValue(stream, key); !ok || got != want {
				t.Errorf("%s = %q (%v), want %q", key, got, ok, want)
			}
		}
		friendly := normalizeText(RenderText([]Report{report}))
		assertRowOrder(t, friendly,
			padRight("Display aspect ratio", textLabelWidth)+": 2.2:1\n",
			padRight("Original display aspect ratio", textLabelWidth)+": 2.2:1\n",
		)
	})

	t.Run("C634118_square_container_demotes_codec_sar_to_original", func(t *testing.T) {
		stream := Stream{Kind: StreamVideo, canonicalSeed: matroskaAVCCanonicalSeed(matroskaVideoCanonicalFacts{
			format: "AVC", codecID: "V_MPEG4/ISO/AVC",
			video: matroskaVideoInfo{
				pixelWidth: 3840, pixelHeight: 2080,
				displayWidth: 3840, displayHeight: 2080, hasDisplayWidth: true, hasDisplayHeight: true,
			},
			sps: h264SPSInfo{
				Width: 3840, Height: 2080, CodedWidth: 3840, CodedHeight: 2080,
				HasSAR: true, SARWidth: 40, SARHeight: 33,
			},
		})}
		for key, want := range map[fieldName]string{
			"PixelAspectRatio":            "1.000",
			"PixelAspectRatio_Original":   "1.212",
			"DisplayAspectRatio":          "1.846",
			"DisplayAspectRatio_Original": "2.238",
		} {
			if got, ok := canonicalSeedValue(stream, key); !ok || got != want {
				t.Errorf("%s = %q (%v), want %q", key, got, ok, want)
			}
		}
	})

	t.Run("equal_at_three_decimals_creates_no_original", func(t *testing.T) {
		stream := Stream{Kind: StreamVideo, canonicalSeed: matroskaAVCCanonicalSeed(matroskaVideoCanonicalFacts{
			format: "AVC", codecID: "V_MPEG4/ISO/AVC",
			video: matroskaVideoInfo{
				pixelWidth: 1280, pixelHeight: 720,
				displayWidth: 1280, displayHeight: 720, hasDisplayWidth: true, hasDisplayHeight: true,
			},
			sps: h264SPSInfo{
				Width: 1280, Height: 720, CodedWidth: 1280, CodedHeight: 720,
				HasSAR: true, SARWidth: 10000, SARHeight: 9999, // rounds to 1.000 / 1.778
			},
		})}
		if got, _ := canonicalSeedValue(stream, "DisplayAspectRatio"); got != "1.778" {
			t.Errorf("DAR = %q, want 1.778", got)
		}
		for _, absent := range []fieldName{"PixelAspectRatio_Original", "DisplayAspectRatio_Original"} {
			if got, ok := canonicalSeedValue(stream, absent); ok {
				t.Errorf("unexpected %s = %q", absent, got)
			}
		}
	})

	t.Run("cropped_AVC_retains_distinct_exact_ratios_even_when_they_round_equal", func(t *testing.T) {
		facts := matroskaVideoCanonicalFacts{
			codecID: "V_MPEG4/ISO/AVC",
			video: matroskaVideoInfo{
				pixelWidth: 1280, pixelHeight: 720,
				displayWidth: 1280, displayHeight: 720, hasDisplayWidth: true, hasDisplayHeight: true,
			},
			sps: h264SPSInfo{
				Width: 1280, Height: 720, CodedWidth: 1280, CodedHeight: 736,
				HasSAR: true, SARWidth: 10000, SARHeight: 9999,
			},
		}
		geo := resolveMatroskaVideoGeometry(facts)
		if got, want := [4]string{geo.par, geo.dar, geo.parOriginal, geo.darOriginal}, [4]string{"1.000", "1.778", "1.000", "1.778"}; got != want {
			t.Errorf("primary and Original PAR/DAR = %v, want %v", got, want)
		}
		facts.sps.SARWidth, facts.sps.SARHeight = 2001, 2000
		if got := resolveMatroskaVideoGeometry(facts).parOriginal; got != "1.001" {
			t.Errorf("Original PAR at the exact midpoint = %q, want 1.001", got)
		}
	})

	t.Run("display_units_crop_defaults_and_bounds", func(t *testing.T) {
		// Unit 0 with one omitted axis defaults to cropped pixel dimension.
		sOneAxis := Stream{Kind: StreamVideo, canonicalSeed: matroskaAVCCanonicalSeed(matroskaVideoCanonicalFacts{
			format: "AVC", codecID: "V_MPEG4/ISO/AVC",
			video: matroskaVideoInfo{
				pixelWidth: 1920, pixelHeight: 1080,
				cropTop: 140, cropBottom: 140, // cropped height = 800
				displayWidth: 1920, hasDisplayWidth: true, displayUnit: 0,
			},
			sps: h264SPSInfo{Width: 1920, Height: 1080, CodedWidth: 1920, CodedHeight: 1088},
		})}
		if got, _ := canonicalSeedValue(sOneAxis, "DisplayAspectRatio"); got != "2.400" {
			t.Errorf("unit 0 cropped default DAR = %q, want 2.400", got)
		}
		if got, _ := canonicalSeedValue(sOneAxis, "DisplayAspectRatio_Original"); got != "1.778" {
			t.Errorf("unit 0 cropped default Original DAR = %q, want 1.778", got)
		}
		if got, _ := canonicalSeedValue(sOneAxis, "PixelAspectRatio"); got != "1.000" {
			t.Errorf("unit 0 cropped default PAR = %q, want 1.000", got)
		}
		// The codec already excludes the rows that PixelCrop removes from the container raster.
		if got := resolveMatroskaVideoGeometry(matroskaVideoCanonicalFacts{
			video: matroskaVideoInfo{pixelWidth: 1920, pixelHeight: 1088, cropBottom: 8},
			sps:   h264SPSInfo{Width: 1920, Height: 1080, CodedWidth: 1920, CodedHeight: 1088},
		}).par; got != "1.000" {
			t.Errorf("codec and container crop PAR = %q, want 1.000", got)
		}

		// Unit 3 (DAR) supplies ratio only, does not alter encoded Width/Height.
		sUnit3 := Stream{Kind: StreamVideo, canonicalSeed: matroskaAVCCanonicalSeed(matroskaVideoCanonicalFacts{
			format: "AVC", codecID: "V_MPEG4/ISO/AVC",
			video: matroskaVideoInfo{
				pixelWidth: 720, pixelHeight: 480,
				displayWidth: 2, displayHeight: 1, hasDisplayWidth: true, hasDisplayHeight: true, displayUnit: 3,
			},
			sps: h264SPSInfo{Width: 720, Height: 480, CodedWidth: 720, CodedHeight: 480, HasSAR: true, SARWidth: 40, SARHeight: 33},
		})}
		if got, _ := canonicalSeedValue(sUnit3, "Width"); got != "720" {
			t.Errorf("unit 3 Width = %q, want 720", got)
		}
		if got, _ := canonicalSeedValue(sUnit3, "DisplayAspectRatio"); got != "2.000" {
			t.Errorf("unit 3 DAR = %q, want 2.000", got)
		}

		// Unit 3 with missing height has no default -> falls back to codec SAR, no Original.
		sUnit3Missing := Stream{Kind: StreamVideo, canonicalSeed: matroskaAVCCanonicalSeed(matroskaVideoCanonicalFacts{
			format: "AVC", codecID: "V_MPEG4/ISO/AVC",
			video: matroskaVideoInfo{
				pixelWidth: 720, pixelHeight: 480,
				displayWidth: 16, hasDisplayWidth: true, displayUnit: 3,
			},
			sps: h264SPSInfo{Width: 720, Height: 480, CodedWidth: 720, CodedHeight: 480, HasSAR: true, SARWidth: 40, SARHeight: 33},
		})}
		if got, _ := canonicalSeedValue(sUnit3Missing, "DisplayAspectRatio"); got != "1.818" {
			t.Errorf("unit 3 missing axis DAR = %q, want 1.818", got)
		}
		if got, ok := canonicalSeedValue(sUnit3Missing, "DisplayAspectRatio_Original"); ok {
			t.Errorf("unit 3 missing axis created Original %q", got)
		}

		// Unknown DisplayUnit, explicit zero, invalid/overflow crop, and huge display dimensions must not crash or invent bad geometry.
		sInvalid := Stream{Kind: StreamVideo, canonicalSeed: matroskaAVCCanonicalSeed(matroskaVideoCanonicalFacts{
			format: "AVC", codecID: "V_MPEG4/ISO/AVC",
			video: matroskaVideoInfo{
				pixelWidth: 720, pixelHeight: 480,
				cropLeft: ^uint64(0), cropRight: 10,
				displayWidth: 0, hasDisplayWidth: true, displayUnit: 0,
			},
			sps: h264SPSInfo{Width: 720, Height: 480, CodedWidth: 720, CodedHeight: 480, HasSAR: true, SARWidth: 40, SARHeight: 33},
		})}
		if got, _ := canonicalSeedValue(sInvalid, "DisplayAspectRatio"); got != "1.818" {
			t.Errorf("invalid explicit zero DAR = %q, want codec 1.818", got)
		}

		// Narrow 16:9 container snapping: 853/480 = 1.777083... -> snaps to 16/9 -> DAR 1.778, PAR 1.185.
		sSnap := Stream{Kind: StreamVideo, canonicalSeed: matroskaAVCCanonicalSeed(matroskaVideoCanonicalFacts{
			format: "AVC", codecID: "V_MPEG4/ISO/AVC",
			video: matroskaVideoInfo{
				pixelWidth: 720, pixelHeight: 480,
				displayWidth: 853, displayHeight: 480, hasDisplayWidth: true, hasDisplayHeight: true,
			},
		})}
		if got, _ := canonicalSeedValue(sSnap, "DisplayAspectRatio"); got != "1.778" {
			t.Errorf("snapped 853x480 DAR = %q, want 1.778", got)
		}
		if got, _ := canonicalSeedValue(sSnap, "PixelAspectRatio"); got != "1.185" {
			t.Errorf("snapped 853x480 PAR = %q, want 1.185", got)
		}

		// C610837: absent DisplayWidth/DisplayHeight must not snap 2538/1428 = 1.777311 to 16:9.
		sAbsentDisp := Stream{Kind: StreamVideo, canonicalSeed: matroskaAVCCanonicalSeed(matroskaVideoCanonicalFacts{
			format: "VP9", codecID: "V_VP9",
			video: matroskaVideoInfo{pixelWidth: 2538, pixelHeight: 1428},
		})}
		if got, _ := canonicalSeedValue(sAbsentDisp, "DisplayAspectRatio"); got != "1.777" {
			t.Errorf("C610837 absent display DAR = %q, want 1.777", got)
		}
		// Declared DisplayWidth/DisplayHeight at 2538x1428 snaps to 16/9, while exact 1.7770 does not.
		sDeclared2538 := Stream{Kind: StreamVideo, canonicalSeed: matroskaAVCCanonicalSeed(matroskaVideoCanonicalFacts{
			format: "VP9", codecID: "V_VP9",
			video: matroskaVideoInfo{
				pixelWidth: 2538, pixelHeight: 1428,
				displayWidth: 2538, displayHeight: 1428, hasDisplayWidth: true, hasDisplayHeight: true,
			},
		})}
		if got, _ := canonicalSeedValue(sDeclared2538, "DisplayAspectRatio"); got != "1.778" {
			t.Errorf("declared 2538x1428 DAR = %q, want 1.778", got)
		}
		sExact1777 := Stream{Kind: StreamVideo, canonicalSeed: matroskaAVCCanonicalSeed(matroskaVideoCanonicalFacts{
			format: "VP9", codecID: "V_VP9",
			video: matroskaVideoInfo{
				pixelWidth: 1280, pixelHeight: 720,
				displayWidth: 1777, displayHeight: 1000, hasDisplayWidth: true, hasDisplayHeight: true,
			},
		})}
		if got, _ := canonicalSeedValue(sExact1777, "DisplayAspectRatio"); got != "1.777" {
			t.Errorf("declared 1777x1000 DAR = %q, want 1.777", got)
		}
	})
}

// analyzeMatroskaGeometryForTest analyzes a one-track file and returns its
// published video stream. Each NAL is length-prefixed in one SimpleBlock.
func analyzeMatroskaGeometryForTest(t *testing.T, codecID string, private, video []byte, nals ...[]byte) Stream {
	t.Helper()
	blockLen := 0
	for _, nal := range nals {
		blockLen += 4 + len(nal)
	}
	block := make([]byte, 0, blockLen)
	for _, nal := range nals {
		block = append(block, lengthPrefixAVCNAL(nal)...)
	}
	return analyzeMatroskaGeometryBlock(t, codecID, private, video, block)
}

func analyzeMatroskaGeometryBlock(t *testing.T, codecID string, private, video, block []byte) Stream {
	t.Helper()
	track := buildMatroskaElement(mkvIDTrackNumber, encodeMatroskaUint(1))
	track = append(track, buildMatroskaElement(mkvIDTrackType, encodeMatroskaUint(1))...)
	track = append(track, buildMatroskaElement(mkvIDCodecID, []byte(codecID))...)
	if len(private) > 0 {
		track = append(track, buildMatroskaElement(mkvIDCodecPrivate, private)...)
	}
	track = append(track, video...)
	segment := append(buildMatroskaInfo(), buildMatroskaElement(mkvIDTracks, buildMatroskaElement(mkvIDTrackEntry, track))...)
	segment = append(segment, mkvClusterWithSimpleBlock(mkvBlockNoLace(block))...)
	path := filepath.Join(t.TempDir(), "geometry.mkv")
	header := buildMatroskaElement(mkvIDEBML, buildMatroskaElement(mkvIDDocType, []byte("matroska")))
	if err := os.WriteFile(path, append(header, buildMatroskaElement(mkvIDSegment, segment)...), 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := AnalyzeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Streams) != 1 {
		t.Fatalf("got %d streams, want 1", len(report.Streams))
	}
	return report.Streams[0]
}

func TestMatroskaGeometryThroughPublication(t *testing.T) {
	const avc, hevc = "V_MPEG4/ISO/AVC", "V_MPEGH/ISO/HEVC"
	display := func(width, height, displayWidth, displayHeight uint64) []byte {
		video := buildMatroskaElement(mkvIDPixelWidth, encodeMatroskaUint(width))
		video = append(video, buildMatroskaElement(mkvIDPixelHeight, encodeMatroskaUint(height))...)
		video = append(video, buildMatroskaElement(mkvIDDisplayWidth, encodeMatroskaUint(displayWidth))...)
		video = append(video, buildMatroskaElement(mkvIDDisplayHeight, encodeMatroskaUint(displayHeight))...)
		return buildMatroskaElement(mkvIDTrackVideo, video)
	}
	hevcSPS := func(width, height, sarIDC uint64) []byte {
		return buildHEVCSPS(hevcSPSOpts{picWidth: width, picHeight: height, vui: true, sarIDC: sarIDC, chromaLoc: -1})
	}
	avcSPS := func(width, height, cropRight, cropBottom uint64) []byte {
		return buildH264SPSForGeometryTest(width, height, true, 0, cropRight, 0, cropBottom, 1, 0, 0)
	}
	timedSD := buildMatroskaVideoSettings(720, 480)
	timedSD = append(timedSD, buildMatroskaElement(mkvIDBitRate, encodeMatroskaUint(1_000_000))...)
	timedSD = append(timedSD, buildMatroskaElement(mkvIDDefaultDuration, encodeMatroskaUint(40_000_000))...)
	croppedSD := buildHEVCSPS(hevcSPSOpts{picWidth: 720, picHeight: 576, confWin: true, confBottom: 48, chromaLoc: -1})
	hevcSPSWithFormat := func(width, height, videoFormat uint64) []byte {
		return buildHEVCSPS(hevcSPSOpts{
			picWidth: width, picHeight: height, vui: true, sarIDC: 1,
			videoSignalType: true, hasVideoFormat: true, videoFormat: videoFormat, chromaLoc: -1,
		})
	}
	sar40x33 := buildH264SPSForGeometryTest(720, 480, true, 0, 0, 0, 0, 255, 40, 33)
	zeroDisplayWidth := buildMatroskaElement(mkvIDTrackVideo, slices.Concat(
		buildMatroskaElement(mkvIDPixelWidth, encodeMatroskaUint(720)),
		buildMatroskaElement(mkvIDPixelHeight, encodeMatroskaUint(480)),
		buildMatroskaElement(mkvIDDisplayWidth, []byte{0}),
	))
	codecRatio := map[string]string{
		"PixelAspectRatio": "1.212", "PixelAspectRatio_Original": "", "DisplayAspectRatio": "1.818", "DisplayAspectRatio_Original": "",
	}
	nearSquare := buildAVCCRecordForTest(buildH264SPSForGeometryTest(1920, 800, true, 0, 0, 0, 0, 255, 2501, 2500))
	nearSquareRatios := map[string]string{
		"PixelAspectRatio": "1.000", "PixelAspectRatio_Original": "", "DisplayAspectRatio": "2.400", "DisplayAspectRatio_Original": "2.401",
	}
	// registered ATSC user data carrying active_format 8
	afd8 := []byte{0x06, 0x04, 0x09, 0xB5, 0x00, 0x31, 'D', 'T', 'G', '1', 0x41, 0xF8, 0x80}

	for _, tc := range []struct {
		name     string
		codecID  string
		private  []byte
		video    []byte
		nals     [][]byte
		want     map[string]string
		wantText map[string]string
	}{
		{"inband_hevc_sps_preserves_container_ratio", hevc, buildHVCCRecord(nil, nil), display(720, 480, 960, 480), [][]byte{hevcSPS(720, 480, 5)}, map[string]string{
			"Sampled_Width": "720", "Sampled_Height": "480",
			"PixelAspectRatio": "1.333", "PixelAspectRatio_Original": "1.212", "DisplayAspectRatio": "2.000", "DisplayAspectRatio_Original": "1.818",
		}, nil},
		{"inband_hevc_sps_replaces_coded_size", hevc, buildHVCCRecord(hevcSPS(1280, 720, 1), nil), buildMatroskaVideoSettings(1280, 720), [][]byte{hevcSPS(1920, 1080, 1)}, map[string]string{
			"Width": "1920", "Height": "1080", "Sampled_Width": "1920", "Sampled_Height": "1080", "Stored_Width": "", "Stored_Height": "",
		}, nil},
		{"cropped_private_and_inband", hevc, buildHVCCRecord(croppedSD, nil), timedSD, [][]byte{croppedSD}, map[string]string{
			"Height": "480", "Stored_Height": "576",
		}, map[string]string{"Bits/(Pixel*Frame)": "0.116"}},
		{"cropped_inband_only", hevc, buildHVCCRecord(hevcSPS(720, 480, 1), nil), timedSD, [][]byte{croppedSD}, map[string]string{
			"Height": "480", "Stored_Height": "576",
		}, map[string]string{"Bits/(Pixel*Frame)": "0.116"}},
		{"inband_hevc_sd_ntsc_to_pal_refreshes_standard_and_density", hevc, buildHVCCRecord(hevcSPS(720, 480, 1), nil), timedSD, [][]byte{hevcSPS(720, 576, 1)}, map[string]string{
			"Width": "720", "Height": "576", "Standard": "PAL",
		}, map[string]string{
			"Standard": "PAL", "Bits/(Pixel*Frame)": "0.096",
		}},
		{"inband_hevc_sd_to_hd_clears_inferred_standard_and_refreshes_density", hevc, buildHVCCRecord(hevcSPS(720, 480, 1), nil), timedSD, [][]byte{hevcSPS(1920, 1080, 1)}, map[string]string{
			"Width": "1920", "Height": "1080", "Standard": "",
		}, map[string]string{
			"Standard": "", "Bits/(Pixel*Frame)": "0.019",
		}},
		{"inband_hevc_preserves_explicit_hvcc_standard", hevc, buildHVCCRecord(hevcSPSWithFormat(720, 480, 0), nil), timedSD, [][]byte{hevcSPS(720, 576, 1)}, map[string]string{
			"Width": "720", "Height": "576", "Standard": "Component",
		}, map[string]string{
			"Standard": "Component", "Bits/(Pixel*Frame)": "0.096",
		}},
		{"inband_hevc_explicit_sps_standard_supersedes_inferred", hevc, buildHVCCRecord(hevcSPS(720, 480, 1), nil), timedSD, [][]byte{hevcSPSWithFormat(720, 576, 0)}, map[string]string{
			"Width": "720", "Height": "576", "Standard": "Component",
		}, map[string]string{
			"Standard": "Component", "Bits/(Pixel*Frame)": "0.096",
		}},
		{"inband_avc_sps_replaces_coded_size", avc, buildAVCCRecordForTest(avcSPS(1280, 720, 0, 0)), buildMatroskaVideoSettings(1280, 720), [][]byte{avcSPS(1920, 1088, 0, 4), {0x68, 0xE8, 0x43, 0x82, 0xB2, 0xC8, 0xB0}, {0x65, 0x88, 0x80}}, map[string]string{
			"Width": "1920", "Height": "1080", "Sampled_Width": "1920", "Sampled_Height": "1080", "Stored_Width": "", "Stored_Height": "1088",
		}, nil},
		{"inband_hevc_square_sar_clears_original", hevc, buildHVCCRecord(hevcSPS(720, 480, 5), nil), display(720, 480, 720, 480), [][]byte{hevcSPS(720, 480, 1)}, map[string]string{
			"PixelAspectRatio": "1.000", "PixelAspectRatio_Original": "", "DisplayAspectRatio": "1.500", "DisplayAspectRatio_Original": "",
		}, nil},
		{"x265_sar_setting_keeps_container_ratio", hevc, buildHVCCRecord(hevcSPS(720, 480, 1), hevcUserDataSEINAL("x265 (build 1) - 9.9 - H.265/HEVC codec - c - u - options: wpp sar=1 me=0")), display(720, 480, 960, 480), nil, map[string]string{
			"Encoded_Library_Settings": "wpp / sar=1 / me=0",
			"PixelAspectRatio":         "1.333", "PixelAspectRatio_Original": "1.000", "DisplayAspectRatio": "2.000", "DisplayAspectRatio_Original": "1.500",
		}, nil},
		{"afd8_keeps_container_ratio", avc, buildAVCCRecordForTest(avcSPS(1888, 800, 4, 0)), display(1880, 800, 16, 9), [][]byte{afd8}, map[string]string{
			"ActiveFormatDescription": "8",
			"PixelAspectRatio":        "0.757", "PixelAspectRatio_Original": "1.000", "DisplayAspectRatio": "1.778", "DisplayAspectRatio_Original": "2.350",
		}, nil},
		{"afd8_keeps_codec_ratio", avc, buildAVCCRecordForTest(avcSPS(1920, 816, 0, 0)), buildMatroskaVideoSettings(1920, 816), [][]byte{afd8}, map[string]string{
			"ActiveFormatDescription": "8", "PixelAspectRatio": "1.000", "DisplayAspectRatio": "2.353", "DisplayAspectRatio_Original": "",
		}, nil},
		// Official v23.04 renders the container's float32 quotient and the codec's float64 one.
		{"half_step_container_2_0075", "V_VP8", nil, buildMatroskaVideoSettings(1606, 800), nil, map[string]string{"DisplayAspectRatio": "2.007"}, nil},
		{"half_step_container_1_9875", "V_VP8", nil, buildMatroskaVideoSettings(1590, 800), nil, map[string]string{"DisplayAspectRatio": "1.987"}, nil},
		{"half_step_container_tie_1_3125", "V_VP8", nil, buildMatroskaVideoSettings(1050, 800), nil, map[string]string{"DisplayAspectRatio": "1.312"}, nil},
		{"half_step_declared_container_conflict", avc, buildAVCCRecordForTest(avcSPS(1600, 800, 5, 0)), display(1590, 800, 1590, 800), nil, map[string]string{
			"PixelAspectRatio": "1.000", "PixelAspectRatio_Original": "", "DisplayAspectRatio": "1.987", "DisplayAspectRatio_Original": "1.988",
		}, nil},
		{"hevc_without_sar_has_no_codec_ratio", hevc, buildHVCCRecord(buildHEVCSPS(hevcSPSOpts{picWidth: 1600, picHeight: 800, confWin: true, confRight: 5, chromaLoc: -1}), nil), display(1590, 800, 1600, 800), nil, map[string]string{
			"Sampled_Width": "1590", "PixelAspectRatio": "1.006", "PixelAspectRatio_Original": "", "DisplayAspectRatio": "2.000", "DisplayAspectRatio_Original": "",
		}, nil},
		{"half_step_codec_1_9875", avc, buildAVCCRecordForTest(avcSPS(1600, 800, 5, 0)), buildMatroskaVideoSettings(1590, 800), nil, map[string]string{
			"PixelAspectRatio": "1.000", "PixelAspectRatio_Original": "", "DisplayAspectRatio": "1.988", "DisplayAspectRatio_Original": "",
		}, nil},
		{"zero_display_width_private_sps", avc, buildAVCCRecordForTest(sar40x33), zeroDisplayWidth, nil, codecRatio, nil},
		{"zero_display_width_inband_sps", avc, []byte{1, 0x64, 0, 0x1F, 0xFF, 0xE0, 0}, zeroDisplayWidth, [][]byte{sar40x33, {0x68, 0xE8, 0x43, 0x82, 0xB2, 0xC8, 0xB0}, {0x65, 0x88, 0x80}}, codecRatio, nil},
		{"near_square_sar_default_display", avc, nearSquare, buildMatroskaVideoSettings(1920, 800), nil, nearSquareRatios, nil},
		{"near_square_sar_declared_display", avc, nearSquare, display(1920, 800, 1920, 800), nil, nearSquareRatios, nil},
		{"default_display_differs_from_cropped_codec_raster", avc, buildAVCCRecordForTest(avcSPS(4096, 2160, 1, 0)), buildMatroskaVideoSettings(4096, 2160), nil, map[string]string{
			"PixelAspectRatio": "1.000", "PixelAspectRatio_Original": "", "DisplayAspectRatio": "1.896", "DisplayAspectRatio_Original": "1.895",
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stream := analyzeMatroskaGeometryForTest(t, tc.codecID, tc.private, tc.video, tc.nals...)
			for key, want := range tc.want {
				if got := stream.JSON[key]; got != want {
					t.Errorf("%s = %q, want %q", key, got, want)
				}
			}
			for label, want := range tc.wantText {
				if got := findField(stream.Fields, label); got != want {
					t.Errorf("text %s = %q, want %q", label, got, want)
				}
			}
		})
	}
}

func buildH264SPSForGeometryTest(codedW, codedH uint64, frameMbsOnly bool, cropL, cropR, cropT, cropB uint64, sarIDC, sarW, sarH uint64) []byte {
	w := &hevcBitBuf{}
	w.put(100, 8) // High profile
	w.put(0, 8)   // constraint flags
	w.put(31, 8)  // level 3.1
	w.ue(0)       // sps_id
	w.ue(1)       // chroma_format_idc = 1 (4:2:0)
	w.ue(0)       // bit_depth_luma_minus8
	w.ue(0)       // bit_depth_chroma_minus8
	w.put(0, 1)   // qpprime_y_zero_transform_bypass_flag
	w.put(0, 1)   // seq_scaling_matrix_present_flag
	w.ue(0)       // log2_max_frame_num_minus4
	w.ue(0)       // pic_order_cnt_type
	w.ue(0)       // log2_max_pic_order_cnt_lsb_minus4
	w.ue(1)       // max_num_ref_frames
	w.put(0, 1)   // gaps_in_frame_num_value_allowed_flag
	w.ue(codedW/16 - 1)
	if frameMbsOnly {
		w.ue(codedH/16 - 1)
		w.put(1, 1) // frame_mbs_only_flag = 1
	} else {
		w.ue(codedH/32 - 1)
		w.put(0, 1) // frame_mbs_only_flag = 0
		w.put(0, 1) // mb_adaptive_frame_field_flag = 0
	}
	w.put(1, 1) // direct_8x8_inference_flag
	if cropL > 0 || cropR > 0 || cropT > 0 || cropB > 0 {
		w.put(1, 1)
		w.ue(cropL)
		w.ue(cropR)
		w.ue(cropT)
		w.ue(cropB)
	} else {
		w.put(0, 1)
	}
	if sarIDC > 0 {
		w.put(1, 1) // vui_parameters_present_flag
		w.put(1, 1) // aspect_ratio_info_present_flag
		w.put(sarIDC, 8)
		if sarIDC == 255 {
			w.put(sarW, 16)
			w.put(sarH, 16)
		}
		w.put(0, 1) // overscan
		w.put(0, 1) // video_signal_type
		w.put(0, 1) // chroma_loc
		w.put(0, 1) // timing_info
	} else {
		w.put(0, 1)
	}
	w.put(1, 1) // rbsp trailing bit
	return append([]byte{0x67}, emulationEncode(w.bytes())...)
}

func buildAVCCRecordForTest(sps []byte) []byte {
	out := make([]byte, 0, 9+len(sps))
	out = append(out, 1, 0x64, 0, 0x1F, 0xFF, 0xE1, byte(len(sps)>>8), byte(len(sps)))
	out = append(out, sps...)
	out = append(out, 0) // numOfPictureParameterSets
	return out
}

type mp4GeometryTrackSpec struct {
	id         uint32
	tkhdVer    byte
	omitTkhd   bool
	truncTkhd  bool
	mdiaFirst  bool
	matrix     [9]int32 // signed 16.16 (or 2.30 for u,v,w)
	tkhdW      uint32   // 16.16 fixed point
	tkhdH      uint32   // 16.16 fixed point
	sampleType string   // "avc1" or "hvc1"
	stsdW      uint16
	stsdH      uint16
	codecBox   string // "avcC" or "hvcC"
	codecData  []byte
	paspBoxes  [][2]uint32 // each entry emits a pasp box (truncated if [0]==0xFFFFFFFF && [1]==0xFFFFFFFF)
	elst       []mp4EditEntry
	sampleData []byte
}

func identityMP4Matrix() [9]int32 {
	return [9]int32{1 << 16, 0, 0, 0, 1 << 16, 0, 0, 0, 1 << 30}
}

func buildMP4GeometryFileForTest(t *testing.T, tracks []mp4GeometryTrackSpec) string {
	t.Helper()
	var buf bytes.Buffer
	writeMP4Box(&buf, "ftyp", []byte("isom\x00\x00\x02\x00isommp41"))

	var mdat bytes.Buffer
	sampleOffsets := make([]uint32, len(tracks))
	for i, tr := range tracks {
		if len(tr.sampleData) > 0 {
			sampleOffsets[i] = uint32(buf.Len() + 8 + mdat.Len())
			mdat.Write(tr.sampleData)
		}
	}
	if mdat.Len() > 0 {
		writeMP4Box(&buf, "mdat", mdat.Bytes())
	}

	var moov bytes.Buffer
	mvhd := make([]byte, 100)
	binary.BigEndian.PutUint32(mvhd[12:16], 1000) // timescale
	binary.BigEndian.PutUint32(mvhd[16:20], 1000) // duration
	writeMP4Box(&moov, "mvhd", mvhd)

	for i, tr := range tracks {
		var tkhdBuf bytes.Buffer
		if !tr.omitTkhd {
			var tkhd []byte
			if tr.tkhdVer == 1 {
				tkhd = make([]byte, 96)
				tkhd[0] = 1
				tkhd[3] = 3
				binary.BigEndian.PutUint32(tkhd[20:24], tr.id)
				binary.BigEndian.PutUint64(tkhd[28:36], 1000)
				for i, v := range tr.matrix {
					binary.BigEndian.PutUint32(tkhd[52+i*4:56+i*4], uint32(v))
				}
				binary.BigEndian.PutUint32(tkhd[88:92], tr.tkhdW)
				binary.BigEndian.PutUint32(tkhd[92:96], tr.tkhdH)
				if tr.truncTkhd {
					tkhd = tkhd[:48]
				}
			} else {
				tkhd = make([]byte, 84)
				tkhd[3] = 3
				binary.BigEndian.PutUint32(tkhd[12:16], tr.id)
				binary.BigEndian.PutUint32(tkhd[20:24], 1000)
				for i, v := range tr.matrix {
					binary.BigEndian.PutUint32(tkhd[40+i*4:44+i*4], uint32(v))
				}
				binary.BigEndian.PutUint32(tkhd[76:80], tr.tkhdW)
				binary.BigEndian.PutUint32(tkhd[80:84], tr.tkhdH)
				if tr.truncTkhd {
					tkhd = tkhd[:36]
				}
			}
			writeMP4Box(&tkhdBuf, "tkhd", tkhd)
		}

		var mdia bytes.Buffer
		mdhd := make([]byte, 24)
		binary.BigEndian.PutUint32(mdhd[12:16], 1000)
		binary.BigEndian.PutUint32(mdhd[16:20], 1000)
		writeMP4Box(&mdia, "mdhd", mdhd)
		hdlr := make([]byte, 25)
		copy(hdlr[8:12], "vide")
		writeMP4Box(&mdia, "hdlr", hdlr)

		var minf, stbl bytes.Buffer
		var children bytes.Buffer
		if tr.codecBox != "" && len(tr.codecData) > 0 {
			writeMP4Box(&children, tr.codecBox, tr.codecData)
		}
		for _, p := range tr.paspBoxes {
			if p[0] == 0xFFFFFFFF && p[1] == 0xFFFFFFFF {
				writeMP4Box(&children, "pasp", []byte{0, 0, 0, 1}) // truncated
			} else {
				pasp := make([]byte, 8)
				binary.BigEndian.PutUint32(pasp[0:4], p[0])
				binary.BigEndian.PutUint32(pasp[4:8], p[1])
				writeMP4Box(&children, "pasp", pasp)
			}
		}
		childBytes := children.Bytes()
		sampleEntry := make([]byte, 78, 78+len(childBytes)) // VisualSampleEntry fields after the box header
		binary.BigEndian.PutUint16(sampleEntry[24:26], tr.stsdW)
		binary.BigEndian.PutUint16(sampleEntry[26:28], tr.stsdH)
		var entryBox bytes.Buffer
		writeMP4Box(&entryBox, tr.sampleType, append(sampleEntry, childBytes...))
		entryBytes := entryBox.Bytes()
		stsd := make([]byte, 8, 8+len(entryBytes))
		binary.BigEndian.PutUint32(stsd[4:8], 1)
		writeMP4Box(&stbl, "stsd", append(stsd, entryBytes...))
		stts := make([]byte, 16)
		binary.BigEndian.PutUint32(stts[4:8], 1)
		binary.BigEndian.PutUint32(stts[8:12], 25)
		binary.BigEndian.PutUint32(stts[12:16], 40)
		writeMP4Box(&stbl, "stts", stts)
		if len(tr.sampleData) > 0 {
			stsc := make([]byte, 20)
			binary.BigEndian.PutUint32(stsc[4:8], 1)
			binary.BigEndian.PutUint32(stsc[8:12], 1)
			binary.BigEndian.PutUint32(stsc[12:16], 1)
			binary.BigEndian.PutUint32(stsc[16:20], 1)
			writeMP4Box(&stbl, "stsc", stsc)
			stsz := make([]byte, 16)
			binary.BigEndian.PutUint32(stsz[8:12], 1)
			binary.BigEndian.PutUint32(stsz[12:16], uint32(len(tr.sampleData)))
			writeMP4Box(&stbl, "stsz", stsz)
			stco := make([]byte, 12)
			binary.BigEndian.PutUint32(stco[4:8], 1)
			binary.BigEndian.PutUint32(stco[8:12], sampleOffsets[i])
			writeMP4Box(&stbl, "stco", stco)
		} else {
			stsz := make([]byte, 12)
			binary.BigEndian.PutUint32(stsz[4:8], 100)
			binary.BigEndian.PutUint32(stsz[8:12], 25)
			writeMP4Box(&stbl, "stsz", stsz)
		}
		writeMP4Box(&minf, "stbl", stbl.Bytes())
		writeMP4Box(&mdia, "minf", minf.Bytes())

		var trak bytes.Buffer
		if tr.mdiaFirst {
			writeMP4Box(&trak, "mdia", mdia.Bytes())
			trak.Write(tkhdBuf.Bytes())
		} else {
			trak.Write(tkhdBuf.Bytes())
			writeMP4Box(&trak, "mdia", mdia.Bytes())
		}
		if len(tr.elst) > 0 {
			var edts bytes.Buffer
			writeMP4Box(&edts, "elst", buildMP4ElstPayload(0, tr.elst))
			writeMP4Box(&trak, "edts", edts.Bytes())
		}
		writeMP4Box(&moov, "trak", trak.Bytes())
	}
	writeMP4Box(&buf, "moov", moov.Bytes())

	path := filepath.Join(t.TempDir(), "geometry.mp4")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestVideoPixelAspectRatioAfterPublicEdit(t *testing.T) {
	sps := buildH264SPSForGeometryTest(848, 480, true, 0, 0, 0, 0, 1, 0, 0)
	report, err := AnalyzeFile(buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{{
		id: 1, matrix: identityMP4Matrix(), tkhdW: 848 << 16, tkhdH: 480 << 16,
		sampleType: "avc1", stsdW: 848, stsdH: 480, codecBox: "avcC", codecData: buildAVCCRecordForTest(sps),
	}}))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ key, row, value, want string }{
		{"DisplayAspectRatio", "", "1.333", "0.755"},
		{"Width", "", "640", "1.325"},
		{"Height", "", "360", "0.750"},
		{"", "Display aspect ratio", "4:3", "0.755"},
		{"", "Width", "640 pixels", "1.325"},
		{"", "Height", "360 pixels", "0.750"},
		{"PixelAspectRatio", "Width", "640 pixels", "1.234"},
		{"", "Pixel aspect ratio", "1.234", "1.234"},
	} {
		edited := report
		edited.Streams = []Stream{cloneLegacyStream(report.Streams[0])}
		v := &edited.Streams[0]
		if tc.row != "" {
			v.Fields = setFieldValue(v.Fields, tc.row, tc.value)
		}
		if tc.key == "PixelAspectRatio" {
			v.JSON[tc.key] = tc.want
		} else if tc.key != "" {
			v.JSON[tc.key] = tc.value
		}
		if got := renderedJSONTrack(t, []Report{edited}, StreamVideo)["PixelAspectRatio"]; got != tc.want {
			t.Errorf("JSON %q row %q: PAR = %v, want %s", tc.key, tc.row, got, tc.want)
		}
		if !strings.Contains(RenderXML([]Report{edited}), "<PixelAspectRatio>"+tc.want+"</PixelAspectRatio>") {
			t.Errorf("XML %q row %q: want PAR %s", tc.key, tc.row, tc.want)
		}
		assertVideoPAR(t, "edit "+tc.key+tc.row, edited, tc.want)
	}
	deleted := report
	deleted.Streams = []Stream{cloneLegacyStream(report.Streams[0])}
	delete(deleted.Streams[0].JSON, "PixelAspectRatio")
	if got, ok := renderedJSONTrack(t, []Report{deleted}, StreamVideo)["PixelAspectRatio"]; ok {
		t.Errorf("deleted JSON PAR = %v", got)
	}
	assertVideoPAR(t, "deleted JSON keeps the text row", deleted, "1.000")
	deleted.Streams = []Stream{cloneLegacyStream(report.Streams[0])}
	deleted.Streams[0].Fields = slices.DeleteFunc(deleted.Streams[0].Fields, func(f Field) bool { return f.Name == "Pixel aspect ratio" })
	if got, ok := renderedJSONTrack(t, []Report{deleted}, StreamVideo)["PixelAspectRatio"]; ok {
		t.Errorf("deleted row: JSON PAR = %v", got)
	}
	assertVideoPAR(t, "deleted row", deleted, "")
	cloneEdited := func(mutate func(*Stream)) Report {
		edited := report
		edited.Streams = []Stream{cloneLegacyStream(report.Streams[0])}
		mutate(&edited.Streams[0])
		return edited
	}
	for _, tc := range []struct {
		key       string
		values    []string
		want      string
		label     string
		text, raw string
	}{
		{"Width", []string{"640", `"640"`}, "1.325", "Width", "640 pixels", "640 pixel"},
		{"Height", []string{"360", `"360"`}, "0.750", "Height", "360 pixels", "360 pixel"},
		{"DisplayAspectRatio", []string{"1.333", `"1.333"`}, "0.755", "Display aspect ratio", "4:3", "4:3"},
	} {
		for _, value := range tc.values {
			edited := cloneEdited(func(s *Stream) { s.JSONRaw = map[string]string{tc.key: value} })
			if got := renderedJSONTrack(t, []Report{edited}, StreamVideo)["PixelAspectRatio"]; got != tc.want {
				t.Errorf("raw %s=%s: PAR = %v, want %s", tc.key, value, got, tc.want)
			}
			if !strings.Contains(RenderXML([]Report{edited}), "<PixelAspectRatio>"+tc.want+"</PixelAspectRatio>") {
				t.Errorf("raw %s=%s XML: want PAR %s", tc.key, value, tc.want)
			}
			assertVideoPAR(t, "raw "+tc.key+"="+value, edited, tc.want)
			if want := padRight(tc.label, textLabelWidth) + ": " + tc.text + "\n"; !strings.Contains(normalizeText(RenderText([]Report{edited})), want) {
				t.Errorf("raw %s=%s: friendly text missing %q", tc.key, value, want)
			}
			if want := padRawTextLabel(tc.key+"/String", 33) + ": " + tc.raw + "\n"; !strings.Contains(normalizeText(RenderTextWithOptions([]Report{edited}, TextRenderOptions{Language: "raw"})), want) {
				t.Errorf("raw %s=%s: raw text missing %q", tc.key, value, want)
			}
			if !strings.Contains(RenderJSON([]Report{edited}), `"`+tc.key+`":`+value) {
				t.Errorf("raw %s=%s: JSON changed the override's form", tc.key, value)
			}
		}
	}
	rawOverride := cloneEdited(func(s *Stream) { s.JSONRaw = map[string]string{"Width": `"640"`}; s.JSON["PixelAspectRatio"] = "1.234" })
	if got := renderedJSONTrack(t, []Report{rawOverride}, StreamVideo)["PixelAspectRatio"]; got != "1.234" {
		t.Errorf("raw quoted width + explicit PAR: PAR = %v, want 1.234", got)
	}
	assertVideoPAR(t, "raw quoted width + explicit PAR", rawOverride, "1.234")
	rawDeleted := cloneEdited(func(s *Stream) {
		s.JSONRaw = map[string]string{"Width": `"640"`}
		s.Fields = slices.DeleteFunc(s.Fields, func(f Field) bool { return f.Name == "Pixel aspect ratio" })
	})
	if got, ok := renderedJSONTrack(t, []Report{rawDeleted}, StreamVideo)["PixelAspectRatio"]; ok {
		t.Errorf("raw quoted width + deleted PAR row: JSON PAR = %v", got)
	}
	assertVideoPAR(t, "raw quoted width + deleted PAR row", rawDeleted, "")
	for _, value := range []string{"1.234", `"1.234"`} {
		assertVideoPAR(t, "raw PAR "+value, cloneEdited(func(s *Stream) { s.JSONRaw = map[string]string{"PixelAspectRatio": value} }), "1.234")
	}
	emptyRawPAR := cloneEdited(func(s *Stream) { s.JSONRaw = map[string]string{"PixelAspectRatio": `""`} })
	if got, ok := renderedJSONTrack(t, []Report{emptyRawPAR}, StreamVideo)["PixelAspectRatio"]; !ok || got != "" {
		t.Errorf("raw empty PAR JSON = %v (present=%v), want empty string", got, ok)
	}
	assertVideoPAR(t, "raw empty PAR", emptyRawPAR, "")
}

func TestOggTheoraPixelAspectRatioAfterPublicEdit(t *testing.T) {
	makeReport := func(w, h, parNum, parDen uint32) Report {
		stream := canonicalOggVideoStream(&oggLogicalStream{
			serial: 1, format: "Theora", width: w, height: h,
			pixelAspectNum: parNum, pixelAspectDen: parDen,
			frameRateNum: 30, frameRateDen: 1,
		}, 10.0, 0)
		report := Report{
			General: Stream{Kind: StreamGeneral, Fields: []Field{{Name: "Format", Value: "Ogg"}}},
			Streams: []Stream{stream},
		}
		attachCanonicalStore(&report)
		return report
	}

	report := makeReport(848, 480, 1, 1)
	if !report.Streams[0].JSONSkipComputed {
		t.Fatal("Theora fixture must retain JSONSkipComputed")
	}
	if track := renderedJSONTrack(t, []Report{report}, StreamVideo); track["PixelAspectRatio"] != "1.000" {
		t.Fatalf("unedited Theora PAR = %v, want 1.000", track["PixelAspectRatio"])
	} else if _, has := track["FrameCount"]; has {
		t.Fatalf("unedited Theora unexpectedly synthesized FrameCount = %v", track["FrameCount"])
	}
	assertVideoPAR(t, "unedited Theora", report, "1.000")

	for _, tc := range []struct {
		name      string
		mutate    func(*Stream)
		wantPAR   string
		absentPAR bool
	}{
		{"width_field", func(s *Stream) { s.Fields = setFieldValue(s.Fields, "Width", "640 pixels") }, "1.325", false},
		{"width_json", func(s *Stream) { s.JSON["Width"] = "640" }, "1.325", false},
		{"width_raw_num", func(s *Stream) { s.JSONRaw = map[string]string{"Width": "640"} }, "1.325", false},
		{"width_raw_str", func(s *Stream) { s.JSONRaw = map[string]string{"Width": `"640"`} }, "1.325", false},
		{"height_json", func(s *Stream) { s.JSON["Height"] = "360" }, "0.750", false},
		{"dar_json", func(s *Stream) { s.JSON["DisplayAspectRatio"] = "1.333" }, "0.755", false},
		{"explicit_par_json", func(s *Stream) { s.JSON["Width"] = "640"; s.JSON["PixelAspectRatio"] = "1.234" }, "1.234", false},
		{"explicit_par_row", func(s *Stream) {
			s.JSON["Width"] = "640"
			s.Fields = setFieldValue(s.Fields, "Pixel aspect ratio", "1.234")
		}, "1.234", false},
		{"deleted_par_row_with_width", func(s *Stream) {
			s.JSON["Width"] = "640"
			s.Fields = slices.DeleteFunc(s.Fields, func(f Field) bool { return f.Name == "Pixel aspect ratio" })
		}, "", true},
		{"empty_raw_par_with_width", func(s *Stream) {
			s.JSONRaw = map[string]string{"Width": `"640"`, "PixelAspectRatio": `""`}
		}, "", false},
		{"empty_scalar_par_with_width", func(s *Stream) {
			s.JSON["Width"] = "640"
			s.JSON["PixelAspectRatio"] = ""
		}, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			edited := report
			edited.Streams = []Stream{cloneLegacyStream(report.Streams[0])}
			tc.mutate(&edited.Streams[0])
			xmlOut := RenderXML([]Report{edited})
			if tc.wantPAR == "" && !tc.absentPAR {
				jsonOut := RenderJSON([]Report{edited})
				if strings.Count(jsonOut, `"PixelAspectRatio":`) != 1 || !strings.Contains(jsonOut, `"PixelAspectRatio":""`) ||
					strings.Count(xmlOut, "<PixelAspectRatio>") != 1 || !strings.Contains(xmlOut, "<PixelAspectRatio></PixelAspectRatio>") {
					t.Error("expected exactly one empty PAR in JSON and XML")
				}
			}
			track := renderedJSONTrack(t, []Report{edited}, StreamVideo)
			if _, has := track["FrameCount"]; has {
				t.Errorf("synthesized disabled computed FrameCount = %v", track["FrameCount"])
			}
			if strings.Contains(xmlOut, "<FrameCount>") {
				t.Errorf("XML synthesized disabled computed FrameCount")
			}
			if tc.absentPAR {
				if got, ok := track["PixelAspectRatio"]; ok {
					t.Errorf("JSON PAR = %v, want absent", got)
				}
				if strings.Contains(xmlOut, "<PixelAspectRatio>") {
					t.Errorf("XML unexpectedly contains PixelAspectRatio")
				}
			} else {
				if got, ok := track["PixelAspectRatio"]; !ok || got != tc.wantPAR {
					t.Errorf("JSON PAR = %v (present=%v), want %q", got, ok, tc.wantPAR)
				}
				if tc.wantPAR != "" && !strings.Contains(xmlOut, "<PixelAspectRatio>"+tc.wantPAR+"</PixelAspectRatio>") {
					t.Errorf("XML missing PixelAspectRatio %s", tc.wantPAR)
				}
			}
			assertVideoPAR(t, tc.name, edited, tc.wantPAR)
		})
	}

	// Unrelated edit must preserve original parser precision (4/3 -> 1.333, not 1.778/(320/240)=1.334).
	nonSquare := makeReport(320, 240, 4, 3)
	unrelated := nonSquare
	unrelated.Streams = []Stream{cloneLegacyStream(nonSquare.Streams[0])}
	unrelated.Streams[0].Fields = append(unrelated.Streams[0].Fields, Field{Name: "Title", Value: "Edited"})
	track := renderedJSONTrack(t, []Report{unrelated}, StreamVideo)
	if track["PixelAspectRatio"] != "1.333" {
		t.Errorf("unrelated edit changed Theora PAR precision: got %v, want 1.333", track["PixelAspectRatio"])
	}
	if _, has := track["FrameCount"]; has {
		t.Errorf("unrelated edit synthesized disabled FrameCount = %v", track["FrameCount"])
	}
	assertVideoPAR(t, "unrelated Theora edit", unrelated, "1.333")
}

func TestMP4AspectRatioPrecedenceAndPrecisionIssue85(t *testing.T) {
	sps4033 := buildH264SPSForGeometryTest(720, 480, true, 0, 0, 0, 0, 5, 0, 0) // SAR 40:33
	avc4033 := buildAVCCRecordForTest(sps4033)

	// Three 720x480 AVC SAR 40:33 conflict controls with conflicting tkhd 640x480.
	controls := []struct {
		name      string
		pasp      [][2]uint32
		tkhdW     uint32
		wantPAR   string
		wantDAR   string
		wantOPAR  string
		wantODAR  string
		wantText  string
		wantOText string
	}{
		{"pasp_40_33_matches_codec_retains_original", [][2]uint32{{40, 33}}, 640 << 16, "1.212", "1.818", "", "1.818", "16:9", "16:9"},
		{"pasp_1_1_overrides_tkhd_and_demotes_codec", [][2]uint32{{1, 1}}, 640 << 16, "1.000", "1.500", "1.212", "1.818", "3:2", "16:9"},
		{"no_pasp_uses_tkhd_640x480_demotes_codec", nil, 640 << 16, "0.889", "1.333", "1.212", "1.818", "4:3", "16:9"},
		{"no_pasp_matching_tkhd_720x480_keeps_codec_and_original", nil, 720 << 16, "1.212", "1.818", "", "1.818", "16:9", "16:9"},
		{"valid_pasp_survives_trailing_invalid_pasp", [][2]uint32{{1, 1}, {0, 0}, {0xFFFFFFFF, 0xFFFFFFFF}}, 640 << 16, "1.000", "1.500", "1.212", "1.818", "3:2", "16:9"},
	}
	for _, tc := range controls {
		t.Run(tc.name, func(t *testing.T) {
			path := buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{{
				id: 1, matrix: identityMP4Matrix(), tkhdW: tc.tkhdW, tkhdH: 480 << 16,
				sampleType: "avc1", stsdW: 720, stsdH: 480, codecBox: "avcC", codecData: avc4033, paspBoxes: tc.pasp,
			}})
			report, err := AnalyzeFile(path)
			if err != nil {
				t.Fatal(err)
			}
			v := report.Streams[0]
			for k, want := range map[string]string{
				"PixelAspectRatio":            tc.wantPAR,
				"DisplayAspectRatio":          tc.wantDAR,
				"PixelAspectRatio_Original":   tc.wantOPAR,
				"DisplayAspectRatio_Original": tc.wantODAR,
			} {
				if got := v.JSON[k]; got != want {
					t.Errorf("%s = %q, want %q", k, got, want)
				}
			}
			friendly := normalizeText(RenderText([]Report{report}))
			if !strings.Contains(friendly, padRight("Display aspect ratio", textLabelWidth)+": "+tc.wantText+"\n") {
				t.Errorf("friendly missing DAR %q:\n%s", tc.wantText, friendly)
			}
			if !strings.Contains(friendly, padRight("Original display aspect ratio", textLabelWidth)+": "+tc.wantOText+"\n") {
				t.Errorf("friendly missing Original DAR %q:\n%s", tc.wantOText, friendly)
			}
		})
	}

	t.Run("half_step_container_and_codec_match_v23_04", func(t *testing.T) {
		for _, tc := range []struct {
			codedWidth, cropRight, sarWidth, sarHeight uint64
			stsdWidth, stsdHeight                      uint16
			want                                       [4]string // PAR, Original PAR, DAR, Original DAR
		}{
			{1600, 5, 1, 1, 1590, 800, [4]string{"1.000", "", "1.987", "1.988"}},
			{720, 0, 401, 400, 720, 480, [4]string{"1.003", "1.002", "1.505", "1.504"}},
		} {
			sps := buildH264SPSForGeometryTest(tc.codedWidth, uint64(tc.stsdHeight), true, 0, tc.cropRight, 0, 0, 255, tc.sarWidth, tc.sarHeight)
			path := buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{{
				id: 1, matrix: identityMP4Matrix(), sampleType: "avc1", stsdW: tc.stsdWidth, stsdH: tc.stsdHeight,
				codecBox: "avcC", codecData: buildAVCCRecordForTest(sps), paspBoxes: [][2]uint32{{uint32(tc.sarWidth), uint32(tc.sarHeight)}},
			}})
			report, err := AnalyzeFile(path)
			if err != nil {
				t.Fatal(err)
			}
			v := report.Streams[0].JSON
			if got := [4]string{v["PixelAspectRatio"], v["PixelAspectRatio_Original"], v["DisplayAspectRatio"], v["DisplayAspectRatio_Original"]}; got != tc.want {
				t.Errorf("%dx%d SAR %d:%d = %q, want %q", tc.stsdWidth, tc.stsdHeight, tc.sarWidth, tc.sarHeight, got, tc.want)
			}
		}
	})

	// C608222 witness: stsd 854x480, tkhd 55924053/31457280, pasp 1280:1281, AVC coded 864x480 right crop 5 -> visible 854x480 SAR 1280:1281.
	t.Run("C608222_pasp_three_decimal_fill_retains_1777_and_1778", func(t *testing.T) {
		sps := buildH264SPSForGeometryTest(864, 480, true, 0, 5, 0, 0, 255, 1280, 1281)
		path := buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{{
			id: 1, matrix: identityMP4Matrix(), tkhdW: 55924053, tkhdH: 31457280,
			sampleType: "avc1", stsdW: 854, stsdH: 480, codecBox: "avcC", codecData: buildAVCCRecordForTest(sps),
			paspBoxes: [][2]uint32{{1280, 1281}},
		}})
		report, err := AnalyzeFile(path)
		if err != nil {
			t.Fatal(err)
		}
		v := report.Streams[0]
		for k, want := range map[string]string{
			"Width":                       "854",
			"Height":                      "480",
			"Stored_Width":                "864",
			"Stored_Height":               "",
			"Sampled_Width":               "854",
			"Sampled_Height":              "480",
			"PixelAspectRatio":            "0.999",
			"PixelAspectRatio_Original":   "",
			"DisplayAspectRatio":          "1.777",
			"DisplayAspectRatio_Original": "1.778",
		} {
			if got := v.JSON[k]; got != want {
				t.Errorf("C608222 %s = %q, want %q", k, got, want)
			}
		}
		friendly := normalizeText(RenderText([]Report{report}))
		assertRowOrder(t, friendly,
			padRight("Display aspect ratio", textLabelWidth)+": 16:9\n",
			padRight("Original display aspect ratio", textLabelWidth)+": 16:9\n",
		)
	})

	// HEVC VUI SAR (standard IDC 5 = 40:33 and extended 255 = 1280:1281) + fractional tkhd + scaled matrix.
	t.Run("hevc_vui_sar_and_fractional_tkhd", func(t *testing.T) {
		hevcSPS := buildHEVCSPS(hevcSPSOpts{picWidth: 720, picHeight: 480, vui: true, sarIDC: 5, chromaLoc: -1})
		parsed := parseHEVCSPS(hevcSPS)
		if !parsed.HasSAR || parsed.SARWidth != 40 || parsed.SARHeight != 33 {
			t.Fatalf("parseHEVCSPS SAR = %d:%d (has=%v), want 40:33", parsed.SARWidth, parsed.SARHeight, parsed.HasSAR)
		}
		path := buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{{
			id: 1, matrix: identityMP4Matrix(), tkhdW: 720 << 16, tkhdH: 480 << 16,
			sampleType: "hvc1", stsdW: 720, stsdH: 480, codecBox: "hvcC", codecData: buildHVCCRecord(hevcSPS, nil),
		}})
		report, err := AnalyzeFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := report.Streams[0].JSON["PixelAspectRatio"]; got != "1.212" {
			t.Errorf("HEVC PAR = %q, want 1.212", got)
		}
		if got := report.Streams[0].JSON["DisplayAspectRatio"]; got != "1.818" {
			t.Errorf("HEVC DAR = %q, want 1.818", got)
		}

		// Fractional tkhd without pasp (55924053 / 65536 = 853.333328 vs stsd 854) is eligible.
		hevcExt := buildHEVCSPS(hevcSPSOpts{picWidth: 864, picHeight: 480, confWin: true, confRight: 5, vui: true, sarIDC: 255, sarWidth: 1280, sarHeight: 1281, chromaLoc: -1})
		fracPath := buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{{
			id: 1, matrix: identityMP4Matrix(), tkhdW: 55924053, tkhdH: 31457280,
			sampleType: "hvc1", stsdW: 854, stsdH: 480, codecBox: "hvcC", codecData: buildHVCCRecord(hevcExt, nil),
		}})
		fracReport, err := AnalyzeFile(fracPath)
		if err != nil {
			t.Fatal(err)
		}
		if got := fracReport.Streams[0].JSON["DisplayAspectRatio"]; got != "1.778" {
			t.Errorf("fractional tkhd DAR = %q, want 1.778", got)
		}
		if got := fracReport.Streams[0].JSON["PixelAspectRatio"]; got != "0.999" {
			t.Errorf("fractional tkhd PAR = %q, want 0.999", got)
		}
	})
}

func TestMP4RotationFromTkhdMatrixIssue86(t *testing.T) {
	sps := buildH264SPSForGeometryTest(640, 480, true, 0, 0, 0, 0, 0, 0, 0)
	avc := buildAVCCRecordForTest(sps)

	rot90 := [9]int32{0, 1 << 16, 0, -(1 << 16), 0, 0, 123 << 16, 456 << 16, 1 << 30} // with translation x,y
	rot180 := [9]int32{-(1 << 16), 0, 0, 0, -(1 << 16), 0, 0, 0, 1 << 30}
	rot270 := [9]int32{0, -(1 << 16), 0, 1 << 16, 0, 0, 0, 0, 1 << 30}
	rot45 := [9]int32{1 << 16, 1 << 16, 0, -(1 << 16), 1 << 16, 0, 0, 0, 1 << 30}
	rot225Scaled := [9]int32{-(2 << 16), -(2 << 16), 0, 2 << 16, -(2 << 16), 0, 0, 0, 1 << 30}
	rotTiny := [9]int32{250 << 16, 1 << 16, 0, -(1 << 16), 250 << 16, 0, 0, 0, 1 << 30} // ~0.229 deg -> rounds to 0° but nonzero!
	degenerate := [9]int32{0, 0, 0, 0, 0, 0, 0, 0, 1 << 30}

	cases := []struct {
		name       string
		spec       mp4GeometryTrackSpec
		wantJSON   string
		wantText   string // "" means omitted
		wantRaw    string
		wantWidth  string
		wantHeight string
	}{
		{"v0_identity_zero_structured_only", mp4GeometryTrackSpec{id: 1, matrix: identityMP4Matrix(), tkhdW: 640 << 16, tkhdH: 480 << 16, sampleType: "avc1", stsdW: 640, stsdH: 480, codecBox: "avcC", codecData: avc}, "0.000", "", "", "640", "480"},
		{"v0_90_deg_preserves_encoded_dimensions", mp4GeometryTrackSpec{id: 1, matrix: rot90, tkhdW: 640 << 16, tkhdH: 480 << 16, sampleType: "avc1", stsdW: 640, stsdH: 480, codecBox: "avcC", codecData: avc}, "90.000", "90°", "90°", "640", "480"},
		{"v1_180_deg_mdia_before_tkhd_with_elst", mp4GeometryTrackSpec{id: 1, tkhdVer: 1, mdiaFirst: true, matrix: rot180, tkhdW: 640 << 16, tkhdH: 480 << 16, sampleType: "avc1", stsdW: 640, stsdH: 480, codecBox: "avcC", codecData: avc, elst: []mp4EditEntry{{duration: 1000, mediaTime: 0, rate: 1 << 16}}}, "180.000", "180°", "180°", "640", "480"},
		{"v0_270_deg_negative_normalized", mp4GeometryTrackSpec{id: 1, matrix: rot270, tkhdW: 640 << 16, tkhdH: 480 << 16, sampleType: "avc1", stsdW: 640, stsdH: 480, codecBox: "avcC", codecData: avc}, "270.000", "270°", "270°", "640", "480"},
		{"non_quadrant_45_deg", mp4GeometryTrackSpec{id: 1, matrix: rot45, tkhdW: 640 << 16, tkhdH: 480 << 16, sampleType: "avc1", stsdW: 640, stsdH: 480, codecBox: "avcC", codecData: avc}, "45.000", "45°", "45°", "640", "480"},
		{"signed_scaled_225_deg", mp4GeometryTrackSpec{id: 1, matrix: rot225Scaled, tkhdW: 640 << 16, tkhdH: 480 << 16, sampleType: "avc1", stsdW: 640, stsdH: 480, codecBox: "avcC", codecData: avc}, "225.000", "225°", "225°", "640", "480"},
		{"tiny_nonzero_angle_shows_0_deg", mp4GeometryTrackSpec{id: 1, matrix: rotTiny, tkhdW: 640 << 16, tkhdH: 480 << 16, sampleType: "avc1", stsdW: 640, stsdH: 480, codecBox: "avcC", codecData: avc}, "0.229", "0°", "0°", "640", "480"},
		{"degenerate_zero_vector_omits_rotation", mp4GeometryTrackSpec{id: 1, matrix: degenerate, tkhdW: 640 << 16, tkhdH: 480 << 16, sampleType: "avc1", stsdW: 640, stsdH: 480, codecBox: "avcC", codecData: avc}, "", "", "", "640", "480"},
		{"truncated_tkhd_omits_rotation_keeps_id", mp4GeometryTrackSpec{id: 7, truncTkhd: true, sampleType: "avc1", stsdW: 640, stsdH: 480, codecBox: "avcC", codecData: avc}, "", "", "", "640", "480"},
		{"missing_tkhd_omits_rotation", mp4GeometryTrackSpec{omitTkhd: true, sampleType: "avc1", stsdW: 640, stsdH: 480, codecBox: "avcC", codecData: avc}, "", "", "", "640", "480"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{tc.spec})
			report, err := AnalyzeFile(path)
			if err != nil {
				t.Fatal(err)
			}
			v := report.Streams[0]
			if got := v.JSON["Rotation"]; got != tc.wantJSON {
				t.Errorf("JSON Rotation = %q, want %q", got, tc.wantJSON)
			}
			if v.JSON["Width"] != tc.wantWidth || v.JSON["Height"] != tc.wantHeight {
				t.Errorf("dimensions = %sx%s, want %sx%s", v.JSON["Width"], v.JSON["Height"], tc.wantWidth, tc.wantHeight)
			}
			friendly := normalizeText(RenderText([]Report{report}))
			raw := normalizeText(RenderTextWithOptions([]Report{report}, TextRenderOptions{Language: "raw"}))
			csv := RenderCSV([]Report{report})
			html := RenderHTML([]Report{report})
			if tc.wantText != "" {
				if !strings.Contains(friendly, padRight("Rotation", textLabelWidth)+": "+tc.wantText+"\n") {
					t.Errorf("friendly missing Rotation %q:\n%s", tc.wantText, friendly)
				}
				if !strings.Contains(raw, padRawTextLabel("Rotation/String", 33)+": "+tc.wantRaw+"\n") {
					t.Errorf("raw missing Rotation/String %q:\n%s", tc.wantRaw, raw)
				}
				if !strings.Contains(csv, "Rotation,"+tc.wantText+"\n") || !strings.Contains(html, "<td>Rotation</td><td>"+tc.wantText+"</td>") {
					t.Errorf("CSV/HTML missing Rotation %q", tc.wantText)
				}
			} else {
				_, friendlyVideo, _ := strings.Cut(friendly, "\nVideo\n")
				_, rawVideo, _ := strings.Cut(raw, "\nVideo\n")
				_, csvVideo, _ := strings.Cut(csv, "\nVideo\n")
				_, htmlVideo, _ := strings.Cut(html, ">Video<")
				for label, out := range map[string]string{"friendly": friendlyVideo, "raw": rawVideo, "csv": csvVideo, "html": htmlVideo} {
					if strings.Contains(out, "Rotation") {
						t.Errorf("%s unexpectedly printed Rotation:\n%s", label, out)
					}
				}
			}
		})
	}

	// Multiple video tracks keep independent rotation state.
	t.Run("multi_video_tracks_independent_orientations", func(t *testing.T) {
		path := buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{
			{id: 1, matrix: rot90, tkhdW: 640 << 16, tkhdH: 480 << 16, sampleType: "avc1", stsdW: 640, stsdH: 480, codecBox: "avcC", codecData: avc},
			{id: 2, matrix: rot270, tkhdW: 640 << 16, tkhdH: 480 << 16, sampleType: "avc1", stsdW: 640, stsdH: 480, codecBox: "avcC", codecData: avc},
			{id: 3, matrix: identityMP4Matrix(), tkhdW: 640 << 16, tkhdH: 480 << 16, sampleType: "avc1", stsdW: 640, stsdH: 480, codecBox: "avcC", codecData: avc},
		})
		report, err := AnalyzeFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(report.Streams) != 3 {
			t.Fatalf("got %d tracks, want 3", len(report.Streams))
		}
		wants := []string{"90.000", "270.000", "0.000"}
		for i, want := range wants {
			if got := report.Streams[i].JSON["Rotation"]; got != want {
				t.Errorf("track %d Rotation = %q, want %q", i+1, got, want)
			}
		}
	})
}

func TestMP4ContainerVsCodecDimensionsIssue87(t *testing.T) {
	t.Run("C608279_both_axes_conflict_with_stored_width_equal_primary", func(t *testing.T) {
		// stsd 864x470; AVC coded 864x480, right crop 5 (10px) -> visible 854x480.
		sps := buildH264SPSForGeometryTest(864, 480, true, 0, 5, 0, 0, 0, 0, 0)
		path := buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{{
			id: 1, matrix: identityMP4Matrix(), tkhdW: 864 << 16, tkhdH: 470 << 16,
			sampleType: "avc1", stsdW: 864, stsdH: 470, codecBox: "avcC", codecData: buildAVCCRecordForTest(sps),
		}})
		report, err := AnalyzeFile(path)
		if err != nil {
			t.Fatal(err)
		}
		v := report.Streams[0]
		for k, want := range map[string]string{
			"Width":                       "864",
			"Width_Original":              "854",
			"Height":                      "470",
			"Height_Original":             "480",
			"Stored_Width":                "864",
			"Stored_Height":               "480",
			"Sampled_Width":               "854",
			"Sampled_Height":              "480",
			"PixelAspectRatio":            "1.000",
			"DisplayAspectRatio":          "1.838",
			"DisplayAspectRatio_Original": "",
		} {
			if got := v.JSON[k]; got != want {
				t.Errorf("C608279 %s = %q, want %q", k, got, want)
			}
		}
		friendly := normalizeText(RenderText([]Report{report}))
		assertRowOrder(t, friendly,
			padRight("Width", textLabelWidth)+": 864 pixels\n",
			padRight("Original width", textLabelWidth)+": 854 pixels\n",
			padRight("Height", textLabelWidth)+": 470 pixels\n",
			padRight("Original height", textLabelWidth)+": 480 pixels\n",
			padRight("Pixel aspect ratio", textLabelWidth)+": 1.000\n",
			padRight("Display aspect ratio", textLabelWidth)+": 1.85:1\n",
		)
		raw := normalizeText(RenderTextWithOptions([]Report{report}, TextRenderOptions{Language: "raw"}))
		assertRowOrder(t, raw,
			padRawTextLabel("Width/String", 33)+": 864 pixel\n",
			padRawTextLabel("Width_Original/String", 33)+": 854 pixel\n",
			padRawTextLabel("Height/String", 33)+": 470 pixel\n",
			padRawTextLabel("Height_Original/String", 33)+": 480 pixel\n",
		)
		xmlOut := RenderXML([]Report{report})
		for _, want := range []string{"<Width>864</Width>", "<Width_Original>854</Width_Original>", "<Height>470</Height>", "<Height_Original>480</Height_Original>", "<Stored_Width>864</Stored_Width>", "<Stored_Height>480</Stored_Height>", "<Sampled_Width>854</Sampled_Width>", "<Sampled_Height>480</Sampled_Height>"} {
			if !strings.Contains(xmlOut, want) {
				t.Errorf("XML missing %s", want)
			}
		}
	})

	t.Run("C608715_height_only_conflict_without_codec_crop_retains_stored", func(t *testing.T) {
		sps := buildH264SPSForGeometryTest(1280, 720, true, 0, 0, 0, 0, 1, 0, 0) // explicit VUI SAR 1:1
		path := buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{{
			id: 1, matrix: identityMP4Matrix(), tkhdW: 1280 << 16, tkhdH: 736 << 16,
			sampleType: "avc1", stsdW: 1280, stsdH: 736, codecBox: "avcC", codecData: buildAVCCRecordForTest(sps),
		}})
		report, err := AnalyzeFile(path)
		if err != nil {
			t.Fatal(err)
		}
		v := report.Streams[0]
		for k, want := range map[string]string{
			"Width":              "1280",
			"Width_Original":     "",
			"Height":             "736",
			"Height_Original":    "720",
			"Stored_Width":       "",
			"Stored_Height":      "720",
			"Sampled_Width":      "1280",
			"Sampled_Height":     "720",
			"PixelAspectRatio":   "1.000",
			"DisplayAspectRatio": "1.778",
		} {
			if got := v.JSON[k]; got != want {
				t.Errorf("C608715 %s = %q, want %q", k, got, want)
			}
		}
	})

	t.Run("C608321_explicit_vui_sar_wins_over_matching_tkhd_stsd", func(t *testing.T) {
		sps := buildH264SPSForGeometryTest(864, 480, true, 0, 5, 0, 0, 255, 1280, 1281)
		path := buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{{
			id: 1, matrix: identityMP4Matrix(), tkhdW: 864 << 16, tkhdH: 470 << 16,
			sampleType: "avc1", stsdW: 864, stsdH: 470, codecBox: "avcC", codecData: buildAVCCRecordForTest(sps),
		}})
		report, err := AnalyzeFile(path)
		if err != nil {
			t.Fatal(err)
		}
		v := report.Streams[0]
		if v.JSON["PixelAspectRatio"] != "0.999" || v.JSON["DisplayAspectRatio"] != "1.778" {
			t.Fatalf("C608321 PAR/DAR = %s/%s, want 0.999/1.778", v.JSON["PixelAspectRatio"], v.JSON["DisplayAspectRatio"])
		}
		for key, want := range map[string]string{"DisplayAspectRatio_Original": "1.837", "Height_Original": "480", "Stored_Height": "480"} {
			if got := v.JSON[key]; got != want {
				t.Errorf("%s = %q, want %q", key, got, want)
			}
		}
		report.Streams[0] = cloneLegacyStream(v)
		report.Streams[0].Fields = setFieldValue(report.Streams[0].Fields, "Display aspect ratio", "4:3")
		edited := renderedJSONTrack(t, []Report{report}, StreamVideo)
		if edited["DisplayAspectRatio"] != "1.333" || edited["DisplayAspectRatio_Original"] != "1.837" || edited["Stored_Height"] != "480" {
			t.Errorf("edited primary DAR = %v, retained Original DAR = %v / Stored Height = %v", edited["DisplayAspectRatio"], edited["DisplayAspectRatio_Original"], edited["Stored_Height"])
		}
	})

	t.Run("interlaced_avc_crop_and_malformed_crop_rejection", func(t *testing.T) {
		// Interlaced 4:2:0: cropUnitY = 2 * (2 - 0) = 4; coded 1920x1088, bottom crop 2 -> 8 pixels -> 1920x1080.
		spsInterlaced := buildH264SPSForGeometryTest(1920, 1088, false, 0, 0, 0, 2, 0, 0, 0)
		got := parseH264SPS(spsInterlaced)
		if got.CodedWidth != 1920 || got.CodedHeight != 1088 || got.Width != 1920 || got.Height != 1080 {
			t.Fatalf("interlaced AVC crop = %dx%d (coded %dx%d), want 1920x1080 (coded 1920x1088)", got.Width, got.Height, got.CodedWidth, got.CodedHeight)
		}
		// Malformed excessive crop must be rejected (zero dimensions, no trusted geometry).
		spsBad := buildH264SPSForGeometryTest(320, 240, true, 100, 100, 0, 0, 0, 0, 0) // 400px crop > 320px
		if bad := parseH264SPS(spsBad); bad.Width != 0 || bad.Height != 0 || bad.CodedWidth != 0 {
			t.Fatalf("malformed AVC crop accepted: %+v", bad)
		}
		hevcBad := buildHEVCSPS(hevcSPSOpts{picWidth: 320, picHeight: 240, confWin: true, confLeft: 100, confRight: 100, chromaLoc: -1})
		if bad := parseHEVCSPS(hevcBad); bad.Width != 0 || bad.Height != 0 || bad.CodedWidth != 0 {
			t.Fatalf("malformed HEVC crop accepted: %+v", bad)
		}
	})

	t.Run("absent_or_invalid_sps_does_not_manufacture_stored_or_sampled", func(t *testing.T) {
		path := buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{{
			id: 1, matrix: identityMP4Matrix(), tkhdW: 1920 << 16, tkhdH: 1080 << 16,
			sampleType: "avc1", stsdW: 1920, stsdH: 1080, codecBox: "avcC", codecData: []byte{1, 0x64, 0, 0x1F}, // truncated
		}})
		report, err := AnalyzeFile(path)
		if err != nil {
			t.Fatal(err)
		}
		v := report.Streams[0]
		for _, absent := range []string{"Stored_Width", "Stored_Height", "Sampled_Width", "Sampled_Height", "Width_Original", "Height_Original"} {
			if got := v.JSON[absent]; got != "" {
				t.Errorf("invalid avcC manufactured %s = %q", absent, got)
			}
		}
	})

	t.Run("zero_stsd_uses_codec_without_inventing_original", func(t *testing.T) {
		sps := buildH264SPSForGeometryTest(1280, 720, true, 0, 0, 0, 0, 0, 0, 0)
		path := buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{{
			id: 1, matrix: identityMP4Matrix(),
			sampleType: "avc1", stsdW: 0, stsdH: 0, codecBox: "avcC", codecData: buildAVCCRecordForTest(sps),
		}})
		report, err := AnalyzeFile(path)
		if err != nil {
			t.Fatal(err)
		}
		v := report.Streams[0]
		if v.JSON["Width"] != "1280" || v.JSON["Height"] != "720" || v.JSON["Sampled_Width"] != "1280" || v.JSON["Sampled_Height"] != "720" {
			t.Errorf("zero stsd dims = %+v", v.JSON)
		}
		if v.JSON["Width_Original"] != "" || v.JSON["Height_Original"] != "" {
			t.Errorf("zero stsd invented Original: %q / %q", v.JSON["Width_Original"], v.JSON["Height_Original"])
		}
	})
}

// av1GeometryOpts selects the header bits that decide whether a frame's size
// is the sequence maximum.
type av1GeometryOpts struct {
	operatingPointIDC, superres, notKey, override, renderDiffers uint32
	showExisting, hidden, frameIDs, decoderModel                 bool
}

// buildAV1GeometryOBUs returns a sequence header OBU and a frame OBU for a
// 3840x1604 sequence.
func buildAV1GeometryOBUs(opts av1GeometryOpts) (sequence, frame []byte) {
	bits := make([]byte, 40)
	pos := 0
	put := func(value uint32, width int) { writeBits(bits, &pos, value, width) }
	flag := func(value bool) {
		if value {
			put(1, 1)
		} else {
			put(0, 1)
		}
	}
	put(0, 5)               // profile 0, not a still picture, full header
	flag(opts.decoderModel) // timing_info_present_flag
	if opts.decoderModel {
		put(1, 32)
		put(1, 32)
		put(1, 1) // equal_picture_interval
		put(1, 1) // num_ticks_per_picture_minus_1
		put(1, 1) // decoder_model_info_present_flag
		put(0, 5+32+5+5)
	}
	put(0, 1+5) // no initial display delay, one operating point
	put(opts.operatingPointIDC, 12)
	put(0, 5) // seq_level_idx
	if opts.decoderModel {
		put(0, 1)
	}
	put(11, 4)
	put(10, 4)
	put(3839, 12)
	put(1603, 11)
	flag(opts.frameIDs)
	if opts.frameIDs {
		put(1, 4) // delta_frame_id_length_minus_2
		put(2, 3) // additional_frame_id_length_minus_1
	}
	put(0, 3+4)
	put(1, 1) // enable_order_hint
	put(0, 2)
	put(3, 2) // select screen content tools and integer MV per frame
	put(6, 3) // order_hint_bits_minus_1
	put(opts.superres, 1)
	put(0, 2)
	put(0, 3)     // 8 bit, colour, no description
	put(0, 1+2+1) // range, chroma position, separate_uv_delta_q
	put(0, 1)     // film grain
	put(1, 1)     // trailing bit
	sequence = append([]byte{0x0A, byte((pos + 7) / 8)}, bits[:(pos+7)/8]...)

	bits, pos = make([]byte, 8), 0
	flag(opts.showExisting)
	put(opts.notKey, 2)
	flag(!opts.hidden)
	put(0, 1) // disable_cdf_update
	put(1, 1) // allow_screen_content_tools
	put(1, 1) // force_integer_mv
	if opts.frameIDs {
		put(0x3F, 6)
	}
	put(opts.override, 1)
	put(0x7F, 7) // order_hint
	if opts.decoderModel {
		put(0, 1) // buffer_removal_time_present_flag
	}
	put(0, int(opts.superres)) // use_superres
	put(opts.renderDiffers, 1)
	return sequence, append([]byte{0x32, 8}, bits...)
}

func TestMatroskaAV1HeaderStripping(t *testing.T) {
	seq, frame := buildAV1GeometryOBUs(av1GeometryOpts{})
	_, override := buildAV1GeometryOBUs(av1GeometryOpts{override: 1})
	padding := bytes.Join([][]byte{seq, frame, {0x80}}, nil)
	for _, tc := range []struct {
		name          string
		scope         byte
		prefix, block []byte
		width, height string
	}{
		{"sequence", 0, seq, frame, "3840", "1604"},
		{"padding", 1, []byte{0x7a, byte(len(padding))}, bytes.Join([][]byte{padding, seq, override}, nil), "", ""},
		{"private_only", 2, []byte{0x81}, bytes.Join([][]byte{seq, frame}, nil), "3840", "1604"},
		{"both", 3, seq, frame, "3840", "1604"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			compression := append(buildMatroskaElement(mkvIDContentCompAlgo, encodeMatroskaUint(3)),
				buildMatroskaElement(mkvIDContentCompSettings, tc.prefix)...)
			settings := buildMatroskaElement(mkvIDContentCompression, compression)
			if tc.scope != 0 {
				settings = append(settings, buildMatroskaElement(mkvIDContentEncodingScope, []byte{tc.scope})...)
			}
			encoding := buildMatroskaElement(mkvIDContentEncoding, settings)
			video := append(buildMatroskaVideoSettings(3840, 1604), buildMatroskaElement(mkvIDContentEncodings, encoding)...)
			s := analyzeMatroskaGeometryBlock(t, "V_AV1", nil, video, tc.block)
			if got := s.JSON["MuxingMode"]; got != "Header stripping" {
				t.Errorf("MuxingMode = %q, want Header stripping", got)
			}
			if w, h := s.JSON["Sampled_Width"], s.JSON["Sampled_Height"]; w != tc.width || h != tc.height {
				t.Fatalf("Sampled %qx%q, want %qx%q", w, h, tc.width, tc.height)
			}
		})
	}
}

func TestMatroskaAV1SampledRequiresFrameEvidenceIssue88(t *testing.T) {
	sequence, frame := buildAV1GeometryOBUs(av1GeometryOpts{})
	join := func(obus ...[]byte) []byte { return bytes.Join(obus, nil) }
	build := func(opts av1GeometryOpts) [][]byte {
		sequence, frame := buildAV1GeometryOBUs(opts)
		return [][]byte{join(sequence, frame)}
	}
	// 3840x1604 with reduced_still_picture_header.
	reduced := []byte{0x0A, 7, 0x18, 0x2E, 0xBB, 0xFF, 0x21, 0x80, 0x01}
	for _, test := range []struct {
		name   string
		blocks [][]byte
		want   bool
	}{
		{"same_block", [][]byte{join([]byte{0x12, 0x00}, sequence, frame)}, true},
		{"separate_blocks", [][]byte{sequence, frame}, true},
		{"frame_ids", build(av1GeometryOpts{frameIDs: true}), true},
		{"temporal_layers", build(av1GeometryOpts{operatingPointIDC: 0x103}), true},
		{"reduced_still", [][]byte{join(reduced, []byte{0x32, 0x01, 0x00})}, true},
		{"reduced_still_render_differs", [][]byte{join(reduced, []byte{0x32, 0x01, 0x20})}, false},
		{"sequence_only", [][]byte{sequence}, false},
		{"frame_only", [][]byte{frame}, false},
		{"truncated_frame_header", [][]byte{join(sequence, []byte{0x32, 0x01, 0x16})}, false},
		{"truncated_frame_obu", [][]byte{join(sequence, frame[:4]), frame}, false},
		{"size_override", build(av1GeometryOpts{override: 1}), false},
		{"size_override_then_full_size", append(build(av1GeometryOpts{override: 1}), join(sequence, frame)), false},
		{"superres_enabled", build(av1GeometryOpts{superres: 1}), false},
		{"render_size", build(av1GeometryOpts{renderDiffers: 1}), false},
		{"show_existing", build(av1GeometryOpts{showExisting: true}), false},
		{"inter_frame", build(av1GeometryOpts{notKey: 1}), false},
		{"hidden_key_frame", build(av1GeometryOpts{hidden: true}), false},
		{"spatial_layers", build(av1GeometryOpts{operatingPointIDC: 0x301}), false},
		{"decoder_model", build(av1GeometryOpts{decoderModel: true}), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			builder := newCanonicalStreamBuilder(StreamVideo)
			builder.Fill("ID", "1", "ID", "1")
			builder.Fill("Format", "AV1", "Format", "AV1")
			builder.Fill("Width", "3840", "Width", "3 840 pixels")
			info := MatroskaInfo{Tracks: []Stream{builder.Snapshot(canonicalStreamPolicy{})}}
			probe := &matroskaVideoProbe{codec: "AV1", targetPackets: 8, budget: &matroskaVideoProbeBudget{remaining: 4096}}
			probes := map[uint64]*matroskaVideoProbe{1: probe}
			blocks := make([][]byte, len(test.blocks))
			for i, block := range test.blocks {
				blocks[i] = mkvBlockNoLace(block)
			}
			cluster := mkvClusterWithSimpleBlocks(blocks...)
			scanMatroskaClusters(bytes.NewReader(cluster), 0, int64(len(cluster)), 1000000, nil, probes, false, false, 0.5, 1, nil, nil)
			applyMatroskaVideoProbes(&info, probes)

			report := Report{General: Stream{Kind: StreamGeneral, Fields: []Field{{Name: "Format", Value: "Matroska"}}}, Streams: info.Tracks}
			attachCanonicalStore(&report)
			jsonOut, xmlOut := RenderJSON([]Report{report}), RenderXML([]Report{report})
			for out, wants := range map[string][]string{
				jsonOut: {`"Sampled_Width":"3840"`, `"Sampled_Height":"1604"`},
				xmlOut:  {"<Sampled_Width>3840</Sampled_Width>", "<Sampled_Height>1604</Sampled_Height>"},
			} {
				for _, want := range wants {
					if strings.Contains(out, want) != test.want {
						t.Errorf("%s present = %v, want %v:\n%s", want, !test.want, test.want, out)
					}
				}
				if !test.want && strings.Contains(out, "Sampled_") {
					t.Errorf("Sampled published without evidence:\n%s", out)
				}
			}
		})
	}
}

func TestPR286CodeRabbitRegressions(t *testing.T) {
	t.Run("avi_mpeg4_handler_only_and_per_track_sampled_dimensions", func(t *testing.T) {
		buildVOL := func(width, height uint32) []byte {
			vol := make([]byte, 12)
			pos := 0
			writeBits(vol, &pos, 0, 1) // random_accessible_vol
			writeBits(vol, &pos, 1, 8) // video_object_type_indication
			writeBits(vol, &pos, 0, 1) // is_object_layer_identifier
			writeBits(vol, &pos, 1, 4) // aspect_ratio_info = 1:1
			writeBits(vol, &pos, 0, 1) // vol_control_parameters
			writeBits(vol, &pos, 0, 2) // shape = rectangular
			writeBits(vol, &pos, 1, 1) // marker
			writeBits(vol, &pos, 1000, 16)
			writeBits(vol, &pos, 1, 1) // marker
			writeBits(vol, &pos, 0, 1) // fixed_vop_rate
			writeBits(vol, &pos, 1, 1) // marker
			writeBits(vol, &pos, width, 13)
			writeBits(vol, &pos, 1, 1) // marker
			writeBits(vol, &pos, height, 13)
			writeBits(vol, &pos, 1, 1) // marker
			return append([]byte{0x00, 0x00, 0x01, 0x20}, vol...)
		}
		type aviTrackSpec struct {
			handler, compression string
			w, h                 uint32
			payload              []byte
		}
		buildAVI := func(tracks []aviTrackSpec) []byte {
			avih := make([]byte, 56)
			binary.LittleEndian.PutUint32(avih[0:4], 40000)
			binary.LittleEndian.PutUint32(avih[16:20], 1)
			binary.LittleEndian.PutUint32(avih[24:28], uint32(len(tracks)))
			binary.LittleEndian.PutUint32(avih[32:36], tracks[0].w)
			binary.LittleEndian.PutUint32(avih[36:40], tracks[0].h)
			hdrl := riffChunk("avih", avih)
			movi := make([]byte, 0, len(tracks)*32)
			for i, tr := range tracks {
				strh := make([]byte, 56)
				if tr.handler == "mids" {
					copy(strh, "mids")
					hdrl = append(hdrl, riffList("strl", riffChunk("strh", strh))...)
					continue
				}
				copy(strh[0:4], "vids")
				copy(strh[4:8], tr.handler)
				binary.LittleEndian.PutUint32(strh[20:24], 1)
				binary.LittleEndian.PutUint32(strh[24:28], 25)
				binary.LittleEndian.PutUint32(strh[32:36], 1)
				strf := make([]byte, 40)
				binary.LittleEndian.PutUint32(strf[0:4], 40)
				binary.LittleEndian.PutUint32(strf[4:8], tr.w)
				binary.LittleEndian.PutUint32(strf[8:12], tr.h)
				binary.LittleEndian.PutUint16(strf[14:16], 24)
				copy(strf[16:20], tr.compression)
				hdrl = append(hdrl, riffList("strl", append(riffChunk("strh", strh), riffChunk("strf", strf)...))...)
				id := []byte{'0', byte('0' + i), 'd', 'c'}
				movi = append(movi, riffChunk(string(id), tr.payload)...)
			}
			body := append([]byte("AVI "), riffList("hdrl", hdrl)...)
			body = append(body, riffList("movi", movi)...)
			return riffChunk("RIFF", body)
		}

		// Handler-only XVID/MP4V/DIVX tracks must run the MPEG-4 Visual probe.
		for _, handler := range []string{"XVID", "MP4V", "DIVX"} {
			data := buildAVI([]aviTrackSpec{{handler: handler, compression: "DIB ", w: 640, h: 360, payload: buildVOL(640, 360)}})
			_, streams, _, ok := ParseAVI(bytes.NewReader(data), int64(len(data)))
			if !ok || len(streams) != 1 {
				t.Fatalf("handler %s failed to parse AVI", handler)
			}
			if streams[0].JSON["Sampled_Width"] != "640" || streams[0].JSON["Sampled_Height"] != "360" {
				t.Errorf("handler %s Sampled = %qx%q, want 640x360", handler, streams[0].JSON["Sampled_Width"], streams[0].JSON["Sampled_Height"])
			}
		}

		// Multi-track AVI must not leak sampled dimensions across tracks.
		twoTrack := buildAVI([]aviTrackSpec{
			{handler: "mids"},
			{handler: "XVID", compression: "DIB ", w: 640, h: 360, payload: buildVOL(640, 360)},
			{handler: "XVID", compression: "DIB ", w: 320, h: 240, payload: buildVOL(320, 240)},
			{handler: "XVID", compression: "XVID", w: 160, h: 120, payload: []byte{0xAA, 0xBB, 0xCC, 0xDD}},
		})
		_, streams, _, ok := ParseAVI(bytes.NewReader(twoTrack), int64(len(twoTrack)))
		if !ok || len(streams) != 3 {
			t.Fatalf("multi-track AVI parsed %d streams, ok=%v", len(streams), ok)
		}
		if streams[0].JSON["Sampled_Width"] != "640" || streams[0].JSON["Sampled_Height"] != "360" {
			t.Errorf("track 0 Sampled = %qx%q, want 640x360", streams[0].JSON["Sampled_Width"], streams[0].JSON["Sampled_Height"])
		}
		if streams[1].JSON["Sampled_Width"] != "320" || streams[1].JSON["Sampled_Height"] != "240" {
			t.Errorf("track 1 Sampled = %qx%q, want 320x240", streams[1].JSON["Sampled_Width"], streams[1].JSON["Sampled_Height"])
		}
		if streams[2].JSON["Sampled_Width"] != "" || streams[2].JSON["Sampled_Height"] != "" {
			t.Errorf("track 2 without VOL leaked Sampled = %qx%q", streams[2].JSON["Sampled_Width"], streams[2].JSON["Sampled_Height"])
		}
	})

	t.Run("h264_sps_poc_type_1_bounds_num_ref_cycle", func(t *testing.T) {
		w := &hevcBitBuf{}
		w.put(66, 8) // Baseline
		w.put(0, 8)
		w.put(30, 8)
		w.ue(0) // seq_parameter_set_id
		w.ue(0) // log2_max_frame_num_minus4
		w.ue(1) // pic_order_cnt_type = 1
		w.put(0, 1)
		w.ue(0) // offset_for_non_ref_pic (se(0) == ue(0))
		w.ue(0) // offset_for_top_to_bottom_field (se(0) == ue(0))
		// num_ref_frames_in_pic_order_cnt_cycle = (1<<31)-1 + (1<<31)-1 = 0xFFFFFFFE (> 255)
		w.put(0, 31)
		w.put(1, 1)
		w.put(0x7FFFFFFF, 31)
		sps := append([]byte{0x67}, emulationEncode(w.bytes())...)
		if got := parseH264SPS(sps); got.Width != 0 || got.Height != 0 || got.ProfileID != 0 {
			t.Fatalf("expected invalid pocType=1 SPS to be rejected, got %+v", got)
		}
	})

	t.Run("legacy_edit_width_preserves_unchanged_sampled_dimensions", func(t *testing.T) {
		sps := buildH264SPSForGeometryTest(864, 480, true, 0, 5, 0, 0, 1, 0, 0)
		path := buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{{
			id: 1, matrix: identityMP4Matrix(), tkhdW: 864 << 16, tkhdH: 470 << 16,
			sampleType: "avc1", stsdW: 864, stsdH: 470, codecBox: "avcC", codecData: buildAVCCRecordForTest(sps),
		}})
		report, err := AnalyzeFile(path)
		if err != nil {
			t.Fatal(err)
		}
		edited := report
		edited.Streams = []Stream{cloneLegacyStream(report.Streams[0])}
		edited.Streams[0].Fields = setFieldValue(edited.Streams[0].Fields, "Width", "1 280 pixels")
		edited.Streams[0].Fields = setFieldValue(edited.Streams[0].Fields, "Height", "720 pixels")
		jsonOut := RenderJSON([]Report{edited})
		if !strings.Contains(jsonOut, `"Sampled_Width":"854"`) || !strings.Contains(jsonOut, `"Sampled_Height":"480"`) {
			t.Fatalf("display row edit dropped Sampled dimensions:\n%s", jsonOut)
		}
		// Explicit delete and replace must still take effect.
		deleted := report
		deleted.Streams = []Stream{cloneLegacyStream(report.Streams[0])}
		delete(deleted.Streams[0].JSON, "Sampled_Width")
		deleted.Streams[0].JSON["Sampled_Height"] = "400"
		jsonDel := RenderJSON([]Report{deleted})
		if strings.Contains(jsonDel, `"Sampled_Width"`) || !strings.Contains(jsonDel, `"Sampled_Height":"400"`) {
			t.Fatalf("explicit Sampled delete/replace failed:\n%s", jsonDel)
		}
	})

	t.Run("mp4_extreme_pasp_falls_back_to_tkhd", func(t *testing.T) {
		path := buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{{
			id: 1, matrix: identityMP4Matrix(), tkhdW: 640 << 16, tkhdH: 480 << 16,
			sampleType: "vp09", stsdW: 720, stsdH: 480, paspBoxes: [][2]uint32{{1, 4096}},
		}})
		report, err := AnalyzeFile(path)
		if err != nil {
			t.Fatal(err)
		}
		v := report.Streams[0].JSON
		if v["PixelAspectRatio"] != "0.889" || v["DisplayAspectRatio"] != "1.333" {
			t.Fatalf("extreme pasp fallback got PAR=%q DAR=%q, want 0.889 / 1.333", v["PixelAspectRatio"], v["DisplayAspectRatio"])
		}
	})

	t.Run("mp4_unrecognized_video_sample_entry_keeps_tkhd_rotation", func(t *testing.T) {
		rot90 := [9]int32{0, 1 << 16, 0, -1 << 16, 0, 0, 0, 0, 1 << 30}
		path := buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{{
			id: 1, matrix: rot90, tkhdW: 720 << 16, tkhdH: 480 << 16,
			sampleType: "jpeg", stsdW: 720, stsdH: 480,
		}})
		report, err := AnalyzeFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(report.Streams) != 1 {
			t.Fatalf("expected 1 video stream, got %d", len(report.Streams))
		}
		jsonOut := RenderJSON([]Report{report})
		if !strings.Contains(jsonOut, `"Rotation":"90.000"`) {
			t.Fatalf("unrecognized video entry missing JSON Rotation:\n%s", jsonOut)
		}
		if strings.Contains(jsonOut, `"Width"`) || strings.Contains(jsonOut, `"Height"`) {
			t.Fatalf("unrecognized video entry invented dimensions:\n%s", jsonOut)
		}
		if !strings.Contains(RenderText([]Report{report}), padRight("Rotation", textLabelWidth)+": 90°\n") {
			t.Fatalf("unrecognized video entry missing friendly Rotation:\n%s", RenderText([]Report{report}))
		}
	})

	t.Run("report_presentation_uint64_original_pixels_and_dar_fallback", func(t *testing.T) {
		if got := friendlyReportValue(StreamVideo, "Width_Original", "", map[string]string{"Width_Original": "18446744073709551615"}, 0, reportTables23); got != "18 446 744 073 709 551 615 pixels" {
			t.Fatalf("uint64 max Width_Original = %q", got)
		}
		if got := friendlyReportValue(StreamVideo, "Width_Original", "", map[string]string{"Width_Original": "854"}, 0, reportTables23); got != "854 pixels" {
			t.Fatalf("normal Width_Original = %q", got)
		}
		if got := friendlyReportValue(StreamVideo, "DisplayAspectRatio", "16:9", map[string]string{"DisplayAspectRatio": "16:9"}, 0, reportTables23); got != "16:9" {
			t.Fatalf("non-decimal DAR override hid valid display: %q", got)
		}
		if got := friendlyReportValue(StreamVideo, "DisplayAspectRatio", "16:9", map[string]string{"DisplayAspectRatio": "1.333"}, 0, reportTables23); got != "4:3" {
			t.Fatalf("valid numeric DAR override did not take precedence: %q", got)
		}
	})
}

func TestStreamParsedSampledDimensionsRestoreIssue88(t *testing.T) {
	vp8KeyFrame := func(w, h uint16) []byte {
		buf := make([]byte, 10)
		buf[3], buf[4], buf[5] = 0x9D, 0x01, 0x2A
		binary.LittleEndian.PutUint16(buf[6:8], w&0x3FFF)
		binary.LittleEndian.PutUint16(buf[8:10], h&0x3FFF)
		return buf
	}

	t.Run("matroska_vp8_and_vp9_use_bitstream_dimensions_and_reject_invalid", func(t *testing.T) {
		// Container declares 640x480 while bitstream headers carry 320x240 to prove stream origin.
		vp8Stream := analyzeMatroskaGeometryBlock(t, "V_VP8", nil, buildMatroskaVideoSettings(640, 480), vp8KeyFrame(320, 240))
		if vp8Stream.JSON["Width"] != "640" || vp8Stream.JSON["Sampled_Width"] != "320" || vp8Stream.JSON["Sampled_Height"] != "240" {
			t.Fatalf("VP8 stream = W:%s SW:%s SH:%s, want 640/320/240", vp8Stream.JSON["Width"], vp8Stream.JSON["Sampled_Width"], vp8Stream.JSON["Sampled_Height"])
		}
		vp8Inter := vp8KeyFrame(320, 240)
		vp8Inter[0] = 1 // interframe
		if bad := analyzeMatroskaGeometryBlock(t, "V_VP8", nil, buildMatroskaVideoSettings(640, 480), vp8Inter); bad.JSON["Sampled_Width"] != "" || bad.JSON["Sampled_Height"] != "" {
			t.Fatalf("VP8 interframe emitted Sampled %sx%s", bad.JSON["Sampled_Width"], bad.JSON["Sampled_Height"])
		}

		vp9Key := buildVP9KeyFrameWithSize(0, 0, 2, 0, 0, 320, 240, 320, 240)
		vp9Stream := analyzeMatroskaGeometryBlock(t, "V_VP9", nil, buildMatroskaVideoSettings(640, 480), vp9Key)
		if vp9Stream.JSON["Width"] != "640" || vp9Stream.JSON["Sampled_Width"] != "320" || vp9Stream.JSON["Sampled_Height"] != "240" {
			t.Fatalf("VP9 stream = W:%s SW:%s SH:%s, want 640/320/240", vp9Stream.JSON["Width"], vp9Stream.JSON["Sampled_Width"], vp9Stream.JSON["Sampled_Height"])
		}
		vp9Inter := append([]byte(nil), vp9Key...)
		vp9Inter[0] |= 1 << 2
		if bad := analyzeMatroskaGeometryBlock(t, "V_VP9", nil, buildMatroskaVideoSettings(640, 480), vp9Inter); bad.JSON["Sampled_Width"] != "" || bad.JSON["Sampled_Height"] != "" {
			t.Fatalf("VP9 interframe emitted Sampled %sx%s", bad.JSON["Sampled_Width"], bad.JSON["Sampled_Height"])
		}
	})

	t.Run("mp4_mp4v_vol_and_vp09_keyframe_emit_sampled_in_json_and_xml", func(t *testing.T) {
		// Minimal MPEG-4 Visual VOL (640x360) wrapped in an esds DecoderSpecificInfo (tag 0x05).
		volBody := make([]byte, 16)
		pos := 0
		writeBits(volBody, &pos, 0, 1)    // random_accessible_vol
		writeBits(volBody, &pos, 1, 8)    // video_object_type_indication
		writeBits(volBody, &pos, 0, 1)    // is_object_layer_identifier
		writeBits(volBody, &pos, 1, 4)    // aspect_ratio_info (1:1)
		writeBits(volBody, &pos, 0, 1)    // vol_control_parameters
		writeBits(volBody, &pos, 0, 2)    // shape = rectangular
		writeBits(volBody, &pos, 1, 1)    // marker
		writeBits(volBody, &pos, 30, 16)  // vop_time_increment_resolution
		writeBits(volBody, &pos, 1, 1)    // marker
		writeBits(volBody, &pos, 0, 1)    // fixed_vop_rate
		writeBits(volBody, &pos, 1, 1)    // marker
		writeBits(volBody, &pos, 640, 13) // width
		writeBits(volBody, &pos, 1, 1)    // marker
		writeBits(volBody, &pos, 360, 13) // height
		writeBits(volBody, &pos, 1, 1)    // marker
		dsi := append([]byte{0x00, 0x00, 0x01, 0x20}, volBody[:(pos+7)/8]...)
		esds := append([]byte{0, 0, 0, 0, 0x05, byte(len(dsi))}, dsi...)
		// Valid nested ES_Descriptor (ES_ID=5, flags=0) -> DecoderConfigDescriptor -> DecoderSpecificInfo.
		// Includes 0x05 0x00 in both ES_ID+flags and DecoderConfigDescriptor bitrates so byte-scanning fails.
		dcdBody := append([]byte{0x20, 0x11, 0x00, 0x00, 0x00, 0x00, 0x05, 0x00, 0x00, 0x00, 0x05, 0x00, 0x00}, esds[4:]...)
		dcdDesc := append([]byte{0x04, byte(len(dcdBody))}, dcdBody...)
		esBody := append([]byte{0x00, 0x05, 0x00}, dcdDesc...)
		nestedESDS := append([]byte{0, 0, 0, 0, 0x03, byte(len(esBody))}, esBody...)

		// The same VOL in Matroska, with its start-code prefix moved to ContentCompSettings.
		compression := append(buildMatroskaElement(mkvIDContentCompAlgo, encodeMatroskaUint(3)),
			buildMatroskaElement(mkvIDContentCompSettings, dsi[:3])...)
		encoding := buildMatroskaElement(mkvIDContentEncoding, buildMatroskaElement(mkvIDContentCompression, compression))
		video := append(buildMatroskaVideoSettings(720, 480), buildMatroskaElement(mkvIDContentEncodings, encoding)...)
		private := make([]byte, 40)
		private[0] = 40
		copy(private[16:20], "XVID")
		if v := analyzeMatroskaGeometryBlock(t, "V_MS/VFW/FOURCC", private, video, dsi[3:]).JSON; v["Width"] != "720" || v["Sampled_Width"] != "640" || v["Sampled_Height"] != "360" {
			t.Errorf("header-stripped XVID = W:%s Sampled %sx%s, want 720 and 640x360", v["Width"], v["Sampled_Width"], v["Sampled_Height"])
		}

		vp9Key := buildVP9KeyFrameWithSize(0, 0, 2, 0, 0, 478, 360, 478, 360)
		vp9Inter := append([]byte(nil), vp9Key...)
		vp9Inter[0] |= 1 << 2

		var paddedESDS bytes.Buffer
		writeMP4Box(&paddedESDS, "esds", esds)

		path := buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{
			{id: 1, matrix: identityMP4Matrix(), tkhdW: 720 << 16, tkhdH: 480 << 16, sampleType: "mp4v", stsdW: 720, stsdH: 480, codecBox: "esds", codecData: esds},
			{id: 2, matrix: identityMP4Matrix(), tkhdW: 640 << 16, tkhdH: 480 << 16, sampleType: "vp09", stsdW: 640, stsdH: 480, sampleData: vp9Key},
			{id: 3, matrix: identityMP4Matrix(), tkhdW: 640 << 16, tkhdH: 480 << 16, sampleType: "mp4v", stsdW: 640, stsdH: 480, codecBox: "esds", codecData: []byte{0, 0, 0, 0}},
			{id: 4, matrix: identityMP4Matrix(), tkhdW: 640 << 16, tkhdH: 480 << 16, sampleType: "vp09", stsdW: 640, stsdH: 480, sampleData: vp9Inter},
			{id: 5, matrix: identityMP4Matrix(), tkhdW: 640 << 16, tkhdH: 360 << 16, sampleType: "mp4v", stsdW: 640, stsdH: 360, codecBox: "esds", codecData: nestedESDS},
			{id: 6, matrix: identityMP4Matrix(), tkhdW: 720 << 16, tkhdH: 480 << 16, sampleType: "mp4v", stsdW: 720, stsdH: 480, codecBox: "free", codecData: paddedESDS.Bytes()},
		})
		report, err := AnalyzeFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(report.Streams) != 6 {
			t.Fatalf("got %d streams, want 6", len(report.Streams))
		}
		if v := report.Streams[0].JSON; v["Width"] != "720" || v["Height"] != "480" || v["Sampled_Width"] != "640" || v["Sampled_Height"] != "360" || v["DisplayAspectRatio"] != "1.500" {
			t.Fatalf("mp4v positive = %+v", v)
		}
		if v := report.Streams[1].JSON; v["Width"] != "640" || v["Height"] != "480" || v["Sampled_Width"] != "478" || v["Sampled_Height"] != "360" {
			t.Fatalf("vp09 positive = %+v", v)
		}
		for idx, label := range map[int]string{2: "mp4v empty esds", 3: "vp09 interframe", 5: "mp4v esds inside free"} {
			if v := report.Streams[idx].JSON; v["Sampled_Width"] != "" || v["Sampled_Height"] != "" {
				t.Fatalf("%s synthesized Sampled %sx%s", label, v["Sampled_Width"], v["Sampled_Height"])
			}
		}
		if v := report.Streams[4].JSON; v["Width"] != "640" || v["Height"] != "360" || v["Sampled_Width"] != "640" || v["Sampled_Height"] != "360" {
			t.Fatalf("mp4v nested ES_ID=5 = %+v", v)
		}
		xmlOut := RenderXML([]Report{report})
		for _, want := range []string{"<Sampled_Width>640</Sampled_Width>", "<Sampled_Height>360</Sampled_Height>", "<Sampled_Width>478</Sampled_Width>"} {
			if !strings.Contains(xmlOut, want) {
				t.Errorf("XML missing %s", want)
			}
		}
	})

	t.Run("mp4_inband_hevc_sps_fills_only_missing_configuration", func(t *testing.T) {
		track := mp4GeometryTrackSpec{
			id: 1, matrix: identityMP4Matrix(), tkhdW: 640 << 16, tkhdH: 480 << 16, sampleType: "hev1", stsdW: 640, stsdH: 480,
			codecBox: "hvcC", codecData: buildHVCCRecord(nil, nil), sampleData: lengthPrefixAVCNAL(buildHEVCSPS(hevcSPSOpts{picWidth: 320, picHeight: 248, confWin: true, confBottom: 4, vui: true, sarIDC: 5, chromaLoc: -1})),
		}
		configured := track
		configured.id = 2
		configured.codecData = buildHVCCRecord(buildHEVCSPS(hevcSPSOpts{picWidth: 640, picHeight: 480, chromaLoc: -1}), nil)
		report, err := AnalyzeFile(buildMP4GeometryFileForTest(t, []mp4GeometryTrackSpec{track, configured}))
		if err != nil {
			t.Fatal(err)
		}
		assertVideoTracks(t, "in-band SPS", report,
			[]string{"Width", "Sampled_Width", "Sampled_Height", "Stored_Width", "Stored_Height", "Width_Original", "Height_Original", "PixelAspectRatio", "DisplayAspectRatio"},
			[][]string{
				{"640", "320", "240", "", "248", "320", "240", "1.212", "1.616"},
				{"640", "640", "480", "", "", "", "", "1.000", "1.333"},
			})
	})

	t.Run("AudioESDSPreservedWithNestedESID5", func(t *testing.T) {
		asc := []byte{0x12, 0x10} // AAC-LC 44.1 kHz stereo
		dsiDesc := append([]byte{0x05, byte(len(asc))}, asc...)
		dcdBody := append([]byte{0x40, 0x15, 0x00, 0x00, 0x00, 0x00, 0x05, 0x00, 0x00, 0x00, 0x05, 0x00, 0x00}, dsiDesc...)
		dcdDesc := append([]byte{0x04, byte(len(dcdBody))}, dcdBody...)
		// ES_ID=5, flags=0x80 (streamDependenceFlag) with 2-byte dependsOn_ES_ID=0x0500.
		esBody := append([]byte{0x00, 0x05, 0x80, 0x05, 0x00}, dcdDesc...)
		for name, payload := range map[string][]byte{
			"nested": append([]byte{0, 0, 0, 0, 0x03, byte(len(esBody))}, esBody...),
			"bare":   append([]byte{0, 0, 0, 0}, dsiDesc...),
		} {
			var esdsBox bytes.Buffer
			writeMP4Box(&esdsBox, "esds", payload)
			entry := append(make([]byte, mp4AudioSampleEntryHeaderSize), esdsBox.Bytes()...)
			profile, codecID, _, _ := parseESDSProfile(entry)
			if profile != "LC" || codecID != "mp4a-40-2" {
				t.Errorf("%s audio esds = (%q, %q), want (LC, mp4a-40-2)", name, profile, codecID)
			}
		}
	})

	t.Run("FragmentedMP4SampledTrackIsolation", func(t *testing.T) {
		var movie, defaults, hvcC bytes.Buffer
		writeMP4Box(&hvcC, "hvcC", buildHVCCRecord(nil, nil))
		for i, trak := range [][]byte{
			buildTrackWithStsd("vide", "vp09"), buildTrackWithStsd("vide", "vp09"), buildTrackWithStsd("vide", "hev1", hvcC.Bytes()),
		} {
			id := uint32(i + 1)
			var track bytes.Buffer
			header := make([]byte, 36)
			binary.BigEndian.PutUint32(header[12:], id)
			writeMP4Box(&track, "tkhd", header)
			track.Write(trak)
			writeMP4Box(&movie, "trak", track.Bytes())
			trex := make([]byte, 24)
			binary.BigEndian.PutUint32(trex[4:], id)
			binary.BigEndian.PutUint32(trex[8:], 1)
			writeMP4Box(&defaults, "trex", trex)
		}
		writeMP4Box(&movie, "mvex", defaults.Bytes())

		vp9Key := buildVP9KeyFrameWithSize(0, 0, 2, 0, 0, 1920, 1080, 1920, 1080)
		vp9Inter := append([]byte(nil), vp9Key...)
		vp9Inter[0] |= 1 << 2
		// The only SPS is in the fragment: coded 1280x736, cropped to 1280x720.
		hevc := lengthPrefixAVCNAL(buildHEVCSPS(hevcSPSOpts{picWidth: 1280, picHeight: 736, confWin: true, confBottom: 8, vui: true, sarIDC: 5, chromaLoc: -1}))
		samples := [][]byte{vp9Inter, vp9Key, hevc}
		fragment := func(dataOffset uint32) []byte {
			var out bytes.Buffer
			for i, sample := range samples {
				var track bytes.Buffer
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
				run = binary.BigEndian.AppendUint32(run, uint32(len(sample)))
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
			writeMP4Box(&file, dataBox, slices.Concat(samples...))
			path := filepath.Join(t.TempDir(), dataBox+".mp4")
			if err := os.WriteFile(path, file.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			report, err := AnalyzeFile(path)
			if err != nil {
				t.Fatal(err)
			}
			keys := []string{"Sampled_Width", "Sampled_Height", "Stored_Height", "Width_Original", "Height_Original", "PixelAspectRatio", "DisplayAspectRatio"}
			container := []string{"", "", "", "", "", "1.000", "1.778"}
			wants := [][]string{container, container, container}
			if dataBox == "mdat" {
				wants[1] = []string{"1920", "1080", "", "", "", "1.000", "1.778"}
				wants[2] = []string{"1280", "720", "736", "1280", "720", "1.212", "2.155"}
			}
			assertVideoTracks(t, dataBox, report, keys, wants)
		}
	})
}

// assertVideoTracks checks each video track's JSON and XML values for keys. An
// empty wanted value means the field is absent.
func assertVideoTracks(t *testing.T, label string, report Report, keys []string, wants [][]string) {
	t.Helper()
	xmlTracks := strings.Split(RenderXML([]Report{report}), `<track type="Video"`)[1:]
	if len(report.Streams) != len(wants) || len(xmlTracks) != len(wants) {
		t.Fatalf("%s: got %d streams and %d XML video tracks, want %d", label, len(report.Streams), len(xmlTracks), len(wants))
	}
	for i, want := range wants {
		for j, key := range keys {
			_, xmlValue, found := strings.Cut(xmlTracks[i], "<"+key+">")
			xmlValue, _, _ = strings.Cut(xmlValue, "</"+key+">")
			if got := report.Streams[i].JSON[key]; got != want[j] || xmlValue != want[j] || found != (want[j] != "") {
				t.Errorf("%s track %d %s: JSON %q, XML %q, want %q", label, i+1, key, got, xmlValue, want[j])
			}
		}
	}
}
