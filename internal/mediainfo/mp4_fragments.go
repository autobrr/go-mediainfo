package mediainfo

import (
	"encoding/binary"
	"io"
	"math/bits"
	"sort"
)

type mp4FragmentDefaults struct {
	description, size uint32
}

type mp4FragmentSample struct {
	offset int64
	size   uint32
}

type mp4ByteRange struct {
	start, end int64
}

func parseMP4FragmentDefaults(mvex []byte) map[uint32]mp4FragmentDefaults {
	defaults := make(map[uint32]mp4FragmentDefaults)
	for pos := int64(0); pos < int64(len(mvex)); {
		size, typ, header := readMP4BoxHeaderFrom(mvex, pos)
		if size <= 0 {
			break
		}
		if data := sliceBox(mvex, pos+header, size-header); typ == "trex" && len(data) >= 24 && data[0] == 0 {
			id := binary.BigEndian.Uint32(data[4:8])
			defaults[id] = mp4FragmentDefaults{binary.BigEndian.Uint32(data[8:12]), binary.BigEndian.Uint32(data[16:20])}
		}
		pos += size
	}
	return defaults
}

// collectFragmentSamples indexes only the bounded codec probe window.
// Fragment offsets must resolve inside a local mdat before they can be used.
func (info *MP4Info) collectFragmentSamples(r io.ReaderAt, fileSize int64) {
	if len(info.fragmentDefaults) == 0 {
		return
	}
	tracks := make(map[uint32]*MP4Track)
	for i := range info.Tracks {
		track := &info.Tracks[i]
		isVP9 := track.Kind == StreamVideo && track.Format == "VP9"
		// HEVC needs its samples only when hvcC leaves the SPS in-band.
		isInbandHEVC := track.hevcNALLengthSize > 0 && track.visualGeometry.sps.Width == 0
		if track.ID != 0 && (track.avcNALLengthSize > 0 || isVP9 || isInbandHEVC) && len(track.SampleSizeHead) < mp4SampleSizeHeadMax {
			tracks[track.ID] = track
		}
	}
	if len(tracks) == 0 {
		return
	}
	var media []mp4ByteRange
	var moofOffset, moofData, moofSize int64
	budget := int64(mp4CodecProbeBytes)
	consume := func() bool {
		if moofSize <= 0 {
			return true
		}
		if moofSize > budget {
			return false
		}
		budget -= moofSize
		buf := make([]byte, moofSize)
		if _, err := r.ReadAt(buf, moofData); err != nil {
			return false
		}
		info.collectMP4Fragment(buf, moofOffset, fileSize, media, tracks)
		return len(tracks) != 0
	}
	const maxFragmentProbeBoxes = 4096
	var offset int64
	for range maxFragmentProbeBoxes {
		size, typ, header, ok := readMP4BoxHeader(r, offset, fileSize)
		if !ok {
			break
		}
		switch typ {
		case "moof":
			if !consume() {
				return
			}
			moofOffset, moofData, moofSize = offset, offset+header, size-header
		case "mdat":
			media = append(media, mp4ByteRange{start: offset + header, end: offset + size})
		}
		offset += size
	}
	consume()
}

func (info *MP4Info) collectMP4Fragment(buf []byte, moofOffset, fileSize int64, media []mp4ByteRange, tracks map[uint32]*MP4Track) {
	implicitBase := moofOffset
	for pos := int64(0); pos < int64(len(buf)); {
		size, typ, header := readMP4BoxHeaderFrom(buf, pos)
		if size <= 0 {
			return
		}
		if typ == "traf" {
			implicitBase = info.collectMP4FragmentTrack(sliceBox(buf, pos+header, size-header), implicitBase, moofOffset, fileSize, media, tracks)
		}
		pos += size
	}
}

func (info *MP4Info) collectMP4FragmentTrack(traf []byte, implicitBase, moofOffset, fileSize int64, media []mp4ByteRange, tracks map[uint32]*MP4Track) int64 {
	var tfhd []byte
	for pos := int64(0); pos < int64(len(traf)); {
		size, typ, header := readMP4BoxHeaderFrom(traf, pos)
		if size <= 0 {
			return -1
		}
		if typ == "tfhd" {
			tfhd = traf[pos+header : pos+size]
			traf = traf[pos+size:]
			break
		}
		pos += size
	}
	if len(tfhd) < 8 || tfhd[0] != 0 {
		return -1
	}
	flags := binary.BigEndian.Uint32(tfhd[:4])
	id := binary.BigEndian.Uint32(tfhd[4:8])
	defaults := info.fragmentDefaults[id]
	base := implicitBase
	optional := tfhd[8:]
	if len(optional) < 4*bits.OnesCount32(flags&0x3a)+8*int(flags&1) {
		return -1
	}
	if flags&1 != 0 {
		base = int64(binary.BigEndian.Uint64(optional[:8]))
		optional = optional[8:]
	} else if flags&0x020000 != 0 {
		base = moofOffset
	}
	if base < 0 || base > fileSize {
		return -1
	}
	if flags&2 != 0 {
		defaults.description = binary.BigEndian.Uint32(optional[:4])
		optional = optional[4:]
	}
	if flags&8 != 0 {
		optional = optional[4:] // default sample duration
	}
	if flags&0x10 != 0 {
		defaults.size = binary.BigEndian.Uint32(optional[:4])
	}
	track := tracks[id]
	end, dataEnd := base, int64(-1)
	for pos := int64(0); pos < int64(len(traf)); {
		size, typ, header := readMP4BoxHeaderFrom(traf, pos)
		if size <= 0 {
			return -1
		}
		if typ == "trun" {
			var ok bool
			end, ok = collectMP4FragmentRun(sliceBox(traf, pos+header, size-header), base, end, fileSize, defaults, media, track)
			if !ok {
				return -1
			}
			dataEnd = max(dataEnd, end)
		}
		pos += size
	}
	if track != nil && len(track.SampleSizeHead)+len(track.fragmentSamples) >= mp4SampleSizeHeadMax {
		delete(tracks, id)
	}
	if dataEnd < 0 {
		return base
	}
	return dataEnd
}

func collectMP4FragmentRun(run []byte, base, offset, fileSize int64, defaults mp4FragmentDefaults, media []mp4ByteRange, track *MP4Track) (int64, bool) {
	if len(run) < 8 || run[0] > 1 {
		return 0, false
	}
	flags := binary.BigEndian.Uint32(run[:4])
	count := uint64(binary.BigEndian.Uint32(run[4:8]))
	rows := run[8:]
	optionalSize := 4 * bits.OnesCount32(flags&5)
	if len(rows) < optionalSize {
		return 0, false
	}
	if flags&1 != 0 {
		delta := int64(int32(binary.BigEndian.Uint32(rows[:4])))
		if delta < -base || delta > fileSize-base {
			return 0, false
		}
		offset = base + delta
	}
	rows = rows[optionalSize:]
	stride := 4 * bits.OnesCount32(flags&0xf00)
	if count*uint64(stride) > uint64(len(rows)) {
		return 0, false
	}
	fits := func(offset int64, size uint32) bool {
		idx := sort.Search(len(media), func(i int) bool {
			return media[i].end > offset
		})
		return size > 0 && idx < len(media) && offset >= media[idx].start && int64(size) <= media[idx].end-offset
	}
	retain := 0
	var samples []mp4FragmentSample
	if track != nil && defaults.description == track.sampleDescriptionIndex {
		samples = track.fragmentSamples
		retain = mp4SampleSizeHeadMax - len(track.SampleSizeHead) - len(track.fragmentSamples)
	}
	if flags&0x200 == 0 {
		total := count * uint64(defaults.size)
		if (count > 0 && defaults.size == 0) || total > uint64(fileSize-offset) {
			return 0, false
		}
		for i := range min(count, uint64(retain)) {
			start := offset + int64(i*uint64(defaults.size))
			if fits(start, defaults.size) {
				samples = append(samples, mp4FragmentSample{start, defaults.size})
			}
		}
		if retain > 0 {
			track.fragmentSamples = samples
		}
		return offset + int64(total), true
	}
	sizeColumn := 0
	if flags&0x100 != 0 {
		sizeColumn = 4
	}
	for i := uint64(0); i < count; i++ {
		size := binary.BigEndian.Uint32(rows[sizeColumn : sizeColumn+4])
		if int64(size) > fileSize-offset {
			return 0, false
		}
		if retain > 0 && fits(offset, size) {
			samples = append(samples, mp4FragmentSample{offset, size})
			retain--
		}
		offset += int64(size)
		rows = rows[stride:]
	}
	if len(samples) > 0 {
		track.fragmentSamples = samples
	}
	return offset, true
}
