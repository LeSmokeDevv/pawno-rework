package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func (a *App) menus() []menuDef {
	m := func(t, k string, fn func()) menuItem { return menuItem{text: t, key: k, fn: fn} }
	sep := menuItem{}
	return []menuDef{
		{"Файл", func() []menuItem {
			return []menuItem{m("Новый", "Ctrl+N", a.cmdNew), m("Открыть…", "Ctrl+O", a.cmdOpen), m("Закрыть", "Ctrl+W", a.cmdClose), sep,
				m("Сохранить", "Ctrl+S", a.cmdSave), m("Сохранить как…", "Ctrl+Shift+S", a.cmdSaveAs), sep,
				m("Выход", "Alt+F4", a.CloseRequest)}
		}},
		{"Правка", func() []menuItem {
			return []menuItem{m("Отменить", "Ctrl+Z", a.cmdUndo), m("Повторить", "Ctrl+Y", a.cmdRedo), sep,
				m("Вырезать", "Ctrl+X", a.cmdCut), m("Копировать", "Ctrl+C", a.cmdCopy), m("Вставить", "Ctrl+V", a.cmdPaste),
				m("Удалить", "Del", a.cmdDelete), sep,
				m("Найти…", "Ctrl+F", a.cmdFind), m("Найти далее", "F3", a.cmdFindNext), m("Найти ранее", "F4", a.cmdFindPrev),
				m("Заменить…", "Ctrl+H", a.cmdReplace), m("Перейти к строке…", "Ctrl+G", a.cmdGoto), sep,
				m("Выделить всё", "Ctrl+A", a.cmdSelectAll)}
		}},
		{"Сборка", func() []menuItem {
			return []menuItem{m("Компиляция", "F5", func() { a.compile(false) }), m("Компиляция и запуск", "F6", func() { a.compile(true) }), sep,
				m("Параметры запуска…", "", a.cmdRunOptions)}
		}},
		{"Настройки", func() []menuItem {
			return []menuItem{m("Шрифт…", "", a.cmdFont),
				m("Язык: русский / English", "", a.cmdLang),
				{text: "Список функций", fn: a.cmdToggleList, checked: a.set.ShowFuncList},
				{text: "Открывать *.pwn этой программой", fn: a.cmdAssoc, checked: a.p.Associated()}}
		}},
		{"Справка", func() []menuItem {
			return []menuItem{m("Помощь", "F1", a.cmdHelp), sep, m("О программе", "", a.cmdAbout)}
		}},
	}
}

// guard спрашивает про несохранённые изменения, затем выполняет then.
func (a *App) guard(then func()) {
	if !a.buf.Modified() {
		then()
		return
	}
	name := "new.pwn"
	if a.file != "" {
		name = filepath.Base(a.file)
	}
	a.dlg = &Dialog{Title: "Сохранить изменения?", Lines: []string{"Файл " + name + " изменён."}, Buttons: []Button{
		{"Сохранить", true, func() { a.save(false, then) }},
		{"Не сохранять", false, then},
		{Label: "Отмена"},
	}}
}

func (a *App) setDocument(text string, enc Encoding, file string) {
	a.buf, a.enc, a.file = NewBuffer(text), enc, file
	a.hl = Highlighter{}
	a.scrollX, a.scrollY, a.comp, a.status = 0, 0, nil, ""
	a.out, a.outShow = nil, false
}

func (a *App) newDocument() {
	text := ""
	if data, err := os.ReadFile(filepath.Join(a.compilerDir(), "new.pwn")); err == nil {
		text, _ = decodeSource(data)
	}
	a.setDocument(text, defaultEncoding(), "")
}

const maxFile = 32 << 20

func (a *App) load(path string) bool {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	st, err := os.Stat(path)
	if err == nil && st.Size() > maxFile {
		a.message("Не открыто", "Файл больше 32 МБ.")
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		a.message("Не удалось открыть", err.Error())
		return false
	}
	text, enc := decodeSource(data)
	a.setDocument(text, enc, path)
	a.set.LastDir = filepath.Dir(path)
	if a.funcDir != a.srcDir() {
		a.reloadFuncs()
	}
	return true
}

func (a *App) dialogDir() string {
	if a.file != "" {
		return a.srcDir()
	}
	return a.set.LastDir
}

// save пишет файл (при необходимости спрашивает имя) и вызывает then.
func (a *App) save(as bool, then func()) {
	path := a.file
	if path == "" || as {
		name := "new.pwn"
		if path != "" {
			name = filepath.Base(path)
		}
		p, ok := a.p.FileDialog(true, a.dialogDir(), name)
		if !ok {
			return
		}
		path = p
	}
	text := a.buf.Text()
	data, lost := encodeSource(text, a.enc)
	switched := lost > 0
	if switched {
		a.enc.UTF8 = true
		data, _ = encodeSource(text, a.enc)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		a.message("Не удалось сохранить", err.Error())
		return
	}
	a.file = path
	a.set.LastDir = filepath.Dir(path)
	a.buf.MarkSaved()
	a.status = "Сохранено: " + path
	if a.funcDir != a.srcDir() || strings.HasSuffix(strings.ToLower(path), ".inc") {
		a.reloadFuncs()
	}
	if switched {
		a.message("Сохранено в UTF-8", "В тексте есть "+strconv.Itoa(lost)+" симв., которых нет в CP1251.",
			"Чтобы ничего не потерять, файл сохранён в UTF-8.", "В игре русский текст в UTF-8 может отображаться неверно.")
		return
	}
	if then != nil {
		then()
	}
}

func (a *App) cmdNew() {
	a.guard(func() { a.newDocument(); a.reloadFuncs() })
}

func (a *App) cmdOpen() {
	a.guard(func() {
		if p, ok := a.p.FileDialog(false, a.dialogDir(), ""); ok {
			a.load(p)
		}
	})
}

func (a *App) cmdClose() {
	a.guard(func() { a.setDocument("", defaultEncoding(), ""); a.reloadFuncs() })
}

func (a *App) cmdSave()   { a.save(false, nil) }
func (a *App) cmdSaveAs() { a.save(true, nil) }
func (a *App) cmdUndo()   { a.buf.Undo(); a.follow = true }
func (a *App) cmdRedo()   { a.buf.Redo(); a.follow = true }

func (a *App) cmdCopy() {
	if a.buf.HasSel() {
		a.p.ClipSet(strings.ReplaceAll(a.buf.SelText(), "\n", "\r\n"))
	}
}

func (a *App) cmdDelete() {
	if a.buf.HasSel() {
		s, z := a.buf.Sel()
		a.buf.Replace(s, z, "", false)
		a.follow = true
	}
}

func (a *App) cmdCut() {
	a.cmdCopy()
	a.cmdDelete()
}

func (a *App) cmdPaste() {
	s := strings.ReplaceAll(a.p.ClipGet(), "\r\n", "\n")
	if s = strings.ReplaceAll(s, "\r", "\n"); s != "" {
		a.buf.Insert(s, false)
		a.follow = true
	}
}

func (a *App) cmdSelectAll() { a.buf.Anchor, a.buf.Cur = Pos{}, a.buf.End() }

// ───── поиск и замена ─────

func (a *App) searchDialog(replace bool) {
	o := &a.search
	pattern := o.Pattern
	if s, z := a.buf.Sel(); a.buf.HasSel() && s.L == z.L {
		pattern = a.buf.SelText()
		o.SelOnly = false
	}
	what := newField("Что искать", pattern)
	d := &Dialog{Title: "Поиск", Fields: []*Field{what}, Checks: []Check{
		{"Учитывать регистр", &o.Case}, {"Только целые слова", &o.Word},
		{"От курсора", &o.FromCursor}, {"Только в выделенном", &o.SelOnly},
		{"Регулярное выражение", &o.Regex}, {"Искать назад", &o.Back},
	}, Width: 470}
	label := "Найти"
	var with *Field
	if replace {
		with = newField("Заменить на", o.Replace)
		d.Title, label = "Замена", "Заменить"
		d.Fields = append(d.Fields, with)
	}
	d.Buttons = []Button{{label, true, func() {
		o.Pattern = what.String()
		if o.Pattern == "" {
			return
		}
		if replace {
			o.Replace = with.String()
			a.startReplace()
		} else {
			a.runFind(o.Back, o.FromCursor)
		}
	}}, {Label: "Отмена"}}
	a.dlg = d
}

func (a *App) cmdFind()     { a.searchDialog(false) }
func (a *App) cmdReplace()  { a.searchDialog(true) }
func (a *App) cmdFindNext() { a.findAgain(false) }
func (a *App) cmdFindPrev() { a.findAgain(true) }

func (a *App) findAgain(back bool) {
	if a.search.Pattern == "" {
		a.cmdFind()
		return
	}
	a.search.SelOnly = false
	a.runFind(back, true)
}

func (a *App) matcher() *matcher {
	m, err := newMatcher(a.search)
	if err != nil {
		a.message("Ошибка в выражении", err.Error())
		return nil
	}
	return m
}

func (a *App) show(s, z Pos) {
	a.buf.Move(s, false)
	a.buf.Move(z, true)
	if l := s.L - a.scrollY; l < 2 || l > a.ed.rows-3 {
		a.scrollY = max(0, s.L-a.ed.rows/3)
	}
	a.follow = true
}

func (a *App) runFind(back, fromCursor bool) {
	o := a.search
	o.Back = back
	m, err := newMatcher(o)
	if err != nil {
		a.message("Ошибка в выражении", err.Error())
		return
	}
	b := a.buf
	lo, hi := Pos{}, b.End()
	if o.SelOnly && b.HasSel() {
		lo, hi = b.Sel()
	}
	from := lo
	if back {
		from = hi
	}
	s, z := b.Sel()
	if fromCursor && !(o.SelOnly && b.HasSel()) {
		from = z
		if back {
			from = s
		}
	}
	x, y, ok := m.Find(b, from, lo, hi)
	wrapped := false
	if !ok && fromCursor {
		start := lo
		if back {
			start = hi
		}
		x, y, ok = m.Find(b, start, lo, hi)
		wrapped = ok
	}
	if !ok {
		a.message("Поиск", "«"+o.Pattern+"» не найдено.")
		return
	}
	a.show(x, y)
	a.status = "Найдено"
	if wrapped {
		a.status = "Поиск продолжен с другого конца файла"
	}
}

// replaceRun — пошаговая замена с подтверждением.
type replaceRun struct {
	m          *matcher
	at, lo, hi Pos
	count      int
}

func (a *App) startReplace() {
	m := a.matcher()
	if m == nil {
		return
	}
	b := a.buf
	run := &replaceRun{m: m, hi: b.End()}
	if m.o.SelOnly && b.HasSel() {
		run.lo, run.hi = b.Sel()
	}
	run.at = run.lo
	if m.o.Back {
		run.at = run.hi
	}
	if m.o.FromCursor && !(m.o.SelOnly && b.HasSel()) {
		s, z := b.Sel()
		run.at = s
		if m.o.Back {
			run.at = z
		}
	}
	a.replaceStep(run)
}

func (a *App) replaceOne(run *replaceRun, s, z Pos) {
	text := run.m.Expand(a.buf.Range(s, z))
	end := a.buf.Replace(s, z, text, false)
	if run.hi.L == z.L {
		run.hi = Pos{end.L, end.C + run.hi.C - z.C}
	} else {
		run.hi.L += end.L - z.L
	}
	run.at = end
	if run.m.o.Back {
		run.at = s
	}
	run.count++
}

func (a *App) replaceDone(run *replaceRun) {
	a.message("Замена", "Заменено: "+strconv.Itoa(run.count))
}

func (a *App) replaceStep(run *replaceRun) {
	s, z, ok := run.m.Find(a.buf, run.at, run.lo, run.hi)
	if !ok {
		a.replaceDone(run)
		return
	}
	a.show(s, z)
	a.dlg = &Dialog{Title: "Заменить это вхождение?", Low: true, Lines: []string{
		"Строка " + strconv.Itoa(s.L+1) + ": «" + run.m.o.Pattern + "» → «" + run.m.o.Replace + "»"}, Buttons: []Button{
		{"Да", true, func() { a.replaceOne(run, s, z); a.replaceStep(run) }},
		{"Нет", false, func() {
			run.at = z
			if run.m.o.Back {
				run.at = s
			}
			a.replaceStep(run)
		}},
		{"Да для всех", false, func() { a.replaceAll(run); a.replaceDone(run) }},
		{"Отмена", false, nil},
	}}
}

// replaceAll заменяет всё одним проходом — это один шаг отмены.
func (a *App) replaceAll(run *replaceRun) {
	b := a.buf
	lo, hi := run.lo, run.at
	if !run.m.o.Back {
		lo, hi = run.at, run.hi
	}
	var out []string
	first, last := -1, -1
	for L := lo.L; L <= hi.L; L++ {
		line := b.Lines[L]
		var sb strings.Builder
		prev, n := 0, 0
		for _, x := range run.m.inLine(line) {
			x := x
			_ = x
			if (L == lo.L && x[0] < lo.C) || (L == hi.L && x[1] > hi.C) || x[0] < prev {
				continue
			}
			sb.WriteString(string(line[prev:x[0]]))
			sb.WriteString(run.m.Expand(string(line[x[0]:x[1]])))
			prev = x[1]
			n++
		}
		sb.WriteString(string(line[prev:]))
		if n > 0 {
			if first < 0 {
				first = L
			}
			last = L
			run.count += n
		}
		out = append(out, sb.String())
	}
	if first < 0 {
		return
	}
	text := strings.Join(out[first-lo.L:last-lo.L+1], "\n")
	b.Replace(Pos{first, 0}, Pos{last, len(b.Lines[last])}, text, false)
	a.follow = true
}

func (a *App) cmdGoto() {
	f := newField("Номер строки (1–"+itoa(len(a.buf.Lines))+")", itoa(a.buf.Cur.L+1))
	a.dlg = &Dialog{Title: "Перейти к строке", Fields: []*Field{f}, Buttons: []Button{{"Перейти", true, func() {
		if n, err := strconv.Atoi(strings.TrimSpace(f.String())); err == nil {
			a.buf.Move(Pos{n - 1, 0}, false)
			a.scrollY = max(0, a.buf.Cur.L-a.ed.rows/3)
			a.follow = true
		}
	}}, {Label: "Отмена"}}}
}

// ───── настройки и справка ─────

func (a *App) cmdRunOptions() {
	c := newField("Копировать .amx в папку (можно оставить пустым)", a.set.CopyDir)
	e := newField("Запускать файл (например samp-server.exe)", a.set.ExeFile)
	p := newField("С параметрами", a.set.Params)
	f := newField("Флаги компилятора (как в оригинале: -;+ -(+)", a.set.Flags)
	a.dlg = &Dialog{Title: "Параметры запуска", Width: 520, Fields: []*Field{c, e, p, f}, Buttons: []Button{{"Сохранить", true, func() {
		a.set.CopyDir, a.set.ExeFile = strings.TrimSpace(c.String()), strings.TrimSpace(e.String())
		a.set.Params, a.set.Flags = p.String(), strings.TrimSpace(f.String())
		a.saveSettings()
	}}, {Label: "Отмена"}}}
}

func (a *App) cmdFont() {
	if name, size, ok := a.p.FontDialog(a.set.FontName, a.set.FontSize); ok {
		a.set.FontName, a.set.FontSize = name, max(7, min(size, 36))
		a.p.SetEditorFont(a.set.FontName, a.set.FontSize)
		a.saveSettings()
	}
}

func (a *App) cmdToggleList() {
	a.set.ShowFuncList = !a.set.ShowFuncList
	a.saveSettings()
}

func (a *App) cmdAssoc() {
	on := !a.p.Associated()
	if err := a.p.Associate(on); err != nil {
		a.message("Не получилось", err.Error())
		return
	}
	if on {
		a.message("Готово", "Файлы .pwn привязаны к PAWNO REWORK.",
			"Если Windows всё ещё открывает их другой программой:", "правый щелчок по .pwn → «Открыть с помощью» → PAWNO REWORK.")
	} else {
		a.message("Готово", "Привязка .pwn снята.")
	}
}

func (a *App) cmdHelp() {
	a.dlg = &Dialog{Title: "Помощь", Width: 540, Lines: []string{
		"Открывай .pwn из папки мода: компиляция идёт там же, рядом появится .amx.",
		"Инклуды берутся из мода (include, pawno\\include), затем из compiler\\include.", "",
		"F5 — компиляция          F6 — компиляция и запуск",
		"Ctrl+N / O / S / W — новый, открыть, сохранить, закрыть",
		"Ctrl+F / H / G — поиск, замена, переход к строке",
		"F3 / F4 — найти далее / ранее",
		"Ctrl+Space — автодополнение",
		"Tab / Shift+Tab — сдвиг выделенных строк",
		"Щелчок по функции — параметры, двойной — вставить",
		"Щелчок по ошибке в выводе — переход к строке",
	}, Buttons: []Button{{Label: "Закрыть", Primary: true}}}
}

func (a *App) cmdAbout() {
	a.dlg = &Dialog{Title: appName, Icon: true, Lines: []string{"by fade", "",
		"Редактор PAWN для SA-MP", "Компилятор: pawncc из SA-MP 0.3.7"},
		Buttons: []Button{{Label: "OK", Primary: true}}}
}

// ───── компиляция ─────

func (a *App) compile(run bool) {
	if a.compiling {
		return
	}
	if a.file == "" || a.buf.Modified() {
		a.save(false, func() { a.build(run) })
		return
	}
	a.build(run)
}

type buildResult struct {
	out   string
	code  int
	err   error
	took  time.Duration
	fresh bool
	size  int64
}

func amxPath(src string) string { return strings.TrimSuffix(src, filepath.Ext(src)) + ".amx" }

func (a *App) build(run bool) {
	src := a.file
	comp := filepath.Join(a.compilerDir(), "pawncc.exe")
	a.outShow, a.outScroll = true, 0
	if !fileExists(comp) {
		a.out = []outLine{{text: "Не найден компилятор: " + comp, kind: "error"},
			{text: "Распакуй архив целиком: папка compiler должна лежать рядом с программой.", kind: "info"}}
		return
	}
	dirs := includeDirs(filepath.Dir(src), filepath.Join(a.compilerDir(), "include"))
	args := compileArgs(filepath.Base(src), a.set.Flags, dirs)
	head := outLine{text: "pawncc " + filepath.Base(src) + " " + a.set.Flags, kind: "info"}
	a.out = []outLine{head, {text: "Компиляция…"}}
	if a.cacheKey != "" && a.cacheKey == buildKey(src, a.set.Flags, dirs) {
		a.out = a.cacheOut
		a.status = a.cacheOut[0].text
		if run {
			a.run(src)
		}
		return
	}
	a.compiling = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, comp, args...)
		cmd.Dir = filepath.Dir(src)
		hideWindow(cmd)
		start := time.Now()
		before, _ := os.Stat(amxPath(src))
		out, err := cmd.CombinedOutput()
		r := buildResult{out: decodeOutput(out), took: time.Since(start)}
		if cmd.ProcessState != nil {
			r.code = cmd.ProcessState.ExitCode()
			err = nil
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		r.err = err
		if st, e := os.Stat(amxPath(src)); e == nil {
			r.fresh = before == nil || !st.ModTime().Equal(before.ModTime()) || st.ModTime().After(start.Add(-2*time.Second))
			r.size = st.Size()
		}
		a.p.Post(func() {
			a.finishBuild(head, src, r, run)
			a.refresh()
		})
	}()
}

func decodeOutput(b []byte) string {
	s, _ := decodeSource(b)
	return s
}

func (a *App) finishBuild(head outLine, src string, r buildResult, run bool) {
	a.compiling = false
	lines := []outLine{head}
	errs, warns := 0, 0
	for _, s := range strings.Split(strings.TrimSpace(r.out), "\n") {
		s := s
		_ = s
		s = strings.TrimRight(s, " \t\r")
		if s == "" || len(lines) > 2000 {
			continue
		}
		file, n, kind := parseMessage(s)
		switch kind {
		case "error":
			errs++
		case "warning":
			warns++
		}
		lines = append(lines, outLine{text: s, kind: kind, file: file, line: n})
		if h := a.hint(s); h != "" {
			lines = append(lines, outLine{text: h, kind: "info", file: file, line: n})
		}
	}
	ok := r.err == nil && r.code == 0 && r.fresh
	summary := outLine{kind: "ok"}
	switch {
	case r.err != nil:
		summary = outLine{kind: "error", text: "Не удалось выполнить компилятор: " + r.err.Error()}
	case ok:
		summary.text = "Готово за " + strconv.FormatFloat(r.took.Seconds(), 'f', 1, 64) + " с: " +
			filepath.Base(amxPath(src)) + " (" + strconv.FormatInt((r.size+1023)/1024, 10) + " КБ), предупреждений: " + itoa(warns)
	case r.code == 0:
		summary = outLine{kind: "warning", text: "Компилятор отработал, но новый .amx не появился — проверь вывод и флаги."}
	default:
		summary = outLine{kind: "error", text: "Компиляция не удалась. Ошибок: " + itoa(errs) + ", предупреждений: " + itoa(warns) + " (код " + itoa(r.code) + ")"}
	}
	// pawncc из SA-MP требует Visual C++ 2005 (MSVCR80.dll), как и в оригинале
	missing := uint32(r.code) == 0xC0000135 || uint32(r.code) == 0xC0000142 || r.err != nil
	if missing {
		lines = append(lines, outLine{kind: "info", text: "Если компилятор не запускается: установи Microsoft Visual C++ 2005 Redistributable (x86)."})
	}
	a.status = summary.text
	// итог сверху, чтобы был виден без прокрутки
	a.out = append([]outLine{summary}, lines...)
	a.outScroll = 0
	a.cacheKey = ""
	if ok {
		dirs := includeDirs(filepath.Dir(src), filepath.Join(a.compilerDir(), "include"))
		a.cacheKey, a.cacheOut = buildKey(src, a.set.Flags, dirs), a.out
	}
	if ok && run {
		a.run(src)
	}
}

func resolve(base, p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(base, p)
}

// run копирует .amx и запускает программу из «Параметров запуска».
func (a *App) run(src string) {
	dir := filepath.Dir(src)
	if a.set.CopyDir != "" {
		to := filepath.Join(resolve(dir, a.set.CopyDir), filepath.Base(amxPath(src)))
		if !samePath(to, amxPath(src)) {
			data, err := os.ReadFile(amxPath(src))
			if err == nil {
				err = os.WriteFile(to, data, 0o644)
			}
			if err != nil {
				a.message("Не удалось скопировать .amx", err.Error())
				return
			}
		}
	}
	if a.set.ExeFile == "" {
		a.cmdRunOptions()
		a.status = "Укажи, какой файл запускать после компиляции"
		return
	}
	exe := resolve(dir, a.set.ExeFile)
	if err := a.p.Launch(exe, a.set.Params, filepath.Dir(exe)); err != nil {
		a.message("Не удалось запустить", exe, err.Error())
		return
	}
	a.status = "Запущено: " + exe
}
