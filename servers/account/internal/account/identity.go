package account

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

var ErrBanned = errors.New("account: login forbidden")
var ErrInvalidIdentity = errors.New("account: invalid identity")
var ErrRegistrationDenied = errors.New("account: registration denied")

// Identity 用渠道编号和渠道内的稳定用户标识定位同一个账号。
type Identity struct {
	ChannelID uint32
	Subject   string
}

func valid(id Identity) bool {
	return id.ChannelID != 0 && validPart(id.Subject, 191)
}

func validPart(value string, maxBytes int) bool {
	if value == "" || len(value) > maxBytes || !utf8.ValidString(value) || strings.TrimSpace(value) != value {
		return false
	}
	return strings.IndexFunc(value, unicode.IsControl) < 0
}
