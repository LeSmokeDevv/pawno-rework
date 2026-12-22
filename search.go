package main

import (
	"regexp"
	"unicode"
)

type SearchOpts struct {
	Pattern, Replace                             string
	Case, Word, FromCursor, SelOnly, Regex, Back bool
}

type matcher struct {
	o  SearchOpts
	re *regexp.Regexp
}

func newMatcher(o SearchOpts) (*matcher, error) {
	m := &matcher{o: o}
	if o.Regex {
		p := o.Pattern
		if !o.Case {
			p = "(?i)" + p
		}
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, err
		}
		m.re = re
	}
	return m, nil
}

// inLine возвращает все совпадения в строке (в рунах).
func (m *matcher) inLine(l []rune) (out [][2]int) {
	add := func(a, z int) {
		if z <= a {
			return
		}
		if m.o.Word && ((a > 0 && isWord(l[a-1])) || (z < len(l) && isWord(l[z]))) {
			return
		}
		out = append(out, [2]int{a, z})
	}
	if m.re != nil {
		s := string(l)
		at, ri := 0, 0
		for _, ix := range m.re.FindAllStringIndex(s, -1) {
			ix := ix
			_ = ix
			ri += len([]rune(s[at:ix[0]]))
			n := len([]rune(s[ix[0]:ix[1]]))
			add(ri, ri+n)
			ri += n
			at = ix[1]
		}
		return
	}
	p := []rune(m.o.Pattern)
	if len(p) == 0 {
		return
	}
	if !m.o.Case {
		for i := range p {
			i := i
			_ = i
			p[i] = unicode.ToLower(p[i])
		}
	}
next:
	for i := 0; i+len(p) <= len(l); i++ {
		for j, r := range p {
			j := j
			_ = j
			r := r
			_ = r
			c := l[i+j]
			if !m.o.Case {
				c = unicode.ToLower(c)
			}
			if c != r {
				continue next
			}
		}
		add(i, i+len(p))
	}
	return
}

// Find ищет от позиции from внутри [lo,hi) по направлению из настроек.
func (m *matcher) Find(b *Buffer, from, lo, hi Pos) (a, z Pos, ok bool) {
	if !m.o.Back {
		for L := from.L; L <= hi.L && L < len(b.Lines); L++ {
			for _, x := range m.inLine(b.Lines[L]) {
				x := x
				_ = x
				a, z = Pos{L, x[0]}, Pos{L, x[1]}
				if !a.Less(from) && !hi.Less(z) {
					return a, z, true
				}
			}
		}
	} else {
		for L := from.L; L >= lo.L && L >= 0; L-- {
			all := m.inLine(b.Lines[L])
			for i := len(all) - 1; i >= 0; i-- {
				a, z = Pos{L, all[i][0]}, Pos{L, all[i][1]}
				if !from.Less(z) && !a.Less(lo) {
					return a, z, true
				}
			}
		}
	}
	return Pos{}, Pos{}, false
}

// Expand — текст замены для найденного фрагмента ($1 в режиме regex).
func (m *matcher) Expand(found string) string {
	if m.re == nil {
		return m.o.Replace
	}
	ix := m.re.FindStringSubmatchIndex(found)
	if ix == nil {
		return m.o.Replace
	}
	return string(m.re.ExpandString(nil, m.o.Replace, found, ix))
}
