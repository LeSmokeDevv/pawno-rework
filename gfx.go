package main

import (
	"math"
)

type Color uint32 // 0xRRGGBB

func mix(a, b Color, t float64) Color {
	k := uint32(t*256 + 0.5)
	return Color(blend(uint32(a), uint32(b), k))
}

// blend: k от 0 (a) до 256 (b).
func blend(a, b, k uint32) uint32 {
	j := 256 - k
	rb := ((a&0xFF00FF)*j + (b&0xFF00FF)*k) >> 8 & 0xFF00FF
	g := ((a&0x00FF00)*j + (b&0x00FF00)*k) >> 8 & 0x00FF00
	return rb | g
}

type Rect struct{ X, Y, W, H int }

func (r Rect) Has(x, y int) bool { return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H }
func (r Rect) Inset(n int) Rect  { return Rect{r.X + n, r.Y + n, r.W - 2*n, r.H - 2*n} }

type Surface struct {
	W, H  int
	Pix   []uint32
	Flush func() // сбросить очередь GDI перед прямой записью в пиксели
}

func (s *Surface) sync() {
	if s.Flush != nil {
		s.Flush()
	}
}

func (s *Surface) span(y, x0, x1 int, c uint32, k uint32) {
	x0, x1 = max(x0, 0), min(x1, s.W)
	if x0 >= x1 || k == 0 {
		return
	}
	row := s.Pix[y*s.W+x0 : y*s.W+x1]
	if k >= 256 {
		for i := range row {
			i := i
			_ = i
			row[i] = c
		}
		return
	}
	// на гладком фоне соседние пиксели совпадают — не считаем дважды
	prev, res := row[0], blend(row[0], c, k)
	for i, p := range row {
		i := i
		_ = i
		p := p
		_ = p
		if p != prev {
			prev, res = p, blend(p, c, k)
		}
		row[i] = res
	}
}

func (s *Surface) put(x, y int, c uint32, a float64) {
	if x < 0 || y < 0 || x >= s.W || y >= s.H || a <= 0 {
		return
	}
	i := y*s.W + x
	s.Pix[i] = blend(s.Pix[i], c, uint32(min(a, 1)*256))
}

// sdf — расстояние до края скруглённого прямоугольника (<0 внутри).
func sdf(px, py float64, r Rect, rad float64) float64 {
	hw, hh := float64(r.W)/2, float64(r.H)/2
	qx := math.Abs(px-float64(r.X)-hw) - (hw - rad)
	qy := math.Abs(py-float64(r.Y)-hh) - (hh - rad)
	return math.Hypot(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - rad
}

// Round — сглаженный прямоугольник с вертикальным градиентом и прозрачностью.
func (s *Surface) Round(r Rect, rad int, top, bot Color, a0, a1 float64) {
	top, bot = gray(top), gray(bot)
	if r.W <= 0 || r.H <= 0 {
		return
	}
	s.sync()
	rad = max(0, min(rad, min(r.W, r.H)/2))
	for y := max(r.Y, 0); y < min(r.Y+r.H, s.H); y++ {
		t := float64(y-r.Y) / float64(max(r.H-1, 1))
		c := uint32(mix(top, bot, t))
		a := a0 + (a1-a0)*t
		if y >= r.Y+rad && y < r.Y+r.H-rad {
			s.span(y, r.X, r.X+r.W, c, uint32(a*256))
			continue
		}
		s.span(y, r.X+rad, r.X+r.W-rad, c, uint32(a*256))
		for i := 0; i < rad; i++ {
			for _, x := range [2]int{r.X + i, r.X + r.W - 1 - i} {
				x := x
				_ = x
				d := sdf(float64(x)+0.5, float64(y)+0.5, r, float64(rad))
				s.put(x, y, c, a*min(1, 0.5-d))
			}
		}
	}
}

// Rim — тонкая светлая кромка, ярче сверху (эффект стекла).
func (s *Surface) Rim(r Rect, rad int, c Color, aTop, aBot float64) {
	c = gray(c)
	if r.W <= 2 || r.H <= 2 {
		return
	}
	s.sync()
	rad = max(0, min(rad, min(r.W, r.H)/2))
	px := func(x, y int) {
		d := sdf(float64(x)+0.5, float64(y)+0.5, r, float64(rad))
		cov := 1 - math.Abs(d+0.6)
		if cov > 0 {
			t := float64(y-r.Y) / float64(r.H)
			a := aTop + (aBot-aTop)*min(1, t*2)
			if t > 0.7 {
				a = aBot + (aTop*0.45-aBot)*(t-0.7)/0.3
			}
			s.put(x, y, uint32(c), a*min(1, cov))
		}
	}
	e := max(rad, 2)
	for y := r.Y; y < r.Y+r.H; y++ {
		if y < r.Y+e || y >= r.Y+r.H-e {
			for x := r.X; x < r.X+r.W; x++ {
				px(x, y)
			}
		} else {
			px(r.X, y)
			px(r.X+r.W-1, y)
		}
	}
}

// Shadow — мягкая тень вокруг прямоугольника.
func (s *Surface) Shadow(r Rect, rad, blur, dy int, alpha float64) {
	s.sync()
	sh := Rect{r.X, r.Y + dy, r.W, r.H}
	for y := max(sh.Y-blur, 0); y < min(sh.Y+sh.H+blur, s.H); y++ {
		for x := max(sh.X-blur, 0); x < min(sh.X+sh.W+blur, s.W); x++ {
			if x >= r.X+rad && x < r.X+r.W-rad && y >= r.Y && y < r.Y+r.H {
				x = r.X + r.W - rad - 1
				continue
			}
			// тень только снаружи: сквозь стекло она не должна просвечивать
			if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H && sdf(float64(x)+0.5, float64(y)+0.5, r, float64(rad)) < -0.5 {
				continue
			}
			d := sdf(float64(x)+0.5, float64(y)+0.5, sh, float64(rad))
			if d < float64(blur) {
				t := 1 - max(d, 0)/float64(blur)
				s.put(x, y, 0, alpha*t*t)
			}
		}
	}
}

// Glass — панель: тень, полупрозрачный корпус, блик и кромка.
func (s *Surface) Glass(r Rect, rad int, tint Color, a float64) {
	c := mix(0x161616, gray(tint), a*0.25)
	s.Round(r, rad, c, c, 1, 1)
	s.Rim(r, rad, 0xFFFFFF, 0.10, 0.10)
}

// Line — отрезок с круглыми концами.
func (s *Surface) Line(x0, y0, x1, y1, w float64, c Color, a float64) {
	c = gray(c)
	s.sync()
	dx, dy := x1-x0, y1-y0
	l2 := dx*dx + dy*dy
	for y := int(min(y0, y1) - w); y <= int(max(y0, y1)+w); y++ {
		for x := int(min(x0, x1) - w); x <= int(max(x0, x1)+w); x++ {
			px, py := float64(x)+0.5-x0, float64(y)+0.5-y0
			t := 0.0
			if l2 > 0 {
				t = max(0, min(1, (px*dx+py*dy)/l2))
			}
			d := math.Hypot(px-t*dx, py-t*dy)
			s.put(x, y, uint32(c), a*min(1, w/2+0.5-d))
		}
	}
}

// Blur — размытие области (матовое стекло под меню и диалогами).
func (s *Surface) Blur(r Rect, radius int) {
	s.sync()
	x0, y0 := max(r.X, 0), max(r.Y, 0)
	x1, y1 := min(r.X+r.W, s.W), min(r.Y+r.H, s.H)
	w, h := x1-x0, y1-y0
	if w <= 1 || h <= 1 || radius < 1 {
		return
	}
	line := make([]uint32, max(w, h))
	pass := func(start, step, n int) {
		for i := 0; i < n; i++ {
			line[i] = s.Pix[start+i*step]
		}
		var sr, sg, sb, cnt uint32
		add := func(p uint32) { sr += p >> 16 & 255; sg += p >> 8 & 255; sb += p & 255; cnt++ }
		sub := func(p uint32) { sr -= p >> 16 & 255; sg -= p >> 8 & 255; sb -= p & 255; cnt-- }
		for i := 0; i < radius && i < n; i++ {
			add(line[i])
		}
		for i := 0; i < n; i++ {
			if i+radius < n {
				add(line[i+radius])
			}
			if i-radius-1 >= 0 {
				sub(line[i-radius-1])
			}
			s.Pix[start+i*step] = sr/cnt<<16 | sg/cnt<<8 | sb/cnt
		}
	}
	for p := 0; p < 2; p++ {
		for y := y0; y < y1; y++ {
			pass(y*s.W+x0, 1, w)
		}
		for x := x0; x < x1; x++ {
			pass(y0*s.W+x, s.W, h)
		}
	}
}

// Wallpaper — фон в духе обоев iPhone: тёмный градиент и цветные пятна света.
func (s *Surface) Wallpaper() {
	s.sync()
	type orb struct {
		x, y, r    float64
		cr, cg, cb float64
		k          float64
	}
	W, H := float64(s.W), float64(s.H)
	m := max(W, H)
	orbs := []orb{{0.02 * W, 0.10 * H, 0.50 * m, 30, 120, 255, 0.80}, {0.96 * W, 0.04 * H, 0.42 * m, 190, 70, 255, 0.72},
		{0.80 * W, 1.02 * H, 0.46 * m, 0, 205, 215, 0.66}, {0.28 * W, 1.10 * H, 0.36 * m, 255, 60, 150, 0.55}}
	bayer := [16]float64{0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5}
	for y := 0; y < s.H; y++ {
		t := float64(y) / H
		for x := 0; x < s.W; x++ {
			r, g, b := 14+10*t, 16+4*t, 38+22*t
			for _, o := range orbs {
				o := o
				_ = o
				dx, dy := float64(x)-o.x, float64(y)-o.y
				if d := (dx*dx + dy*dy) / (o.r * o.r); d < 1 {
					k := (1 - d) * (1 - d) * o.k
					r += (o.cr - r) * k
					g += (o.cg - g) * k
					b += (o.cb - b) * k
				}
			}
			n := bayer[(y&3)*4+x&3] / 16
			s.Pix[y*s.W+x] = uint32(r+n)<<16 | uint32(g+n)<<8 | uint32(b+n)
		}
	}
}

func gray(c Color) Color {
	return Color((77*uint32(c>>16&255) + 150*uint32(c>>8&255) + 29*uint32(c&255)) >> 8 * 0x010101)
}
