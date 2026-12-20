#!/data/data/com.termux/files/usr/bin/bash
set -euo pipefail
pkg update -y
pkg upgrade -y
pkg install -y git python clang cmake make unzip zip openssh
python -m pip install --upgrade pip
echo
echo "Termux environment ready."
echo "Note: this installs Android/Linux build tools. It does NOT create Windows .exe files."
echo "For Windows x86/x64 EXEs, push this repository to GitHub and run Actions."
