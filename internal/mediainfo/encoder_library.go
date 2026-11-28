package mediainfo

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

func encoderLibraryDisplay(stream *storedStream, values map[string]string) string {
	for _, entry := range stream.Fields {
		if entry.Name == "Encoded_Library/String" && entry.Options.ShowText && entry.DisplayOverride {
			return entry.Value.Text
		}
	}
	return encoderLibrary{
		raw: values["Encoded_Library"], name: values["Encoded_Library_Name"],
		version: values["Encoded_Library_Version"], date: values["Encoded_Library_Date"],
	}.display(values["Encoded_Library_CompanyName"])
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
