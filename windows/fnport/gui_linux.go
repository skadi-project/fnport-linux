//go:build linuxgui

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/op"
	"gioui.org/unit"
)

func init() {
	runDesktop = linuxWindow
	systemLight = func() bool {
		return !strings.Contains(strings.ToLower(os.Getenv("GTK_THEME")), "dark")
	}
}

func openPath(path string) {
	go func() {
		if err := exec.Command("xdg-open", path).Run(); err != nil {
			logf("Не удалось открыть файл или ссылку через xdg-open: %v", err)
		}
	}()
}

func pickLinuxConf() (string, error) {
	cmd := exec.Command("zenity", "--file-selection", "--title=Импорт WireGuard / AmneziaWG", "--file-filter=*.conf")
	out, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
			return "", nil
		}
		return "", errors.New("не удалось открыть диалог zenity; вставьте текст .conf вручную")
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

func linuxWindow(parent context.Context, ctl *controller) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	tray := startLinuxTray(ctl, cancel)
	defer tray.close()
	var ping pinger
	check := &checker{tunnel: ctl.warpTunnel}
	go ping.run(ctx, &check.beacons, func() { changes.Add(1) })
	// Gio destroys the native window on close. Keep the controller alive
	// between windows, but only while the tray can bring the UI back.
	for ctx.Err() == nil {
		done := make(chan error, 1)
		go func() { done <- windowLoop(ctx, ctl, cancel, &ping, check) }()
		select {
		case <-ctx.Done(): // a minimized Wayland window may never get another frame
			return nil
		case err := <-done:
			if err != nil || !tray.visible(ctx) {
				return err
			}
		}
		logf("Окно скрыто в трей")
		tray.waitForOpen(ctx)
	}
	return nil
}

func windowLoop(parent context.Context, ctl *controller, quit context.CancelFunc, ping *pinger, check *checker) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	w := new(app.Window)
	w.Option(app.Title("fnport"), app.Size(unit.Dp(880), unit.Dp(660)), app.MinSize(unit.Dp(760), unit.Dp(560)))
	v := newView(ctl, ping, check, openPath, quit)
	if _, err := exec.LookPath("zenity"); err == nil {
		v.pickAWGFile = pickLinuxConf
	}
	defer v.connections.cancelImport()
	go func() {
		tick := time.NewTicker(500 * time.Millisecond)
		defer tick.Stop()
		last := changes.Load()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				st, _ := ctl.state()
				running, _, _, wait := check.state()
				if n := changes.Load(); n != last || st == stateOn || running || wait > 0 {
					last = n
					w.Invalidate()
				}
			}
		}
	}()
	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			v.frame(gtx)
			e.Frame(gtx.Ops)
		}
	}
}
