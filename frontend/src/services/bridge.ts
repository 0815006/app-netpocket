/**
 * bridge.ts —— services 层底层通道：
 * 唯一 import '@wailsio/runtime' 的地方；负责 Result 信封解包与结构化错误抛出。
 * 视图/组件层禁止直接引用本模块（必须经 Pinia store）。
 */
import { Call } from '@wailsio/runtime';
import type { Result } from '../types/capture';

/** 绑定方法前缀：Go 包名.服务名（与 wails3 generate 生成的 bindings 一致）。 */
const SERVICE_PREFIX = 'main.App.';

/** 结构化绑定错误：code 与 Go apperr 错误码一一对应，供 toast / 环境引导使用。 */
export class BindError extends Error {
  readonly code: string;
  constructor(code: string, message: string) {
    super(message);
    this.name = 'BindError';
    this.code = code;
  }
}

/** 调用绑定方法并解包 Result<T>；非 ok 时抛出 BindError（禁止静默失败）。 */
export async function call<T>(method: string, ...args: unknown[]): Promise<T> {
  const raw = (await Call.ByName(SERVICE_PREFIX + method, ...args)) as Result<T> | null;
  if (raw === null || raw === undefined) {
    throw new BindError('INTERNAL', '绑定层返回空结果');
  }
  if (typeof raw !== 'object' || !('ok' in raw)) {
    // 防御：非信封结果（未来绑定形态变化）直接透传。
    return raw as T;
  }
  const result = raw as Result<T>;
  if (!result.ok) {
    throw new BindError(result.error?.code ?? 'INTERNAL', result.error?.message ?? '未知错误');
  }
  return result.data;
}

/** 判断错误是否携带结构化错误码。 */
export function isBindError(err: unknown): err is BindError {
  return err instanceof BindError;
}
