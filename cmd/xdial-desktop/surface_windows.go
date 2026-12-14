package main

import (
	"golang.org/x/sys/windows"
	"math"
	"unsafe"
)

type surface struct {
	w, h          int
	ox, oy, scale float64
	pix           []uint32
	dc            uintptr
}

func blend(a, b uint32, t float64) uint32 {
	if t >= 1 {
		return b
	}
	if t <= 0 {
		return a
	}
	var n uint32
	for _, k := range []uint{0, 8, 16} {
		n |= uint32(float64((a>>k)&255)*(1-t)+float64((b>>k)&255)*t+.5) << k
	}
	return n
}
func (s *surface) shape(x, y, w, h float64, dist func(float64, float64) float64, fill func(float64, float64) uint32) {
	loX := max(0, int(math.Floor((x-s.ox)*s.scale))-1)
	loY := max(0, int(math.Floor((y-s.oy)*s.scale))-1)
	endX := min(s.w, int(math.Ceil((x+w-s.ox)*s.scale))+1)
	endY := min(s.h, int(math.Ceil((y+h-s.oy)*s.scale))+1)
	for j := loY; j < endY; j++ {
		py := s.oy + (float64(j)+.5)/s.scale
		for i := loX; i < endX; i++ {
			px := s.ox + (float64(i)+.5)/s.scale
			t := .5 - dist(px, py)*s.scale
			if t > 0 {
				idx := j*s.w + i
				s.pix[idx] = blend(s.pix[idx], fill(px, py), t)
			}
		}
	}
}
func solid(c uint32) func(float64, float64) uint32 { return func(float64, float64) uint32 { return c } }
func (s *surface) round(x, y, w, h, r float64, c func(float64, float64) uint32) {
	s.shape(x, y, w, h, func(a, b float64) float64 {
		dx := math.Abs(a-x-w/2) - w/2 + r
		dy := math.Abs(b-y-h/2) - h/2 + r
		return math.Hypot(max(dx, 0), max(dy, 0)) + min(max(dx, dy), 0) - r
	}, c)
}
func (s *surface) circle(x, y, r float64, c uint32) {
	s.shape(x-r, y-r, 2*r, 2*r, func(a, b float64) float64 { return math.Hypot(a-x, b-y) - r }, solid(c))
}
func (s *surface) line(x, y, ex, ey, sw float64, c uint32) {
	dx, dy := ex-x, ey-y
	rad := sw / 2
	s.shape(min(x, ex)-rad, min(y, ey)-rad, math.Abs(dx)+sw, math.Abs(dy)+sw, func(a, b float64) float64 {
		t := max(0, min(1, ((a-x)*dx+(b-y)*dy)/(dx*dx+dy*dy)))
		return math.Hypot(a-x-dx*t, b-y-dy*t) - rad
	}, solid(c))
}
func (s *surface) arc(x, y, r, start, end, sw float64, c uint32) {
	for deg := start; deg < end; deg += 10 {
		a, b := deg*math.Pi/180, min(end, deg+10)*math.Pi/180
		s.line(x+r*math.Cos(a), y+r*math.Sin(a), x+r*math.Cos(b), y+r*math.Sin(b), sw, c)
	}
}
func (s *surface) flush() {
	header := struct {
		Size          uint32
		Width, Height int32
		Planes, Bits  uint16
		Rest          [6]uint32
	}{40, int32(s.w), -int32(s.h), 1, 32, [6]uint32{}}
	gdi.NewProc("SetDIBitsToDevice").Call(s.dc, 0, 0, uintptr(s.w), uintptr(s.h), 0, 0, 0, uintptr(s.h), uintptr(unsafe.Pointer(&s.pix[0])), uintptr(unsafe.Pointer(&header)), 0)
}

var typefaces = map[[2]int]uintptr{}

func (s *surface) text(x, y, w, h, size, weight int, color uint32, label string) {
	if label == "" {
		return
	}
	height := int(math.Round(float64(size) * s.scale))
	key := [2]int{height, weight}
	face := typefaces[key]
	if face == 0 {
		name, _ := windows.UTF16PtrFromString("Microsoft YaHei UI")
		face, _, _ = gdi.NewProc("CreateFontW").Call(uintptr(-height), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(name)))
		typefaces[key] = face
	}
	old, _, _ := gdi.NewProc("SelectObject").Call(s.dc, face)
	defer gdi.NewProc("SelectObject").Call(s.dc, old)
	gdi.NewProc("SetBkMode").Call(s.dc, 1)
	gdi.NewProc("SetTextColor").Call(s.dc, uintptr((color&255)<<16|color&0xff00|color>>16))
	v := func(a float64) int32 { return int32(math.Round(a * s.scale)) }
	r := paintRect{v(float64(x) - s.ox), v(float64(y) - s.oy), v(float64(x+w) - s.ox), v(float64(y+h) - s.oy)}
	p, err := windows.UTF16PtrFromString(label)
	if err == nil {
		user32.NewProc("DrawTextW").Call(s.dc, uintptr(unsafe.Pointer(p)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x20|4|0x800|0x8000)
	}
}
