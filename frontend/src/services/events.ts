/**
 * events.ts —— Wails Events 唯一订阅入口：
 * 引擎增量推送（http:record / nic:packet / engine:state）在此收敛后转发给 Pinia Store。
 * 视图层禁止自行 Events.On。
 */
import { Events } from '@wailsio/runtime';
import type { EngineStateEvent, HttpRecord, NicPacket } from '../types/capture';
import { useCaptureStore } from '../stores/capture';

type Unsubscribe = () => void;

function subscribe(name: string, handler: (...data: unknown[]) => void): Unsubscribe {
  // Events.On 返回取消订阅函数（对齐 @wailsio/runtime dist 导出）。
  return Events.On(name, handler) as Unsubscribe;
}

/** 应用启动时调用一次（App.vue onMounted，Pinia 已就绪）。 */
export function initEngineEvents(): Unsubscribe {
  const capture = useCaptureStore();

  const offState = subscribe('engine:state', (...data: unknown[]) => {
    const ev = data[0] as EngineStateEvent | undefined;
    if (ev) capture.onEngineState(ev);
  });

  const offHttp = subscribe('http:record', (...data: unknown[]) => {
    const rec = data[0] as HttpRecord | undefined;
    if (rec) capture.onHttpRecord(rec);
  });

  const offNic = subscribe('nic:packet', (...data: unknown[]) => {
    const pkt = data[0] as NicPacket | undefined;
    if (pkt) capture.onNicPacket(pkt);
  });

  return () => {
    offState();
    offHttp();
    offNic();
  };
}
