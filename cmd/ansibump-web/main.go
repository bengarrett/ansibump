//go:build js && wasm

// Package main provides the WebAssembly in-browser API for ansibump.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"syscall/js"

	"github.com/bengarrett/ansibump"
	"golang.org/x/text/encoding/charmap"
)

var (
	errNoInput = errors.New("input data is required")
	errPalette = errors.New("unknown palette (valid: cga, xterm, dp2)")
	errCharset = errors.New("unknown charset (valid: cp437, latin1, utf8)")
	errBlink   = errors.New("unknown blink mode (valid: off, blink, ice)")
)

//nolint:gochecknoglobals
var (
	version = "devel"
	date    = ""
)

func main() {
	ans := js.Global().Get("Object").New()
	ans.Set("convert", js.FuncOf(convertPromise))
	ans.Set("convertSync", js.FuncOf(convertSync))
	ans.Set("version", js.FuncOf(func(_ js.Value, _ []js.Value) any {
		if date != "" {
			return fmt.Sprintf("%s (%s)", version, date)
		}

		return version
	}))

	js.Global().Set("ansibump", ans)

	// Keep runtime active in browser/JS environment
	select {}
}

func convertPromise(_ js.Value, args []js.Value) any {
	if len(args) == 0 {
		return promiseReject(errNoInput)
	}

	inputVal := args[0]
	var optsVal js.Value
	if len(args) > 1 {
		optsVal = args[1]
	}

	handler := js.FuncOf(func(_ js.Value, pArgs []js.Value) any {
		resolve := pArgs[0]
		reject := pArgs[1]

		go func() {
			input, err := getInputBytes(inputVal)
			if err != nil {
				reject.Invoke(js.Global().Get("Error").New(err.Error()))

				return
			}

			cust, err := parseCustomizer(optsVal)
			if err != nil {
				reject.Invoke(js.Global().Get("Error").New(err.Error()))

				return
			}

			html, err := cust.String(bytes.NewReader(input))
			if err != nil {
				reject.Invoke(js.Global().Get("Error").New(err.Error()))

				return
			}

			resolve.Invoke(html)
		}()

		return nil
	})

	return js.Global().Get("Promise").New(handler)
}

func convertSync(_ js.Value, args []js.Value) any {
	if len(args) == 0 {
		panic(js.Global().Get("Error").New(errNoInput.Error()))
	}

	input, err := getInputBytes(args[0])
	if err != nil {
		panic(js.Global().Get("Error").New(err.Error()))
	}

	var optsVal js.Value
	if len(args) > 1 {
		optsVal = args[1]
	}

	cust, err := parseCustomizer(optsVal)
	if err != nil {
		panic(js.Global().Get("Error").New(err.Error()))
	}

	html, err := cust.String(bytes.NewReader(input))
	if err != nil {
		panic(js.Global().Get("Error").New(err.Error()))
	}

	return html
}

func getInputBytes(val js.Value) ([]byte, error) {
	if val.IsUndefined() || val.IsNull() {
		return nil, errNoInput
	}

	if val.Type() == js.TypeString {
		return []byte(val.String()), nil
	}

	if val.InstanceOf(js.Global().Get("ArrayBuffer")) {
		val = js.Global().Get("Uint8Array").New(val)
	}

	if val.InstanceOf(js.Global().Get("Uint8Array")) {
		length := val.Get("length").Int()
		dst := make([]byte, length)
		js.CopyBytesToGo(dst, val)

		return dst, nil
	}

	return nil, errors.New("input must be a Uint8Array, ArrayBuffer, or string")
}

func parseCustomizer(opts js.Value) (ansibump.Customizer, error) {
	cust := ansibump.Customizer{
		Width:   ansibump.DefaultColumns,
		Color:   ansibump.CGA16,
		CharSet: charmap.CodePage437,
	}

	if opts.IsUndefined() || opts.IsNull() {
		return cust, nil
	}
	if opts.Type() != js.TypeObject {
		return cust, errors.New("options must be an object")
	}

	if v := opts.Get("width"); !v.IsUndefined() && !v.IsNull() {
		cust.Width = v.Int()
	}
	if v := opts.Get("amiga"); !v.IsUndefined() && !v.IsNull() {
		cust.AmigaParser = v.Bool()
	}
	if v := opts.Get("strict"); !v.IsUndefined() && !v.IsNull() {
		cust.Strict = v.Bool()
	}
	if v := opts.Get("palette"); !v.IsUndefined() && !v.IsNull() {
		switch strings.ToLower(v.String()) {
		case "", "cga", "cga16":
			cust.Color = ansibump.CGA16
		case "xterm", "xterm16":
			cust.Color = ansibump.Xterm16
		case "dp2", "dpaint2":
			cust.Color = ansibump.DP2
		default:
			return cust, fmt.Errorf("%w: %q", errPalette, v.String())
		}
	}
	if v := opts.Get("charset"); !v.IsUndefined() && !v.IsNull() {
		switch strings.ToLower(v.String()) {
		case "", "cp437", "437":
			cust.CharSet = charmap.CodePage437
		case "latin1", "iso-8859-1", "iso8859-1":
			cust.CharSet = charmap.ISO8859_1
		case "utf8", "utf-8":
			cust.CharSet = charmap.XUserDefined
		default:
			return cust, fmt.Errorf("%w: %q", errCharset, v.String())
		}
	}
	if v := opts.Get("blink"); !v.IsUndefined() && !v.IsNull() {
		switch strings.ToLower(v.String()) {
		case "", "off":
			cust.Blink = ansibump.BlinkOff
		case "blink":
			cust.Blink = ansibump.BlinkText
		case "ice":
			cust.Blink = ansibump.BlinkICE
		default:
			return cust, fmt.Errorf("%w: %q", errBlink, v.String())
		}
	}

	return cust, nil
}

func promiseReject(err error) js.Value {
	handler := js.FuncOf(func(_ js.Value, pArgs []js.Value) any {
		reject := pArgs[1]
		reject.Invoke(js.Global().Get("Error").New(err.Error()))

		return nil
	})

	return js.Global().Get("Promise").New(handler)
}
