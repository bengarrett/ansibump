# ANSIbump

[![Go Reference](https://pkg.go.dev/badge/github.com/bengarrett/ansibump.svg)](https://pkg.go.dev/github.com/bengarrett/ansibump)

ANSIbump takes text encoded with ANSI escape codes and transforms it into HTML fragments or standalone HTML pages.

Try in [browser](https://bengarrett.github.io/ansibump/), or see the reference [documentation](https://pkg.go.dev/github.com/bengarrett/ansibump) for Go usage and examples, including changing character sets, color palettes, and blink/iCE modes.

ANSIbump was created for and is in use on the website archive Defacto2, home to [thousands of ANSI](https://defacto2.net/files/ansi) texts and artworks that are now rendered in HTML. Some pieces that are handled by ANSIbump can be found:

- [The Game Gallery BBS ad](https://defacto2.net/f/ba2bcbb) from 1985 that's an ANSI rendition of Pacman.
- [Epsilon Nine BBS ad](https://defacto2.net/f/ac22cda) from 1990 of an orbiting space station.
- [Bart Simpson](https://defacto2.net/f/ac29cac) was a popular subject in 1991.
- [Comic character drawings](https://defacto2.net/f/b22decc) were very popular in the 1990s.

#### Example

The colorisation of a [Defacto2 ad](testdata/defacto2.ans) with it also transformed into HTML.

![Defacto2 ansi](testdata/defacto2.png)

```html
<pre><div style="color:#aaa;background-color:#000;">
<span style="color:#aaa;">      </span><span style="color:#555;">·      </span><span style="color:#f55;">▒██▀ </span><span style="color:#a50;">▀       </span><span style="color:#ff5;">▒██▀ </span><span style="color:#5f5;">▀              </span><span style="color:#5ff;">▀ ▀</span><span style="color:#55f;">▒██             </span><span style="color:#fff;">▀ ▀███ </span><span style="color:#555;">·</span>
<span style="color:#555;">      : </span><span style="color:#f55;">▒██▀ ▓██ </span><span style="color:#a50;">▒██▀▀██▓ </span><span style="color:#ff5;">▓██▀▀</span><span style="color:#5f5;">▒██▀▀███ </span><span style="color:#5ff;">▒██▀▀██▓ </span><span style="color:#55f;">▓██▀ </span><span style="color:#f5f;">▒██▀▀███ </span><span style="color:#fff;">▒██▀▀▀▀▀ </span><span style="color:#555;">:</span>
<span style="color:#555;"> · ··─┼─</span><span style="color:#f55;">▓██</span><span style="color:#555;">──</span><span style="color:#f55;">███</span><span style="color:#555;">─</span><span style="color:#a50;">▓██</span><span style="color:#555;">─</span><span style="color:#a50;">▄███</span><span style="color:#555;">─</span><span style="color:#ff5;">███</span><span style="color:#555;">──</span><span style="color:#5f5;">▓██</span><span style="color:#555;">──</span><span style="color:#5f5;">███</span><span style="color:#555;">─</span><span style="color:#5ff;">▓██</span><span style="color:#555;">──────</span><span style="color:#55f;">███</span><span style="color:#555;">──</span><span style="color:#f5f;">▓██</span><span style="color:#555;">──</span><span style="color:#f5f;">███</span><span style="color:#555;">─</span><span style="color:#fff;">▓██</span><span style="color:#555;">──</span><span style="color:#fff;">███</span><span style="color:#555;">─┼─·· ·</span>
<span style="color:#555;">      │ </span><span style="color:#f55;">███▄▄██▓ </span><span style="color:#a50;">███▄▄▄▄▄▄</span><span style="color:#ff5;">██▓  </span><span style="color:#5f5;">███▄ ███▄</span><span style="color:#5ff;">███▄▄███ </span><span style="color:#55f;">███▄▄</span><span style="color:#f5f;">███▄ ███▄</span><span style="color:#fff;">███▄▄███ </span><span style="color:#555;">│</span>
<span style="color:#555;">· ··──┼─────────··                </span><span style="color:#aaa;">defacto2.net               </span><span style="color:#555;">··─────────┼──·· ·</span>
<span style="color:#555;">      │                                                                 :</span></div></pre>
```

#### Terminal

A small, standalone program is offered for converting files without the need to write Go code.

#### [Download the latest release](https://github.com/bengarrett/ansibump/releases/latest)

```bash
# Or, build the binary
cd ansibump
go build ./cmd/ansibump

# Convert an ANSI file to a standalone HTML page (<input>.html)
ansibump file.ans

# Embed the IBM VGA font into the HTML page
ansibump -embed-font file.ans preview.html

# Output only the <div> fragment with Xterm palette and UTF-8 charset
ansibump -palette xterm -charset utf8 -fragment file.ans out.html
```

#### Go quick usage

```go
package main

import (
	"os"

	"github.com/bengarrett/ansibump"
)

func main() {
	input, _ := os.Open("file.ans")
	defer input.Close()
	const columns = 80
	_, _ = ansibump.WriteTo(input, os.Stdout, columns)
}
```

#### Known issues

- No detection for ANSI file requirements like the character encoding, blink, or width.
- No parsing of any SAUCE metadata. But, this can be handled with the separate [bengarrett/sauce](https://github.com/bengarrett/sauce) package.

#### Similar projects

- [Deark](https://github.com/jsummers/deark) is a utility that can output ANSI to HTML or an image.
- [AnsiLove](https://github.com/ansilove) is a collection of tools to convert ANSI to images.
- [ansipants](https://github.com/demozoo/ansipants) a Python module and utility for converting ANSI art to HTML.
- [RetroTxt](https://docs.retrotxt.com/) a web browser extension that renders ANSI as HTML in a tab.
- [Ultimate Oldschool PC Font Pack](https://int10h.org/oldschool-pc-fonts/) offers various retro DOS and PC fonts.

#### License

This project is licensed under the [MIT License](LICENSE).

The included `Ac437_IBM_VGA_8x16.woff2` font is by [VileR](https://int10h.org/oldschool-pc-fonts/) [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/).
