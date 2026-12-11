package lifecycle

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/PapilioVPN/xray-node/internal/accounts"
	handler "github.com/xtls/xray-core/app/proxyman/command"
	"github.com/xtls/xray-core/common/protocol"
	hysteria "github.com/xtls/xray-core/proxy/hysteria/account"
	"github.com/xtls/xray-core/proxy/masque"
	"github.com/xtls/xray-core/proxy/shadowsocks"
	"github.com/xtls/xray-core/proxy/shadowsocks_2022"
	"github.com/xtls/xray-core/proxy/trojan"
	"github.com/xtls/xray-core/proxy/vless"
	"github.com/xtls/xray-core/proxy/vmess"
	"github.com/xtls/xray-core/proxy/wireguard"
	"google.golang.org/protobuf/proto"
)

func TestNativeStartupAccounts(t *testing.T) {
	binary := os.Getenv("XRAY_TEST_BINARY")
	if binary == "" {
		t.Skip("set XRAY_TEST_BINARY to the absolute path to the pinned Xray")
	}
	work, err := os.MkdirTemp("", "xnode-users-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(work) })
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	m, err := New(ctx, Settings{Binary: binary, WorkDir: work, RunDir: work, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.Close(); err != nil {
			t.Error(err)
		}
	})

	cert := nativeTLS(t, work)
	secretKey, peer := fixtureKey(t), fixtureKey(t)
	const id = "48db2773-f77c-4da9-be96-c9cd3a46cc10"
	const email = "client@example.test"
	const password = "local-fixture"
	addresses := []string{"192.0.2.1/24"}
	ssKey := "PT09PT09PT09PT09PT09PQ=="
	user := accounts.User{
		Email: email,
		Proxies: accounts.Proxies{
			VMess: &accounts.VMess{ID: id}, VLESS: &accounts.VLESS{ID: id},
			Trojan:      &accounts.Trojan{Password: password},
			Shadowsocks: &accounts.Shadowsocks{Password: password, Method: "aes-128-gcm"},
			Hysteria:    &accounts.Hysteria{Auth: password}, MASQUE: &accounts.MASQUE{Pass: password},
			WireGuard: &accounts.WireGuard{PublicKey: base64.StdEncoding.EncodeToString(peer.PublicKey().Bytes()),
				PeerIPs: []string{"192.0.2.2/32", "198.51.100.2/32"}},
		},
	}

	fixtures := []struct {
		tag, protocol, transport string
		settings                 map[string]any
		assert                   func(proto.Message) bool
	}{
		{"vmess", "vmess", "", nil, func(x proto.Message) bool {
			a, ok := x.(*vmess.Account)
			return ok && a.GetId() == id
		}},
		{"vless", "vless", "", map[string]any{"decryption": "none"}, func(x proto.Message) bool {
			a, ok := x.(*vless.Account)
			return ok && a.GetId() == id
		}},
		{"trojan", "trojan", "", nil, func(x proto.Message) bool {
			a, ok := x.(*trojan.Account)
			return ok && a.GetPassword() == password
		}},
		{"ss", "shadowsocks", "", nil, func(x proto.Message) bool {
			a, ok := x.(*shadowsocks.Account)
			return ok && a.GetPassword() == password && a.GetCipherType() == shadowsocks.CipherType_AES_128_GCM
		}},
		{"ss2022", "shadowsocks", "", map[string]any{"method": "2022-blake3-aes-128-gcm", "password": ssKey}, func(x proto.Message) bool {
			a, ok := x.(*shadowsocks_2022.Account)
			return ok && a.GetKey() == "cRtbb0dIm7n+zwSMDGptiQ=="
		}},
		{"hysteria", "hysteria", "hysteria", map[string]any{"version": 2}, func(x proto.Message) bool {
			a, ok := x.(*hysteria.Account)
			return ok && a.GetAuth() == password
		}},
		{"masque", "masque", "masque", map[string]any{"address": addresses}, func(x proto.Message) bool {
			a, ok := x.(*masque.Account)
			return ok && a.GetPassword() == password
		}},
		{"wireguard", "wireguard", "", map[string]any{"secretKey": hex.EncodeToString(secretKey.Bytes()), "address": addresses}, func(x proto.Message) bool {
			a, ok := x.(*wireguard.PeerConfig)
			return ok && a.GetPublicKey() == hex.EncodeToString(peer.PublicKey().Bytes()) &&
				reflect.DeepEqual(a.GetAllowedIps(), []string{"192.0.2.2/32"})
		}},
	}
	for _, spec := range fixtures {
		t.Run(spec.tag, func(t *testing.T) {
			testCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			if spec.settings == nil {
				spec.settings = map[string]any{}
			}
			target := map[string]any{"tag": spec.tag, "protocol": spec.protocol, "settings": spec.settings}
			if spec.transport != "" || spec.protocol == "wireguard" {
				target["listen"], target["port"] = "127.0.0.1", udpPort(t)
			} else {
				target["listen"] = filepath.Join(work, spec.tag+".sock")
			}
			if spec.transport != "" {
				target["streamSettings"] = map[string]any{"network": spec.transport, "security": "tls", "tlsSettings": cert}
			}
			data, err := json.Marshal(map[string]any{"inbounds": []map[string]any{target}})
			if err != nil {
				t.Fatal(err)
			}
			user.Inbounds = []string{spec.tag}
			info, err := m.Start(StartRequest{Config: string(data), Users: []accounts.User{user}})
			if err != nil || !info.Started {
				t.Fatalf("Start: %+v, %v", info, err)
			}
			t.Cleanup(func() {
				if err := m.Stop(); err != nil {
					t.Error(err)
				}
			})
			p := m.snapshot()
			users, err := handler.NewHandlerServiceClient(p.Connection()).GetInboundUsers(testCtx, &handler.GetInboundUserRequest{Tag: spec.tag})
			if err != nil || len(users.GetUsers()) != 1 || users.Users[0].GetEmail() != email {
				t.Fatalf("native runtime did not expose one configured user: %v", err)
			}
			instance, err := users.Users[0].GetAccount().GetInstance()
			message, ok := instance.(proto.Message)
			if err != nil || !ok || !spec.assert(message) {
				t.Errorf("native account did not match (%T): %v", instance, err)
			}

			// Live removal and re-add must use the same credentials as native
			// startup, and neither live path should replace the process.
			readUser := func() *protocol.User {
				t.Helper()
				current := m.snapshot()
				result, err := handler.NewHandlerServiceClient(current.Connection()).GetInboundUsers(testCtx, &handler.GetInboundUserRequest{Tag: spec.tag, Email: email})
				if err != nil || len(result.GetUsers()) != 1 {
					t.Fatalf("read native account: %v", err)
				}
				return result.Users[0]
			}
			absent := accounts.User{Email: email}
			if same, err := m.SyncUser(testCtx, absent); err != nil || same.ExecutionID != info.ExecutionID || readUser().GetEmail() != "" {
				t.Fatalf("live removal: %+v, %v", same, err)
			}
			if same, err := m.SyncUser(testCtx, user); err != nil || same.ExecutionID != info.ExecutionID || !proto.Equal(readUser(), users.Users[0]) {
				t.Fatalf("live add differs from startup: %+v, %v", same, err)
			}
			if same, err := m.SyncUserBatch(testCtx, []accounts.User{absent}); err != nil || same.ExecutionID != info.ExecutionID || readUser().GetEmail() != "" {
				t.Fatalf("batch removal: %+v, %v", same, err)
			}
			if same, err := m.SyncUserBatch(testCtx, []accounts.User{user}); err != nil || same.ExecutionID != info.ExecutionID || !proto.Equal(readUser(), users.Users[0]) {
				t.Fatalf("batch add differs from startup: %+v, %v", same, err)
			}
			if next, err := m.SyncUsers(testCtx, []accounts.User{user}); err != nil || next.ExecutionID == info.ExecutionID || !proto.Equal(readUser(), users.Users[0]) {
				t.Fatalf("replacement differs from startup: %+v, %v", next, err)
			}

		})
	}
}

func udpPort(t *testing.T) int {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).Port
}

func fixtureKey(t *testing.T) *ecdh.PrivateKey {
	t.Helper()
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func nativeTLS(t *testing.T, dir string) map[string]any {
	t.Helper()
	s := httptest.NewTLSServer(nil)
	cert := s.TLS.Certificates[0]
	s.Close()
	keyData, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	certFile, keyFile := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	for path, block := range map[string]*pem.Block{
		certFile: {Type: "CERTIFICATE", Bytes: cert.Certificate[0]},
		keyFile:  {Type: "PRIVATE KEY", Bytes: keyData},
	} {
		if err := os.WriteFile(path, pem.EncodeToMemory(block), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return map[string]any{"certificates": []map[string]string{{"certificateFile": certFile, "keyFile": keyFile}}}
}
