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

// Identity 对应账号表的唯一键：渠道使用服务端配置的存储名，用户标识在该渠道内唯一。
type Identity struct{ Channel, Subject string }

func valid(id Identity) bool {
	return validPart(id.Channel, 32) && validPart(id.Subject, 191)
}

func validPart(value string, maxBytes int) bool {
	if value == "" || len(value) > maxBytes || !utf8.ValidString(value) || strings.TrimSpace(value) != value {
		return false
	}
	return strings.IndexFunc(value, unicode.IsControl) < 0
}
