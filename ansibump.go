// Package ansibump converts ANSI escape sequences such as colors,
// cursor movements, and character deletions, into a HTML representation.
//
//nolint:cyclop,gochecknoglobals
package ansibump

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"slices"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

var (
	ErrReader     = errors.New("reader is nil")
	ErrUnexpected = errors.New("unexpected parameters")
	ErrRecognized = errors.New("unrecognised parameters")
	ErrParam      = errors.New("encountered ';' without parameter")
	ErrExpect0or1 = errors.New("expected 0 or 1 parameters")
	ErrExpect0or2 = errors.New("expected 0 or 2 parameters")
	ErrExpect1    = errors.New("expected 1 parameter")
	ErrUnknownCSI = errors.New("unrecognized CSI final byte")
	ErrUnknownCtr = errors.New("unrecognized control byte")
	ErrUnknownEsc = errors.New("unrecognized ESC sequence after ESC")
)

const (
	NUL = 0x00 // NUL is an ASCII null character
	EOF = 0x1a // EOF is the MS-DOS end-of-file character value
	ESC = 0x1b // ESC is the escape control character code

	Reset        = 0
	Bold         = 1
	NotBold      = 21
	NotBoldFaint = 22
	Underline    = 4
	NotUnderline = 24
	Blink        = 5
	NotBlink     = 25
	Invert       = 7
	NotInvert    = 27
	DefaultFG    = 39
	DefaultBG    = 49
	FG1st        = 30
	FGEnd        = 37
	BG1st        = 40
	BGEnd        = 47
	BrightFG1st  = 90
	BrightFGEnd  = 97
	BrightBG1st  = 100
	BrightBGEnd  = 107
	SetFG        = 38
	SetBG        = 48
)

// Palette sets the ANSI 4-bit color codes to a colorset of RGB values.
// The ANSI standard never formalized color values and it was left to the system to determine.
// Wikipedia has a [useful table] of the common palettes.
//
// [useful table]: https://en.wikipedia.org/wiki/ANSI_escape_code#3-bit_and_4-bit
type Palette uint

const (
	CGA16   Palette = iota // Color Graphics Adapter colorset defined by IBM for the PC in 1981
	Xterm16                // Xterm terminal emulator program for the X Window System colorset from the mid-1980s
	DP2                    // DP2 is a Commodore Amiga era Deluxe Paint II colorset that mimics the colors of CGA16
)

// BlinkMode defines how ANSI SGR 5 (\x1b[5m) is interpreted.
type BlinkMode int

const (
	BlinkOff  BlinkMode = iota // BlinkOff is used to force no blinking and no iCE colors (default).
	BlinkText                  // BlinkText interprets SGR 5 as blinking text.
	BlinkICE                   // BlinkICE interprets SGR 5 as high-intensity / bright background (iCE color support).
)

func (b BlinkMode) String() string {
	switch b {
	case BlinkOff:
		return "off"
	case BlinkText:
		return "blink"
	case BlinkICE:
		return "ice"
	default:
		return "unknown"
	}
}

// Color code represented as hexadecimal numeric value.
// These are often 6 digit values RRGGBB (red, green, blue),
// however, certain values can be shortened to 3 digit values.
//
// For example, the code of CGA red "aa0000" (red: aa, green: 00, blue: 00) can shortened to "a00".
type Color string

const (
	CBlack     Color = "000"    // cga black
	CRed       Color = "a00"    // red
	CGreen     Color = "0a0"    // green
	CBrown     Color = "a50"    // yellow
	CBlue      Color = "00a"    // blue
	CMagenta   Color = "a0a"    // magenta
	CCyan      Color = "0aa"    // cyan
	CGray      Color = "aaa"    // white
	CDarkGray  Color = "555"    // bright black
	CLRed      Color = "f55"    // bright red
	CLGreen    Color = "5f5"    // bright green
	CYellow    Color = "ff5"    // bright yellow
	CLBlue     Color = "55f"    // bright blue
	CLMagenta  Color = "f5f"    // bright magenta
	CLCyan     Color = "5ff"    // bright cyan
	CWhite     Color = "fff"    // bright white
	XBlack     Color = "000"    // xterm black
	XMarron    Color = "800000" // red
	XGreen     Color = "008000" // green
	XOlive     Color = "808000" // yellow
	XNavy      Color = "000080" // blue
	XPurple    Color = "800080" // magenta
	XTeal      Color = "008080" // cyan
	XSilver    Color = "c0c0c0" // white
	XGray      Color = "808080" // bright black
	XRed       Color = "f00"    // bright red
	XLime      Color = "0f0"    // bright green
	XYellow    Color = "ff0"    // bright yellow
	XBlue      Color = "00f"    // bright blue
	XFuchsia   Color = "f5f"    // bright magenta
	XAqua      Color = "0ff"    // bright cyan
	XWhite     Color = "fff"    // bright white
	DPBlack    Color = "000"    // deluxe paint ii black
	DPRed      Color = "a80000" // red
	DPGreen    Color = "008800" // green
	DPBrown    Color = "a85420" // brown
	DPBlue     Color = "0000fc" // blue
	DPMagenta  Color = "cc0088" // magenta
	DPCyan     Color = "00a8fc" // cyan
	DPGray     Color = "747474" // white
	DPDarkGray Color = "646464" // bright black
	DPLRed     Color = "ec0000" // bright red
	DPLGreen   Color = "88fc00" // bright green
	DPYellow   Color = "fcec00" // bright yellow
	DPLBlue    Color = "0074cc" // bright blue
	DPLMagenta Color = "cc00ec" // bright magenta
	DPLCyan    Color = "00dcdc" // bright cyan
	DPWhite    Color = "fcfcfc" // bright white
)

const (
	cent      = 0x9b
	space     = 0x20
	last      = 255
	underline = "text-decoration:underline;"
)

// BG returns the CSS background-color property and color value.
func (c Color) BG() string {
	if c == "" {
		return ""
	}

	return "background-color:#" + string(c) + ";"
}

// FG returns the CSS color property and color value.
func (c Color) FG() string {
	if c == "" {
		return ""
	}

	return "color:#" + string(c) + ";"
}

type Colors [16]Color

// DefaultFG will return the "white" variant of the color palette,
// which can be used as the default foreground color.
func (c Colors) DefaultFG() Color {
	const white = 7

	return c[white]
}

// DefaultBG will return the "black" variant of the color palette,
// which can be used as the default background color.
func (c Colors) DefaultBG() Color {
	const black = 0

	return c[black]
}

func CGA() Colors {
	return Colors{
		CBlack, CRed, CGreen, CBrown, CBlue, CMagenta, CCyan, CGray,
		CDarkGray, CLRed, CLGreen, CYellow, CLBlue, CLMagenta, CLCyan, CWhite,
	}
}

func Xterm() Colors {
	return Colors{
		XBlack, XMarron, XGreen, XOlive, XNavy, XPurple, XTeal, XSilver,
		XGray, XRed, XLime, XYellow, XBlue, XFuchsia, XAqua, XWhite,
	}
}

func DPaint2() Colors {
	return Colors{
		DPBlack, DPRed, DPGreen, DPBrown, DPBlue, DPMagenta, DPCyan, DPGray,
		DPDarkGray, DPLRed, DPLGreen, DPYellow, DPLBlue, DPLMagenta, DPLCyan, DPWhite,
	}
}

// Attribute describes styling for a single character cell.
type Attribute struct {
	FG        string // FG is a foreground hex color like "rrggbb" or (no leading #) or empty for default
	BG        string // BG is a background hex color like "rrggbb"
	Bold      bool   // Bold toggles a lighter color variation
	Underline bool   // Underline toggles a underline text decoration
	Inverse   bool   // Inverse swaps the background and foreground colors
	Blink     bool   // Blink toggles blinking text
	ICE       bool   // ICE toggles bright/high-intensity background
}

// Decoder maintains the screen buffer and cursor state while parsing ANSI.
type Decoder struct {
	charset        *charmap.Charmap
	palette        Palette
	buffer         [][]cell
	currentLine    []cell
	x, y           int
	savedX, savedY int
	width          int
	defaultFG      Color
	defaultBG      Color
	amigaParser    bool
	strict         bool
	blink          BlinkMode
}

// cell in the output buffer.
type cell struct {
	Attr Attribute
	Char rune
}

// Customizer is optional, and is used to configure the parsing of the ANSI encoded text.
//
// Usually, the defaults work for most texts.
type Customizer struct {
	// Width is the number of columns of the ANSI encoded text.
	// If a value provided is <= 0, then a common an 80 columns value is used.
	Width int
	// The AmigaParser should be set to false except with edge cases where unusual
	// Commodore Amiga specific encodings are to be parsed.
	AmigaParser bool
	// Strict is a debug mode that will throw errors when the ANSI includes malformed and invalid data or values.
	Strict bool
	// Color Palette can either be CGA16, Xterm16, or DP2.
	//   - CGA16 is the default, it is the Color Graphics Adapter colorset defined by IBM for the PC in 1981.
	//   - Xterm16 is the Xterm terminal emulator program for the X Window System colorset from the mid-1980s.
	//   - DP2 is a Commodore Amiga era Deluxe Paint II colorset that mimics the colors of CGA16.
	Color Palette
	// Blink sets the interpretation of the blink/iCE SGR code.
	// The default (BlinkOff) ignores SGR 5 for backward compatibility.
	Blink BlinkMode
	// CharSet is the simple character encoding used by the text.
	//
	// Generally the charset of ANSI art should be [charmap.CodePage437],
	// however artworks for the Commodore Amiga are often [charmap.ISO8859_1].
	// Modern artworks or terminal text will usually be in UTF-8 encoding
	// which can be set with CharSet = nil or CharSet = [charmap.XUserDefined].
	CharSet *charmap.Charmap
}

const DefaultColumns = 80

// NewDecoder creates a Decoder with an optional Customizer.
// If c is nil then default values are used.
func NewDecoder(c *Customizer) *Decoder {
	if c == nil {
		c = &Customizer{}
	}
	width := c.Width
	if width <= 0 {
		width = DefaultColumns
	}

	defaultCharSet := charmap.XUserDefined
	charset := c.CharSet
	if charset == nil {
		charset = defaultCharSet
	}

	singleEmptyRow := [][]cell{{}}

	var def style
	def.set(c.Color)

	return &Decoder{
		charset:     charset,
		palette:     c.Color,
		buffer:      singleEmptyRow,
		x:           0,
		y:           0,
		width:       width,
		defaultFG:   def.fg,
		defaultBG:   def.bg,
		amigaParser: c.AmigaParser,
		strict:      c.Strict,
		blink:       c.Blink,
	}
}

// Bytes returns the HTML elements of the ANSI encoded text found in the Reader.
//
// The parser configurations and arguments are configured using the [Customizer].
func (c *Customizer) Bytes(r io.Reader) ([]byte, error) {
	const format = "customizer bytes %s: %w"
	if r == nil {
		return nil, fmt.Errorf(format, "argument", ErrReader)
	}

	d := NewDecoder(c)
	err := d.Decode(r)
	if err != nil {
		return nil, fmt.Errorf(format, "read", err)
	}

	var b bytes.Buffer
	err = d.Write(&b)
	if err != nil {
		return nil, fmt.Errorf(format, "write", err)
	}

	return b.Bytes(), nil
}

// String returns the HTML elements of the ANSI encoded text found in the Reader.
//
// The parser configurations and arguments are configured using the [Customizer].
func (c *Customizer) String(r io.Reader) (string, error) {
	const format = "customizer string %s: %w"
	if r == nil {
		return "", fmt.Errorf(format, "argument", ErrReader)
	}

	d := NewDecoder(c)
	err := d.Decode(r)
	if err != nil {
		return "", fmt.Errorf(format, "read", err)
	}

	var b bytes.Buffer
	err = d.Write(&b)
	if err != nil {
		return "", fmt.Errorf(format, "write", err)
	}

	return b.String(), nil
}

// Bytes returns the HTML elements of the ANSI encoded text found in the Reader.
// It assumes the Reader is using IBM Code Page 437 encoding.
// If width is <= 0, an 80 columns value is used.
func Bytes(r io.Reader, width int) ([]byte, error) {
	cust := Customizer{
		Width:       width,
		AmigaParser: false,
		Strict:      false,
		Color:       CGA16,
		CharSet:     charmap.CodePage437,
	}

	return cust.Bytes(r)
}

// String returns the HTML elements of the ANSI encoded text found in the Reader.
// It assumes the Reader is using IBM Code Page 437 encoding.
// If width is <= 0, an 80 columns value is used.
func String(r io.Reader, width int) (string, error) {
	cust := Customizer{
		Width:       width,
		AmigaParser: false,
		Strict:      false,
		Color:       CGA16,
		CharSet:     charmap.CodePage437,
	}

	return cust.String(r)
}

// WriteTo writes to w the HTML elements of the ANSI encoded text found in the Reader.
// It assumes the Reader is using IBM Code Page 437 encoding.
// If width is <= 0, an 80 columns value is used.
//
// The return int is the number of bytes written.
func WriteTo(r io.Reader, w io.Writer, width int) (int, error) {
	cust := Customizer{
		Width:       width,
		AmigaParser: false,
		Strict:      false,
		Color:       CGA16,
		CharSet:     charmap.CodePage437,
	}
	p, err := cust.Bytes(r)
	if err != nil {
		return 0, err
	}

	if w == nil {
		w = io.Discard
	}
	i, err := w.Write(p)
	if err != nil {
		return i, fmt.Errorf("buffer write to: %w", err)
	}

	return i, nil
}

// Write writes to w the full HTML fragment with outer div using default colors and inner lines joined with newlines.
func (d *Decoder) Write(w io.Writer) error {
	if w == nil {
		w = io.Discard
	}

	var err error
	write := func(s string) {
		if err != nil {
			return
		}
		if _, wErr := io.WriteString(w, s); err != nil {
			err = fmt.Errorf("write: %w", wErr)
		}
	}

	lines := d.Lines(d.palette)
	defaultFG := d.defaultFG
	defaultBG := d.defaultBG

	write(`<div style="`)
	write(defaultFG.FG())
	write(defaultBG.BG())
	write(`">`)
	for i, line := range lines {
		if i > 0 {
			write("\n")
		}
		write(line)
	}
	write(`</div>`)

	return err
}

// Lines renders each buffer line into a single HTML string.
// Each contiguous run of identical attributes is wrapped in a <span style="...">.
func (d *Decoder) Lines(pal Palette) []string {
	var defaults style
	defaults.set(pal)

	lines := make([]string, 0, len(d.buffer))
	for _, cells := range d.buffer {
		if len(cells) == 0 {
			lines = append(lines, "")

			continue
		}

		var line strings.Builder
		lastAttr := cells[0].Attr
		elems := make([]rune, 0, len(cells))

		flushSpan := func() {
			if len(elems) == 0 {
				return
			}
			style := buildStyle(lastAttr, defaults)
			if lastAttr.Blink {
				line.WriteString(`<span class="ansi-blink" style="`)
			} else {
				line.WriteString(`<span style="`)
			}
			line.WriteString(html.EscapeString(style))
			line.WriteString(`">`)
			// Idiomatic: cast []rune directly to string
			line.WriteString(html.EscapeString(string(elems)))
			line.WriteString(`</span>`)
			// reset the elems buffer, reusing the memory
			elems = elems[:0]
		}

		for _, cell := range cells {
			if lastAttr != cell.Attr {
				flushSpan()
				lastAttr = cell.Attr
			}
			elems = append(elems, cell.Char)
		}

		flushSpan()
		lines = append(lines, line.String())
	}

	return lines
}

// Decode reads bytes from r and interprets ANSI sequences, updating the buffer.
func (d *Decoder) Decode(r io.Reader) error {
	const format = "decoder decode %s: %w"
	if d.amigaParser {
		var err error
		r, err = d.amigaFixes(r)
		if err != nil {
			return fmt.Errorf(format, "", err)
		}
	}

	br := bufio.NewReader(r)
	cur := defaultAttr(d.palette)

	const substr = "code page"
	utf8Mode := d.charset == nil || d.charset == charmap.XUserDefined
	codepage := d.charset != nil && strings.Contains(strings.ToLower(d.charset.String()), substr)
	lineWrap := false

	for {
		b, err := br.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}

			return fmt.Errorf(format, "read byte", err)
		}

		if b >= space {
			err := d.decodePrintable(br, b, cur, utf8Mode)
			if err != nil {
				return err
			}

			continue
		}

		done, err := d.decodeControl(br, b, &cur, &lineWrap, codepage)
		if err != nil {
			return err
		}
		if done {
			return nil
		}
	}
}

func resetCell(param int, params []int) (bool, int, []int) {
	params = append(params, param)

	return false, 0, params
}

func inProgress(cb byte, pip bool, param int) (bool, int) {
	if !pip {
		return true, int(cb - '0')
	}

	value := param*10 + int(cb-'0') //nolint:mnd

	return pip, value
}

// setWrapping uses the non-standard, [Screen Modes] controls found in ANSI.SYS.
// Only enable line wrapping (ESC[=7h) and disable line wrapping are used (ESC[=7l).
// Setting graphics and text modes are skipped.
//
// [Screen Modes]: https://gist.github.com/ConnerWill/d4b6c776b509add763e17f9f113fd25b
func setWrapping(cb byte, linewrap, current bool) bool {
	if linewrap && cb == 'l' {
		return false
	}

	if linewrap && cb == 'h' {
		return true
	}

	return current
}

func wrapMode(cb byte) bool {
	return cb == '7'
}

// CursorUp moves cursor up.
// Attr: CUU.
func (d *Decoder) CursorUp(params []int) error {
	if len(params) == 0 {
		n := d.y - 1
		d.setCursor(nil, &n)

		return nil
	}

	if len(params) == 1 {
		n := d.y - cursor(params)
		d.setCursor(nil, &n)

		return nil
	}

	if d.strict {
		return fmt.Errorf("CUU A: %w: %v", ErrExpect0or1, params)
	}

	return nil
}

// CursorDown moves cursor down.
// Attr: CUD.
func (d *Decoder) CursorDown(params []int) error {
	if len(params) == 0 {
		n := d.y + 1
		d.setCursor(nil, &n)

		return nil
	}

	if len(params) == 1 {
		n := d.y + cursor(params)
		d.setCursor(nil, &n)

		return nil
	}

	if d.strict {
		return fmt.Errorf("CUD B: %w: %v", ErrExpect0or1, params)
	}

	return nil
}

// CursorForward moves cursor forward.
// Attr: CUF.
func (d *Decoder) CursorForward(params []int) error {
	if len(params) == 0 {
		n := d.x + 1
		d.setCursor(&n, nil)

		return nil
	}

	if len(params) == 1 {
		n := d.x + cursor(params)
		d.setCursor(&n, nil)

		return nil
	}

	if d.strict {
		return fmt.Errorf("CUF C: %w: %v", ErrExpect0or1, params)
	}

	return nil
}

// CursorBack moves cursor back.
// Attr: CUB.
func (d *Decoder) CursorBack(params []int) error {
	if len(params) == 0 {
		n := d.x - 1
		d.setCursor(&n, nil)

		return nil
	}

	if len(params) == 1 {
		n := d.x - cursor(params)
		d.setCursor(&n, nil)

		return nil
	}

	if d.strict {
		return fmt.Errorf("CUB D: %w: %v", ErrExpect0or1, params)
	}

	return nil
}

// cursor enforces the ANSI spec where parameter of 0 defaults to 1.
func cursor(params []int) int {
	if len(params) == 0 {
		return 1
	}

	val := params[0]
	if val == 0 {
		return 1
	}

	return val
}

// CursorNextLine moves cursor down to the beginning of the line.
// Attr: CNL.
func (d *Decoder) CursorNextLine(params []int) error {
	if len(params) == 0 {
		zero := 0
		n := d.y + 1
		d.setCursor(&zero, &n)

		return nil
	}

	if len(params) == 1 {
		zero := 0
		n := d.y + cursor(params)
		d.setCursor(&zero, &n)

		return nil
	}

	if d.strict {
		return fmt.Errorf("CNL E: %w: %v", ErrExpect0or1, params)
	}

	return nil
}

// CursorPreviousLine moves cursor up to the beginning of the line.
// Attr: CPL.
func (d *Decoder) CursorPreviousLine(params []int) error {
	if len(params) == 0 {
		zero := 0
		n := d.y - 1
		d.setCursor(&zero, &n)

		return nil
	}

	if len(params) == 1 {
		zero := 0
		n := d.y - cursor(params)
		d.setCursor(&zero, &n)

		return nil
	}

	if d.strict {
		return fmt.Errorf("CPL F: %w: %v", ErrExpect0or1, params)
	}

	return nil
}

// CursorHorizontalAbsolute moves the cursor to column.
// Attr: CHA.
func (d *Decoder) CursorHorizontalAbsolute(params []int) error {
	// Per ECMA-48 (CHA), the column parameter is 1-based (defaulting to 1),
	// so it is converted to a 0-based index for the internal buffer.
	if len(params) == 0 {
		n := 0
		d.setCursor(&n, nil)

		return nil
	}

	if len(params) == 1 {
		n := toIndex(params[0])
		d.setCursor(&n, nil)

		return nil
	}

	if d.strict {
		return fmt.Errorf("CHA G: %w: %v", ErrExpect0or1, params)
	}

	return nil
}

// CursorPosition moves the cursor to row and column.
// Attr: CUP.
func (d *Decoder) CursorPosition(params []int) error {
	const format = "CUP H/f: %w: %v"

	const (
		cup0 = 0
		cup1 = 1
		cup2 = 2
	)

	if len(params) == cup0 {
		x, y := 0, 0
		d.setCursor(&x, &y)

		return nil
	}

	if len(params) == cup1 {
		if d.strict {
			return fmt.Errorf(format, ErrExpect0or2, params)
		}
		y := toIndex(params[0])
		x := 0
		d.setCursor(&x, &y)

		return nil
	}

	if len(params) == cup2 {
		y := toIndex(params[0])
		x := toIndex(params[1])
		d.setCursor(&x, &y)

		return nil
	}

	if d.strict {
		return fmt.Errorf(format, ErrExpect0or2, params)
	}

	return nil
}

func toIndex(param int) int {
	if param <= 1 {
		return 0
	}

	return param - 1
}

// EraseInDisplay clears part of the screen.
// Attr: ED.
func (d *Decoder) EraseInDisplay(params []int) error {
	param := 0
	if len(params) > 0 {
		param = params[0]
	}

	const (
		erase0 = 0 // from cursor to end of screen
		erase1 = 1 // from start of screen up to cursor
		erase2 = 2 // entire screen
		erase3 = 3 // entire screen + scrollback buffer
	)

	switch param {
	case erase0:
		if d.x < len(d.currentLine) {
			d.currentLine = d.currentLine[:d.x]
		}
		if d.y < len(d.buffer) {
			d.buffer = d.buffer[:d.y+1]
			d.buffer[d.y] = d.currentLine
		}

		return nil

	case erase1:
		for i := 0; i < d.y && i < len(d.buffer); i++ {
			d.buffer[i] = d.buffer[i][:0]
		}

		if d.x < len(d.currentLine) {
			blank := cell{Attr: defaultAttr(d.palette), Char: ' '}
			for i := 0; i <= d.x; i++ {
				d.currentLine[i] = blank
			}
		} else {
			d.currentLine = d.currentLine[:0]
		}

		if d.y < len(d.buffer) {
			d.buffer[d.y] = d.currentLine
		}

		return nil

	case erase2, erase3:
		for i := range d.buffer {
			d.buffer[i] = d.buffer[i][:0]
		}
		d.currentLine = d.currentLine[:0]
		d.x = 0
		d.y = 0

		return nil

	default:
		if d.strict {
			return fmt.Errorf("ED J: %w: %v", ErrRecognized, params)
		}

		return nil
	}
}

// EraseInLine clears part of the line.
// Attr: EL.
func (d *Decoder) EraseInLine(params []int) error {
	param := 0
	if len(params) > 0 {
		param = params[0]
	}

	const (
		erase0 = 0 // from cursor to end of line
		erase1 = 1 // from start of line up to cursor
		erase2 = 2 // entire line
	)

	switch param {
	case erase0:
		if d.x < len(d.currentLine) {
			d.currentLine = d.currentLine[:d.x]
		}
		if d.y < len(d.buffer) {
			d.buffer[d.y] = d.currentLine
		}

		return nil

	case erase1:
		if d.x < len(d.currentLine) {
			blank := cell{Attr: defaultAttr(d.palette), Char: ' '}
			for i := 0; i <= d.x; i++ {
				d.currentLine[i] = blank
			}
		} else {
			d.currentLine = []cell{}
		}
		if d.y < len(d.buffer) {
			d.buffer[d.y] = d.currentLine
		}

		return nil

	case erase2:
		d.currentLine = []cell{}
		if d.y < len(d.buffer) {
			d.buffer[d.y] = d.currentLine
		}

		return nil

	default:
		if d.strict {
			return fmt.Errorf("EL K: %w: %v", ErrRecognized, params)
		}

		return nil
	}
}

// SaveCursorPosition saves the cursor state for later use.
// Abbr: SCP, SCOSC.
func (d *Decoder) SaveCursorPosition(params []int) error {
	if len(params) != 0 && d.strict {
		return fmt.Errorf("SCP s: %w: %v", ErrUnexpected, params)
	}

	d.savedX = d.x
	d.savedY = d.y

	return nil
}

// RestoreCursorPosition restores the saved cursor state.
// Abbr: RCP, SCOSC.
func (d *Decoder) RestoreCursorPosition(params []int) error {
	if len(params) != 0 && d.strict {
		return fmt.Errorf("RCP u: %w: %v", ErrUnexpected, params)
	}

	d.setCursor(&d.savedX, &d.savedY)

	return nil
}

// ApplyCSI handles cursor movement and erase sequences that alter the buffer or cursor.
// It follows standard ANSI/VT100 CSI final bytes used in the original request:
// A B C D E F G H f J K s u.
func (d *Decoder) ApplyCSI(final byte, params []int) error {
	switch final {
	case 'A':
		return d.CursorUp(params)
	case 'B':
		return d.CursorDown(params)
	case 'C':
		return d.CursorForward(params)
	case 'D':
		return d.CursorBack(params)
	case 'E':
		return d.CursorNextLine(params)
	case 'F':
		return d.CursorPreviousLine(params)
	case 'G':
		return d.CursorHorizontalAbsolute(params)
	case 'H', 'f':
		return d.CursorPosition(params)
	case 'J':
		return d.EraseInDisplay(params)
	case 'K':
		return d.EraseInLine(params)
	case 's':
		return d.SaveCursorPosition(params)
	case 'u':
		return d.RestoreCursorPosition(params)
	default:
		if d.strict {
			return fmt.Errorf("%w: %c", ErrUnknownCSI, final)
		}

		return nil
	}
}

// ExportParseCSI exposes parseCSI to external test packages.
func (d *Decoder) ExportParseCSI(br *bufio.Reader, cur Attribute, lineWrap *bool) (Attribute, error) {
	return d.parseCSI(br, cur, lineWrap)
}

var amigaReplacements = []struct {
	old []byte
	new []byte
}{
	{[]byte{0x1b, 'c', 0x0c, cent}, nil},
	{[]byte{'0', space, 'p', '\n'}, []byte{'\n'}},
	{[]byte{0x1b, '[', '0', space, 'p', 0x0c}, nil},
	{[]byte{0x1b, '[', 0x1b, '['}, []byte{0x1b, '['}},
	{[]byte{0x1b, '[', '0', space}, []byte{space}},
	{[]byte{0x1b, '[', '3', '4', space}, []byte{0x1b, '[', '3', '4', 'm', space}},
}

// amigaFixes reads the stream into memory, applies Amiga-specific byte
// replacements, and returns a new reader.
func (d *Decoder) amigaFixes(r io.Reader) (io.Reader, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("decoder amiga fixes: %w", err)
	}

	for _, rep := range amigaReplacements {
		b = bytes.ReplaceAll(b, rep.old, rep.new)
	}

	return bytes.NewReader(b), nil
}

// parseCSI has lineWrap as a pointer because its active state can be switched.
func (d *Decoder) parseCSI( //nolint:funlen,gocognit
	br *bufio.Reader, cur Attribute, lineWrap *bool,
) (Attribute, error) {
	const format = "parse csi %s: %w"
	nb, err := br.ReadByte()
	if err != nil {
		if err == io.EOF {
			return cur, nil
		}

		return cur, fmt.Errorf(format, "read sequence", err)
	}

	if nb != '[' {
		if d.strict {
			return cur, fmt.Errorf(format, string(nb), ErrUnknownEsc)
		}

		return cur, nil
	}

	const size = 4
	params := make([]int, 0, size)
	paramInProgress, private, setmode, linewrp := false, false, false, false
	param := 0

	for {
		cb, err := br.ReadByte()
		if err == io.EOF {
			break
		}
		if err != nil {
			return cur, fmt.Errorf(format, "read character", err)
		}
		switch cb {
		case '=':
			setmode = true

			continue
		case '?':
			private = true

			continue
		case ' ':
			continue
		case ';':
			if paramInProgress {
				paramInProgress, param, params = resetCell(param, params)

				continue
			}
			if d.strict {
				return cur, ErrParam
			}
			params = append(params, -1)

			continue
		}

		// handle ranges and state-dependent logic
		if setmode && cb >= '0' && cb <= '9' {
			linewrp = wrapMode(cb)

			continue
		}
		if setmode && (cb == 'h' || cb == 'l') {
			*lineWrap = setWrapping(cb, linewrp, *lineWrap)

			// '=7h' and '=7l' are final bytes that terminate the sequence.
			break
		}
		if cb >= '0' && cb <= '9' {
			paramInProgress, param = inProgress(cb, paramInProgress, param)

			continue
		}
		if paramInProgress {
			params = append(params, param)
		}
		if !private && cb == 'm' {
			return ApplySGR(params, cur, d.palette, d.blink)
		}
		if !private {
			err := d.ApplyCSI(cb, params)
			if err != nil {
				return cur, err
			}
		}

		break
	}

	return cur, nil
}

func (d *Decoder) decodePrintable(br *bufio.Reader, b byte, cur Attribute, utf8Mode bool) error {
	const (
		format   = "decoder decode %s: %w"
		utf8Lead = 0x80
	)
	if utf8Mode && b >= utf8Lead {
		err := br.UnreadByte()
		if err != nil {
			return fmt.Errorf(format, "unread byte", err)
		}
		ch, _, err := br.ReadRune()
		if err != nil {
			return fmt.Errorf(format, "read rune", err)
		}
		d.writeRune(ch, cur)

		return nil
	}
	d.writeChar(b, cur)

	return nil
}

func (d *Decoder) decodeControl(
	br *bufio.Reader, b byte, cur *Attribute, lineWrap *bool, codepage bool,
) (bool, error) {
	switch b {
	case '\n':
		if !*lineWrap {
			d.newline()
		}
	case '\r', NUL:
		// ignore
	case EOF:
		return true, nil
	case ESC:
		newAttr, err := d.parseCSI(br, *cur, lineWrap)
		if err != nil {
			return false, err
		}
		*cur = newAttr
	default:
		switch {
		case codepage:
			d.writeChar(b, *cur)
		case d.strict:
			return false, fmt.Errorf("%w: 0x%02x", ErrUnknownCtr, b)
		default:
			d.writeChar(space, *cur)
		}
	}

	return false, nil
}

// defaultAttr returns the default Attribute (no formatting and default foreground color).
func defaultAttr(pal Palette) Attribute {
	s := style{}
	s.set(pal)

	return Attribute{
		FG: string(s.fg),
		BG: string(s.bg),
	}
}

// ApplySGR applies SGR parameters to an incoming attribute and returns a new Attribute.
func ApplySGR(params []int, current Attribute, pal Palette, blink ...BlinkMode) (Attribute, error) { //nolint:funlen
	if len(params) == 0 {
		return defaultAttr(pal), nil
	}

	mode := BlinkOff
	if len(blink) > 0 {
		mode = blink[0]
	}

	attr := current
	for i := 0; i < len(params); {
		p := params[i]
		switch {
		case p == Reset:
			attr = defaultAttr(pal)
		case p == Bold:
			attr.Bold = true
		case p == NotBold || p == NotBoldFaint:
			attr.Bold = false
		case p == Underline:
			attr.Underline = true
		case p == NotUnderline:
			attr.Underline = false
		case p == Blink:
			applyBlink(&attr, mode)
		case p == NotBlink:
			attr.Blink = false
			attr.ICE = false
		case p == Invert:
			attr.Inverse = true
		case p == NotInvert:
			attr.Inverse = false
		case p == DefaultFG:
			attr.FG = ""
		case p == DefaultBG:
			attr.BG = ""
		case FG1st <= p && p <= FGEnd:
			attr.FG = BasicHex(p-FG1st, false, pal)
		case BG1st <= p && p <= BGEnd:
			attr.BG = BasicHex(p-BG1st, false, pal)
		case BrightFG1st <= p && p <= BrightFGEnd:
			attr.FG = BasicHex(p-BrightFG1st, true, pal)
		case BrightBG1st <= p && p <= BrightBGEnd:
			attr.BG = BasicHex(p-BrightBG1st, true, pal)
		case p == SetFG || p == SetBG:
			if next, ok := extendColor(p, params, i, pal, &attr); ok {
				i = next

				continue
			}
			// malformed or unknown extended color; strict mode could error here
			// however, the default permissive behavior is to skip the base parameter
		}

		i++ // advance by 1 for all standard codes or unrecognized codes
	}

	return attr, nil
}

func extendColor(p int, params []int, i int, pal Palette, attr *Attribute) (int, bool) {
	const step256, stepRGB = 3, 5
	isFG := p == SetFG
	// flattened lookahead logic for extended colors (mode 5 = 256-color)
	if i+2 < len(params) && params[i+1] == 5 {
		code := params[i+2]
		if isFG {
			attr.FG = XtermHex(code, pal)
		} else {
			attr.BG = XtermHex(code, pal)
		}

		return i + step256, true
	}
	// flattened lookahead logic for true-color (mode 2 = RGB)
	if i+4 < len(params) && params[i+1] == 2 {
		if isFG {
			attr.FG = RGBHex(params, i)
		} else {
			attr.BG = RGBHex(params, i)
		}

		return i + stepRGB, true
	}

	return i, false
}

func applyBlink(attr *Attribute, mode BlinkMode) {
	switch mode {
	case BlinkText:
		attr.Blink = true
	case BlinkICE:
		attr.ICE = true
	case BlinkOff:
	}
}

// RGBHex converts the params into a "true color", red, green, blue hex string.
func RGBHex(params []int, i int) string {
	if len(params) < i+5 {
		return ""
	}

	var dst [6]byte
	src := [3]byte{
		uint8(max(0, min(last, params[i+2]))), // red
		uint8(max(0, min(last, params[i+3]))), // green
		uint8(max(0, min(last, params[i+4]))), // blue
	}

	hex.Encode(dst[:], src[:])

	return string(dst[:])
}

// BasicHex takes a standard color code and returns a corresponding hexadecimal string.
// When bright is toggled, a lighter color variant is used.
//
// Codes are values between 0 and 7, and any invalid codes returns a blank string.
func BasicHex(code int, bright bool, pal Palette) string {
	const first = 0
	const last = 7
	if code < first || code > last {
		return ""
	}

	index := code
	if bright {
		const colors = 8
		index = code + colors
	}

	switch pal {
	case CGA16:
		return string(CGA()[index])
	case Xterm16:
		return string(Xterm()[index])
	case DP2:
		return string(DPaint2()[index])
	default:
		return ""
	}
}

// XtermHex takes an Xterm color code and returns the corresponding RGB values
// as a hexadecimal string.
//
// Codes are values between 0 and 255, and any invalid codes return a blank string.
// The Palette is only used for basic colors codes between 0 and 7.
func XtermHex(code int, pal Palette) string {
	if code < 0 || code > 255 {
		return ""
	}

	const basic = 7
	if code <= basic {
		return BasicHex(code, false, pal)
	}

	const bright = 15
	if code <= bright {
		const colors = 8
		c := code - colors

		return BasicHex(c, true, pal)
	}

	r, g, b := XtermColors(code)
	src := [3]byte{
		uint8(max(0, min(last, r))),
		uint8(max(0, min(last, g))),
		uint8(max(0, min(last, b))),
	}
	var dst [6]byte

	hex.Encode(dst[:], src[:])

	return string(dst[:])
}

// XtermColors takes a Xterm non-system color code and returns the corresponding RGB values.
// The code values begin at 16 and finish at 255.
// If a code is out of range, then the returned RGB values will be -1, which are invalid.
//
// Some helpful links, [256 colors cheat sheet], [Xterm Colors], and [8-bit colors wiki].
//
// [256 colors cheat sheet]: https://www.ditig.com/256-colors-cheat-sheet
// [Xterm Colors]: https://lucianofedericopereira.github.io/xterm-colors-cheat-sheet
// [8-bit colors wiki]: https://en.wikipedia.org/wiki/ANSI_escape_code#8-bit
func XtermColors(code int) (int, int, int) {
	if code >= 16 && code <= 231 {
		return XtermColor(code)
	}
	if code >= 232 && code <= 255 {
		return XtermGray(code)
	}

	return -1, -1, -1
}

// XtermColor returns the RGB values for non-system Xterm colors.
func XtermColor(code int) (int, int, int) {
	const levels = 6
	const offset = 16
	const colors = 36
	c := code - offset

	return cubed(c / colors), cubed((c % colors) / levels), cubed(c % levels)
}

// cubed converts a 0-5 cube coordinate to an 8-bit RGB component.
func cubed(c int) int {
	const level0 = 0
	if c == level0 {
		return 0
	}

	const level1 = 55

	return level1 + c*40
}

// XtermGray returns the RGB values for the Xterm greyscale colors.
func XtermGray(code int) (int, int, int) {
	const grayBoundary = 232
	level := code - grayBoundary
	v := 8 + level*10 //nolint:mnd

	return v, v, v
}

// style contains the default Colors and palette.
type style struct {
	palette Palette
	fg      Color
	bg      Color
}

// set the default colors of the palette.
func (s *style) set(pal Palette) {
	switch pal {
	case CGA16:
		s.fg = CGA().DefaultFG()
		s.bg = CGA().DefaultBG()
	case Xterm16:
		s.fg = Xterm().DefaultFG()
		s.bg = Xterm().DefaultBG()
	case DP2:
		s.fg = DPaint2().DefaultFG()
		s.bg = DPaint2().DefaultBG()
	default:
		return
	}
	s.palette = pal
}

// buildStyle takes the Attribute and returns a HTML style attribute.
func buildStyle(a Attribute, defaults style) string {
	fg := Color(a.FG) // foreground color
	bg := Color(a.BG) // background color
	if a.Inverse {
		fg, bg = bg, fg
	}

	if fg == "" {
		fg = defaults.fg
	}
	if a.Bold {
		if b := Bright(fg, defaults.palette); b != "" {
			fg = b
		}
	}
	if a.ICE {
		if bg == "" {
			bg = defaults.bg
		}
		if b := Bright(bg, defaults.palette); b != "" {
			bg = b
		}
	}

	var sb strings.Builder
	sb.WriteString(fg.FG())

	if bg != "" && bg != CBlack {
		sb.WriteString(bg.BG())
	}

	if a.Underline {
		sb.WriteString(underline)
	}

	return sb.String()
}

// Bright takes a palette color and swaps it for a lighter variant.
// For example, CBlack (CGA black) returns CDarkGray (CGA bright black).
// Returns "" if the color has no lighter variant in the palette.
func Bright(c Color, pal Palette) Color {
	var palette Colors

	switch pal {
	case CGA16:
		palette = CGA()
	case Xterm16:
		palette = Xterm()
	case DP2:
		palette = DPaint2()
	default:
		return ""
	}

	match := slices.Index(palette[:8], c)
	if match >= 0 {
		return palette[match+8]
	}

	return ""
}

// setCursor sets x and/or y (nil means unchanged).
func (d *Decoder) setCursor(xp *int, yp *int) {
	if xp != nil {
		d.x = max(0, *xp)
	}
	if yp != nil {
		d.y = max(0, *yp)
	}
	d.ensureLine(d.y)
}

// ensureLine ensures the current line exists.
func (d *Decoder) ensureLine(y int) {
	for y >= len(d.buffer) {
		d.buffer = append(d.buffer, []cell{})
	}
	d.currentLine = d.buffer[y]
}

// newline moves cursor to start of next line.
func (d *Decoder) newline() {
	d.setCursor(new(0), new(d.y+1))
}

// writeChar writes a printable byte at the cursor location using the given attribute.
func (d *Decoder) writeChar(b byte, attr Attribute) {
	ch := rune(b)
	if d.charset != nil && d.charset != charmap.XUserDefined {
		ch = d.charset.DecodeByte(b)
	}
	d.writeRune(ch, attr)
}

// writeRune writes a rune at the cursor location using the given attribute.
func (d *Decoder) writeRune(ch rune, attr Attribute) {
	d.ensureLine(d.y)

	// pad the line if the cursor jumped ahead
	gap := d.x - len(d.currentLine)
	if gap > 0 {
		d.currentLine = slices.Grow(d.currentLine, gap)
		padding := cell{Attr: defaultAttr(d.palette), Char: ' '}
		for range gap {
			d.currentLine = append(d.currentLine, padding)
		}
	}

	newCell := cell{Attr: attr, Char: ch}
	if d.x == len(d.currentLine) {
		// cursor is at the end of the line
		d.currentLine = append(d.currentLine, newCell)
	} else {
		// cursor is behind the end of the line (overwrite)
		d.currentLine[d.x] = newCell
	}
	d.buffer[d.y] = d.currentLine
	d.x++

	if d.x >= d.width {
		d.newline()
	}
}
