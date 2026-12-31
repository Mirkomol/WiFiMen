package btg710ax

import (
	"fmt"
	"strconv"
	"strings"
)

type field struct{ name, value string }

// escape matches the modem's own JavaScript form encoding.
func escape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '-', c == '_', c == '.', c == '*':
			b.WriteByte(c)
		case c == ' ':
			b.WriteByte('+')
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// checksum is the postSecurityFlag value from the modem's common.js,
// including JavaScript's truncation to signed 32 bits.
func checksum(s string) int {
	var sum int64
	for i := 0; i < len(s); i += 4 {
		var word [4]byte
		copy(word[:], s[i:])
		sum += int64(word[0])<<24 + int64(word[1])<<16 + int64(word[2])<<8 + int64(word[3])
	}
	v := int32(uint32(sum))
	return int(^((v & 0xffff) + (v >> 16)) & 0xffff)
}

// form builds a request body in field order with its security flag.
func form(fields ...field) string {
	var b strings.Builder
	for _, f := range fields {
		b.WriteString(f.name + "=" + escape(f.value) + "&")
	}
	return b.String() + "postSecurityFlag=" + strconv.Itoa(checksum(b.String()))
}
