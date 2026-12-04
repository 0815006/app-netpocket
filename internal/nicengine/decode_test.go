package nicengine

import (
	"encoding/binary"
	"testing"
	"time"

	"github.com/google/gopacket"
)

// buildTCPPacket 构造一个 IPv4/TCP 以太网帧（对齐原型 packetHelpers.ts 布局）。
// 返回 raw 字节、预期 src/dst、端口与 payload 起始偏移。
func buildTCPPacket(t *testing.T) ([]byte, string, string, int, int, int) {
	t.Helper()
	dstMAC := []byte{0xd8, 0x0d, 0x17, 0x42, 0x9e, 0x01}
	srcMAC := []byte{0x04, 0x7c, 0x16, 0x8a, 0x3b, 0x10}
	srcIP := "192.168.1.100"
	dstIP := "8.8.8.8"
	srcPort := 52100
	dstPort := 443
	payload := []byte("GET / HTTP/1.1\r\nHost: example.com\r\n\r\n")

	raw := make([]byte, 0, 14+20+20+len(payload))
	raw = append(raw, dstMAC...)
	raw = append(raw, srcMAC...)
	raw = append(raw, 0x08, 0x00) // EtherType IPv4

	// IPv4 头（IHL=20，protocol=TCP(6)，totalLen=40+payload）
	ipTotal := 20 + 20 + len(payload)
	ip := make([]byte, 20)
	ip[0] = 0x45
	binary.BigEndian.PutUint16(ip[2:4], uint16(ipTotal))
	binary.BigEndian.PutUint16(ip[4:6], 1000)
	ip[8] = 64 // TTL
	ip[9] = 6  // TCP
	copy(ip[12:16], []byte{192, 168, 1, 100})
	copy(ip[16:20], []byte{8, 8, 8, 8})
	raw = append(raw, ip...)

	// TCP 头（DataOffset=20）
	tcp := make([]byte, 20)
	binary.BigEndian.PutUint16(tcp[0:2], uint16(srcPort))
	binary.BigEndian.PutUint16(tcp[2:4], uint16(dstPort))
	binary.BigEndian.PutUint32(tcp[4:8], 0x3a9104aa)
	binary.BigEndian.PutUint32(tcp[8:12], 0x7c221801)
	tcp[12] = 0x50 // DataOffset=5 (20B)
	tcp[13] = 0x18 // PSH+ACK
	raw = append(raw, tcp...)
	raw = append(raw, payload...)

	return raw, srcIP, dstIP, srcPort, dstPort, 14 + 20 + 20
}

func TestDecodeTCPPacket(t *testing.T) {
	raw, srcIP, dstIP, srcPort, dstPort, appStart := buildTCPPacket(t)
	ci := gopacket.CaptureInfo{
		Timestamp:     time.Unix(1_700_000_000, 500_000_000),
		CaptureLength: len(raw),
		Length:        len(raw),
	}
	local := map[string]bool{srcIP: true}
	pkt := decodePacket(raw, ci, local, time.Unix(1_700_000_000, 0), 7)

	if pkt.Index != 7 {
		t.Fatalf("Index = %d, want 7", pkt.Index)
	}
	if pkt.SrcIP != srcIP || pkt.DstIP != dstIP {
		t.Fatalf("ip = %s → %s, want %s → %s", pkt.SrcIP, pkt.DstIP, srcIP, dstIP)
	}
	if pkt.SrcPort == nil || *pkt.SrcPort != srcPort {
		t.Fatalf("SrcPort = %v, want %d", pkt.SrcPort, srcPort)
	}
	if pkt.DstPort == nil || *pkt.DstPort != dstPort {
		t.Fatalf("DstPort = %v, want %d", pkt.DstPort, dstPort)
	}
	if pkt.Direction != "outbound" {
		t.Fatalf("Direction = %s, want outbound（本机源地址）", pkt.Direction)
	}
	if pkt.Protocol != "HTTP" {
		t.Fatalf("Protocol = %s, want HTTP（443 端口 + GET 载荷）", pkt.Protocol)
	}
	if pkt.Length != len(raw) || pkt.CapturedLength != len(raw) || pkt.Truncated {
		t.Fatalf("长度字段异常: length=%d captured=%d truncated=%v", pkt.Length, pkt.CapturedLength, pkt.Truncated)
	}

	// 协议树断言：Frame → Ethernet II → IPv4 → TCP → HTTP Payload。
	labels := make([]string, 0, len(pkt.ProtocolTree))
	for _, n := range pkt.ProtocolTree {
		labels = append(labels, n.Label)
	}
	wantLabels := []string{"Frame 7", "Ethernet II", "Internet Protocol Version 4", "Transmission Control Protocol (TCP)", "HTTP Payload"}
	if len(labels) != len(wantLabels) {
		t.Fatalf("协议树节点数 = %d, want %d；labels=%v", len(labels), len(wantLabels), labels)
	}
	for i := range wantLabels {
		if labels[i] != wantLabels[i] {
			t.Fatalf("协议树节点[%d] = %q, want %q", i, labels[i], wantLabels[i])
		}
	}

	// 关键字节区间：Ethernet 0-13、IPv4 14-33、TCP 34-53、App 54..end。
	tree := pkt.ProtocolTree
	if tree[0].StartOffset != 0 || tree[0].EndOffset != len(raw)-1 {
		t.Fatalf("Frame 区间 = [%d,%d], want [0,%d]", tree[0].StartOffset, tree[0].EndOffset, len(raw)-1)
	}
	if tree[1].StartOffset != 0 || tree[1].EndOffset != 13 {
		t.Fatalf("Ethernet 区间 = [%d,%d], want [0,13]", tree[1].StartOffset, tree[1].EndOffset)
	}
	if tree[2].StartOffset != 14 || tree[2].EndOffset != 33 {
		t.Fatalf("IPv4 区间 = [%d,%d], want [14,33]", tree[2].StartOffset, tree[2].EndOffset)
	}
	if tree[3].StartOffset != 34 || tree[3].EndOffset != 53 {
		t.Fatalf("TCP 区间 = [%d,%d], want [34,53]", tree[3].StartOffset, tree[3].EndOffset)
	}
	if tree[4].StartOffset != appStart || tree[4].EndOffset != len(raw)-1 {
		t.Fatalf("App 区间 = [%d,%d], want [%d,%d]", tree[4].StartOffset, tree[4].EndOffset, appStart, len(raw)-1)
	}

	// IPv4 子节点：src/dst 摘要。
	ip := tree[2]
	if len(ip.Children) != 6 {
		t.Fatalf("IPv4 子节点数 = %d, want 6", len(ip.Children))
	}
	if ip.Children[4].Summary != srcIP || ip.Children[5].Summary != dstIP {
		t.Fatalf("IPv4 地址子节点 = %s/%s, want %s/%s", ip.Children[4].Summary, ip.Children[5].Summary, srcIP, dstIP)
	}
}

func TestDecodeSnaplenTruncation(t *testing.T) {
	raw, _, _, _, _, _ := buildTCPPacket(t)
	// 截断到仅保留 Ethernet + IPv4 头（14+20=34 字节），触发 Snaplen 截断。
	truncated := raw[:34]
	ci := gopacket.CaptureInfo{
		Timestamp:     time.Now(),
		CaptureLength: len(truncated),
		Length:        len(raw),
	}
	pkt := decodePacket(truncated, ci, map[string]bool{}, time.Now(), 1)

	if !pkt.Truncated {
		t.Fatal("Truncated = false, want true（captured < wire length）")
	}
	if pkt.CapturedLength != 34 || pkt.Length != len(raw) {
		t.Fatalf("captured=%d length=%d, want 34/%d", pkt.CapturedLength, pkt.Length, len(raw))
	}
	// Frame 摘要应包含 Snaplen 截断提示。
	if len(pkt.ProtocolTree) == 0 || !containsString(pkt.ProtocolTree[0].Summary, "Snaplen 截断") {
		t.Fatalf("Frame 摘要未包含 Snaplen 截断提示: %+v", pkt.ProtocolTree[0].Summary)
	}
}

func TestDecodeARP(t *testing.T) {
	dstMAC := []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	srcMAC := []byte{0x04, 0x7c, 0x16, 0x8a, 0x3b, 0x10}
	srcIP := "192.168.1.100"
	dstIP := "192.168.1.1"

	raw := make([]byte, 0, 14+28)
	raw = append(raw, dstMAC...)
	raw = append(raw, srcMAC...)
	raw = append(raw, 0x08, 0x06) // EtherType ARP
	arp := make([]byte, 28)
	binary.BigEndian.PutUint16(arp[0:2], 0x0001) // Hardware type Ethernet
	binary.BigEndian.PutUint16(arp[2:4], 0x0800) // Protocol IPv4
	arp[4] = 6                                   // HLEN
	arp[5] = 4                                   // PLEN
	binary.BigEndian.PutUint16(arp[6:8], 0x0001) // Opcode request
	copy(arp[8:14], srcMAC)
	copy(arp[14:18], []byte{192, 168, 1, 100})
	copy(arp[24:28], []byte{192, 168, 1, 1})
	raw = append(raw, arp...)

	pkt := decodePacket(raw, gopacket.CaptureInfo{Timestamp: time.Now(), CaptureLength: len(raw), Length: len(raw)}, map[string]bool{}, time.Now(), 2)

	if pkt.Protocol != "ARP" {
		t.Fatalf("Protocol = %s, want ARP", pkt.Protocol)
	}
	if pkt.SrcIP != srcIP || pkt.DstIP != dstIP {
		t.Fatalf("ARP ip = %s → %s, want %s → %s", pkt.SrcIP, pkt.DstIP, srcIP, dstIP)
	}
	labels := make([]string, 0, len(pkt.ProtocolTree))
	for _, n := range pkt.ProtocolTree {
		labels = append(labels, n.Label)
	}
	if len(labels) != 3 || labels[2] != "Address Resolution Protocol (ARP)" {
		t.Fatalf("ARP 协议树异常: %v", labels)
	}
}

func containsString(haystack, needle string) bool {
	return len(needle) > 0 && len(haystack) >= len(needle) && indexOfString(haystack, needle) >= 0
}

func indexOfString(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// TestDecodeTruncatedTCPNoPanic 回归：TCP dataOffset 由报文自身声明（0 或最大 60），
// Snaplen 截断时可能远超实际捕获长度。未夹取区间时 raw[appStart:] 会越界 panic，
// 导致抓包 goroutine 崩溃（NFR-7 禁止 panic）。
func TestDecodeTruncatedTCPNoPanic(t *testing.T) {
	for _, doff := range []byte{0x00, 0x50, 0xF0} {
		for _, n := range []int{54, 60, 74, 100} {
			raw := make([]byte, n)
			raw[12], raw[13] = 0x08, 0x00 // EtherType IPv4
			raw[14] = 0x45                // IHL = 20
			raw[23] = 0x06                // protocol TCP
			raw[34+12] = doff             // TCP data offset 字段
			ci := gopacket.CaptureInfo{Timestamp: time.Now(), Length: 200, CaptureLength: n}
			pkt := decodePacket(raw, ci, map[string]bool{}, time.Now(), 1)
			if pkt == nil {
				t.Fatalf("decodePacket 返回 nil (doff=%#x len=%d)", doff, n)
			}
		}
	}
}
