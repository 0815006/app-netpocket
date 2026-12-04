// types_test.go —— JSON 契约测试：Go 序列化形态必须与 frontend/src/types/capture.ts 一致。
package capturetypes

import (
	"encoding/json"
	"testing"
)

// TestRawBytesMarshalsAsNumberArray 回归：Go []byte 默认序列化为 base64 字符串，
// 而前端 Hex 视图消费 number[]。若输出字符串，HexViewer 会把字符逐位当字节渲染成乱码。
func TestRawBytesMarshalsAsNumberArray(t *testing.T) {
	pkt := NicPacket{ID: "p1", RawBytes: RawBytes{0x45, 0x00, 0xff}}
	data, err := json.Marshal(pkt)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("反序列化失败: %v", err)
	}
	var nums []int
	if err := json.Unmarshal(m["rawBytes"], &nums); err != nil {
		t.Fatalf("rawBytes 不是 number[]（前端契约要求）: %s", m["rawBytes"])
	}
	if len(nums) != 3 || nums[0] != 0x45 || nums[1] != 0x00 || nums[2] != 0xff {
		t.Fatalf("rawBytes 值不对: %v", nums)
	}
}

// TestRawBytesEmptyIsNull 空载荷输出 null，前端按 `?? []` 兜底。
func TestRawBytesEmptyIsNull(t *testing.T) {
	data, err := json.Marshal(NicPacket{ID: "p1"})
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	var m map[string]json.RawMessage
	_ = json.Unmarshal(data, &m)
	if string(m["rawBytes"]) != "null" {
		t.Fatalf("空 rawBytes = %s, want null", m["rawBytes"])
	}
}

// TestRawBytesUnmarshalCompat 反序列化须同时接受 number[]（新）与 base64（历史落盘）。
func TestRawBytesUnmarshalCompat(t *testing.T) {
	cases := map[string]string{
		"number[]": `{"rawBytes":[69,0,255]}`,
		"base64":   `{"rawBytes":"RQD/"}`,
		"null":     `{"rawBytes":null}`,
	}
	for name, src := range cases {
		var pkt NicPacket
		if err := json.Unmarshal([]byte(src), &pkt); err != nil {
			t.Fatalf("%s 解析失败: %v", name, err)
		}
		if name == "null" {
			if len(pkt.RawBytes) != 0 {
				t.Fatalf("null 应解析为空, got %v", pkt.RawBytes)
			}
			continue
		}
		if len(pkt.RawBytes) != 3 || pkt.RawBytes[0] != 69 || pkt.RawBytes[2] != 255 {
			t.Fatalf("%s 解析值不对: %v", name, pkt.RawBytes)
		}
	}
}

// TestRawBytesRoundTrip 落盘 → 读回的往返一致性（会话 jsonl 索引路径）。
func TestRawBytesRoundTrip(t *testing.T) {
	want := RawBytes{0x00, 0x01, 0x7f, 0x80, 0xfe, 0xff}
	data, err := json.Marshal(NicPacket{ID: "p1", RawBytes: want})
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	var got NicPacket
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("反序列化失败: %v", err)
	}
	if len(got.RawBytes) != len(want) {
		t.Fatalf("长度不一致: %d vs %d", len(got.RawBytes), len(want))
	}
	for i := range want {
		if got.RawBytes[i] != want[i] {
			t.Fatalf("字节 %d 不一致: %d vs %d", i, got.RawBytes[i], want[i])
		}
	}
}
