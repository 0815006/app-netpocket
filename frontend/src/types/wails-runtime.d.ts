/**
 * @wailsio/runtime 模块声明（对齐 dist/index.js 顶层导出）：
 *  - Call 命名空间：ByName(methodName, ...args) / Call(options) / ByID(...)
 *  - Events 命名空间：On / Off / Emit ...
 * 绑定正式生成后可改为 import 生成的 bindings 模块（仍只允许 services 层引用）。
 */
declare module '@wailsio/runtime' {
  export interface CallOptions {
    methodName: string;
    args?: unknown[];
  }
  /** Call 命名空间（index.js 顶层导出的对象成员）。 */
  export const Call: {
    ByName(methodName: string, ...args: unknown[]): Promise<unknown>;
    ByID(methodID: number, ...args: unknown[]): Promise<unknown>;
    Call(options: CallOptions): Promise<unknown>;
    RuntimeError: ErrorConstructor;
  };
  export const Events: {
    On(eventName: string, callback: (...data: unknown[]) => void): () => void;
    OnMultiple(eventName: string, callback: (...data: unknown[]) => void, maxCallbacks: number): () => void;
    Once(eventName: string, callback: (...data: unknown[]) => void): () => void;
    Off(...eventNames: string[]): void;
    OffAll(): void;
    Emit(name: string, data: unknown): void;
  };
}
