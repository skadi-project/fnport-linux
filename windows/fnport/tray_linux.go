//go:build linuxgui

package main

import (
	"context"
	"strings"
	"time"

	"fyne.io/systray"
	"github.com/godbus/dbus/v5"

	"github.com/YUNGSLXRD/fnport/windows/internal/icon"
)

type linuxTray struct {
	bus  *dbus.Conn
	open chan struct{}
	stop chan struct{}
	done chan struct{}
}

func startLinuxTray(ctl *controller, quit func()) *linuxTray {
	bus, err := dbus.SessionBus()
	if err != nil {
		logf("Системный трей недоступен: %v", err)
		return &linuxTray{}
	}
	t := &linuxTray{bus: bus, open: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{})}
	show := func() {
		select {
		case t.open <- struct{}{}:
		default:
		}
	}
	systray.SetOnTapped(show)
	start, _ := systray.RunWithExternalLoop(nil, nil)
	start()
	systray.SetTitle("fnport")
	open := systray.AddMenuItem("Открыть fnport", "")
	toggle := systray.AddMenuItem("Включить", "")
	systray.AddSeparator()
	exit := systray.AddMenuItem("Выход", "")
	go func() {
		defer close(t.done)
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		last := ""
		for {
			st, why := ctl.state()
			dot, tip, action := icon.Gray, "выключен", "Включить"
			switch st {
			case stateOn:
				dot, tip, action = icon.Green, "работает", "Выключить"
				if ctl.warn() {
					dot, tip = icon.Yellow, "работает, были заморозки"
				}
			case stateStarting:
				dot, tip, action = icon.Yellow, "включается", "Включение…"
			default:
				if why != "" {
					dot, tip = icon.Yellow, "ошибка включения"
				}
			}
			if tip != last {
				systray.SetIcon(icon.PNG(48, dot))
				systray.SetTooltip("fnport: " + tip)
				toggle.SetTitle(action)
				last = tip
			}
			select {
			case <-t.stop:
				return
			case <-tick.C:
			case <-open.ClickedCh:
				show()
			case <-toggle.ClickedCh:
				go ctl.toggle()
			case <-exit.ClickedCh:
				quit()
				return
			}
		}
	}()
	return t
}

func (t *linuxTray) close() {
	if t.bus != nil {
		close(t.stop)
		<-t.done
		systray.Quit()
	}
}

// A watcher may run without a panel. Check both the host and our own
// registration before allowing the last window to disappear.
func (t *linuxTray) visible(parent context.Context) bool {
	if t.bus == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(parent, time.Second)
	defer cancel()
	const watcher = "org.kde.StatusNotifierWatcher"
	obj := t.bus.Object(watcher, "/StatusNotifierWatcher")
	var props map[string]dbus.Variant
	if err := obj.CallWithContext(ctx, "org.freedesktop.DBus.Properties.GetAll", 0, watcher).Store(&props); err != nil || props["IsStatusNotifierHostRegistered"].Value() != true {
		return false
	}
	items, _ := props["RegisteredStatusNotifierItems"].Value().([]string)
	for _, name := range t.bus.Names() {
		for _, item := range items {
			if strings.TrimSuffix(item, "/StatusNotifierItem") == name {
				return true
			}
		}
	}
	return false
}

func (t *linuxTray) waitForOpen(ctx context.Context) {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.open:
			return
		case <-tick.C:
			if !t.visible(ctx) {
				return
			}
		}
	}
}
