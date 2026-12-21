//go:build linuxgui

package main

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

// Run only on a private bus: never impersonate the user's desktop panel.
type testWatcher struct {
	registered chan string
}

func (w testWatcher) RegisterStatusNotifierItem(sender dbus.Sender, path string) *dbus.Error {
	w.registered <- string(sender) + path
	return nil
}

func TestLinuxTray(t *testing.T) {
	if os.Getenv("FNPORT_TEST_TRAY") != "1" {
		t.Skip("requires dbus-run-session")
	}
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer bus.Close()
	const watcher = "org.kde.StatusNotifierWatcher"
	const path = "/StatusNotifierWatcher"
	reply, err := bus.RequestName(watcher, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal("use a private session bus", err)
	}
	w := testWatcher{registered: make(chan string, 1)}
	if err := bus.Export(w, path, watcher); err != nil {
		t.Fatal(err)
	}
	props, err := prop.Export(bus, path, prop.Map{watcher: {
		"IsStatusNotifierHostRegistered": {Value: true},
		"RegisteredStatusNotifierItems":  {Value: []string{}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tray := startLinuxTray(newController(defaultSettings()), cancel)
	defer tray.close()
	select {
	case id := <-w.registered:
		if tray.visible(ctx) {
			t.Fatal("item not yet listed")
		}
		props.SetMust(watcher, "RegisteredStatusNotifierItems", []string{id})
	case <-ctx.Done():
		t.Fatal("tray registration timed out")
	}
	if !tray.visible(ctx) {
		t.Fatal("registered item invisible")
	}
	item := bus.Object(tray.bus.Names()[0], "/StatusNotifierItem")
	if err := item.CallWithContext(ctx, "org.kde.StatusNotifierItem.Activate", 0, int32(0), int32(0)).Err; err != nil {
		t.Fatal(err)
	}
	tray.waitForOpen(ctx)
	if ctx.Err() != nil {
		t.Fatal("click failed to reopen window")
	}
	props.SetMust(watcher, "IsStatusNotifierHostRegistered", false)
	if tray.visible(ctx) {
		t.Fatal("window would stay hidden without a host")
	}
}
