package mediainfo

import "strings"

type encoderLibrary struct {
	raw, name, version, date string
}

func (library encoderLibrary) fill(builder *canonicalStreamBuilder) {
	if library.raw == "" {
		return
	}
	builder.Fill("Encoded_Library", library.raw, "Writing library", library.display(""))
	builder.Structured("Encoded_Library_Name", library.name)
	builder.Structured("Encoded_Library_Version", library.version)
	builder.Structured("Encoded_Library_Date", library.date)
}

func (library encoderLibrary) replace(stream *Stream) {
	if library.raw == "" {
		return
	}
	replaceCanonicalSeedFill(stream, "Encoded_Library", library.raw, "Writing library", library.display(""))
	for _, component := range []struct {
		key   fieldName
		value string
	}{
		{"Encoded_Library_CompanyName", ""},
		{"Encoded_Library_Name", library.name},
		{"Encoded_Library_Version", library.version},
		{"Encoded_Library_Date", library.date},
	} {
		if component.value == "" {
			clearCanonicalSeedField(stream, component.key, "")
		} else {
			replaceCanonicalSeedFill(stream, component.key, component.value, "", "")
		}
	}
}

// encoderLibraryValues reads the structured library facts of one stream.
func encoderLibraryValues(values map[string]string) (encoderLibrary, string) {
	return encoderLibrary{
		raw: values["Encoded_Library"], name: values["Encoded_Library_Name"],
		version: values["Encoded_Library_Version"], date: values["Encoded_Library_Date"],
	}, values["Encoded_Library_CompanyName"]
}

// encoderLibraryDisplay composes the current components. A recorded
// independent suffix, such as a Matroska General ENCODER tag joined after
// MuxingApp, follows them while the current raw value still ends with it.
func encoderLibraryDisplay(stream *storedStream, values map[string]string) string {
	library, company := encoderLibraryValues(values)
	display := library.display(company)
	if library.name == "" {
		return display
	}
	for _, entry := range stream.Fields {
		if entry.Name == "Encoded_Library/String" && entry.Options.ShowText && entry.DisplaySuffix != "" {
			if strings.HasSuffix(library.raw, entry.DisplaySuffix) {
				display += entry.DisplaySuffix
			}
			break
		}
	}
	return display
}

// encoderLibraryDisplaySuffix recovers the independent suffix of a public
// display row from the components and raw value it was composed from.
func encoderLibraryDisplaySuffix(display string, values map[string]string) string {
	library, company := encoderLibraryValues(values)
	if library.name == "" {
		return ""
	}
	suffix, ok := strings.CutPrefix(display, library.display(company))
	if !ok || !strings.HasPrefix(suffix, " / ") || !strings.HasSuffix(library.raw, suffix) {
		return ""
	}
	return suffix
}

func (library encoderLibrary) display(company string) string {
	name := library.name
	if name == "" {
		return library.raw
	}
	if company != "" {
		name = company + " " + name
	}
	if library.version != "" {
		name += " " + library.version
	}
	if library.date != "" {
		name += " (" + library.date + ")"
	}
	return name
}
