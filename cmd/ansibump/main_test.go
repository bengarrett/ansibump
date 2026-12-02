package main

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nalgeon/be"
)

var update = flag.Bool("update", false, "update golden files") //nolint:gochecknoglobals

func TestRunVersionAndHelp(t *testing.T) {
	t.Parallel()

	t.Run("version", func(t *testing.T) {
		t.Parallel()
		var out bytes.Buffer
		be.Err(t, run(&out, "-v"), nil)
		be.True(t, strings.Contains(out.String(), "ansibump "))
		be.True(t, strings.Contains(out.String(), "VileR"))
	})

	t.Run("help", func(t *testing.T) {
		t.Parallel()
		var out bytes.Buffer
		be.Err(t, run(&out, "-h"), nil)
		be.True(t, strings.Contains(out.String(), "Usage:"))
	})

	t.Run("no input", func(t *testing.T) {
		t.Parallel()
		var out bytes.Buffer
		be.Err(t, run(&out), errNoInput)
	})
}

func TestRunFlags(t *testing.T) {
	t.Parallel()

	t.Run("default page and quiet", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		in := filepath.Join(dir, "art.ans")
		be.Err(t, os.WriteFile(in, []byte("\x1b[31mHI\x1b[0m"), 0o600), nil)

		var out bytes.Buffer
		be.Err(t, run(&out, "-q", in), nil)
		be.Equal(t, out.String(), "")

		got, err := os.ReadFile(filepath.Join(dir, "art.html"))
		be.Err(t, err, nil)
		be.True(t, strings.Contains(string(got), "<!DOCTYPE html>"))
		be.True(t, strings.Contains(string(got), `color:#a00;`))
	})

	t.Run("output and fragment", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		in := filepath.Join(dir, "art.ans")
		outFile := filepath.Join(dir, "custom.html")
		be.Err(t, os.WriteFile(in, []byte("\x1b[31mHI\x1b[0m"), 0o600), nil)

		var out bytes.Buffer
		be.Err(t, run(&out, "-f", "-o", outFile, in), nil)
		be.True(t, strings.Contains(out.String(), "Done!"))

		got, err := os.ReadFile(outFile)
		be.Err(t, err, nil)
		be.True(t, !strings.Contains(string(got), "<!DOCTYPE html>"))
		be.True(t, strings.HasPrefix(string(got), "<div "))
	})

	t.Run("embed-font", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		in := filepath.Join(dir, "art.ans")
		outFile := filepath.Join(dir, "font.html")
		be.Err(t, os.WriteFile(in, []byte("HI"), 0o600), nil)

		var out bytes.Buffer
		be.Err(t, run(&out, "-e", in, outFile), nil)

		got, err := os.ReadFile(outFile)
		be.Err(t, err, nil)
		be.True(t, strings.Contains(string(got), "data:font/woff2;base64,"))
		be.True(t, strings.Contains(string(got), "Ac437 IBM VGA 8x16"))
	})

	t.Run("palette", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		in := filepath.Join(dir, "art.ans")
		outFile := filepath.Join(dir, "xterm.html")
		be.Err(t, os.WriteFile(in, []byte("\x1b[31mHI\x1b[0m"), 0o600), nil)

		var out bytes.Buffer
		be.Err(t, run(&out, "-p", "xterm", "-f", in, outFile), nil)
		got, err := os.ReadFile(outFile)
		be.Err(t, err, nil)
		be.True(t, strings.Contains(string(got), `color:#800000;`))

		be.Err(t, run(&out, "-p", "bad", in, outFile), errPalette)
	})

	t.Run("charset", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		in := filepath.Join(dir, "utf8.ans")
		outFile := filepath.Join(dir, "utf8.html")
		be.Err(t, os.WriteFile(in, []byte("█─é"), 0o600), nil)

		var out bytes.Buffer
		be.Err(t, run(&out, "-c", "utf8", "-f", in, outFile), nil)
		got, err := os.ReadFile(outFile)
		be.Err(t, err, nil)
		be.True(t, strings.Contains(string(got), "█─é"))

		be.Err(t, run(&out, "-c", "bad", in, outFile), errCharset)
	})

	t.Run("blink", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		in := filepath.Join(dir, "blink.ans")
		outFile := filepath.Join(dir, "blink.html")
		be.Err(t, os.WriteFile(in, []byte("\x1b[41;5mHI\x1b[0m"), 0o600), nil)

		var out bytes.Buffer
		be.Err(t, run(&out, "-b", "blink", in, outFile), nil)
		got, err := os.ReadFile(outFile)
		be.Err(t, err, nil)
		be.True(t, strings.Contains(string(got), "@keyframes ansi-blink"))
		be.True(t, strings.Contains(string(got), `class="ansi-blink"`))

		be.Err(t, run(&out, "-b", "ice", "-f", in, outFile), nil)
		got, err = os.ReadFile(outFile)
		be.Err(t, err, nil)
		be.True(t, strings.Contains(string(got), `background-color:#f55;`))

		be.Err(t, run(&out, "-b", "bad", in, outFile), errBlink)
	})

	t.Run("width", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		in := filepath.Join(dir, "wrap.ans")
		outFile := filepath.Join(dir, "wrap.html")
		be.Err(t, os.WriteFile(in, []byte("ABCD"), 0o600), nil)

		var out bytes.Buffer
		be.Err(t, run(&out, "-w", "2", "-f", in, outFile), nil)
		got, err := os.ReadFile(outFile)
		be.Err(t, err, nil)
		be.True(t, strings.Contains(string(got), "AB</span>\n<span"))
	})

	t.Run("amiga and strict", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		amigaIn := filepath.Join(dir, "amiga.ans")
		outFile := filepath.Join(dir, "amiga.html")
		be.Err(t, os.WriteFile(amigaIn, []byte("\x1b[0;34;47m\x1bc\x0c\x9b\x1b[0m"), 0o600), nil)

		var out bytes.Buffer
		be.Err(t, run(&out, "-a", "-c", "latin1", "-f", amigaIn, outFile), nil)
		got, err := os.ReadFile(outFile)
		be.Err(t, err, nil)
		be.Equal(t, string(got), `<div style="color:#aaa;background-color:#000;"></div>`)

		badIn := filepath.Join(dir, "bad.ans")
		be.Err(t, os.WriteFile(badIn, []byte("ABC\x1bmxyz"), 0o600), nil)
		be.Err(t, run(&out, "-s", badIn, outFile))
	})

	t.Run("no-overwrite", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		in := filepath.Join(dir, "art.ans")
		outFile := filepath.Join(dir, "exists.html")
		be.Err(t, os.WriteFile(in, []byte("HI"), 0o600), nil)
		be.Err(t, os.WriteFile(outFile, []byte("old"), 0o600), nil)

		var out bytes.Buffer
		be.Err(t, run(&out, "-n", in, outFile), errOutput)
	})
}

func TestGolden(t *testing.T) {
	t.Parallel()

	input := filepath.Join("..", "..", "testdata", "ZII-RTXT")
	tests := []struct {
		name   string
		golden string
		args   []string
	}{
		{"page", "ZII-RTXT.page.html.golden", []string{"-q"}},
		{"fragment", "ZII-RTXT.fragment.html.golden", []string{"-q", "-f"}},
		{"embed-font", "ZII-RTXT.embed-font.html.golden", []string{"-q", "-e"}},
		{"palette-xterm", "ZII-RTXT.xterm.html.golden", []string{"-q", "-p", "xterm", "-f"}},
		{"palette-dp2", "ZII-RTXT.dp2.html.golden", []string{"-q", "-p", "dp2", "-f"}},
		{"blink-text", "ZII-RTXT.blink.html.golden", []string{"-q", "-b", "blink"}},
		{"blink-ice", "ZII-RTXT.ice.html.golden", []string{"-q", "-b", "ice", "-f"}},
		{"width-40", "ZII-RTXT.w40.html.golden", []string{"-q", "-w", "40", "-f"}},
		{"charset-latin1", "ZII-RTXT.latin1.html.golden", []string{"-q", "-c", "latin1", "-f"}},
		{"amiga", "ZII-RTXT.amiga.html.golden", []string{"-q", "-a", "-c", "latin1", "-f"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			outFile := filepath.Join(t.TempDir(), "out.html")
			args := append(append([]string{}, tt.args...), input, outFile)

			var out bytes.Buffer
			be.Err(t, run(&out, args...), nil)

			got, err := os.ReadFile(outFile)
			be.Err(t, err, nil)

			goldenPath := filepath.Join("testdata", tt.golden)
			if *update {
				be.Err(t, os.MkdirAll(filepath.Dir(goldenPath), 0o750), nil)
				be.Err(t, os.WriteFile(goldenPath, got, 0o600), nil) //nolint:gosec

				return
			}

			want, err := os.ReadFile(goldenPath)
			be.Err(t, err, nil)
			be.Equal(t, string(got), string(want))
		})
	}
}
