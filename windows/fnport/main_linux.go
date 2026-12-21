package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/YUNGSLXRD/fnport/windows/internal/fakes"
	"github.com/YUNGSLXRD/fnport/windows/internal/wnet"
	"golang.org/x/sys/unix"
)

// The default Go build stays usable on machines without X11/Wayland headers.
var runDesktop func(context.Context, *controller) error

func main() {
	headless := flag.Bool("headless", runDesktop == nil, "включить fnport без окна до Ctrl+C или SIGTERM")
	showVersion := flag.Bool("version", false, "вывести версию и выйти")
	flag.Parse()
	if *showVersion {
		fmt.Println("fnport Linux", version)
		return
	}
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := runLinux(*headless); err != nil {
		fmt.Fprintln(os.Stderr, "fnport:", err)
		os.Exit(1)
	}
}

func runLinux(headless bool) error {
	if !headless && runDesktop == nil {
		return errors.New("сборка без графического интерфейса")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	profileDir = filepath.Join(dir, "fnport")
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return err
	}
	lock, err := os.Open(profileDir)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return fmt.Errorf("профиль уже используется: %w", err)
	}
	openLog()
	logf("fnport для Linux %s запущен", version)
	if err := fakes.Ensure(fakesDir()); err != nil {
		return err
	}
	coreFilename = "sing-box"
	issueURL = "https://github.com/YUNGSLXRD/fnport/issues/new?template=provider-report.yml"
	wintunCheck = func() string {
		if !wnet.IsElevated() {
			return "Для TUN требуется CAP_NET_ADMIN. Инструкция в README → Linux."
		}
		if _, err := os.Stat("/dev/net/tun"); err != nil {
			return err.Error()
		}
		return ""
	}
	set := loadSettings()
	ctl := newController(set)
	ctl.iface, _ = usePhysical(set.Adapter)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	defer ctl.stop()
	if !headless {
		return runDesktop(ctx, ctl)
	}
	if why := wintunCheck(); why != "" {
		return errors.New(why)
	}
	ctl.start()
	if st, why := ctl.state(); st != stateOn {
		return errors.New(why)
	}
	fmt.Printf("fnport включён. Журнал: %s. Для выхода нажмите Ctrl+C.\n", logs.path)
	<-ctx.Done()
	return nil
}
