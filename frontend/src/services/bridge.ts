/**
 * bridge.ts —— services 层底层通道：
 * 唯一 import '@wailsio/runtime' 的地方；负责 Result 信封解包与结构化错误抛出。
 * 视图/组件层禁止直接引用本模块（必须经 Pinia store）。
 *
 * 【为什么用 ByID 而不是 ByName】
 * npm 包 @wailsio/runtime@3.0.0-alpha.9 的 Call.ByName 会把 'main.App.X' 拆成
 * { packageName, structName, methodName } 三个字段发送；而 Go 侧同版本
 * application.CallOptions 只认单个全限定 `methodName` 字段，于是 MethodName 收到
 * 裸方法名 'X'，绑定表查不到 → "method 'X' not found"，全部绑定调用失败。
 * Call.ByID 两侧协议一致（{ methodID, args }），故改用 ID 调用。
 * ID = FNV-1a 32 位哈希("<包路径>.<类型名>.<方法名>")，与 Go bindings.GenerateID 一致。
 */
import { Call } from '@wailsio/runtime';
import type { Result } from '../types/capture';

/** 绑定方法前缀：Go 包路径.服务名（main 包的 reflect PkgPath 即 "main"）。 */
const SERVICE_PREFIX = 'main.App.';

/** FNV-1a 32 位哈希（与 Go internal/hash.Fnv 逐字节一致，已交叉验证）。 */
function bindingID(fullName: string): number {
  let h = 0x811c9dc5;
  for (let i = 0; i < fullName.length; i++) {
    h ^= fullName.charCodeAt(i);
    // 乘 FNV 素数 0x01000193，Math.imul 保证 32 位整数溢出语义
    h = Math.imul(h, 0x01000193) >>> 0;
  }
  return h >>> 0;
}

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
  let raw: unknown;
  try {
    raw = await Call.ByID(bindingID(SERVICE_PREFIX + method), ...args);
  } catch (err) {
    // Wails 传输层错误（方法不存在 / 参数不匹配）以字符串 reject，统一成结构化错误。
    throw new BindError('INTERNAL', typeof err === 'string' ? err : `调用 ${method} 失败`);
  }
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