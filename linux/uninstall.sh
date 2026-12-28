#!/bin/sh
# Remove the installed Linux client, its desktop entry, and its application icon.
# The user's profile (settings, fakes, and logs) is left untouched.
set -eu

PREFIX=${FNPORT_PREFIX:-/usr/local}
BIN_DIR=$PREFIX/bin
DESKTOP_DIR=${XDG_DATA_HOME:-$HOME/.local/share}/applications
DESKTOP_FILE=$DESKTOP_DIR/fnport.desktop
ICON_DIR=${XDG_DATA_HOME:-$HOME/.local/share}/icons/hicolor/256x256/apps
ICON_FILE=$ICON_DIR/fnport.png

if [ "$#" -gt 0 ]; then
	echo "Использование: ./linux/uninstall.sh" >&2
	exit 2
fi

if { [ -e "$BIN_DIR" ] && [ ! -w "$BIN_DIR" ]; } || { [ ! -e "$BIN_DIR" ] && [ ! -w "$PREFIX" ]; }; then
	if ! command -v sudo >/dev/null 2>&1; then
		echo "fnport: нет прав записи в $BIN_DIR и команда sudo не найдена" >&2
		exit 1
	fi
	SUDO=sudo
else
	SUDO=
fi

$SUDO rm -f "$BIN_DIR/fnport"
rm -f "$DESKTOP_FILE" "$ICON_FILE"

if command -v update-desktop-database >/dev/null 2>&1; then
	update-desktop-database "$DESKTOP_DIR" >/dev/null 2>&1 || true
fi

echo "Удалено: $BIN_DIR/fnport"
echo "Удалён ярлык: $DESKTOP_FILE"
echo "Удалена иконка: $ICON_FILE"
echo "Настройки, фейки и журнал сохранены в ${XDG_CONFIG_HOME:-$HOME/.config}/fnport/"
