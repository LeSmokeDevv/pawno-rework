package main

import (
	"path/filepath"
	"strings"
)

func (a *App) drawList(r Rect) {
	head := a.dp(36)
	a.label(Rect{r.X + a.dp(14), r.Y + a.dp(2), r.W - a.dp(28), head}, "Функции", fBold, 0xFFFFFF, false)
	a.s.Round(Rect{r.X + a.dp(12), r.Y + head, r.W - a.dp(24), 1}, 0, 0xFFFFFF, 0xFFFFFF, 0.14, 0.14)
	rowH := a.p.LineHeight(fSmall) + a.dp(5)
	body := Rect{r.X + a.dp(6), r.Y + head + a.dp(5), r.W - a.dp(20), r.H - head - a.dp(14)}
	rows := max(1, body.H/rowH)
	a.listScroll = max(0, min(a.listScroll, len(a.funcs)-rows))
	a.add(hit{r: r, wheel: func(d int, _ bool) { a.listScroll -= d * 3 }})
	for i := 0; i < rows && a.listScroll+i < len(a.funcs); i++ {
		idx := a.listScroll + i
		f := a.funcs[idx]
		ir := Rect{body.X, body.Y + i*rowH, body.W, rowH}
		if f.Header {
			a.label(Rect{ir.X + a.dp(6), ir.Y, ir.W - a.dp(8), rowH}, strings.ToUpper(f.Name), fSmall, 0x7FD4FF, false)
			continue
		}
		if idx == a.listSel {
			a.gloss(ir, rowH/2, 0x0A78FF, 0.85)
		} else if a.hovered(ir) && a.dlg == nil && a.menu == nil {
			a.s.Round(ir, rowH/2, 0xFFFFFF, 0xFFFFFF, 0.13, 0.09)
		}
		a.label(Rect{ir.X + a.dp(14), ir.Y, ir.W - a.dp(18), rowH}, f.Name, fSmall, 0xE4EBFF, false)
		a.add(hit{r: ir, cursor: curHand, wheel: func(d int, _ bool) { a.listScroll -= d * 3 }, down: func(_, _, clicks int, _ bool) {
			a.listSel = idx
			a.status = f.Sig
			if clicks == 2 {
				a.buf.Insert(f.Name, false)
				a.follow = true
			}
		}})
	}
	a.scrollbar(Rect{r.X + r.W - a.dp(13), body.Y, a.dp(8), body.H}, true, len(a.funcs), rows, a.listScroll,
		func(v int) { a.listScroll = v })
}

var outColor = map[string]Color{"error": 0xFF7A85, "warning": 0xFFD866, "ok": 0x6BEB98, "info": 0x8FD3FF, "": 0xC3CEEC}

func (a *App) drawOutput(r Rect) {
	head := a.dp(32)
	a.label(Rect{r.X + a.dp(14), r.Y + a.dp(2), r.W - a.dp(100), head}, "Вывод компилятора PAWN", fBold, 0xFFFFFF, false)
	btn := func(x int, icon string, fn func()) {
		br := Rect{x, r.Y + a.dp(6), a.dp(24), a.dp(24)}
		al := 0.14
		if a.hovered(br) {
			al = 0.34
		}
		a.s.Round(br, a.dp(12), 0xFFFFFF, 0xFFFFFF, al, al)
		a.drawGlyph(icon, br.Inset(a.dp(5)))
		a.add(hit{r: br, cursor: curHand, down: func(_, _, _ int, _ bool) { fn() }})
	}
	a.add(hit{r: r, wheel: func(d int, _ bool) { a.outScroll -= d * 3 }})
	btn(r.X+r.W-a.dp(34), "close", func() { a.outShow = false })
	btn(r.X+r.W-a.dp(64), "copy", func() {
		var s []string
		for _, l := range a.out {
			l := l
			_ = l
			s = append(s, l.text)
		}
		a.p.ClipSet(strings.Join(s, "\r\n"))
		a.status = "Вывод скопирован"
	})
	rowH := a.p.LineHeight(fMono) + a.dp(2)
	body := Rect{r.X + a.dp(8), r.Y + head + a.dp(4), r.W - a.dp(24), r.H - head - a.dp(10)}
	rows := max(1, body.H/rowH)
	a.outScroll = max(0, min(a.outScroll, len(a.out)-rows))
	for i := 0; i < rows && a.outScroll+i < len(a.out); i++ {
		l := a.out[a.outScroll+i]
		ir := Rect{body.X, body.Y + i*rowH, body.W, rowH}
		if l.line > 0 {
			if a.hovered(ir) && a.dlg == nil {
				a.s.Round(ir, a.dp(6), 0xFFFFFF, 0xFFFFFF, 0.10, 0.10)
			}
			a.add(hit{r: ir, cursor: curHand, wheel: func(d int, _ bool) { a.outScroll -= d * 3 }, down: func(_, _, _ int, _ bool) { a.jumpTo(l) }})
		}
		a.label(Rect{ir.X + a.dp(6), ir.Y, ir.W - a.dp(8), rowH}, l.text, fMono, outColor[l.kind], false)
	}
	a.scrollbar(Rect{r.X + r.W - a.dp(13), body.Y, a.dp(8), body.H}, true, len(a.out), rows, a.outScroll,
		func(v int) { a.outScroll = v })
}

// jumpTo открывает строку из сообщения компилятора.
func (a *App) jumpTo(l outLine) {
	goLine := func() {
		a.buf.Move(Pos{l.line - 1, 0}, false)
		a.scrollY = max(0, a.buf.Cur.L-a.ed.rows/3)
		a.follow = true
		a.status = l.text
	}
	path := l.file
	if !filepath.IsAbs(path) && !(len(path) > 1 && path[1] == ':') {
		path = filepath.Join(a.srcDir(), path)
	}
	if a.file == "" || samePath(path, a.file) || !fileExists(path) {
		goLine()
		return
	}
	a.guard(func() {
		if a.load(path) {
			goLine()
		}
	})
}
