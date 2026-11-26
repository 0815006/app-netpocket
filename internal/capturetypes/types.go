// Package capturetypes 定义 Go 侧领域类型，与 frontend/src/types/capture.ts 字段级同构。
// 任何一侧字段变更必须同步另一侧（见 .roo/rules/rules.md 第 7 节）。
package capturetypes

// CaptureViewMode 工作区视图维度（对应前端 CaptureViewMode）。
type CaptureViewMode = string // "http" | "nic"

// NavSection 左侧导航分区（对应前端 NavSection）。
type NavSection = string // "workspace" | "engine" | "sessions" | "environment"

// TrafficDirection 流量方向筛选。
type TrafficDirection = string // "all" | "outbound" | "inbound"

// WsFrame WebSocket 单帧记录。
type WsFrame struct {
	ID        string `json:"id"`
	Time      string `json:"time"`
	Direction string `json:"direction"` // "send" | "recv"
	Opcode    string `json:"opcode"`    // "text" | "binary" | "ping" | "pong"
	Payload   string `json:"payload"`
	SizeBytes int64  `json:"sizeBytes"`
}

// HttpRecord 应用层报文记录（索引部分全量落 http_index.jsonl；正文仅存文件引用）。
type HttpRecord struct {
	ID                string            `json:"id"`
	Index             int               `json:"index"`
	Timestamp         string            `json:"timestamp"`
	Method            string            `json:"method"`
	Protocol          string            `json:"protocol"` // HTTPS | HTTP | WS | WSS | TUNNEL
	StatusCode        int               `json:"statusCode"`
	Host              string            `json:"host"`
	Path              string            `json:"path"`
	URL               string            `json:"url"`
	ContentType       string            `json:"contentType"`
	DurationMs        int64             `json:"durationMs"`
	CapturedAtMillis  int64             `json:"capturedAtMillis,omitempty"` // 毫秒级采集时间（HAR 时间戳用）
	RequestSizeBytes  int64             `json:"requestSizeBytes"`
	ResponseSizeBytes int64             `json:"responseSizeBytes"`
	Direction         string            `json:"direction"` // outbound | inbound
	ClientIP          string            `json:"clientIp"`
	RemoteIP          string            `json:"remoteIp"`
	RequestHeaders    map[string]string `json:"requestHeaders"`
	RequestBody       string            `json:"requestBody,omitempty"` // 详情接口按需填充
	ResponseHeaders   map[string]string `json:"responseHeaders"`
	ResponseBody      string            `json:"responseBody,omitempty"` // 详情接口按需填充
	Gzipped           bool              `json:"gzipped"`
	Bypassed          bool              `json:"bypassed,omitempty"`
	WsFrames          []WsFrame         `json:"wsFrames,omitempty"`
	ReqBodyFile       string            `json:"reqBodyFile"`
	ResBodyFile       string            `json:"resBodyFile"`
}

// ProtocolNode 协议树节点（字节区间用于前端 Hex 联动高亮）。
type ProtocolNode struct {
	ID          string         `json:"id"`
	Label       string         `json:"label"`
	Summary     string         `json:"summary"`
	StartOffset int            `json:"startOffset"`
	EndOffset   int            `json:"endOffset"`
	Children    []ProtocolNode `json:"children,omitempty"`
}

// NicPacket 底层网卡数据包记录。
type NicPacket struct {
	ID              string         `json:"id"`
	Index           int            `json:"index"`
	Timestamp       string         `json:"timestamp"`
	RelativeTimeSec float64        `json:"relativeTimeSec"`
	Direction       string         `json:"direction"`                 // outbound | inbound
	CapturedAtNanos int64          `json:"capturedAtNanos,omitempty"` // 纳秒级采集时间（pcapng 时间戳用）
	SrcIP           string         `json:"srcIp"`
	SrcPort         *int           `json:"srcPort"`
	DstIP           string         `json:"dstIp"`
	DstPort         *int           `json:"dstPort"`
	Protocol        string         `json:"protocol"` // TCP | TLSv1.3 | HTTP | DNS | UDP | QUIC | ICMP | ARP
	Length          int            `json:"length"`
	CapturedLength  int            `json:"capturedLength"`
	Truncated       bool           `json:"truncated"`
	Info            string         `json:"info"`
	RawBytes        []byte         `json:"rawBytes"`
	ProtocolTree    []ProtocolNode `json:"protocolTree"`
}

// NetworkInterface 本机网络接口。
type NetworkInterface struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	IP          string `json:"ip"`
	MAC         string `json:"mac"`
	Status      string `json:"status"` // "Up" | "Down"
	Kind        string `json:"kind"`   // Ethernet | Wi-Fi | Loopback | Virtual
	RxPackets   uint64 `json:"rxPackets"`
	TxPackets   uint64 `json:"txPackets"`
}

// BypassRule HTTPS 白名单放行规则（命中则 TUNNEL 直通不解密）。
type BypassRule struct {
	ID      string `json:"id"`
	Pattern string `json:"pattern"` // 支持 *.domain.com 通配
	Enabled bool   `json:"enabled"`
	Note    string `json:"note"`
}

// ProxyConfig HTTP/HTTPS 代理引擎配置。
type ProxyConfig struct {
	ListenHost          string       `json:"listenHost"` // "127.0.0.1" | "0.0.0.0"
	ListenPort          int          `json:"listenPort"`
	SystemProxyEnabled  bool         `json:"systemProxyEnabled"`
	LanAccessEnabled    bool         `json:"lanAccessEnabled"`
	HTTPSDecryptEnabled bool         `json:"httpsDecryptEnabled"`
	CaGenerated         bool         `json:"caGenerated"`
	CaTrusted           bool         `json:"caTrusted"`
	CaFingerprint       string       `json:"caFingerprint"`
	CaGeneratedAt       string       `json:"caGeneratedAt"`
	BypassRules         []BypassRule `json:"bypassRules"`
}

// NicConfig 网卡抓包引擎配置。
type NicConfig struct {
	SelectedInterfaceID string `json:"selectedInterfaceId"`
	BPFFilter           string `json:"bpfFilter"`
	MaxPackets          int    `json:"maxPackets"`
	SnaplenBytes        int    `json:"snaplenBytes"`
	PromiscuousMode     bool   `json:"promiscuousMode"`
}

// SessionFolder 会话目录元信息（meta.json 同构）。
type SessionFolder struct {
	ID         string `json:"id"`
	FolderName string `json:"folderName"`
	Title      string `json:"title"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
	DaysAgo    int    `json:"daysAgo"`
	Status     string `json:"status"` // active | paused | archived
	HTTPCount  int    `json:"httpCount"`
	NicCount   int    `json:"nicCount"`
	SizeBytes  int64  `json:"sizeBytes"`
	Notes      string `json:"notes"`
}

// EnvCheckItem 环境自检项。
type EnvCheckItem struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Category        string `json:"category"` // runtime | driver | certificate | permission
	Status          string `json:"status"`   // ok | warn | error
	VersionOrDetail string `json:"versionOrDetail"`
	Description     string `json:"description"`
	Guidance        string `json:"guidance"`
	ActionLabel     string `json:"actionLabel"`
}

// AppToast 全局通知。
type AppToast struct {
	ID      string `json:"id"`
	Type    string `json:"type"` // info | success | warning | error
	Message string `json:"message"`
}
