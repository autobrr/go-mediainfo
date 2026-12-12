package mediainfo

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var vorbisLibraries = func() map[string]encoderLibrary {
	libraries := make(map[string]encoderLibrary)
	for line := range strings.SplitSeq(vorbisLibraryCSV, "\n") {
		key, components, found := strings.Cut(line, ";")
		if !found {
			continue
		}
		version, date, _ := strings.Cut(components, ";")
		// The pinned table has two impossible calendar dates. Keep the
		// release identity, withhold the unsupported date.
		if _, err := time.Parse(time.DateOnly, date); err != nil {
			date = ""
		}
		libraries[key] = encoderLibrary{version: version, date: date}
	}
	return libraries
}()

func vorbisEncoderLibrary(vendor string, kind StreamKind) encoderLibrary {
	if int64(len(vendor)) > embeddedAssetMaxStringBytes {
		return encoderLibrary{}
	}
	vendor = sanitizeMatroskaTagValue(vendor)
	if kind != StreamAudio && strings.HasPrefix(vendor, "Xiph.Org libVorbis") {
		const defaultVendor = "Xiph.Org libVorbis I "
		if len(vendor) == len(defaultVendor)+8 && strings.HasPrefix(vendor, defaultVendor) && hasVorbisVendorDateSuffix(vendor) {
			if _, err := time.Parse("20060102", vendor[len(defaultVendor):]); err == nil {
				return encoderLibrary{}
			}
		}
		return encoderLibrary{raw: vendor}
	}
	library := vorbisLibraries[strings.ReplaceAll(vendor, ";", "")]
	library.raw = vendor
	if library.version == "" {
		name, date, hasMarker := strings.Cut(vendor, " I ")
		switch {
		case hasMarker:
			library.name, library.date = name, date
			if versionStart := vorbisTextOffset(date, 9); versionStart < len(date) {
				library.version = date[versionStart:]
				if !strings.Contains(library.version, "(") {
					library.version = strings.ReplaceAll(library.version, " ", ".")
					library.date = date[:vorbisTextOffset(date, 8)]
				}
			}
		case hasVorbisVendorDateSuffix(vendor):
			library.name, library.date = vendor[:len(vendor)-9], vendor[len(vendor)-8:]
			if pos := strings.LastIndexByte(library.name, ' '); pos >= 0 && pos < len(library.name)-2 && library.name[pos+1] >= '0' && library.name[pos+1] <= '9' {
				library.name, library.version = library.name[:pos], library.name[pos+1:]
			}
		default:
			_, bracket, _ := strings.Cut(vendor, "[")
			date, _, closed := strings.Cut(bracket, "]")
			switch {
			case strings.Contains(vendor, "aoTuV "):
				library.name = "aoTuV"
				_, tail, _ := strings.Cut(vendor, "aoTuV ")
				library.version, _, _ = strings.Cut(tail, "[")
			case strings.Contains(vendor, "Lancer "):
				library.name = "Lancer"
			}
			if closed && library.name != "" {
				library.date = date
			}
		}
		if library.version == "" {
			library.version = library.date
		}
		if utf8.RuneCountInString(library.date) == 8 {
			date, err := time.Parse("20060102", library.date)
			library.date = ""
			if err == nil {
				library.date = date.Format(time.DateOnly)
			}
		}
	}
	switch {
	case strings.HasPrefix(vendor, "BS; Lancer"):
		library.name = "Lancer"
	case strings.HasPrefix(vendor, "AO; aoTuV"):
		library.name = "aoTuV"
	case strings.Contains(vendor, "libTheora I"):
		library.name = "libTheora"
	case strings.Contains(vendor, "libVorbis I"):
		library.name = "libVorbis"
	case strings.Contains(vendor, "libFLAC"):
		library.name = "libFLAC"
	}
	return library
}

// vorbisTextOffset converts the reference's character positions to byte offsets.
func vorbisTextOffset(text string, count int) int {
	for offset := range text {
		if count == 0 {
			return offset
		}
		count--
	}
	return len(text)
}

func hasVorbisVendorDateSuffix(vendor string) bool {
	if len(vendor) <= 9 || vendor[len(vendor)-9] != ' ' {
		return false
	}
	date, _ := strconv.ParseUint(vendor[len(vendor)-8:], 10, 32)
	return date > 20000000
}

// Source: MediaInfoLib v23.04 (dd3501560d777cd18d274254c6d3bd1c6d72b432),
// Source/Resource/Text/DataBase/Library_VorbisCom.csv
// (SHA-256: 52b56058110dec78f2d7ebd84b9dbdea9783dbc98c1aa975f7dd698b813b707d,
// recorded in report_tables/23.04-sources.txt).
// License: report_tables/23.04-License.html.
const vorbisLibraryCSV = `Xiphophorus libVorbis I 20000508;1.0 Beta 1/2;2000-05-08
Xiphophorus libVorbis I 20001031;1.0 Beta 3;2000-10-31
Xiphophorus libVorbis I 20010225;1.0 Beta 4;2001-02-25
Xiphophorus libVorbis I 20010615;1.0 RC1;2000-16-15
Xiphophorus libVorbis I 20010813;1.0 RC2;2000-18-13
Xiphophorus libVorbis I 20010816 (gtune 1);1.0 RC2 (GTune 1);2001-08-16
Xiphophorus libVorbis I 20011014 (GTune 2);1.0 RC2 (GTune 2);2001-10-14
Xiphophorus libVorbis I 20011217;1.0 RC3;2001-12-17
Xiphophorus libVorbis I 20011231;1.0 RC3;2001-12-31
Xiph.Org libVorbis I 20020717;1.0;2002-07-17
Xiph.Org/Sjeng.Org libVorbis I 20020717 (GTune 3, beta 1);1.0 (GTune 3 Beta 1);2002-07-17
Xiph.Org libVorbis I 20030308;1.0.1 (CVS);2003-03-08
Xiph.Org libVorbis I 20030909;1.0.1;2003-09-09
Xiph.Org/Sjeng.Org libVorbis I 20030909 (GTune 3, beta 2) EXPERIMENTAL;1.0 (GTune 3 Beta 2);2003-09-09
Xiph.Org libVorbis I 20031230 (1.0.1);1.0.1 (CVS);2003-12-30
Xiph.Org/Sjeng.Org libVorbis I 20031230 (GTune 3, beta 2);1.0.1 (GTune 3 Beta 2);2003-12-30
AO aoTuV b2 [20040420] (based on Xiph.Org's 1.0.1);Beta 2;2004-04-20
Xiph.Org libVorbis I 20040629;1.1;2004-06-29
Xiph.Org libVorbis I 20040920;1.1 (with impulse_trigger_profile);2004-09-20
AO aoTuV b3 [20041120] (based on Xiph.Org's libVorbis);Beta 3;2004-11-20
Xiph.Org libVorbis I 20050304;1.1.1/1.1.2;2005-03-04
AO aoTuV b4 [20050617] (based on Xiph.Org's libVorbis);Beta 4;2005-06-17
BS Lancer [20050709] (based on aoTuV b4 [20050617]);(aoTuV Beta 4);2005-07-09
AO aoTuV b4a [20051105] (based on Xiph.Org's libVorbis);Beta 4.5;2005-11-05
AO aoTuV b4b [20051117] (based on Xiph.Org's libVorbis);Beta 4.51;2005-11-17
BS Lancer [20051121] (based on aoTuV b4b [20051117]);(aoTuV Beta 4.51);2005-11-21
AO aoTuV pre-beta5 [20060321] (based on Xiph.Org's libVorbis);Beta 5 (preBeta);2006-03-21
AO aoTuV b5 [20061024] (based on Xiph.Org's libVorbis);Beta 5;2006-10-24
Xiph.Org libVorbis I 20070622;1.2;2007-06-22`
