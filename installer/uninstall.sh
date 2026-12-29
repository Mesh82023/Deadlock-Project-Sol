#!/usr/bin/env bash
# Project Sol 1.1 - uninstaller for Deadlock on Linux.
# Starts install.sh in uninstall mode (Windows Uninstall.bat does the same).
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
exec "$SCRIPT_DIR/install.sh" --uninstall "$@"
