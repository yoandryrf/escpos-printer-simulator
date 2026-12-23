# Print position and margins

**Why:** the simulator is for anyone, and many programs align columns with position commands. Skipping
them glues columns together, so the ticket does not look like the paper one.

**Goal:** support `ESC $`, `ESC \`, `GS L` and `GS W` in the receipt image, the text render and the API.

**Not included:** `GS P` (it also changes the units of paper feeds that work today; 1 unit stays 1 dot
and it keeps its warning), page mode (`ESC L`, `ESC W`, `GS $`, `GS \`), new dependencies.

## Approaches

- **Chosen: the decoder emits position ops and keeps margins in `Style`; the renderers apply them.**
  Dot-exact, and it follows the existing split between the two packages.
- Turn positions into spaces while decoding: shorter, but a space is 12 dots wide and positions are not.
- Track the cursor in the decoder: it would duplicate the font and wrapping logic of the renderers.

## Behavior

- `ESC $` moves to a dot counted from the left margin; `ESC \` moves by a signed 16-bit distance.
  A target outside the print area is ignored with a render warning.
- `GS L` / `GS W` only work at the start of a line; elsewhere they are ignored with a warning.
  `GS W 0` means the full width. `ESC @` restores both.
- The print area drives wrapping, justification, tabs, images, barcodes and QR codes.
  Cut lines and drawer/beep badges keep using the whole paper.
- Moving back overprints. A position before a left-justified image, barcode or QR moves it.
- Text render: columns of 12 dots; a move forward after text always leaves at least one space.

## Steps

1. Decoder: ops, style fields and line-start tracking → `internal/escpos` tests.
2. Image render: print area and cursor → `internal/render` tests at 80 and 58 mm.
3. Text render: same behavior in columns → `internal/render` tests.
4. New fixture `layout-columns.bin` with goldens; every existing golden stays byte-identical.
5. README, vet, full tests, short fuzz runs and a look at the real UI.
