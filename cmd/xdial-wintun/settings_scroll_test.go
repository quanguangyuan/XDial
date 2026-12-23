package main

import "testing"

func TestSmoothScrollPixels(t *testing.T) {
	var s smoothScroll
	s.layout([]int{54, 54, 54, 54, 54, 54, 80}, 200)
	if s.total != 404 || s.max() != 204 {
		t.Fatal(s.total, s.max())
	}
	// One notch moves 56 px, not three rows.
	if !s.wheel(-120, 1) || s.target != 56 {
		t.Fatal(s.target)
	}
	frames := 0
	for s.step() {
		frames++
		if s.offset > s.target+0.5 {
			t.Fatal("overshoot", s.offset)
		}
	}
	if s.pos() != 56 || frames < 3 || frames > 30 {
		t.Fatal("ease", s.pos(), frames)
	}
	// Small touchpad deltas move a few pixels.
	s.wheel(-12, 1)
	if s.target < 61 || s.target > 62 {
		t.Fatal("touchpad", s.target)
	}
	// Clamped at both ends.
	s.wheel(-12000, 1)
	if s.target != 204 {
		t.Fatal("bottom", s.target)
	}
	s.wheel(12000, 1.5)
	if s.target != 0 {
		t.Fatal("top", s.target)
	}
	s.jump(60)
	if s.hit(0) != 1 || s.hit(-61) != -1 || s.hit(343) != 6 || s.hit(500) != -1 {
		t.Fatal("hit", s.hit(0), s.hit(343))
	}
	if !s.ensure(6) || s.target != 204 {
		t.Fatal("ensure bottom", s.target)
	}
	s.jump(204)
	if !s.ensure(0) || s.target != 0 {
		t.Fatal("ensure top", s.target)
	}
	s.jump(102)
	top, h, ok := s.thumb(24)
	if !ok || h != 99 || top != 51 {
		t.Fatal("thumb", top, h, ok)
	}
	s.dragY, s.dragFrom = 10, s.offset
	s.dragTo(10+101, 24)
	if s.offset != 204 {
		t.Fatal("drag", s.offset)
	}
	// Content that fits never scrolls and shows no thumb.
	s.layout([]int{54, 54}, 200)
	if s.offset != 0 || s.wheel(-120, 1) {
		t.Fatal("fits")
	}
	if _, _, ok := s.thumb(24); ok {
		t.Fatal("thumb shown")
	}
}
