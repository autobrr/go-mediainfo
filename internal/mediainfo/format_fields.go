package mediainfo

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

func formatPixels(value uint64) string {
	if value == 0 {
		return ""
	}
	return formatThousandsText(strconv.FormatUint(value, 10)) + " pixels"
}

func formatChannels(value uint64) string {
	if value == 0 {
		return ""
	}
	if value == 1 {
		return "1 channel"
	}
	return fmt.Sprintf("%d channels", value)
}

func formatSampleRate(rate float64) string {
	return formatSampleRateQuantity(rate, false)
}

// formatSampleRateQuantity formats canonical hertz using the selected unit dialect.
func formatSampleRateQuantity(rate float64, raw bool) string {
	if rate <= 0 {
		return ""
	}
	if rate >= 1000 {
		unit := "kHz"
		if raw {
			unit = "KHz"
		}
		return fmt.Sprintf("%.1f %s", rate/1000, unit)
	}
	return fmt.Sprintf("%.0f Hz", rate)
}

func formatBitDepth(bits uint8) string {
	if bits == 0 {
		return ""
	}
	return fmt.Sprintf("%d bits", bits)
}

func formatAspectRatio(width, height uint64) string {
	if width == 0 || height == 0 {
		return ""
	}
	return formatDisplayAspectRatio(float64(width) / float64(height))
}

// formatDisplayAspectRatio maps a positive aspect ratio to MediaInfo's named
// interval table (File__Analyze_Streams.cpp), retaining the adopted 9:16 and
// 2.39:1 conventions and falling back to a three-decimal string.
func formatDisplayAspectRatio(dar float64) string {
	if dar <= 0 || math.IsNaN(dar) || math.IsInf(dar, 0) {
		return ""
	}
	switch {
	case dar >= 0.54 && dar < 0.58:
		return "9:16"
	case dar >= 1.23 && dar < 1.27:
		return "5:4"
	case dar >= 1.30 && dar < 1.37:
		return "4:3"
	case dar >= 1.45 && dar < 1.55:
		return "3:2"
	case dar >= 1.55 && dar < 1.65:
		return "16:10"
	case dar >= 1.65 && dar < 1.70:
		return "5:3"
	case dar >= 1.74 && dar < 1.82:
		return "16:9"
	case dar >= 1.82 && dar < 1.88:
		return "1.85:1"
	case dar >= 2.15 && dar < 2.22:
		return "2.2:1"
	case dar >= 2.23 && dar < 2.30:
		return "2.25:1"
	case dar >= 2.30 && dar < 2.37:
		return "2.35:1"
	case dar >= 2.37 && dar < 2.45:
		return "2.39:1"
	default:
		return fmt.Sprintf("%.3f", dar)
	}
}

func formatDisplayAspectRatioString(value string) string {
	ratio, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return ""
	}
	return formatDisplayAspectRatio(ratio)
}

// formatRatio3 formats the exact binary value of a positive ratio to three
// decimal places. MediaInfo v23.04 divides container ratios as float32 and
// codec ratios as float64, which decides half-step results such as 1590/800.
func formatRatio3(value float64) string {
	if value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return ""
	}
	return fmt.Sprintf("%.3f", value)
}

// formatRotationString formats a nonzero numeric rotation in degrees.
// Zero rotation stays structured-only and returns "".
func formatRotationString(value string) string {
	rot, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || math.IsNaN(rot) || math.IsInf(rot, 0) || rot == 0 {
		return ""
	}
	return fmt.Sprintf("%.0f°", math.Round(rot))
}

// formatBitsPerPixelFrame retains the CLI's float32 arithmetic before decimal rounding.
func formatBitsPerPixelFrame(bitrate float64, width, height uint64, fps float64) string {
	if bitrate <= 0 || width == 0 || height == 0 || fps <= 0 {
		return ""
	}
	value := float32(bitrate) / (float32(width) * float32(height) * float32(fps))
	return fmt.Sprintf("%.3f", value)
}

// pixelDensityFromFields formats Bits/(Pixel*Frame) from canonical field values,
// preserving full rational frame-rate precision when numerator/denominator match.
// Theora's fraction is derived from its decimal rate, which v23.04 and v26.10 divide by.
func pixelDensityFromFields(get func(string) string) string {
	bps, _ := strconv.ParseFloat(get("BitRate"), 64)
	if bps <= 0 && get("Format") != "Theora" {
		bps, _ = strconv.ParseFloat(get("BitRate_Nominal"), 64)
	}
	w, _ := strconv.ParseUint(get("Width"), 10, 64)
	h, _ := strconv.ParseUint(get("Height"), 10, 64)
	fps, _ := strconv.ParseFloat(get("FrameRate"), 64)
	if fps > 0 && get("Format") != "Theora" {
		num, numErr := strconv.ParseFloat(get("FrameRate_Num"), 64)
		den, denErr := strconv.ParseFloat(get("FrameRate_Den"), 64)
		if numErr == nil && denErr == nil && num > 0 && den > 0 {
			if ratio := num / den; math.Abs(ratio-fps) < 0.001 {
				fps = ratio
			}
		}
	}
	return formatBitsPerPixelFrame(bps, w, h, fps)
}

// refreshExistingCanonicalPixelDensity recalculates an already-present density
// field from the stream's current canonical bitrate, dimensions, and frame rate.
func refreshExistingCanonicalPixelDensity(stream *Stream) {
	if stream == nil || stream.Kind != StreamVideo {
		return
	}
	structuredDensity, _ := canonicalSeedValue(*stream, "Bits-(Pixel*Frame)")
	_, hasText := canonicalSeedTextValue(*stream, "Bits/(Pixel*Frame)")
	if structuredDensity == "" && !hasText {
		return
	}
	density := pixelDensityFromFields(func(name string) string {
		v, _ := canonicalSeedValue(*stream, fieldName(name))
		return v
	})
	if density == "" {
		return
	}
	if structuredDensity != "" {
		replaceCanonicalSeedFill(stream, "Bits-(Pixel*Frame)", density, "Bits/(Pixel*Frame)", density)
	} else {
		replaceCanonicalSeedText(stream, "Bits/(Pixel*Frame)", density)
	}
}

func formatStreamSize(bytes int64, total int64) string {
	return formatStreamSizeQuantity(bytes, total, true)
}

func formatStreamSizeQuantity(bytes int64, total int64, group bool) string {
	if bytes <= 0 || total <= 0 {
		return ""
	}
	percent := int(math.Round(float64(bytes) * 100 / float64(total)))
	return fmt.Sprintf("%s (%d%%)", formatByteQuantity(bytes, group), percent)
}
