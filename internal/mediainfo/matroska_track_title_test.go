package mediainfo

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMatroskaTrackTitleTagFriendlyText(t *testing.T) {
	for _, tt := range []struct {
		name           string
		target         uint64
		containerTitle string
		titles         int
		expected       string
	}{
		{"specific target", 7, "", 1, "Tagged Title"},
		{"wildcard", 0, "", 2, "Tagged Title"},
		{"preserve container title", 7, "Container Title", 1, "Container Title"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			track := func(uid uint64, title string) []byte {
				entry := slices.Concat(buildMatroskaElement(mkvIDTrackType, []byte{2}), buildMatroskaElement(mkvIDTrackUID, encodeMatroskaUint(uid)), buildMatroskaElement(mkvIDCodecID, []byte("A_AAC")), buildMatroskaElement(mkvIDTrackLanguage, []byte("eng")))
				if title != "" {
					entry = append(entry, buildMatroskaElement(mkvIDTrackName, []byte(title))...)
				}
				return buildMatroskaElement(mkvIDTrackEntry, entry)
			}
			targets := buildMatroskaElement(mkvIDTagTargets, buildMatroskaElement(mkvIDTagTrackUID, encodeMatroskaUint(tt.target)))
			tag := buildMatroskaElement(mkvIDTag, append(targets, buildMatroskaSimpleTag("TITLE", "Tagged Title")...))
			segment := slices.Concat(buildMatroskaElement(mkvIDInfo, buildMatroskaElement(mkvIDTitle, []byte("General Title"))), buildMatroskaElement(mkvIDTracks, slices.Concat(track(7, tt.containerTitle), track(8, ""))), buildMatroskaElement(mkvIDTags, tag))
			path := filepath.Join(t.TempDir(), "titles.mkv")
			if err := os.WriteFile(path, append(buildMatroskaElement(mkvIDEBML, nil), buildMatroskaElement(mkvIDSegment, segment)...), 0600); err != nil {
				t.Fatal(err)
			}
			report, err := AnalyzeFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, rebuild := range []bool{false, true} {
				if rebuild {
					report.General.Fields = append(report.General.Fields, Field{Name: "Comment", Value: "rebuild"})
				}
				text := RenderText([]Report{report})
				raw := RenderTextWithOptions([]Report{report}, TextRenderOptions{Language: "raw"})
				jsonOutput := RenderJSON([]Report{report})
				if count := strings.Count(jsonOutput, `"Title":`); count != 1+tt.titles {
					t.Errorf("rebuild=%v JSON Title key count %d want %d:\n%s", rebuild, count, 1+tt.titles, jsonOutput)
				}
				xmlOutput := RenderXML([]Report{report})
				if count := strings.Count(xmlOutput, "<Title>"); count != 1+tt.titles {
					t.Errorf("rebuild=%v XML Title element count %d want %d:\n%s", rebuild, count, 1+tt.titles, xmlOutput)
				}
				row := padRight("Title", textLabelWidth) + ": " + tt.expected
				if got := strings.Count(text, row); got != tt.titles {
					t.Errorf("rebuild=%v friendly title count %d want %d:\n%s", rebuild, got, tt.titles, text)
				}
				if strings.Contains(text, "Tagged Title") && tt.containerTitle != "" {
					t.Errorf("container title replaced:\n%s", text)
				}
				if got := strings.Count(raw, padRawTextLabel("Title", 33)+": "+tt.expected); got != tt.titles {
					t.Errorf("rebuild=%v raw title count %d want %d:\n%s", rebuild, got, tt.titles, raw)
				}
				if !strings.Contains(text, "General Title") {
					t.Errorf("general title lost:\n%s", text)
				}
				for _, section := range strings.Split(text, "\n\n") {
					if strings.Contains(section, row) {
						titlePos := strings.Index(section, row)
						langPos := strings.Index(section, padRight("Language", textLabelWidth)+":")
						if langPos >= 0 && titlePos > langPos {
							t.Errorf("Title after Language:\n%s", section)
						}
					}
				}
			}
		})
	}
}
