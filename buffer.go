package main

import (
	"strings"
	"unicode"
)

type Pos struct{ L, C int }

func (a Pos) Less(b Pos) bool { return a.L < b.L || (a.L == b.L && a.C < b.C) }

type edit struct {
	start          Pos
	removed, added string
	before, anchor Pos
	id             int
	typing         bool
}

// Buffer — текст построчно, с курсором, выделением и отменой.
type Buffer struct {
	Lines         [][]rune
	Cur, Anchor   Pos
	undo, redo    []edit
	seq, saved    int
	dirtyFrom     int // с какой строки пересчитать подсветку
	version       int
	breakGrouping bool
}

const maxUndo = 2000

func NewBuffer(text string) *Buffer {
	b := &Buffer{}
	b.Lines = splitLines(text)
	return b
}

func splitLines(s string) [][]rune {
	parts := strings.Split(s, "\n")
	out := make([][]rune, len(parts))
	for i, p := range parts {
		i := i
		_ = i
		p := p
		_ = p
		out[i] = []rune(p)
	}
	return out
}

func (b *Buffer) Text() string { return b.Range(Pos{}, b.End()) }
func (b *Buffer) End() Pos     { n := len(b.Lines) - 1; return Pos{n, len(b.Lines[n])} }

func (b *Buffer) Clamp(p Pos) Pos {
	p.L = max(0, min(p.L, len(b.Lines)-1))
	p.C = max(0, min(p.C, len(b.Lines[p.L])))
	return p
}

func (b *Buffer) Range(a, z Pos) string {
	if a.L == z.L {
		return string(b.Lines[a.L][a.C:z.C])
	}
	var s strings.Builder
	s.WriteString(string(b.Lines[a.L][a.C:]))
	for i := a.L + 1; i < z.L; i++ {
		s.WriteByte('\n')
		s.WriteString(string(b.Lines[i]))
	}
	s.WriteByte('\n')
	s.WriteString(string(b.Lines[z.L][:z.C]))
	return s.String()
}

// splice заменяет [a,z) на text и возвращает конец вставки.
func (b *Buffer) splice(a, z Pos, text string) Pos {
	ins := splitLines(text)
	head := b.Lines[a.L][:a.C]
	tail := append([]rune(nil), b.Lines[z.L][z.C:]...)
	last := len(ins) - 1
	end := Pos{a.L + last, len(ins[last])}
	if last == 0 {
		end.C += a.C
	}
	ins[0] = append(append([]rune(nil), head...), ins[0]...)
	ins[last] = append(ins[last], tail...)
	if len(ins) == z.L-a.L+1 {
		copy(b.Lines[a.L:], ins)
	} else {
		rest := append(ins, b.Lines[z.L+1:]...)
		b.Lines = append(b.Lines[:a.L], rest...)
	}
	b.dirtyFrom = min(b.dirtyFrom, a.L)
	b.version++
	return end
}

// Replace — единственная точка изменения текста (с записью в отмену).
func (b *Buffer) Replace(a, z Pos, text string, typing bool) Pos {
	if z.Less(a) {
		a, z = z, a
	}
	removed := b.Range(a, z)
	if removed == "" && text == "" {
		return a
	}
	before, anchor := b.Cur, b.Anchor
	end := b.splice(a, z, text)
	b.Cur, b.Anchor = end, end
	b.redo = b.redo[:0]
	// слитный набор объединяется в один шаг отмены
	if n := len(b.undo); typing && !b.breakGrouping && n > 0 && removed == "" {
		p := &b.undo[n-1]
		if p.typing && p.removed == "" && p.id != b.saved && !strings.Contains(text, "\n") &&
			p.start.L == a.L && p.start.C+len([]rune(p.added)) == a.C && text != " " {
			p.added += text
			return end
		}
	}
	b.breakGrouping = false
	b.seq++
	b.undo = append(b.undo, edit{a, removed, text, before, anchor, b.seq, typing})
	if len(b.undo) > maxUndo {
		b.undo = b.undo[len(b.undo)-maxUndo:]
	}
	return end
}

func endOf(a Pos, s string) Pos {
	ins := splitLines(s)
	n := len(ins) - 1
	if n == 0 {
		return Pos{a.L, a.C + len(ins[0])}
	}
	return Pos{a.L + n, len(ins[n])}
}

func (b *Buffer) Undo() bool {
	n := len(b.undo)
	if n == 0 {
		return false
	}
	e := b.undo[n-1]
	b.undo = b.undo[:n-1]
	b.splice(e.start, endOf(e.start, e.added), e.removed)
	b.Cur, b.Anchor = e.before, e.anchor
	b.redo = append(b.redo, e)
	b.breakGrouping = true
	return true
}

func (b *Buffer) Redo() bool {
	n := len(b.redo)
	if n == 0 {
		return false
	}
	e := b.redo[n-1]
	b.redo = b.redo[:n-1]
	end := b.splice(e.start, endOf(e.start, e.removed), e.added)
	b.Cur, b.Anchor = end, end
	b.undo = append(b.undo, e)
	b.breakGrouping = true
	return true
}

func (b *Buffer) state() int {
	if n := len(b.undo); n > 0 {
		return b.undo[n-1].id
	}
	return 0
}
func (b *Buffer) Modified() bool { return b.state() != b.saved }
func (b *Buffer) MarkSaved()     { b.saved = b.state() }

func (b *Buffer) HasSel() bool { return b.Cur != b.Anchor }
func (b *Buffer) Sel() (Pos, Pos) {
	if b.Cur.Less(b.Anchor) {
		return b.Cur, b.Anchor
	}
	return b.Anchor, b.Cur
}
func (b *Buffer) SelText() string { a, z := b.Sel(); return b.Range(a, z) }

func (b *Buffer) Move(p Pos, extend bool) {
	b.Cur = b.Clamp(p)
	if !extend {
		b.Anchor = b.Cur
	}
	b.breakGrouping = true
}

func (b *Buffer) Insert(s string, typing bool) {
	a, z := b.Sel()
	b.Replace(a, z, s, typing)
}

func (b *Buffer) Prev(p Pos) Pos {
	if p.C > 0 {
		return Pos{p.L, p.C - 1}
	}
	if p.L > 0 {
		return Pos{p.L - 1, len(b.Lines[p.L-1])}
	}
	return p
}

func (b *Buffer) Next(p Pos) Pos {
	if p.C < len(b.Lines[p.L]) {
		return Pos{p.L, p.C + 1}
	}
	if p.L < len(b.Lines)-1 {
		return Pos{p.L + 1, 0}
	}
	return p
}

func isWord(r rune) bool { return r == '_' || r == '@' || unicode.IsLetter(r) || unicode.IsDigit(r) }

func (b *Buffer) WordLeft(p Pos) Pos {
	if p.C == 0 {
		return b.Prev(p)
	}
	l := b.Lines[p.L]
	i := p.C
	for i > 0 && !isWord(l[i-1]) {
		i--
	}
	for i > 0 && isWord(l[i-1]) {
		i--
	}
	return Pos{p.L, i}
}

func (b *Buffer) WordRight(p Pos) Pos {
	l := b.Lines[p.L]
	if p.C >= len(l) {
		return b.Next(p)
	}
	i := p.C
	for i < len(l) && isWord(l[i]) {
		i++
	}
	for i < len(l) && !isWord(l[i]) {
		i++
	}
	return Pos{p.L, i}
}

func (b *Buffer) SelectWord(p Pos) {
	l := b.Lines[p.L]
	i, j := p.C, p.C
	for i > 0 && isWord(l[i-1]) {
		i--
	}
	for j < len(l) && isWord(l[j]) {
		j++
	}
	b.Anchor, b.Cur = Pos{p.L, i}, Pos{p.L, j}
}

func leadingWS(l []rune) string {
	i := 0
	for i < len(l) && (l[i] == ' ' || l[i] == '\t') {
		i++
	}
	return string(l[:i])
}

// NewLine — перенос с сохранением отступа (и +1 после «{»).
func (b *Buffer) NewLine() {
	a, _ := b.Sel()
	head := b.Lines[a.L][:a.C]
	ind := leadingWS(head)
	if strings.HasSuffix(strings.TrimRight(string(head), " \t"), "{") {
		ind += "\t"
	}
	b.Insert("\n"+ind, false)
}

// CloseBrace — «}» на пустой строке убирает один уровень отступа.
func (b *Buffer) CloseBrace() {
	if !b.HasSel() {
		p := b.Cur
		head := string(b.Lines[p.L][:p.C])
		if head != "" && strings.TrimSpace(head) == "" && strings.HasSuffix(head, "\t") {
			b.Replace(Pos{p.L, p.C - 1}, p, "}", false)
			return
		}
	}
	b.Insert("}", true)
}

// Indent сдвигает выделенные строки (Tab / Shift+Tab).
func (b *Buffer) Indent(out bool) {
	a, z := b.Sel()
	last := z.L
	if z.C == 0 && z.L > a.L {
		last--
	}
	lines := make([]string, 0, last-a.L+1)
	for i := a.L; i <= last; i++ {
		s := string(b.Lines[i])
		if out {
			if strings.HasPrefix(s, "\t") {
				s = s[1:]
			} else {
				for n := 0; n < 4 && strings.HasPrefix(s, " "); n++ {
					s = s[1:]
				}
			}
		} else if s != "" {
			s = "\t" + s
		}
		lines = append(lines, s)
	}
	b.Replace(Pos{a.L, 0}, Pos{last, len(b.Lines[last])}, strings.Join(lines, "\n"), false)
	b.Anchor, b.Cur = Pos{a.L, 0}, Pos{last, len(b.Lines[last])}
}
