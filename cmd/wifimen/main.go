// Command wifimen watches a home Wi-Fi network.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/Mirkomol/WiFiMen/internal/modem/btg710ax"
	"github.com/Mirkomol/WiFiMen/internal/monitor"
	"github.com/Mirkomol/WiFiMen/internal/secret"
)

func main() {
	host := flag.String("modem", "192.168.1.1", "modem address")
	wait := flag.Duration("for", 5*time.Second, "how long to measure")
	listen := flag.String("listen", "127.0.0.1:8090", "panel address (this computer only)")
	useDemo := flag.Bool("demo", false, "show invented data, without a modem")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "wifimen [-modem address] [-listen addr] [-demo] login | status | serve")
		flag.PrintDefaults()
	}
	flag.Parse()

	var err error
	switch flag.Arg(0) {
	case "login":
		err = login(*host)
	case "serve":
		err = serve(*host, *listen, *useDemo, *wait)
	case "status":
		err = status(*host, *wait)
	default:
		flag.Usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Xato:", err)
		os.Exit(1)
	}
}

func login(host string) error {
	fmt.Print("Modem logini: ")
	user, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return err
	}
	user = strings.TrimSpace(user)
	fmt.Print("Parol (ekranda körinmaydi): ")
	password, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return err
	}
	modem, err := btg710ax.New(host, user, string(password))
	if err != nil {
		return err
	}
	if err := modem.Verify(context.Background()); err != nil {
		return err
	}
	if err := secret.Save(host, user, string(password)); err != nil {
		return err
	}
	fmt.Println("Tayyor. Parol Keychain’da saqlandi.")
	return nil
}

func status(host string, wait time.Duration) error {
	user, password, err := secret.Load(host)
	if err != nil {
		return fmt.Errorf("avval `wifimen login` ni ishga tushiring (%w)", err)
	}
	modem, err := btg710ax.New(host, user, password)
	if err != nil {
		return err
	}
	ctx := context.Background()

	clientsBefore, err := modem.Clients(ctx)
	if err != nil {
		return err
	}
	before, err := modem.Traffic(ctx)
	if err != nil {
		return err
	}
	start := time.Now()
	time.Sleep(wait)
	after, err := modem.Traffic(ctx)
	if err != nil {
		return err
	}
	elapsed := time.Since(start)
	clientsAfter, err := modem.Clients(ctx)
	if err != nil {
		return err
	}

	fmt.Printf("Yuklab olish: %.2f Mbit/s   Yuborish: %.2f Mbit/s\n",
		monitor.Rate(before.DownBytes, after.DownBytes, elapsed),
		monitor.Rate(before.UpBytes, after.UpBytes, elapsed))
	fmt.Printf("Modem yongandan beri: %.1f GB olingan, %.1f GB yuborilgan\n\n",
		float64(after.DownBytes)/1e9, float64(after.UpBytes)/1e9)
	fmt.Printf("Wi-Fi qurilmalari: %d\n%-19s %-7s %10s %8s\n", len(clientsAfter), "MAC", "Diapazon", "Ulanish", "Ulushi")
	for _, u := range monitor.Usages(clientsBefore, clientsAfter) {
		fmt.Printf("%-19s %-7s %5.0f Mbit %7.0f%%\n", u.MAC, u.Band, u.LinkMbps, u.Share*100)
	}
	fmt.Println("\nUlush paketlar böyicha taxminiy hisoblanadi.")
	return nil
}
