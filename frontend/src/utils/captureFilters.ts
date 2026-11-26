// captureFilters.ts —— 工作台过滤与格式化工具。
// matchesBpfFilter 移植自原型 netpocket-网络抓包/src/utils/packetHelpers.ts，保持同一套过滤语义。
import type { HttpRecord, NicPacket } from '../types/capture';

/** 字节数格式化：1024 进制，超 1MB 用 MB 单位。 */
export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(2)} MB`;
}

/** 毫秒耗时格式化：小于 1s 显示 ms，否则显示 s。 */
export function formatDuration(ms: number): string {
  if (ms < 1000) return `${Math.round(ms)} ms`;
  return `${(ms / 1000).toFixed(2)} s`;
}

/** HTTP 记录状态档位：用于 FR-2-6 状态类过滤与列表着色。 */
export type StatusClass = 'error' | 'warn' | 'redirect' | 'ok';

export function statusClassOf(statusCode: number): StatusClass {
  if (statusCode >= 500) return 'error';
  if (statusCode >= 400) return 'warn';
  if (statusCode >= 300) return 'redirect';
  return 'ok';
}

/** HTTP 协议白名单（过滤栏协议下拉）。 */
export const HTTP_PROTOCOLS = ['HTTP', 'HTTPS', 'WS', 'WSS', 'TUNNEL'] as const;

/** 状态档位下拉项。 */
export const STATUS_CLASSES: Array<{ value: StatusClass | ''; label: string }> = [
  { value: '', label: '全部状态' },
  { value: 'ok', label: '2xx / 成功' },
  { value: 'redirect', label: '3xx / 重定向' },
  { value: 'warn', label: '4xx / 客户端错误' },
  { value: 'error', label: '5xx / 服务端错误' },
];

/** 状态档位徽章样式。 */
export function statusBadgeClass(cls: StatusClass): string {
  switch (cls) {
    case 'error':
      return 'bg-rose-100 dark:bg-rose-950/50 text-rose-700 dark:text-rose-300';
    case 'warn':
      return 'bg-amber-100 dark:bg-amber-950/50 text-amber-700 dark:text-amber-300';
    case 'redirect':
      return 'bg-sky-100 dark:bg-sky-950/50 text-sky-700 dark:text-sky-300';
    default:
      return 'bg-emerald-100 dark:bg-emerald-950/50 text-emerald-700 dark:text-emerald-300';
  }
}

export interface HttpFilters {
  direction: 'all' | 'outbound' | 'inbound';
  protocol: string;
  statusClass: StatusClass | '';
  ipPrefix: string;
  keyword: string;
  preset: '' | 'json' | 'slow' | 'error';
}

export function filterHttpRecords(records: HttpRecord[], f: HttpFilters): HttpRecord[] {
  return records.filter((r) => {
    if (f.direction !== 'all' && r.direction !== f.direction) return false;
    if (f.protocol && r.protocol !== f.protocol) return false;
    if (f.statusClass && statusClassOf(r.statusCode) !== f.statusClass) return false;
    if (f.ipPrefix && !(r.clientIp.startsWith(f.ipPrefix) || r.remoteIp.startsWith(f.ipPrefix))) return false;
    if (f.keyword) {
      const kw = f.keyword.toLowerCase();
      const haystack = `${r.method} ${r.host} ${r.path} ${r.url} ${r.statusCode}`.toLowerCase();
      if (!haystack.includes(kw)) return false;
    }
    if (f.preset === 'json' && !r.contentType.toLowerCase().includes('json')) return false;
    if (f.preset === 'slow' && r.durationMs < 100) return false;
    if (f.preset === 'error' && statusClassOf(r.statusCode) === 'ok') return false;
    return true;
  });
}

/**
 * 网卡包 BPF 表达式二次过滤（FR-2-8：前端按同一语义二次筛选，列表已由内核 BPF 粗筛）。
 * 支持 tcp/udp/icmp/arp/dns/tls 关键字、`port N`、`host X`、`and` / `or` 组合，兜底子串匹配。
 */
export function matchesBpfFilter(packet: NicPacket, expr: string): boolean {
  const raw = expr.trim().toLowerCase();
  if (!raw) return true;
  const protocol = packet.protocol.toLowerCase();
  const srcIp = packet.srcIp.toLowerCase();
  const dstIp = packet.dstIp.toLowerCase();
  const info = packet.info.toLowerCase();
  const dport = packet.dstPort;
  const sport = packet.srcPort;

  const orBranches = raw.split(/\s+or\s+/);
  return orBranches.some((branch) => {
    const andTokens = branch.split(/\s+and\s+/);
    return andTokens.every((clause) => {
      const c = clause.trim();
      if (!c) return true;
      if (c === 'tcp') return protocol === 'tcp' || protocol === 'tls' || protocol === 'http';
      if (c === 'udp') return protocol === 'udp' || protocol === 'dns' || protocol === 'quic';
      if (c === 'icmp') return protocol === 'icmp';
      if (c === 'arp') return protocol === 'arp';
      if (c === 'dns') return protocol === 'dns' || dport === 53;
      if (c === 'tls') return protocol === 'tls' || dport === 443;
      const portMatch = /^(?:tcp|udp)?\s*port\s+(\d+)$/.exec(c);
      if (portMatch) {
        const port = portMatch[1]!;
        if (c.startsWith('tcp')) return protocol === 'tcp' && (dport === Number(port) || sport === Number(port));
        if (c.startsWith('udp')) return protocol === 'udp' && (dport === Number(port) || sport === Number(port));
        return dport === Number(port) || sport === Number(port);
      }
      const hostMatch = /^host\s+([^\s]+)$/.exec(c);
      if (hostMatch) {
        const host = hostMatch[1]!;
        return srcIp.includes(host) || dstIp.includes(host);
      }
      // 兜底：协议名 / IP / 描述信息子串匹配。
      return protocol.includes(c) || srcIp.includes(c) || dstIp.includes(c) || info.includes(c);
    });
  });
}

export function filterNicPackets(
  packets: NicPacket[],
  bpFExpr: string,
  direction: 'all' | 'outbound' | 'inbound',
  ipPrefix: string,
  keyword: string,
): NicPacket[] {
  return packets.filter((p) => {
    if (direction !== 'all' && p.direction !== direction) return false;
    if (ipPrefix && !(p.srcIp.startsWith(ipPrefix) || p.dstIp.startsWith(ipPrefix))) return false;
    if (keyword) {
      const kw = keyword.toLowerCase();
      const haystack = `${p.srcIp}:${p.srcPort ?? '-'} ${p.dstIp}:${p.dstPort ?? '-'} ${p.protocol} ${p.info}`.toLowerCase();
      if (!haystack.includes(kw)) return false;
    }
    return matchesBpfFilter(p, bpFExpr);
  });
}
