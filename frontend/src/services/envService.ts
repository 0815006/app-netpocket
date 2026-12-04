/**
 * envService.ts —— 环境检测 / CA / 系统代理域绑定封装。
 */
import { call } from './bridge';
import type { CaInfo, EnvCheckItem, NetworkInterface, NpcapInstallResult } from '../types/capture';

export function getEnvChecks(): Promise<EnvCheckItem[]> {
  return call<EnvCheckItem[]>('GetEnvChecks');
}

export function getCaInfo(): Promise<CaInfo> {
  return call<CaInfo>('GetCaInfo');
}

export function regenerateCa(): Promise<CaInfo> {
  return call<CaInfo>('RegenerateCa');
}

export function setSystemProxy(enable: boolean, host: string, port: number): Promise<boolean> {
  return call<boolean>('SetSystemProxy', enable, host, port);
}

export function listNicInterfaces(): Promise<NetworkInterface[]> {
  return call<NetworkInterface[]>('ListNicInterfaces');
}
export function runEnvCheck(id: string): Promise<EnvCheckItem> {
  return call<EnvCheckItem>('RunEnvCheck', id);
}
export function exportCaCert(): Promise<string> {
  return call<string>('ExportCaCert');
}
/** 使用程序内嵌安装包一键安装 Npcap（需要管理员授权）。 */
export function installNpcap(): Promise<NpcapInstallResult> {
  return call<NpcapInstallResult>('InstallNpcap');
}
