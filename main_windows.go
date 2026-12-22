package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	pRegisterClassEx      = user32.NewProc("RegisterClassExW")
	pCreateWindowEx       = user32.NewProc("CreateWindowExW")
	pDefWindowProc        = user32.NewProc("DefWindowProcW")
	pDestroyWindow        = user32.NewProc("DestroyWindow")
	pShowWindow           = user32.NewProc("ShowWindow")
	pUpdateWindow         = user32.NewProc("UpdateWindow")
	pGetMessage           = user32.NewProc("GetMessageW")
	pTranslateMessage     = user32.NewProc("TranslateMessage")
	pDispatchMessage      = user32.NewProc("DispatchMessageW")
	pPostQuitMessage      = user32.NewProc("PostQuitMessage")
	pPostMessage          = user32.NewProc("PostMessageW")
	pBeginPaint           = user32.NewProc("BeginPaint")
	pEndPaint             = user32.NewProc("EndPaint")
	pGetClientRect        = user32.NewProc("GetClientRect")
	pGetWindowRect        = user32.NewProc("GetWindowRect")
	pInvalidateRect       = user32.NewProc("InvalidateRect")
	pLoadCursor           = user32.NewProc("LoadCursorW")
	pSetCursor            = user32.NewProc("SetCursor")
	pLoadIcon             = user32.NewProc("LoadIconW")
	pSetCapture           = user32.NewProc("SetCapture")
	pReleaseCapture       = user32.NewProc("ReleaseCapture")
	pGetKeyState          = user32.NewProc("GetKeyState")
	pSetWindowText        = user32.NewProc("SetWindowTextW")
	pSetTimer             = user32.NewProc("SetTimer")
	pScreenToClient       = user32.NewProc("ScreenToClient")
	pSetWindowPos         = user32.NewProc("SetWindowPos")
	pIsZoomed             = user32.NewProc("IsZoomed")
	pIsIconic             = user32.NewProc("IsIconic")
	pOpenClipboard        = user32.NewProc("OpenClipboard")
	pCloseClipboard       = user32.NewProc("CloseClipboard")
	pEmptyClipboard       = user32.NewProc("EmptyClipboard")
	pGetClipboardData     = user32.NewProc("GetClipboardData")
	pSetClipboardData     = user32.NewProc("SetClipboardData")
	pGetDpiForWindow      = user32.NewProc("GetDpiForWindow")
	pGetDC                = user32.NewProc("GetDC")
	pReleaseDC            = user32.NewProc("ReleaseDC")
	pMessageBox           = user32.NewProc("MessageBoxW")
	pGetDoubleClick       = user32.NewProc("GetDoubleClickTime")
	pGetForegroundWindow  = user32.NewProc("GetForegroundWindow")
	pSystemParametersInfo = user32.NewProc("SystemParametersInfoW")

	pCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	pCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pDeleteObject       = gdi32.NewProc("DeleteObject")
	pBitBlt             = gdi32.NewProc("BitBlt")
	pGdiFlush           = gdi32.NewProc("GdiFlush")
	pTextOut            = gdi32.NewProc("TextOutW")
	pSetTextColor       = gdi32.NewProc("SetTextColor")
	pSetBkMode          = gdi32.NewProc("SetBkMode")
	pCreateFont         = gdi32.NewProc("CreateFontW")
	pTextExtent         = gdi32.NewProc("GetTextExtentPoint32W")
	pGetTextMetrics     = gdi32.NewProc("GetTextMetricsW")

	pGlobalAlloc  = kernel32.NewProc("GlobalAlloc")
	pGlobalFree   = kernel32.NewProc("GlobalFree")
	pGlobalLock   = kernel32.NewProc("GlobalLock")
	pGlobalUnlock = kernel32.NewProc("GlobalUnlock")
	pGlobalSize   = kernel32.NewProc("GlobalSize")
	pModuleHandle = kernel32.NewProc("GetModuleHandleW")
	pTickCount    = kernel32.NewProc("GetTickCount")
	pRtlMove      = kernel32.NewProc("RtlMoveMemory")

	pGetOpenFileName = comdlg32.NewProc("GetOpenFileNameW")
	pGetSaveFileName = comdlg32.NewProc("GetSaveFileNameW")
	pChooseFont      = comdlg32.NewProc("ChooseFontW")

	pShellExecute    = shell32.NewProc("ShellExecuteW")
	pShChangeNotify  = shell32.NewProc("SHChangeNotify")
	pDragAccept      = shell32.NewProc("DragAcceptFiles")
	pDragQueryFile   = shell32.NewProc("DragQueryFileW")
	pDragFinish      = shell32.NewProc("DragFinish")
	pRegCreateKeyEx  = advapi32.NewProc("RegCreateKeyExW")
	pRegSetValueEx   = advapi32.NewProc("RegSetValueExW")
	pRegQueryValueEx = advapi32.NewProc("RegQueryValueExW")
	pRegOpenKeyEx    = advapi32.NewProc("RegOpenKeyExW")
	pRegDeleteValue  = advapi32.NewProc("RegDeleteValueW")
	pRegCloseKey     = advapi32.NewProc("RegCloseKey")
	pDwmSetAttr      = dwmapi.NewProc("DwmSetWindowAttribute")
)

type point struct{ X, Y int32 }
type winRect struct{ L, T, R, B int32 }

type wndClassEx struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSm                             uintptr
}

type winMsg struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             point
	Private        uint32
}

type paintStruct struct {
	Hdc             uintptr
	Erase           int32
	Paint           winRect
	Restore, Update int32
	Reserved        [32]byte
}

type bitmapInfo struct {
	Size             uint32
	Width, Height    int32
	Planes, BitCount uint16
	Compression      uint32
	SizeImage        uint32
	XPPM, YPPM       int32
	ClrUsed, ClrImp  uint32
	Colors           [1]uint32
}

type textMetric struct {
	Height, Ascent, Descent, IntLead, ExtLead, AveWidth, MaxWidth, Weight, Overhang, AspectX, AspectY int32
	First, Last, Default, Break                                                                       uint16
	Italic, Underlined, StruckOut, Pitch, CharSet                                                     byte
}

type logFont struct {
	Height, Width, Escapement, Orientation, Weight                                              int32
	Italic, Underline, StrikeOut, CharSet, OutPrecision, ClipPrecision, Quality, PitchAndFamily byte
	FaceName                                                                                    [32]uint16
}

type chooseFont struct {
	Size           uint32
	Owner, DC      uintptr
	LogFont        *logFont
	PointSize      int32
	Flags          uint32
	Colors         uint32
	CustData, Hook uintptr
	Template       *uint16
	Instance       uintptr
	Style          *uint16
	FontType       uint16
	_              uint16
	SizeMin        int32
	SizeMax        int32
}

type openFileName struct {
	Size                 uint32
	Owner, Instance      uintptr
	Filter, CustomFilter *uint16
	MaxCustFilter        uint32
	FilterIndex          uint32
	File                 *uint16
	MaxFile              uint32
	FileTitle            *uint16
	MaxFileTitle         uint32
	InitialDir, Title    *uint16
	Flags                uint32
	FileOffset, FileExt  uint16
	DefExt               *uint16
	CustData, Hook       uintptr
	Template             *uint16
	PvReserved           uintptr
	DwReserved, FlagsEx  uint32
}

func u16(s string) *uint16 {
	b := utf16.Encode([]rune(s))
	b = append(b, 0)
	return &b[0]
}

const (
	wmDestroy         = 0x0002
	wmSize            = 0x0005
	wmPaint           = 0x000F
	wmClose           = 0x0010
	wmQueryEndSession = 0x0011
	wmEraseBkgnd      = 0x0014
	wmSetCursor       = 0x0020
	wmGetMinMaxInfo   = 0x0024
	wmKeyDown         = 0x0100
	wmChar            = 0x0102
	wmSysKeyDown      = 0x0104
	wmTimer           = 0x0113
	wmMouseMove       = 0x0200
	wmLButtonDown     = 0x0201
	wmLButtonUp       = 0x0202
	wmLButtonDblClk   = 0x0203
	wmRButtonDown     = 0x0204
	wmMouseWheel      = 0x020A
	wmMouseHWheel     = 0x020E
	wmCaptureChanged  = 0x0215
	wmDropFiles       = 0x0233
	wmDpiChanged      = 0x02E0
	wmApp             = 0x8000
)

type winPlatform struct {
	hwnd, memDC, bmp uintptr
	app              *App
	surf             Surface
	fonts            [5]uintptr
	heights          [5]int
	widths           [5]map[string]int
	dpi              int
	editName         string
	editSize         int
	cursors          [5]uintptr
	cursor           int
	posts            chan func()
	dirty, gdiDirty  bool
	highSurr         rune
	lastClick        uint32
	lastPt           point
	clicks           int
	wheelRest        int
}

var wp *winPlatform

func (w *winPlatform) Scale() float64 { return float64(w.dpi) / 96 }

func (w *winPlatform) makeFont(face string, px, weight int, mono bool) uintptr {
	pitch := uintptr(0)
	if mono {
		pitch = 1 // FIXED_PITCH
	}
	// DEFAULT_CHARSET, CLEARTYPE_QUALITY
	h, _, _ := pCreateFont.Call(uintptr(-px), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, pitch,
		uintptr(unsafe.Pointer(u16(face))))
	return h
}

func (w *winPlatform) setFont(f Font, h uintptr) {
	pSelectObject.Call(w.memDC, h)
	if w.fonts[f] != 0 {
		pDeleteObject.Call(w.fonts[f])
	}
	w.fonts[f] = h
	var tm textMetric
	pGetTextMetrics.Call(w.memDC, uintptr(unsafe.Pointer(&tm)))
	w.heights[f] = int(tm.Height)
	w.widths[f] = map[string]int{}
}

func (w *winPlatform) buildFonts() {
	px := func(v int) int { return v * w.dpi / 96 }
	w.setFont(fUI, w.makeFont("Segoe UI", px(14), 400, false))
	w.setFont(fBold, w.makeFont("Segoe UI", px(14), 600, false))
	w.setFont(fTitle, w.makeFont("Segoe UI", px(19), 700, false))
	w.setFont(fSmall, w.makeFont("Segoe UI", px(13), 400, false))
	w.SetEditorFont(w.editName, w.editSize)
}

func (w *winPlatform) SetEditorFont(name string, size int) {
	w.editName, w.editSize = name, size
	w.setFont(fMono, w.makeFont(name, size*w.dpi/72, 400, true))
}

func (w *winPlatform) TextWidth(s string, f Font) int {
	if s == "" {
		return 0
	}
	if v, ok := w.widths[f][s]; ok {
		return v
	}
	u := utf16.Encode([]rune(s))
	var sz point
	pSelectObject.Call(w.memDC, w.fonts[f])
	pTextExtent.Call(w.memDC, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)), uintptr(unsafe.Pointer(&sz)))
	if len(w.widths[f]) > 4000 {
		w.widths[f] = map[string]int{}
	}
	w.widths[f][s] = int(sz.X)
	return int(sz.X)
}

func (w *winPlatform) LineHeight(f Font) int { return w.heights[f] }

func (w *winPlatform) Text(x, y int, s string, f Font, c Color) {
	if s == "" {
		return
	}
	u := utf16.Encode([]rune(s))
	c = gray(c)
	pSelectObject.Call(w.memDC, w.fonts[f])
	pSetTextColor.Call(w.memDC, uintptr((c>>16&255)|(c&0xFF00)|(c&255)<<16))
	pTextOut.Call(w.memDC, uintptr(x), uintptr(y), uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)))
	w.gdiDirty = true
}

func (w *winPlatform) flush() {
	if w.gdiDirty {
		pGdiFlush.Call()
		w.gdiDirty = false
	}
}

func (w *winPlatform) Invalidate() {
	w.dirty = true
	pInvalidateRect.Call(w.hwnd, 0, 0)
}

func (w *winPlatform) SetCursor(c int) {
	w.cursor = c
	pSetCursor.Call(w.cursors[c])
}

func (w *winPlatform) SetTitle(s string) {
	pSetWindowText.Call(w.hwnd, uintptr(unsafe.Pointer(u16(s))))
}

func (w *winPlatform) ClipGet() string {
	if r, _, _ := pOpenClipboard.Call(w.hwnd); r == 0 {
		return ""
	}
	defer pCloseClipboard.Call()
	h, _, _ := pGetClipboardData.Call(13) // CF_UNICODETEXT
	if h == 0 {
		return ""
	}
	size, _, _ := pGlobalSize.Call(h)
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 || size < 2 {
		return ""
	}
	defer pGlobalUnlock.Call(h)
	buf := make([]uint16, size/2)
	pRtlMove.Call(uintptr(unsafe.Pointer(&buf[0])), p, uintptr(len(buf)*2))
	return syscall.UTF16ToString(buf)
}

func (w *winPlatform) ClipSet(s string) {
	if r, _, _ := pOpenClipboard.Call(w.hwnd); r == 0 {
		return
	}
	defer pCloseClipboard.Call()
	pEmptyClipboard.Call()
	u := append(utf16.Encode([]rune(s)), 0)
	h, _, _ := pGlobalAlloc.Call(2, uintptr(len(u)*2)) // GMEM_MOVEABLE
	if h == 0 {
		return
	}
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		pGlobalFree.Call(h)
		return
	}
	pRtlMove.Call(p, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)*2))
	pGlobalUnlock.Call(h)
	if r, _, _ := pSetClipboardData.Call(13, h); r == 0 {
		pGlobalFree.Call(h)
	}
}

func (w *winPlatform) FileDialog(save bool, dir, name string) (string, bool) {
	pReleaseCapture.Call() // иначе клики в системном окне могут не проходить
	buf := make([]uint16, 4096)
	copy(buf, utf16.Encode([]rune(name)))
	filter := utf16.Encode([]rune("PAWN (*.pwn, *.inc)\x00*.pwn;*.inc\x00Все файлы (*.*)\x00*.*\x00\x00"))
	o := openFileName{Owner: w.hwnd, Filter: &filter[0], FilterIndex: 1, File: &buf[0], MaxFile: uint32(len(buf)),
		DefExt: u16("pwn")}
	o.Size = uint32(unsafe.Sizeof(o))
	if dir != "" {
		o.InitialDir = u16(dir)
	}
	// EXPLORER | NOCHANGEDIR | HIDEREADONLY
	o.Flags = 0x00080000 | 0x8 | 0x4
	proc := pGetOpenFileName
	if save {
		o.Flags |= 0x2 // OVERWRITEPROMPT
		proc = pGetSaveFileName
	} else {
		o.Flags |= 0x1000 // FILEMUSTEXIST
	}
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(&o)))
	w.Invalidate()
	if r == 0 {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

func (w *winPlatform) FontDialog(name string, size int) (string, int, bool) {
	pReleaseCapture.Call()
	lf := logFont{Height: int32(-size * w.dpi / 72), Weight: 400, CharSet: 1}
	copy(lf.FaceName[:31], utf16.Encode([]rune(name)))
	// SCREENFONTS | INITTOLOGFONTSTRUCT | FIXEDPITCHONLY | FORCEFONTEXIST | NOVERTFONTS
	cf := chooseFont{Owner: w.hwnd, LogFont: &lf, Flags: 0x1 | 0x40 | 0x4000 | 0x10000 | 0x01000000}
	cf.Size = uint32(unsafe.Sizeof(cf))
	r, _, _ := pChooseFont.Call(uintptr(unsafe.Pointer(&cf)))
	w.Invalidate()
	if r == 0 {
		return "", 0, false
	}
	return syscall.UTF16ToString(lf.FaceName[:]), int(cf.PointSize) / 10, true
}

// ───── реестр: привязка .pwn (только для текущего пользователя) ─────

const (
	hkcu   = uintptr(0x80000001)
	progID = "PawnoRework.pwn"
)

func regSet(path, value string) error {
	var key uintptr
	r, _, _ := pRegCreateKeyEx.Call(hkcu, uintptr(unsafe.Pointer(u16(path))), 0, 0, 0, 0x20006, 0,
		uintptr(unsafe.Pointer(&key)), 0)
	if r != 0 {
		return syscall.Errno(r)
	}
	defer pRegCloseKey.Call(key)
	u := append(utf16.Encode([]rune(value)), 0)
	r, _, _ = pRegSetValueEx.Call(key, 0, 0, 1, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)*2))
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

func regGet(path string) string {
	var key uintptr
	if r, _, _ := pRegOpenKeyEx.Call(hkcu, uintptr(unsafe.Pointer(u16(path))), 0, 0x20019, uintptr(unsafe.Pointer(&key))); r != 0 {
		return ""
	}
	defer pRegCloseKey.Call(key)
	buf := make([]uint16, 1024)
	n := uint32(len(buf) * 2)
	if r, _, _ := pRegQueryValueEx.Call(key, 0, 0, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func (w *winPlatform) Associated() bool { return regGet(`Software\Classes\.pwn`) == progID }

func (w *winPlatform) Associate(on bool) error {
	if !on {
		var key uintptr
		if r, _, _ := pRegOpenKeyEx.Call(hkcu, uintptr(unsafe.Pointer(u16(`Software\Classes\.pwn`))), 0, 0x20006,
			uintptr(unsafe.Pointer(&key))); r != 0 {
			return syscall.Errno(r)
		}
		pRegDeleteValue.Call(key, 0)
		pRegCloseKey.Call(key)
	} else {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		for _, kv := range [][2]string{
			{`Software\Classes\` + progID, "PAWN script"},
			{`Software\Classes\` + progID + `\DefaultIcon`, exe + ",0"},
			{`Software\Classes\` + progID + `\shell\open\command`, `"` + exe + `" "%1"`},
			{`Software\Classes\.pwn`, progID},
		} {
			kv := kv
			_ = kv
			if err := regSet(kv[0], kv[1]); err != nil {
				return err
			}
		}
	}
	pShChangeNotify.Call(0x08000000, 0, 0, 0)
	return nil
}

func (w *winPlatform) Launch(exe, params, dir string) error {
	var par *uint16
	if params != "" {
		par = u16(params)
	}
	r, _, _ := pShellExecute.Call(w.hwnd, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(exe))),
		uintptr(unsafe.Pointer(par)), uintptr(unsafe.Pointer(u16(dir))), 1)
	if r <= 32 {
		return errors.New("Windows вернула код " + itoa(int(r)) + " (файл не найден или нет доступа)")
	}
	return nil
}

func (w *winPlatform) Post(f func()) {
	w.posts <- f
	pPostMessage.Call(w.hwnd, wmApp, 0, 0)
}

func (w *winPlatform) Quit() {
	w.saveWindow()
	w.app.saveSettings()
	pDestroyWindow.Call(w.hwnd)
}

// ───── окно ─────

func (w *winPlatform) resize() {
	var rc winRect
	pGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&rc)))
	cw, ch := int(rc.R), int(rc.B)
	if cw <= 0 || ch <= 0 || (cw == w.surf.W && ch == w.surf.H) {
		return
	}
	w.flush()
	bi := bitmapInfo{Width: int32(cw), Height: int32(-ch), Planes: 1, BitCount: 32}
	bi.Size = 40
	var bits unsafe.Pointer
	bmp, _, _ := pCreateDIBSection.Call(w.memDC, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		return
	}
	pSelectObject.Call(w.memDC, bmp)
	if w.bmp != 0 {
		pDeleteObject.Call(w.bmp)
	}
	w.bmp = bmp
	w.surf.W, w.surf.H = cw, ch
	w.surf.Pix = unsafe.Slice((*uint32)(bits), cw*ch)
	w.Invalidate()
}

func (w *winPlatform) paint() {
	var ps paintStruct
	dc, _, _ := pBeginPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps)))
	if w.surf.Pix != nil {
		if w.dirty {
			w.dirty = false
			w.app.Draw()
			w.flush()
		}
		pBitBlt.Call(dc, 0, 0, uintptr(w.surf.W), uintptr(w.surf.H), w.memDC, 0, 0, 0x00CC0020)
	}
	pEndPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps)))
}

func keyDown(vk int) bool {
	r, _, _ := pGetKeyState.Call(uintptr(vk))
	return int16(r) < 0
}

func (w *winPlatform) saveWindow() {
	set := &w.app.set
	if z, _, _ := pIsIconic.Call(w.hwnd); z != 0 {
		return
	}
	z, _, _ := pIsZoomed.Call(w.hwnd)
	set.WinMax = z != 0
	if z == 0 {
		var rc winRect
		pGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&rc)))
		set.WinW, set.WinH = int(rc.R-rc.L)*96/w.dpi, int(rc.B-rc.T)*96/w.dpi
	}
}

func (w *winPlatform) click(x, y int) int {
	t, _, _ := pTickCount.Call()
	now := uint32(t)
	d, _, _ := pGetDoubleClick.Call()
	dx, dy := int32(x)-w.lastPt.X, int32(y)-w.lastPt.Y
	if now-w.lastClick <= uint32(d) && dx*dx+dy*dy <= 25 {
		w.clicks++
	} else {
		w.clicks = 1
	}
	w.lastClick, w.lastPt = now, point{int32(x), int32(y)}
	return w.clicks
}

func wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	w := wp
	def := func() uintptr {
		r, _, _ := pDefWindowProc.Call(hwnd, msg, wParam, lParam)
		return r
	}
	if w == nil || w.hwnd != hwnd || w.app == nil {
		return def()
	}
	a := w.app
	x, y := int(int16(lParam)), int(int16(lParam>>16))
	switch msg {
	case wmPaint:
		w.paint()
		return 0
	case wmEraseBkgnd:
		return 1
	case wmSize:
		w.resize()
		return 0
	case wmSetCursor:
		if lParam&0xFFFF == 1 { // клиентская область
			pSetCursor.Call(w.cursors[w.cursor])
			return 1
		}
	case wmGetMinMaxInfo:
		var mm [5]point
		pRtlMove.Call(uintptr(unsafe.Pointer(&mm)), lParam, unsafe.Sizeof(mm))
		mm[3] = point{int32(760 * w.dpi / 96), int32(500 * w.dpi / 96)}
		pRtlMove.Call(lParam, uintptr(unsafe.Pointer(&mm)), unsafe.Sizeof(mm))
		return 0
	case wmLButtonDown, wmLButtonDblClk:
		pSetCapture.Call(hwnd)
		a.MouseDown(x, y, 0, w.click(x, y), keyDown(0x10))
		return 0
	case wmRButtonDown:
		a.MouseDown(x, y, 1, 1, false)
		return 0
	case wmLButtonUp:
		a.MouseUp()
		pReleaseCapture.Call()
		return 0
	case wmCaptureChanged:
		a.MouseUp()
		return 0
	case wmMouseMove:
		a.MouseMove(x, y)
		return 0
	case wmMouseWheel, wmMouseHWheel:
		p := point{int32(x), int32(y)}
		pScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&p)))
		w.wheelRest += int(int16(wParam >> 16))
		d := w.wheelRest / 120
		w.wheelRest -= d * 120
		horiz := msg == wmMouseHWheel
		if horiz {
			d = -d
		}
		if d != 0 {
			a.Wheel(int(p.X), int(p.Y), d, horiz || keyDown(0x10))
		}
		return 0
	case wmKeyDown:
		ctrl := keyDown(0x11) && !keyDown(0x12) // AltGr — это не Ctrl
		a.Key(int(wParam), ctrl, keyDown(0x10))
		return 0
	case wmSysKeyDown:
		if wParam == 0x79 { // F10
			return 0
		}
	case wmChar:
		if keyDown(0x11) && !keyDown(0x12) { // Ctrl+Space и т.п. не печатают
			return 0
		}
		r := rune(wParam)
		if r >= 0xD800 && r < 0xDC00 {
			w.highSurr = r
			return 0
		}
		if r >= 0xDC00 && r < 0xE000 {
			r = utf16.DecodeRune(w.highSurr, r)
		}
		a.Char(r)
		return 0
	case wmTimer:
		// в фоне и свёрнутым окно не перерисовываем — не грузим процессор
		if f, _, _ := pGetForegroundWindow.Call(); f == hwnd {
			a.Tick()
		}
		return 0
	case wmApp:
		for {
			select {
			case f := <-w.posts:
				f()
				continue
			default:
			}
			return 0
		}
	case wmDropFiles:
		buf := make([]uint16, 4096)
		n, _, _ := pDragQueryFile.Call(wParam, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		pDragFinish.Call(wParam)
		if n > 0 {
			a.Drop(syscall.UTF16ToString(buf))
		}
		return 0
	case wmDpiChanged:
		var rc winRect
		pRtlMove.Call(uintptr(unsafe.Pointer(&rc)), lParam, unsafe.Sizeof(rc))
		w.dpi = int(wParam & 0xFFFF)
		w.buildFonts()
		a.bg = nil
		pSetWindowPos.Call(hwnd, 0, uintptr(rc.L), uintptr(rc.T), uintptr(rc.R-rc.L), uintptr(rc.B-rc.T), 0x14)
		w.Invalidate()
		return 0
	case wmClose:
		w.saveWindow()
		a.CloseRequest()
		return 0
	case wmQueryEndSession:
		if a.buf.Modified() {
			a.CloseRequest()
			return 0
		}
		w.saveWindow()
		a.saveSettings()
		return 1
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	return def()
}

func paths() (dir, settings string) {
	exe, err := os.Executable()
	if err != nil {
		exe = os.Args[0]
	}
	dir = filepath.Dir(exe)
	settings = filepath.Join(dir, "settings.ini")
	// если рядом с программой писать нельзя — настройки уходят в AppData
	f, err := os.OpenFile(settings, os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		if base, e := os.UserConfigDir(); e == nil {
			os.MkdirAll(filepath.Join(base, "PawnoRework"), 0o755)
			settings = filepath.Join(base, "PawnoRework", "settings.ini")
		}
	} else {
		f.Close()
	}
	return
}

func fatal(s string) {
	pMessageBox.Call(0, uintptr(unsafe.Pointer(u16(s))), uintptr(unsafe.Pointer(u16(appTitle))), 0x10)
	os.Exit(1)
}

func main() {
	runtime.LockOSThread()
	w := &winPlatform{posts: make(chan func(), 16), dpi: 96, editName: "Consolas", editSize: 11}
	wp = w
	open := ""
	if len(os.Args) > 1 {
		open, _ = filepath.Abs(os.Args[1])
	}
	dir, setPath := paths()

	inst, _, _ := pModuleHandle.Call(0)
	icon, _, _ := pLoadIcon.Call(inst, 1)
	for i, id := range []uintptr{32512, 32513, 32649, 32644, 32645} {
		i := i
		_ = i
		id := id
		_ = id
		w.cursors[i], _, _ = pLoadCursor.Call(0, id)
	}
	class := u16("PawnoReworkWindow")
	wc := wndClassEx{Style: 0x8, WndProc: syscall.NewCallback(wndProc), Instance: inst, Icon: icon, IconSm: icon,
		ClassName: class}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		fatal("RegisterClassEx: " + err.Error())
	}
	const useDefault = uintptr(0x80000000)
	hwnd, _, err := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(u16(appTitle))),
		0x00CF0000, useDefault, useDefault, 1000, 700, 0, 0, inst, 0)
	if hwnd == 0 {
		fatal("CreateWindow: " + err.Error())
	}
	w.hwnd = hwnd
	if pGetDpiForWindow.Find() == nil {
		if d, _, _ := pGetDpiForWindow.Call(hwnd); d != 0 {
			w.dpi = int(d)
		}
	}
	screen, _, _ := pGetDC.Call(0)
	w.memDC, _, _ = pCreateCompatibleDC.Call(screen)
	pReleaseDC.Call(0, screen)
	pSetBkMode.Call(w.memDC, 1) // TRANSPARENT
	w.surf.Flush = w.flush
	w.buildFonts()

	app := NewApp(w, &w.surf, dir, setPath)
	w.app = app
	app.Start(open)

	// тёмный заголовок окна (на старых Windows вызовы просто ничего не делают)
	if pDwmSetAttr.Find() == nil {
		for _, kv := range [][2]uint32{{20, 1}, {33, 2}, {35, 0x00301A14}, {36, 0x00FFFFFF}} {
			kv := kv
			_ = kv
			v := kv[1]
			pDwmSetAttr.Call(hwnd, uintptr(kv[0]), uintptr(unsafe.Pointer(&v)), 4)
		}
	}
	// размер из настроек, но не больше рабочей области экрана; по центру
	var area winRect
	pSystemParametersInfo.Call(0x30, 0, uintptr(unsafe.Pointer(&area)), 0)
	aw, ah := int(area.R-area.L), int(area.B-area.T)
	cw, ch := app.set.WinW*w.dpi/96, app.set.WinH*w.dpi/96
	if aw > 0 && ah > 0 {
		cw, ch = min(cw, aw), min(ch, ah)
	}
	pSetWindowPos.Call(hwnd, 0, uintptr(int(area.L)+(aw-cw)/2), uintptr(int(area.T)+(ah-ch)/2), uintptr(cw), uintptr(ch), 0x14) // NOZORDER|NOACTIVATE
	pDragAccept.Call(hwnd, 1)
	pSetTimer.Call(hwnd, 1, 530, 0)
	w.resize()
	show := uintptr(1)
	if app.set.WinMax {
		show = 3
	}
	pShowWindow.Call(hwnd, show)
	pUpdateWindow.Call(hwnd)

	var m winMsg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}
