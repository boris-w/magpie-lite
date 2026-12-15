package gateway

import (
	"bytes"
	"image"
)

// A recording is a video (MP4, or a GIF when asked) of what an agent did in
// its tab: between the
// browser tool's record_start and record_stop, the gateway takes a picture
// of the window after each action that can change the page, with the
// action written under it. The gateway does it all, so any extension
// version records.

// changed is the smallest rectangle in which a and b, of one size, differ.
func changed(a, b *image.Paletted) image.Rectangle {
	r := a.Bounds()
	x0, y0, x1, y1 := r.Max.X, r.Max.Y, r.Min.X, r.Min.Y
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := a.PixOffset(r.Min.X, y)
		ra, rb := a.Pix[row:row+r.Dx()], b.Pix[row:row+r.Dx()]
		if bytes.Equal(ra, rb) {
			continue
		}
		y0, y1 = min(y0, y), max(y1, y+1)
		for x := range ra {
			if ra[x] != rb[x] {
				x0, x1 = min(x0, r.Min.X+x), max(x1, r.Min.X+x+1)
				break
			}
		}
		for x := len(ra) - 1; x >= 0; x-- {
			if ra[x] != rb[x] {
				x1 = max(x1, r.Min.X+x+1)
				break
			}
		}
	}
	if x0 >= x1 || y0 >= y1 {
		return image.Rectangle{}
	}
	return image.Rect(x0, y0, x1, y1)
}
