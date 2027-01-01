package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Mirkomol/WiFiMen/internal/collector"
	"github.com/Mirkomol/WiFiMen/internal/diagnose"
	"github.com/Mirkomol/WiFiMen/internal/modem/btg710ax"
	"github.com/Mirkomol/WiFiMen/internal/modem/demo"
	"github.com/Mirkomol/WiFiMen/internal/notify"
	"github.com/Mirkomol/WiFiMen/internal/probe"
	"github.com/Mirkomol/WiFiMen/internal/secret"
	"github.com/Mirkomol/WiFiMen/internal/server"
	"github.com/Mirkomol/WiFiMen/internal/source"
	"github.com/Mirkomol/WiFiMen/internal/store"
)

func serve(host, listen string, useDemo, withParent bool, interval time.Duration) error {
	var modem source.Modem = demo.New()
	var prober probe.Prober = probe.Demo{}
	if !useDemo {
		prober = probe.System{}
		user, password, err := secret.Load(host)
		if err != nil {
			return fmt.Errorf("avval `wifimen login` ni ishga tushiring (%w)", err)
		}
		if modem, err = btg710ax.New(host, user, password); err != nil {
			return err
		}
	}

	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dir = filepath.Join(dir, "WiFiMen")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	name := "wifimen.db"
	if useDemo {
		name = "demo.db" // never mix invented data with real history
	}
	st, err := store.Open(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	defer st.Close()

	macs := map[string]bool{}
	ifaces, err := net.Interfaces()
	if err != nil {
		return err
	}
	for _, i := range ifaces {
		if len(i.HardwareAddr) > 0 {
			macs[i.HardwareAddr.String()] = true
		}
	}

	gateway := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		gateway = h
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if withParent {
		// The Mac app holds the other end of the pipe; if it dies, so do we.
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		defer cancel()
		go func() {
			io.Copy(io.Discard, os.Stdin)
			cancel()
		}()
	}
	tg := &notify.Telegram{API: "https://api.telegram.org", Demo: useDemo}
	c := &collector.Collector{Notify: tg, Modem: modem, Store: st, Interval: interval, HostMACs: macs, HostIPs: localIPs(useDemo), Demo: useDemo}

	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return err
	}
	go c.Run(ctx)
	if !useDemo {
		go c.WatchInternet(ctx, collector.Reachable)
	}
	link := &probe.Monitor{Record: func(s probe.Sample) {
		near, far := s.Trouble()
		if err := st.AddQuality(time.Unix(s.At, 0), near, far); err != nil {
			log.Print("store: ", err)
		}
	}}
	go link.Run(ctx, prober, gateway)
	srv := &http.Server{Handler: server.New(c, st, diagnose.Runner{Probe: prober, Modem: modem, Gateway: gateway}, tg, link), ReadHeaderTimeout: 5 * time.Second,
		BaseContext: func(net.Listener) context.Context { return ctx }}
	go func() {
		<-ctx.Done()
		srv.Close()
	}()
	fmt.Println("WiFiMen: http://" + ln.Addr().String())
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// localIPs lists this computer's addresses, to find it in the modem's tables.
func localIPs(useDemo bool) (ips []string) {
	if useDemo {
		return []string{demo.HostIP}
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		log.Print(err)
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() {
			ips = append(ips, n.IP.String())
		}
	}
	return ips
}
