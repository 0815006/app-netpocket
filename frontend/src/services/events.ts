/**
 * events.ts —— Wails Events 唯一订阅入口：
 * 引擎增量推送（http:record / nic:packet / engine:state）在此收敛后转发给 Pinia Store。
 * 视图层禁止自行 Events.On。
 *
 * 【载荷解包】Go 侧 app.EmitEvent(name, payload) 会把 payload 包成 Data=[]any{payload}，
 * 前端 dispatchWailsEvent 又把整个事件对象 { name, data, sender } 交给回调。
 * 因此真正的业务载荷在 event.data[0]，不能把回调首参当作记录本身。
 */
import { Events } from '@wailsio/runtime';
import type { ActiveSessionEvent, EngineStateEvent, HttpRecord, NicPacket } from '../types/capture';
import { useCaptureStore } from '../stores/capture';
import { useSessionStore } from '../stores/session';

type Unsubscribe = () => void;

/** Wails 事件外壳（对齐 Go application.CustomEvent 的 JSON 形态）。 */
interface WailsEventEnvelope {
  name?: string;
  data?: unknown;
  sender?: string;
}

/**
 * 从事件外壳中取出第 1 个业务载荷。
 * 兼容三种形态：{data:[payload]}（当前 Go 版本）、{data:payload}、payload 本身。
 */
function unwrap<T>(event: unknown): T | undefined {
  if (event === null || typeof event !== 'object') return undefined;
  const envelope = event as WailsEventEnvelope;
  if (!('data' in envelope)) return event as T;
  const data = envelope.data;
  if (Array.isArray(data)) return data[0] as T | undefined;
  return data as T | undefined;
}

function subscribe<T>(name: string, handler: (payload: T) => void): Unsubscribe {
  // Events.On 返回取消订阅函数（对齐 @wailsio/runtime dist 导出）。
  return Events.On(name, (event: unknown) => {
    const payload = unwrap<T>(event);
    if (payload) handler(payload);
  }) as Unsubscribe;
}

/** 应用启动时调用一次（App.vue onMounted，Pinia 已就绪）。 */
export function initEngineEvents(): Unsubscribe {
  const capture = useCaptureStore();
  const session = useSessionStore();

  const offState = subscribe<EngineStateEvent>('engine:state', (ev) => capture.onEngineState(ev));
  const offHttp = subscribe<HttpRecord>('http:record', (rec) => capture.onHttpRecord(rec));
  const offNic = subscribe<NicPacket>('nic:packet', (pkt) => capture.onNicPacket(pkt));
  // 引擎惰性建会话后同步目录名：capture 用于详情/导出，session 用于列表与回放标记。
  const offSession = subscribe<ActiveSessionEvent>('session:active', (ev) => {
    capture.onActiveSession(ev);
    session.onActiveSession(ev);
  });

  return () => {
    offState();
    offHttp();
    offNic();
    offSession();
  };
}