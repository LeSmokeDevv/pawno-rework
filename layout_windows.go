package main

import "unsafe"

// Проверка на этапе компиляции: размеры структур совпадают с Win32 (x86 и x64).
const is64 = unsafe.Sizeof(uintptr(0)) / 8

var (
	_ [88 + 64*is64]byte = [unsafe.Sizeof(openFileName{})]byte{}
	_ [60 + 44*is64]byte = [unsafe.Sizeof(chooseFont{})]byte{}
	_ [48 + 32*is64]byte = [unsafe.Sizeof(wndClassEx{})]byte{}
	_ [92 + 0*is64]byte  = [unsafe.Sizeof(logFont{})]byte{}
	_ [60 + 0*is64]byte  = [unsafe.Sizeof(textMetric{})]byte{}
	_ [44 + 0*is64]byte  = [unsafe.Sizeof(bitmapInfo{})]byte{}
)
