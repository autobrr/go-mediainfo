package mediainfo

import (
	"bytes"
	"encoding/binary"
	"strings"
)

// matroskaVorbisInfo holds identification-header bitrates and selected comment
// metadata exposed by MediaInfo.
type matroskaVorbisInfo struct {
	maximumBitRate int64
	nominalBitRate int64
	minimumBitRate int64
	vendor         string
	encoder        string
	applicationURL string
}

// parseMatroskaVorbisPrivate decodes Matroska-laced Vorbis identification and
// comment headers. A valid identification header is sufficient for success.
func parseMatroskaVorbisPrivate(data []byte) (matroskaVorbisInfo, bool) {
	ident, comment := matroskaXiphPrivatePackets(data)
	if len(ident) < 30 || ident[0] != 1 || string(ident[1:7]) != "vorbis" {
		return matroskaVorbisInfo{}, false
	}
	info := matroskaVorbisInfo{
		maximumBitRate: int64(int32(binary.LittleEndian.Uint32(ident[16:20]))),
		nominalBitRate: int64(int32(binary.LittleEndian.Uint32(ident[20:24]))),
		minimumBitRate: int64(int32(binary.LittleEndian.Uint32(ident[24:28]))),
	}
	if len(comment) < 11 || comment[0] != 3 || string(comment[1:7]) != "vorbis" {
		return info, true
	}
	var pairs []flacTagKV
	info.vendor, pairs = parseVorbisCommentPairs(comment[7:])
	for _, pair := range pairs {
		name, value := pair.Key, pair.Val
		if value == "" {
			continue
		}
		switch strings.ToUpper(strings.TrimSpace(name)) {
		case "ENCODER", "ENCODED_BY", "ENCODED-USING", "ENCODED_USING":
			if info.encoder == "" {
				info.encoder = strings.TrimSpace(value)
			}
		case "ENCODER_URL", "ENCODED_USING_URL", "ENCODED-USING-URL":
			if info.applicationURL == "" {
				info.applicationURL = strings.TrimSpace(value)
			}
		}
	}
	if info.applicationURL == "" && strings.Contains(strings.ToLower(info.encoder), "besweet") {
		info.applicationURL = "http://DSPguru.doom9.org"
	}
	return info, true
}

func matroskaXiphPrivatePackets(data []byte) ([]byte, []byte) {
	if len(data) < 3 || data[0] != 2 {
		return nil, nil
	}
	pos := 1
	readLaceSize := func() (int, bool) {
		total := 0
		for pos < len(data) {
			value := int(data[pos])
			pos++
			if value > len(data)-total {
				return 0, false
			}
			total += value
			if value != 0xff {
				return total, true
			}
		}
		return 0, false
	}
	identSize, ok := readLaceSize()
	if !ok {
		return nil, nil
	}
	commentSize, ok := readLaceSize()
	if !ok || identSize > len(data)-pos || commentSize > len(data)-pos-identSize {
		return nil, nil
	}
	ident := data[pos : pos+identSize]
	comment := data[pos+identSize : pos+identSize+commentSize]
	return ident, comment
}

func parseMatroskaTheoraVendor(data []byte) string {
	ident, comment := matroskaXiphPrivatePackets(data)
	if !bytes.HasPrefix(ident, []byte("\x80theora")) || !bytes.HasPrefix(comment, []byte("\x81theora")) {
		return ""
	}
	vendor, _ := parseVorbisCommentPairs(comment[7:])
	return vendor
}
