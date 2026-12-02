// client 是有限次请求的接入示例，不是生产 SDK，也不自动重试业务操作。
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"time"

	"github.com/golang/protobuf/proto"
	"github.com/gorilla/websocket"
	"github.com/haihhhhh/ht_server_frame/protocol"
	"github.com/haihhhhh/ht_server_game_template/common/gamedata"
	pb "github.com/haihhhhh/ht_server_game_template/common/protocol/generated"
	"github.com/haihhhhh/ht_server_game_template/infrastructure/logging"
	"github.com/topfreegames/pitaya/v2/conn/codec"
	"github.com/topfreegames/pitaya/v2/conn/message"
	"github.com/topfreegames/pitaya/v2/conn/packet"
	"github.com/topfreegames/pitaya/v2/protos"
)

func main() {
	os.Exit(logging.Run("client", run))
}
func run() error {
	address := flag.String("url", "ws://127.0.0.1:3250/", "网关地址")
	channelID := flag.Uint64("channel-id", 0, "登录渠道 ID，必填")
	username := flag.String("username", "", "内网用户名或平台用户标识，平台凭据从 HT_LOGIN_CREDENTIAL 读取")
	zone := flag.String("zone", "default", "逻辑区服")
	directoryOnly := flag.Bool("directory-only", false, "只登录和查看目录，不进入角色")
	boss := flag.Bool("boss", false, "调用公共 Boss 示例，需要 world 服务")
	useExp := flag.Int64("use-exp-item", 0, "使用经验道具数量，零表示不调用")
	flag.Parse()
	if *channelID == 0 || *channelID > math.MaxUint32 {
		return errors.New("set -channel-id to a value between 1 and 4294967295")
	}
	loginRequest := &pb.LoginReq{
		ChannelId:  uint32(*channelID),
		Username:   *username,
		Credential: os.Getenv("HT_LOGIN_CREDENTIAL"),
	}
	if loginRequest.Username == "" && loginRequest.Credential == "" {
		return errors.New("set -username for a test login or provide credentials in HT_LOGIN_CREDENTIAL")
	}
	catalog, err := pb.NewProtocolCatalog()
	if err != nil {
		return err
	}
	conn, _, err := (&websocket.Dialer{HandshakeTimeout: 3 * time.Second}).Dial(*address, nil)
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetReadLimit(65536)
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	client := &sampleConnection{
		socket:  conn,
		catalog: catalog,
		decoder: codec.NewPomeloPacketDecoder(),
	}
	if err = client.handshake(); err != nil {
		return err
	}
	login := new(pb.LoginRep)
	if err = client.call(loginRequest, login); err != nil {
		return err
	}
	fmt.Println("登录完成")
	zones := new(pb.ListZonesRep)
	if err = client.call(&pb.ListZonesReq{}, zones); err != nil {
		return err
	}
	for _, z := range zones.Zones {
		fmt.Printf("逻辑区：%s %s，开放：%t，角色数量：%d\n", z.Id, z.Name, z.Open, len(z.Roles))
		for _, role := range z.Roles {
			fmt.Printf("  角色：%d %s（%s）\n", role.Id, role.Name, role.Status)
		}
	}
	if *directoryOnly {
		return nil
	}
	entered := new(pb.EnterRep)
	if err = client.call(&pb.EnterReq{Zone: *zone}, entered); err != nil {
		return err
	}
	state := entered.State
	if state == nil {
		return errors.New("enter response has no player state")
	}
	fmt.Printf("进入角色：%d，登录次数：%d\n", state.RoleId, state.LoginCount)
	preferences := new(pb.SetPreferencesRep)
	if err = client.call(&pb.SetPreferencesReq{Preferences: "sample-setting"}, preferences); err != nil {
		return err
	}
	state.Preferences = preferences.Preferences
	fmt.Println("当前设置：", state.Preferences)
	if *boss {
		result := new(pb.AttackBossRep)
		if err = client.call(&pb.AttackBossReq{}, result); err != nil {
			return err
		}
		fmt.Printf("Boss 剩余血量：%d，个人剩余次数：%d\n", result.BossHp, result.ChallengesLeft)
	}
	if *useExp > 0 {
		used := new(pb.UseExpItemRep)
		if err = client.call(&pb.UseExpItemReq{
			ItemId: gamedata.StarterExpItemID,
			Count:  *useExp,
		}, used); err != nil {
			return err
		}
		fmt.Printf("道具：%d，剩余：%d，经验：%d，等级：%d\n", used.ItemId, used.RemainingCount, used.Experience, used.Level)
	}
	left := new(pb.LeaveRep)
	if err = client.call(&pb.LeaveReq{}, left); err != nil {
		return err
	}
	fmt.Println("已离开，最后保存确认：", left.SaveConfirmed)
	return nil
}

type sampleConnection struct {
	socket   *websocket.Conn
	catalog  *protocol.Catalog
	decoder  *codec.PomeloPacketDecoder
	pending  []*packet.Packet
	sequence uint
}

func (client *sampleConnection) handshake() error {
	if err := client.writePacket(packet.Handshake, []byte(`{"sys":{"type":"go-example","version":"1"},"user":{}}`)); err != nil {
		return err
	}
	reply, err := client.readPacket()
	if err != nil {
		return err
	}
	var response struct {
		Code int `json:"code"`
	}
	if reply.Type != packet.Handshake || json.Unmarshal(reply.Data, &response) != nil || response.Code != 200 {
		return errors.New("handshake rejected")
	}
	return client.writePacket(packet.HandshakeAck, nil)
}

// 【示例客户端｜R01、R12】一次发送一个请求。等待对应响应时仍处理心跳和主动推送。
func (client *sampleConnection) call(req, reply proto.Message) error {
	client.sequence++
	_ = client.socket.SetReadDeadline(time.Now().Add(5 * time.Second))
	_ = client.socket.SetWriteDeadline(time.Now().Add(5 * time.Second))
	encoded, err := client.catalog.EncodeRequest(client.sequence, req)
	if err != nil {
		return err
	}
	if err = client.writePacket(packet.Data, encoded); err != nil {
		return err
	}
	for {
		incoming, err := client.readPacket()
		if err != nil {
			return err
		}
		if incoming.Type == packet.Heartbeat {
			if err = client.writePacket(packet.Heartbeat, nil); err != nil {
				return err
			}
			continue
		}
		if incoming.Type != packet.Data {
			return errors.New("connection ended")
		}
		response, number, err := client.catalog.DecodeServer(incoming.Data)
		if err != nil {
			return err
		}
		if response.Type == message.Push {
			fmt.Println("推送消息类型：", response.Route)
			continue
		}
		if response.Type != message.Response || response.ID != client.sequence {
			return errors.New("unexpected response sequence")
		}
		if response.Err {
			var failure protos.Error
			if err = proto.Unmarshal(response.Data, &failure); err != nil {
				return err
			}
			return fmt.Errorf("request failed: %s", failure.Code)
		}
		expectedID, ok := client.catalog.MessageID(reply)
		if !ok || expectedID != number {
			return errors.New("unexpected response message type")
		}
		return proto.Unmarshal(response.Data, reply)
	}
}

func (client *sampleConnection) writePacket(kind packet.Type, data []byte) error {
	encoded, err := codec.NewPomeloPacketEncoder().Encode(kind, data)
	if err != nil {
		return err
	}
	return client.socket.WriteMessage(websocket.BinaryMessage, encoded)
}

func (client *sampleConnection) readPacket() (*packet.Packet, error) {
	for len(client.pending) == 0 {
		_, data, err := client.socket.ReadMessage()
		if err != nil {
			return nil, err
		}
		client.pending, err = client.decoder.Decode(data)
		if err != nil {
			return nil, err
		}
	}
	next := client.pending[0]
	client.pending = client.pending[1:]
	return next, nil
}
