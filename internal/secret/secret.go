// Package secret keeps the modem login in the system keychain.
package secret

import (
	"errors"
	"strings"

	"github.com/zalando/go-keyring"
)

const service = "WiFiMen modem"

// Save stores the login for the modem at host.
func Save(host, user, password string) error {
	if strings.Contains(user, "\n") {
		return errors.New("invalid user name")
	}
	return keyring.Set(service, host, user+"\n"+password)
}

// Load returns the stored login for host.
func Load(host string) (user, password string, err error) {
	v, err := keyring.Get(service, host)
	if err != nil {
		return "", "", err
	}
	user, password, ok := strings.Cut(v, "\n")
	if !ok {
		return "", "", errors.New("stored login is damaged; run `wifimen login` again")
	}
	return user, password, nil
}
