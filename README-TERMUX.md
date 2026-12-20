# Termux + Windows build notes

## What each output is

- `Pawno-Rework-x86.exe` / `Pawno-Rework-x64.exe`: the graphical editor application.
- `compiler-drop-in/pawncc.exe`: the original 32-bit SA-MP 0.3.7 PAWN command-line compiler from the server archive you supplied. It is the compiler executable intended to replace the stock `pawncc.exe`.
- `compiler-drop-in/pawnc.dll`, `libpawnc.dll`, and `include/`: companion files and standard includes from the same supplied archive.

## Important compatibility note

The drop-in compiler is deliberately the original compiler binary, not a rewritten Python program. This preserves its command-line behavior and AMX output compatibility. It is 32-bit and runs on 32-bit Windows and under WOW64 on 64-bit Windows. It is not a GUI editor. Keep the companion DLLs beside it and preserve the `include` directory.

Do not replace `pawno.exe` with `pawncc.exe`: `pawno.exe` is the editor; `pawncc.exe` is the command-line compiler. A server/mod build process normally invokes the compiler, not the editor.

## Using Termux

On Android, open Termux in this project directory and run:

```sh
chmod +x termux-setup.sh termux-check.sh
./termux-setup.sh
./termux-check.sh
```

Termux can manage the source and GitHub workflow. A normal Termux Android environment cannot directly produce native Windows x86/x64 GUI `.exe` files with this PyInstaller workflow. The Windows executables are built by GitHub Actions using Windows runners.

## Build from phone

1. Create a GitHub repository.
2. Upload the contents of this project directory (including `.github/workflows/build.yml`).
3. In GitHub, open **Actions** and run **Build Pawno Rework and compiler package**.
4. Download the three artifacts: GUI x86, GUI x64, and the standalone compiler ZIP.

## Drop-in install

Back up the existing `pawno` folder first. Extract `Pawno-Compiler-DropIn-SA-MP-0.3.7.zip` into the target `pawno` directory, allowing `pawncc.exe`, its DLLs, and `include/` to sit together. If the project already has custom include files, merge rather than overwrite them.

Open the .pwn from the mod folder: compilation runs in that folder and the .amx appears next to the .pwn.
