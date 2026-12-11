package accounts

import (
	"context"
	"errors"
	"strings"
	"time"

	handler "github.com/xtls/xray-core/app/proxyman/command"
	"github.com/xtls/xray-core/common/protocol"
	"github.com/xtls/xray-core/common/serial"
	hysteria "github.com/xtls/xray-core/proxy/hysteria/account"
	"github.com/xtls/xray-core/proxy/masque"
	"github.com/xtls/xray-core/proxy/shadowsocks"
	ss2022 "github.com/xtls/xray-core/proxy/shadowsocks_2022"
	"github.com/xtls/xray-core/proxy/trojan"
	"github.com/xtls/xray-core/proxy/vless"
	"github.com/xtls/xray-core/proxy/vmess"
	"github.com/xtls/xray-core/proxy/wireguard"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

func (a entry) native(in Inbound) *protocol.User {
	var message proto.Message
	switch in.Protocol {
	case "vmess":
		message = &vmess.Account{Id: a.ID}
	case "vless":
		message = &vless.Account{Id: a.ID, Flow: a.Flow}
	case "trojan":
		message = &trojan.Account{Password: a.Password}
	case "shadowsocks":
		if strings.HasPrefix(in.Method, "2022-blake3") {
			message = &ss2022.Account{Key: a.Password}
		} else {
			method := strings.ReplaceAll(strings.ToUpper(strings.ReplaceAll(a.Method, "-ietf", "")), "-", "_")
			cipher, known := shadowsocks.CipherType_value[method]
			if !known {
				cipher = 9 // PasarGuard's legacy none/unspecified value.
			}
			message = &shadowsocks.Account{Password: a.Password, CipherType: shadowsocks.CipherType(cipher)}
		}
	case "hysteria", "hysteria2":
		message = &hysteria.Account{Auth: a.Auth}
	case "masque":
		message = &masque.Account{Password: a.Pass}
	case "wireguard":
		message = &wireguard.PeerConfig{PublicKey: a.PublicKey, PreSharedKey: a.PreSharedKey, AllowedIps: a.AllowedIPs}
	}
	return &protocol.User{Email: a.Email, Level: a.Level, Account: serial.ToTypedMessage(message)}
}

func (a entry) validate(in Inbound) error {
	if in.Protocol == "vless" && a.Flow != "" && a.Flow != vless.XRV {
		return errors.New("unsupported VLESS flow in the native account")
	}
	return nil
}

func alterUser(ctx context.Context, client handler.HandlerServiceClient, tag string, op proto.Message) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := client.AlterInbound(ctx, &handler.AlterInboundRequest{Tag: tag, Operation: serial.ToTypedMessage(op)})
	return err
}

func getUser(ctx context.Context, client handler.HandlerServiceClient, tag, email string) (*protocol.User, error) {
	// A cancelled mutation can have reached Xray. Confirm on the same core
	// with one bounded read, but do not replay the mutation.
	observe, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	reply, err := client.GetInboundUsers(observe, &handler.GetInboundUserRequest{Tag: tag, Email: email}, grpc.MaxCallRecvMsgSize(64<<20))
	if len(reply.GetUsers()) == 1 && reply.Users[0].GetEmail() != "" {
		return reply.Users[0], err
	}
	return nil, err
}
