package mediainfo

import (
	"encoding/binary"
	"io"
	"math"
	"strings"
)

const maxMoovSize = int64(16 << 20)

// MP4Track contains parsed track identity, timing, sample-table, and display
// metadata used to construct one canonical media stream.
type MP4Track struct {
	// ID is the tkhd track identifier.
	ID uint32
	// Kind is the stream kind inferred from the media handler.
	Kind StreamKind
	// Format is the codec format inferred from the sample entry.
	Format string
	// HandlerName is the optional mdia handler name.
	HandlerName string
	// HandlerType is the four-character mdia handler code.
	HandlerType string
	// LanguageCode retains the selected elng tag or decoded mdhd code.
	// Shared normalization is applied when constructing the report stream.
	LanguageCode string
	// CreationTime is the raw MP4 epoch creation timestamp.
	CreationTime uint64
	// ModificationTime is the raw MP4 epoch modification timestamp.
	ModificationTime uint64
	// Fields contains sample-entry display metadata retained for compatibility.
	Fields []Field
	// SampleCount is the number of decoded samples described by the sample tables.
	SampleCount uint64
	// SampleBytes is the total byte count described by sample sizes.
	SampleBytes uint64
	// SampleSizeHead retains leading sample sizes needed for bounded adjustments.
	SampleSizeHead         []uint32
	fragmentSamples        []mp4FragmentSample
	sampleDescriptionIndex uint32
	// SampleSizeTail retains trailing sample sizes needed for edit-list trimming.
	SampleSizeTail []uint32
	// SampleDelta is the dominant decode-time delta in track timescale units.
	SampleDelta uint32
	// LastSampleDelta is the final decode-time delta in track timescale units.
	LastSampleDelta uint32
	// VariableDeltas reports whether decode-time deltas vary.
	VariableDeltas bool
	// MinimumSampleDelta is the shortest decode-time delta in track timescale units.
	MinimumSampleDelta uint32
	// MaximumSampleDelta is the longest decode-time delta in track timescale units.
	MaximumSampleDelta uint32
	// FirstChunkOff is the first media chunk's absolute file offset.
	FirstChunkOff uint64
	// DurationSeconds is the media duration before edit-list presentation changes.
	DurationSeconds float64
	// EditDuration is the presentation duration selected by the edit list.
	EditDuration float64
	// EditMediaTime is the edit-list media start in track timescale units.
	EditMediaTime int64
	// Default reports whether the track is selected by default.
	Default bool
	// AlternateGroup identifies mutually exclusive tracks.
	AlternateGroup uint16
	// Timescale is the track media timescale.
	Timescale uint32
	// Width is the parsed display width in pixels.
	Width uint64
	// Height is the parsed display height in pixels.
	Height                 uint64
	mediaDurationTicks     uint64
	sampleDurationTicks    uint64
	trackDurationTicks     uint64
	movieTimescale         uint32
	canonicalSeed          []fieldEntry
	sampleEntryType        string
	nonEmptySampleCount    uint64
	chunkOffsetsHead       []uint64
	sampleToChunk          []mp4SampleToChunkEntry
	hevcNALLengthSize      int
	avcNALLengthSize       int
	avcSPS                 h264SPSInfo
	avcParameterSets       []byte
	hevcSEI                hevcHDRInfo
	dolbyVision            dolbyVisionConfig
	hasDolbyVision         bool
	hevcContainerMastering bool
	hevcContainerCLL       bool
	chapterTrackRefs       []uint32
	menuForTrackID         uint32
	sampleStartsHead       []uint64
	metadata               mp4Metadata
	handlerTitleEligible   bool
	trackTitle             string
	editList               []mp4EditEntry
	visualGeometry         mp4VisualGeometryInput
	hasVisualGeometry      bool
}

// mp4SampleToChunkEntry describes one stsc run for bounded sample reads.
type mp4SampleToChunkEntry struct {
	firstChunk      uint32
	samplesPerChunk uint32
}

// mp4EditEntry retains one elst entry so final timing logic can distinguish
// simple unit-rate edits from empty or unsupported complex edit lists.
type mp4EditEntry struct {
	duration  uint64
	mediaTime int64
	rate      int32
}

// MP4Info contains parsed movie-level metadata and tracks.
type MP4Info struct {
	// Container contains canonical movie duration and container facts.
	Container ContainerInfo
	// General contains movie-level display metadata retained for compatibility.
	General []Field
	// Tracks contains supported parsed media tracks.
	Tracks []MP4Track
	// MovieTimescale is the mvhd timescale.
	MovieTimescale uint32
	// MovieCreation is the raw MP4 epoch creation timestamp.
	MovieCreation uint64
	// MovieModified is the raw MP4 epoch modification timestamp.
	MovieModified uint64
	// Chapters contains decoded chapter starts and titles.
	Chapters            []mp4Chapter
	generalExtra        []jsonKV
	metadata            mp4Metadata
	handlerManufacturer uint32
	fragmentDefaults    map[uint32]mp4FragmentDefaults
}

// mp4Chapter stores one decoded chapter start and title.
type mp4Chapter struct {
	startMs int64
	title   string
}

// ParseMP4 parses top-level MP4 boxes and returns canonical movie and track
// metadata for a valid file.
func ParseMP4(r io.ReaderAt, size int64) (MP4Info, bool) {
	info := MP4Info{}
	var seenFileType bool
	var offset int64
	for offset+8 <= size {
		boxSize, boxType, headerSize, ok := readMP4BoxHeader(r, offset, size)
		if !ok || boxSize <= 0 {
			break
		}
		dataOffset := offset + headerSize
		if boxType == "ftyp" && !seenFileType && boxSize-headerSize >= 8 {
			payload := make([]byte, min(boxSize-headerSize, maxFtypPayloadSize))
			if n, err := r.ReadAt(payload, dataOffset); n >= 8 && (err == nil || err == io.EOF) {
				seenFileType = true
				info.General = append(info.General, parseFtyp(payload[:n])...)
			}
		}
		if boxType == "moov" {
			moovSize := boxSize - headerSize
			if moovSize > maxMoovSize {
				return MP4Info{}, false
			}
			buf := make([]byte, moovSize)
			if _, err := r.ReadAt(buf, dataOffset); err != nil && err != io.EOF {
				return MP4Info{}, false
			}
			if moovInfo, ok := parseMoov(buf); ok {
				if len(info.General) > 0 {
					moovInfo.General = append(info.General, moovInfo.General...)
				}
				moovInfo.collectAVCFragmentSamples(r, size)
				return moovInfo, true
			}
		}
		offset += boxSize
	}
	return MP4Info{}, false
}

// readMP4BoxHeader validates and returns one top-level box header without
// reading beyond fileSize.
func readMP4BoxHeader(r io.ReaderAt, offset, fileSize int64) (boxSize int64, boxType string, headerSize int64, ok bool) {
	if offset < 0 || fileSize-offset < 8 {
		return 0, "", 0, false
	}
	remaining := fileSize - offset
	var header [8]byte
	if _, err := r.ReadAt(header[:], offset); err != nil {
		return 0, "", 0, false
	}

	size32 := binary.BigEndian.Uint32(header[0:4])
	boxType = string(header[4:8])
	if size32 == 0 {
		return remaining, boxType, 8, true
	}
	if size32 == 1 {
		var larger [8]byte
		if _, err := r.ReadAt(larger[:], offset+8); err != nil {
			return 0, "", 0, false
		}
		size64 := binary.BigEndian.Uint64(larger[:])
		if size64 < 16 || size64 > uint64(remaining) {
			return 0, "", 0, false
		}
		return int64(size64), boxType, 16, true
	}
	if size32 < 8 {
		return 0, "", 0, false
	}
	if int64(size32) > remaining {
		return 0, "", 0, false
	}
	return int64(size32), boxType, 8, true
}

// parseMoov parses movie timing, metadata, chapter, and track child boxes.
func parseMoov(buf []byte) (MP4Info, bool) {
	var writingApp strings.Builder
	var offset int64
	info := MP4Info{}
	budget := embeddedAssetBudget{}
	for offset+8 <= int64(len(buf)) {
		boxSize, boxType, headerSize := readMP4BoxHeaderFrom(buf, offset)
		if boxSize <= 0 {
			break
		}
		dataOffset := offset + headerSize
		if boxType == "mvhd" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			if duration, timescale, created, modified, ok := parseMvhdMeta(payload); ok {
				info.Container.DurationSeconds = duration
				info.MovieTimescale = timescale
				info.MovieCreation = created
				info.MovieModified = modified
			}
		}
		if boxType == "udta" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			for _, field := range parseMP4UserMetadata(payload, &budget) {
				info.General = setFieldValue(info.General, field.Name, field.Value)
			}
			var metadata mp4Metadata
			parseMP4MetadataChildren(payload, &metadata, &budget)
			info.metadata.merge(metadata)
			for _, field := range metadata.fields {
				info.General = setFieldValue(info.General, field.Name, field.Value)
			}
			if extras := parseMP4UnknownUserMetadata(payload); len(extras) > 0 {
				info.generalExtra = append(info.generalExtra, extras...)
				for _, extra := range extras {
					info.General = append(info.General, Field{Name: extra.Key, Value: extra.Val})
				}
			}
			parseMP4WritingApp(payload, &writingApp, &budget)
			if desc := parseMP4Description(payload); desc != "" {
				info.General = append(info.General, Field{Name: "Description", Value: desc})
			}
			if chapters := parseMP4Chpl(payload); len(chapters) > 0 {
				info.Chapters = append(info.Chapters, chapters...)
			}
		}
		if boxType == "meta" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			parseMP4MetaWritingApp(payload, &writingApp, &budget)
			metadata := parseMP4Meta(payload, &budget)
			info.metadata.merge(metadata)
			for _, field := range metadata.fields {
				info.General = setFieldValue(info.General, field.Name, field.Value)
			}
		}
		if boxType == "trak" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			if track, ok := parseTrak(payload, info.MovieTimescale, &budget, mp4GeneralHasTitle(info.General), &info.handlerManufacturer); ok {
				info.Tracks = append(info.Tracks, track)
			}
		}
		if boxType == "mvex" {
			info.fragmentDefaults = parseMP4FragmentDefaults(sliceBox(buf, dataOffset, boxSize-headerSize))
		}
		offset += boxSize
	}
	markMP4ChapterTracks(info.Tracks)
	if writingApp.Len() != 0 {
		info.General = setFieldValue(info.General, "Writing application", writingApp.String())
	}
	if info.Container.HasDuration() || len(info.Tracks) > 0 {
		return info, true
	}
	return MP4Info{}, false
}

// readMP4BoxHeaderFrom returns one validated in-memory box header, or zero size
// when the header or declared extent is invalid.
func readMP4BoxHeaderFrom(buf []byte, offset int64) (boxSize int64, boxType string, headerSize int64) {
	if offset+8 > int64(len(buf)) {
		return 0, "", 0
	}
	remaining := int64(len(buf)) - offset
	size32 := binary.BigEndian.Uint32(buf[offset : offset+4])
	boxType = string(buf[offset+4 : offset+8])
	if size32 == 0 {
		return remaining, boxType, 8
	}
	if size32 == 1 {
		if offset+16 > int64(len(buf)) {
			return 0, "", 0
		}
		size64 := binary.BigEndian.Uint64(buf[offset+8 : offset+16])
		if size64 < 16 || size64 > uint64(remaining) {
			return 0, "", 0
		}
		return int64(size64), boxType, 16
	}
	if size32 < 8 || int64(size32) > remaining {
		return 0, "", 0
	}
	return int64(size32), boxType, 8
}

// sliceBox returns a bounds-clamped box payload slice, or nil for an invalid
// starting offset.
func sliceBox(buf []byte, offset, length int64) []byte {
	if offset < 0 || length < 0 {
		return nil
	}
	end := min(offset+length, int64(len(buf)))
	if offset > end {
		return nil
	}
	return buf[offset:end]
}

// parseMvhd returns movie duration and timescale from an mvhd payload.
func parseMvhd(payload []byte) (float64, uint32, bool) {
	return parseMP4Duration(payload, 20, 32)
}

// parseTrak combines one track's header, edit-list, media, and sample-table
// facts and reports whether the track is supported. Manufacturer consensus is
// retained even when the media handler is unsupported.
func parseTrak(buf []byte, movieTimescale uint32, budget *embeddedAssetBudget, generalHasTitle bool, manufacturer *uint32) (MP4Track, bool) {
	var offset int64
	var tkhdInfo tkhdInfo
	var hasTkhd bool
	var editDuration float64
	var editMediaTime int64
	var editList []mp4EditEntry
	var chapterTrackRefs []uint32
	var trackTitle string
	var metadata mp4Metadata
	var mediaTrack MP4Track
	var hasMediaTrack bool
	for offset+8 <= int64(len(buf)) {
		boxSize, boxType, headerSize := readMP4BoxHeaderFrom(buf, offset)
		if boxSize <= 0 {
			break
		}
		dataOffset := offset + headerSize
		if boxType == "tkhd" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			if info, ok := parseTkhd(payload); ok {
				tkhdInfo = info
				hasTkhd = true
			}
		}
		if boxType == "edts" && movieTimescale > 0 {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			if entries := parseEdts(payload); len(entries) > 0 {
				editList = entries
			}
			if duration, mediaTime := summarizeMP4EditList(editList, movieTimescale); duration > 0 {
				editDuration = duration
				editMediaTime = mediaTime
			}
		}
		if boxType == "tref" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			chapterTrackRefs = parseMP4ChapterTrackRefs(payload)
		}
		if boxType == "udta" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			trackTitle = parseMP4TrackName(payload)
			parseMP4MetadataChildren(payload, &metadata, budget)
			for _, field := range parseMP4UserMetadata(payload, budget) {
				metadata.fields = setFieldValue(metadata.fields, field.Name, field.Value)
			}
		}
		if boxType == "meta" {
			metadata.merge(parseMP4Meta(sliceBox(buf, dataOffset, boxSize-headerSize), budget))
		}
		if boxType == "mdia" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			if track, ok := parseMdia(payload, manufacturer, budget); ok {
				mediaTrack = track
				hasMediaTrack = true
			}
		}
		offset += boxSize
	}
	if !hasMediaTrack {
		return MP4Track{}, false
	}
	if hasTkhd && tkhdInfo.ID > 0 {
		mediaTrack.ID = tkhdInfo.ID
	}
	if editDuration > 0 {
		mediaTrack.EditDuration = editDuration
		mediaTrack.EditMediaTime = editMediaTime
	}
	mediaTrack.editList = append([]mp4EditEntry(nil), editList...)
	if hasTkhd {
		mediaTrack.Default = tkhdInfo.Default
		mediaTrack.AlternateGroup = tkhdInfo.AlternateGroup
		mediaTrack.CreationTime = tkhdInfo.CreationTime
		mediaTrack.ModificationTime = tkhdInfo.ModifiedTime
		mediaTrack.trackDurationTicks = tkhdInfo.DurationTicks
		mediaTrack.movieTimescale = movieTimescale
		mediaTrack.visualGeometry.tkhd = tkhdInfo
	}
	if mediaTrack.Kind == StreamVideo && (mediaTrack.hasVisualGeometry || mediaTrack.visualGeometry.tkhd.HasRotation) {
		applyMP4VisualGeometryToTrack(&mediaTrack)
	}
	mediaTrack.chapterTrackRefs = append([]uint32(nil), chapterTrackRefs...)
	mediaTrack.metadata = metadata
	mediaTrack.handlerTitleEligible = !generalHasTitle && mp4HandlerTitleEligible(mediaTrack.HandlerName)
	mediaTrack.trackTitle = trackTitle
	return mediaTrack, true
}

// parseMdia parses one mdia box into track handler, timing, language, and
// sample-table metadata and reports whether a supported handler was found.
// Both media and data handlers contribute to movie-wide manufacturer consensus.
func parseMdia(buf []byte, manufacturer *uint32, budget *embeddedAssetBudget) (MP4Track, bool) {
	var offset int64
	var handler string
	var handlerName string
	var sampleInfo SampleInfo
	var trackDuration float64
	var mediaDurationTicks uint64
	var trackTimescale uint32
	var language string
	var extendedLanguage string
	for offset+8 <= int64(len(buf)) {
		boxSize, boxType, headerSize := readMP4BoxHeaderFrom(buf, offset)
		if boxSize <= 0 {
			break
		}
		dataOffset := offset + headerSize
		if boxType == "elng" {
			if value := parseMP4ExtendedLanguage(sliceBox(buf, dataOffset, boxSize-headerSize), budget); value != "" {
				// Like the pinned parser's replacement fill, the last valid elng wins.
				extendedLanguage = value
			}
		}
		if boxType == "hdlr" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			handler = parseHdlr(payload)
			handlerName = parseHdlrName(payload)
			mergeMP4HandlerManufacturer(manufacturer, payload)
		}
		if boxType == "mdhd" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			if duration, durationTicks, timescale, lang, ok := parseMdhdMeta(payload); ok {
				trackDuration = duration
				mediaDurationTicks = durationTicks
				trackTimescale = timescale
				language = lang
			}
		}
		if boxType == "minf" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			for off := int64(0); off+8 <= int64(len(payload)); {
				size, typ, header := readMP4BoxHeaderFrom(payload, off)
				if size <= 0 {
					break
				}
				if typ == "hdlr" {
					mergeMP4HandlerManufacturer(manufacturer, sliceBox(payload, off+header, size-header))
				}
				off += size
			}
			if info, ok := parseMinfSample(payload); ok {
				sampleInfo = info
			}
		}
		offset += boxSize
	}
	if handler == "" {
		return MP4Track{}, false
	}
	kind, format := mapHandlerType(handler)
	if kind == "" {
		return MP4Track{}, false
	}
	if sampleInfo.Format != "" {
		format = sampleInfo.Format
	}
	return MP4Track{
		Kind:                   kind,
		Format:                 format,
		HandlerName:            handlerName,
		HandlerType:            handler,
		LanguageCode:           firstNonEmpty(extendedLanguage, language),
		Fields:                 sampleInfo.Fields,
		SampleCount:            sampleInfo.SampleCount,
		SampleBytes:            sampleInfo.SampleBytes,
		SampleSizeHead:         sampleInfo.SampleSizeHead,
		SampleSizeTail:         sampleInfo.SampleSizeTail,
		SampleDelta:            sampleInfo.SampleDelta,
		LastSampleDelta:        sampleInfo.LastSampleDelta,
		VariableDeltas:         sampleInfo.VariableDeltas,
		MinimumSampleDelta:     sampleInfo.MinimumSampleDelta,
		MaximumSampleDelta:     sampleInfo.MaximumSampleDelta,
		FirstChunkOff:          sampleInfo.FirstChunkOff,
		DurationSeconds:        trackDuration,
		mediaDurationTicks:     mediaDurationTicks,
		sampleDurationTicks:    sampleInfo.sampleDurationTicks,
		Timescale:              trackTimescale,
		Width:                  sampleInfo.Width,
		Height:                 sampleInfo.Height,
		canonicalSeed:          append([]fieldEntry(nil), sampleInfo.canonicalSeed...),
		sampleEntryType:        sampleInfo.SampleEntryType,
		sampleDescriptionIndex: sampleInfo.sampleDescriptionIndex,
		nonEmptySampleCount:    sampleInfo.NonEmptySampleCount,
		chunkOffsetsHead:       append([]uint64(nil), sampleInfo.chunkOffsetsHead...),
		sampleToChunk:          append([]mp4SampleToChunkEntry(nil), sampleInfo.sampleToChunk...),
		hevcNALLengthSize:      sampleInfo.hevcNALLengthSize,
		avcNALLengthSize:       sampleInfo.avcNALLengthSize,
		avcSPS:                 sampleInfo.avcSPS,
		avcParameterSets:       append([]byte(nil), sampleInfo.avcParameterSets...),
		hevcSEI:                sampleInfo.hevcSEI,
		dolbyVision:            sampleInfo.dolbyVision,
		hasDolbyVision:         sampleInfo.hasDolbyVision,
		hevcContainerMastering: sampleInfo.hevcContainerMastering,
		hevcContainerCLL:       sampleInfo.hevcContainerCLL,
		sampleStartsHead:       append([]uint64(nil), sampleInfo.sampleStartsHead...),
		visualGeometry:         sampleInfo.visualGeometry,
		hasVisualGeometry:      sampleInfo.hasVisualGeometry,
	}, true
}

func parseHdlr(payload []byte) string {
	if len(payload) < 20 {
		return ""
	}
	return string(payload[8:12])
}

type tkhdInfo struct {
	ID                 uint32
	Default            bool
	AlternateGroup     uint16
	CreationTime       uint64
	ModifiedTime       uint64
	DurationTicks      uint64
	HasMatrix          bool
	MatrixA            float64
	MatrixD            float64
	HasRotation        bool
	Rotation           float64
	HasTrackDimensions bool
	TrackWidth         float64
	TrackHeight        float64
}

func parseTkhd(payload []byte) (tkhdInfo, bool) {
	if len(payload) < 20 {
		return tkhdInfo{}, false
	}
	version := payload[0]
	flags := uint32(payload[1])<<16 | uint32(payload[2])<<8 | uint32(payload[3])
	var info tkhdInfo
	var matrixOff int
	switch version {
	case 0:
		if len(payload) < 36 {
			return tkhdInfo{}, false
		}
		duration := uint64(binary.BigEndian.Uint32(payload[20:24]))
		if duration == uint64(^uint32(0)) {
			duration = 0
		}
		info = tkhdInfo{
			ID:             binary.BigEndian.Uint32(payload[12:16]),
			Default:        flags&0x000001 != 0,
			AlternateGroup: binary.BigEndian.Uint16(payload[34:36]),
			CreationTime:   uint64(binary.BigEndian.Uint32(payload[4:8])),
			ModifiedTime:   uint64(binary.BigEndian.Uint32(payload[8:12])),
			DurationTicks:  duration,
		}
		matrixOff = 40
	case 1:
		if len(payload) < 48 {
			return tkhdInfo{}, false
		}
		duration := binary.BigEndian.Uint64(payload[28:36])
		if duration == ^uint64(0) {
			duration = 0
		}
		info = tkhdInfo{
			ID:             binary.BigEndian.Uint32(payload[20:24]),
			Default:        flags&0x000001 != 0,
			AlternateGroup: binary.BigEndian.Uint16(payload[46:48]),
			CreationTime:   binary.BigEndian.Uint64(payload[4:12]),
			ModifiedTime:   binary.BigEndian.Uint64(payload[12:20]),
			DurationTicks:  duration,
		}
		matrixOff = 52
	default:
		return tkhdInfo{}, false
	}
	if len(payload) >= matrixOff+36 {
		a := float64(int32(binary.BigEndian.Uint32(payload[matrixOff:matrixOff+4]))) / 65536.0
		b := float64(int32(binary.BigEndian.Uint32(payload[matrixOff+4:matrixOff+8]))) / 65536.0
		d := float64(int32(binary.BigEndian.Uint32(payload[matrixOff+16:matrixOff+20]))) / 65536.0
		info.HasMatrix = true
		info.MatrixA = a
		info.MatrixD = d
		if a != 0 || b != 0 {
			deg := math.Atan2(b, a) * 180.0 / math.Pi
			if deg < 0 {
				deg += 360
			}
			info.HasRotation = true
			info.Rotation = deg
		}
	}
	if len(payload) >= matrixOff+44 {
		info.HasTrackDimensions = true
		info.TrackWidth = float64(binary.BigEndian.Uint32(payload[matrixOff+36:matrixOff+40])) / 65536.0
		info.TrackHeight = float64(binary.BigEndian.Uint32(payload[matrixOff+40:matrixOff+44])) / 65536.0
	}
	return info, true
}

func parseEdts(payload []byte) []mp4EditEntry {
	var offset int64
	var entries []mp4EditEntry
	for offset+8 <= int64(len(payload)) {
		boxSize, boxType, headerSize := readMP4BoxHeaderFrom(payload, offset)
		if boxSize <= 0 {
			break
		}
		dataOffset := offset + headerSize
		if boxType == "elst" {
			elstPayload := sliceBox(payload, dataOffset, boxSize-headerSize)
			if parsed := parseElst(elstPayload); len(parsed) > 0 {
				entries = parsed
			}
		}
		offset += boxSize
	}
	return entries
}

func parseElst(payload []byte) []mp4EditEntry {
	if len(payload) < 8 {
		return nil
	}
	version := payload[0]
	entryCount := uint64(binary.BigEndian.Uint32(payload[4:8]))
	offset := 8
	entrySize := uint64(0)
	switch version {
	case 0:
		entrySize = 12
	case 1:
		entrySize = 20
	default:
		return nil
	}
	if entryCount == 0 || entryCount > uint64(len(payload)-offset)/entrySize {
		return nil
	}
	entries := make([]mp4EditEntry, 0, entryCount)
	for range entryCount {
		switch version {
		case 0:
			entries = append(entries, mp4EditEntry{
				duration:  uint64(binary.BigEndian.Uint32(payload[offset : offset+4])),
				mediaTime: int64(int32(binary.BigEndian.Uint32(payload[offset+4 : offset+8]))),
				rate:      int32(binary.BigEndian.Uint32(payload[offset+8 : offset+12])),
			})
			offset += 12
		case 1:
			entries = append(entries, mp4EditEntry{
				duration:  binary.BigEndian.Uint64(payload[offset : offset+8]),
				mediaTime: int64(binary.BigEndian.Uint64(payload[offset+8 : offset+16])),
				rate:      int32(binary.BigEndian.Uint32(payload[offset+16 : offset+20])),
			})
			offset += 20
		}
	}
	return entries
}

func summarizeMP4EditList(entries []mp4EditEntry, movieTimescale uint32) (float64, int64) {
	if len(entries) == 0 || movieTimescale == 0 {
		return 0, 0
	}
	var total uint64
	mediaEntryCount := 0
	mediaTime := int64(0)
	for _, entry := range entries {
		if entry.rate != 0x00010000 {
			return 0, 0
		}
		if entry.mediaTime >= 0 && entry.duration > 0 {
			if ^uint64(0)-total < entry.duration {
				return 0, 0
			}
			total += entry.duration
			mediaEntryCount++
			mediaTime = entry.mediaTime
		}
	}
	if total == 0 {
		return 0, 0
	}
	if mediaEntryCount != 1 {
		mediaTime = 0
	}
	return float64(total) / float64(movieTimescale), mediaTime
}

func mapHandlerType(handler string) (StreamKind, string) {
	switch handler {
	case "vide":
		return StreamVideo, "Video"
	case "soun":
		return StreamAudio, "Audio"
	case "text", "sbtl", "subt":
		return StreamText, "Text"
	default:
		return "", ""
	}
}

func parseMinfSample(buf []byte) (SampleInfo, bool) {
	var offset int64
	var info SampleInfo
	for offset+8 <= int64(len(buf)) {
		boxSize, boxType, headerSize := readMP4BoxHeaderFrom(buf, offset)
		if boxSize <= 0 {
			break
		}
		dataOffset := offset + headerSize
		if boxType == "stbl" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			if parsed, ok := parseStbl(payload); ok {
				info = mergeSampleInfo(info, parsed)
			}
		}
		offset += boxSize
	}
	if info.Format != "" || len(info.Fields) > 0 || info.SampleCount > 0 {
		return info, true
	}
	return SampleInfo{}, false
}

func parseStbl(buf []byte) (SampleInfo, bool) {
	var offset int64
	info := SampleInfo{}
	for offset+8 <= int64(len(buf)) {
		boxSize, boxType, headerSize := readMP4BoxHeaderFrom(buf, offset)
		if boxSize <= 0 {
			break
		}
		dataOffset := offset + headerSize
		if boxType == "stsd" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			if parsed, ok := parseStsdForSample(payload); ok {
				info = mergeSampleInfo(info, parsed)
			}
		}
		if boxType == "stts" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			if count, durationTicks, sampleDelta, lastDelta, ok, variable := parseStts(payload); ok {
				info.SampleCount = count
				info.sampleDurationTicks = durationTicks
				info.SampleDelta = sampleDelta
				info.LastSampleDelta = lastDelta
				info.VariableDeltas = variable
				info.MinimumSampleDelta, info.MaximumSampleDelta = parseSttsDeltaRange(payload)
				info.sampleStartsHead = parseSttsSampleStarts(payload, mp4SampleSizeHeadMax)
			}
		}
		if boxType == "stsz" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			if total, head, tail, ok := parseStszWithHead(payload, mp4SampleSizeHeadMax); ok {
				info.SampleBytes = total
				info.SampleSizeHead = head
				info.SampleSizeTail = tail
				info.NonEmptySampleCount = countMP4NonEmptySamples(payload)
			}
		}
		if boxType == "stsc" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			info.sampleToChunk = parseStsc(payload)
		}
		if boxType == "stco" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			if offsets := parseStcoHead(payload, mp4ChunkOffsetHeadMax); len(offsets) > 0 {
				info.FirstChunkOff = offsets[0]
				info.chunkOffsetsHead = offsets
			}
		}
		if boxType == "co64" {
			payload := sliceBox(buf, dataOffset, boxSize-headerSize)
			if offsets := parseCo64Head(payload, mp4ChunkOffsetHeadMax); len(offsets) > 0 {
				info.FirstChunkOff = offsets[0]
				info.chunkOffsetsHead = offsets
			}
		}
		offset += boxSize
	}
	if info.Format != "" || len(info.Fields) > 0 || info.SampleCount > 0 {
		return info, true
	}
	return SampleInfo{}, false
}

// parseMP4ChapterTrackRefs returns chapter-track IDs from a tref/chap box.
func parseMP4ChapterTrackRefs(payload []byte) []uint32 {
	chap, ok := findMP4Box(payload, "chap")
	if !ok || len(chap) < 4 {
		return nil
	}
	result := make([]uint32, 0, len(chap)/4)
	for offset := 0; offset+4 <= len(chap); offset += 4 {
		id := binary.BigEndian.Uint32(chap[offset : offset+4])
		if id > 0 {
			result = append(result, id)
		}
	}
	return result
}

// markMP4ChapterTracks reclassifies tracks referenced by tref/chap as menus.
func markMP4ChapterTracks(tracks []MP4Track) {
	for _, source := range tracks {
		for _, targetID := range source.chapterTrackRefs {
			for index := range tracks {
				if tracks[index].ID == targetID {
					tracks[index].Kind = StreamMenu
					tracks[index].menuForTrackID = source.ID
				}
			}
		}
	}
}

func parseStcoFirst(payload []byte) (uint64, bool) {
	if len(payload) < 8 {
		return 0, false
	}
	count := binary.BigEndian.Uint32(payload[4:8])
	if count == 0 || len(payload) < 12 {
		return 0, false
	}
	return uint64(binary.BigEndian.Uint32(payload[8:12])), true
}

func parseCo64First(payload []byte) (uint64, bool) {
	if len(payload) < 8 {
		return 0, false
	}
	count := binary.BigEndian.Uint32(payload[4:8])
	if count == 0 || len(payload) < 16 {
		return 0, false
	}
	return binary.BigEndian.Uint64(payload[8:16]), true
}

const mp4ChunkOffsetHeadMax = 128

// parseStcoHead returns a bounded prefix of 32-bit chunk offsets.
func parseStcoHead(payload []byte, limit int) []uint64 {
	if len(payload) < 8 || limit <= 0 {
		return nil
	}
	rawCount := binary.BigEndian.Uint32(payload[4:8])
	count := min(uint64(rawCount), uint64(limit))
	if count == 0 || count > uint64((len(payload)-8)/4) {
		return nil
	}
	result := make([]uint64, int(count))
	for index := range result {
		result[index] = uint64(binary.BigEndian.Uint32(payload[8+index*4 : 12+index*4]))
	}
	return result
}

// parseCo64Head returns a bounded prefix of 64-bit chunk offsets.
func parseCo64Head(payload []byte, limit int) []uint64 {
	if len(payload) < 8 || limit <= 0 {
		return nil
	}
	rawCount := binary.BigEndian.Uint32(payload[4:8])
	count := min(uint64(rawCount), uint64(limit))
	if count == 0 || count > uint64((len(payload)-8)/8) {
		return nil
	}
	result := make([]uint64, int(count))
	for index := range result {
		result[index] = binary.BigEndian.Uint64(payload[8+index*8 : 16+index*8])
	}
	return result
}

// parseStsc decodes sample-to-chunk runs used by bounded codec probes.
func parseStsc(payload []byte) []mp4SampleToChunkEntry {
	if len(payload) < 8 {
		return nil
	}
	rawCount := uint64(binary.BigEndian.Uint32(payload[4:8]))
	if rawCount == 0 || rawCount > uint64((len(payload)-8)/12) {
		return nil
	}
	count := int(rawCount)
	result := make([]mp4SampleToChunkEntry, 0, count)
	for index := range count {
		pos := 8 + index*12
		firstChunk := binary.BigEndian.Uint32(payload[pos : pos+4])
		samplesPerChunk := binary.BigEndian.Uint32(payload[pos+4 : pos+8])
		if firstChunk == 0 || samplesPerChunk == 0 {
			continue
		}
		result = append(result, mp4SampleToChunkEntry{firstChunk: firstChunk, samplesPerChunk: samplesPerChunk})
	}
	return result
}

// mergeMP4HandlerManufacturer retains movie-wide consensus, including data
// handlers and unsupported tracks. All-ones marks conflicting manufacturers.
func mergeMP4HandlerManufacturer(manufacturer *uint32, payload []byte) {
	if len(payload) < 24 {
		return
	}
	value := binary.BigEndian.Uint32(payload[12:16])
	if value == 0 {
		return
	}
	if *manufacturer == 0 {
		*manufacturer = value
	} else if *manufacturer != value {
		*manufacturer = ^uint32(0)
	}
}
