package mediainfo

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestMatroskaSegmentApplicationNTermination(t *testing.T) {
	for _, tt := range []struct{ name, mux, app, suffix string }{
		{"plain", "libmkv v1.23", "mkvmerge v89.0", ""},
		{"empty terminated", "", "", "\x00unused"},
		{"padded", "libmkv v1.23", "mkvmerge v89.0", "\x00\x00"},
		{"unused bytes", "libmkv v1.23", "mkvmerge v89.0", "\x00unused"},
		{"ordinary spaces", " mUx tool  ", " mkvmerge v89.0  ", ""},
		{"spaces and padding", " mUx tool  ", " mkvmerge v89.0  ", "\x00unused"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			segmentInfo := func(suffix string) []byte {
				payload := buildMatroskaElement(mkvIDMuxingApp, []byte(tt.mux+suffix))
				payload = append(payload, buildMatroskaElement(mkvIDWritingApp, []byte(tt.app+suffix))...)
				return append(payload, buildMatroskaElement(mkvIDTitle, []byte("title after applications"))...)
			}
			parsed, ok := parseMatroskaInfo(segmentInfo(tt.suffix))
			if !ok || findField(parsed.Fields, "Writing library") != tt.mux || findField(parsed.Fields, "Writing application") != tt.app || findField(parsed.Fields, "Title") != "title after applications" {
				t.Errorf("Segment fields = %+v, want application values and following title intact", parsed.Fields)
			}
			for _, field := range parsed.Fields {
				if (field.Name == "Writing application" && tt.app == "") || (field.Name == "Writing library" && tt.mux == "") {
					t.Errorf("unexpected empty application field: %+v", field)
				}
			}
			buildReport := func(suffix string) Report {
				t.Helper()
				segment := buildMatroskaElement(mkvIDInfo, segmentInfo(suffix))
				segment = append(segment, buildMatroskaVideoTrackWithUID(42)...)
				segment = append(segment, buildMatroskaElement(mkvIDTags, buildMatroskaGeneralEncoderTag("separate General vendor", ""))...)
				path := filepath.Join(t.TempDir(), "apps.mkv")
				if err := os.WriteFile(path, append(buildMatroskaElement(mkvIDEBML, nil), buildMatroskaElement(mkvIDSegment, segment)...), 0600); err != nil {
					t.Fatal(err)
				}
				report, err := AnalyzeFile(path)
				if err != nil {
					t.Fatal(err)
				}
				return report
			}
			plain, padded := buildReport(""), buildReport(tt.suffix)
			for _, rebuild := range []bool{false, true} {
				if rebuild {
					plain.General.Fields = append(plain.General.Fields, Field{Name: "Comment", Value: "rebuild"})
					padded.General.Fields = append(padded.General.Fields, Field{Name: "Comment", Value: "rebuild"})
				}
				appFields := func(report Report) map[string]any {
					result := map[string]any{}
					for key, v := range renderedJSONTrack(t, []Report{report}, StreamGeneral) {
						if strings.HasPrefix(key, "Encoded_Application") || strings.HasPrefix(key, "Encoded_Library") {
							result[key] = v
						}
					}
					return result
				}
				want, got := appFields(plain), appFields(padded)
				if (tt.mux != "" && tt.app != "" && len(want) < 2) || !reflect.DeepEqual(got, want) {
					t.Errorf("structured app fields = %v, want %v", got, want)
				}
				for _, lang := range []string{"", "raw"} {
					appRows := func(report Report) []string {
						var result []string
						for _, line := range strings.Split(RenderTextWithOptions([]Report{report}, TextRenderOptions{Language: lang}), "\n") {
							field, _, _ := strings.Cut(line, ":")
							if strings.TrimSpace(field) == "Writing application" || strings.TrimSpace(field) == "Writing library" || strings.HasPrefix(field, "Encoded_Application") || strings.HasPrefix(field, "Encoded_Library") {
								result = append(result, line)
							}
						}
						return result
					}
					want, got := appRows(plain), appRows(padded)
					if (tt.mux != "" && tt.app != "" && len(want) < 2) || !reflect.DeepEqual(got, want) {
						t.Errorf("text %q app rows = %q, want %q", lang, got, want)
					}
				}
			}
		})
	}
}
