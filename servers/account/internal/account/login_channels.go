package account

import (
	"context"
	"errors"
	"fmt"

	"github.com/haihhhhh/ht_server_game_template/common/protocol"
)

// LoginChannel 将客户端传入的渠道编号映射到账号表已有的渠道名。
type LoginChannel struct {
	ID             uint32 `json:"id"`
	AccountChannel string `json:"account_channel"`
	Verifier       string `json:"verifier,omitempty"`
}

// ChannelVerifier 校验本渠道的凭据，返回渠道确认的稳定用户标识。
// 采用用户名签名的渠道须核实签名覆盖该用户名；换票渠道可从平台响应中取得标识。
type ChannelVerifier func(ctx context.Context, channelID uint32, username, credential string) (string, error)

type configuredChannel struct {
	accountChannel string
	verify         ChannelVerifier
}

type LoginChannels struct {
	byID           map[uint32]configuredChannel
	allowTestLogin bool
}

func NewLoginChannels(channels []LoginChannel, allowTestLogin bool, verifiers map[string]ChannelVerifier) (*LoginChannels, error) {
	if len(channels) == 0 {
		return nil, errors.New("account: 必须配置至少一个登录渠道")
	}
	byID := make(map[uint32]configuredChannel, len(channels))
	accountChannels := make(map[string]uint32, len(channels))
	for _, channel := range channels {
		if channel.ID == 0 || !validPart(channel.AccountChannel, 32) {
			return nil, fmt.Errorf("account: 渠道 %d 的 id 或 account_channel 无效", channel.ID)
		}
		if _, exists := byID[channel.ID]; exists {
			return nil, fmt.Errorf("account: 渠道编号 %d 重复", channel.ID)
		}
		if previousID, exists := accountChannels[channel.AccountChannel]; exists {
			return nil, fmt.Errorf("account: 渠道 %d 和 %d 配置了相同的 account_channel", previousID, channel.ID)
		}
		verify := verifiers[channel.Verifier]
		if channel.Verifier == "" {
			if !allowTestLogin {
				return nil, fmt.Errorf("account: 渠道 %d 未配置凭据验证器，且当前部署不允许手输登录", channel.ID)
			}
			verify = nil
		} else if verify == nil {
			return nil, fmt.Errorf("account: 渠道 %d 的验证器 %q 未注册", channel.ID, channel.Verifier)
		}
		accountChannels[channel.AccountChannel] = channel.ID
		byID[channel.ID] = configuredChannel{accountChannel: channel.AccountChannel, verify: verify}
	}
	return &LoginChannels{byID: byID, allowTestLogin: allowTestLogin}, nil
}

func (channels *LoginChannels) Verify(ctx context.Context, channelID uint32, username, credential string) (Identity, error) {
	channel, exists := channels.byID[channelID]
	if !exists || !protocol.ValidLoginInput(channelID, username, credential) ||
		(username != "" && !validPart(username, protocol.MaxLoginUsernameBytes)) {
		return Identity{}, ErrInvalidIdentity
	}
	if credential == "" {
		if !channels.allowTestLogin {
			return Identity{}, ErrInvalidIdentity
		}
		return Identity{Channel: channel.accountChannel, Subject: username}, nil
	}
	if channel.verify == nil {
		return Identity{}, ErrInvalidIdentity
	}
	subject, err := channel.verify(ctx, channelID, username, credential)
	if err != nil {
		return Identity{}, err
	}
	if !validPart(subject, protocol.MaxLoginUsernameBytes) {
		return Identity{}, ErrInvalidIdentity
	}
	return Identity{Channel: channel.accountChannel, Subject: subject}, nil
}
