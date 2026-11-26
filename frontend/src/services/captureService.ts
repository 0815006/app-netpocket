/**
 * captureService.ts —— 抓包域绑定封装：引擎启停 / 配置读写 / 记录按需加载。
 * 仅做参数透传与信封解包，业务逻辑在 Go internal/ 与 Pinia store。
 */
import { call } from './bridge';
import type { HttpRecord, NicConfig, NicPacket, ProxyConfig } from '../types/capture';

// ---- 引擎生命周期 ----
export function startHttpEngine(cfg: ProxyConfig): Promise<boolean> {
  return call<boolean>('StartHttpEngine', cfg);
}
export function stopHttpEngine(): Promise<boolean> {
  return call<boolean>('StopHttpEngine');
}
export function startNicEngine(cfg: NicConfig): Promise<boolean> {
  return call<boolean>('StartNicEngine', cfg);
}
export function stopNicEngine(): Promise<boolean> {
  return call<boolean>('StopNicEngine');
}
export function pauseCapture(): Promise<boolean> {
  return call<boolean>('PauseCapture');
}
export function resumeCapture(): Promise<number> {
  return call<number>('ResumeCapture');
}

// ---- 业务配置 ----
export function getProxyConfig(): Promise<ProxyConfig> {
  return call<ProxyConfig>('GetProxyConfig');
}
export function saveProxyConfig(cfg: ProxyConfig): Promise<boolean> {
  return call<boolean>('SaveProxyConfig', cfg);
}
export function getNicConfig(): Promise<NicConfig> {
  return call<NicConfig>('GetNicConfig');
}
export function saveNicConfig(cfg: NicConfig): Promise<boolean> {
  return call<boolean>('SaveNicConfig', cfg);
}

// ---- 记录读取（列表只取索引；正文按 id 按需拉取） ----
export function loadHttpIndex(sessionId: string): Promise<HttpRecord[]> {
  return call<HttpRecord[]>('LoadHttpIndex', sessionId);
}
export function getHttpDetail(sessionId: string, recordId: string): Promise<HttpRecord> {
  return call<HttpRecord>('GetHttpDetail', sessionId, recordId);
}
export function getNicPacketDetail(sessionId: string, packetId: string): Promise<NicPacket> {
  return call<NicPacket>('GetNicPacketDetail', sessionId, packetId);
}

// ---- 活跃会话 / 结束录制 / 端口检测 ----
export function getActiveSessionId(): Promise<string> {
  return call<string>('GetActiveSessionID');
}
export function endRecording(): Promise<boolean> {
  return call<boolean>('EndRecording');
}
export function checkPort(port: number): Promise<boolean> {
  return call<boolean>('CheckPort', port);
}
