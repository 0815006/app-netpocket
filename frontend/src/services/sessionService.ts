/**
 * sessionService.ts —— 会话域绑定封装：会话 CRUD、存储信息、文件浏览器。
 */
import { call } from './bridge';
import type { ExportSummary, NicPacket, PreviewResult, SessionFolder, StorageInfo } from '../types/capture';

export function getStorageInfo(): Promise<StorageInfo> {
  return call<StorageInfo>('GetStorageInfo');
}
export function listSessions(): Promise<SessionFolder[]> {
  return call<SessionFolder[]>('ListSessions');
}
export function createSession(title: string): Promise<SessionFolder> {
  return call<SessionFolder>('CreateSession', title);
}
export function deleteSessions(ids: string[]): Promise<number> {
  return call<number>('DeleteSessions', ids);
}
export function exportSession(
  sessionId: string,
  kind: 'har' | 'json' | 'pcapng',
  recordIds: string[] = [],
): Promise<ExportSummary> {
  return call<ExportSummary>('ExportSession', sessionId, kind, recordIds);
}

// ---- 文件浏览器（FR-8-4） ----
export function loadNicIndex(sessionId: string): Promise<NicPacket[]> {
  return call<NicPacket[]>('LoadNicIndex', sessionId);
}
export function listSessionFiles(sessionId: string): Promise<PreviewResult[]> {
  return call<PreviewResult[]>('ListSessionFiles', sessionId);
}
export function previewSessionFile(sessionId: string, relPath: string): Promise<PreviewResult> {
  return call<PreviewResult>('PreviewSessionFile', sessionId, relPath);
}
export function cleanupExpiredSessions(): Promise<number> {
  return call<number>('CleanupExpiredSessions');
}
