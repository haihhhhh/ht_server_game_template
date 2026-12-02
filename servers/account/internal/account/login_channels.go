package account

import (
	"context"
	"errors"
	"fmt"

	"github.com/haihhhhh/ht_server_game_template/common/protocol"
)

// LoginChannel 为协议和账号表共用的渠道编号指定凭据验证器。
type LoginChannel struct {
	ChannelID uint32 `json:"channel_id"`
	Verifier  string `json:"verifier,omitempty"`
}

// ChannelVerifier 校验本渠道的凭据，返回渠道确认的稳定用户标识。
// 采用用户名签名的渠道须核实签名覆盖该用户名；换票渠道可从平台响应中取得标识。
type ChannelVerifier func(ctx context.Context, channelID uint32, username, credential string) (string, error)

type LoginChannels struct {
	verifierByChannelID map[uint32]ChannelVerifier
	allowTestLogin      bool
}

func NewLoginChannels(channels []LoginChannel, allowTestLogin bool, verifiers map[string]ChannelVerifier) (*LoginChannels, error) {
	if len(channels) == 0 {
		return nil, errors.New("account: configure at least one login channel")
	}
	verifierByChannelID := make(map[uint32]ChannelVerifier, len(channels))
	for _, channel := range channels {
		if channel.ChannelID == 0 {
			return nil, errors.New("account: channel_id must be greater than zero")
		}
		if _, exists := verifierByChannelID[channel.ChannelID]; exists {
			return nil, fmt.Errorf("account: duplicate channel ID %d", channel.ChannelID)
		}
		verify := verifiers[channel.Verifier]
		if channel.Verifier == "" {
			if !allowTestLogin {
				return nil, fmt.Errorf("account: channel %d has no credential verifier and test login is disabled", channel.ChannelID)
			}
			verify = nil
		} else if verify == nil {
			return nil, fmt.Errorf("account: channel %d uses unregistered verifier %q", channel.ChannelID, channel.Verifier)
		}
		verifierByChannelID[channel.ChannelID] = verify
	}
	return &LoginChannels{
		verifierByChannelID: verifierByChannelID,
		allowTestLogin:      allowTestLogin,
	}, nil
}

func (channels *LoginChannels) Verify(ctx context.Context, channelID uint32, username, credential string) (Identity, error) {
	verify, exists := channels.verifierByChannelID[channelID]
	if !exists || !protocol.ValidLoginInput(channelID, username, credential) ||
		(username != "" && !validPart(username, protocol.MaxLoginUsernameBytes)) {
		return Identity{}, ErrInvalidIdentity
	}
	if credential == "" {
		if !channels.allowTestLogin {
			return Identity{}, ErrInvalidIdentity
		}
		return Identity{ChannelID: channelID, Subject: username}, nil
	}
	if verify == nil {
		return Identity{}, ErrInvalidIdentity
	}
	subject, err := verify(ctx, channelID, username, credential)
	if err != nil {
		return Identity{}, err
	}
	if !validPart(subject, protocol.MaxLoginUsernameBytes) {
		return Identity{}, ErrInvalidIdentity
	}
	return Identity{ChannelID: channelID, Subject: subject}, nil
}
