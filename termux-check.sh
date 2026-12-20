#!/data/data/com.termux/files/usr/bin/bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
echo "Pawno Rework project: $ROOT"
echo
echo "Included drop-in Windows compiler:"
ls -lh "$ROOT/compiler-drop-in/pawncc.exe" "$ROOT/compiler-drop-in/pawnc.dll" "$ROOT/compiler-drop-in/libpawnc.dll"
echo
echo "Include files: $(find "$ROOT/compiler-drop-in/include" -type f | wc -l)"
echo
echo "To build the Windows GUI executables:"
echo "  1. Push this folder to a GitHub repository."
echo "  2. Open Actions -> Build Pawno Rework."
echo "  3. Run workflow and download x86/x64 GUI artifacts."
echo
echo "To use the compiler in a Windows SA-MP/PAWN project, copy the CONTENTS of"
echo "compiler-drop-in into that project's pawno/ folder, keeping include/."
