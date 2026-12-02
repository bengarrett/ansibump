// Package main provides the ansibump command-line interface.
//
// Embedded font Ac437_IBM_VGA_8x16.woff2 is from The Ultimate Oldschool PC Font Pack
// by VileR (https://int10h.org/oldschool-pc-fonts/), licensed under CC BY-SA 4.0.
package main

import (
	_ "embed"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/bengarrett/ansibump"
	"golang.org/x/text/encoding/charmap"
)

//go:embed Ac437_IBM_VGA_8x16.woff2
var ibmVGAFont []byte

const (
	bytesInKB = 1024
	bytesInMB = 1024 * 1024
	web       = "https://github.com/bengarrett/ansibump"
)

var (
	errOutput  = errors.New("output file already exists")
	errNoInput = errors.New("no input file specified")
	errPalette = errors.New("unknown palette")
	errCharset = errors.New("unknown charset")
	errBlink   = errors.New("unknown blink mode")
)

//nolint:gochecknoglobals
var (
	version string // populated by GoReleaser ldflags
	date    string // populated by GoReleaser ldflags
)

type flags struct {
	output    string
	palette   string
	charset   string
	blink     string
	width     int
	amiga     bool
	strict    bool
	fragment  bool
	embedFont bool
	noOW      bool
	quiet     bool
	ver       bool
}

func main() {
	err := run(os.Stdout, os.Args[1:]...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Oops, %v\n", err)
		os.Exit(1)
	}
}

func run(w io.Writer, args ...string) error {
	fs := flag.NewFlagSet("ansibump", flag.ContinueOnError)
	fs.SetOutput(w)
	fs.Usage = func() {
		printUsage(w)
	}

	var fl flags
	setupFlags(fs, &fl)

	err := fs.Parse(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}

		return fmt.Errorf("parse flags: %w", err)
	}

	if fl.ver {
		fmt.Fprintf(w, "ansibump %s\n© 2026 Ben Garrett. All rights reserved. MIT license.\n%s\n",
			buildVersion(), web)
		fmt.Fprintf(w, "\nFont is from VileR. CC BY-SA 4 license.\n"+
			"https://int10h.org/oldschool-pc-fonts\n")

		return nil
	}

	arg := fs.Args()
	if len(arg) == 0 {
		printUsage(w)

		return errNoInput
	}
	if help(arg) {
		printUsage(w)

		return nil
	}
	if fl.quiet {
		w = io.Discard
	}

	input := arg[0]
	output := determine(input, fl.output, arg...)

	return execute(w, input, output, &fl)
}

// help allows for the use of non-standard flags to bring up the usage information.
// Which is less obnoxious than returning an error for first time users.
func help(args []string) bool {
	return slices.ContainsFunc(args, func(s string) bool {
		switch s {
		case "-h", "-help", "--help", "-?", "/?":
			return true
		default:
			return false
		}
	})
}

func buildVersion() string {
	v := resolveVersion()
	if d := resolveDate(); d != "" {
		return fmt.Sprintf("%s (%s)", v, d)
	}

	return v
}

func resolveVersion() string {
	if version != "" {
		return version
	}

	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "devel"
	}
	if info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}

	const shortSHA = 7
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && s.Value != "" {
			if len(s.Value) > shortSHA {
				return s.Value[:shortSHA]
			}

			return s.Value
		}
	}

	return "devel"
}

func resolveDate() string {
	raw := date
	if raw == "" {
		raw = vcsTime()
	}
	if raw == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err == nil {
		return strings.ToUpper(t.UTC().Format("2006-Jan-02"))
	}

	return raw
}

func vcsTime() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.time" {
			return s.Value
		}
	}

	return ""
}

func setupFlags(fs *flag.FlagSet, fl *flags) {
	fs.StringVar(&fl.output, "o", "",
		"Destination HTML filename (defaults to <input>.html)")
	fs.StringVar(&fl.output, "output", "",
		"Destination HTML filename (defaults to <input>.html)")
	fs.StringVar(&fl.palette, "p", "cga",
		"Color palette: cga, xterm, dp2 (default \"cga\")")
	fs.StringVar(&fl.palette, "palette", "cga",
		"Color palette: cga, xterm, dp2 (default \"cga\")")
	fs.StringVar(&fl.charset, "c", "cp437",
		"Character set: cp437, latin1, utf8 (default \"cp437\")")
	fs.StringVar(&fl.charset, "charset", "cp437",
		"Character set: cp437, latin1, utf8 (default \"cp437\")")
	fs.StringVar(&fl.blink, "b", "off",
		"SGR 5 blink mode: off, blink, ice (default \"off\")")
	fs.StringVar(&fl.blink, "blink", "off",
		"SGR 5 blink mode: off, blink, ice (default \"off\")")
	fs.IntVar(&fl.width, "w", ansibump.DefaultColumns,
		"Column width (default 80)")
	fs.IntVar(&fl.width, "width", ansibump.DefaultColumns,
		"Column width (default 80)")
	fs.BoolVar(&fl.amiga, "a", false,
		"Enable Commodore Amiga parser fixes")
	fs.BoolVar(&fl.amiga, "amiga", false,
		"Enable Commodore Amiga parser fixes")
	fs.BoolVar(&fl.strict, "s", false,
		"Return errors on malformed ANSI sequences")
	fs.BoolVar(&fl.strict, "strict", false,
		"Return errors on malformed ANSI sequences")
	fs.BoolVar(&fl.fragment, "f", false,
		"Output only the HTML <div> fragment instead of a full page")
	fs.BoolVar(&fl.fragment, "fragment", false,
		"Output only the HTML <div> fragment instead of a full page")
	fs.BoolVar(&fl.embedFont, "e", false,
		"Embed Ac437 IBM VGA 8x16 font in the HTML page")
	fs.BoolVar(&fl.embedFont, "embed-font", false,
		"Embed Ac437 IBM VGA 8x16 font in the HTML page")
	fs.BoolVar(&fl.noOW, "n", false,
		"No overwriting existing outputs, instead abort")
	fs.BoolVar(&fl.noOW, "no-overwrite", false,
		"No overwriting existing outputs, instead abort")
	fs.BoolVar(&fl.quiet, "q", false,
		"Quiet output")
	fs.BoolVar(&fl.quiet, "quiet", false,
		"Quiet output")
	fs.BoolVar(&fl.ver, "v", false,
		"Display version")
	fs.BoolVar(&fl.ver, "version", false,
		"Display version")
}

func parsePalette(name string) (ansibump.Palette, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "cga", "cga16":
		return ansibump.CGA16, nil
	case "xterm", "xterm16":
		return ansibump.Xterm16, nil
	case "dp2", "dpaint2":
		return ansibump.DP2, nil
	default:
		return 0, fmt.Errorf("%w %q (expected cga, xterm, or dp2)", errPalette, name)
	}
}

func parseCharset(name string) (*charmap.Charmap, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "cp437", "437":
		return charmap.CodePage437, nil
	case "latin1", "iso-8859-1", "iso8859-1":
		return charmap.ISO8859_1, nil
	case "utf8", "utf-8":
		return charmap.XUserDefined, nil
	default:
		return nil, fmt.Errorf("%w %q (expected cp437, latin1, or utf8)", errCharset, name)
	}
}

func parseBlink(name string) (ansibump.BlinkMode, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "off":
		return ansibump.BlinkOff, nil
	case "blink":
		return ansibump.BlinkText, nil
	case "ice":
		return ansibump.BlinkICE, nil
	default:
		return 0, fmt.Errorf("%w %q (expected off, blink, or ice)", errBlink, name)
	}
}

func determine(input, flagOut string, arg ...string) string {
	if len(arg) > 1 && arg[1] != "" {
		return arg[1]
	}

	if flagOut != "" {
		return flagOut
	}

	ext := filepath.Ext(input)
	if ext != "" {
		return strings.TrimSuffix(input, ext) + ".html"
	}

	return input + ".html"
}

func buildCustomizer(fl *flags) (ansibump.Customizer, error) {
	pal, err := parsePalette(fl.palette)
	if err != nil {
		return ansibump.Customizer{}, err
	}
	cs, err := parseCharset(fl.charset)
	if err != nil {
		return ansibump.Customizer{}, err
	}
	bm, err := parseBlink(fl.blink)
	if err != nil {
		return ansibump.Customizer{}, err
	}

	return ansibump.Customizer{
		Width:       fl.width,
		AmigaParser: fl.amiga,
		Strict:      fl.strict,
		Color:       pal,
		Blink:       bm,
		CharSet:     cs,
	}, nil
}

func writeOutput(output string, fragment []byte, blinkCSS bool, fl *flags) error {
	const perm = 0o600
	wf, err := os.OpenFile(filepath.Clean(output),
		os.O_RDWR|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return fmt.Errorf("open output: %w", err)
	}

	var writeErr error
	if fl.fragment {
		_, err := wf.Write(fragment)
		if err != nil {
			writeErr = fmt.Errorf("write fragment: %w", err)
		}
	} else {
		writeErr = writePage(wf, fragment, blinkCSS, fl.embedFont)
	}
	if writeErr != nil {
		_ = wf.Close()

		return writeErr
	}
	err = wf.Close()
	if err != nil {
		return fmt.Errorf("close writer: %w", err)
	}

	return nil
}

func execute(w io.Writer, input, output string, fl *flags) error {
	cust, err := buildCustomizer(fl)
	if err != nil {
		return err
	}

	if fl.noOW {
		_, statErr := os.Stat(filepath.Clean(output))
		if statErr == nil || !errors.Is(statErr, os.ErrNotExist) {
			return fmt.Errorf("no overwrite: %w", errOutput)
		}
	}

	f, err := os.Open(filepath.Clean(input))
	if err != nil {
		return fmt.Errorf("open input: %w", err)
	}
	defer func() {
		_ = f.Close()
	}()

	fmt.Fprintf(w, "Converting %s -> %s...\n",
		filepath.Base(input), filepath.Base(output))

	start := time.Now()
	fragment, err := cust.Bytes(f)
	if err != nil {
		return fmt.Errorf("decode: %w", err)
	}

	err = writeOutput(output, fragment, cust.Blink == ansibump.BlinkText, fl)
	if err != nil {
		return err
	}

	reportFinished(w, output, time.Since(start))

	return nil
}

func writePage(w io.Writer, fragment []byte, blinkCSS, embedFont bool) error {
	var css strings.Builder
	if embedFont {
		encoded := base64.StdEncoding.EncodeToString(ibmVGAFont)
		css.WriteString("/* Font: Ac437 IBM VGA 8x16 by VileR " +
			"(https://int10h.org/oldschool-pc-fonts/), licensed under CC BY-SA 4.0 " +
			"(https://creativecommons.org/licenses/by-sa/4.0/) */\n")
		css.WriteString("@font-face{font-family:'Ac437 IBM VGA 8x16';src:url(data:font/woff2;base64,")
		css.WriteString(encoded)
		css.WriteString(") format('woff2');}\n")
	}

	css.WriteString("body{margin:0;background-color:#000;}\n")
	if embedFont {
		css.WriteString("pre{margin:0;font-family:'Ac437 IBM VGA 8x16',monospace;font-size:16px;line-height:1;}\n")
	} else {
		css.WriteString("pre{margin:0;font-family:'Cascadia Mono','Consolas','DejaVu Sans Mono',monospace;line-height:1;}\n")
	}

	if blinkCSS {
		css.WriteString("@keyframes ansi-blink{50%{opacity:0;}}\n")
		css.WriteString(".ansi-blink{animation:ansi-blink 1s step-end infinite;}\n")
	}

	_, err := fmt.Fprintf(w, "<!DOCTYPE html>\n<html>\n<head>\n"+
		"<meta charset=\"utf-8\">\n<style>\n%s</style>\n</head>\n<body>\n<pre>%s</pre>\n</body>\n</html>\n",
		css.String(), fragment)
	if err != nil {
		return fmt.Errorf("write page: %w", err)
	}

	return nil
}

func reportFinished(w io.Writer, output string, elapsed time.Duration) {
	st, err := os.Stat(filepath.Clean(output))
	if err == nil {
		fmt.Fprintf(w, "Done! Saved %s (%s) in %v\n",
			output, humanSize(st.Size()), elapsed.Round(time.Millisecond))

		return
	}

	fmt.Fprintf(w, "Done in %v\n", elapsed.Round(time.Millisecond))
}

func humanSize(b int64) string {
	switch {
	case b >= bytesInMB:
		return fmt.Sprintf("%.1f MB", float64(b)/float64(bytesInMB))
	case b >= bytesInKB:
		return fmt.Sprintf("%.1f KB", float64(b)/float64(bytesInKB))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "ansibump: Converts ANSI escape-encoded text and art into HTML.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  ansibump [flags] <input.ans> [output.html]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintln(w, "  -o, -output <file>    Destination HTML filename (default \"<input>.html\")")
	fmt.Fprintln(w, "  -c, -charset <name>   Input character set: cp437, latin1, utf8 (default \"cp437\")")
	fmt.Fprintln(w, "  -s, -strict           Return errors on malformed ANSI sequences")
	fmt.Fprintln(w, "  -n, -no-overwrite     No overwriting existing outputs, instead abort")
	fmt.Fprintln(w, "  -q, -quiet            Silence output except for errors")
	fmt.Fprintln(w, "  -v, -version          Display version")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Output Tweaks:")
	fmt.Fprintln(w, "  -p, -palette <name>   Color palette: cga, xterm, dp2 (default \"cga\")")
	fmt.Fprintln(w, "  -f, -fragment         Output only the HTML <div> fragment")
	fmt.Fprintln(w, "  -e, -embed-font       Embed Ac437 IBM VGA 8x16 font in the HTML page")
	fmt.Fprintln(w, "  -b, -blink <mode>     SGR 5 blink mode: off, blink, ice (default \"off\")")
	fmt.Fprintln(w, "  -w, -width <int>      Column width (default 80)")
	fmt.Fprintln(w, "  -a, -amiga            Enable Commodore Amiga parser fixes")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Examples:")
	fmt.Fprintln(w, "  ansibump art.ans")
	fmt.Fprintln(w, "  ansibump -embed-font art.ans preview.html")
	fmt.Fprintln(w, "  ansibump -palette xterm -charset utf8 -fragment art.ans out.html")
}
