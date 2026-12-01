package clusterlink

import (
	"reflect"

	"github.com/golang/protobuf/proto"
	"github.com/golang/protobuf/ptypes/wrappers"
	"github.com/haihhhhh/ht_server_frame/access"
	"github.com/haihhhhh/ht_server_frame/protocol"
	pb "github.com/haihhhhh/ht_server_game_template/common/protocol/generated"
)

// ConnectionPush 是服务间的定向推送信封，客户端不能指定目标连接。
type ConnectionPush struct {
	Binding   Binding
	MessageID uint16
	Payload   []byte
}

var pushCatalog, pushCatalogErr = pb.NewProtocolCatalog()

func EncodePush(binding Binding, message proto.Message) (*wrappers.BytesValue, error) {
	packet, err := NewPushPacket(message)
	if err != nil {
		return nil, err
	}
	return Encode(ConnectionPush{Binding: binding, MessageID: packet.MessageID, Payload: packet.Payload})
}

// NewPushPacket 在玩法仍持有消息时完成编码；随后的修改不会改变待发内容。
func NewPushPacket(message proto.Message) (protocol.PushPacket, error) {
	var packet protocol.PushPacket
	if pushCatalogErr != nil {
		return packet, pushCatalogErr
	}
	if nilPayload(message) || proto.Size(message) > 48*1024 {
		return packet, access.ErrForbidden
	}
	id, ok := pushCatalog.MessageID(message)
	if !ok {
		return packet, access.ErrForbidden
	}
	payload, err := proto.Marshal(message)
	if err != nil {
		return packet, err
	}
	return protocol.PushPacket{MessageID: id, Payload: payload}, nil
}

func (push ConnectionPush) Message() (proto.Message, error) {
	if pushCatalogErr != nil {
		return nil, pushCatalogErr
	}
	name, ok := pushCatalog.MessageName(push.MessageID)
	if !ok || len(push.Payload) > 48*1024 {
		return nil, access.ErrForbidden
	}
	messageType := proto.MessageType(name)
	if messageType == nil || messageType.Kind() != reflect.Ptr {
		return nil, access.ErrForbidden
	}
	message := reflect.New(messageType.Elem()).Interface().(proto.Message)
	if err := proto.Unmarshal(push.Payload, message); err != nil {
		return nil, access.ErrForbidden
	}
	return message, nil
}
