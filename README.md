# WiFiMen

See what is happening on your home Wi-Fi, in plain words.

**Early development.** Today there is a command that reads the modem. The web
panel and Mac app are next; see the [plan](docs/PLAN.md) (in Uzbek).

Full support: Vortex BT-G710AX. Other modems can be added by implementing
`source.Modem`.

```sh
go build -o bin/wifimen ./cmd/wifimen
bin/wifimen login    # stores the modem password in the system keychain
bin/wifimen status   # current speed and connected devices
```

`login` signs the modem panel out first, to check the password for real.

The modem only offers plain HTTP, so the password crosses your local network
unencrypted, as it does when you use the modem's own page. The modem also ties
a session to an IP address: while WiFiMen is signed in, other programs on the
same computer can reach the panel too.

Per-device traffic share is an estimate from packet counts. The modem cannot
tell which sites a device visits.

MIT license.
