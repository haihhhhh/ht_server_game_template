package modules

import (
	"context"
	"errors"

	"github.com/golang/protobuf/proto"
	"github.com/haihhhhh/ht_server_frame/protocol"
	"github.com/haihhhhh/ht_server_game_template/common/clusterlink"
)

// ActionResult 是玩家循环交还给 game RPC 的一次完整业务结果。
type ActionResult struct {
	Response proto.Message
	Pushes   []protocol.PushPacket
}

// ReplyPushes 由同一玩家的组件共用。需在响应后推送的组件，嵌入它的指针即可。
type ReplyPushes struct {
	active *ActionResult
	bytes  int
	err    error
}

// PostPush 在玩家循环中登记推送。没有对应请求时（例如 Tick）直接跳过。
func (pending *ReplyPushes) PostPush(message proto.Message) {
	if pending == nil || pending.active == nil || pending.err != nil {
		return
	}
	packet, err := clusterlink.NewPushPacket(message)
	if err != nil {
		pending.err = err
		return
	}
	// 估入空消息的固定开销，防止大量空推送占满内部 RPC 信封。
	pending.bytes += len(packet.Payload) + 32
	if pending.bytes > 48*1024 {
		pending.err = errors.New("post-reply pushes exceed the internal message size limit")
		return
	}
	pending.active.Pushes = append(pending.active.Pushes, packet)
}

func (components *PlayerComponents) RunAction(ctx context.Context, run Action) (ActionResult, error) {
	var result ActionResult
	components.ReplyPushes = ReplyPushes{active: &result}
	// panic 也要断开和本次请求的关联，避免下一条请求或 Tick 读取残留推送。
	defer func() { components.ReplyPushes = ReplyPushes{} }()
	response, err := run(ctx, components)
	if err != nil {
		return ActionResult{}, err
	}
	if components.ReplyPushes.err != nil {
		return ActionResult{}, components.ReplyPushes.err
	}
	result.Response = response
	return result, nil
}
