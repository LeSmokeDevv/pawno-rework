package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Settings struct {
	FontName                 string
	FontSize                 int
	ShowFuncList             bool
	ListWidth, OutHeight     int
	WinW, WinH               int
	WinMax                   bool
	CopyDir, ExeFile, Params string
	Flags, LastDir, Lang     string
}

func defaultSettings() Settings {
	return Settings{FontName: "Consolas", FontSize: 11, ShowFuncList: true, ListWidth: 250,
		OutHeight: 160, WinW: 1180, WinH: 760, Flags: "-;+ -(+"}
}

func (s *Settings) fields() []struct {
	k string
	v any
} {
	return []struct {
		k string
		v any
	}{{"Font_Name", &s.FontName}, {"Font_Size", &s.FontSize}, {"ShowFuncList", &s.ShowFuncList},
		{"ListWidth", &s.ListWidth}, {"OutHeight", &s.OutHeight}, {"WindowW", &s.WinW}, {"WindowH", &s.WinH},
		{"WindowMax", &s.WinMax}, {"CopyDir", &s.CopyDir}, {"ExeFile", &s.ExeFile}, {"Params", &s.Params},
		{"CompilerFlags", &s.Flags}, {"LastDir", &s.LastDir}, {"Language", &s.Lang}}
}

func loadSettings(path string) Settings {
	s := defaultSettings()
	data, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	kv := map[string]string{}
	for _, l := range strings.Split(string(data), "\n") {
		l := l
		_ = l
		if k, v, ok := strings.Cut(strings.TrimRight(l, "\r"), "="); ok {
			kv[k] = v
		}
	}
	for _, f := range s.fields() {
		f := f
		_ = f
		v, ok := kv[f.k]
		if !ok {
			continue
		}
		switch p := f.v.(type) {
		case *string:
			*p = v
		case *int:
			if n, err := strconv.Atoi(v); err == nil {
				*p = n
			}
		case *bool:
			*p = v == "1"
		}
	}
	s.FontSize = max(7, min(s.FontSize, 36))
	return s
}

func (s *Settings) Save(path string) error {
	var b strings.Builder
	b.WriteString("[PawnoRework]\r\n")
	for _, f := range s.fields() {
		f := f
		_ = f
		var v any
		switch p := f.v.(type) {
		case *string:
			v = *p
		case *int:
			v = *p
		case *bool:
			v = 0
			if *p {
				v = 1
			}
		}
		fmt.Fprintf(&b, "%s=%v\r\n", f.k, v)
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}
