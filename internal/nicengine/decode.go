// decode.go —— 网卡包分层解码：Ethernet → IPv4 / ARP → TCP / UDP / ICMP。
// 协议树字节区间与前端 Hex 联动对齐原型 netpocket-网络抓包/src/utils/packetHelpers.ts
// 的 buildNicPacketBytesAndTree（Frame 0..capLen-1、Ethernet 0-13、IPv4 14-33、传输层 transportStart..）。
package nicengine

import (
	"encoding/binary"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/google/gopacket"

	"netpocket/internal/capturetypes"
)

// decodePacket 把一条原始以太网帧解码为 NicPacket（含协议树与方向识别）。
func decodePacket(raw []byte, ci gopacket.CaptureInfo, localIPs map[string]bool, base time.Time, idx int64) *capturetypes.NicPacket {
	ts := ci.Timestamp
	rel := ts.Sub(base).Seconds()
	if rel < 0 {
		rel = 0
	}

	pkt := &capturetypes.NicPacket{
		ID:              packetID(idx, ts),
		Index:           int(idx),
		Timestamp:       ts.Format("15:04:05.000"),
		RelativeTimeSec: rel,
		CapturedAtNanos: ts.UnixNano(),
		Length:          ci.Length,
		CapturedLength:  len(raw),
		Truncated:       len(raw) < ci.Length,
		ProtocolTree:    make([]capturetypes.ProtocolNode, 0, 4),
	}

	if len(raw) < 14 {
		pkt.Protocol = "Ethernet"
		pkt.Info = "截断的以太网帧"
		pkt.ProtocolTree = append(pkt.ProtocolTree, frameNode(idx, 0, len(raw)-1, ci.Length, len(raw)))
		return pkt
	}

	dstMAC := raw[0:6]
	srcMAC := raw[6:12]
	etherType := binary.BigEndian.Uint16(raw[12:14])
	capEnd := len(raw) - 1

	// Frame 节点覆盖整帧。
	pkt.ProtocolTree = append(pkt.ProtocolTree, frameNode(idx, 0, capEnd, ci.Length, len(raw)))

	ethEnd := 13
	if capEnd < ethEnd {
		ethEnd = capEnd
	}
	pkt.ProtocolTree = append(pkt.ProtocolTree, capturetypes.ProtocolNode{
		ID:          fmt.Sprintf("%s-eth", pkt.ID),
		Label:       "Ethernet II",
		Summary:     fmt.Sprintf("Src: %s · Dst: %s", macString(srcMAC), macString(dstMAC)),
		StartOffset: 0,
		EndOffset:   ethEnd,
		Children: []capturetypes.ProtocolNode{
			{ID: pkt.ID + "-eth-dst", Label: "Destination", Summary: macString(dstMAC), StartOffset: 0, EndOffset: 5},
			{ID: pkt.ID + "-eth-src", Label: "Source", Summary: macString(srcMAC), StartOffset: 6, EndOffset: 11},
			{ID: pkt.ID + "-eth-type", Label: "Type", Summary: etherTypeLabel(etherType), StartOffset: 12, EndOffset: 13},
		},
	})

	switch etherType {
	case 0x0806: // ARP
		decodeARP(pkt, raw, srcMAC)
	case 0x0800: // IPv4
		decodeIPv4(pkt, raw, localIPs)
	default:
		pkt.Protocol = "Ethernet"
		pkt.Info = "非 IPv4 帧（0x" + fmt.Sprintf("%04x", etherType) + "）"
	}
	return pkt
}

func decodeARP(pkt *capturetypes.NicPacket, raw []byte, srcMAC []byte) {
	// ARP 固定 28 字节，位于以太网头（14）之后。
	if len(raw) < 14+28 {
		pkt.Protocol = "ARP"
		pkt.Info = "截断的 ARP 包"
		return
	}
	off := 14
	opcode := binary.BigEndian.Uint16(raw[off+6 : off+8])
	senderIP := net.IP(raw[off+14 : off+18]).String()
	targetIP := net.IP(raw[off+24 : off+28]).String()

	pkt.Protocol = "ARP"
	pkt.SrcIP = senderIP
	pkt.DstIP = targetIP
	switch opcode {
	case 1:
		pkt.Info = fmt.Sprintf("Who has %s? Tell %s", targetIP, senderIP)
	case 2:
		pkt.Info = fmt.Sprintf("%s is at %s", senderIP, macString(srcMAC))
	default:
		pkt.Info = fmt.Sprintf("ARP opcode=%d", opcode)
	}

	end := len(raw) - 1
	pkt.ProtocolTree = append(pkt.ProtocolTree, capturetypes.ProtocolNode{
		ID:          pkt.ID + "-arp",
		Label:       "Address Resolution Protocol (ARP)",
		Summary:     pkt.Info,
		StartOffset: off,
		EndOffset:   end,
		Children: []capturetypes.ProtocolNode{
			{ID: pkt.ID + "-arp-op", Label: "Opcode", Summary: arpOpLabel(opcode), StartOffset: off + 6, EndOffset: off + 7},
			{ID: pkt.ID + "-arp-sip", Label: "Sender IP", Summary: senderIP, StartOffset: off + 14, EndOffset: off + 17},
			{ID: pkt.ID + "-arp-tip", Label: "Target IP", Summary: targetIP, StartOffset: off + 24, EndOffset: off + 27},
		},
	})
}

func decodeIPv4(pkt *capturetypes.NicPacket, raw []byte, localIPs map[string]bool) {
	if len(raw) < 14+20 {
		pkt.Protocol = "IP"
		pkt.Info = "截断的 IPv4 包"
		return
	}
	ihl := int(raw[14]&0x0f) * 4
	if ihl < 20 || len(raw) < 14+ihl {
		ihl = 20
	}
	totalLen := int(binary.BigEndian.Uint16(raw[16:18]))
	protoNum := raw[23]
	srcIP := net.IP(raw[26:30]).String()
	dstIP := net.IP(raw[30:34]).String()
	transportStart := 14 + ihl

	pkt.SrcIP = srcIP
	pkt.DstIP = dstIP
	pkt.Direction = classifyDirection(srcIP, dstIP, localIPs)

	capEnd := len(raw) - 1
	ipEnd := 33
	if capEnd < ipEnd {
		ipEnd = capEnd
	}
	pkt.ProtocolTree = append(pkt.ProtocolTree, capturetypes.ProtocolNode{
		ID:          pkt.ID + "-ip",
		Label:       "Internet Protocol Version 4",
		Summary:     fmt.Sprintf("Src: %s, Dst: %s", srcIP, dstIP),
		StartOffset: 14,
		EndOffset:   ipEnd,
		Children: []capturetypes.ProtocolNode{
			{ID: pkt.ID + "-ip-ver", Label: "Version / Header Length", Summary: fmt.Sprintf("4 / %d bytes", ihl), StartOffset: 14, EndOffset: 14},
			{ID: pkt.ID + "-ip-len", Label: "Total Length", Summary: fmt.Sprintf("%d bytes", totalLen), StartOffset: 16, EndOffset: 17},
			{ID: pkt.ID + "-ip-ttl", Label: "Time to Live (TTL)", Summary: fmt.Sprintf("%d", raw[22]), StartOffset: 22, EndOffset: 22},
			{ID: pkt.ID + "-ip-proto", Label: "Protocol", Summary: ipProtoLabel(protoNum), StartOffset: 23, EndOffset: 23},
			{ID: pkt.ID + "-ip-src", Label: "Source Address", Summary: srcIP, StartOffset: 26, EndOffset: 29},
			{ID: pkt.ID + "-ip-dst", Label: "Destination Address", Summary: dstIP, StartOffset: 30, EndOffset: 33},
		},
	})

	if len(raw) <= transportStart {
		pkt.Protocol = "IP"
		pkt.Info = fmt.Sprintf("%s → %s", srcIP, dstIP)
		return
	}

	switch protoNum {
	case 0x01: // ICMP
		decodeICMP(pkt, raw, transportStart)
	case 0x11: // UDP
		decodeUDP(pkt, raw, transportStart)
	case 0x06: // TCP
		decodeTCP(pkt, raw, transportStart)
	default:
		pkt.Protocol = ipProtoLabel(protoNum)
		pkt.Info = fmt.Sprintf("%s → %s", srcIP, dstIP)
	}
}

func decodeICMP(pkt *capturetypes.NicPacket, raw []byte, ts int) {
	if len(raw) < ts+8 {
		pkt.Protocol = "ICMP"
		pkt.Info = "截断的 ICMP 包"
		return
	}
	icmpType := raw[ts]
	code := raw[ts+1]
	pkt.Protocol = "ICMP"
	pkt.Info = fmt.Sprintf("%s Type=%d Code=%d", icmpTypeLabel(icmpType), icmpType, code)
	end := ts + 7
	if end > len(raw)-1 {
		end = len(raw) - 1
	}
	pkt.ProtocolTree = append(pkt.ProtocolTree, capturetypes.ProtocolNode{
		ID:          pkt.ID + "-icmp",
		Label:       "Internet Control Message Protocol (ICMP)",
		Summary:     pkt.Info,
		StartOffset: ts,
		EndOffset:   end,
	})
}

func decodeUDP(pkt *capturetypes.NicPacket, raw []byte, ts int) {
	if len(raw) < ts+8 {
		pkt.Protocol = "UDP"
		pkt.Info = "截断的 UDP 包"
		return
	}
	srcPort := int(binary.BigEndian.Uint16(raw[ts : ts+2]))
	dstPort := int(binary.BigEndian.Uint16(raw[ts+2 : ts+4]))
	udpLen := int(binary.BigEndian.Uint16(raw[ts+4 : ts+6]))
	appStart := ts + 8

	pkt.SrcPort = intPtr(srcPort)
	pkt.DstPort = intPtr(dstPort)
	pkt.Protocol = udpProtocol(srcPort, dstPort)
	pkt.Info = fmt.Sprintf("%d → %d Len=%d", srcPort, dstPort, udpLen)

	end := ts + 7
	if end > len(raw)-1 {
		end = len(raw) - 1
	}
	pkt.ProtocolTree = append(pkt.ProtocolTree, capturetypes.ProtocolNode{
		ID:          pkt.ID + "-udp",
		Label:       "User Datagram Protocol (UDP)",
		Summary:     fmt.Sprintf("Src Port: %d, Dst Port: %d, Len: %d", srcPort, dstPort, udpLen),
		StartOffset: ts,
		EndOffset:   end,
		Children: []capturetypes.ProtocolNode{
			{ID: pkt.ID + "-udp-sp", Label: "Source Port", Summary: fmt.Sprintf("%d", srcPort), StartOffset: ts, EndOffset: ts + 1},
			{ID: pkt.ID + "-udp-dp", Label: "Destination Port", Summary: fmt.Sprintf("%d", dstPort), StartOffset: ts + 2, EndOffset: ts + 3},
			{ID: pkt.ID + "-udp-len", Label: "Length", Summary: fmt.Sprintf("%d", udpLen), StartOffset: ts + 4, EndOffset: ts + 5},
		},
	})
	appendAppNode(pkt, raw, appStart, len(raw)-1)
}

func decodeTCP(pkt *capturetypes.NicPacket, raw []byte, ts int) {
	if len(raw) < ts+20 {
		pkt.Protocol = "TCP"
		pkt.Info = "截断的 TCP 包"
		return
	}
	srcPort := int(binary.BigEndian.Uint16(raw[ts : ts+2]))
	dstPort := int(binary.BigEndian.Uint16(raw[ts+2 : ts+4]))
	seq := binary.BigEndian.Uint32(raw[ts+4 : ts+8])
	ack := binary.BigEndian.Uint32(raw[ts+8 : ts+12])
	dataOffset := int(raw[ts+12]>>4) * 4
	flags := tcpFlags(raw[ts+13])
	// dataOffset 来自报文自身（可为 0 或 60），Snaplen 截断时可能远超实际捕获长度：
	// 必须夹到 [20, 捕获长度] 区间，否则 raw[appStart:] 会越界 panic。
	if dataOffset < 20 {
		dataOffset = 20
	}
	appStart := ts + dataOffset
	if appStart > len(raw) {
		appStart = len(raw)
	}

	pkt.SrcPort = intPtr(srcPort)
	pkt.DstPort = intPtr(dstPort)
	pkt.Protocol = tcpProtocol(srcPort, dstPort, raw[appStart:])
	pkt.Info = fmt.Sprintf("%d → %d [%s] Seq=%d Ack=%d", srcPort, dstPort, flags, seq, ack)

	end := ts + 19
	if end > len(raw)-1 {
		end = len(raw) - 1
	}
	pkt.ProtocolTree = append(pkt.ProtocolTree, capturetypes.ProtocolNode{
		ID:          pkt.ID + "-tcp",
		Label:       "Transmission Control Protocol (TCP)",
		Summary:     fmt.Sprintf("Src Port: %d, Dst Port: %d, Flags: %s", srcPort, dstPort, flags),
		StartOffset: ts,
		EndOffset:   end,
		Children: []capturetypes.ProtocolNode{
			{ID: pkt.ID + "-tcp-sp", Label: "Source Port", Summary: fmt.Sprintf("%d", srcPort), StartOffset: ts, EndOffset: ts + 1},
			{ID: pkt.ID + "-tcp-dp", Label: "Destination Port", Summary: fmt.Sprintf("%d", dstPort), StartOffset: ts + 2, EndOffset: ts + 3},
			{ID: pkt.ID + "-tcp-seq", Label: "Sequence Number", Summary: fmt.Sprintf("0x%08x", seq), StartOffset: ts + 4, EndOffset: ts + 7},
			{ID: pkt.ID + "-tcp-ack", Label: "Acknowledgment Number", Summary: fmt.Sprintf("0x%08x", ack), StartOffset: ts + 8, EndOffset: ts + 11},
			{ID: pkt.ID + "-tcp-flags", Label: "Flags", Summary: flags, StartOffset: ts + 12, EndOffset: ts + 13},
		},
	})
	if dataOffset >= 20 && appStart < len(raw) {
		appendAppNode(pkt, raw, appStart, len(raw)-1)
	}
}

func appendAppNode(pkt *capturetypes.NicPacket, raw []byte, appStart, end int) {
	if appStart >= len(raw) || end < appStart {
		return
	}
	pkt.ProtocolTree = append(pkt.ProtocolTree, capturetypes.ProtocolNode{
		ID:          pkt.ID + "-app",
		Label:       pkt.Protocol + " Payload",
		Summary:     pkt.Info,
		StartOffset: appStart,
		EndOffset:   end,
	})
}

// ---- 工具 ----

func frameNode(idx int64, start, end, wireLen, capLen int) capturetypes.ProtocolNode {
	summary := fmt.Sprintf("%d bytes on wire (%d bytes captured", wireLen, capLen)
	if capLen < wireLen {
		summary += " · Snaplen 截断"
	}
	summary += ")"
	return capturetypes.ProtocolNode{
		ID:          fmt.Sprintf("p-%d-frame", idx),
		Label:       fmt.Sprintf("Frame %d", idx),
		Summary:     summary,
		StartOffset: start,
		EndOffset:   end,
	}
}

func packetID(idx int64, ts time.Time) string {
	return fmt.Sprintf("p-%d-%d", idx, ts.UnixNano()%1_000_000)
}

func macString(m []byte) string {
	parts := make([]string, len(m))
	for i, b := range m {
		parts[i] = fmt.Sprintf("%02x", b)
	}
	return strings.Join(parts, ":")
}

func etherTypeLabel(t uint16) string {
	switch t {
	case 0x0800:
		return "IPv4 (0x0800)"
	case 0x0806:
		return "ARP (0x0806)"
	case 0x86dd:
		return "IPv6 (0x86dd)"
	default:
		return fmt.Sprintf("0x%04x", t)
	}
}

func ipProtoLabel(p byte) string {
	switch p {
	case 0x01:
		return "ICMP (1)"
	case 0x06:
		return "TCP (6)"
	case 0x11:
		return "UDP (17)"
	default:
		return fmt.Sprintf("%d", p)
	}
}

func arpOpLabel(op uint16) string {
	switch op {
	case 1:
		return "request (1)"
	case 2:
		return "reply (2)"
	default:
		return fmt.Sprintf("%d", op)
	}
}

func icmpTypeLabel(t byte) string {
	switch t {
	case 0:
		return "Echo Reply"
	case 8:
		return "Echo Request"
	case 3:
		return "Destination Unreachable"
	case 11:
		return "Time Exceeded"
	default:
		return "ICMP"
	}
}

func udpProtocol(srcPort, dstPort int) string {
	switch {
	case srcPort == 53 || dstPort == 53:
		return "DNS"
	case srcPort == 443 || dstPort == 443:
		return "QUIC"
	default:
		return "UDP"
	}
}

func tcpProtocol(srcPort, dstPort int, payload []byte) string {
	// 明文 HTTP 特征优先于端口判定：即使 443 端口上跑明文 GET，也如实识别为 HTTP。
	if looksLikeHTTP(payload) {
		return "HTTP"
	}
	if srcPort == 443 || dstPort == 443 || srcPort == 8443 || dstPort == 8443 {
		return "TLSv1.3"
	}
	return "TCP"
}

func looksLikeHTTP(payload []byte) bool {
	if len(payload) < 4 {
		return false
	}
	head := string(payload[:min(8, len(payload))])
	upper := strings.ToUpper(head)
	return strings.HasPrefix(upper, "GET ") ||
		strings.HasPrefix(upper, "POST ") ||
		strings.HasPrefix(upper, "HEAD ") ||
		strings.HasPrefix(upper, "PUT ") ||
		strings.HasPrefix(upper, "DELETE ") ||
		strings.HasPrefix(upper, "HTTP/")
}

func tcpFlags(b byte) string {
	var parts []string
	if b&0x02 != 0 {
		parts = append(parts, "SYN")
	}
	if b&0x10 != 0 {
		parts = append(parts, "ACK")
	}
	if b&0x08 != 0 {
		parts = append(parts, "PSH")
	}
	if b&0x01 != 0 {
		parts = append(parts, "FIN")
	}
	if b&0x04 != 0 {
		parts = append(parts, "RST")
	}
	if len(parts) == 0 {
		return fmt.Sprintf("0x%02x", b)
	}
	return strings.Join(parts, "/")
}

func classifyDirection(srcIP, dstIP string, localIPs map[string]bool) string {
	if localIPs[srcIP] {
		return "outbound"
	}
	if localIPs[dstIP] {
		return "inbound"
	}
	return "outbound"
}

func intPtr(v int) *int { return &v }
