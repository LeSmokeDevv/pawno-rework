package main

// floating — матовая всплывающая панель: размытие того, что под ней.
func (a *App) floating(r Rect, rad int) {
	a.s.Shadow(r, rad, a.dp(20), a.dp(8), 0.55)
	a.s.Blur(r.Inset(rad/3), a.dp(10))
	a.s.Round(r, rad, 0x2A3566, 0x141A38, 0.93, 0.95)
	a.s.Round(Rect{r.X + 1, r.Y + 1, r.W - 2, min(r.H/2, a.dp(28))}, rad-1, 0xFFFFFF, 0xFFFFFF, 0.09, 0)
	a.s.Rim(r, rad, 0xFFFFFF, 0.55, 0.14)
}

// ───── меню ─────

type menuItem struct {
	text, key     string
	fn            func()
	checked, gray bool
}

type popup struct {
	items     []menuItem
	x, y, bar int
	sel       int
	rects     []Rect
}

type menuDef struct {
	title string
	items func() []menuItem
}

func (a *App) openMenu(bar, x, y int, items any) {
	if a.menu != nil && bar >= 0 && a.menu.bar == bar {
		a.menu = nil
		return
	}
	var list []menuItem
	switch v := items.(type) {
	case []menuItem:
		list = v
	case func() []menuItem:
		list = v()
	}
	a.comp = nil
	a.menu = &popup{items: list, x: x, y: y, bar: bar, sel: -1}
}

func (m *popup) hover(x, y int) {
	for i, r := range m.rects {
		i := i
		_ = i
		r := r
		_ = r
		if r.Has(x, y) && m.items[i].text != "" {
			m.sel = i
		}
	}
}

func (a *App) runItem(i int) {
	it := a.menu.items[i]
	if it.fn == nil || it.gray {
		return
	}
	a.menu = nil
	it.fn()
}

func (a *App) drawPopup() {
	m := a.menu
	// щелчок мимо меню закрывает его; заголовки меню остаются доступными
	a.hits = a.hits[:0]
	a.add(hit{r: Rect{0, 0, a.s.W, a.s.H}, down: func(_, _, _ int, _ bool) { a.menu = nil }, menu: func(_, _ int) { a.menu = nil }})
	if m.bar >= 0 {
		x := a.layout().head.X + a.dp(48)
		for i, d := range a.menus() {
			i := i
			_ = i
			d := d
			_ = d
			w := a.p.TextWidth(d.title, fUI) + a.dp(24)
			br := Rect{x, a.layout().head.Y + a.dp(6), w, a.layout().head.H - a.dp(12)}
			i, items := i, d.items
			a.add(hit{r: br, down: func(_, _, _ int, _ bool) { a.openMenu(i, br.X, br.Y+br.H+a.dp(6), items) }})
			x += w + a.dp(2)
		}
	}
	rowH, sepH := a.dp(28), a.dp(9)
	w, h := a.dp(220), a.dp(12)
	for _, it := range m.items {
		it := it
		_ = it
		if it.text == "" {
			h += sepH
			continue
		}
		h += rowH
		w = max(w, a.p.TextWidth(it.text, fUI)+a.p.TextWidth(it.key, fSmall)+a.dp(80))
	}
	r := Rect{max(0, min(m.x, a.s.W-w-a.dp(8))), max(0, min(m.y, a.s.H-h-a.dp(8))), w, h}
	a.floating(r, a.dp(16))
	a.add(hit{r: r})
	y := r.Y + a.dp(6)
	m.rects = m.rects[:0]
	for i, it := range m.items {
		i := i
		_ = i
		it := it
		_ = it
		if it.text == "" {
			a.s.Round(Rect{r.X + a.dp(14), y + sepH/2, w - a.dp(28), 1}, 0, 0xFFFFFF, 0xFFFFFF, 0.16, 0.16)
			m.rects = append(m.rects, Rect{})
			y += sepH
			continue
		}
		ir := Rect{r.X + a.dp(6), y, w - a.dp(12), rowH}
		m.rects = append(m.rects, ir)
		if i == m.sel && !it.gray {
			a.gloss(ir, rowH/2, 0x0A78FF, 0.95)
		}
		c, kc := Color(0xFFFFFF), Color(0xA9B7E0)
		if it.gray {
			c, kc = 0x76809F, 0x76809F
		}
		if it.checked {
			a.drawGlyph("check", Rect{ir.X + a.dp(7), ir.Y + a.dp(7), a.dp(14), a.dp(14)})
		}
		a.label(Rect{ir.X + a.dp(28), y, ir.W - a.dp(30), rowH}, it.text, fUI, c, false)
		kw := a.p.TextWidth(it.key, fSmall)
		a.label(Rect{ir.X + ir.W - kw - a.dp(12), y, kw, rowH}, it.key, fSmall, kc, false)
		i := i
		a.add(hit{r: ir, down: func(_, _, _ int, _ bool) { a.runItem(i) }})
		y += rowH
	}
}

func (a *App) menuKey(vk int) {
	m := a.menu
	step := func(d int) {
		for i := 0; i < len(m.items); i++ {
			m.sel = (m.sel + d + len(m.items)) % len(m.items)
			if m.items[m.sel].text != "" && !m.items[m.sel].gray {
				return
			}
		}
	}
	switch vk {
	case kEsc:
		a.menu = nil
	case kDown:
		step(1)
	case kUp:
		if m.sel < 0 {
			m.sel = 0
		}
		step(-1)
	case kEnter:
		if m.sel >= 0 {
			a.runItem(m.sel)
		}
	case kLeft, kRight:
		if m.bar >= 0 {
			d := a.menus()
			i := (m.bar + map2(vk == kRight, 1, len(d)-1)) % len(d)
			x := a.layout().head.X + a.dp(48)
			for j := 0; j < i; j++ {
				x += a.p.TextWidth(d[j].title, fUI) + a.dp(26)
			}
			a.menu = nil
			a.openMenu(i, x, m.y, d[i].items)
		}
	}
}

// ───── диалоги ─────

type Field struct {
	Label  string
	Text   []rune
	cur    int
	allSel bool
}

func newField(label, value string) *Field {
	r := []rune(value)
	return &Field{Label: label, Text: r, cur: len(r), allSel: len(r) > 0}
}
func (f *Field) String() string { return string(f.Text) }

func (f *Field) insert(s []rune) {
	if f.allSel {
		f.Text, f.cur, f.allSel = f.Text[:0], 0, false
	}
	t := append(append(append([]rune(nil), f.Text[:f.cur]...), s...), f.Text[f.cur:]...)
	f.Text, f.cur = t, f.cur+len(s)
}

type Check struct {
	Label string
	V     *bool
}

type Button struct {
	Label   string
	Primary bool
	Fn      func()
}

type Dialog struct {
	Title   string
	Lines   []string
	Fields  []*Field
	Checks  []Check
	Buttons []Button
	Width   int
	Low     bool // прижать вниз, чтобы не закрывать найденное
	Icon    bool
	focus   int
}

func (d *Dialog) char(r rune) {
	if d.focus < len(d.Fields) {
		d.Fields[d.focus].insert([]rune{r})
		return
	}
}

func (a *App) press(i int) {
	d := a.dlg
	a.dlg = nil
	if i >= 0 && d.Buttons[i].Fn != nil {
		d.Buttons[i].Fn()
	}
}

func (a *App) message(title string, lines ...string) {
	a.dlg = &Dialog{Title: title, Lines: lines, Buttons: []Button{{Label: "OK", Primary: true}}}
}

func (a *App) dialogKey(vk int, ctrl, shift bool) {
	d := a.dlg
	switch vk {
	case kEsc:
		a.press(len(d.Buttons) - 1)
		return
	case kEnter:
		for i, b := range d.Buttons {
			i := i
			_ = i
			b := b
			_ = b
			if b.Primary {
				a.press(i)
				return
			}
		}
		return
	case kTab:
		if n := len(d.Fields); n > 0 {
			d.focus = (d.focus + map2(shift, n-1, 1)) % n
			d.Fields[d.focus].allSel = true
		}
		return
	}
	if d.focus >= len(d.Fields) {
		return
	}
	f := d.Fields[d.focus]
	switch {
	case vk == kLeft:
		f.cur, f.allSel = max(0, f.cur-1), false
	case vk == kRight:
		f.cur, f.allSel = min(len(f.Text), f.cur+1), false
	case vk == kHome:
		f.cur, f.allSel = 0, false
	case vk == kEnd:
		f.cur, f.allSel = len(f.Text), false
	case vk == kBack || vk == kDelete:
		if f.allSel {
			f.Text, f.cur, f.allSel = f.Text[:0], 0, false
		} else if vk == kBack && f.cur > 0 {
			f.Text = append(f.Text[:f.cur-1], f.Text[f.cur:]...)
			f.cur--
		} else if vk == kDelete && f.cur < len(f.Text) {
			f.Text = append(f.Text[:f.cur], f.Text[f.cur+1:]...)
		}
	case ctrl && vk == 'A':
		f.allSel = true
	case ctrl && vk == 'C':
		a.p.ClipSet(f.String())
	case ctrl && vk == 'X':
		a.p.ClipSet(f.String())
		f.Text, f.cur = f.Text[:0], 0
	case ctrl && vk == 'V':
		var s []rune
		for _, r := range a.p.ClipGet() {
			r := r
			_ = r
			if r == '\n' || r == '\r' {
				break
			}
			s = append(s, r)
		}
		f.insert(s)
	}
}

func (a *App) drawDialog(d *Dialog) {
	s := a.s
	lineH, fieldH, checkH := a.dp(21), a.dp(58), a.dp(28)
	w := max(a.dp(420), a.dp(d.Width))
	for _, l := range d.Lines {
		l := l
		_ = l
		w = max(w, a.p.TextWidth(l, fUI)+a.dp(56))
	}
	w = min(w, s.W-a.dp(20))
	rowsC := (len(d.Checks) + 1) / 2
	h := a.dp(56) + len(d.Lines)*lineH + len(d.Fields)*fieldH + rowsC*checkH + a.dp(70)
	if d.Icon {
		h += a.dp(100)
	}
	r := Rect{(s.W - w) / 2, max(0, (s.H-h)/2), w, h}
	if d.Low {
		r.Y = s.H - h - a.dp(44)
		if x, y, ok := a.caretXY(); ok && x > 0 && y+a.ed.lh > r.Y {
			r.Y = a.dp(110)
		}
	}
	a.floating(r, a.dp(24))
	y := r.Y + a.dp(12)
	a.label(Rect{r.X + a.dp(24), y, w - a.dp(48), a.dp(32)}, d.Title, fTitle, 0xFFFFFF, true)
	y += a.dp(44)
	if d.Icon {
		a.drawIcon(Rect{r.X + (w-a.dp(88))/2, y, a.dp(88), a.dp(88)})
		y += a.dp(100)
	}
	for _, l := range d.Lines {
		l := l
		_ = l
		a.label(Rect{r.X + a.dp(28), y, w - a.dp(56), lineH}, l, fUI, 0xDCE5FF, d.Icon)
		y += lineH
	}
	for i, f := range d.Fields {
		i := i
		_ = i
		f := f
		_ = f
		a.label(Rect{r.X + a.dp(30), y, w - a.dp(60), a.dp(20)}, f.Label, fSmall, 0xA9BBEA, false)
		br := Rect{r.X + a.dp(24), y + a.dp(20), w - a.dp(48), a.dp(32)}
		s.Round(br, br.H/2, 0x050818, 0x0C1230, 0.85, 0.85)
		focus := i == d.focus
		if focus {
			s.Rim(br, br.H/2, 0x55C4FF, 1, 0.8)
		} else {
			s.Rim(br, br.H/2, 0xFFFFFF, 0.14, 0.3)
		}
		// видимый хвост строки, чтобы курсор не уезжал
		from := 0
		tx, tw := br.X+a.dp(14), br.W-a.dp(28)
		for from < f.cur && a.p.TextWidth(string(f.Text[from:f.cur]), fUI) > tw {
			from++
		}
		to := len(f.Text)
		for to > f.cur && a.p.TextWidth(string(f.Text[from:to]), fUI) > tw {
			to--
		}
		vis := string(f.Text[from:to])
		if focus && f.allSel && vis != "" {
			s.Round(Rect{tx - 2, br.Y + a.dp(6), a.p.TextWidth(vis, fUI) + 4, br.H - a.dp(12)}, a.dp(4), 0x2F7BFF, 0x2F7BFF, 0.6, 0.6)
		}
		a.label(Rect{tx, br.Y, tw + a.dp(8), br.H}, vis, fUI, 0xFFFFFF, false)
		if focus && a.blink && !f.allSel {
			cx := tx + a.p.TextWidth(string(f.Text[from:f.cur]), fUI)
			s.Round(Rect{cx, br.Y + a.dp(7), max(1, a.dp(2)), br.H - a.dp(14)}, 1, 0x7FE0FF, 0x7FE0FF, 1, 1)
		}
		i, f := i, f
		a.add(hit{r: br, cursor: curText, down: func(_, _, _ int, _ bool) { d.focus, f.allSel = i, false }})
		y += fieldH
	}
	colW := (w - a.dp(48)) / 2
	for i, c := range d.Checks {
		i := i
		_ = i
		c := c
		_ = c
		cr := Rect{r.X + a.dp(24) + (i%2)*colW, y + (i/2)*checkH + a.dp(4), colW, checkH}
		// переключатель в стиле iOS
		sw := Rect{cr.X + a.dp(2), cr.Y + a.dp(5), a.dp(34), a.dp(20)}
		knob := sw.X + a.dp(2)
		if *c.V {
			a.gloss(sw, sw.H/2, 0x30C759, 1)
			knob = sw.X + sw.W - a.dp(18)
		} else {
			s.Round(sw, sw.H/2, 0xFFFFFF, 0xFFFFFF, 0.16, 0.20)
		}
		s.Round(Rect{knob, sw.Y + a.dp(2), a.dp(16), a.dp(16)}, a.dp(8), 0xFFFFFF, 0xDDE3F5, 1, 1)
		a.label(Rect{sw.X + sw.W + a.dp(8), cr.Y, colW - a.dp(48), checkH}, c.Label, fUI, 0xEAF0FF, false)
		v := c.V
		a.add(hit{r: cr, cursor: curHand, down: func(_, _, _ int, _ bool) { *v = !*v }})
	}
	y = r.Y + r.H - a.dp(56)
	gap := a.dp(10)
	bw := (w - a.dp(48) - gap*(len(d.Buttons)-1)) / max(1, len(d.Buttons))
	bw = min(bw, a.dp(170))
	x := r.X + (w-(bw*len(d.Buttons)+gap*(len(d.Buttons)-1)))/2
	for i, b := range d.Buttons {
		i := i
		_ = i
		b := b
		_ = b
		br := Rect{x, y, bw, a.dp(36)}
		c, al := Color(0xAFC0FF), 0.18
		if b.Primary {
			c, al = 0x0A78FF, 0.95
		}
		if a.hovered(br) {
			al = min(1, al+0.14)
		}
		a.gloss(br, br.H/2, c, al)
		a.label(br, b.Label, fBold, 0xFFFFFF, true)
		i := i
		a.add(hit{r: br, cursor: curHand, down: func(_, _, _ int, _ bool) { a.press(i) }})
		x += bw + gap
	}
}
