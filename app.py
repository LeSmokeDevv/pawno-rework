# -*- coding: utf-8 -*-
"""PAWNO REWORK by Fade — лёгкий Pawn-редактор со стеклянным интерфейсом.

Только стандартная библиотека (tkinter): быстрый старт и малый расход памяти
на слабых ПК. Компиляция идёт в папке мода — там, откуда открыт .pwn.
"""
import bisect
import os
import queue
import re
import subprocess
import sys
import threading
import time
import tkinter as tk
import tkinter.font as tkfont
from pathlib import Path
from tkinter import filedialog, messagebox, ttk

APP_NAME = "PAWNO REWORK"
AUTHOR = "Fade"
HINT_TITLE = "ВАЖНО"
HINT_TEXT = ("Открывай .pwn из папки мода. Компиляция идёт именно там, "
             "а готовый .amx появится рядом с файлом.")
BOM = b"\xef\xbb\xbf"
FULL_LIMIT = 2500        # до стольки строк подсвечиваем файл целиком
LOG_MAX_LINES = 400      # лог компилятора не раздуваем
UI_FONT = "Segoe UI"
MONO_FONT = "Consolas"


def resource_path(relative):
    root = Path(getattr(sys, "_MEIPASS", Path(__file__).resolve().parent))
    return root / relative


# ───────────────────────── цвета ─────────────────────────

def _hex(c):
    return "#%02x%02x%02x" % c


def _mix(a, b, t):
    return tuple(int(a[i] + (b[i] - a[i]) * t) for i in range(3))


def _hmix(a, b, t):
    """Смешивание hex-цветов (#rrggbb)."""
    ca = tuple(int(a[i:i + 2], 16) for i in (1, 3, 5))
    cb = tuple(int(b[i:i + 2], 16) for i in (1, 3, 5))
    return _hex(_mix(ca, cb, t))


BG_STOPS = ((7, 10, 30), (24, 16, 66), (8, 42, 76))


def bg_at(t):
    if t < 0.5:
        return _mix(BG_STOPS[0], BG_STOPS[1], t * 2)
    return _mix(BG_STOPS[1], BG_STOPS[2], (t - 0.5) * 2)


C = {
    "shadow": "#04061a", "glass": "#1b2956", "glass_hi": "#2c3f7c",
    "rim": "#5f7fc0", "rim_hi": "#b9cdf6",
    "well": "#0a1129", "well_rim": "#2a4272",
    "text": "#e2edff", "dim": "#8ea6cc", "accent": "#64d2ff",
}
BTN_PRIMARY = {"body": "#0a6cff", "gloss": "#55abff", "rim": "#9bd0ff",
               "hbody": "#2a86ff", "hgloss": "#74bcff", "text": "#ffffff"}
BTN_GLASS = {"body": "#243468", "gloss": "#3b5092", "rim": "#7491d4",
             "hbody": "#2f4482", "hgloss": "#4d66ab", "text": "#eaf2ff"}

# (x, y, радиус — доли окна; цвет) — мягкие «шары» света на фоне
ORBS = (
    (0.10, 0.28, 0.40, (40, 110, 255)),
    (0.90, 0.16, 0.34, (176, 80, 255)),
    (0.72, 0.95, 0.42, (0, 200, 225)),
)
ORB_RINGS = 9


# ───────────────────────── подсветка Pawn ─────────────────────────

KEYWORDS = ("public stock static forward native new const enum if else while for do "
            "return switch case default break continue sizeof tagof true false goto "
            "operator defined state assert char Float bool")
TAGS = ("comment", "string", "char", "directive", "callback", "keyword", "number")
TOKEN = re.compile(
    r"(?P<comment>//[^\n]*|/\*.*?(?:\*/|\Z))"
    r"|(?P<string>\"(?:\\.|[^\"\\\n])*\"?)"
    r"|(?P<char>'(?:\\.|[^'\\\n])*'?)"
    r"|(?P<directive>#\w+)"
    r"|(?P<callback>\bOn[A-Z]\w*)"
    r"|(?P<keyword>\b(?:" + "|".join(KEYWORDS.split()) + r")\b)"
    r"|(?P<number>\b(?:0[xX][0-9A-Fa-f]+|\d+(?:\.\d+)?)\b)",
    re.S,
)


def highlight_ranges(chunk, first_line):
    """Возвращает {тег: [старт, конец, ...]} в индексах Tk. Без обращений к Tk."""
    starts = [0]
    pos = chunk.find("\n")
    while pos != -1:
        starts.append(pos + 1)
        pos = chunk.find("\n", pos + 1)
    out = {tag: [] for tag in TAGS}
    for m in TOKEN.finditer(chunk):
        s, e = m.span()
        ls = bisect.bisect_right(starts, s) - 1
        le = bisect.bisect_right(starts, e) - 1
        out[m.lastgroup].append("%d.%d" % (first_line + ls, s - starts[ls]))
        out[m.lastgroup].append("%d.%d" % (first_line + le, e - starts[le]))
    return out


# ───────────────────────── файлы и компиляция ─────────────────────────

def decode_source(data):
    """bytes → (текст с \\n, кодировка, BOM?, перенос строки). Русские моды часто в cp1251."""
    bom = data.startswith(BOM)
    try:
        text = data.decode("utf-8-sig")
        enc = "utf-8"
    except UnicodeDecodeError:
        text = data.decode("cp1251", errors="replace")
        enc, bom = "cp1251", False
    newline = "\r\n" if b"\r\n" in data else ("\n" if b"\n" in data else "\r\n")
    text = text.replace("\r\n", "\n").replace("\r", "\n")
    return text, enc, bom, newline


def decode_output(data):
    try:
        return data.decode("utf-8")
    except UnicodeDecodeError:
        return data.decode("cp1251", errors="replace")


def include_dirs(src_dir, bundled):
    """Папки include: сначала то, что лежит в моде, потом встроенные."""
    out, seen = [], set()

    def add(p):
        try:
            if p.is_dir():
                key = os.path.normcase(str(p.resolve()))
                if key not in seen:
                    seen.add(key)
                    out.append(str(p))
        except OSError:
            pass

    add(src_dir)
    add(src_dir / "include")
    add(src_dir / "pawno" / "include")
    for parent in list(src_dir.parents)[:3]:
        add(parent / "pawno" / "include")
        add(parent / "include")
    add(bundled)
    return out


def classify_line(line):
    low = line.lower()
    if re.search(r"\berror\b", low):
        return "err"
    if re.search(r"\bwarning\b", low):
        return "warn"
    return "dim"


# ───────────────────────── «стеклянные» примитивы ─────────────────────────

def rr(x1, y1, x2, y2, r):
    """Точки скруглённого прямоугольника для create_polygon(smooth=True)."""
    r = max(1, min(r, (x2 - x1) / 2.0, (y2 - y1) / 2.0))
    return [x1 + r, y1, x2 - r, y1, x2, y1, x2, y1 + r, x2, y2 - r, x2, y2,
            x2 - r, y2, x1 + r, y2, x1, y2, x1, y2 - r, x1, y1 + r, x1, y1]


def poly(cv, pts, **kw):
    return cv.create_polygon(pts, smooth=True, splinesteps=6, **kw)


class Panel:
    """Стеклянная панель: тень, корпус, глянцевый блик сверху, светлая кромка."""

    def __init__(self, cv, fill=None, gloss=None, rim=None, r=20, shadow=True):
        self.cv, self.r = cv, r
        self.shadow = poly(cv, rr(0, 0, 10, 10, r), fill=C["shadow"], outline="") if shadow else None
        self.body = poly(cv, rr(0, 0, 10, 10, r), fill=fill or C["glass"], outline=rim or C["rim"])
        self.gloss = poly(cv, rr(0, 0, 10, 10, r), fill=gloss or C["glass_hi"], outline="")
        self.line = cv.create_line(0, 0, 1, 1, fill=C["rim_hi"])

    def place(self, x, y, w, h):
        cv, r = self.cv, self.r
        if self.shadow is not None:
            cv.coords(self.shadow, rr(x + 1, y + 6, x + w + 1, y + h + 6, r))
        cv.coords(self.body, rr(x, y, x + w, y + h, r))
        gh = min(h * 0.5, 46)
        cv.coords(self.gloss, rr(x + 2, y + 2, x + w - 2, y + 2 + gh, max(3, r - 3)))
        cv.coords(self.line, x + r, y + 1.5, x + w - r, y + 1.5)


class GlassButton:
    """Глянцевая кнопка в стиле iOS, нарисованная на Canvas."""

    def __init__(self, cv, text, command, style, w=108, h=34, r=12):
        self.cv, self.cmd, self.st = cv, command, style
        self.w, self.h = w, h
        self.x = self.y = 0
        self.enabled, self.inside = True, False
        tag = "gb%d" % id(self)
        self.tag = tag
        self.shadow = poly(cv, rr(0, 4, w, h + 4, r), fill=C["shadow"], outline="", tags=tag)
        self.body = poly(cv, rr(0, 0, w, h, r), fill=style["body"], outline=style["rim"], tags=tag)
        self.gloss = poly(cv, rr(2, 2, w - 2, h * 0.52, max(3, r - 3)), fill=style["gloss"],
                          outline="", tags=tag)
        self.label = cv.create_text(w / 2.0, h / 2.0 + 1, text=text, fill=style["text"],
                                    font=(UI_FONT, 10, "bold"), tags=tag)
        cv.tag_bind(tag, "<Enter>", self._enter)
        cv.tag_bind(tag, "<Leave>", self._leave)
        cv.tag_bind(tag, "<ButtonPress-1>", self._press)
        cv.tag_bind(tag, "<ButtonRelease-1>", self._release)

    def move_to(self, x, y):
        self.cv.move(self.tag, x - self.x, y - self.y)
        self.x, self.y = x, y

    def _paint(self, body, gloss):
        self.cv.itemconfigure(self.body, fill=body)
        self.cv.itemconfigure(self.gloss, fill=gloss)

    def _enter(self, _e):
        if not self.enabled:
            return
        self.inside = True
        self.cv.configure(cursor="hand2")
        self._paint(self.st["hbody"], self.st["hgloss"])

    def _leave(self, _e):
        self.inside = False
        self.cv.configure(cursor="")
        if self.enabled:
            self._paint(self.st["body"], self.st["gloss"])

    def _press(self, _e):
        if self.enabled:
            self._paint(_hmix(self.st["body"], "#000000", 0.25), _hmix(self.st["gloss"], "#000000", 0.2))

    def _release(self, _e):
        if not self.enabled:
            return
        self._paint(self.st["hbody"] if self.inside else self.st["body"],
                    self.st["hgloss"] if self.inside else self.st["gloss"])
        if self.inside:
            self.cmd()

    def set_enabled(self, flag, text=None):
        self.enabled = flag
        if text is not None:
            self.cv.itemconfigure(self.label, text=text)
        if flag:
            self._paint(self.st["body"], self.st["gloss"])
            self.cv.itemconfigure(self.label, fill=self.st["text"])
        else:
            self._paint("#27304f", "#323d62")
            self.cv.itemconfigure(self.label, fill="#8591b0")


# ───────────────────────── приложение ─────────────────────────

WELCOME = (
    "// PAWNO REWORK  by Fade\n"
    "//\n"
    "// ВАЖНО: открывай .pwn из папки мода (кнопка «Открыть»).\n"
    "// Компиляция идёт в той же папке, откуда открыт файл,\n"
    "// а готовый .amx появится рядом с .pwn.\n"
    "\n"
    "#include <a_samp>\n"
    "\n"
    "public OnGameModeInit()\n"
    "{\n"
    "\tprint(\"PAWNO REWORK готов к работе!\");\n"
    "\treturn 1;\n"
    "}\n"
)


class PawnoRework(tk.Tk):
    def __init__(self):
        super().__init__()
        self._init_fonts()
        self.title("%s — by %s" % (APP_NAME, AUTHOR))
        sw, sh = self.winfo_screenwidth(), self.winfo_screenheight()
        w, h = min(1120, sw - 60), min(720, sh - 100)
        self.geometry("%dx%d+%d+%d" % (w, h, max(0, (sw - w) // 2), max(0, (sh - h) // 3)))
        self.minsize(820, 520)
        self.configure(bg="#070a1e")

        self.current_file = None
        self.mod_dir = None
        self.encoding, self.bom, self.newline = "utf-8", False, "\r\n"
        self.dirty = False
        self._w = self._h = 0
        self._layout_job = self._hl_job = None
        self._big, self._hl_first, self._hl_last, self._total = False, 1, 0, 0
        self._compiling = False
        self._queue = queue.Queue()

        self._setup_style()
        self._build_ui()
        self.protocol("WM_DELETE_WINDOW", self._on_close)
        self._set_text(WELCOME)
        self._refresh_title()
        self._populate_files()
        self._log([("► Открой .pwn из папки мода и нажми Compile (F5).", "info")])

    # ---------- шрифты и стиль ----------

    def _init_fonts(self):
        global UI_FONT, MONO_FONT
        try:
            fams = set(tkfont.families(self))
        except tk.TclError:
            fams = set()
        if "Segoe UI" not in fams:
            UI_FONT = tkfont.nametofont("TkDefaultFont").actual("family")
        if "Consolas" not in fams:
            MONO_FONT = "Courier New" if "Courier New" in fams else "TkFixedFont"
        self.font_mono = tkfont.Font(family=MONO_FONT, size=12)

    def _setup_style(self):
        self._ttk_ok = False
        try:
            st = ttk.Style(self)
            st.theme_use("clam")
            for orient, sticky in (("Vertical", "ns"), ("Horizontal", "ew")):
                name = "Glass.%s.TScrollbar" % orient
                st.layout(name, [("%s.Scrollbar.trough" % orient, {
                    "sticky": sticky,
                    "children": [("%s.Scrollbar.thumb" % orient, {"expand": "1", "sticky": "nswe"})]})])
                st.configure(name, troughcolor=C["well"], background="#3f5890", bordercolor=C["well"],
                             lightcolor="#3f5890", darkcolor="#3f5890", relief="flat", gripcount=0)
                st.map(name, background=[("pressed", "#7596dd"), ("active", "#587bc4")],
                       lightcolor=[("pressed", "#7596dd"), ("active", "#587bc4")],
                       darkcolor=[("pressed", "#7596dd"), ("active", "#587bc4")])
            self._ttk_ok = True
        except tk.TclError:
            self._ttk_ok = False

    def _scrollbar(self, parent, orient, command):
        if self._ttk_ok:
            try:
                name = "Glass.%s.TScrollbar" % ("Vertical" if orient == "vertical" else "Horizontal")
                return ttk.Scrollbar(parent, orient=orient, command=command, style=name)
            except tk.TclError:
                pass
        return tk.Scrollbar(parent, orient=orient, command=command, bg="#3f5890",
                            troughcolor=C["well"], bd=0, highlightthickness=0, relief="flat")

    # ---------- построение интерфейса ----------

    def _build_ui(self):
        cv = tk.Canvas(self, highlightthickness=0, bd=0, bg="#070a1e")
        cv.pack(fill="both", expand=True)
        self.cv = cv

        nb = 40
        self.bands = [cv.create_rectangle(0, 0, 1, 1, width=0, fill=_hex(bg_at((i + 0.5) / nb)))
                      for i in range(nb)]
        self.orbs = []
        for rx, ry, rad, col in ORBS:
            base = bg_at(ry)
            ids = []
            for i in range(ORB_RINGS):
                k = 0.34 * ((i + 1) / float(ORB_RINGS)) ** 1.7
                ids.append(cv.create_oval(0, 0, 1, 1, width=0, fill=_hex(_mix(base, col, k))))
            self.orbs.append(((rx, ry, rad), ids))

        self.p_head = Panel(cv, r=22)
        self.p_side = Panel(cv, r=22)
        self.p_main = Panel(cv, r=22)

        # шапка: иконка + название + автор
        self.icon_shadow = poly(cv, rr(30, 34, 72, 76, 11), fill=C["shadow"], outline="")
        self.icon_body = poly(cv, rr(30, 29, 72, 71, 11), fill="#0a74ff", outline="#9bd0ff")
        self.icon_gloss = poly(cv, rr(32, 31, 70, 50, 8), fill="#5db2ff", outline="")
        cv.create_text(51, 51, text="P", fill="#ffffff", font=(UI_FONT, 19, "bold"))
        cv.create_text(89, 42, text=APP_NAME, anchor="w", fill="#0a3f9a", font=(UI_FONT, 19, "bold"))
        cv.create_text(88, 41, text=APP_NAME, anchor="w", fill="#f4f8ff", font=(UI_FONT, 19, "bold"))
        cv.create_text(89, 65, text="by %s" % AUTHOR, anchor="w", fill=C["accent"],
                       font=(UI_FONT, 10, "bold"))

        self.buttons = [
            GlassButton(cv, "+  Новый", self.new_file, BTN_GLASS, w=104),
            GlassButton(cv, "Открыть", self.open_file, BTN_GLASS, w=104),
            GlassButton(cv, "Сохранить", self.save_file, BTN_GLASS, w=112),
        ]
        self.btn_compile = GlassButton(cv, "▶  Compile", self.compile_file, BTN_PRIMARY, w=128)
        self.buttons.append(self.btn_compile)

        # боковая панель
        self.side_label = cv.create_text(0, 0, text="ФАЙЛЫ МОДА", anchor="w", fill="#7fa6d6",
                                         font=(UI_FONT, 9, "bold"))
        self.side_dir = cv.create_text(0, 0, text="папка не выбрана", anchor="w", fill=C["text"],
                                       font=(UI_FONT, 10, "bold"))
        self.list_frame = tk.Frame(cv, bg=C["well"], highlightthickness=1, highlightbackground=C["well_rim"])
        self.file_list = tk.Listbox(self.list_frame, bg=C["well"], fg="#cfe0ff", selectbackground="#0a6cff",
                                    selectforeground="#ffffff", relief="flat", bd=0, highlightthickness=0,
                                    activestyle="none", exportselection=False, font=(UI_FONT, 10))
        list_scroll = self._scrollbar(self.list_frame, "vertical", self.file_list.yview)
        self.file_list.configure(yscrollcommand=list_scroll.set)
        self.file_list.grid(row=0, column=0, sticky="nsew", padx=(4, 0), pady=4)
        list_scroll.grid(row=0, column=1, sticky="ns", pady=2)
        self.list_frame.grid_rowconfigure(0, weight=1)
        self.list_frame.grid_columnconfigure(0, weight=1)
        self.file_list.bind("<Double-Button-1>", self._open_selected)
        self.file_list.bind("<Return>", self._open_selected)
        self.list_win = cv.create_window(0, 0, window=self.list_frame, anchor="nw")

        self.p_hint = Panel(cv, fill="#3a3116", gloss="#4b3f1c", rim="#b8962f", r=14, shadow=False)
        self.hint_title = cv.create_text(0, 0, text=HINT_TITLE, anchor="w", fill="#ffd60a",
                                         font=(UI_FONT, 9, "bold"))
        self.hint_text = cv.create_text(0, 0, text=HINT_TEXT, anchor="nw", fill="#ffe9a8",
                                        font=(UI_FONT, 9), width=170)

        # основная панель: вкладка, редактор, лог
        self.p_tab = Panel(cv, fill="#1f3064", gloss="#2f4482", rim="#5f7fc0", r=11, shadow=False)
        self.tab_dot = cv.create_text(0, 0, text="●", anchor="w", fill="#30d158", font=(UI_FONT, 9))
        self.tab_name = cv.create_text(0, 0, text="untitled.pwn", anchor="w", fill="#e6f1ff",
                                       font=(UI_FONT, 10, "bold"))
        self.tab_kind = cv.create_text(0, 0, text="PAWN", anchor="e", fill="#5da7d6",
                                       font=(UI_FONT, 9, "bold"))

        self.edit_frame = tk.Frame(cv, bg=C["well"], highlightthickness=1, highlightbackground=C["well_rim"])
        self.text = tk.Text(
            self.edit_frame, bg=C["well"], fg=C["text"], insertbackground=C["accent"],
            selectbackground="#0a5fd0", selectforeground="#ffffff", inactiveselectbackground="#1b3d78",
            font=self.font_mono, wrap="none", undo=True, maxundo=400, bd=0, highlightthickness=0,
            padx=10, pady=8, insertwidth=2, tabs=(self.font_mono.measure(" " * 4),))
        vs = self._scrollbar(self.edit_frame, "vertical", self.text.yview)
        hs = self._scrollbar(self.edit_frame, "horizontal", self.text.xview)
        self._vs = vs
        self.text.configure(yscrollcommand=self._on_yscroll, xscrollcommand=hs.set)
        self.text.grid(row=0, column=0, sticky="nsew")
        vs.grid(row=0, column=1, sticky="ns", padx=(0, 1), pady=1)
        hs.grid(row=1, column=0, sticky="ew", padx=1, pady=(0, 1))
        self.edit_frame.grid_rowconfigure(0, weight=1)
        self.edit_frame.grid_columnconfigure(0, weight=1)
        self.edit_win = cv.create_window(0, 0, window=self.edit_frame, anchor="nw")

        self.log_label = cv.create_text(0, 0, text="ЛОГ КОМПИЛЯТОРА", anchor="w", fill="#7fa6d6",
                                        font=(UI_FONT, 9, "bold"))
        self.log_frame = tk.Frame(cv, bg=C["well"], highlightthickness=1, highlightbackground=C["well_rim"])
        self.log_text = tk.Text(self.log_frame, bg=C["well"], fg="#a9c5dc", font=(MONO_FONT, 10),
                                wrap="word", bd=0, highlightthickness=0, padx=10, pady=6, height=4,
                                state="disabled", cursor="arrow")
        log_scroll = self._scrollbar(self.log_frame, "vertical", self.log_text.yview)
        self.log_text.configure(yscrollcommand=log_scroll.set)
        self.log_text.grid(row=0, column=0, sticky="nsew")
        log_scroll.grid(row=0, column=1, sticky="ns", padx=(0, 1), pady=1)
        self.log_frame.grid_rowconfigure(0, weight=1)
        self.log_frame.grid_columnconfigure(0, weight=1)
        self.log_win = cv.create_window(0, 0, window=self.log_frame, anchor="nw")
        for tag, color in (("err", "#ff6b6b"), ("warn", "#ffd60a"), ("ok", "#30d158"),
                           ("info", "#7fc4ff"), ("dim", "#a9c5dc")):
            self.log_text.tag_configure(tag, foreground=color)

        self.status_id = cv.create_text(0, 0, text="Готово", anchor="w", fill="#8fa6c8", font=(UI_FONT, 9))
        self.pos_id = cv.create_text(0, 0, text="Ln 1, Col 1", anchor="e", fill="#8fa6c8", font=(UI_FONT, 9))

        self._configure_tags()
        self._bind_keys()
        cv.bind("<Configure>", self._on_configure)

    def _configure_tags(self):
        t = self.text
        t.tag_configure("comment", foreground="#7d8aa8")
        t.tag_configure("string", foreground="#5bd98a")
        t.tag_configure("char", foreground="#5bd98a")
        t.tag_configure("directive", foreground="#c58af9")
        t.tag_configure("callback", foreground="#f5d66b")
        t.tag_configure("keyword", foreground="#64d2ff")
        t.tag_configure("number", foreground="#ff9f0a")

    def _bind_keys(self):
        t = self.text
        t.bind("<<Modified>>", self._on_modified)
        t.bind("<KeyRelease>", self._update_pos)
        t.bind("<ButtonRelease-1>", self._update_pos)
        t.bind("<Return>", self._on_return)
        self.bind("<F5>", lambda e: self.compile_file())
        if os.name == "nt":
            # Горячие клавиши по коду клавиши — работают и в русской раскладке
            t.bind("<Control-KeyPress>", self._ctrl_win)
        else:
            t.bind("<Control-s>", lambda e: self._brk(self.save_file))
            t.bind("<Control-o>", lambda e: self._brk(self.open_file))
            t.bind("<Control-n>", lambda e: self._brk(self.new_file))
            t.bind("<Control-a>", lambda e: self._brk(self._select_all))

    @staticmethod
    def _brk(fn):
        fn()
        return "break"

    def _ctrl_win(self, e):
        k, t = e.keycode, self.text
        if k == 83:
            self.save_file()
        elif k == 79:
            self.open_file()
        elif k == 78:
            self.new_file()
        elif k == 65:
            self._select_all()
        elif k == 67:
            t.event_generate("<<Copy>>")
        elif k == 86:
            t.event_generate("<<Paste>>")
        elif k == 88:
            t.event_generate("<<Cut>>")
        elif k in (89, 90):
            try:
                t.edit_redo() if k == 89 else t.edit_undo()
            except tk.TclError:
                pass
        else:
            return None
        return "break"

    def _select_all(self):
        self.text.tag_add("sel", "1.0", "end-1c")

    # ---------- раскладка (перерисовка стекла при изменении размера) ----------

    def _on_configure(self, e):
        self._w, self._h = e.width, e.height
        if self._layout_job is None:
            self._layout_job = self.after(16, self._layout)

    def _layout(self):
        self._layout_job = None
        cv, W, H = self.cv, self._w, self._h
        if W < 200 or H < 200:
            return
        nb = len(self.bands)
        for i, b in enumerate(self.bands):
            cv.coords(b, 0, int(H * i / nb), W, int(H * (i + 1) / nb) + 1)
        for (rx, ry, rad), ids in self.orbs:
            cx, cy, big = rx * W, ry * H, rad * min(W, H) * 1.25
            for i, oid in enumerate(ids):
                r = big * (1 - i / float(len(ids)))
                cv.coords(oid, cx - r, cy - r, cx + r, cy + r)

        m = 16
        hx, hy, hw, hh = m, 14, W - 2 * m, 72
        self.p_head.place(hx, hy, hw, hh)
        bx = hx + hw - 18
        for b in reversed(self.buttons):
            bx -= b.w
            b.move_to(bx, hy + (hh - b.h) // 2)
            bx -= 10

        sx, sy, sw = m, hy + hh + 14, 232
        sh = H - sy - 40
        self.p_side.place(sx, sy, sw, sh)
        cv.coords(self.side_label, sx + 18, sy + 22)
        cv.coords(self.side_dir, sx + 18, sy + 42)
        hint_h = 96
        list_h = max(60, sh - 62 - hint_h - 24)
        cv.coords(self.list_win, sx + 12, sy + 60)
        cv.itemconfigure(self.list_win, width=sw - 24, height=list_h)
        hy2 = sy + sh - hint_h - 12
        self.p_hint.place(sx + 12, hy2, sw - 24, hint_h)
        cv.coords(self.hint_title, sx + 26, hy2 + 17)
        cv.coords(self.hint_text, sx + 26, hy2 + 32)
        cv.itemconfigure(self.hint_text, width=sw - 52)

        mx = sx + sw + 14
        mw, mh = W - mx - m, sh
        self.p_main.place(mx, sy, mw, mh)
        tab_w = max(120, min(360, mw - 110))
        self.p_tab.place(mx + 14, sy + 12, tab_w, 28)
        cv.coords(self.tab_dot, mx + 28, sy + 27)
        cv.coords(self.tab_name, mx + 44, sy + 27)
        cv.coords(self.tab_kind, mx + mw - 20, sy + 27)
        log_h = 120 if H >= 640 else 86
        log_y = sy + mh - log_h - 14
        edit_y = sy + 50
        edit_h = max(80, log_y - 30 - edit_y)
        cv.coords(self.edit_win, mx + 14, edit_y)
        cv.itemconfigure(self.edit_win, width=mw - 28, height=edit_h)
        cv.coords(self.log_label, mx + 18, log_y - 14)
        cv.coords(self.log_win, mx + 14, log_y)
        cv.itemconfigure(self.log_win, width=mw - 28, height=log_h)

        cv.coords(self.status_id, m + 10, H - 17)
        cv.coords(self.pos_id, W - m - 10, H - 17)

    # ---------- подсветка ----------

    def _on_modified(self, _e=None):
        if not self.text.edit_modified():
            return
        self.text.edit_modified(False)
        if not self.dirty:
            self.dirty = True
            self._refresh_title()
        self._schedule_highlight(300)

    def _schedule_highlight(self, delay=300):
        if self._hl_job is not None:
            self.after_cancel(self._hl_job)
        self._hl_job = self.after(delay, self._highlight)

    def _highlight(self):
        self._hl_job = None
        t = self.text
        total = int(t.index("end-1c").split(".")[0])
        self._total = total
        self._big = total > FULL_LIMIT
        if self._big:
            top = int(t.index("@0,0").split(".")[0])
            bot = int(t.index("@0,%d" % max(1, t.winfo_height())).split(".")[0])
            first, last = max(1, top - 150), min(total, bot + 60)
        else:
            first, last = 1, total
        start, end = "%d.0" % first, "%d.end" % last
        chunk = t.get(start, end)
        for tag in TAGS:
            t.tag_remove(tag, start, end)
        for tag, rng in highlight_ranges(chunk, first).items():
            for i in range(0, len(rng), 2000):
                t.tag_add(tag, *rng[i:i + 2000])
        self._hl_first, self._hl_last = first, last

    def _on_yscroll(self, first, last):
        self._vs.set(first, last)
        if not self._big:
            return
        t = self.text
        top = int(t.index("@0,0").split(".")[0])
        bot = int(t.index("@0,%d" % max(1, t.winfo_height())).split(".")[0])
        if (top < self._hl_first + 5 and self._hl_first > 1) or \
                (bot > self._hl_last - 5 and self._hl_last < self._total):
            self._schedule_highlight(80)

    def _on_return(self, _e):
        t = self.text
        if t.tag_ranges("sel"):
            t.delete("sel.first", "sel.last")
        line = t.get("insert linestart", "insert")
        indent = re.match(r"[ \t]*", line).group(0)
        if line.rstrip().endswith("{"):
            indent += "\t"
        t.insert("insert", "\n" + indent)
        t.see("insert")
        return "break"

    def _update_pos(self, _e=None):
        ln, col = self.text.index("insert").split(".")
        self.cv.itemconfigure(self.pos_id, text="Ln %s, Col %d" % (ln, int(col) + 1))

    # ---------- состояние окна ----------

    def _set_status(self, text):
        self.cv.itemconfigure(self.status_id, text=text)

    def _refresh_title(self):
        name = self.current_file.name if self.current_file else "untitled.pwn"
        self.title("%s%s — %s by %s" % ("*" if self.dirty else "", name, APP_NAME, AUTHOR))
        self.cv.itemconfigure(self.tab_name, text=name)
        self.cv.itemconfigure(self.tab_dot, fill="#ff9f0a" if self.dirty else "#30d158")

    def _set_text(self, value):
        t = self.text
        t.delete("1.0", "end")
        t.insert("1.0", value)
        t.edit_reset()
        t.edit_modified(False)
        self.dirty = False
        t.mark_set("insert", "1.0")
        t.see("1.0")
        self._highlight()
        self._update_pos()

    def _populate_files(self):
        self.file_list.delete(0, "end")
        if self.mod_dir is None:
            self.cv.itemconfigure(self.side_dir, text="папка не выбрана")
            return
        name = self.mod_dir.name or str(self.mod_dir)
        self.cv.itemconfigure(self.side_dir, text=name if len(name) <= 24 else name[:23] + "…")
        items = []
        try:
            with os.scandir(str(self.mod_dir)) as it:
                for entry in it:
                    low = entry.name.lower()
                    if low.endswith((".pwn", ".inc")) and entry.is_file():
                        items.append(entry.name)
        except OSError:
            return
        items.sort(key=lambda n: (not n.lower().endswith(".pwn"), n.lower()))
        for n in items[:500]:
            self.file_list.insert("end", n)

    def _open_selected(self, _e=None):
        sel = self.file_list.curselection()
        if sel and self.mod_dir is not None and self._confirm_discard():
            self._load_file(self.mod_dir / self.file_list.get(sel[0]))

    # ---------- файлы ----------

    def _confirm_discard(self):
        if not self.dirty:
            return True
        answer = messagebox.askyesnocancel(APP_NAME, "Сохранить изменения в файле?")
        if answer is None:
            return False
        return self._save_current() if answer else True

    def new_file(self):
        if not self._confirm_discard():
            return
        self.current_file = None
        self.encoding, self.bom, self.newline = "utf-8", False, "\r\n"
        self._set_text("")
        self._refresh_title()
        self._set_status("Новый файл — сохрани его в папку мода")

    def open_file(self):
        if not self._confirm_discard():
            return
        kw = {}
        if self.mod_dir is not None and self.mod_dir.is_dir():
            kw["initialdir"] = str(self.mod_dir)
        path = filedialog.askopenfilename(
            title="Открой .pwn из папки мода",
            filetypes=[("Pawn source", "*.pwn *.inc"), ("Все файлы", "*.*")], **kw)
        if path:
            self._load_file(Path(path))

    def _load_file(self, path):
        try:
            data = path.read_bytes()
        except OSError as exc:
            messagebox.showerror(APP_NAME, str(exc))
            return
        text, self.encoding, self.bom, self.newline = decode_source(data)
        self.current_file = path
        self.mod_dir = path.parent
        self._set_text(text)
        self._refresh_title()
        self._populate_files()
        self._set_status("Открыт: %s   •   компиляция пойдёт в: %s" % (path.name, path.parent))

    def save_file(self):
        self._save_current()

    def _save_current(self):
        if self.current_file is None:
            kw = {}
            if self.mod_dir is not None and self.mod_dir.is_dir():
                kw["initialdir"] = str(self.mod_dir)
            name = filedialog.asksaveasfilename(
                title="Сохрани .pwn в папку мода", defaultextension=".pwn",
                filetypes=[("Pawn source", "*.pwn"), ("Все файлы", "*.*")], **kw)
            if not name:
                return False
            self.current_file = Path(name)
            self.mod_dir = self.current_file.parent
        data = self.text.get("1.0", "end-1c").replace("\n", self.newline)
        try:
            raw = data.encode(self.encoding)
        except UnicodeEncodeError:
            raw, self.encoding = data.encode("utf-8"), "utf-8"
        if self.bom and self.encoding == "utf-8":
            raw = BOM + raw
        try:
            self.current_file.write_bytes(raw)
        except OSError as exc:
            messagebox.showerror(APP_NAME, str(exc))
            return False
        self.dirty = False
        self._refresh_title()
        self._populate_files()
        self._set_status("Сохранено: %s" % self.current_file)
        return True

    def _on_close(self):
        if self._confirm_discard():
            self.destroy()

    # ---------- лог и компиляция ----------

    def _log(self, lines):
        t = self.log_text
        t.configure(state="normal")
        t.delete("1.0", "end")
        for i, (line, tag) in enumerate(lines):
            if i >= LOG_MAX_LINES:
                t.insert("end", "… вывод обрезан (%d строк)\n" % len(lines), "dim")
                break
            t.insert("end", line + "\n", tag)
        t.configure(state="disabled")
        t.see("end")

    def compile_file(self):
        if self._compiling:
            return
        if self.current_file is None:
            messagebox.showinfo(
                APP_NAME,
                "Сначала открой .pwn из папки мода (кнопка «Открыть»).\n\n"
                "Компиляция идёт в папке этого файла, а .amx появится рядом с ним.")
            return
        if not self._save_current():
            return
        compiler = resource_path("pawno/pawncc.exe")
        if not compiler.exists():
            self._log([("ERROR: pawncc.exe не найден в комплекте приложения.", "err")])
            return
        src = self.current_file
        cwd = src.parent
        incs = include_dirs(cwd, resource_path("pawno/include"))
        cmd = [str(compiler), src.name] + ["-i" + d for d in incs]
        self._compiling = True
        self.btn_compile.set_enabled(False, "Компиляция…")
        self._set_status("Компиляция в папке: %s" % cwd)
        self._log([("► Папка мода: %s" % cwd, "info"), ("► pawncc %s" % src.name, "info")])
        threading.Thread(target=self._compile_worker, args=(cmd, cwd, src), daemon=True).start()
        self.after(80, self._poll_compile)

    def _compile_worker(self, cmd, cwd, src):
        t0 = time.time()
        code, out = -1, ""
        try:
            kw = {"creationflags": 0x08000000} if os.name == "nt" else {}  # без окна консоли
            r = subprocess.run(cmd, cwd=str(cwd), stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                               timeout=120, **kw)
            code, out = r.returncode, decode_output(r.stdout)
        except subprocess.TimeoutExpired:
            out = "Компилятор не ответил за 120 секунд."
        except Exception as exc:  # noqa: BLE001
            out = "Ошибка запуска компилятора: %s" % exc
        self._queue.put((code, out, t0, src))

    def _poll_compile(self):
        try:
            code, out, t0, src = self._queue.get_nowait()
        except queue.Empty:
            self.after(80, self._poll_compile)
            return
        self._compiling = False
        self.btn_compile.set_enabled(True, "▶  Compile")
        lines = [("► Папка мода: %s" % src.parent, "info"), ("► pawncc %s" % src.name, "info")]
        for raw in out.strip().splitlines():
            if raw.strip():
                lines.append((raw.rstrip(), classify_line(raw)))
        amx = src.with_suffix(".amx")
        fresh = False
        try:
            fresh = amx.exists() and amx.stat().st_mtime >= t0 - 2
        except OSError:
            pass
        took = time.time() - t0
        if code == 0 and fresh:
            kb = amx.stat().st_size / 1024.0
            lines.append(("✓ Готово за %.1f с: %s (%.1f КБ) — лежит рядом с .pwn" % (took, amx.name, kb), "ok"))
            self._set_status("Компиляция завершена — %s" % amx)
        elif code == 0:
            lines.append(("! Компилятор завершился без ошибок, но свежий .amx не найден", "warn"))
            self._set_status("Проверь лог компиляции")
        else:
            lines.append(("✗ Компиляция не удалась (код %d)" % code, "err"))
            self._set_status("Ошибки компиляции")
        self._log(lines)


def main():
    PawnoRework().mainloop()


if __name__ == "__main__":
    main()
