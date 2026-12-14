package totp

import (
	"fmt"
	"strings"

	"rsc.io/qr"
)

// quietZone is the white border scanners need around a code, in modules.
const quietZone = 4

// QRCode draws the setup link as an SVG for the authenticator app to scan.
// It is drawn here rather than by a third-party service, so the secret in
// the link never leaves the server. Dark on white whatever the page's
// theme, as phones read inverted codes poorly.
func QRCode(uri string) (string, error) {
	code, err := qr.Encode(uri, qr.M)
	if err != nil {
		return "", fmt.Errorf("totp: qr code: %w", err)
	}

	side := code.Size + 2*quietZone
	var svg strings.Builder
	fmt.Fprintf(&svg, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, side, side)
	fmt.Fprintf(&svg, `<rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, side, side)
	for y := range code.Size {
		for x := 0; x < code.Size; x++ {
			if !code.Black(x, y) {
				continue
			}
			run := 1
			for x+run < code.Size && code.Black(x+run, y) {
				run++
			}
			fmt.Fprintf(&svg, "M%d %dh%dv1h-%dz", x+quietZone, y+quietZone, run, run)
			x += run - 1
		}
	}
	svg.WriteString(`"/></svg>`)

	return svg.String(), nil
}
