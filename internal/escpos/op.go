// Package escpos decodes ESC/POS byte streams into typed operations. It has no I/O and no global state.
package escpos

// Kind identifies what an Op does.
type Kind string

const (
	KindInit        Kind = "init"
	KindText        Kind = "text"
	KindLF          Kind = "lf"
	KindFeedLines   Kind = "feed_lines"
	KindFeedDots    Kind = "feed_dots"
	KindStyle       Kind = "style"
	KindConfig      Kind = "config"
	KindTab         Kind = "tab"
	KindPosition    Kind = "position"
	KindCut         Kind = "cut"
	KindImage       Kind = "image"
	KindDefineImage Kind = "define_image"
	KindMissingLogo Kind = "missing_logo" // Text names the logo
	KindBarcode     Kind = "barcode"
	KindQR          Kind = "qr"
	KindPDF417      Kind = "pdf417"
	KindDrawerKick  Kind = "drawer_kick"
	KindBeep        Kind = "beep"
	KindStatusQuery Kind = "status_query"
	KindASB         Kind = "asb"
	KindRealtime    Kind = "realtime_request"
	KindUnknown     Kind = "unknown"
)

// Style is the full character/print state. Ops that carry a Style carry the state after the op.
type Style struct {
	Font          int   `json:"font"`
	Bold          bool  `json:"bold"`
	Underline     int   `json:"underline"`
	DoubleStrike  bool  `json:"double_strike"`
	Reverse       bool  `json:"reverse"`
	UpsideDown    bool  `json:"upside_down"`
	Width         int   `json:"width"`
	Height        int   `json:"height"`
	Justify       int   `json:"justify"`
	LineSpacing   int   `json:"line_spacing"`
	CodePage      int   `json:"code_page"`
	Charset       int   `json:"charset"`
	Tabs          []int `json:"tabs"`
	BarcodeHeight int   `json:"barcode_height"`
	BarcodeWidth  int   `json:"barcode_width"`
	HRIPos        int   `json:"hri_pos"`
	HRIFont       int   `json:"hri_font"`
	MarginLeft    int   `json:"margin_left,omitempty"`
	PrintWidth    int   `json:"print_width,omitempty"` // 0 means up to the paper edge
}

// DefaultStyle is the state after power-on or ESC @. Nil Tabs means the default stop every 8 columns.
func DefaultStyle() Style {
	return Style{Width: 1, Height: 1, LineSpacing: 30, BarcodeHeight: 162, BarcodeWidth: 3}
}

// Image is a 1-bit bitmap. Bits are row-major, MSB first, stride (Width+7)/8.
type Image struct {
	Source string `json:"source"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	ScaleX int    `json:"scale_x"`
	ScaleY int    `json:"scale_y"`
	Inline bool   `json:"inline,omitempty"`
	Sum    string `json:"sum"`
	Bits   []byte `json:"-"`
}

// At reports whether dot (x, y) is black.
func (im *Image) At(x, y int) bool {
	return im.Bits[y*((im.Width+7)/8)+x/8]&(0x80>>(x%8)) != 0
}

// Barcode is a 1D barcode with the settings in force when it was printed.
type Barcode struct {
	Type        string `json:"type"`
	Data        string `json:"data"`
	Height      int    `json:"height"`
	ModuleWidth int    `json:"module_width"`
	HRIPos      int    `json:"hri_pos"`
	HRIFont     int    `json:"hri_font"`
}

// QR is a stored QR symbol at print time.
type QR struct {
	Data  string `json:"data"`
	Model int    `json:"model"`
	Size  int    `json:"size"`
	EC    string `json:"ec"`
}

// PDF417 is a stored PDF417 symbol at print time.
type PDF417 struct {
	Data      string `json:"data"`
	Columns   int    `json:"columns"` // 0 for automatic, like Rows
	Rows      int    `json:"rows"`
	Width     int    `json:"width"`      // dots per module
	RowHeight int    `json:"row_height"` // in module widths
	Level     int    `json:"level"`      // error correction level, used if Ratio is 0
	Ratio     int    `json:"ratio"`      // error correction words per 10 data words
}

// Move changes the print position on the current line: to Dots from the left margin, or by Dots if Relative.
type Move struct {
	Relative bool `json:"relative,omitempty"`
	Dots     int  `json:"dots"`
}

type Kick struct {
	Pin   int `json:"pin"`
	OnMs  int `json:"on_ms"`
	OffMs int `json:"off_ms"`
}

type Beep struct {
	Times int `json:"times"`
	Ms    int `json:"ms"`
}

type Cut struct {
	Partial  bool `json:"partial"`
	FeedDots int  `json:"feed_dots"`
}

// Query is a status request the printer must answer on the socket.
type Query struct {
	Kind string `json:"kind"`
	N    int    `json:"n"`
}

// Op is one decoded command or text run. Hex holds at most the first 32 bytes; Len is the full length.
type Op struct {
	Kind    Kind     `json:"kind"`
	Name    string   `json:"name"`
	Offset  int      `json:"offset"`
	Len     int      `json:"len"`
	Hex     string   `json:"hex"`
	Text    string   `json:"text,omitempty"`
	N       int      `json:"n,omitempty"`
	Style   *Style   `json:"style,omitempty"`
	Move    *Move    `json:"move,omitempty"`
	Image   *Image   `json:"image,omitempty"`
	Barcode *Barcode `json:"barcode,omitempty"`
	QR      *QR      `json:"qr,omitempty"`
	PDF417  *PDF417  `json:"pdf417,omitempty"`
	Kick    *Kick    `json:"kick,omitempty"`
	Beep    *Beep    `json:"beep,omitempty"`
	Cut     *Cut     `json:"cut,omitempty"`
	Query   *Query   `json:"query,omitempty"`
	Warning string   `json:"warning,omitempty"`
}
