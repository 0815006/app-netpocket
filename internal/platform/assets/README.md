# 内嵌安装包

本目录下的可执行文件会经 `go:embed` 打包进 NetPocket.exe，用于「一键安装 Npcap」。

| 文件 | 版本 | 大小 | SHA-256 |
| --- | --- | --- | --- |
| `npcap-1.82.exe` | 1.82 | 1,235,712 B | `dd6a26f07e90fe8308f06b09af0eafa188f4ff0a1a184e5adfa35e37467c705d` |

- 来源：<https://npcap.com/dist/npcap-1.82.exe>
- 数字签名：`CN=Nmap Software LLC, O=Nmap Software LLC, ...`（Valid）

## 更新方式

1. 从 npcap.com 下载新版安装包，校验签名与 SHA-256；
2. 删除本目录旧版 `.exe`，放入新版（文件名保持 `npcap-<版本>.exe`）；
3. 更新上表，重新构建。

`npcap_install_windows.go` 以 `assets/npcap-*.exe` 通配匹配，取文件名排序最后的一个。
本 README 仅用于说明，不会被当作安装包执行。
