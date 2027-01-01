# WiFiMen

See what is happening on your home Wi-Fi, in plain words.

**Early development.** A live web panel works today: home speed, the devices on
each Wi-Fi band, device names, daily traffic and a “Why is it slow?” check, in
Uzbek, Russian and English. Blocking and the Mac app are next; see the [plan](docs/PLAN.md)
(in Uzbek).

Full support: Vortex BT-G710AX. Other modems can be added by implementing
`source.Modem`.

```sh
go build -o bin/wifimen ./cmd/wifimen
bin/wifimen login    # stores the modem password in the system keychain
bin/wifimen serve    # web panel at http://127.0.0.1:8090
bin/wifimen status   # current speed and connected devices, in the terminal
```

## Plain by default

The overview opens with one sentence on how things are and what to do about it.
Give devices a kind and an owner (the panel walks you through the unnamed ones)
to see who is home. The history page sums up the week: data used, outages and
when the connection was weak, counting only the time WiFiMen was running.
Figures such as ms and dBm are behind the **Details** button.

## Mac app

A native window with the same panel, live speed in the menu bar, and an option
to start when you log in. It asks for the modem login on first start and keeps
measuring after you close the window. Needs macOS 13 or later; build it with Go
and the Xcode Command Line Tools:

```sh
sh desktop/mac/build.sh
cp -R release/WiFiMen.app /Applications/
```

The app is signed only for your own computer, not notarized by Apple.

No modem of this kind? `bin/wifimen -demo serve` shows the panel with invented
data. The panel is reachable only from the computer it runs on.

`login` signs the modem panel out first, to check the password for real.

The modem only offers plain HTTP, so the password crosses your local network
unencrypted, as it does when you use the modem's own page. The modem also ties
a session to an IP address: while WiFiMen is signed in, other programs on the
same computer can reach the panel too.

“Why is it slow?” judges the provider, the modem, the Wi-Fi signal, the bands
and who is downloading. It pings the modem and `1.1.1.1`; the optional speed test
downloads about 24 MB from Cloudflare. Reading the Wi-Fi signal works on macOS.

Per-device traffic share is an estimate from packet counts. The modem cannot
tell which sites a device visits.

MIT license.
