package mediainfo

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestMatroskaHEVCX265CodecPrivatePropagatesToOutput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x265-hvcc.mkv")
	if err := os.WriteFile(path, buildMatroskaHEVCX265Sample(), 0o644); err != nil {
		t.Fatalf("write matroska fixture: %v", err)
	}

	report, err := AnalyzeFile(path)
	if err != nil {
		t.Fatalf("AnalyzeFile: %v", err)
	}

	stream := requireVideoStream(t, report)
	requireX265Fields(t, stream)
	requireX265JSON(t, report)
}

func TestMPEGTSHEVCX265AnnexBPropagatesToOutput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x265-annexb.ts")
	if err := os.WriteFile(path, buildMPEGTSHEVCX265Sample(), 0o644); err != nil {
		t.Fatalf("write ts fixture: %v", err)
	}

	report, err := AnalyzeFile(path)
	if err != nil {
		t.Fatalf("AnalyzeFile: %v", err)
	}

	stream := requireVideoStream(t, report)
	requireX265Fields(t, stream)
	requireX265JSON(t, report)
}

func requireVideoStream(t *testing.T, report Report) Stream {
	t.Helper()
	for _, stream := range report.Streams {
		if stream.Kind == StreamVideo {
			return stream
		}
	}
	t.Fatalf("missing video stream: %+v", report.Streams)
	return Stream{}
}

func requireX265Fields(t *testing.T, stream Stream) {
	t.Helper()
	if got := findField(stream.Fields, "Format"); got != "HEVC" {
		t.Fatalf("Format = %q, want HEVC", got)
	}
	if got := findField(stream.Fields, "Writing library"); got != "x265 9.9" {
		t.Fatalf("Writing library = %q, want x265 9.9", got)
	}
	if got := findField(stream.Fields, "Encoding settings"); got != "wpp / me=0" {
		t.Fatalf("Encoding settings = %q, want wpp / me=0", got)
	}
}

func requireX265JSON(t *testing.T, report Report) {
	t.Helper()
	payload := buildJSONPayload(report)
	var video jsonTrackOut
	for _, track := range payload.Media.Tracks {
		if jsonFieldValue(track.Fields, "@type") == string(StreamVideo) {
			video = track
			break
		}
	}
	if len(video.Fields) == 0 {
		t.Fatalf("missing video JSON track")
	}
	if got := jsonFieldValue(video.Fields, "Encoded_Library"); got != "x265 - 9.9" {
		t.Fatalf("Encoded_Library = %q, want x265 - 9.9", got)
	}
	if got := jsonFieldValue(video.Fields, "Encoded_Library_Name"); got != "x265" {
		t.Fatalf("Encoded_Library_Name = %q, want x265", got)
	}
	if got := jsonFieldValue(video.Fields, "Encoded_Library_Version"); got != "9.9" {
		t.Fatalf("Encoded_Library_Version = %q, want 9.9", got)
	}
	if got := jsonFieldValue(video.Fields, "Encoded_Library_Settings"); got != "wpp / me=0" {
		t.Fatalf("Encoded_Library_Settings = %q, want wpp / me=0", got)
	}
	requireJSONOrder(t, video.Fields, "Encoded_Library", "Encoded_Library_Name", "Encoded_Library_Version", "Encoded_Library_Settings")
}

func requireJSONOrder(t *testing.T, fields []jsonKV, keys ...string) {
	t.Helper()
	last := -1
	for _, key := range keys {
		found := -1
		for i, field := range fields {
			if field.Key == key {
				found = i
				break
			}
		}
		if found < 0 {
			t.Fatalf("missing JSON key %q in %+v", key, fields)
		}
		if found <= last {
			t.Fatalf("JSON key %q at %d, want after %d", key, found, last)
		}
		last = found
	}
}

func buildMatroskaHEVCX265Sample() []byte {
	track := buildMatroskaElement(mkvIDTrackNumber, encodeMatroskaUint(1))
	track = append(track, buildMatroskaElement(mkvIDTrackUID, encodeMatroskaUint(1))...)
	track = append(track, buildMatroskaElement(mkvIDTrackType, encodeMatroskaUint(1))...)
	track = append(track, buildMatroskaElement(mkvIDCodecID, []byte("V_MPEGH/ISO/HEVC"))...)
	track = append(track, buildMatroskaElement(mkvIDCodecPrivate, buildHEVCConfigWithX265SEI())...)
	track = append(track, buildMatroskaVideoSettings(320, 240)...)
	tracks := buildMatroskaElement(mkvIDTracks, buildMatroskaElement(mkvIDTrackEntry, track))

	cluster := mkvClusterWithSimpleBlock(mkvBlockNoLace([]byte{0}))
	segment := append(buildMatroskaInfo(), tracks...)
	segment = append(segment, cluster...)
	return append(buildMatroskaElement(mkvIDEBML, buildMatroskaElement(mkvIDDocType, []byte("matroska"))), buildMatroskaElement(mkvIDSegment, segment)...)
}

func buildMPEGTSHEVCX265Sample() []byte {
	const (
		pmtPID   = uint16(0x0100)
		videoPID = uint16(0x0101)
	)
	data := make([]byte, 0, 188*5)
	data = append(data, tsPacket(0, true, buildPATSection(pmtPID))...)
	data = append(data, tsPacket(pmtPID, true, buildPMTSection(videoPID))...)
	pes := append([]byte{0x00, 0x00, 0x01, 0xE0, 0x00, 0x00, 0x80, 0x00, 0x00}, buildAnnexBX265SEI()...)
	data = append(data, tsPacket(videoPID, true, pes)...)
	data = append(data, tsPacket(0x1FFF, false, nil)...)
	data = append(data, tsPacket(0x1FFF, false, nil)...)
	return data
}

func buildHEVCConfigWithX265SEI() []byte {
	nal := buildX265SEINAL()
	cfg := make([]byte, 23)
	cfg[1] = 0x01           // Main profile
	cfg[12] = 0x78          // Level 4
	cfg[16] = 0x01          // 4:2:0
	cfg[21] = 0x00          // one-byte NAL lengths in samples
	cfg[22] = 0x01          // numOfArrays
	cfg = append(cfg, 0x27) // array_completeness/type: NAL_unit_type 39
	cfg = append(cfg, 0x00, 0x01)
	cfg = append(cfg, byte(len(nal)>>8), byte(len(nal)))
	cfg = append(cfg, nal...)
	return cfg
}

func buildAnnexBX265SEI() []byte {
	out := []byte{0x00, 0x00, 0x01}
	out = append(out, buildX265SEINAL()...)
	return out
}

func buildX265SEINAL() []byte {
	uuid := []byte{0x2C, 0xA2, 0xDE, 0x09, 0xB5, 0x17, 0x47, 0xDB, 0xBB, 0x55, 0xA4, 0xFE, 0x7F, 0xC2, 0xFC, 0x4E}
	text := "x265 (build 1) - 9.9 - H.265/HEVC codec - c - u - options: wpp 320 bitdepth=8 fps=2 me=0"
	payload := append(append([]byte{}, uuid...), []byte(text)...)
	if len(payload) > 254 {
		panic("x265 SEI test payload too large")
	}
	nal := []byte{0x4E, 0x01, 0x05, byte(len(payload))}
	nal = append(nal, payload...)
	return nal
}

func buildPATSection(pmtPID uint16) []byte {
	section := []byte{
		0x00,
		0x00, 0x01,
		0x00, 0x01,
		0xC1,
		0x00,
		0x00,
		0x00, 0x01,
		byte(0xE0 | (pmtPID >> 8)), byte(pmtPID),
		0x00, 0x00, 0x00, 0x00,
	}
	sectionLen := len(section) - 3
	section[1] = 0xB0 | byte(sectionLen>>8)
	section[2] = byte(sectionLen)
	return append([]byte{0x00}, section...)
}

func buildPMTSection(videoPID uint16) []byte {
	section := []byte{
		0x02,
		0x00, 0x01,
		0x00, 0x01,
		0xC1,
		0x00,
		0x00,
		byte(0xE0 | (videoPID >> 8)), byte(videoPID),
		0xF0, 0x00,
		0x24, byte(0xE0 | (videoPID >> 8)), byte(videoPID), 0xF0, 0x00,
		0x00, 0x00, 0x00, 0x00,
	}
	sectionLen := len(section) - 3
	section[1] = 0xB0 | byte(sectionLen>>8)
	section[2] = byte(sectionLen)
	return append([]byte{0x00}, section...)
}

func tsPacket(pid uint16, payloadStart bool, payload []byte) []byte {
	packet := make([]byte, 188)
	for i := range packet {
		packet[i] = 0xFF
	}
	packet[0] = 0x47
	packet[1] = byte(pid >> 8)
	if payloadStart {
		packet[1] |= 0x40
	}
	packet[2] = byte(pid)
	packet[3] = 0x10
	copy(packet[4:], payload)
	return packet
}

// hevcEncoderEvidenceCases follow a generic unregistered-SEI encoder with
// later in-band encoder evidence. Settings belong to the identity that
// supplied them.
var hevcEncoderEvidenceCases = []struct {
	name, later                  string
	library, libName, libVersion string
	settings                     string
}{
	{name: "generic only", library: "CustomTool", libName: "CustomTool", settings: "generic-value=1"},
	{name: "x265 replacement", later: "x265 - 9.9", library: "x265 - 9.9", libName: "x265", libVersion: "9.9"},
	{name: "same identity", later: "CustomTool", library: "CustomTool", libName: "CustomTool", settings: "generic-value=1"},
	{name: "generic replacement", later: "NextTool - options: second=1", library: "NextTool", libName: "NextTool", settings: "second=1"},
	{name: "x265 replacement with settings", later: "x265 - 9.9 - options: new-value=1", library: "x265 - 9.9", libName: "x265", libVersion: "9.9", settings: "new-value=1"},
}

const hevcGenericEncoderSEI = "CustomTool - options: generic-value=1"

func hevcUserDataSEINAL(text string) []byte {
	payload := append([]byte{0x2C, 0xA2, 0xDE, 0x09, 0xB5, 0x17, 0x47, 0xDB, 0xBB, 0x55, 0xA4, 0xFE, 0x7F, 0xC2, 0xFC, 0x4E}, text...)
	return append([]byte{0x4E, 0x01, 0x05, byte(len(payload))}, payload...)
}

func assertHEVCEncoderEvidence(t *testing.T, fields map[string]string, library, name, version, settings string) {
	t.Helper()
	for key, want := range map[string]string{"Encoded_Library": library, "Encoded_Library_Name": name, "Encoded_Library_Version": version, "Encoded_Library_Settings": settings} {
		if got := fields[key]; got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func analyzedHEVCEncoderFields(t *testing.T, name string, data []byte) map[string]string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := AnalyzeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]string{}
	for _, field := range requireJSONVideoTrack(t, report).Fields {
		fields[field.Key] = jsonFieldValue([]jsonKV{field}, field.Key)
	}
	return fields
}

func requireJSONVideoTrack(t *testing.T, report Report) jsonTrackOut {
	t.Helper()
	for _, track := range buildJSONPayload(report).Media.Tracks {
		if jsonFieldValue(track.Fields, "@type") == string(StreamVideo) {
			return track
		}
	}
	t.Fatal("missing video JSON track")
	return jsonTrackOut{}
}

func TestMPEGTSHEVCEncoderSettingsFollowIdentityAcrossPES(t *testing.T) {
	const pmtPID, videoPID = 0x0100, 0x0101
	for _, test := range hevcEncoderEvidenceCases {
		t.Run(test.name, func(t *testing.T) {
			pes := func(text string) []byte {
				return append([]byte{0, 0, 1, 0xE0, 0, 0, 0x80, 0, 0, 0, 0, 1}, hevcUserDataSEINAL(text)...)
			}
			data := append(tsPacket(0, true, buildPATSection(pmtPID)), tsPacket(pmtPID, true, buildPMTSection(videoPID))...)
			data = append(data, tsPacket(videoPID, true, pes(hevcGenericEncoderSEI))...)
			if test.later != "" {
				data = append(data, tsPacket(videoPID, true, pes(test.later))...)
			}
			data = append(data, tsPacket(0x1FFF, false, nil)...)
			assertHEVCEncoderEvidence(t, analyzedHEVCEncoderFields(t, "hevc.ts", data), test.library, test.libName, test.libVersion, test.settings)
		})
	}
}

func TestMPEGTSEncoderUsesLaterATEMEMessage(t *testing.T) {
	entry := tsStream{kind: StreamVideo, format: "HEVC"}
	for _, text := range []string{"ATEME Titan File 1", "ATEME Titan File 2"} {
		nal := hevcUserDataSEINAL(text)
		binary.BigEndian.PutUint64(nal[4:12], atemeUserDataUUIDHi)
		entry.pesData = append([]byte{0, 0, 1}, nal...)
		processPES(&entry)
	}
	if entry.encoder.raw != "ATEME Titan File 2" || entry.encoder.version != "2" || entry.encoding != "" {
		t.Fatalf("encoder = %+v, settings = %q", entry.encoder, entry.encoding)
	}
}

func TestMatroskaHEVCEncoderSettingsFollowInBandIdentity(t *testing.T) {
	build := func(later string, tags ...[]byte) []byte {
		sei := hevcUserDataSEINAL(hevcGenericEncoderSEI)
		private := append(buildHEVCConfigWithX265SEI()[:23], 0x27, 0x00, 0x01, byte(len(sei)>>8), byte(len(sei)))
		private = append(private, sei...)
		track := buildMatroskaElement(mkvIDTrackNumber, encodeMatroskaUint(1))
		track = append(track, buildMatroskaElement(mkvIDTrackUID, encodeMatroskaUint(7))...)
		track = append(track, buildMatroskaElement(mkvIDTrackType, encodeMatroskaUint(1))...)
		track = append(track, buildMatroskaElement(mkvIDCodecID, []byte("V_MPEGH/ISO/HEVC"))...)
		track = append(track, buildMatroskaElement(mkvIDCodecPrivate, private)...)
		track = append(track, buildMatroskaVideoSettings(320, 240)...)
		segment := append(buildMatroskaInfo(), buildMatroskaElement(mkvIDTracks, buildMatroskaElement(mkvIDTrackEntry, track))...)
		block := []byte{0}
		if later != "" {
			nal := hevcUserDataSEINAL(later)
			block = append([]byte{byte(len(nal))}, nal...)
		}
		segment = append(segment, mkvClusterWithSimpleBlock(mkvBlockNoLace(block))...)
		if len(tags) > 0 {
			segment = append(segment, buildMatroskaElement(mkvIDTags, tags[0])...)
		}
		return append(buildMatroskaElement(mkvIDEBML, buildMatroskaElement(mkvIDDocType, []byte("matroska"))), buildMatroskaElement(mkvIDSegment, segment)...)
	}
	for _, test := range hevcEncoderEvidenceCases {
		t.Run(test.name, func(t *testing.T) {
			assertHEVCEncoderEvidence(t, analyzedHEVCEncoderFields(t, "hevc.mkv", build(test.later)), test.library, test.libName, test.libVersion, test.settings)
		})
	}
	t.Run("track tag settings remain fallback", func(t *testing.T) {
		data := build("x265 - 9.9", buildMatroskaEncoderTag(7, "TagTool", "tag-value=1"))
		assertHEVCEncoderEvidence(t, analyzedHEVCEncoderFields(t, "hevc.mkv", data), "x265 - 9.9", "x265", "9.9", "tag-value=1")
	})
}

func TestMP4HEVCEncoderSettingsFollowInBandIdentity(t *testing.T) {
	for _, test := range hevcEncoderEvidenceCases {
		t.Run(test.name, func(t *testing.T) {
			entry := parseVisualSampleEntry(buildHEVCSampleEntry(buildHVCCRecord(hevcSPS8bit, hevcUserDataSEINAL(hevcGenericEncoderSEI))), "hvc1")
			track := MP4Track{hevcSEI: entry.hevcSEI, hevcNALLengthSize: entry.nalLengthSize}
			var sample []byte
			if test.later != "" {
				nal := hevcUserDataSEINAL(test.later)
				sample = append([]byte{0, 0, 0, byte(len(nal))}, nal...)
				track.SampleSizeHead, track.chunkOffsetsHead = []uint32{uint32(len(sample))}, []uint64{0}
			}
			builder := newCanonicalStreamBuilder(StreamVideo)
			builder.ImportCanonicalSeed(entry.canonicalSeed)
			hdr, _ := probeMP4HEVC(bytes.NewReader(sample), track)
			applyMP4HEVCProbe(builder, hdr, track)
			stream := builder.Snapshot(canonicalStreamPolicy{})
			fields := map[string]string{}
			for _, key := range []fieldName{"Encoded_Library", "Encoded_Library_Name", "Encoded_Library_Version", "Encoded_Library_Settings"} {
				fields[string(key)], _ = canonicalSeedValue(stream, key)
			}
			assertHEVCEncoderEvidence(t, fields, test.library, test.libName, test.libVersion, test.settings)
		})
	}
}
