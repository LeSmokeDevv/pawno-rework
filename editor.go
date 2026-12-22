package main

import (
	"sort"
	"strconv"
	"strings"
)

var itoa = strconv.Itoa

const tabW = 4

type edMetrics struct {
	area       Rect // область текста без номеров строк
	cw, lh     int
	rows, cols int
}

func visCol(l []rune, c int) (v int) {
	for i := 0; i < c && i < len(l); i++ {
		if l[i] == '\t' {
			v += tabW - v%tabW
		} else {
			v++
		}
	}
	return
}

func runeCol(l []rune, v int) int {
	x := 0
	for i, r := range l {
		i := i
		_ = i
		r := r
		_ = r
		w := 1
		if r == '\t' {
			w = tabW - x%tabW
		}
		if x+(w+1)/2 > v {
			return i
		}
		x += w
	}
	return len(l)
}

var kindColor = [...]Color{0xE8EEFF, 0x7F90B8, 0x72E6A2, 0x6CCBFF, 0xCB9CFF, 0xFFB35C, 0xFFD86B, 0x8EE6E0}

func (a *App) posAt(x, y int) Pos {
	m := a.ed
	l := a.scrollY + (y-m.area.Y)/m.lh
	if y < m.area.Y {
		l = a.scrollY - 1
	}
	l = max(0, min(l, len(a.buf.Lines)-1))
	v := a.scrollX + (x-m.area.X+m.cw/2)/m.cw
	return Pos{l, runeCol(a.buf.Lines[l], max(0, v))}
}

type widthCache struct {
	buf               *Buffer
	version, lines, w int
}

func (a *App) maxCols() int {
	b, c := a.buf, &a.widest
	switch {
	case c.buf != b || c.lines != len(b.Lines):
		n := 0
		for _, l := range b.Lines {
			l := l
			_ = l
			if len(l) > n/tabW {
				n = max(n, visCol(l, len(l)))
			}
		}
		*c = widthCache{b, b.version, len(b.Lines), n}
	case c.version != b.version:
		l := b.Lines[b.Cur.L]
		c.w, c.version = max(c.w, visCol(l, len(l))), b.version
	}
	return c.w
}

func (a *App) scrollbar(r Rect, vertical bool, total, page, pos int, set func(int)) {
	if total <= page || page <= 0 {
		return
	}
	length := r.H
	if !vertical {
		length = r.W
	}
	th := max(a.dp(30), length*page/total)
	at := (length - th) * pos / (total - page)
	t := Rect{r.X, r.Y + at, r.W, th}
	if !vertical {
		t = Rect{r.X + at, r.Y, th, r.H}
	}
	alpha := 0.26
	if r.Has(a.mx, a.my) {
		alpha = 0.46
	}
	a.s.Round(t, min(t.W, t.H)/2, 0xFFFFFF, 0xFFFFFF, alpha, alpha*0.8)
	a.add(hit{r: r, down: func(x, y, _ int, _ bool) {
		start, from := y, pos
		if !vertical {
			start = x
		}
		if !t.Has(x, y) {
			from = max(0, min(total-page, (start-th/2-map2(vertical, r.Y, r.X))*(total-page)/max(1, length-th)))
			set(from)
		}
		a.drag = func(x, y int) {
			p := y
			if !vertical {
				p = x
			}
			set(max(0, min(total-page, from+(p-start)*(total-page)/max(1, length-th))))
		}
	}})
}

func map2(c bool, a, b int) int {
	if c {
		return a
	}
	return b
}

func (a *App) drawEditor(r Rect) {
	b := a.buf
	cw := max(1, a.p.TextWidth("M", fMono))
	lh := max(1, a.p.LineHeight(fMono)+a.dp(2))
	digits := max(3, len(itoa(len(b.Lines))))
	gw := digits*cw + a.dp(22)
	area := Rect{r.X + gw, r.Y + a.dp(8), r.W - gw - a.dp(16), r.H - a.dp(22)}
	m := edMetrics{area: area, cw: cw, lh: lh, rows: max(1, area.H/lh), cols: max(1, area.W/cw)}
	a.ed = m

	curV := visCol(b.Lines[b.Cur.L], b.Cur.C)
	if a.follow {
		if b.Cur.L < a.scrollY {
			a.scrollY = b.Cur.L
		} else if b.Cur.L >= a.scrollY+m.rows {
			a.scrollY = b.Cur.L - m.rows + 1
		}
		if curV < a.scrollX {
			a.scrollX = max(0, curV-8)
		} else if curV >= a.scrollX+m.cols {
			a.scrollX = curV - m.cols + 1
		}
		a.follow = false
	}
	maxW := a.maxCols() + 4
	a.scrollY = max(0, min(a.scrollY, len(b.Lines)-1))
	a.scrollX = max(0, min(a.scrollX, max(0, maxW-m.cols)))

	a.s.Round(Rect{r.X + gw - a.dp(9), r.Y + a.dp(10), 1, r.H - a.dp(20)}, 0, 0xFFFFFF, 0xFFFFFF, 0.10, 0.10)

	selA, selZ := b.Sel()
	in := a.hl.StateAt(b, a.scrollY)
	var kinds []Kind
	for row := 0; row < m.rows && a.scrollY+row < len(b.Lines); row++ {
		n := a.scrollY + row
		line := b.Lines[n]
		y := area.Y + row*lh
		if n == b.Cur.L && !b.HasSel() {
			a.s.Round(Rect{r.X + a.dp(6), y, r.W - a.dp(12), lh}, a.dp(6), 0x8FA8FF, 0x8FA8FF, 0.11, 0.11)
		}
		if b.HasSel() && n >= selA.L && n <= selZ.L {
			x0, x1 := 0, visCol(line, len(line))+1
			if n == selA.L {
				x0 = visCol(line, selA.C)
			}
			if n == selZ.L {
				x1 = visCol(line, selZ.C)
			}
			x0, x1 = max(0, x0-a.scrollX), min(m.cols+1, x1-a.scrollX)
			if x1 > x0 {
				a.s.Round(Rect{area.X + x0*cw, y, (x1 - x0) * cw, lh}, a.dp(3), 0x2F7BFF, 0x2F7BFF, 0.55, 0.55)
			}
		}
		num := itoa(n + 1)
		nc := Color(0x66749E)
		if n == b.Cur.L {
			nc = 0xCFDBFF
		}
		a.p.Text(r.X+gw-a.dp(15)-len(num)*cw, y+a.dp(1), num, fMono, nc)

		if cap(kinds) < len(line) {
			kinds = make([]Kind, len(line)*2)
		}
		kinds = kinds[:len(line)]
		in = lexLine(line, in, kinds, a.sigs)
		a.drawCode(line, kinds, area.X, y+a.dp(1), m)
	}
	// курсор
	if row := b.Cur.L - a.scrollY; (a.blink || a.drag != nil) && a.dlg == nil && row >= 0 && row < m.rows {
		if v := curV - a.scrollX; v >= 0 && v <= m.cols {
			a.s.Round(Rect{area.X + v*cw, area.Y + row*lh + 1, max(2, a.dp(2)), lh - 2}, 1, 0x7FE0FF, 0x7FE0FF, 1, 1)
		}
	}

	wheel := func(d int, horiz bool) {
		if horiz {
			a.scrollX = max(0, a.scrollX-d*6)
		} else {
			a.scrollY = max(0, a.scrollY-d*3)
		}
		a.comp = nil
	}
	a.add(hit{r: r, cursor: curText, wheel: wheel, menu: a.contextMenu, down: a.editorDown})
	a.scrollbar(Rect{r.X + r.W - a.dp(14), r.Y + a.dp(12), a.dp(8), r.H - a.dp(30)}, true,
		len(b.Lines)+m.rows-1, m.rows, a.scrollY, func(v int) { a.scrollY = v })
	a.scrollbar(Rect{area.X, r.Y + r.H - a.dp(13), area.W, a.dp(8)}, false,
		maxW, m.cols, a.scrollX, func(v int) { a.scrollX = v })
}

// drawCode выводит строку кусками одного цвета; только видимые колонки.
func (a *App) drawCode(line []rune, kinds []Kind, x, y int, m edMetrics) {
	var run []rune
	start, kind, v := 0, kText, 0
	flush := func() {
		if strings.TrimSpace(string(run)) != "" {
			a.p.Text(x+start*m.cw, y, string(run), fMono, kindColor[kind])
		}
		run = run[:0]
	}
	end := a.scrollX + m.cols
	for i, r := range line {
		i := i
		_ = i
		r := r
		_ = r
		w := 1
		if r == '\t' {
			w = tabW - v%tabW
		}
		for j := 0; j < w; j++ {
			if c := v + j; c >= a.scrollX && c < end {
				if len(run) == 0 || kinds[i] != kind {
					flush()
					start, kind = c-a.scrollX, kinds[i]
				}
				if r == '\t' {
					run = append(run, ' ')
				} else {
					run = append(run, r)
				}
			}
		}
		if v += w; v >= end {
			break
		}
	}
	flush()
}

func (a *App) editorDown(x, y, clicks int, shift bool) {
	b := a.buf
	a.status = ""
	p := a.posAt(x, y)
	switch {
	case x < a.ed.area.X-a.dp(8): // щелчок по номеру строки
		b.Move(Pos{p.L, 0}, false)
		b.Move(Pos{p.L + 1, 0}, true)
		if p.L == len(b.Lines)-1 {
			b.Move(Pos{p.L, 1 << 30}, true)
		}
	case clicks == 2:
		b.SelectWord(p)
		return
	case clicks > 2:
		b.Move(Pos{p.L, 0}, false)
		b.Move(Pos{p.L, len(b.Lines[p.L])}, true)
		return
	default:
		b.Move(p, shift)
	}
	a.drag = func(x, y int) {
		b.Move(a.posAt(x, y), true)
		a.follow = true
	}
}

func (a *App) contextMenu(x, y int) {
	p := a.posAt(x, y)
	b := a.buf
	if s, z := b.Sel(); !b.HasSel() || p.Less(s) || z.Less(p) {
		b.Move(p, false)
	}
	a.openMenu(-1, x, y, []menuItem{
		{text: "Отменить", key: "Ctrl+Z", fn: a.cmdUndo}, {text: "Повторить", key: "Ctrl+Y", fn: a.cmdRedo}, {},
		{text: "Вырезать", key: "Ctrl+X", fn: a.cmdCut}, {text: "Копировать", key: "Ctrl+C", fn: a.cmdCopy},
		{text: "Вставить", key: "Ctrl+V", fn: a.cmdPaste}, {text: "Удалить", key: "Del", fn: a.cmdDelete}, {},
		{text: "Выделить всё", key: "Ctrl+A", fn: a.cmdSelectAll},
	})
}

func (a *App) typeRune(r rune) {
	a.status = ""
	if r == '}' {
		a.buf.CloseBrace()
	} else {
		a.buf.Insert(string(r), true)
	}
	a.follow = true
	if a.comp != nil {
		if isWord(r) {
			a.startCompletion(false)
		} else {
			a.comp = nil
		}
	}
}

func (a *App) editorKey(vk int, ctrl, shift bool) {
	b := a.buf
	move := func(p Pos) { b.Move(p, shift); a.follow = true }
	vertical := func(d int) {
		v := visCol(b.Lines[b.Cur.L], b.Cur.C)
		l := max(0, min(b.Cur.L+d, len(b.Lines)-1))
		move(Pos{l, runeCol(b.Lines[l], v)})
	}
	if vk != kF3 && vk != kF4 {
		a.status = ""
	}
	switch vk {
	case kLeft:
		switch {
		case ctrl:
			move(b.WordLeft(b.Cur))
		case b.HasSel() && !shift:
			s, _ := b.Sel()
			move(s)
		default:
			move(b.Prev(b.Cur))
		}
	case kRight:
		switch {
		case ctrl:
			move(b.WordRight(b.Cur))
		case b.HasSel() && !shift:
			_, z := b.Sel()
			move(z)
		default:
			move(b.Next(b.Cur))
		}
	case kUp:
		if ctrl {
			a.scrollY--
		} else {
			vertical(-1)
		}
	case kDown:
		if ctrl {
			a.scrollY++
		} else {
			vertical(1)
		}
	case kPgUp:
		a.scrollY -= a.ed.rows
		vertical(-a.ed.rows)
	case kPgDn:
		a.scrollY += a.ed.rows
		vertical(a.ed.rows)
	case kHome:
		if ctrl {
			move(Pos{})
		} else {
			first := len([]rune(leadingWS(b.Lines[b.Cur.L])))
			if b.Cur.C == first {
				first = 0
			}
			move(Pos{b.Cur.L, first})
		}
	case kEnd:
		if ctrl {
			move(b.End())
		} else {
			move(Pos{b.Cur.L, len(b.Lines[b.Cur.L])})
		}
	case kEnter:
		b.NewLine()
		a.follow = true
	case kTab:
		s, z := b.Sel()
		if s.L != z.L || shift {
			b.Indent(shift)
		} else {
			b.Insert("\t", false)
		}
		a.follow = true
	case kBack:
		if !b.HasSel() {
			p := b.Prev(b.Cur)
			if ctrl {
				p = b.WordLeft(b.Cur)
			}
			b.Replace(p, b.Cur, "", false)
		} else {
			a.cmdDelete()
		}
		a.follow = true
		if a.comp != nil {
			a.startCompletion(false)
		}
	case kDelete:
		switch {
		case shift && b.HasSel():
			a.cmdCut()
		case b.HasSel():
			a.cmdDelete()
		default:
			p := b.Next(b.Cur)
			if ctrl {
				p = b.WordRight(b.Cur)
			}
			cur := b.Cur
			b.Replace(cur, p, "", false)
		}
		a.follow = true
	case kInsert:
		if ctrl {
			a.cmdCopy()
		} else if shift {
			a.cmdPaste()
		}
	case kF1:
		a.cmdHelp()
	case kF3:
		if shift {
			a.cmdFindPrev()
		} else {
			a.cmdFindNext()
		}
	case kF4:
		a.cmdFindPrev()
	case kF5:
		a.compile(false)
	case kF6:
		a.compile(true)
	case kSpace:
		if ctrl {
			a.startCompletion(true)
		}
	}
	if !ctrl {
		return
	}
	switch vk {
	case 'N':
		a.cmdNew()
	case 'O':
		a.cmdOpen()
	case 'S':
		if shift {
			a.cmdSaveAs()
		} else {
			a.cmdSave()
		}
	case 'W':
		a.cmdClose()
	case 'Z':
		if shift {
			a.cmdRedo()
		} else {
			a.cmdUndo()
		}
	case 'Y':
		a.cmdRedo()
	case 'X':
		a.cmdCut()
	case 'C':
		a.cmdCopy()
	case 'V':
		a.cmdPaste()
	case 'A':
		a.cmdSelectAll()
	case 'F':
		a.cmdFind()
	case 'H':
		a.cmdReplace()
	case 'G':
		a.cmdGoto()
	}
}

// ───── автодополнение и подсказка параметров ─────

type completion struct {
	items    []string
	sel, top int
	from     Pos
	r        Rect
}

const compRows = 9

func (a *App) startCompletion(explicit bool) {
	b := a.buf
	l := b.Lines[b.Cur.L]
	i := b.Cur.C
	for i > 0 && isWord(l[i-1]) {
		i--
	}
	prefix := strings.ToLower(string(l[i:b.Cur.C]))
	a.comp = nil
	if prefix == "" && !explicit {
		return
	}
	seen := map[string]bool{}
	var items []string
	local := map[string]bool{}
	add := func(w string) {
		if !seen[w] && strings.HasPrefix(strings.ToLower(w), prefix) {
			seen[w] = true
			items = append(items, w)
		}
	}
	for k := range a.sigs {
		k := k
		_ = k
		add(k)
	}
	for k := range keywords {
		k := k
		_ = k
		add(k)
	}
	for n, line := range b.Lines {
		n := n
		_ = n
		line := line
		_ = line
		s := 0
		for j := 0; j <= len(line); j++ {
			if j < len(line) && isWord(line[j]) {
				continue
			}
			if j-s > 1 && !(line[s] >= '0' && line[s] <= '9') && !(n == b.Cur.L && s == i) {
				local[string(line[s:j])] = true
				add(string(line[s:j]))
			}
			s = j + 1
		}
	}
	if len(items) == 0 {
		return
	}
	sort.Slice(items, func(x, y int) bool {
		if local[items[x]] != local[items[y]] {
			return local[items[x]]
		}
		return strings.ToLower(items[x]) < strings.ToLower(items[y])
	})
	a.comp = &completion{items: items, from: Pos{b.Cur.L, i}}
}

func (a *App) acceptCompletion() {
	c := a.comp
	a.buf.Replace(c.from, a.buf.Cur, c.items[c.sel], false)
	a.comp, a.follow = nil, true
}

func (a *App) completionKey(vk int) bool {
	c := a.comp
	switch vk {
	case kUp:
		c.sel--
	case kDown:
		c.sel++
	case kPgUp:
		c.sel -= compRows
	case kPgDn:
		c.sel += compRows
	case kEnter, kTab:
		a.acceptCompletion()
		return true
	case kEsc:
		a.comp = nil
		return true
	case kBack:
		return false
	case kLeft, kRight, kHome, kEnd, kDelete:
		a.comp = nil
		return false
	default:
		return false
	}
	c.sel = max(0, min(c.sel, len(c.items)-1))
	return true
}

func (a *App) caretXY() (int, int, bool) {
	m, b := a.ed, a.buf
	row := b.Cur.L - a.scrollY
	v := visCol(b.Lines[b.Cur.L], b.Cur.C) - a.scrollX
	return m.area.X + v*m.cw, m.area.Y + row*m.lh, row >= 0 && row < m.rows && v >= 0 && v <= m.cols
}

func (a *App) drawCompletion() {
	c := a.comp
	if c == nil || a.dlg != nil {
		return
	}
	x, y, ok := a.caretXY()
	if !ok {
		return
	}
	n := min(compRows, len(c.items))
	rowH := a.dp(24)
	w := a.dp(280)
	r := Rect{min(x, a.s.W-w-a.dp(10)), y + a.ed.lh + a.dp(4), w, n*rowH + a.dp(12)}
	if r.Y+r.H > a.s.H-a.dp(10) {
		r.Y = y - r.H - a.dp(4)
	}
	c.r = r
	c.top = max(0, min(c.top, len(c.items)-n))
	if c.sel < c.top {
		c.top = c.sel
	} else if c.sel >= c.top+n {
		c.top = c.sel - n + 1
	}
	a.floating(r, a.dp(14))
	a.add(hit{r: r, wheel: func(d int, _ bool) { c.sel = max(0, min(c.sel-d*3, len(c.items)-1)) }})
	for i := 0; i < n; i++ {
		idx := c.top + i
		ir := Rect{r.X + a.dp(6), r.Y + a.dp(6) + i*rowH, w - a.dp(12), rowH}
		if idx == c.sel {
			a.gloss(ir, rowH/2, 0x0A78FF, 0.95)
		}
		a.label(ir.Inset(a.dp(1)), "  "+c.items[idx], fMono, 0xFFFFFF, false)
		a.add(hit{r: ir, cursor: curHand, down: func(_, _, _ int, _ bool) { c.sel = idx; a.acceptCompletion() }})
	}
}

// paramHint находит вызов native вокруг курсора: имя и номер аргумента.
func (a *App) paramHint() (sig string, arg int) {
	b := a.buf
	l := b.Lines[b.Cur.L][:b.Cur.C]
	depth, quote := 0, false
	for i := len(l) - 1; i >= 0; i-- {
		switch c := l[i]; {
		case c == '"' && (i == 0 || l[i-1] != '\\'):
			quote = !quote
		case quote:
		case c == ')' || c == ']' || c == '}':
			depth++
		case (c == '[' || c == '{') && depth > 0:
			depth--
		case c == '(':
			if depth > 0 {
				depth--
				continue
			}
			j := i
			for j > 0 && isWord(l[j-1]) {
				j--
			}
			return a.sigs[string(l[j:i])], arg
		case c == ',' && depth == 0:
			arg++
		}
	}
	return "", 0
}

func (a *App) drawHint() {
	if a.dlg != nil || a.menu != nil || a.comp != nil || a.buf.HasSel() {
		return
	}
	sig, arg := a.paramHint()
	x, y, ok := a.caretXY()
	if sig == "" || !ok {
		return
	}
	open := strings.IndexByte(sig, '(')
	parts := strings.Split(sig[open+1:len(sig)-1], ",")
	text := sig
	current := ""
	if arg < len(parts) {
		current = strings.TrimSpace(parts[arg])
	}
	if current != "" {
		text += "   →  " + current
	}
	w := min(a.p.TextWidth(text, fSmall)+a.dp(24), a.s.W-a.dp(20))
	r := Rect{max(a.dp(10), min(x-a.dp(30), a.s.W-w-a.dp(10))), y - a.dp(34), w, a.dp(28)}
	a.floating(r, a.dp(14))
	a.label(r.Inset(a.dp(1)), "   "+text, fSmall, 0xEAF2FF, false)
}
