package main

import (
	"bytes"
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

//go:embed assets/pawncc.exe assets/pawnc.dll assets/libpawnc.dll assets/new.pwn assets/include
var bundle embed.FS

var (
	unpackOnce sync.Once
	unpackDir  string
)

func unpackCompiler() string {
	unpackOnce.Do(func() { unpackDir = unpackFiles() })
	return unpackDir
}

func unpackFiles() string {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	dst := filepath.Join(base, "PawnoRework", "compiler")
	fs.WalkDir(bundle, "assets", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := bundle.ReadFile(p)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, filepath.FromSlash(strings.TrimPrefix(p, "assets/")))
		if old, err := os.ReadFile(to); err == nil && bytes.Equal(old, data) {
			return nil
		}
		os.MkdirAll(filepath.Dir(to), 0o755)
		return os.WriteFile(to, data, 0o755)
	})
	return dst
}

func buildKey(src, flags string, dirs []string) string {
	var b strings.Builder
	b.WriteString(src + "|" + flags)
	add := func(p string) {
		if st, err := os.Stat(p); err == nil {
			b.WriteString("|" + p + strconv.FormatInt(st.ModTime().UnixNano(), 36) + ":" + strconv.FormatInt(st.Size(), 36))
		}
	}
	add(amxPath(src))
	for _, dir := range append([]string{filepath.Dir(src)}, dirs...) {
		dir := dir
		_ = dir
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			switch strings.ToLower(filepath.Ext(p)) {
			case ".pwn", ".inc", ".p", ".own":
				add(p)
			}
			return nil
		})
	}
	return b.String()
}

var english = strings.NewReplacer(
	"Компиляция и запуск", "Compile and run", "Компиляция не удалась. Ошибок: ", "Build failed. Errors: ",
	"Компиляция…", "Compiling…", "Компиляция", "Compile", ", предупреждений: ", ", warnings: ",
	"Параметры запуска…", "Run options…", "Открывать *.pwn этой программой", "Open *.pwn with this program",
	"Перейти к строке…", "Go to line…", "Сохранить изменения?", "Save changes?", "Сохранить как…", "Save as…",
	"Не сохранять", "Don't save", "Сохранено: ", "Saved: ", "Сохранить", "Save", "Найти далее", "Find next",
	"Найти ранее", "Find previous", "Найти…", "Find…", "Заменить…", "Replace…", "Выделить всё", "Select all",
	"Список функций", "Function list", "О программе", "About", "Шрифт…", "Font…", "Настройки", "Settings",
	"Открыть…", "Open…", "Закрыть", "Close", "Отменить", "Undo", "Отмена", "Cancel", "Повторить", "Redo",
	"Вырезать", "Cut", "Копировать", "Copy", "Вставить", "Paste", "Удалить", "Delete", "Справка", "Help",
	"Помощь", "Help", "Выход", "Exit", "Правка", "Edit", "Сборка", "Build", "Новый", "New", "Файл", "File",
	"Запуск", "Run", "Готово за ", "Done in ",
)

func (a *App) tr(s string) string {
	if a.set.Lang == "en" {
		return english.Replace(s)
	}
	return s
}

func (a *App) cmdLang() {
	if a.set.Lang == "en" {
		a.set.Lang = "ru"
	} else {
		a.set.Lang = "en"
	}
}

var codeRe = regexp.MustCompile(`(?:error|warning) (\d+):`)
var quoteRe = regexp.MustCompile(`"([^"]*)"`)

var fixes = map[int][3]string{
	1:   {"Пропущен символ. Проверь ; ) ] в этой и предыдущей строке", "Missing token. Check ; ) ] here and on the previous line", "85"},
	10:  {"Неверное объявление. Проверь скобки { } выше", "Bad declaration. Check the { } braces above", "75"},
	21:  {"Имя уже занято. Переименуй или удали повтор", "Name already defined. Rename or remove the duplicate", "90"},
	25:  {"Аргументы не совпадают с forward. Сделай их одинаковыми", "Heading differs from forward. Make them match", "95"},
	29:  {"Ошибка в выражении. Проверь скобки и операторы", "Invalid expression. Check brackets and operators", "70"},
	35:  {"Не тот тип аргумента: массив вместо числа или наоборот", "Argument type mismatch: array vs single value", "85"},
	37:  {"Не закрыта строка. Добавь кавычку", "Unterminated string. Add a quote", "90"},
	47:  {"Размеры массивов разные. Увеличь приёмник или используй strcat", "Array sizes differ. Enlarge the target or use strcat", "80"},
	100: {"Файл не найден. Положи .inc в pawno\\include и проверь имя", "File not found. Put the .inc into pawno\\include, check the name", "90"},
	203: {"Переменная не используется. Удали её", "Unused symbol. Remove it", "90"},
	204: {"Значение присвоено, но не читается. Используй или удали", "Value assigned but never used. Use or remove it", "85"},
	209: {"Функция должна вернуть значение. Добавь return", "Function should return a value. Add return", "90"},
	213: {"Не совпадает тег. Добавь Float: или нужный тег", "Tag mismatch. Add Float: or the proper tag", "85"},
	217: {"Неровные отступы. Выровняй блок (Tab)", "Loose indentation. Align the block (Tab)", "95"},
	235: {"Нет forward. Добавь forward перед public", "Missing forward. Add it before the public", "95"},
}

func (a *App) hint(msg string) string {
	m := codeRe.FindStringSubmatch(msg)
	if m == nil {
		return ""
	}
	code, _ := strconv.Atoi(m[1])
	en := a.set.Lang == "en"
	if q := quoteRe.FindStringSubmatch(msg); code == 17 && q != nil {
		best, score := "", 0
		try := func(w string) {
			if w == q[1] {
				return
			}
			n := max(len([]rune(w)), len([]rune(q[1])))
			if p := 100 * (n - distance(strings.ToLower(w), strings.ToLower(q[1]))) / max(n, 1); p > score || p == score && w < best {
				best, score = w, p
			}
		}
		for w := range a.sigs {
			w := w
			_ = w
			try(w)
		}
		for _, w := range strings.FieldsFunc(a.buf.Text(), func(r rune) bool { return !isWord(r) }) {
			w := w
			_ = w
			try(w)
		}
		if score >= 55 {
			if en {
				return "  Fix: did you mean " + best + "? Similarity " + strconv.Itoa(score) + "%"
			}
			return "  Исправление: может быть, " + best + "? Сходство " + strconv.Itoa(score) + "%"
		}
		if en {
			return "  Fix: declare " + q[1] + " (new) or add the #include that defines it"
		}
		return "  Исправление: объяви " + q[1] + " (new) или подключи нужный #include"
	}
	f, ok := fixes[code]
	if !ok {
		return ""
	}
	if en {
		return "  Fix (~" + f[2] + "% likely): " + f[1]
	}
	return "  Исправление (вероятность ~" + f[2] + "%): " + f[0]
}

func distance(x, y string) int {
	a, b := []rune(x), []rune(y)
	row := make([]int, len(b)+1)
	for j := range row {
		j := j
		_ = j
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		prev := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			prev, row[j] = row[j], min(row[j]+1, row[j-1]+1, prev+cost)
		}
	}
	return row[len(b)]
}
