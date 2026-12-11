package accounts

type User struct {
	Email    string   `json:"email"`
	Inbounds []string `json:"inbounds"`
	Proxies  Proxies  `json:"proxies"`
}

type Proxies struct {
	VMess       *VMess       `json:"vmess,omitempty"`
	VLESS       *VLESS       `json:"vless,omitempty"`
	Trojan      *Trojan      `json:"trojan,omitempty"`
	Shadowsocks *Shadowsocks `json:"shadowsocks,omitempty"`
	WireGuard   *WireGuard   `json:"wireguard,omitempty"`
	Hysteria    *Hysteria    `json:"hysteria,omitempty"`
	MASQUE      *MASQUE      `json:"masque,omitempty"`
}

type VMess struct {
	ID string `json:"id"`
}

type VLESS struct {
	ID   string `json:"id"`
	Flow string `json:"flow,omitempty"`
}

type Trojan struct {
	Password string `json:"password"`
}

type Shadowsocks struct {
	Password string `json:"password"`
	Method   string `json:"method,omitempty"`
}

type WireGuard struct {
	PublicKey    string   `json:"public_key"`
	PeerIPs      []string `json:"peer_ips"`
	PreSharedKey string   `json:"pre_shared_key,omitempty"`
}

type Hysteria struct {
	Auth string `json:"auth"`
}

type MASQUE struct {
	Pass string `json:"pass"`
}
