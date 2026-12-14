package totp_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"rsc.io/qr"

	"app/totp"
)

func TestTheQRCodeDrawsEveryDarkModuleInsideAQuietZone(t *testing.T) {
	uri := totp.URI("Spur", "taylor@example.com", "JBSWY3DPEHPK3PXP")
	code, err := qr.Encode(uri, qr.M)
	if err != nil {
		t.Fatal(err)
	}

	svg, err := totp.QRCode(uri)
	if err != nil {
		t.Fatal(err)
	}

	side := strconv.Itoa(code.Size + 8)
	if !strings.HasPrefix(svg, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 `+side+" "+side+`"`) {
		t.Fatalf("not a square SVG with a four-module quiet zone: %.120s", svg)
	}

	dark := 0
	for y := range code.Size {
		for x := range code.Size {
			if code.Black(x, y) {
				dark++
			}
		}
	}
	drawn := 0
	for _, run := range regexp.MustCompile(`M(\d+) (\d+)h(\d+)`).FindAllStringSubmatch(svg, -1) {
		x, _ := strconv.Atoi(run[1])
		y, _ := strconv.Atoi(run[2])
		width, _ := strconv.Atoi(run[3])
		for i := range width {
			if !code.Black(x-4+i, y-4) {
				t.Fatalf("drew a light module at %d,%d", x-4+i, y-4)
			}
		}
		drawn += width
	}
	if drawn != dark {
		t.Fatalf("drew %d dark modules of %d", drawn, dark)
	}
}
