# 0003: Visible Video pixel aspect ratio

Status: accepted, 2026-12-12.

Scoped exception to [ADR 0001](0001-parity-baseline-and-output-scope.md) and
[ADR 0002](0002-dvd-parity-reference.md). It covers the visibility of one
field. Every other decision in both records stays in effect.

## Context

Official MediaInfo v23.04 and v26.10 calculate the Video pixel aspect ratio
(PAR) and report it in JSON and XML, but hide it in default text output. The
decision on issue #89 followed that convention and hid the row.

A screenshot that is corrected for slightly non-square pixels can have
different dimensions from the reported width × height. Without the PAR, the
report does not explain that small difference. Real files show it:

| Sample | Width × height | PAR |
| --- | --- | --- |
| C629648 | 1024×466 | 0.999 |
| C003438 | 1920×1038 | 1.002 |
| C000171 | 704×528 | 1.000 |

## Decision

1. Show the primary Video PAR once, directly before the display aspect ratio,
   in friendly text, raw text, CSV and HTML. This applies to every container,
   including DVD. The maintainer approved this difference.
2. Show the value that JSON and XML report, with its three decimals. Keep
   `1.000` and small deviations such as `0.999`. Do not round to a square
   pixel. When there is no PAR, show no row.
3. Use the official names and order: `Pixel aspect ratio`, and
   `PixelAspectRatio` in raw text. Both official versions print these with
   `--Full`.
4. Do not add a row for the Original PAR. JSON, XML and other track kinds do
   not change. The pinned tables also do not change; the exception is in the
   table loader.

For this field only, this overrides the convention rules in ADR 0001 decisions
4 to 6 and ADR 0002 decision 3. Record the difference as "Maintainer-approved
convention". It is not a wrong official value, and it does not allow other
hidden fields to be shown.

## Consequences

Text comparisons with official MediaInfo show one more line for each Video
track that has a PAR. This line is expected. The row is also in the public
`Fields` of a report. An edit to the row changes the PAR, and deleting the row
removes the PAR from all formats.
