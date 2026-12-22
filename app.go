package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const appName = "PAWNO REWORK"
const appTitle = "PAWNO REWORK (by fade)"

type Font int

const (
	fUI Font = iota
	fBold
	fTitle
	fSmall
	fMono
)

const (
	curArrow = iota
	curText
	curHand
	curWE
	curNS
)

const (
	kBack, kTab, kEnter, kEsc, kSpace = 8, 9, 13, 27, 32
	kPgUp, kPgDn, kEnd, kHome         = 33, 34, 35, 36
	kLeft, kUp, kRight, kDown         = 37, 38, 39, 40
	kInsert, kDelete                  = 45, 46
	kF1, kF3, kF4, kF5, kF6           = 112, 114, 115, 116, 117
)

// Platform — всё, что зависит от ОС.
type Platform interface {
	TextWidth(s string, f Font) int
	LineHeight(f Font) int
	Text(x, y int, s string, f Font, c Color)
	Scale() float64
	SetEditorFont(name string, size int)
	Invalidate()
	SetCursor(c int)
	SetTitle(s string)
	ClipGet() string
	ClipSet(s string)
	FileDialog(save bool, dir, name string) (string, bool)
	FontDialog(name string, size int) (string, int, bool)
	Associated() bool
	Associate(on bool) error
	Launch(exe, params, dir string) error
	Post(func())
	Quit()
}

type hit struct {
	r      Rect
	cursor int
	down   func(x, y, clicks int, shift bool)
	menu   func(x, y int) // правая кнопка
	wheel  func(d int, horiz bool)
}

type App struct {
	p       Platform
	s       *Surface
	set     Settings
	setPath string
	dir     string // папка программы

	buf     *Buffer
	hl      Highlighter
	file    string
	enc     Encoding
	scrollX int
	scrollY int
	follow  bool // прокрутить к курсору при следующей отрисовке

	funcs      []Func
	sigs       map[string]string
	funcDir    string
	listScroll int
	listSel    int

	out       []outLine
	outShow   bool
	outScroll int
	compiling bool
	status    string

	hits   []hit
	hover  int
	mx, my int
	drag   func(x, y int)
	menu   *popup
	dlg    *Dialog
	comp   *completion

	cacheKey string
	cacheOut []outLine
	blink  bool
	search SearchOpts
	found  bool

	widest widthCache
	dim    []uint32 // размытый фон под открытым диалогом
	dimFor *Dialog

	bg    []uint32
	bgKey [6]int
	ed    edMetrics
	icon  image.Image
}

type outLine struct {
	text, kind, file string
	line             int
}

//go:embed assets/icon.png
var iconPNG []byte

func NewApp(p Platform, s *Surface, dir, setPath string) *App {
	a := &App{p: p, s: s, dir: dir, setPath: setPath, hover: -1, listSel: -1, blink: true}
	a.set = loadSettings(setPath)
	a.icon, _ = png.Decode(bytes.NewReader(iconPNG))
	a.search.FromCursor = true
	a.buf, a.enc = NewBuffer(""), defaultEncoding()
	return a
}

// Start вызывается, когда окно и шрифты готовы.
func (a *App) Start(open string) {
	a.p.SetEditorFont(a.set.FontName, a.set.FontSize)
	a.newDocument()
	if open != "" {
		a.load(open)
	}
	a.reloadFuncs()
	a.refresh()
}

func (a *App) dp(v int) int { return int(float64(v)*a.p.Scale() + 0.5) }

func (a *App) refresh() {
	name := "new.pwn"
	if a.file != "" {
		name = filepath.Base(a.file)
	}
	if a.buf.Modified() {
		name = "*" + name
	}
	a.p.SetTitle(name + " — " + appTitle)
	a.p.Invalidate()
}

func (a *App) compilerDir() string { return unpackCompiler() }

func (a *App) srcDir() string {
	if a.file != "" {
		return filepath.Dir(a.file)
	}
	return ""
}

func (a *App) reloadFuncs() {
	a.funcDir = a.srcDir()
	a.funcs, a.sigs = loadNatives(includeDirs(a.funcDir, filepath.Join(a.compilerDir(), "include")))
	a.listScroll, a.listSel = 0, -1
}

func (a *App) saveSettings() { _ = a.set.Save(a.setPath) }

// ───── отрисовка ─────

func (a *App) add(h hit) { a.hits = append(a.hits, h) }

func (a *App) hovered(r Rect) bool { return r.Has(a.mx, a.my) }

func (a *App) textFit(s string, f Font, w int) string {
	if a.p.TextWidth(s, f) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && a.p.TextWidth(string(r)+"…", f) > w {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

func (a *App) label(r Rect, s string, f Font, c Color, center bool) {
	s = a.tr(s)
	s = a.textFit(s, f, r.W)
	x := r.X
	if center {
		x += (r.W - a.p.TextWidth(s, f)) / 2
	}
	a.p.Text(x, r.Y+(r.H-a.p.LineHeight(f))/2, s, f, c)
}

// gloss — глянцевая «капсула» в стиле iOS.
func (a *App) gloss(r Rect, rad int, c Color, alpha float64) {
	a.s.Round(r, min(rad, a.dp(5)), c, c, alpha, alpha)
}

type layout struct {
	head, bar, edit, list, out, status, splitV, splitH Rect
}

func (a *App) layout() layout {
	W, H, m := a.s.W, a.s.H, a.dp(10)
	var l layout
	l.head = Rect{m, m, W - 2*m, a.dp(40)}
	l.bar = Rect{m, l.head.Y + l.head.H + m*8/10, W - 2*m, a.dp(52)}
	l.status = Rect{m, H - a.dp(28), W - 2*m, a.dp(24)}
	top := l.bar.Y + l.bar.H + m
	bottom := l.status.Y - a.dp(4)
	listW := 0
	if a.set.ShowFuncList {
		listW = max(a.dp(150), min(a.dp(a.set.ListWidth), W/2))
		l.list = Rect{W - m - listW, top, listW, bottom - top}
		l.splitV = Rect{l.list.X - m, top, m, l.list.H}
		listW += m
	}
	edW := W - 2*m - listW
	edH := bottom - top
	if a.outShow {
		oh := max(a.dp(80), min(a.dp(a.set.OutHeight), edH*2/3))
		edH -= oh + m
		l.out = Rect{m, top + edH + m, edW, oh}
		l.splitH = Rect{m, top + edH, edW, m}
	}
	l.edit = Rect{m, top, edW, edH}
	return l
}

func (a *App) background(l layout) {
	key := [6]int{a.s.W, a.s.H, l.list.W, l.out.H, int(a.p.Scale() * 100), 0}
	a.s.sync()
	if a.bgKey == key && len(a.bg) == len(a.s.Pix) {
		copy(a.s.Pix, a.bg)
		return
	}
	s, rad := a.s, a.dp(6)
	s.Round(Rect{0, 0, s.W, s.H}, 0, 0x0E0E0E, 0x0E0E0E, 1, 1)
	s.Glass(l.head, rad, 0x9FB4FF, 0.13)
	s.Glass(l.bar, rad, 0x9FB4FF, 0.13)
	s.Glass(l.edit, rad, 0x070B1E, 0.76)
	if l.list.W > 0 {
		s.Glass(l.list, rad, 0x0D1433, 0.60)
	}
	if l.out.H > 0 {
		s.Glass(l.out, rad, 0x070B1E, 0.72)
	}
	a.bg = append(a.bg[:0], s.Pix...)
	a.bgKey = key
}

func (a *App) Draw() {
	if a.s.W < 100 || a.s.H < 100 {
		return
	}
	a.hits = a.hits[:0]
	l := a.layout()
	// пока открыт диалог, то, что под ним, берётся из готового размытого снимка
	if d := a.dlg; d != nil && !d.Low && a.menu == nil && a.dimFor == d && len(a.dim) == len(a.s.Pix) {
		a.s.sync()
		copy(a.s.Pix, a.dim)
		a.drawDialog(d)
		return
	}
	a.background(l)
	a.drawHeader(l.head)
	a.drawToolbar(l.bar)
	a.drawEditor(l.edit)
	if a.set.ShowFuncList {
		a.drawList(l.list)
		a.add(hit{r: l.splitV, cursor: curWE, down: func(x, _, _ int, _ bool) {
			start, w := x, l.list.W
			a.drag = func(x, _ int) { a.set.ListWidth = int(float64(w+start-x) / a.p.Scale()) }
		}})
	}
	if a.outShow {
		a.drawOutput(l.out)
		a.add(hit{r: l.splitH, cursor: curNS, down: func(_, y, _ int, _ bool) {
			start, h := y, l.out.H
			a.drag = func(_, y int) { a.set.OutHeight = int(float64(h+start-y) / a.p.Scale()) }
		}})
	}
	a.drawStatus(l.status)
	a.drawHint()
	a.drawCompletion()
	if a.dlg != nil {
		a.hits = a.hits[:0]
		if d := a.dlg; !d.Low {
			a.s.Blur(Rect{0, 0, a.s.W, a.s.H}, a.dp(5))
			a.s.Round(Rect{0, 0, a.s.W, a.s.H}, 0, 0x02040F, 0x02040F, 0.40, 0.40)
			a.dim, a.dimFor = append(a.dim[:0], a.s.Pix...), d
		}
		a.drawDialog(a.dlg)
	}
	if a.menu != nil {
		a.drawPopup()
	}
}

func (a *App) drawIcon(r Rect) {
	if a.icon == nil {
		return
	}
	a.s.sync()
	b := a.icon.Bounds()
	for y := 0; y < r.H; y++ {
		for x := 0; x < r.W; x++ {
			var cr, cg, cb, ca, n uint32
			for sy := y * b.Dy() / r.H; sy < (y+1)*b.Dy()/r.H; sy += 2 {
				for sx := x * b.Dx() / r.W; sx < (x+1)*b.Dx()/r.W; sx += 2 {
					pr, pg, pb, pa := a.icon.At(sx, sy).RGBA()
					cr, cg, cb, ca, n = cr+pr>>8, cg+pg>>8, cb+pb>>8, ca+pa>>8, n+1
				}
			}
			if n == 0 || ca == 0 {
				continue
			}
			c := min(255, cr*255/ca)<<16 | min(255, cg*255/ca)<<8 | min(255, cb*255/ca)
			a.s.put(r.X+x, r.Y+y, c, float64(ca/n)/255)
		}
	}
}

func (a *App) drawHeader(r Rect) {
	ic := a.dp(28)
	a.drawIcon(Rect{r.X + a.dp(10), r.Y + (r.H-ic)/2, ic, ic})
	x := r.X + a.dp(48)
	for i, m := range a.menus() {
		i := i
		_ = i
		m := m
		_ = m
		w := a.p.TextWidth(m.title, fUI) + a.dp(24)
		br := Rect{x, r.Y + a.dp(6), w, r.H - a.dp(12)}
		open := a.menu != nil && a.menu.bar == i
		if open || a.hovered(br) && a.dlg == nil {
			a.s.Round(br, br.H/2, 0xFFFFFF, 0xFFFFFF, 0.20, 0.12)
		}
		a.label(br, m.title, fUI, 0xF2F5FF, true)
		i, items := i, m.items
		a.add(hit{r: br, down: func(_, _, _ int, _ bool) { a.openMenu(i, br.X, br.Y+br.H+a.dp(6), items) }})
		x += w + a.dp(2)
	}
	title := appName
	tw := a.p.TextWidth(title, fTitle)
	by := "by fade"
	bw := a.p.TextWidth(by, fSmall)
	rx := r.X + r.W - a.dp(16) - tw - bw - a.dp(10)
	if rx > x+a.dp(10) {
		a.label(Rect{rx, r.Y, tw, r.H}, title, fTitle, 0xFFFFFF, false)
		a.label(Rect{rx + tw + a.dp(10), r.Y + a.dp(1), bw, r.H}, by, fSmall, 0x9BE1FF, false)
	}
}

type tool struct {
	icon, text, hint string
	color            Color
	alpha            float64
	fn               func()
}

func (a *App) tools() []tool {
	g := func(icon, hint string, fn func()) tool { return tool{icon, "", hint, 0xAFC0FF, 0.16, fn} }
	run := "Компиляция"
	if a.compiling {
		run = "Подождите…"
	}
	return []tool{
		g("new", "Новый (Ctrl+N)", a.cmdNew), g("open", "Открыть (Ctrl+O)", a.cmdOpen), g("save", "Сохранить (Ctrl+S)", a.cmdSave), {},
		g("find", "Найти (Ctrl+F)", a.cmdFind), g("down", "Найти далее (F3)", a.cmdFindNext), g("up", "Найти ранее (F4)", a.cmdFindPrev), g("replace", "Заменить (Ctrl+H)", a.cmdReplace), {},
		{"build", run, "Компиляция (F5)", 0x0A78FF, 0.95, func() { a.compile(false) }},
		{"play", "Запуск", "Компиляция и запуск (F6)", 0x23B85A, 0.90, func() { a.compile(true) }}, {},
		g("help", "Справка (F1)", a.cmdHelp),
	}
}

func (a *App) drawToolbar(r Rect) {
	x, h := r.X+a.dp(10), a.dp(36)
	y := r.Y + (r.H-h)/2
	hint := ""
	for _, t := range a.tools() {
		t := t
		_ = t
		if t.icon == "" {
			a.s.Round(Rect{x + a.dp(3), y + a.dp(6), max(1, a.dp(1)), h - a.dp(12)}, 0, 0xFFFFFF, 0xFFFFFF, 0.22, 0.10)
			x += a.dp(13)
			continue
		}
		w := a.dp(40)
		if t.text != "" {
			w = a.p.TextWidth(t.text, fBold) + a.dp(50)
		}
		br := Rect{x, y, w, h}
		alpha := t.alpha
		if a.hovered(br) && a.dlg == nil && a.menu == nil {
			alpha = min(1, alpha+0.14)
			hint = t.hint
		}
		a.gloss(br, h/2, t.color, alpha)
		ix := br.X + a.dp(10)
		a.drawGlyph(t.icon, Rect{ix, br.Y + a.dp(8), a.dp(20), a.dp(20)})
		if t.text != "" {
			a.label(Rect{ix + a.dp(26), br.Y, w - a.dp(36), h}, t.text, fBold, 0xFFFFFF, false)
		}
		fn := t.fn
		a.add(hit{r: br, cursor: curHand, down: func(_, _, _ int, _ bool) { fn() }})
		x += w + a.dp(6)
	}
	if hint != "" && x+a.p.TextWidth(hint, fSmall)+a.dp(20) < r.X+r.W {
		a.label(Rect{x + a.dp(8), r.Y, r.X + r.W - x - a.dp(16), r.H}, hint, fSmall, 0xD5E0FF, false)
	}
}

// drawGlyph рисует значок на сетке 20×20.
func (a *App) drawGlyph(name string, r Rect) {
	k := float64(r.W) / 20
	ln := func(x0, y0, x1, y1 float64) {
		a.s.Line(float64(r.X)+x0*k, float64(r.Y)+y0*k, float64(r.X)+x1*k, float64(r.Y)+y1*k, 1.8*k, 0xFFFFFF, 0.96)
	}
	path := func(p ...float64) {
		for i := 0; i+3 < len(p); i += 2 {
			ln(p[i], p[i+1], p[i+2], p[i+3])
		}
	}
	switch name {
	case "new":
		path(5, 2, 12, 2, 16, 6, 16, 18, 5, 18, 5, 2)
		path(12, 2, 12, 6, 16, 6)
		ln(10.5, 9, 10.5, 15)
		ln(7.5, 12, 13.5, 12)
	case "open":
		path(2, 16, 2, 4, 8, 4, 10, 6, 17, 6, 17, 9)
		path(2, 16, 5, 9, 19, 9, 16, 16, 2, 16)
	case "save":
		path(3, 3, 14, 3, 17, 6, 17, 17, 3, 17, 3, 3)
		path(6, 3, 6, 7, 13, 7, 13, 3)
		path(6, 17, 6, 11, 14, 11, 14, 17)
	case "find", "down", "up", "replace":
		if name == "replace" {
			path(3, 7, 15, 7, 12, 4)
			path(17, 13, 5, 13, 8, 16)
			return
		}
		cx, cy := 8.5, 8.5
		path(cx-5, cy-2, cx-2, cy-5, cx+2, cy-5, cx+5, cy-2, cx+5, cy+2, cx+2, cy+5, cx-2, cy+5, cx-5, cy+2, cx-5, cy-2)
		ln(12.5, 12.5, 17, 17)
		if name == "down" {
			path(6.5, 7.5, 8.5, 10, 10.5, 7.5)
		} else if name == "up" {
			path(6.5, 9.5, 8.5, 7, 10.5, 9.5)
		}
	case "build":
		path(11, 1.5, 4, 11, 10, 11, 9, 18.5, 16, 9, 10, 9, 11, 1.5)
	case "play":
		for y := 4.0; y <= 16; y += 1 {
			d := y - 10
			if d < 0 {
				d = -d
			}
			ln(6, y, 16-d*1.6, y)
		}
	case "help":
		path(6, 7, 7, 4, 10, 3, 13, 4, 14, 7, 13, 9, 10, 11, 10, 13)
		ln(10, 17, 10, 17.2)
	case "close":
		ln(5, 5, 15, 15)
		ln(15, 5, 5, 15)
	case "check":
		path(4, 10, 8, 14, 16, 5)
	case "copy":
		path(7, 7, 17, 7, 17, 17, 7, 17, 7, 7)
		path(3, 13, 3, 3, 13, 3)
	}
}

func (a *App) drawStatus(r Rect) {
	b := a.buf
	enc := "CP1251"
	if a.enc.UTF8 {
		enc = "UTF-8"
	}
	right := "Стр " + itoa(b.Cur.L+1) + " : " + itoa(b.Cur.C+1) + "   " + enc + "   строк: " + itoa(len(b.Lines))
	w := a.p.TextWidth(right, fSmall)
	a.label(Rect{r.X + r.W - w - a.dp(8), r.Y, w, r.H}, right, fSmall, 0xD5E0FF, false)
	left := a.status
	if left == "" {
		left = a.file
	}
	a.label(Rect{r.X + a.dp(8), r.Y, r.W - w - a.dp(40), r.H}, left, fSmall, 0xD5E0FF, false)
}

// ───── события ─────

func (a *App) find(x, y int) int {
	for i := len(a.hits) - 1; i >= 0; i-- {
		if a.hits[i].r.Has(x, y) {
			return i
		}
	}
	return -1
}

func (a *App) MouseDown(x, y, button, clicks int, shift bool) {
	a.mx, a.my, a.blink = x, y, true
	i := a.find(x, y)
	if a.comp != nil && (i < 0 || !a.comp.r.Has(x, y)) {
		a.comp = nil
	}
	if i >= 0 {
		h := a.hits[i]
		if button == 1 {
			if h.menu != nil {
				h.menu(x, y)
			} else if a.menu != nil {
				a.menu = nil
			}
		} else if h.down != nil {
			h.down(x, y, clicks, shift)
		}
	}
	a.refresh()
}

func (a *App) MouseMove(x, y int) {
	a.mx, a.my = x, y
	if a.drag != nil {
		a.drag(x, y)
		a.refresh()
		return
	}
	i := a.find(x, y)
	c := curArrow
	if i >= 0 {
		c = a.hits[i].cursor
	}
	a.p.SetCursor(c)
	if a.menu != nil {
		a.menu.hover(x, y)
		a.p.Invalidate()
	} else if i != a.hover {
		a.hover = i
		a.p.Invalidate()
	}
}

func (a *App) MouseUp() {
	if a.drag != nil {
		a.drag = nil
		a.p.Invalidate()
	}
}

// Wheel: d > 0 — вверх/влево, в «щелчках».
func (a *App) Wheel(x, y, d int, horiz bool) {
	for i := len(a.hits) - 1; i >= 0; i-- {
		if h := a.hits[i]; h.wheel != nil && h.r.Has(x, y) {
			h.wheel(d, horiz)
			a.p.Invalidate()
			return
		}
	}
}

func (a *App) Tick() {
	a.blink = !a.blink
	a.p.Invalidate()
}

func (a *App) Key(vk int, ctrl, shift bool) {
	a.blink = true
	switch {
	case a.menu != nil:
		a.menuKey(vk)
	case a.dlg != nil:
		a.dialogKey(vk, ctrl, shift)
	case a.comp != nil && a.completionKey(vk):
	default:
		a.editorKey(vk, ctrl, shift)
	}
	a.refresh()
}

func (a *App) Char(r rune) {
	if r < 32 || r == 127 || r == utf8.RuneError || a.menu != nil {
		return
	}
	a.blink = true
	if a.dlg != nil {
		a.dlg.char(r)
	} else {
		a.typeRune(r)
	}
	a.refresh()
}

// CloseRequest вызывается при закрытии окна.
func (a *App) CloseRequest() {
	a.menu, a.comp = nil, nil
	a.dlg = nil
	a.guard(func() {
		a.saveSettings()
		a.p.Quit()
	})
	a.refresh()
}

func (a *App) Drop(path string) {
	if a.dlg == nil {
		a.guard(func() { a.load(path) })
		a.refresh()
	}
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func samePath(x, y string) bool {
	return strings.EqualFold(filepath.Clean(x), filepath.Clean(y))
}
