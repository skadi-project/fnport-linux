#!/bin/sh
# Install the already built Linux client and its desktop entry.
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
BINARY=${FNPORT_BINARY:-$ROOT/windows/dist/fnport}
ICON_SOURCE=${FNPORT_ICON:-$ROOT/linux/fnport.png}
PREFIX=${FNPORT_PREFIX:-/usr/local}
BIN_DIR=$PREFIX/bin
DESKTOP_DIR=${XDG_DATA_HOME:-$HOME/.local/share}/applications
DESKTOP_FILE=$DESKTOP_DIR/fnport.desktop
ICON_DIR=${XDG_DATA_HOME:-$HOME/.local/share}/icons/hicolor/256x256/apps
ICON_FILE=$ICON_DIR/fnport.png

if [ ! -f "$BINARY" ]; then
	echo "fnport: бинарник не найден: $BINARY" >&2
	echo "Сначала выполните ./linux/build.sh" >&2
	exit 1
fi

if [ ! -x "$BINARY" ]; then
	echo "fnport: файл не является исполняемым: $BINARY" >&2
	exit 1
fi

if [ ! -f "$ICON_SOURCE" ]; then
	echo "fnport: иконка не найдена: $ICON_SOURCE" >&2
	exit 1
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

$SUDO install -d -m 0755 "$BIN_DIR"
$SUDO install -m 0755 "$BINARY" "$BIN_DIR/fnport"
if ! $SUDO setcap cap_net_admin=ep "$BIN_DIR/fnport"; then
	echo "fnport: не удалось назначить CAP_NET_ADMIN; запустите скрипт с правами администратора" >&2
	exit 1
fi

mkdir -p "$DESKTOP_DIR"
mkdir -p "$ICON_DIR"
install -m 0644 "$ICON_SOURCE" "$ICON_FILE"
cat > "$DESKTOP_FILE" <<EOF
[Desktop Entry]
Type=Application
Name=fnport
Comment=Обход заморозки игрового трафика Fortnite
Exec=$BIN_DIR/fnport
Icon=$ICON_FILE
Terminal=false
Categories=Network;Game;
StartupNotify=true
EOF
chmod 0644 "$DESKTOP_FILE"

if command -v update-desktop-database >/dev/null 2>&1; then
	update-desktop-database "$DESKTOP_DIR" >/dev/null 2>&1 || true
fi

echo "Установлено: $BIN_DIR/fnport"
echo "Ярлык создан: $DESKTOP_FILE"
echo "Иконка установлена: $ICON_FILE"
