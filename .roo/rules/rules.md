# NetPocket 项目核心编码规范 (Go + Wails v3 + Vue 3 绿色版网络抓包工具)

## 1. 项目基础信息

NetPocket 是一个**绿色免安装的桌面端网络抓包分析工具**，核心能力：

- **HTTP/HTTPS 代理抓包**：代理转发、HTTPS 动态 CA 解密、请求/响应采集、WebSocket 帧记录
- **底层网卡抓包**：网卡选择、BPF 过滤、协议树分层解码、Hex 原始字节查看
- **会话式本地存储**：按录制会话隔离目录落盘，全程**不使用任何数据库**
- **绿色便携分发**：ZIP 解压即用，目录不可写时自动降级到用户目录

> **原型参照说明**：`netpocket-网络抓包/` 目录是 React 19 + Vite 的 AI Studio 交互原型（纯前端假数据模拟，见 `src/data/seedSessions.ts`）。仅作 UI 交互与信息架构参照，**不要求读懂其全部实现**，禁止照搬其 React 技术栈。原型中最有价值的资产是 `src/types/capture.ts` 的领域模型定义，正式工程的 TS 类型须与其对齐。

### 1.1 最终固定技术选型（锁定，不列备选）

| 层级 | 最终选定技术 | 核心定位与原因 |
| --- | --- | --- |
| **桌面壳与绑定层** | **Wails v3** | Go 官方级主力桌面框架，复用系统 WebView，包体小、启动快，前后端绑定直接，支持多窗口、托盘与跨平台构建。 |
| **前端界面层** | **Vue 3 + TypeScript + Vite** | 组件化清晰、状态联动顺手，适合做高密度抓包表格、多 Tab 报文详情、协议树与 Hex 面板。 |
| **HTTP/HTTPS 代理引擎** | **Go 标准库（`net/http`、`crypto/tls`、`crypto/x509`）+ `goproxy`** | 依托 Go 原生网络与 TLS 能力实现 HTTP/HTTPS 代理转发、动态 CA 签发解密与请求/响应采集，生态成熟可控。 |
| **底层网卡抓包引擎** | **`gopacket`** | Go 网卡抓包与协议解析事实标准，支持链路/网络/传输层分层解码、BPF 过滤与 `.pcap`/`.pcapng` 读写（需注意安全补丁版本与目标机抓包驱动/权限）。 |
| **本地存储层** | **本地文件目录（`meta.json` + `http_index.jsonl` + `http_bodies/` + `.pcapng`）** | 全程不建数据库表；按录制会话隔离目录，列表读轻量索引、详情按需读载荷文件，天然绿色便携。 |
| **打包分发形态** | **绿色目录版（ZIP 解压即用，内含 `exe`、配置、证书与会话目录）** | 避免单文件启动解压延迟与误报；目录只读或无写权限时自动降级到用户目录并提示。 |

**辅助固定依赖**（不再讨论替换）：

- 前端状态：**Pinia**；样式：**Tailwind CSS**（`@tailwindcss/vite` 插件）；路由：**Vue Router**（如需多视图）
- Go 配置解析：`gopkg.in/yaml.v3`；断言测试：Go 原生 `testing`
- **禁止引入**：Element Plus / Ant Design Vue / Naive UI 等外部 UI 组件库、任何 ORM、任何数据库驱动、Electron/Tauri

### 1.2 工程目录结构

```
netpocket/
├── main.go                        # Wails v3 应用入口
├── app.go                         # Wails 绑定层：暴露给前端的方法（薄封装，只做参数校验与转发）
├── wails.json                     # Wails 构建配置（frontend dir、build 命令）
├── internal/                      # 🔒 Go 核心业务（禁止被 frontend 直接触碰，只能经 app.go 绑定）
│   ├── proxyengine/               # HTTP/HTTPS 代理引擎
│   │   ├── engine.go              # 引擎生命周期（Start/Stop/Pause），goroutine 管理
│   │   ├── mitm.go                # HTTPS 解密：动态 CA 签发、伪造证书、TLS 劫持
│   │   ├── recorder.go            # 请求/响应采集 → 回调通知存储层
│   │   └── bypass.go              # 绕过规则匹配（BypassRule）
│   ├── nicengine/                 # 网卡抓包引擎
│   │   ├── engine.go              # gopacket 会话生命周期、BPF 过滤、snaplen/混杂模式
│   │   └── decode.go              # 协议树分层解码（Ethernet→IP→TCP→HTTP 等）
│   ├── storage/                   # 会话落盘
│   │   ├── session.go             # 会话目录创建/管理（meta.json 读写）
│   │   ├── httpindex.go           # http_index.jsonl 追加写 + 轻量索引读
│   │   ├── bodies.go              # http_bodies/ 载荷文件按需读写
│   │   └── pcapng.go              # .pcapng 导出（gopacket/pcapgo）
│   └── platform/                  # 🖥️ 平台适配层（按 OS 分文件隔离，业务层禁止散落 OS 判断）
│       ├── system_proxy_windows.go / _linux.go / _darwin.go   # 系统代理设置
│       ├── ca_trust_windows.go / _linux.go / _darwin.go       # CA 信任状态检测与安装
│       └── nic_windows.go / _linux.go / _darwin.go            # 网卡列表、驱动/权限检测
├── frontend/                      # Vue 3 + TS + Vite 前端
│   ├── src/
│   │   ├── App.vue                # 根组件（导航分区：workspace/engine/sessions/environment）
│   │   ├── main.ts                # 入口
│   │   ├── components/            # 公共小组件（Toast、HexViewer 等）
│   │   ├── views/                 # 页面级视图（须切块，单个 ≤300 行）
│   │   │   ├── WorkspaceView.vue  # 抓包工作区（列表 + 详情抽屉）
│   │   │   ├── EngineConfigView.vue
│   │   │   ├── SessionsView.vue
│   │   │   └── EnvironmentView.vue
│   │   ├── components/workspace/  # 工作区子组件（HttpDetailInspector、NicDetailInspector 等）
│   │   ├── stores/                # Pinia：capture.ts（列表/详情/引擎状态）、session.ts
│   │   ├── types/
│   │   │   └── capture.ts         # 领域类型契约（与原型 capture.ts 对齐，绑定层 JSON 同构）
│   │   └── services/              # 唯一允许 import Wails 绑定 ($cmd) 与 Events 监听的层
│   └── package.json
├── build/                         # 绿色版产物目录（exe、CA 证书、默认配置）
└── sessions/                      # 默认会话数据目录（运行时生成）
```

---

## 2. 核心架构落地约束（锁定执行）

1. **单进程内聚 + 采集/查阅分离：** Go 进程内统一管理代理抓包、网卡抓包、文件落盘与 Wails 绑定；前端只负责"采集启停/暂停"与"列表虚拟滚动 + 按需拉取单条详情"。
2. **两类抓包互不阻塞：** HTTP/HTTPS 代理与网卡抓包各自独立启停、各自落盘到当前会话目录；网卡抓包缺驱动或权限时，不影响 HTTP/HTTPS 代理独立工作。
3. **跨平台差异隔离：** 系统代理设置、CA 证书信任状态检测、网卡驱动/权限检测统一收敛到平台适配层（按 OS 分文件隔离），业务层不写散落判断。

**执行细则**：

- 引擎间通信只走 Go `channel` + `context.Context` 取消；两个引擎共享的仅是"当前活跃会话目录"与存储层写入器（各持独立 writer，互不阻塞）。
- 前端列表仅持有轻量索引（时间、方法、协议、host、长度等），**禁止**把请求/响应正文整段放进列表状态；正文一律 `详情时按 id 拉取`。
- 引擎产生的新记录通过 Wails Events 推送到前端（增量 append），前端收到后插入 Pinia 数组并做虚拟滚动渲染；**禁止**前端轮询全量列表。
- 任一引擎启动失败（端口占用、缺驱动、缺权限）必须返回结构化错误对象给前端，由环境检测视图给出引导；**禁止** panic 或静默失败。

---

## 3. 前端开发规范 (Vue 3 + TypeScript + Wails 绑定)

### 3.1 语法与 UI

- 必须 `<script setup lang="ts">` 组合式 API + TypeScript 严格模式；**严禁** `any`、Vue 2 Options API、纯 JS。未知类型用 `unknown` + 类型守卫收窄。
- UI 用 **Tailwind CSS** 手绘（高密度工具风：紧凑表格、明暗双主题）；**禁止**引入外部 UI 组件库。
- 单个 `.vue` / `.ts` 文件原则上不超过 300 行，超出必须切块（如 `HttpDetailInspector` 拆 Tab 子组件、协议树拆递归子组件）。
- **高密度列表必须虚拟滚动**（自实现窗口化渲染或轻量库），禁止对上万条记录做全量 DOM 渲染。
- Toast 通知自实现（`src/components/` + 函数式调用），引擎启停、落盘降级、错误等操作必须 toast 反馈，禁止静默失败。

### 3.2 解耦铁律：视图层禁止直连 Wails 绑定

- `views/` 与 `components/` 中**绝对禁止**直接 `import` Wails 生成的绑定模块（`$cmd` / `app` 绑定对象）或直接注册 `EventsOn`。
- 所有绑定调用统一封装在 `src/services/`（如 `captureService.ts`、`sessionService.ts`），事件监听统一在 `src/services/events.ts` 收敛后转发给 Pinia Store。
- 视图层**仅与 Pinia Store 交互**；组件间跨层级通信必须走 Store，禁止父孙直传业务数据（父子 props/emit 除外）。
- 加载期间须有骨架屏/骨架行或 loading 态，禁止页面空白等待。

### 3.3 交互专项

- 列表筛选（方向/协议/文本搜索）、暂停采集（暂停期间新记录丢弃并计数提示）、自动跟随最新记录（可开关）等行为与原型保持一致。
- 详情面板支持多 Tab：Headers / Body（按需加载载荷文件）/ WebSocket 帧 / 协议树 + Hex（网卡包）。
- 快捷键：`Ctrl+F` 聚焦搜索、`Escape` 关闭详情/取消操作；在组件 `@keydown` 实现，不依赖系统级全局钩子。

---

## 4. Go 引擎与绑定规范

### 4.1 通用代码风格

- 遵循 `gofmt`；每个文件职责单一；**所有 `err` 必须处理**，禁止 `_ = err` 吞错。
- 长生命周期 goroutine 必须可退出：`for { select { case <-ctx.Done(): return; ... } }` 模式；禁止裸 `go func()` 泄漏。
- 引擎对外只暴露 `Start(ctx, cfg) error` / `Stop()` / `Pause()` / `Resume()` 幂等方法与记录回调（channel 或 callback 注入）。
- 对外导出的结构体 JSON tag 一律驼峰，与前端 `types/capture.ts` 字段一一对应（如 `requestSizeBytes`、`msgType`）。

### 4.2 代理引擎 (proxyengine)

- 基于 `goproxy` + Go 标准库：HTTP 直接转发采集；HTTPS 通过动态 CA（`crypto/x509` 现场签发叶子证书）做 MITM 解密。
- CA 证书生成一次落盘于绿色目录（`build/ca/` 下 `ca.crt` + `ca.key`），重复启动复用；信任安装/检测通过 `platform` 层完成。
- WebSocket（WS/WSS）升级后的帧（text/binary/ping/pong、方向、大小）须记录到对应 HTTP 记录的 `wsFrames`。
- Bypass 规则命中的连接直接隧道透传并打 `bypassed` 标记，不做解密。
- 采集记录禁止在内存无限堆积：列表索引进 `http_index.jsonl`，正文实时写 `http_bodies/`，内存只保留写缓冲。

### 4.3 网卡引擎 (nicengine)

- 基于 `gopacket/pcap`：接口枚举、BPF 过滤、snaplen 与混杂模式可配（对应 `NicConfig`）；缺 Npcap/驱动或权限不足时返回可识别错误码，代理引擎不受影响。
- 解码输出协议树（`ProtocolNode`：label、summary、字节区间 startOffset/endOffset、子节点嵌套）与 `rawBytes`，供前端渲染协议树与 Hex 视图。
- 会话可导出 `.pcapng`（`gopacket/pcapgo` 写出），存当前会话目录。

### 4.4 平台适配层 (platform)

- 一律按文件后缀隔离实现：`xxx_windows.go` / `xxx_linux.go` / `xxx_darwin.go`，必要时加 build tags。
- 统一定义接口（系统代理 set/unset/get、CA 信任状态与安装、网卡枚举与权限检测），业务层只依赖接口，**禁止**在 `internal/proxyengine`、`internal/storage`、`app.go` 中出现 `runtime.GOOS` 分支散写。

---

## 5. 本地存储规范（无数据库）

- **全程禁止**引入数据库、ORM、SQLite；一切持久化都是文件。
- 会话目录结构（每次开始采集创建一个，命名 `session-<yyyyMMdd-HHmmss>/`）：

```
sessions/
└── session-20261125-093000/
    ├── meta.json            # 会话元信息：title、createdAt、状态(active/paused/archived)、计数、备注
    ├── http_index.jsonl     # 每行一条 HTTP 记录索引（不含正文，正文以文件名引用）
    ├── http_bodies/         # 请求/响应正文文件（req-<id>.bin / res-<id>.bin）
    ├── nic_packets.jsonl    # 网卡包索引（协议树内联，rawBytes 存独立文件或按阈值截断）
    └── capture.pcapng       # 网卡原始包流（可选导出）
```

- 写入策略：索引 `.jsonl` 追加写（单行 JSON + `\n`），正文文件写完即关；读取列表只顺序扫 `http_index.jsonl`（大文件可维护内存偏移游标）。
- 详情接口按 `id` 定位偏移读取单条索引 + 按需读正文文件；**禁止**为查询详情而全量加载会话。
- 绿色降级：启动时探测 exe 同级目录可写性；不可写（只读盘/Program Files）则把根目录切换到 `os.UserConfigDir()/NetPocket/` 并 toast 提示用户实际路径；`meta.json` 中记录降级标记。

---

## 6. Wails 绑定与通信规范

- `app.go` 是**唯一**对前端的绑定面：方法按业务域分组命名（`StartHttpEngine`、`StopNicEngine`、`ListSessions`、`LoadHttpIndex`、`GetHttpDetail`、`GetEnvChecks` 等），内部只做参数校验后转发 `internal/`，**禁止**在绑定层写业务逻辑。
- 绑定方法返回统一结果结构 `{ ok: boolean, data: T | null, error?: { code, message } }`；错误码区分：端口占用、驱动缺失、权限不足、目录不可写、记录不存在等，前端据此给对应引导文案。
- 增量推送统一走 Wails Events：`http:record`、`nic:packet`（批量节流推送，如 200ms 合帧）、`engine:state`（启停/暂停/错误）。
- 前端配置持久化（主题、密度、抽屉宽度等 UI 偏好）走 `localStorage`；业务配置（代理监听、网卡参数、bypass 规则）走 Go 侧 `config.json` 落盘。

---

## 7. 类型契约 (frontend/src/types/capture.ts)

- 与原型 `netpocket-网络抓包/src/types/capture.ts` 保持字段级对齐：`CaptureViewMode`、`NavSection`、`HttpRecord`（含 `wsFrames`、`reqBodyFile`/`resBodyFile`）、`ProtocolNode`、`NicPacket`、`NetworkInterface`、`BypassRule`、`ProxyConfig`、`NicConfig`、`SessionFolder`、`EnvCheckItem`、`AppToast`。
- Go 侧结构体为同构镜像（驼峰 JSON tag），任何一侧字段变更必须同步另一侧，并在类型文件顶部注释注明对应 Go struct 路径。
- 新增字段必须可选（`?`），保证旧会话目录的 `jsonl` 数据可向前兼容解析。

---

## 8. 打包分发规范（绿色目录版）

- 构建命令：`wails3 build`（Windows 目标 `amd64`）；产物整理进 `build/dist/NetPocket/` 目录：

```
NetPocket/
├── NetPocket.exe       # 主程序（含内嵌前端资源）
├── config.json         # 默认业务配置
├── ca/                 # CA 证书（首次启动生成）
├── sessions/           # 会话数据目录（运行时生成）
└── README.txt          # 信任 CA、Npcap 安装等简要说明
```

- 分发形态为该目录打 ZIP，**禁止**做单文件自解压 exe；解压即用。
- 前端资源由 Wails 内嵌（embed），目录内除上述内容外**不得**散发 `node_modules`、源码或调试文件。
- 目标体积控制：exe + 证书 + 配置整体不超过 25MB（WebView 复用系统组件，不计入）。

---

## 9. AI 执行指令（硬性检查项）

1. **选型锁定**：任何任务不得引入备选技术（Electron/Tauri、React、数据库、UI 组件库等）；发现即替换为上表固定选型。
2. **解耦检查**：UI 层直接 import Wails 绑定或 `EventsOn` → 必须下沉到 `services/`，经 Store 消费。
3. **平台判断**：业务代码出现 `runtime.GOOS` 分支 → 必须迁移到 `internal/platform` 按 OS 文件隔离。
4. **存储越界**：出现建表 SQL / ORM / SQLite 依赖 → 立即改为文件方案（jsonl 索引 + 按需读文件）。
5. **内存纪律**：列表数据只存索引；正文一律按 id 按需拉取；引擎内存缓冲必须有上限。
6. **类型同构**：Go struct 与 `capture.ts` 字段不一致 → 同步修复，禁止单侧悄悄加字段。
7. **错误闭环**：所有引擎启停、文件读写失败必须有结构化错误码 + 前端 toast/环境检测引导，禁止静默失败或 panic。
8. **组件切块**：单文件超 300 行必须拆分；高密度列表必须虚拟滚动。
9. **原型使用边界**：原型仅参照交互与领域模型，禁止复制其 React 实现代码或引入 React 依赖。
