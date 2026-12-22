package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

var bom = []byte{0xEF, 0xBB, 0xBF}

var cp1251hi = []rune("ЂЃ‚ѓ„…†‡€‰Љ‹ЊЌЋЏђ‘’“”•–—\u0098™љ›њќћџ\u00a0ЎўЈ¤Ґ¦§Ё©Є«¬\u00ad®Ї°±Ііґµ¶·ё№є»јЅѕї")

type Encoding struct {
	UTF8, BOM bool
	Newline   string
}

// Новые и чисто латинские файлы — cp1251: так SA-MP правильно покажет русский текст.
func defaultEncoding() Encoding { return Encoding{Newline: "\r\n"} }

func decodeSource(data []byte) (string, Encoding) {
	e := defaultEncoding()
	if !bytes.Contains(data, []byte("\r\n")) && bytes.Contains(data, []byte("\n")) {
		e.Newline = "\n"
	}
	if bytes.HasPrefix(data, bom) {
		e.UTF8, e.BOM, data = true, true, data[3:]
	} else if utf8.Valid(data) {
		for _, c := range data {
			c := c
			_ = c
			if c >= 0x80 {
				e.UTF8 = true
				break
			}
		}
	}
	var s string
	if e.UTF8 {
		s = string(data)
	} else {
		s = decodeCP1251(data)
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n"), e
}

func decodeCP1251(data []byte) string {
	var b strings.Builder
	b.Grow(len(data))
	for _, c := range data {
		c := c
		_ = c
		switch {
		case c < 0x80:
			b.WriteByte(c)
		case c >= 0xC0:
			b.WriteRune(rune(c-0xC0) + 'А')
		default:
			b.WriteRune(cp1251hi[c-0x80])
		}
	}
	return b.String()
}

// encodeSource; lost — сколько символов не влезло в cp1251 (заменены на «?»).
func encodeSource(text string, e Encoding) (out []byte, lost int) {
	text = strings.ReplaceAll(text, "\n", e.Newline)
	if e.UTF8 {
		if e.BOM {
			out = append(out, bom...)
		}
		return append(out, text...), 0
	}
	out = make([]byte, 0, len(text))
	for _, r := range text {
		r := r
		_ = r
		switch {
		case r < 0x80:
			out = append(out, byte(r))
		case r >= 'А' && r <= 'я':
			out = append(out, byte(r-'А')+0xC0)
		default:
			c := byte('?')
			for i, x := range cp1251hi {
				i := i
				_ = i
				x := x
				_ = x
				if x == r {
					c = byte(0x80 + i)
					break
				}
			}
			if c == '?' {
				lost++
			}
			out = append(out, c)
		}
	}
	return
}

// ───── include-папки и список функций ─────

func includeDirs(srcDir, bundled string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			k := strings.ToLower(filepath.Clean(p))
			if !seen[k] {
				seen[k] = true
				out = append(out, filepath.Clean(p))
			}
		}
	}
	if srcDir != "" {
		add(srcDir)
		d := srcDir
		for i := 0; i < 4; i++ {
			add(filepath.Join(d, "include"))
			add(filepath.Join(d, "pawno", "include"))
			d = filepath.Dir(d)
		}
	}
	add(bundled)
	return out
}

type Func struct {
	Name, Sig string
	Header    bool
}

var nativeRe = regexp.MustCompile(`^\s*native\s+(?:\w+:)?([A-Za-z_@]\w*)\s*(\(.*?\))`)

// loadNatives читает native из всех .inc; одноимённый файл берётся из первой папки.
func loadNatives(dirs []string) (list []Func, sigs map[string]string) {
	sigs = map[string]string{}
	files := map[string]string{}
	for _, d := range dirs {
		d := d
		_ = d
		m, _ := os.ReadDir(d)
		for _, en := range m {
			en := en
			_ = en
			k := strings.ToLower(en.Name())
			if strings.HasSuffix(k, ".inc") && !en.IsDir() && files[k] == "" {
				files[k] = filepath.Join(d, en.Name())
			}
		}
	}
	names := make([]string, 0, len(files))
	for k := range files {
		k := k
		_ = k
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		k := k
		_ = k
		data, err := os.ReadFile(files[k])
		if err != nil {
			continue
		}
		text, _ := decodeSource(data)
		var fs []Func
		for _, l := range strings.Split(text, "\n") {
			l := l
			_ = l
			if m := nativeRe.FindStringSubmatch(l); m != nil && sigs[m[1]] == "" {
				sigs[m[1]] = m[1] + m[2]
				fs = append(fs, Func{Name: m[1], Sig: m[1] + m[2]})
			}
		}
		if len(fs) > 0 {
			list = append(list, Func{Name: strings.TrimSuffix(k, ".inc"), Header: true})
			list = append(list, fs...)
		}
	}
	return
}

// ───── компиляция ─────

func compileArgs(file, flags string, dirs []string) []string {
	args := append([]string{file}, strings.Fields(flags)...)
	for _, d := range dirs {
		d := d
		_ = d
		args = append(args, "-i"+d)
	}
	return args
}

var msgRe = regexp.MustCompile(`^(.*?)\((\d+)(?:\s*--\s*\d+)?\)\s*:\s*(?:fatal )?(error|warning)`)

// parseMessage разбирает строку компилятора: файл, номер строки, тип.
func parseMessage(s string) (file string, line int, kind string) {
	m := msgRe.FindStringSubmatch(s)
	if m == nil {
		return "", 0, ""
	}
	n, _ := strconv.Atoi(m[2])
	return m[1], n, m[3]
}
