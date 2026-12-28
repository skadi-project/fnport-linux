<p align="center">
  <img src="linux/fnport.png" width="112" alt="Логотип fnport для Linux">
</p>

# fnport для Linux

<p align="center">
  <a href="https://github.com/skadi-project/fnport-linux"><img src="https://img.shields.io/badge/Репозиторий-GitHub-181717?logo=github&logoColor=white" alt="Репозиторий на GitHub"></a>
  <img src="https://img.shields.io/badge/Версия-0.7.5-00557F?logo=fortnite&logoColor=white" alt="Версия 0.7.5">
  <img src="https://img.shields.io/badge/Платформа-Linux_wayland_%2F_X11-6D4C9F?logo=linux&logoColor=white" alt="Linux: Wayland и X11">
  <img src="https://img.shields.io/badge/Сеть-TUN_%2F_IPv4-EA580C" alt="TUN и IPv4">
</p>

> [!IMPORTANT]
> **Этот форк следует обновлениям оригинальной версии.** Новые возможности и исправления
> оригинального [fnport](https://github.com/YUNGSLXRD/fnport) переносятся на Linux-портирование.
> Оригинальный проект: [YUNGSLXRD/fnport](https://github.com/YUNGSLXRD/fnport).

**fnport для Linux** — клиент для Fortnite, который помогает обходить заморозку игрового UDP-трафика
к серверам AWS в Европе: он направляет соединения через временный TUN-интерфейс и подбирает рабочий
исходящий порт.

Работает на игровом ПК с **Wayland**, **X11** или без графической среды. Fortnite для Linux он не
запускает и обрабатывает только **IPv4-трафик приложений на самом ПК**.

<p align="center">
  📖 <a href="docs/linux.md">Подробная инструкция</a> ·
  📦 <a href="CHANGELOG.md">История портирования</a> ·
  🔄 <a href="https://github.com/YUNGSLXRD/fnport">Оригинальный проект</a>
</p>

## 💻 Возможности

- нативный `/dev/net/tun` и маршруты через Netlink;
- проверка провайдера, подбор игрового порта и TTL фейка;
- TCP- и UDP-маршрутизация через TUN;
- выбор физического сетевого интерфейса и привязка исходящих сокетов к нему;
- WARP, WireGuard / AmneziaWG и подключение через `sing-box`;
- правила по доменам и имени исполняемого файла;
- системный трей через D-Bus StatusNotifierItem;
- графический и консольный режимы;
- автоматическое удаление TUN-интерфейса и маршрутов при остановке.

## 🚀 Быстрый старт

В версии 0.7.5 обновлены OpenWrt-пакеты и общая диагностика клиента. Linux-сборка сохраняет нативный
TUN и маршрутизацию приложений. Для «Творческих карт» общие MCP-шлюзы Fortnite направляются через
выбранное подключение; игровой UDP остаётся прямым.

Для графической сборки установите зависимости. В Arch Linux:

```sh
sudo pacman -S --needed go gcc pkgconf libcap libx11 libxkbcommon libxkbcommon-x11 \
  libxcursor libxfixes wayland wayland-protocols libglvnd xdg-utils
```

В Debian / Ubuntu:

```sh
sudo apt install golang-go gcc pkg-config libcap2-bin libx11-dev libx11-xcb-dev \
  libxkbcommon-dev libxkbcommon-x11-dev libxcursor-dev libxfixes-dev \
  libwayland-dev wayland-protocols libegl-dev xdg-utils
```

Требуется Go 1.25 или новее. Если команда `go` не найдена, установите Go:

```sh
# Arch Linux
sudo pacman -S --needed go

# Debian / Ubuntu
sudo apt install golang-go
```

Для Debian или Ubuntu проверьте версию командой `go version`: пакет дистрибутива может быть старше 1.25.
В таком случае установите актуальный Go с [официального сайта](https://go.dev/doc/install). После ручной установки добавьте его в PATH:

```sh
export PATH=/usr/local/go/bin:$PATH
```

Если Go установлен нестандартно и скрипт не находит его лицензию, укажите файл явно:

```sh
FNPORT_GO_LICENSE=/путь/к/лицензии/Go ./linux/build.sh
```

Из корня репозитория выполните:

```sh
./linux/build.sh
sudo install -o root -g "$(id -gn)" -m 0750 windows/dist/fnport /usr/local/bin/fnport
sudo setcap cap_net_admin=ep /usr/local/bin/fnport
```

Эти команды также можно заменить установочным скриптом. Он дополнительно создаст ярлык в меню приложений:

```sh
./linux/install.sh
```

Ярлык будет создан в `${XDG_DATA_HOME:-$HOME/.local/share}/applications/fnport.desktop`, а иконка — в `${XDG_DATA_HOME:-$HOME/.local/share}/icons/hicolor/256x256/apps/fnport.png`.

Запускайте программу от своего пользователя:

```sh
fnport
```

Для минимальной системы без графической среды соберите headless-версию:

```sh
FNPORT_HEADLESS=1 ./linux/build.sh
./linux/install.sh
fnport -headless
```

`CAP_NET_ADMIN` нужен для создания TUN-интерфейса, назначения адреса и изменения маршрутов. Остановить headless-режим можно через Ctrl+C или SIGTERM.

### 🗑️ Удаление

Перед удалением остановите fnport. Запустите скрипт из корня репозитория от своего пользователя:

```sh
./linux/uninstall.sh
```

Он удалит `/usr/local/bin/fnport`, ярлык и иконку. Если установлена другая префиксная
папка, передайте `FNPORT_PREFIX`, например: `FNPORT_PREFIX=/usr/local ./linux/uninstall.sh`.
Каталог профиля `${XDG_CONFIG_HOME:-$HOME/.config}/fnport/` со ссылками, фейками, настройками и
журналами скрипт **не удаляет**.

## 🖥️ Графический режим и трей

В окне откройте **Настройки → Проверка провайдера → Проверить**, примените рекомендацию и включите fnport на главной странице.

Если рабочая панель поддерживает **StatusNotifierItem / AppIndicator**, закрытие окна скрывает fnport в системный трей. В меню значка доступны открытие окна, включение, выключение и полный выход из программы. Если трея нет, закрытие окна завершает программу.

## 🎯 Маршрутизация по имени процесса

В разделе **Подключения → Свои домены и приложения → Выбрать процессы** можно отметить запущенные приложения или указать имена исполняемых файлов вручную, например:

```text
firefox
telegram-desktop
```

Имена указываются без пути, регистр не учитывается. После применения настройки охватывают новые TCP- и UDP-соединения доступных процессов текущего пользователя. Владелец сокета определяется через Netlink и `/proc`.

Если владелец сокета недоступен или неоднозначен, правило по имени не применяется. Скрипт может определяться по имени интерпретатора, а браузер — по имени отдельного сетевого процесса.

## ⚠️ Ограничения

- Обрабатывается только IPv4-трафик локальных приложений.
- Для DNS-правил и режима «Подключения» нужен `systemd-resolved` с доступом к D-Bus. Базовый игровой режим работает без него.
- Для внешних VPN-протоколов нужен отдельный Linux-бинарник `sing-box` версии 1.14.4 рядом с `fnport`.
- Чтение журнала игры Windows не поддерживается.

Пути к настройкам и журналу:

```text
${XDG_CONFIG_HOME:-$HOME/.config}/fnport/
```

После остановки временный интерфейс `fnport` и его маршруты удаляются ядром Linux.

## 📚 Документация

- [Подробная инструкция для Linux](docs/linux.md)
- [История изменений портирования](CHANGELOG.md)
