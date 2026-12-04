//go:build windows

// npcap_install_test.go —— 回归：安装包必须真正内嵌进二进制，且是可执行的 PE 文件。
package platform

import "testing"

func TestCollectEnvChecksIncludesNpcapAndBuild(t *testing.T) {
	items, err := CollectEnvChecks(t.TempDir())
	if err != nil {
		t.Fatalf("CollectEnvChecks 失败: %v", err)
	}
	ids := make(map[string]bool, len(items))
	for _, it := range items {
		ids[it.ID] = true
	}
	if !ids["env-npcap"] {
		t.Fatalf("环境自检缺少 env-npcap，实际: %v", ids)
	}
}

func TestBundledNpcapInstallerPresent(t *testing.T) {
	asset, err := bundledNpcapInstaller()
	if err != nil {
		t.Fatalf("定位内嵌安装包失败: %v", err)
	}
	if asset == "" {
		t.Fatal("未找到内嵌 Npcap 安装包（assets/npcap-*.exe）")
	}
	data, err := npcapAssets.ReadFile(asset)
	if err != nil {
		t.Fatalf("读取内嵌安装包失败: %v", err)
	}
	if len(data) < 64*1024 {
		t.Fatalf("内嵌安装包过小，疑似截断: %d 字节", len(data))
	}
	if data[0] != 'M' || data[1] != 'Z' {
		t.Fatalf("内嵌安装包不是 PE 文件（MZ 头缺失）: %x %x", data[0], data[1])
	}
}
