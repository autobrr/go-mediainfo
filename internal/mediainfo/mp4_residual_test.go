package mediainfo

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseMP4TimingRetainsIntegerDurations(t *testing.T) {
	payload := make([]byte, 24)
	binary.BigEndian.PutUint32(payload[4:8], 2)
	binary.BigEndian.PutUint32(payload[8:12], 3)
	binary.BigEndian.PutUint32(payload[12:16], 1000)
	binary.BigEndian.PutUint32(payload[16:20], 2)
	binary.BigEndian.PutUint32(payload[20:24], 1001)

	count, duration, firstDelta, lastDelta, ok, variable := parseStts(payload)
	if !ok || !variable {
		t.Fatalf("parseStts ok=%v variable=%v, want true/true", ok, variable)
	}
	if count != 5 || duration != 5002 || firstDelta != 1000 || lastDelta != 1001 {
		t.Fatalf("parseStts = count %d duration %d deltas %d/%d", count, duration, firstDelta, lastDelta)
	}

	mdhd := make([]byte, 24)
	binary.BigEndian.PutUint32(mdhd[12:16], 29970)
	binary.BigEndian.PutUint32(mdhd[16:20], 23832976)
	seconds, ticks, timescale, _, ok := parseMdhdMeta(mdhd)
	if !ok || ticks != 23832976 || timescale != 29970 {
		t.Fatalf("parseMdhdMeta = %.9f, %d/%d, ok=%v", seconds, ticks, timescale, ok)
	}
}

func TestParseSttsClassifiesDeltaVariability(t *testing.T) {
	tests := []struct {
		name         string
		entries      [][2]uint32
		wantCount    uint64
		wantDuration uint64
		wantVariable bool
	}{
		{
			name:         "single entry constant",
			entries:      [][2]uint32{{5, 1000}},
			wantCount:    5,
			wantDuration: 5000,
		},
		{
			name:         "multiple equal entries constant",
			entries:      [][2]uint32{{3, 1000}, {2, 1000}},
			wantCount:    5,
			wantDuration: 5000,
		},
		{
			name:         "multiple unequal entries variable",
			entries:      [][2]uint32{{3, 1000}, {2, 1001}},
			wantCount:    5,
			wantDuration: 5002,
			wantVariable: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			payload := make([]byte, 8+len(test.entries)*8)
			binary.BigEndian.PutUint32(payload[4:8], uint32(len(test.entries)))
			for i, entry := range test.entries {
				offset := 8 + i*8
				binary.BigEndian.PutUint32(payload[offset:offset+4], entry[0])
				binary.BigEndian.PutUint32(payload[offset+4:offset+8], entry[1])
			}

			count, duration, firstDelta, lastDelta, ok, variable := parseStts(payload)
			if !ok || variable != test.wantVariable {
				t.Fatalf("parseStts ok=%v variable=%v, want true/%v", ok, variable, test.wantVariable)
			}
			if count != test.wantCount || duration != test.wantDuration {
				t.Fatalf("parseStts count/duration = %d/%d, want %d/%d", count, duration, test.wantCount, test.wantDuration)
			}

			if test.name == "multiple equal entries constant" {
				track := MP4Track{
					Timescale:           30000,
					SampleCount:         count,
					SampleBytes:         1000,
					SampleDelta:         firstDelta,
					LastSampleDelta:     lastDelta,
					VariableDeltas:      variable,
					sampleDurationTicks: duration,
				}
				rate := mp4FrameRate(track, 0)
				if rate != 30 {
					t.Fatalf("frame rate = %v, want 30", rate)
				}
				if bitRate := mp4VideoBitRate(track, rate); bitRate != 48000 {
					t.Fatalf("bit rate = %v, want 48000", bitRate)
				}
			}
		})
	}
}

func TestParseTkhdRetainsDurationTicks(t *testing.T) {
	v0 := make([]byte, 36)
	binary.BigEndian.PutUint32(v0[12:16], 7)
	binary.BigEndian.PutUint32(v0[20:24], 38171647)
	info, ok := parseTkhd(v0)
	if !ok || info.ID != 7 || info.DurationTicks != 38171647 {
		t.Fatalf("v0 tkhd = %+v, ok=%v", info, ok)
	}
	binary.BigEndian.PutUint32(v0[20:24], ^uint32(0))
	info, ok = parseTkhd(v0)
	if !ok || info.DurationTicks != 0 {
		t.Fatalf("indefinite v0 tkhd duration = %d, ok=%v", info.DurationTicks, ok)
	}

	v1 := make([]byte, 48)
	v1[0] = 1
	binary.BigEndian.PutUint32(v1[20:24], 9)
	binary.BigEndian.PutUint64(v1[28:36], 508831323)
	info, ok = parseTkhd(v1)
	if !ok || info.ID != 9 || info.DurationTicks != 508831323 {
		t.Fatalf("v1 tkhd = %+v, ok=%v", info, ok)
	}
}

func TestMP4PresentationAndMediaHeaderDurations(t *testing.T) {
	track := MP4Track{
		DurationSeconds:     float64(23832976) / 29970,
		Timescale:           29970,
		mediaDurationTicks:  23832976,
		sampleDurationTicks: 23833000,
		trackDurationTicks:  38171647,
		movieTimescale:      48000,
	}
	if got := formatJSONSeconds(mp4PresentationDurationSeconds(track)); got != "795.243" {
		t.Fatalf("presentation duration = %q, want 795.243", got)
	}
	if got := formatJSONSeconds(mp4SampleDurationSeconds(track)); got != "795.229" {
		t.Fatalf("sample duration = %q, want 795.229", got)
	}
	if !mp4HasDistinctSampleDuration(track) || !mp4ShouldExposeMediaHeaderDuration(track) {
		t.Fatal("expected distinct sample and media-header durations")
	}
	if got := mp4RoundedDurationMilliseconds(6377.0 + 1.0/12.0); got != 6377084 {
		t.Fatalf("float32 mdhd duration = %d, want 6377084", got)
	}
}

func TestParseElstRetainsSignedEntriesAndRejectsTruncation(t *testing.T) {
	want := []mp4EditEntry{
		{duration: 1_000, mediaTime: -1, rate: 0x00010000},
		{duration: 3_000, mediaTime: 1_024, rate: 0x00010000},
	}
	for _, version := range []byte{0, 1} {
		t.Run(fmt.Sprintf("version_%d", version), func(t *testing.T) {
			payload := buildMP4ElstPayload(version, want)
			got := parseElst(payload)
			if len(got) != len(want) {
				t.Fatalf("entries = %d; want %d", len(got), len(want))
			}
			for index := range want {
				if got[index] != want[index] {
					t.Fatalf("entry %d = %+v; want %+v", index, got[index], want[index])
				}
			}
			for cut := range len(payload) {
				if parsed := parseElst(payload[:cut]); len(parsed) != 0 {
					t.Fatalf("accepted %d-byte truncated elst: %+v", cut, parsed)
				}
			}
		})
	}
}

func TestSummarizeMP4EditListBoundaries(t *testing.T) {
	tests := []struct {
		name           string
		entries        []mp4EditEntry
		movieTimescale uint32
		wantDuration   float64
		wantMediaTime  int64
	}{
		{
			name: "positive media time",
			entries: []mp4EditEntry{
				{duration: 3_000, mediaTime: 1_024, rate: 0x00010000},
			},
			movieTimescale: 1_000,
			wantDuration:   3,
			wantMediaTime:  1_024,
		},
		{
			name: "leading empty edit",
			entries: []mp4EditEntry{
				{duration: 1_000, mediaTime: -1, rate: 0x00010000},
				{duration: 3_000, mediaTime: 1_024, rate: 0x00010000},
			},
			movieTimescale: 1_000,
			wantDuration:   3,
			wantMediaTime:  1_024,
		},
		{
			name: "multiple media edits do not select a source offset",
			entries: []mp4EditEntry{
				{duration: 1_000, mediaTime: 0, rate: 0x00010000},
				{duration: 2_000, mediaTime: 2_000, rate: 0x00010000},
				{duration: 3_000, mediaTime: 4_000, rate: 0x00010000},
			},
			movieTimescale: 1_000,
			wantDuration:   6,
		},
		{
			name: "non-unit media rate unsupported",
			entries: []mp4EditEntry{
				{duration: 3_000, mediaTime: 1_024, rate: 0x00008000},
			},
			movieTimescale: 1_000,
		},
		{
			name: "zero duration",
			entries: []mp4EditEntry{
				{duration: 0, mediaTime: 1_024, rate: 0x00010000},
			},
			movieTimescale: 1_000,
		},
		{
			name: "zero timescale",
			entries: []mp4EditEntry{
				{duration: 3_000, mediaTime: 1_024, rate: 0x00010000},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			duration, mediaTime := summarizeMP4EditList(test.entries, test.movieTimescale)
			if duration != test.wantDuration || mediaTime != test.wantMediaTime {
				t.Fatalf("summary = %.9f/%d; want %.9f/%d", duration, mediaTime, test.wantDuration, test.wantMediaTime)
			}
		})
	}
}

func TestMP4EditListSourceDelayForms(t *testing.T) {
	positive := MP4Track{
		Timescale:          48_000,
		trackDurationTicks: 3_000,
		movieTimescale:     1_000,
		editList: []mp4EditEntry{
			{duration: 3_000, mediaTime: 1_024, rate: 0x00010000},
		},
	}
	if got := mp4EditSourceDelaySeconds(positive); math.Abs(got-(-float64(1_024)/48_000)) > 1e-12 {
		t.Fatalf("positive-media source delay = %.12f", got)
	}
	if got := mp4PresentationDurationSeconds(positive); got != 3 {
		t.Fatalf("positive-media presentation duration = %v; want 3", got)
	}

	empty := MP4Track{
		Timescale:          48_000,
		trackDurationTicks: 4_000,
		movieTimescale:     1_000,
		editList: []mp4EditEntry{
			{duration: 1_000, mediaTime: -1, rate: 0x00010000},
			{duration: 3_000, mediaTime: 0, rate: 0x00010000},
		},
	}
	if got := mp4EditSourceDelaySeconds(empty); got != 1 {
		t.Fatalf("empty-edit source delay = %v; want 1", got)
	}
	if got := mp4PresentationDurationSeconds(empty); got != 3 {
		t.Fatalf("empty-edit presentation duration = %v; want 3", got)
	}

	for _, track := range []MP4Track{
		{
			Timescale: 48_000, trackDurationTicks: 3_000, movieTimescale: 1_000,
			editList: []mp4EditEntry{{duration: 3_000, mediaTime: 1_024, rate: 0x00008000}},
		},
		{
			Timescale: 48_000, trackDurationTicks: 6_000, movieTimescale: 1_000,
			editList: []mp4EditEntry{
				{duration: 2_000, mediaTime: 0, rate: 0x00010000},
				{duration: 2_000, mediaTime: 2_000, rate: 0x00010000},
				{duration: 2_000, mediaTime: 4_000, rate: 0x00010000},
			},
		},
		{
			Timescale: 48_000, trackDurationTicks: 3_000, movieTimescale: 1_000,
			editList: []mp4EditEntry{{duration: 0, mediaTime: 1_024, rate: 0x00010000}},
		},
		{
			Timescale: 48_000, movieTimescale: 1_000,
			editList: []mp4EditEntry{
				{duration: 1_000, mediaTime: -1, rate: 0x00010000},
				{duration: 3_000, mediaTime: 0, rate: 0x00010000},
			},
		},
	} {
		if got := mp4EditSourceDelaySeconds(track); got != 0 {
			t.Fatalf("unsupported edit source delay = %v; want 0", got)
		}
	}
}

func TestMP4UneditedTrackKindsKeepPresentationTiming(t *testing.T) {
	for _, kind := range []StreamKind{StreamAudio, StreamVideo, StreamText, StreamMenu} {
		t.Run(string(kind), func(t *testing.T) {
			track := MP4Track{
				Kind:               kind,
				DurationSeconds:    4,
				trackDurationTicks: 4_000,
				movieTimescale:     1_000,
			}
			if got := mp4PresentationDurationSeconds(track); got != 4 {
				t.Fatalf("duration = %v; want 4", got)
			}
			if got := mp4EditSourceDelaySeconds(track); got != 0 {
				t.Fatalf("source delay = %v; want 0", got)
			}
		})
	}
}

func TestMP4PositiveAudioEditRetainsSourceTimeline(t *testing.T) {
	report, err := AnalyzeFile(filepath.Join("samples", "sample.mp4"))
	if err != nil {
		t.Fatalf("AnalyzeFile: %v", err)
	}

	var audio *Stream
	for index := range report.Streams {
		if report.Streams[index].Kind == StreamAudio {
			audio = &report.Streams[index]
			break
		}
	}
	if audio == nil {
		t.Fatal("audio stream not found")
	}

	media := buildJSONMedia(report)
	var audioFields []jsonKV
	for _, track := range media.Tracks {
		if jsonFieldValue(track.Fields, "@type") == string(StreamAudio) {
			audioFields = track.Fields
			break
		}
	}
	if audioFields == nil {
		t.Fatal("projected audio stream not found")
	}

	want := map[string]string{
		"Source_Duration":           "4.021",
		"Source_Duration_LastFrame": "-0.011",
		"FrameCount":                "188",
		"Source_FrameCount":         "189",
		"StreamSize":                "48301",
		"Source_StreamSize":         "48544",
	}
	for key, expected := range want {
		if got := jsonFieldValue(audioFields, key); got != expected {
			t.Errorf("%s = %q; want %q", key, got, expected)
		}
	}

	extra := canonicalSeedStructuredNode(audio, "extra")
	if extra == nil || extra.Kind != structuredObject {
		t.Fatal("audio extra object not found")
	}
	extraValues := make(map[string]string, len(extra.Object))
	for _, member := range extra.Object {
		extraValues[member.Key] = member.Value.Text
	}
	if got := extraValues["Source_Delay"]; got != "-21" {
		t.Errorf("Source_Delay = %q, want -21", got)
	}
	if got := extraValues["Source_Delay_Source"]; got != "Container" {
		t.Errorf("Source_Delay_Source = %q, want Container", got)
	}
}

func buildMP4ElstPayload(version byte, entries []mp4EditEntry) []byte {
	entrySize := 12
	if version == 1 {
		entrySize = 20
	}
	payload := make([]byte, 8+entrySize*len(entries))
	payload[0] = version
	binary.BigEndian.PutUint32(payload[4:8], uint32(len(entries)))
	offset := 8
	for _, entry := range entries {
		if version == 1 {
			binary.BigEndian.PutUint64(payload[offset:offset+8], entry.duration)
			binary.BigEndian.PutUint64(payload[offset+8:offset+16], uint64(entry.mediaTime))
			binary.BigEndian.PutUint32(payload[offset+16:offset+20], uint32(entry.rate))
			offset += 20
			continue
		}
		binary.BigEndian.PutUint32(payload[offset:offset+4], uint32(entry.duration))
		binary.BigEndian.PutUint32(payload[offset+4:offset+8], uint32(entry.mediaTime))
		binary.BigEndian.PutUint32(payload[offset+8:offset+12], uint32(entry.rate))
		offset += 12
	}
	return payload
}

func TestMP4FrameRateRatioAndBitRateAccounting(t *testing.T) {
	constant := MP4Track{Timescale: 29970, SampleDelta: 1000, SampleCount: 23833, SampleBytes: 488479041}
	rate := mp4FrameRate(constant, 0)
	numerator, denominator := rationalizeMP4FrameRate(constant, rate)
	if numerator != 29970 || denominator != 1000 {
		t.Fatalf("constant ratio = %d/%d, want 29970/1000", numerator, denominator)
	}

	variable := MP4Track{
		Timescale:           16000,
		SampleCount:         39473,
		sampleDurationTicks: 21073318,
		VariableDeltas:      true,
		SampleBytes:         23188175,
	}
	rate = mp4FrameRate(variable, 0)
	numerator, denominator = rationalizeMP4FrameRate(variable, rate)
	if numerator != 30000 || denominator != 1001 {
		t.Fatalf("variable ratio = %d/%d, want 30000/1001", numerator, denominator)
	}
	if got := mp4VideoBitRate(variable, rate); got != 0 {
		t.Fatalf("variable bitrate override = %v, want 0", got)
	}

	tests := []struct {
		track MP4Track
		rate  float64
		want  int64
	}{
		{track: constant, rate: 29.970, want: 4914100},
		{track: MP4Track{SampleCount: 4030, SampleBytes: 155572479}, rate: 23.976, want: 7404478},
		{track: MP4Track{SampleCount: 153048, SampleBytes: 12762247707}, rate: 24, want: 16010347},
		{track: MP4Track{SampleCount: 72016, SampleBytes: 2694272241}, rate: 25, want: 7482427},
	}
	for _, test := range tests {
		if got := int64(math.Round(mp4VideoBitRate(test.track, test.rate))); got != test.want {
			t.Errorf("bitrate = %d, want %d", got, test.want)
		}
	}
}

func TestMP4CanonicalDisplayAspectRatioKeepsContainerValue(t *testing.T) {
	facts := &mp4StructuredFacts{}
	facts.Set("DisplayAspectRatio", "1.367")
	seed := canonicalMP4VisualSampleSeed(
		[]Field{{Name: "Display aspect ratio", Value: "4:3"}},
		facts,
		mp4VisualCanonicalFacts{sampleType: "avc1"},
		resolveMP4VisualGeometry(mp4VisualGeometryInput{stsdWidth: 656, stsdHeight: 480}),
	)
	stream := Stream{Kind: StreamVideo, canonicalSeed: seed}
	if got, _ := canonicalSeedValue(stream, "DisplayAspectRatio"); got != "1.367" {
		t.Fatalf("structured DAR = %q, want 1.367", got)
	}
	if got, _ := canonicalSeedTextValue(stream, "Display aspect ratio"); got != "4:3" {
		t.Fatalf("display DAR = %q, want 4:3", got)
	}
}

func TestMP4DolbyVisionRawTextUsesFullDescriptors(t *testing.T) {
	builder := newCanonicalStreamBuilder(StreamVideo)
	builder.Text("Codec configuration box", "hvcC")
	track := MP4Track{
		hasDolbyVision:         true,
		hevcContainerMastering: true,
		dolbyVision: dolbyVisionConfig{
			versionMajor:    1,
			profile:         8,
			level:           6,
			rpuPresent:      true,
			blPresent:       true,
			compatibilityID: 6,
		},
	}
	applyMP4HEVCProbe(builder, hevcHDRInfo{hasMastering: true}, track)
	stream := builder.Snapshot(canonicalStreamPolicy{})
	wantHDR := formatDolbyVisionHDR(track.dolbyVision) +
		" / SMPTE ST 2086, Version HDR10, HDR10 compatible" +
		" / SMPTE ST 2086, Version HDR10, HDR10 compatible"
	if got, _ := canonicalSeedTextValue(stream, "HDR format"); got != wantHDR {
		t.Fatalf("HDR display = %q, want %q", got, wantHDR)
	}
	if got, _ := canonicalSeedTextValue(stream, "Codec configuration box"); got != "hvcC+dvvC" {
		t.Fatalf("configuration display = %q, want hvcC+dvvC", got)
	}
}

func TestRawTextMP4AspectRatioClassification(t *testing.T) {
	if got := rawTextValue(reportTables23, StreamVideo, "DisplayAspectRatio/String", "1.328", map[string]string{"CodecID": "vp09", "DisplayAspectRatio": "1.328"}, 0); got != "4:3" {
		t.Fatalf("near-4:3 display = %q, want 4:3", got)
	}
	if got := rawTextValue(reportTables23, StreamVideo, "DisplayAspectRatio/String", "1.85:1", map[string]string{"CodecID": "hvc1", "DisplayAspectRatio": "1.850"}, 0); got != "1.85:1" {
		t.Fatalf("cinema display = %q, want 1.85:1", got)
	}
}

func TestMP4MeasuredDensityAcrossProjectionsPreservesX264Targets(t *testing.T) {
	// 848x480 @ 25fps, 250 frames = 10s, 973,044 sample bytes -> 778,435 bps -> measured density 0.076.
	// Within-5% x264 target (790 kb/s -> 0.078) must keep density at measured 0.076 across all projections
	// while preserving BitRate/Nominal contracts. Outside-5% target (1000 kb/s) keeps separate BitRate_Nominal.
	buildMP4WithX264 := func(t *testing.T, x264Options string, totalBytes int) string {
		t.Helper()
		sps := buildH264SPSForGeometryTest(848, 480, false, 0, 0, 0, 0, 0, 0, 0)
		sei := lengthPrefixAVCNAL(buildX264SEINAL(x264Options))

		var ftyp, mdat, moov bytes.Buffer
		writeMP4Box(&ftyp, "ftyp", []byte("isom\x00\x00\x02\x00isomavc1"))

		// Put SEI in first sample in mdat right after ftyp + mdat header.
		writeMP4Box(&mdat, "mdat", sei)
		seiOffset := uint32(ftyp.Len() + 8)

		mvhd := make([]byte, 100)
		binary.BigEndian.PutUint32(mvhd[12:16], 1000)  // timescale
		binary.BigEndian.PutUint32(mvhd[16:20], 10000) // 10s
		writeMP4Box(&moov, "mvhd", mvhd)

		tkhd := make([]byte, 84)
		tkhd[3] = 3
		binary.BigEndian.PutUint32(tkhd[12:16], 1)
		binary.BigEndian.PutUint32(tkhd[20:24], 10000)
		for i, v := range identityMP4Matrix() {
			binary.BigEndian.PutUint32(tkhd[40+i*4:44+i*4], uint32(v))
		}
		binary.BigEndian.PutUint32(tkhd[76:80], 848<<16)
		binary.BigEndian.PutUint32(tkhd[80:84], 480<<16)

		mdhd := make([]byte, 24)
		binary.BigEndian.PutUint32(mdhd[12:16], 25000)  // timescale
		binary.BigEndian.PutUint32(mdhd[16:20], 250000) // 10s

		hdlr := make([]byte, 24)
		copy(hdlr[8:12], "vide")

		var avc1 bytes.Buffer
		entry := make([]byte, 78)
		binary.BigEndian.PutUint16(entry[6:8], 1)
		binary.BigEndian.PutUint16(entry[24:26], 848)
		binary.BigEndian.PutUint16(entry[26:28], 480)
		avc1.Write(entry)
		writeMP4Box(&avc1, "avcC", buildAVCCRecordForTest(sps))
		var stsd bytes.Buffer
		stsd.Write([]byte{0, 0, 0, 0, 0, 0, 0, 1})
		writeMP4Box(&stsd, "avc1", avc1.Bytes())

		stts := make([]byte, 16)
		binary.BigEndian.PutUint32(stts[4:8], 1)
		binary.BigEndian.PutUint32(stts[8:12], 250)
		binary.BigEndian.PutUint32(stts[12:16], 1000)

		stsc := make([]byte, 20)
		binary.BigEndian.PutUint32(stsc[4:8], 1)
		binary.BigEndian.PutUint32(stsc[8:12], 1)
		binary.BigEndian.PutUint32(stsc[12:16], 1)
		binary.BigEndian.PutUint32(stsc[16:20], 1)

		// 250 samples totaling totalBytes (sample 0 has len(sei), remaining 249 split the rest).
		stsz := make([]byte, 12+250*4)
		binary.BigEndian.PutUint32(stsz[8:12], 250)
		binary.BigEndian.PutUint32(stsz[12:16], uint32(len(sei)))
		rem := totalBytes - len(sei)
		for i := 1; i < 250; i++ {
			sz := rem / (250 - i)
			binary.BigEndian.PutUint32(stsz[12+i*4:16+i*4], uint32(sz))
			rem -= sz
		}

		stco := make([]byte, 12)
		binary.BigEndian.PutUint32(stco[4:8], 1)
		binary.BigEndian.PutUint32(stco[8:12], seiOffset)

		var stbl, minf, mdia, trak bytes.Buffer
		writeMP4Box(&stbl, "stsd", stsd.Bytes())
		writeMP4Box(&stbl, "stts", stts)
		writeMP4Box(&stbl, "stsc", stsc)
		writeMP4Box(&stbl, "stsz", stsz)
		writeMP4Box(&stbl, "stco", stco)
		writeMP4Box(&minf, "stbl", stbl.Bytes())
		writeMP4Box(&mdia, "mdhd", mdhd)
		writeMP4Box(&mdia, "hdlr", hdlr)
		writeMP4Box(&mdia, "minf", minf.Bytes())
		writeMP4Box(&trak, "tkhd", tkhd)
		writeMP4Box(&trak, "mdia", mdia.Bytes())
		writeMP4Box(&moov, "trak", trak.Bytes())

		var file bytes.Buffer
		file.Write(ftyp.Bytes())
		file.Write(mdat.Bytes())
		writeMP4Box(&file, "moov", moov.Bytes())
		path := filepath.Join(t.TempDir(), "x264-density.mp4")
		if err := os.WriteFile(path, file.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}

	cases := []struct {
		name            string
		x264Options     string
		wantJSONBitRate string
		wantJSONNominal string
		wantFriendlyBR  string
		wantNominalText string
	}{
		{
			name:            "within 5 percent keeps measured density across projections",
			x264Options:     "cabac=1 rc=abr bitrate=790",
			wantJSONBitRate: "790000",
			wantFriendlyBR:  "790 kb/s",
		},
		{
			name:            "outside 5 percent preserves separate nominal target",
			x264Options:     "cabac=1 rc=abr bitrate=1000",
			wantJSONBitRate: "778435",
			wantJSONNominal: "1000000",
			wantFriendlyBR:  "778 kb/s",
			wantNominalText: "1 000 kb/s",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report, err := AnalyzeFile(buildMP4WithX264(t, tc.x264Options, 973044))
			if err != nil {
				t.Fatal(err)
			}
			check := func(label string, target Report) {
				t.Helper()
				friendly := normalizeText(RenderText([]Report{target}))
				raw := normalizeText(RenderTextWithOptions([]Report{target}, TextRenderOptions{Language: "raw"}))
				csv := RenderCSV([]Report{target})
				html := RenderHTML([]Report{target})
				xmlOut := RenderXML([]Report{target})
				video := renderedJSONTrack(t, []Report{target}, StreamVideo)

				if want := padRight("Bits/(Pixel*Frame)", textLabelWidth) + ": 0.076\n"; !strings.Contains(friendly, want) {
					t.Errorf("%s friendly text missing %q:\n%s", label, want, friendly)
				}
				if want := padRawTextLabel("Bits-(Pixel*Frame)", 33) + ": 0.076\n"; !strings.Contains(raw, want) {
					t.Errorf("%s raw text missing %q:\n%s", label, want, raw)
				}
				if !strings.Contains(csv, "Bits/(Pixel*Frame),0.076\n") {
					t.Errorf("%s CSV missing 0.076:\n%s", label, csv)
				}
				if !strings.Contains(html, "<td>Bits/(Pixel*Frame)</td><td>0.076</td>") {
					t.Errorf("%s HTML missing 0.076:\n%s", label, html)
				}
				if want := padRawTextLabel("BitRate/String", 33) + ": 778 Kbps\n"; !strings.Contains(raw, want) {
					t.Errorf("%s raw text missing measured %q:\n%s", label, want, raw)
				}
				if got := video["BitRate"]; got != tc.wantJSONBitRate {
					t.Errorf("%s JSON BitRate = %v, want %q", label, got, tc.wantJSONBitRate)
				}
				if want := "<BitRate>" + tc.wantJSONBitRate + "</BitRate>"; !strings.Contains(xmlOut, want) {
					t.Errorf("%s XML missing %q:\n%s", label, want, xmlOut)
				}
				if tc.wantJSONNominal == "" {
					if _, ok := video["BitRate_Nominal"]; ok {
						t.Errorf("%s unexpected JSON BitRate_Nominal: %v", label, video["BitRate_Nominal"])
					}
				} else if got := video["BitRate_Nominal"]; got != tc.wantJSONNominal {
					t.Errorf("%s JSON BitRate_Nominal = %v, want %q", label, got, tc.wantJSONNominal)
				}
				if want := padRight("Bit rate", textLabelWidth) + ": " + tc.wantFriendlyBR + "\n"; !strings.Contains(friendly, want) {
					t.Errorf("%s friendly text missing %q:\n%s", label, want, friendly)
				}
				if tc.wantNominalText != "" {
					if want := padRight("Nominal bit rate", textLabelWidth) + ": " + tc.wantNominalText + "\n"; !strings.Contains(friendly, want) {
						t.Errorf("%s friendly text missing %q:\n%s", label, want, friendly)
					}
				}
			}
			check("canonical", report)

			edited := report
			edited.Streams = []Stream{cloneLegacyStream(report.Streams[0])}
			edited.Streams[0].Fields = append(edited.Streams[0].Fields, Field{Name: "Title", Value: "Edited"})
			check("legacy-rebuild", edited)

			if tc.wantJSONNominal == "" {
				explicit := report
				explicit.Streams = []Stream{cloneLegacyStream(report.Streams[0])}
				explicit.Streams[0].JSON["BitRate"] = "900000"
				explicitRaw := normalizeText(RenderTextWithOptions([]Report{explicit}, TextRenderOptions{Language: "raw"}))
				if want := padRawTextLabel("Bits-(Pixel*Frame)", 33) + ": 0.088\n"; !strings.Contains(explicitRaw, want) {
					t.Errorf("explicit BitRate edit raw text missing %q:\n%s", want, explicitRaw)
				}
				if got := renderedJSONTrack(t, []Report{explicit}, StreamVideo)["BitRate"]; got != "900000" {
					t.Errorf("explicit BitRate edit JSON BitRate = %v, want 900000", got)
				}

				deleted := report
				deleted.Streams = []Stream{cloneLegacyStream(report.Streams[0])}
				delete(deleted.Streams[0].JSON, "BitRate")
				if got, exists := renderedJSONTrack(t, []Report{deleted}, StreamVideo)["BitRate"]; exists {
					t.Errorf("explicit BitRate deletion kept JSON BitRate = %v", got)
				}

				second, err := AnalyzeFile(buildMP4WithX264(t, tc.x264Options, 987500))
				if err != nil {
					t.Fatal(err)
				}
				replaced := report
				replaced.Streams = []Stream{second.Streams[0]}
				replacedRaw := normalizeText(RenderTextWithOptions([]Report{replaced}, TextRenderOptions{Language: "raw"}))
				if want := padRawTextLabel("Bits-(Pixel*Frame)", 33) + ": 0.078\n"; !strings.Contains(replacedRaw, want) {
					t.Errorf("same-target replacement raw text missing %q:\n%s", want, replacedRaw)
				}
				if want := padRawTextLabel("BitRate/String", 33) + ": 790 Kbps\n"; !strings.Contains(replacedRaw, want) {
					t.Errorf("same-target replacement raw text missing %q:\n%s", want, replacedRaw)
				}
				if got := renderedJSONTrack(t, []Report{replaced}, StreamVideo)["BitRate"]; got != "790000" {
					t.Errorf("same-target replacement JSON BitRate = %v, want 790000", got)
				}
			}
		})
	}
}
