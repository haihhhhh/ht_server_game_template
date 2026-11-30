package protocol

const (
	MaxLoginUsernameBytes   = 191
	maxLoginCredentialBytes = 4 * 1024
	// MaxLoginPayloadBytes 限制整个登录包，包括各字段及 Protobuf 编码开销。
	MaxLoginPayloadBytes = 5 * 1024
)

// ValidLoginInput 检查必填的渠道 ID 和登录字段长度，具体渠道的验证交给账号服务。
func ValidLoginInput(channelID uint32, username, credential string) bool {
	return channelID != 0 && (username != "" || credential != "") &&
		len(username) <= MaxLoginUsernameBytes && len(credential) <= maxLoginCredentialBytes
}
