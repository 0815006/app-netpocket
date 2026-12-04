/**
 * NetPocket 领域类型契约 —— 与 Go 侧 internal/capturetypes/types.go 字段级同构。
 * 变更规则（.roo/rules/rules.md 第 7 节）：
 *  - 任何一侧字段变更必须同步另一侧；
 *  - 新增字段必须可选（?），保证旧会话目录 jsonl 向前兼容。
 */

// ---- UI 维度（仅前端使用） ----
export type CaptureViewMode = 'http' | 'nic';
export type NavSection = 'workspace' | 'engine' | 'sessions' | 'environment';
export type TrafficDirection = 'all' | 'outbound' | 'inbound';
export type ThemeMode = 'light' | 'dark';
export type TableDensity = 'compact' | 'standard';

// ---- 绑定层统一返回结构（对应 app.go 的 Result[T]） ----
export interface ErrObj {
  code: string;
  message: string;
}
export interface Result<T> {
  ok: boolean;
  data: T;
  error?: ErrObj;
}

// ---- 存储信息（对应 storage.StorageInfo） ----
export interface StorageInfo {
  rootDir: string;
  degraded: boolean;
}

// ---- CA 证书信息（对应 platform.CaInfo） ----
export interface CaInfo {
  generated: boolean;
  trusted: boolean;
  fingerprint: string;
  generatedAt: string;
  certFilePath: string;
}

// ---- 引擎状态事件（engine:state） ----
export interface EngineStateEvent {
  engine: 'http' | 'nic';
  running: boolean;
  /** 出现结构化错误时的提示信息（可选） */
  error?: string;
  /** 暂停状态变更（可选） */
  paused?: boolean;
  /** 非错误提示，如达到 maxPackets 上限自动停止（可选） */
  info?: string;
}

/** 活跃录制会话变更事件（Go ensureActiveSession 惰性建会话后推送）。 */
export interface ActiveSessionEvent {
  sessionId: string;
  session?: SessionFolder;
}

export interface WsFrame {
  id: string;
  time: string;
  direction: 'send' | 'recv';
  opcode: 'text' | 'binary' | 'ping' | 'pong';
  payload: string;
  sizeBytes: number;
}

/** 对应 capturetypes.HttpRecord；requestBody/responseBody 仅详情接口按需填充。 */
export interface HttpRecord {
  id: string;
  index: number;
  timestamp: string;
  method: string;
  protocol: 'HTTPS' | 'HTTP' | 'WS' | 'WSS' | 'TUNNEL';
  statusCode: number;
  host: string;
  path: string;
  url: string;
  contentType: string;
  durationMs: number;
  /** 毫秒级采集时间（HAR 时间戳用）；对应 Go 侧 capturedAtMillis */
  capturedAtMillis?: number;
  requestSizeBytes: number;
  responseSizeBytes: number;
  direction: 'outbound' | 'inbound';
  clientIp: string;
  remoteIp: string;
  requestHeaders?: Record<string, string>;
  requestBody?: string;
  responseHeaders?: Record<string, string>;
  responseBody?: string;
  gzipped: boolean;
  bypassed?: boolean;
  wsFrames?: WsFrame[];
  reqBodyFile: string;
  resBodyFile: string;
}

export interface ProtocolNode {
  id: string;
  label: string;
  summary: string;
  startOffset: number;
  endOffset: number;
  children?: ProtocolNode[];
}

export interface NicPacket {
  id: string;
  index: number;
  timestamp: string;
  relativeTimeSec: number;
  direction: 'outbound' | 'inbound';
  /** 纳秒级采集时间（pcapng 时间戳用）；对应 Go 侧 capturedAtNanos */
  capturedAtNanos?: number;
  srcIp: string;
  srcPort: number | null;
  dstIp: string;
  dstPort: number | null;
  protocol: string;
  length: number;
  capturedLength: number;
  truncated: boolean;
  info: string;
  rawBytes?: number[];
  protocolTree: ProtocolNode[];
}

export interface NetworkInterface {
  id: string;
  name: string;
  description: string;
  ip: string;
  mac: string;
  status: 'Up' | 'Down';
  kind: 'Ethernet' | 'Wi-Fi' | 'Loopback' | 'Virtual';
  rxPackets: number;
  txPackets: number;
}

export interface BypassRule {
  id: string;
  pattern: string;
  enabled: boolean;
  note: string;
}

export interface ProxyConfig {
  listenHost: '127.0.0.1' | '0.0.0.0';
  listenPort: number;
  systemProxyEnabled: boolean;
  lanAccessEnabled: boolean;
  httpsDecryptEnabled: boolean;
  caGenerated: boolean;
  caTrusted: boolean;
  caFingerprint: string;
  caGeneratedAt: string;
  bypassRules: BypassRule[];
}

export interface NicConfig {
  selectedInterfaceId: string;
  bpfFilter: string;
  maxPackets: number;
  snaplenBytes: number;
  promiscuousMode: boolean;
}

/** 对应 capturetypes.SessionFolder（meta.json）；记录本体经 LoadHttpIndex 按需读取。 */
export interface SessionFolder {
  id: string;
  folderName: string;
  title: string;
  createdAt: string;
  updatedAt: string;
  daysAgo: number;
  status: 'active' | 'paused' | 'archived';
  httpCount: number;
  nicCount: number;
  sizeBytes: number;
  notes: string;
}

export interface EnvCheckItem {
  id: string;
  name: string;
  category: 'runtime' | 'driver' | 'certificate' | 'permission';
  status: 'ok' | 'warn' | 'error';
  versionOrDetail: string;
  description: string;
  guidance: string;
  actionLabel: string;
}

/** Npcap 一键安装结果（对应 capturetypes.NpcapInstallResult）。 */
export interface NpcapInstallResult {
  status: 'already' | 'launched' | string;
  version?: string;
  message: string;
}

export interface AppToast {
  id: string;
  type: 'info' | 'success' | 'warning' | 'error';
  message: string;
}

// ---- 导出结果（对应 storage.ExportSummary） ----
export interface ExportSummary {
  kind: 'har' | 'json' | 'pcapng';
  path: string;
  count: number;
  fileSize: number;
}

// ---- 会话文件预览（对应 storage.PreviewResult / PreviewItem） ----
export interface PreviewItem {
  label: string;
  detail: string;
  line?: string;
}
export interface PreviewResult {
  name: string;
  path: string;
  size: number;
  kind: 'meta' | 'httpIndex' | 'nicIndex' | 'pcapng' | 'body' | 'raw' | 'unknown';
  text: string;
  truncated: boolean;
  items?: PreviewItem[];
}
