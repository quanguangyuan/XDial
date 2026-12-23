package main

import "math"

// smoothScroll is the pixel scroll state of a 通用 page. Windows list boxes
// scroll whole items, three per wheel notch, which jumps a large share of the
// page; the Mac form scrolls by pixels. Rows are laid out top to bottom and
// the view eases toward its target.
type smoothScroll struct {
	tops, heights []int
	total, view   int
	offset        float64
	target        float64
	drag          bool
	dragY         int
	dragFrom      float64
}

const (
	scrollWheelStep = 56.0 // pixels at 96 DPI per wheel notch (WHEEL_DELTA)
	scrollEase      = 0.32 // share of the remaining distance per frame
)

// layout records row heights and the visible height, keeping the offset in
// range when content shrinks.
func (s *smoothScroll) layout(heights []int, view int) {
	s.heights = append(s.heights[:0], heights...)
	s.tops = s.tops[:0]
	y := 0
	for _, h := range heights {
		s.tops = append(s.tops, y)
		y += h
	}
	s.total, s.view = y, view
	s.offset, s.target = s.clamp(s.offset), s.clamp(s.target)
}

func (s *smoothScroll) max() float64 {
	if s.total <= s.view {
		return 0
	}
	return float64(s.total - s.view)
}

func (s *smoothScroll) clamp(v float64) float64 {
	return math.Min(math.Max(v, 0), s.max())
}

// wheel moves the target by a wheel delta: 120 is one notch, touchpads send
// smaller values. It reports whether an animation is needed.
func (s *smoothScroll) wheel(delta int, scale float64) bool {
	s.target = s.clamp(s.target - float64(delta)/120*scrollWheelStep*scale)
	return s.target != s.offset
}

// scrollBy moves the target directly, for paging keys.
func (s *smoothScroll) scrollBy(px float64) bool {
	s.target = s.clamp(s.target + px)
	return s.target != s.offset
}

// step advances one animation frame and reports whether to keep going.
func (s *smoothScroll) step() bool {
	d := s.target - s.offset
	if math.Abs(d) < 0.5 {
		s.offset = s.target
		return false
	}
	s.offset += d * scrollEase
	return true
}

// jump sets the position without animation.
func (s *smoothScroll) jump(v float64) {
	s.offset = s.clamp(v)
	s.target = s.offset
}

// pos is the integer pixel offset used for drawing and hit testing.
func (s *smoothScroll) pos() int { return int(math.Round(s.offset)) }

// hit returns the row under a client y, or -1.
func (s *smoothScroll) hit(y int) int {
	y += s.pos()
	for i, top := range s.tops {
		if y >= top && y < top+s.heights[i] {
			return i
		}
	}
	return -1
}

// ensure scrolls just enough to show row i.
func (s *smoothScroll) ensure(i int) bool {
	if i < 0 || i >= len(s.tops) {
		return false
	}
	top, bottom := float64(s.tops[i]), float64(s.tops[i]+s.heights[i])
	switch {
	case top < s.target:
		s.target = s.clamp(top)
	case bottom > s.target+float64(s.view):
		s.target = s.clamp(bottom - float64(s.view))
	default:
		return false
	}
	return s.target != s.offset
}

// thumb is the overlay scroll indicator: its top and height in a track of
// the view's height, with a minimum size. ok is false when nothing scrolls.
func (s *smoothScroll) thumb(min int) (top, height int, ok bool) {
	if s.total <= s.view || s.view <= 0 {
		return 0, 0, false
	}
	height = s.view * s.view / s.total
	if height < min {
		height = min
	}
	if height > s.view {
		height = s.view
	}
	top = int(math.Round(s.offset / s.max() * float64(s.view-height)))
	return top, height, true
}

// dragTo maps a pointer movement on the thumb to an offset.
func (s *smoothScroll) dragTo(y, min int) {
	_, h, ok := s.thumb(min)
	if !ok || s.view == h {
		return
	}
	s.jump(s.dragFrom + float64(y-s.dragY)*s.max()/float64(s.view-h))
}
