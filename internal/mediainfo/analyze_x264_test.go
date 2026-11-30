package mediainfo

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindH264WritingLibraryZencoder(t *testing.T) {
	data := []byte("\x00\x00\x01\x06Zencoder Video Encoding System\x00")
	if got := findH264WritingLibrary(data); got != "Zencoder Video Encoding System" {
		t.Fatalf("findH264WritingLibrary()=%q", got)
	}
}

func TestMatroskaPreservesLongX264Settings(t *testing.T) {
	const wantSettings = "cabac=1 / ref=5 / deblock=1:-2:-2 / analyse=0x3:0x133 / me=tesa / subme=11 / " +
		"psy=1 / fade_compensate=0.00 / psy_rd=1.00:0.00 / mixed_ref=1 / me_range=40 / chroma_me=1 / " +
		"trellis=2 / 8x8dct=1 / cqm=0 / deadzone=21,11 / fast_pskip=0 / chroma_qp_offset=-2 / " +
		"threads=8 / lookahead_threads=2 / sliced_threads=0 / slices=4 / nr=0 / decimate=1 / interlaced=0 / " +
		"bluray_compat=0 / constrained_intra=0 / fgo=0 / bframes=8 / b_pyramid=2 / b_adapt=2 / " +
		"b_bias=0 / direct=3 / weightb=1 / open_gop=0 / weightp=2 / keyint=240 / keyint_min=24 / " +
		"scenecut=40 / intra_refresh=0 / rc_lookahead=60 / rc=2pass / mbtree=1 / bitrate=12000 / " +
		"ratetol=1.0 / qcomp=0.63 / qpmin=0 / qpmax=69 / qpstep=4 / cplxblur=20.0 / qblur=0.5 / " +
		"vbv_maxrate=40000 / vbv_bufsize=50000 / nal_hrd=none / filler=0 / ip_ratio=1.40 / " +
		"aq=1:1.00 / aq-sensitivity=10.00 / aq-factor=1.00:1.00:1.00 / aq2=0 / aq3=0"

	payload := []byte{0xdc, 0x45, 0xe9, 0xbd, 0xe6, 0xd9, 0x48, 0xb7, 0x96, 0x2c, 0xd8, 0x20, 0xd9, 0x23, 0xee, 0xef}
	payload = append(payload, "x264 - core 164 r3108 - H.264/MPEG-4 AVC codec - options: "...)
	payload = append(payload, strings.ReplaceAll(wantSettings, " / ", " ")...)
	payload = append(payload, 0)
	sei := []byte{0x06, 0x05}
	// An SEI payload size has one 0xff byte for each complete 255 bytes.
	for range len(payload) / 255 {
		sei = append(sei, 0xff)
	}
	sei = append(sei, byte(len(payload)%255))
	sei = append(sei, payload...)
	sei = append(sei, 0x80)
	frame := append(binary.BigEndian.AppendUint32(nil, uint32(len(sei))), sei...)

	avcConfig := []byte{
		0x01, 0x64, 0x00, 0x29, 0xff, 0xe1, 0x00, 0x1e,
		0x67, 0x64, 0x00, 0x29, 0xac, 0x72, 0x04, 0x40,
		0xb4, 0x3d, 0xbf, 0xf0, 0x00, 0x80, 0x00, 0x91,
		0x00, 0x00, 0x03, 0x03, 0xe9, 0x00, 0x00, 0xea,
		0x60, 0x8f, 0x18, 0x31, 0x84, 0x60, 0x01, 0x00,
		0x07, 0x68, 0xe8, 0x43, 0x82, 0xb2, 0xc8, 0xb0,
	}
	track := buildMatroskaElement(mkvIDTrackNumber, encodeMatroskaUint(1))
	track = append(track, buildMatroskaElement(mkvIDTrackType, encodeMatroskaUint(1))...)
	track = append(track, buildMatroskaElement(mkvIDCodecID, []byte("V_MPEG4/ISO/AVC"))...)
	track = append(track, buildMatroskaElement(mkvIDCodecPrivate, avcConfig)...)
	track = append(track, buildMatroskaVideoSettings(1920, 1080)...)
	tracks := buildMatroskaElement(mkvIDTracks, buildMatroskaElement(mkvIDTrackEntry, track))
	segment := append(buildMatroskaInfo(), tracks...)
	segment = append(segment, mkvClusterWithSimpleBlock(mkvBlockNoLace(frame))...)
	header := buildMatroskaElement(mkvIDEBML, buildMatroskaElement(mkvIDDocType, []byte("matroska")))
	path := filepath.Join(t.TempDir(), "long-x264-settings.mkv")
	if err := os.WriteFile(path, append(header, buildMatroskaElement(mkvIDSegment, segment)...), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := AnalyzeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	reports := []Report{report}
	assertMatroskaTextRow(t, RenderText(reports), "Encoding settings", wantSettings)

	var rendered struct {
		Media struct {
			Tracks []struct {
				Kind     string `json:"@type"`
				Settings string `json:"Encoded_Library_Settings"`
			} `json:"track"`
		} `json:"media"`
	}
	if err := json.Unmarshal([]byte(RenderJSON(reports)), &rendered); err != nil {
		t.Fatal(err)
	}
	for _, track := range rendered.Media.Tracks {
		if track.Kind == string(StreamVideo) {
			if track.Settings != wantSettings {
				t.Fatalf("Encoded_Library_Settings = %q, want %q", track.Settings, wantSettings)
			}
			return
		}
	}
	t.Fatal("missing Video track in JSON")
}

func TestMatroskaVideoHasX264Settings(t *testing.T) {
	x264Settings := "cabac=1 / ref=4 / deblock=1:0:0 / analyse=0x3:0x113 / me=hex / subme=7 / bitrate=5000 / vbv_maxrate=6000 / vbv_bufsize=12000"
	tests := []struct {
		name       string
		writingLib string
		settings   string
		want       bool
	}{
		{
			name:     "settings only x264",
			settings: x264Settings,
			want:     true,
		},
		{
			name:       "x264 library",
			writingLib: "x264 164",
			settings:   "bitrate=5000",
			want:       true,
		},
		{
			name:       "libx264 library",
			writingLib: "libx264",
			settings:   "bitrate=5000",
			want:       true,
		},
		{
			name:       "x264 token boundary",
			writingLib: "x264 - core 164",
			settings:   "bitrate=5000",
			want:       true,
		},
		{
			name:       "x264 adjacent name",
			writingLib: "x264foo",
			settings:   "bitrate=5000",
			want:       false,
		},
		{
			name:       "libx264 adjacent name",
			writingLib: "libx264foo",
			settings:   "bitrate=5000",
			want:       false,
		},
		{
			name:       "x265 library",
			writingLib: "x265 3.5",
			settings:   x264Settings,
			want:       false,
		},
		{
			name:     "x265 settings only",
			settings: "wpp / me=0 / bitrate=5000",
			want:     false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stream := Stream{Kind: StreamVideo}
			if tc.writingLib != "" {
				replaceCanonicalSeedFill(&stream, "Encoded_Library", tc.writingLib, "Writing library", tc.writingLib)
			}
			if tc.settings != "" {
				replaceCanonicalSeedFill(&stream, "Encoded_Library_Settings", tc.settings, "Encoding settings", tc.settings)
			}
			if got := matroskaVideoHasX264Settings(stream); got != tc.want {
				t.Fatalf("matroskaVideoHasX264Settings() = %v, want %v", got, tc.want)
			}
		})
	}
}
