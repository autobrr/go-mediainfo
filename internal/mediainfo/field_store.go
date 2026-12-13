package mediainfo

import (
	"slices"
	"sync"
)

// fillMode selects how a fill interacts with an existing canonical field.
type fillMode uint8

// Fill modes preserve legacy replacement, first-value, and tag-append behavior.
const (
	fillReplace fillMode = iota
	fillFirstNonEmpty
	fillAppend
)

// streamRef identifies a prepared stream within one field store.
type streamRef int

// fieldEntry is one ordered canonical value plus its projection metadata.
type fieldEntry struct {
	Name      fieldName
	Value     fieldValue
	Dynamic   bool
	Options   fieldOptions
	Path      []string
	Sequence  uint32
	TextLabel string
	// MatroskaTag keeps producer-owned tag rows ahead of raw-only codec extras.
	MatroskaTag   bool
	StructuredKey string
	Node          *structuredNode
	// StructuredOverride retains an exact serializer representation without
	// replacing the parser-owned canonical value or node.
	StructuredOverride *structuredNode
	Projected          bool
	Generated          bool
	DeriveString       bool
	// DisplaySuffix records an independent suffix joined after the composed
	// library display.
	DisplaySuffix string
	// StructuredDecimals preserves evidenced fixed precision for measured decimal fields.
	StructuredDecimals uint8
}

// legacyTagRow identifies an unchanged display row across public snapshot copies.
// Occurrence distinguishes repeated identical rows without treating a label as identity.
type legacyTagRow struct {
	Label      string
	Value      string
	Occurrence int
}

// legacyTagIdentity retains the source spelling separately from its normalized key.
type legacyTagIdentity struct {
	Key   string
	Label string
}

// legacyCanonicalScalar retains a parser-owned canonical scalar behind a
// structured override when legacy cloning drops canonicalSeed.
type legacyCanonicalScalar struct {
	Value    string
	Override string
}

// canonicalStreamPolicy retains legacy rendering exceptions for canonical snapshots.
type canonicalStreamPolicy struct {
	// LegacyTagIdentities retains tag ordering and normalized keys when legacy ingestion discards seeds.
	LegacyTagIdentities         map[legacyTagRow]legacyTagIdentity
	CanonicalScalarOverrides    map[string]legacyCanonicalScalar
	EncoderLibraryDisplaySuffix string
	SkipStreamOrder             bool
	SkipComputed                bool
	DVDOrder                    bool
	// HideTypeOrderXML retains generated JSON type order while omitting the
	// redundant XML child used only by direct canonical streams.
	HideTypeOrderXML bool
}

// OverrideStructured records an exact structured representation for an
// existing canonical field without mutating its source value.
func (s *fieldStore) OverrideStructured(ref streamRef, name fieldName, value string, raw bool) {
	stream := s.stream(ref)
	if stream == nil {
		return
	}
	for index := range slices.Backward(stream.Fields) {
		entry := &stream.Fields[index]
		key := firstNonEmpty(entry.StructuredKey, string(entry.Name))
		if key != string(name) || !entry.Options.ShowStructured {
			continue
		}
		node := structuredNode{Kind: structuredString, Text: value}
		if raw {
			parsed, err := parseStructuredNode(value)
			if err != nil {
				parsed = structuredNode{Kind: structuredRaw, Text: value}
			}
			node = parsed
		}
		entry.StructuredOverride = &node
		return
	}
}

// canonicalStreamSnapshot projects one direct-fill stream into the public legacy Stream shape.
func canonicalStreamSnapshot(store *fieldStore, ref streamRef, policy canonicalStreamPolicy) Stream {
	if store == nil || store.stream(ref) == nil {
		return Stream{}
	}
	store.streams[ref].SkipStreamOrder = policy.SkipStreamOrder
	store.streams[ref].SkipComputed = policy.SkipComputed
	store.streams[ref].HideTypeOrderXML = policy.HideTypeOrderXML
	if policy.DVDOrder {
		store.tableVersion = reportTables26
	}
	finalizeFieldStore(store)
	projection := projectTextStore(store, "")
	stream := Stream{Kind: store.streams[ref].Kind, canonicalPolicy: policy, codecIdentity: store.streams[ref].CodecIdentity}
	for _, projected := range projection.Streams {
		if projected.Kind == stream.Kind {
			stream.Fields = append([]Field(nil), projected.Fields...)
			break
		}
	}
	stream.canonicalSeed = make([]fieldEntry, 0, len(store.streams[ref].Fields))
	for _, entry := range store.streams[ref].Fields {
		key := firstNonEmpty(entry.StructuredKey, string(entry.Name))
		if entry.Generated && (key == "@type" || key == "@typeorder" || key == "StreamOrder") {
			continue
		}
		stream.canonicalSeed = append(stream.canonicalSeed, entry)
	}
	stream = publishCanonicalStreamCompatibilitySnapshot(stream, store)
	return stream
}

// storedStream owns one stream's canonical entries and projection ordering metadata.
type storedStream struct {
	Kind               StreamKind
	TextKind           StreamKind
	Fields             []fieldEntry
	TextSequence       int
	StructuredSequence int
	TypeOrder          int
	SkipStreamOrder    bool
	SkipComputed       bool
	HideTypeOrderXML   bool
	DirectCanonical    bool
	CodecIdentity      codecTableIdentity
}

// fieldStore is an ordered, per-report canonical field store.
//
// Its projection lock permits concurrent rendering after setup. XML compatibility data is
// initialized at most once before XML projection acquires the read lock.
type fieldStore struct {
	ref            string
	tableVersion   reportTableVersion
	streams        []storedStream
	nextSequence   uint32
	legacyGeneral  *Stream
	legacyStreams  []Stream
	legacySnapshot *legacyReportState
	finalized      bool
	xmlOnce        sync.Once
	projectionMu   sync.RWMutex
}

// Prepare appends a stream of kind and returns its stable store reference.
func (s *fieldStore) Prepare(kind StreamKind) streamRef {
	ref := streamRef(len(s.streams))
	s.streams = append(s.streams, storedStream{
		Kind:               kind,
		TextKind:           kind,
		TextSequence:       len(s.streams),
		StructuredSequence: len(s.streams),
	})
	return ref
}

// Fill applies value to name using mode and creates a known or dynamic entry when absent.
func (s *fieldStore) Fill(ref streamRef, name fieldName, value string, mode fillMode) {
	stream := s.stream(ref)
	if stream == nil {
		return
	}
	for index := range stream.Fields {
		entry := &stream.Fields[index]
		if entry.Name != name {
			continue
		}
		switch mode {
		case fillReplace:
			entry.Value.Text = value
		case fillFirstNonEmpty:
			if entry.Value.Text == "" && value != "" {
				entry.Value.Text = value
			}
		case fillAppend:
			if entry.Value.Text == "" {
				entry.Value.Text = value
			} else if value != "" {
				entry.Value.Text += " / " + value
			}
		}
		return
	}
	spec, known := lookupFieldSpec(stream.Kind, name)
	if !known {
		spec = fieldSpec{
			Name:          name,
			Options:       fieldOptions{ShowText: true, ShowStructured: true, ShowXML: true, ValueType: fieldValueString},
			StructuredKey: string(name),
			TextLabel:     string(name),
		}
	}
	s.appendEntry(stream, fieldEntry{
		Name:          name,
		Value:         fieldValue{Text: value},
		Dynamic:       !known,
		Options:       spec.Options,
		TextLabel:     spec.TextLabel,
		StructuredKey: spec.StructuredKey,
		DeriveString:  spec.StringSibling != "",
	})
}

// Clear removes every entry named name from ref.
func (s *fieldStore) Clear(ref streamRef, name fieldName) {
	stream := s.stream(ref)
	if stream == nil {
		return
	}
	stream.Fields = slices.DeleteFunc(stream.Fields, func(entry fieldEntry) bool {
		return entry.Name == name
	})
}

// Get returns the first value for name in ref.
func (s *fieldStore) Get(ref streamRef, name fieldName) (string, bool) {
	stream := s.stream(ref)
	if stream == nil {
		return "", false
	}
	for _, entry := range stream.Fields {
		if entry.Name == name {
			return entry.Value.Text, true
		}
	}
	return "", false
}

// stream returns ref's stored stream, or nil for an invalid reference.
func (s *fieldStore) stream(ref streamRef) *storedStream {
	if ref < 0 || int(ref) >= len(s.streams) {
		return nil
	}
	return &s.streams[ref]
}

// appendEntry assigns encounter sequence before appending entry.
func (s *fieldStore) appendEntry(stream *storedStream, entry fieldEntry) {
	entry.Sequence = s.nextSequence
	s.nextSequence++
	stream.Fields = append(stream.Fields, entry)
}

// storedScalarValues returns one preferred scalar per canonical key. Parser
// facts win over projected values.
func storedScalarValues(stream *storedStream) map[string]string {
	values := make(map[string]string, len(stream.Fields))
	for _, entry := range stream.Fields {
		key := firstNonEmpty(entry.StructuredKey, string(entry.Name))
		// A public JSONRaw override takes precedence over the old display row.
		if stream.Kind == StreamVideo && entry.Options.ShowStructured && entry.Node != nil &&
			slices.Contains([]string{"Width", "Height", "PixelAspectRatio", "DisplayAspectRatio", "BitRate", "BitRate_Nominal", "FrameRate", "FrameRate_Num", "FrameRate_Den"}, key) &&
			(entry.Node.Kind == structuredString || entry.Node.Kind == structuredNumber) {
			values[key] = entry.Node.Text
		}
		if !entry.Options.ShowStructured || entry.Node != nil || entry.Projected {
			continue
		}
		if _, exists := values[key]; !exists {
			values[key] = entry.Value.Text
		}
	}
	for _, entry := range stream.Fields {
		if !entry.Options.ShowStructured || entry.Node != nil || !entry.Projected {
			continue
		}
		key := firstNonEmpty(entry.StructuredKey, string(entry.Name))
		if _, exists := values[key]; !exists {
			values[key] = entry.Value.Text
		}
	}
	return values
}
