# NetPocket 产品需求文档 (PRD)

| 项目 | 内容 |
| --- | --- |
| 产品名称 | NetPocket —— 绿色免安装桌面端网络抓包分析工具 |
| 文档版本 | v1.0 |
| 文档日期 | 2026-11-25 |
| 文档状态 | 基线版（正式工程以本文档为准） |
| 原型参照 | `netpocket-网络抓包/`（React 19 + Vite 交互原型，纯前端假数据模拟） |
| 关联规范 | `.roo/rules/rules.md`（技术选型与编码规范，已锁定 Go + Wails v3 + Vue 3） |

> **原型与正式版的关系**：原型中的"实时抓包"是 `seedSessions.ts` 驱动的定时器假数据模拟；正式版由 Go 引擎（goproxy / gopacket）完成真实采集。UI 交互、信息架构、领域模型（`src/types/capture.ts`）均以原型为准实现，禁止照搬其 React 代码。

---

## 1. 产品概述

### 1.1 背景与定位

移动端/桌面端开发联调、接口排障、局域网设备行为分析等场景中，开发者经常需要同时观察两类流量：

- **应用层 HTTP/HTTPS 报文**：请求/响应头、正文、WebSocket 帧，需要能解密 HTTPS 明文；
- **底层网卡数据帧**：TCP/UDP/DNS/QUIC/ICMP/ARP 等，需要协议分层解析与原始字节视图。

现有工具（Fiddler/Charles/Wireshark）或重量级、或安装繁琐、或只覆盖单一层面。NetPocket 定位为**绿色免安装、单目录解压即用**的桌面端二合一抓包工作台：ZIP 解压到任意可写目录（含 U 盘）即可运行，全程不依赖数据库与安装器。

### 1.2 目标用户

| 用户角色 | 典型场景 |
| --- | --- |
| 后端/前端开发 | 联调排查接口 4xx/5xx、慢请求、WebSocket 心跳异常 |
| 移动端开发 | 手机连同一局域网走代理抓包，排查 App 请求 |
| 测试/QA | 回放历史录制、导出 HAR 给开发复现、压测链路留档 |
| 网络/运维 | BPF 过滤分析 DNS/UDP/TLS 流量、排查设备接入问题 |

### 1.3 核心价值主张

1. **双引擎二合一**：HTTP/HTTPS 代理抓包与底层网卡抓包同屏双视图切换，互不阻塞。
2. **HTTPS 明文可视化**：本地动态 CA 签发 + MITM 解密，白名单域名直通不解密。
3. **绿色便携**：无安装、无数据库、无服务进程；目录只读时自动降级到用户目录并提示。
4. **离线回放与标准导出**：历史会话可随时回放检索，支持导出 HAR / JSON / PCAP 标准格式。

### 1.4 范围界定（In / Out）

**本期范围内（In Scope）**：

- HTTP/HTTPS 代理引擎（含 WebSocket 帧记录、Bypass 直通）
- 底层网卡抓包引擎（BPF 过滤、协议树解码、Hex 视图）
- 会话式本地文件存储（meta.json + jsonl 索引 + 载荷文件 + pcapng）
- 环境自检（WebView2 / Npcap / CA / UAC / 目录可写性）
- HAR / JSON / PCAP 导出
- 明暗双主题、列表密度、快捷键

**本期范围外（Out of Scope）**：

- 请求重放/篡改/断点（Rewrite/Breakpoint）
- 抓包数据云端同步、多人协作
- HTTP/2、HTTP/3(QUIC) 应用层语义级解密（QUIC 仅作为网卡层协议识别）
- 移动端 App、Linux/macOS 打包分发（架构预留跨平台，首发 Windows amd64）
- 证书固定（Certificate Pinning）App 的解密对抗

---

## 2. 信息架构

### 2.1 导航结构（左侧边栏，对应原型 `NavSection`）

| 分区 | 标识 | 名称 | 内容 |
| --- | --- | --- | --- |
| workspace | `workspace` | 流量工作台 | 采集工具栏 + 过滤栏 + 报文列表 + 详情抽屉（核心页面） |
| engine | `engine` | 抓包引擎与证书 | 代理监听、系统代理接管、CA 证书、Bypass 白名单、网卡与驱动配置 |
| sessions | `sessions` | 本地会话与存储 | 会话目录列表、目录文件浏览器、绿色降级策略、空间清理 |
| environment | `environment` | 环境自检与偏好 | 依赖自检项、界面主题/密度偏好、快捷键速查 |

侧边栏常驻：品牌标识「NetPocket」、主按钮「新建录制会话」、底部当前工作会话摘要（标题 + HTTP/网卡计数）。

### 2.2 双视图模式（`CaptureViewMode`）

- **`http` 应用层报文**：展示当前会话内 HTTP/HTTPS/WS/WSS/TUNNEL 记录；
- **`nic` 底层网卡包**：展示当前会话内链路/网络/传输层原始数据包。
- 两视图共享过滤栏中的方向筛选、IP 过滤、关键词搜索；各自有专属筛选项（见 §4.2）。
- 快捷键 `1` / `2` 切换。

---

## 3. 领域模型契约

正式工程 TS 类型定义（`frontend/src/types/capture.ts`）必须与原型 `netpocket-网络抓包/src/types/capture.ts` 字段级对齐，Go 侧结构体为同构镜像（驼峰 JSON tag）。核心实体：

### 3.1 HttpRecord（应用层报文）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` / `index` | string / number | 唯一 ID 与会话内序号 |
| `timestamp` | string | `HH:mm:ss.SSS` 格式 |
| `method` | enum | GET/POST/PUT/DELETE/PATCH/OPTIONS/CONNECT |
| `protocol` | enum | HTTPS/HTTP/WS/WSS/TUNNEL（TUNNEL=白名单直通） |
| `statusCode` | number | 含 101（WS 升级） |
| `host` / `path` / `url` | string | 目标三元组 |
| `contentType` | string | 响应 MIME |
| `durationMs` | number | 请求耗时 |
| `requestSizeBytes` / `responseSizeBytes` | number | 请求/响应体大小 |
| `direction` | enum | `outbound`（本机出站）/ `inbound`（外部设备接入） |
| `clientIp` / `remoteIp` | string | 客户端 IP / 远端目标 IP |
| `requestHeaders` / `responseHeaders` | Record\<string,string\> | 头部键值对 |
| `requestBody` / `responseBody` | string | 正文（详情按需加载，见 §5 内存纪律） |
| `gzipped` | boolean | 响应是否已自动解压 |
| `bypassed?` | boolean | 命中白名单直通（未解密） |
| `wsFrames?` | WsFrame[] | WebSocket 双向帧（direction/opcode/payload/sizeBytes/time） |
| `reqBodyFile` / `resBodyFile` | string | 会话目录内载荷文件相对路径 |

### 3.2 NicPacket（底层网卡包）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` / `index` / `timestamp` / `relativeTimeSec` | - | 序号、时间、相对秒 |
| `direction` | enum | outbound / inbound |
| `srcIp` / `srcPort` / `dstIp` / `dstPort` | string / number\|null | 四元组（ARP 等无端口） |
| `protocol` | enum | TCP/TLSv1.3/HTTP/DNS/UDP/QUIC/ICMP/ARP |
| `length` / `capturedLength` | number | 线上原始长度 / 实际捕获长度 |
| `truncated` | boolean | 是否被 Snaplen 截断 |
| `info` | string | 列表摘要行（对齐 Wireshark Info 列习惯） |
| `rawBytes` | number[] | 原始字节（Hex 视图数据源） |
| `protocolTree` | ProtocolNode[] | 协议分层树 |

### 3.3 ProtocolNode（协议树节点）

`id`、`label`（如 Ethernet II / IPv4 / TCP / DNS）、`summary`（字段摘要）、`startOffset`/`endOffset`（字节区间，联动 Hex 高亮）、`children?`（嵌套子层）。

### 3.4 配置与会话实体

- **`ProxyConfig`**：listenHost(`127.0.0.1`/`0.0.0.0`)、listenPort、systemProxyEnabled、lanAccessEnabled、httpsDecryptEnabled、caGenerated/caTrusted/caFingerprint(SHA-256)/caGeneratedAt、bypassRules(BypassRule[]：pattern 通配域名 + enabled + note)。
- **`NicConfig`**：selectedInterfaceId、bpfFilter、maxPackets（1000/5000/20000/50000 上限）、snaplenBytes（128/512/2048/65535）、promiscuousMode。
- **`NetworkInterface`**：name、description、ip、mac、status(Up/Down)、kind(Ethernet/Wi-Fi/Loopback/Virtual)、rxPackets/txPackets。
- **`SessionFolder`**：folderName、title、createdAt/updatedAt、daysAgo、status(active/paused/archived)、httpCount/nicCount、sizeBytes、notes。
- **`EnvCheckItem`**：category(runtime/driver/certificate/permission)、status(ok/warn/error)、versionOrDetail、description、guidance、actionLabel。
- **`AppToast`**：type(info/success/warning/error) + message。

---

## 4. 功能需求

### 4.0 会话生命周期（全局）

| 编号 | 需求 |
| --- | --- |
| FR-0-1 | **新建录制会话**：侧边栏「新建录制会话」创建新会话目录（命名 `yyyy-MM-dd_HHmmss_capture`），自动设为当前会话并跳转工作台；toast 反馈目录名。 |
| FR-0-2 | 会话状态机：`active`（采集中）→ `paused`（暂停写入）→ `archived`（已归档/离线回放）。 |
| FR-0-3 | **结束录制**：停止全部引擎、恢复暂停状态、当前会话置为 `archived`，工具栏显示「离线回放」标记。 |
| FR-0-4 | 清空当前会话列表记录（`Delete` 键），归档会话数据文件保留策略由存储模块定义。 |

### 4.1 采集控制（工作台工具栏）

| 编号 | 需求 |
| --- | --- |
| FR-1-1 | **HTTP 代理引擎开关**：一键启动/停止；运行中按钮呈绿色脉动态并显示监听地址 `host:port`；启动 toast 提示监听地址。 |
| FR-1-2 | **接管系统代理**：一键设置/还原操作系统 HTTP/HTTPS 代理；接管态按钮高亮；应用退出时必须自动还原系统代理。 |
| FR-1-3 | **网卡抓包引擎开关**：一键启动/停止；运行中显示当前网卡名；启动 toast 提示。缺 Npcap 驱动或权限不足时返回结构化错误并由环境检测页引导，**不得影响 HTTP 引擎**。 |
| FR-1-4 | **暂停/继续记录**：保持引擎监听、暂停向当前会话写入；暂停期间新记录丢弃并累计计数，按钮显示「(已冻结 +N)」；恢复时清零。快捷键 `Space`。 |
| FR-1-5 | **清空记录**与**结束录制**（见 FR-0-4 / FR-0-3）。 |
| FR-1-6 | **触发测试报文**下拉（原型为演示功能，正式版转化为「自检」能力，可保留为开发者菜单）：4 种预设——本机出站 HTTPS JSON 请求、局域网外部设备接入(192.168.1.108)、WebSocket 握手与双向帧、服务端 500 异常告警。 |
| FR-1-7 | 两个引擎状态任意一个运行中，工具栏出现红色「结束录制」按钮。 |
| FR-1-8 | 会话上下文显示：右侧显示当前会话目录名（归档态显示「离线回放:」前缀），点击跳转会话存储页。 |

### 4.2 过滤与搜索（过滤栏，两视图共用部分 + 视图专属）

**共用**：

| 编号 | 需求 |
| --- | --- |
| FR-2-1 | **方向筛选**：全部流量 / 本机出站 / 外部接入（`TrafficDirection`）。 |
| FR-2-2 | **IP/网段过滤**：前缀匹配 clientIp/remoteIp（HTTP）或 srcIp/dstIp（NIC），如 `192.168.1.`。 |
| FR-2-3 | **关键词搜索**：跨字段实时过滤——HTTP：method/host/path/statusCode/clientIp/contentType；NIC：protocol/src:port/dst:port/info。快捷键 `Ctrl+K` 聚焦。 |
| FR-2-4 | **自动跟随开关**：开启时列表滚动锁定最新记录；手动点击任意行后自动切回「手动浏览锁定」。 |

**HTTP 视图专属**：

| 编号 | 需求 |
| --- | --- |
| FR-2-5 | 协议筛选：全部/HTTPS/HTTP/WSS/TUNNEL(白名单直通)。 |
| FR-2-6 | 状态码筛选：全部/1xx(协议升级)/2xx/3xx/4xx/5xx（按状态码百分位匹配）。 |
| FR-2-7 | 预设条件：仅 JSON API（contentType 含 json）/ 仅慢请求(>100ms) / 仅异常请求(4xx/5xx)。 |

**NIC 视图专属**：

| 编号 | 需求 |
| --- | --- |
| FR-2-8 | **BPF 过滤表达式**输入框（如 `tcp port 443`、`dns or udp`），支持 or/and 组合、协议名（tcp/udp/icmp/arp/dns/tls）、`port N`、`host X` 及子串兜底匹配；提供「443」「DNS/UDP」快捷按钮。正式版中该表达式同时下发给 gopacket 内核级过滤与前端二次过滤。 |
| FR-2-9 | 「重置筛选条件 / 重置 BPF 与筛选」一键恢复默认。 |

### 4.3 报文列表

**HTTP 列表列**：`#`（序号）、时间、来源视角（本机出站 或 「接入 <clientIp>」）、方法、状态（颜色分级：2xx 绿 / 3xx 灰 / 4xx 琥珀 / 5xx 玫红）、域名 Host、路径 Path、协议、耗时、大小（响应体）。

**NIC 列表列**：序号、时间、方向（出站/入站）、源地址:端口、目的地址:端口、协议（蓝色强调）、长度、摘要 Info。

| 编号 | 需求 |
| --- | --- |
| FR-3-1 | 列表行高随密度偏好 32px（紧凑）/ 40px（标准）；等宽数字对齐（tabular-nums）。 |
| FR-3-2 | **虚拟滚动**：上万条记录仅渲染窗口内行；表头 sticky 吸顶。 |
| FR-3-3 | 点击行打开右侧详情抽屉并选中高亮；**列表状态只保存轻量索引，不保存正文**。 |
| FR-3-4 | 空态引导：无记录时引导「立即开启 HTTP 代理引擎 / 立即开启底层网卡抓包」；有记录但被过滤时提供「重置筛选」。 |

### 4.4 导出

| 编号 | 需求 |
| --- | --- |
| FR-4-1 | **导出筛选 HTTP 报文 (.har)**：HAR 1.2 规范结构（log.version/creator/entries，含 request/response headers、postData、content、timings）。 |
| FR-4-2 | **导出完整结构化数据 (.json)**：meta（会话信息+计数）+ httpRecords + nicPackets 摘要。 |
| FR-4-3 | **导出底层网卡数据包 (.pcap)**：标准 libpcap 小端二进制流（24 字节全局头 + 每包 16 字节包头 + 原始字节，LINKTYPE_ETHERNET）。正式版优先提供 `.pcapng`（gopacket/pcapgo）。 |
| FR-4-4 | 导出范围为**当前筛选结果**；导出动作必须有 toast 反馈（含条数）。 |

### 4.5 HTTP 详情抽屉（HttpDetailInspector）

右侧滑出抽屉，宽度可拖拽调整（420px ~ 80% 视口），`Esc` 关闭，切换会话自动关闭。头部摘要：方法、状态码（着色）、协议、耗时、Gzip 解压标记、完整 URL；快捷操作：**复制 cURL**（自动生成含 headers 与 --data-raw 的命令，剔除 Content-Length）、**导出响应体**（按 contentType 决定扩展名）。

| Tab | 内容 |
| --- | --- |
| 概览 | 请求 URL、方法/协议、状态码、流量来源方向（本机出站/外部接入 + clientIp）、远端目标 IP、MIME、耗时、请求体/响应体大小、**HTTPS 解密状态**（明文 HTTP / 本地 CA 已解密 / 命中绕过白名单 TUNNEL 直通） |
| 请求头与请求体 | 请求头键值表；请求体（空载荷给出占位说明） |
| 响应头与响应体 | 响应头键值表（空时提示）；响应体（304/101 空体占位说明） |
| WebSocket 帧 | 仅当存在 `wsFrames` 时出现该 Tab；按时间列出 ↑上行 Send / ↓下行 Recv、opcode（text/binary/ping/pong）、payload、大小 |
| 磁盘索引与按需加载 | 说明无库目录化按需读取机制；展示索引文件路径、请求体/响应体文件路径；预览该记录对应的 `http_index.jsonl` 行 JSON |

**正文查看器**（请求体/响应体共用）：三种格式切换——JSON 格式化（可解析时）/ 原始文本 / **Hex Dump**（16 字节行：偏移 + hex + ASCII 侧栏）；一键复制载荷。

### 4.6 网卡详情抽屉（NicDetailInspector）

| 编号 | 需求 |
| --- | --- |
| FR-6-1 | 头部：Frame #序号、协议、捕获/原始字节数（`捕获 N / 原始 M Bytes`）、Info 摘要；截断时显示琥珀色「Snaplen 大载荷截断保护已触发」警示。 |
| FR-6-2 | **协议分层解析树**（上半区）：递归可折叠树，展示 label: summary 与字节区间 `[start..end]`；点击节点选中（默认展开第一层）。 |
| FR-6-3 | **Hex + ASCII 原始字节视图**（下半区，220px 高可滚动）：偏移列 + 16 列 hex（第 8 列后加间隔）+ ASCII 侧栏（不可打印字符显示 `.`）。 |
| FR-6-4 | **树-Hex 联动**：选中协议节点时，对应字节区间在 Hex 与 ASCII 视图中同时高亮（蓝底白字），并显示偏移范围与字节数；鼠标悬停任意字节显示「当前指针偏移 0xNNNN (N)」。 |
| FR-6-5 | 协议树覆盖层级：Frame → Ethernet II(Dst/Src/Type) → IPv4(Version/Total Length/TTL/Protocol/Src/Dst) → TCP(SrcPort/DstPort/Seq/Ack/Flags) 或 UDP(SrcPort/DstPort/Length) 或 ICMP 或 ARP(Opcode/Sender IP/Target IP) → 应用层 Payload（DNS/QUIC/HTTP 等）。 |

### 4.7 抓包引擎与证书配置（EngineConfigView）

**HTTP/HTTPS 代理监听配置**：

| 编号 | 需求 |
| --- | --- |
| FR-7-1 | **监听绑定地址**二选一卡片：`127.0.0.1`（仅本机回环，联动关闭局域网接入）/ `0.0.0.0`（局域网，允许手机与外部设备接入）。 |
| FR-7-2 | **端口检测与应用**：输入 1024–65535 校验；检测占用（冲突时给出占用进程示例与建议端口）；通过后写回 ProxyConfig 并 toast。正式版真实探测端口占用。 |
| FR-7-3 | **一键接管操作系统代理** 开关：说明文案含「退出工具时自动还原」。 |
| FR-7-4 | **外部/局域网设备连入指引**：展示本机局域网 IP + 代理端口；指引设备 Wi-Fi 手动代理配置及 `http://netpocket.local/ca.crt` 证书下载。 |
| FR-7-5 | 页头提供 HTTP 引擎与网卡引擎的启动/停止按钮及运行状态标记。 |

**HTTPS 解密与本地 CA 根证书**：

| 编号 | 需求 |
| --- | --- |
| FR-7-6 | HTTPS 解密总开关。 |
| FR-7-7 | CA 证书信息卡：本地信任状态（已受系统信任 / 未信任）、SHA-256 指纹、签发时间。 |
| FR-7-8 | 操作：**导出 .crt 根证书**（NetPocket-Root-CA.crt）、**检测/标记信任**（正式版经 platform 层查询系统证书库）、**重新生成 CA**（重置信任状态并要求重新安装，toast 提醒导出更新）。 |
| FR-7-9 | CA 生成一次落盘于绿色目录 `ca/`，重复启动复用；仅当用户显式点击重新生成时才重签。 |

**HTTPS 域名绕过/放行白名单**：

| 编号 | 需求 |
| --- | --- |
| FR-7-10 | 添加规则：域名模式（支持 `*.bank.com` 通配与精确匹配）+ 备注说明；规则行支持启用/禁用勾选与删除。 |
| FR-7-11 | 命中白名单的 CONNECT 隧道直接透传不解密，记录标记 `protocol=TUNNEL`、`bypassed=true`，仍计入列表。 |

**底层网卡抓包引擎与驱动配置**：

| 编号 | 需求 |
| --- | --- |
| FR-7-12 | 显示 Npcap 驱动版本与引擎状态（正在捕获链路帧 / 已停止）。 |
| FR-7-13 | **网卡选择表**：网卡名、硬件描述、IPv4、MAC、连接状态（Up 绿/Down 灰）、累计收/发包数；单选切换捕获目标并 toast。 |
| FR-7-14 | **默认 BPF 表达式**、**单次录制最大包数上限**（1,000/5,000 推荐/20,000/50,000，防内存溢出，达上限停止入列并提示）、**Snaplen 截断档位**（128 仅协议头/512/2048 标准均衡/65535 全包）。 |

### 4.8 本地会话与存储（SessionsStorageView）

| 编号 | 需求 |
| --- | --- |
| FR-8-1 | 页头统计：会话总数、本地总占用（human readable）；存在 ≥7 天过期会话时显示「清理 7 天前过期录制 (N)」按钮（当前会话豁免）。 |
| FR-8-2 | **存储路径策略横幅**：绿色目录可写时显示「程序同级目录（可写）」与数据根路径；不可写时琥珀色警告「已自动切换至用户可写目录」并展示降级路径（`%LocalAppData%/NetPocket/sessions`）。 |
| FR-8-3 | **会话目录列表**（左栏）：标题、当前打开/离线归档标记、目录名、创建时间、HTTP/NIC 计数、占用大小；支持勾选**批量删除**（当前使用中的会话禁止勾选，tooltip 说明）。 |
| FR-8-4 | **会话目录文件浏览器**（右栏）：4 个虚拟文件页签——`meta.json`（会话元信息 JSON 预览）、`http_index.jsonl`（前 12 行索引预览，无记录时占位）、`capture.pcapng`（文件头说明 + 前 10 帧摘要）、`bodies/ 载荷目录`（下拉选择具体载荷文件，展示路径/MIME/大小/内容预览）。 |
| FR-8-5 | 会话操作：**在工作台回放**（切换当前会话并跳转工作台）、单会话快捷导出 HAR / JSON / PCAP、删除该会话目录（当前会话除外）。 |
| FR-8-6 | 删除会话必须同时删除磁盘目录；批量删除 toast 反馈数量。 |

### 4.9 环境自检与偏好（EnvironmentCheckView）

**自检项**（对应 `EnvCheckItem`，全部真实探测，禁止假结果）：

| id | 项目 | 类别 | 探测内容 |
| --- | --- | --- | --- |
| env-webview2 | Microsoft Edge WebView2 Runtime | runtime | Wails 渲染容器依赖版本 |
| env-npcap | Npcap 底层网卡抓包驱动 | driver | 驱动是否存在与版本；缺装时指引「WinPcap 兼容模式安装」 |
| env-ca | NetPocket 本地 CA 根证书信任状态 | certificate | 当前用户受信任根库中是否命中本工具 CA |
| env-uac | 管理员权限 (UAC / 网卡混杂模式) | permission | 是否提权运行；HTTP 代理无需提权，网卡混杂模式建议管理员 |
| env-storage | 便携目录读写权限 | permission | exe 同级目录可写性；不可写显示降级路径 |

| 编号 | 需求 |
| --- | --- |
| FR-9-1 | 每项展示：状态图标（ok 绿勾 / warn 琥珀 / error 红叉）、名称、版本或详情、描述、**操作指引**、单项动作按钮（重新检测/校验驱动/验证证书链/提权/检测可写性）。 |
| FR-9-2 | 「一键全面自检」批量刷新全部项并 toast。 |
| FR-9-3 | 自检结果影响对应功能引导（如 Npcap error 时网卡引擎启动按钮引导至本页）。 |

**界面偏好**（localStorage 持久化）：

| 编号 | 需求 |
| --- | --- |
| FR-9-4 | 颜色主题：浅色工作台 / 深色夜览模式，实时切换 `<html>.dark`。 |
| FR-9-5 | 列表行高密度：紧凑 32px / 标准 40px。 |
| FR-9-6 | 快捷键速查卡片（同 §5 快捷键表）。 |

### 4.10 快捷键

| 快捷键 | 行为 |
| --- | --- |
| `Ctrl/Cmd + K` | 聚焦流量搜索框（自动跳转工作台） |
| `Esc` | 关闭右侧详情抽屉 / 关闭弹窗 |
| `Space` | 暂停 / 继续写入当前录制（引擎保持监听；仅工作台且引擎运行中生效） |
| `1` / `2` | 切换应用层报文视图 / 底层网卡包视图 |
| `Delete` | 清空当前会话已捕获列表（非输入态） |
| `?` | 打开/关闭快捷键速查弹窗 |

快捷键在输入框聚焦时不触发（`?`/`1`/`2`/`Space`/`Delete`）；实现于组件级 `@keydown`，不依赖系统级全局钩子。

### 4.11 Toast 通知（全局）

| 编号 | 需求 |
| --- | --- |
| FR-11-1 | 右下角栈式 Toast，最多同时 3 条，3 秒自动消失；类型 info/success/warning/error。 |
| FR-11-2 | 覆盖场景：引擎启停、系统代理接管/还原、暂停/恢复、清空、结束录制、会话新建/删除/清理、端口检测、CA 导出/重签、环境自检、导出完成、复制成功/失败、目录降级、引擎错误。 |
| FR-11-3 | **禁止静默失败**：所有失败操作（含引擎启动错误、文件读写失败）必须有对应 toast 或环境检测页引导。 |

---

## 5. 数据与存储需求（无数据库）

### 5.1 会话目录结构

每次开始采集创建一个会话目录（`session-<yyyyMMdd-HHmmss>/` 或原型同款 `yyyy-MM-dd_HHmmss_<主题>` 命名），结构：

```
sessions/
└── session-20261125-093000/
    ├── meta.json            # 会话元信息：title、createdAt、status(active/paused/archived)、计数、sizeBytes、notes
    ├── http_index.jsonl     # 每行一条 HTTP 记录轻量索引（不含正文，正文以文件名引用）
    ├── http_bodies/         # 请求/响应正文文件（req-<id>.bin / res-<id>.bin）
    ├── nic_packets.jsonl    # 网卡包索引（协议树内联；rawBytes 存独立文件或按阈值截断）
    └── capture.pcapng       # 网卡原始包流（可选导出）
```

### 5.2 读写策略

| 编号 | 需求 |
| --- | --- |
| FR-12-1 | 索引 `.jsonl` 追加写（单行 JSON + `\n`）；正文文件写完即关；内存只保留写缓冲（有上限）。 |
| FR-12-2 | 列表只顺序扫 `http_index.jsonl`；详情按 `id` 定位读取单条索引 + 按需读正文文件；**禁止为查详情全量加载会话**。 |
| FR-12-3 | 新记录经 Wails Events 增量推送前端（`http:record`、`nic:packet` 批量节流约 200ms、`engine:state`），前端禁止轮询全量列表。 |
| FR-12-4 | 绿色降级：启动探测 exe 同级目录可写性；不可写时根目录切换至 `os.UserConfigDir()/NetPocket/`，toast 告知实际路径，`meta.json` 记录降级标记。 |
| FR-12-5 | 删除会话 = 删除整个会话目录；过期清理（7 天）不动当前会话。 |

### 5.3 绑定接口与错误闭环

- `app.go` 按业务域暴露：`StartHttpEngine`、`StopHttpEngine`、`StartNicEngine`、`StopNicEngine`、`PauseCapture`、`ResumeCapture`、`ListSessions`、`CreateSession`、`DeleteSessions`、`LoadHttpIndex`、`GetHttpDetail`（含正文按需读取）、`GetNicPacketDetail`、`ExportSession`、`GetEnvChecks`、`RunEnvCheck`、`SaveProxyConfig`、`SaveNicConfig`、`GetCaInfo`、`RegenerateCa`、`ExportCaCert`、`SetSystemProxy` 等。
- 统一返回 `{ ok: boolean, data: T | null, error?: { code, message } }`；错误码覆盖：端口占用、驱动缺失、权限不足、目录不可写、记录不存在、证书未信任等；前端按 code 映射引导文案。

---

## 6. 非功能需求

| 编号 | 类别 | 需求 |
| --- | --- | --- |
| NFR-1 | 性能 | 万级记录列表虚拟滚动流畅；索引追加写不阻塞引擎转发；`nic:packet` 推送 200ms 合帧。 |
| NFR-2 | 内存 | 列表仅存轻量索引；正文按 id 按需拉取；网卡包达 maxPackets 上限停止入列；引擎写缓冲有上限。 |
| NFR-3 | 体积 | 绿色目录（exe + 证书 + 配置）≤ 25MB（系统 WebView 不计入）。 |
| NFR-4 | 分发 | ZIP 解压即用；禁止单文件自解压 exe；目录内不得散发源码/node_modules。 |
| NFR-5 | 兼容性 | 首发目标 Windows 10/11 amd64；依赖系统 WebView2；网卡抓包依赖 Npcap（缺失仅降级网卡引擎功能）。 |
| NFR-6 | 安全性 | CA 私钥仅存本地绿色目录；系统代理在应用退出/崩溃恢复时还原（正常退出必须还原）；白名单直通确保银行类证书固定域名不受 MITM 影响。 |
| NFR-7 | 可靠性 | 所有引擎启停、文件读写失败必须有结构化错误码 + 前端反馈；禁止 panic、禁止吞错。 |
| NFR-8 | UI/UX | 高密度工具风（紧凑表格 + 等宽数字）；明暗双主题；加载态有骨架屏；高对比可访问的语义色（2xx 绿/4xx 琥珀/5xx 玫红）。 |
| NFR-9 | 可维护性 | 单文件 ≤300 行；视图层不直接接触 Wails 绑定（经 services/ + Pinia）；平台差异收敛 `internal/platform`。 |

---

## 7. 验收标准（关键路径）

1. 新建会话 → 启动 HTTP 引擎 → 浏览器走代理产生 HTTP/HTTPS 流量 → 列表增量出现记录（含 200/4xx/5xx 颜色分级）→ 点击行打开抽屉，Headers/Body（JSON 格式化/Hex）/WS 帧/磁盘索引各 Tab 内容正确。
2. HTTPS 解密开启且 CA 已信任时，HTTPS 记录可见明文请求/响应；加入 `*.apple.com` 白名单后该域名记录显示 TUNNEL 直通且无法查看明文。
3. 启动网卡引擎（已装 Npcap）→ BPF 输入 `tcp port 443` → 列表仅剩 TLS 相关包；点击包查看协议树与 Hex，选中 TCP 节点联动高亮对应字节。
4. 暂停记录 → 外部流量持续产生 → 按钮显示冻结计数 → 恢复后计数清零、新记录继续写入。
5. 结束录制 → 会话归档 → 在会话存储页回放该会话 → 导出 HAR/JSON/PCAP 均可被 Chrome DevTools / Wireshark 正常打开。
6. 将程序目录置于只读路径启动 → 存储降级横幅 + toast 提示实际数据路径 → 功能不受影响。
7. 卸载/未安装 Npcap 的机器上：网卡引擎启动返回结构化错误 → 环境自检页 Npcap 项 error + 安装指引 → HTTP 代理引擎功能完全正常。
8. 全部快捷键行为符合 §4.10；Esc 关抽屉、Space 暂停、Ctrl+K 聚焦搜索。
9. `wails3 build` 产出绿色目录 ≤25MB，解压到全新 Windows 机器双击即可运行（UI 部分）。
