//go:build windows

package desktop

import (
	"errors"
	"math"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	iconSize       = 32
	idiApplication = 32512
)

// makeIcon draws the Nexus mark - a blue disc with a white N - so the tray
// needs no asset file at runtime. It falls back to the stock application icon.
func makeIcon() (windows.Handle, error) {
	xor := make([]byte, iconSize*iconSize*4)
	and := make([]byte, iconSize*iconSize/8)
	for y := 0; y < iconSize; y++ {
		for x := 0; x < iconSize; x++ {
			row := iconSize - 1 - y // DIB rows are bottom-up
			mask := byte(1 << (7 - uint(x%8)))
			dx, dy := float64(x)-15.5, float64(y)-15.5
			if dx*dx+dy*dy > 15*15 {
				and[row*iconSize/8+x/8] |= mask // transparent
				continue
			}
			i := row*iconSize*4 + x*4
			if inN(x, y) {
				xor[i], xor[i+1], xor[i+2], xor[i+3] = 255, 255, 255, 255
			} else {
				xor[i], xor[i+1], xor[i+2], xor[i+3] = 235, 99, 37, 255
			}
			and[row*iconSize/8+x/8] &^= mask
		}
	}
	icon, _, _ := procCreateIcon.Call(0, iconSize, iconSize, 1, 32,
		uintptr(unsafe.Pointer(&and[0])), uintptr(unsafe.Pointer(&xor[0])))
	if icon != 0 {
		return windows.Handle(icon), nil
	}
	fallback, _, callErr := procLoadIconW.Call(0, idiApplication)
	if fallback == 0 {
		return 0, errors.Join(errors.New("create tray icon"), callErr)
	}

	return windows.Handle(fallback), nil
}

// inN reports whether x,y is part of the N glyph: two uprights and a diagonal.
func inN(x, y int) bool {
	if y < 9 || y > 22 {
		return false
	}
	if x >= 10 && x <= 13 || x >= 18 && x <= 21 {
		return true
	}
	center := 11.5 + float64(y-9)*(8.0/13.0)

	return math.Abs(float64(x)-center) <= 1.6
}
