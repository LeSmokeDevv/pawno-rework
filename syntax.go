package main

import "strings"

type Kind uint8

const (
	kText Kind = iota
	kComment
	kString
	kKeyword
	kDirective
	kNumber
	kCallback
	kNative
)

var keywords = map[string]bool{}

func init() {
	for _, k := range strings.Fields("public stock static forward native new const enum if else while for do " +
		"return switch case default break continue sizeof tagof true false goto operator state assert char sleep exit") {
		keywords[k] = true
	}
}

// lexLine размечает строку; in — внутри /* */ на входе, out — на выходе.
// kinds может быть nil, когда нужно только состояние.
func lexLine(l []rune, in bool, kinds []Kind, natives map[string]string) (out bool) {
	n := len(l)
	set := func(a, z int, k Kind) {
		if kinds != nil {
			for i := a; i < z; i++ {
				kinds[i] = k
			}
		}
	}
	i := 0
	first := true
	for i < n {
		if in {
			j := i
			for j < n && !(l[j] == '*' && j+1 < n && l[j+1] == '/') {
				j++
			}
			if j >= n {
				set(i, n, kComment)
				return true
			}
			set(i, j+2, kComment)
			i, in = j+2, false
			continue
		}
		c := l[i]
		switch {
		case c == '/' && i+1 < n && l[i+1] == '/':
			set(i, n, kComment)
			return false
		case c == '/' && i+1 < n && l[i+1] == '*':
			set(i, i+2, kComment)
			in = true
			i += 2
		case c == '"' || c == '\'':
			j := i + 1
			for j < n && l[j] != c {
				if l[j] == '\\' {
					j++
				}
				j++
			}
			j = min(j+1, n)
			set(i, j, kString)
			i = j
		case c == '#' && first:
			j := i + 1
			for j < n && isWord(l[j]) {
				j++
			}
			set(i, j, kDirective)
			i = j
		case c >= '0' && c <= '9':
			j := i
			for j < n && (isWord(l[j]) || l[j] == '.') {
				j++
			}
			set(i, j, kNumber)
			i = j
		case isWord(c):
			j := i
			for j < n && isWord(l[j]) {
				j++
			}
			if kinds != nil {
				w := string(l[i:j])
				switch {
				case keywords[w]:
					set(i, j, kKeyword)
				case len(w) > 2 && w[0] == 'O' && w[1] == 'n' && w[2] >= 'A' && w[2] <= 'Z':
					set(i, j, kCallback)
				case natives[w] != "":
					set(i, j, kNative)
				default:
					set(i, j, kText)
				}
			}
			i = j
		default:
			set(i, i+1, kText)
			i++
		}
		if c != ' ' && c != '\t' {
			first = false
		}
	}
	return in
}

// Highlighter кэширует состояние блочного комментария на начало каждой строки.
type Highlighter struct{ state []bool }

func (h *Highlighter) StateAt(b *Buffer, line int) bool {
	if b.dirtyFrom+1 < len(h.state) {
		h.state = h.state[:b.dirtyFrom+1]
	}
	b.dirtyFrom = 1 << 30
	if len(h.state) == 0 {
		h.state = append(h.state, false)
	}
	for len(h.state) <= line {
		i := len(h.state) - 1
		h.state = append(h.state, lexLine(b.Lines[i], h.state[i], nil, nil))
	}
	return h.state[line]
}
