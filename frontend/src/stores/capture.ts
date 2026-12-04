/**
 * capture store —— 抓包工作区状态：引擎状态、轻量索引列表、暂停计数、自动跟随。
 * 记录增量经 services/events.ts 推送进入；正文一律详情时按 id 拉取（内存纪律）。
 */
import { defineStore } from 'pinia';
import { ref, computed } from 'vue';
import type { ActiveSessionEvent, EngineStateEvent, HttpRecord, NicPacket, ProxyConfig, NicConfig } from '../types/capture';
import * as captureService from '../services/captureService';
import * as sessionService from '../services/sessionService';
import { isBindError } from '../services/bridge';
import { useToastStore } from './toast';

export const useCaptureStore = defineStore('capture', () => {
  // ---- 引擎状态 ----
  const httpRunning = ref(false);
  const nicRunning = ref(false);
  const paused = ref(false);
  const droppedCount = ref(0);
  const engineBusy = ref(false);

  // ---- 轻量索引列表（禁止放入正文） ----
  const httpRecords = ref<HttpRecord[]>([]);
  const nicPackets = ref<NicPacket[]>([]);

  // ---- 当前会话（记录归属） ----
  const activeSessionId = ref('');
  const autoFollow = ref(true);

  // ---- 配置缓存 ----
  const proxyConfig = ref<ProxyConfig | null>(null);
  const nicConfig = ref<NicConfig | null>(null);
  const configLoaded = ref(false);

  const recordCount = computed(() => httpRecords.value.length + nicPackets.value.length);

  function toastErr(err: unknown, fallback: string) {
    const toast = useToastStore();
    if (isBindError(err)) toast.show('error', `${fallback}：${err.message}`);
    else toast.show('error', fallback);
  }

  // ---- 引擎控制 ----
  async function toggleHttpEngine() {
    if (engineBusy.value) return;
    engineBusy.value = true;
    try {
      if (httpRunning.value) {
        await captureService.stopHttpEngine();
      } else {
        if (!proxyConfig.value) await loadConfigs();
        await captureService.startHttpEngine(proxyConfig.value!);
      }
    } catch (err) {
      toastErr(err, httpRunning.value ? '停止 HTTP 代理失败' : '启动 HTTP 代理失败');
    } finally {
      engineBusy.value = false;
    }
  }

  async function toggleNicEngine() {
    if (engineBusy.value) return;
    engineBusy.value = true;
    try {
      if (nicRunning.value) {
        await captureService.stopNicEngine();
      } else {
        if (!nicConfig.value) await loadConfigs();
        await captureService.startNicEngine(nicConfig.value!);
      }
    } catch (err) {
      toastErr(err, nicRunning.value ? '停止网卡抓包失败' : '启动网卡抓包失败（缺驱动或权限？）');
    } finally {
      engineBusy.value = false;
    }
  }

  async function togglePause() {
    try {
      if (paused.value) {
        const dropped = await captureService.resumeCapture();
        droppedCount.value = dropped;
        paused.value = false;
        if (dropped > 0) useToastStore().show('warning', `已恢复采集；暂停期间丢弃 ${dropped} 条记录`);
      } else {
        await captureService.pauseCapture();
        paused.value = true;
      }
    } catch (err) {
      toastErr(err, '切换采集暂停状态失败');
    }
  }

  // ---- 配置 ----
  async function loadConfigs() {
    const [proxy, nic] = await Promise.all([captureService.getProxyConfig(), captureService.getNicConfig()]);
    proxyConfig.value = proxy;
    nicConfig.value = nic;
    configLoaded.value = true;
  }

  async function saveProxyConfig(cfg: ProxyConfig) {
    await captureService.saveProxyConfig(cfg);
    proxyConfig.value = cfg;
    useToastStore().show('success', '代理配置已保存');
  }

  async function saveNicConfig(cfg: NicConfig) {
    await captureService.saveNicConfig(cfg);
    nicConfig.value = cfg;
    useToastStore().show('success', '网卡抓包配置已保存');
  }

  // ---- 会话内记录加载（列表只取索引） ----
  async function loadSessionRecords(sessionId: string) {
    activeSessionId.value = sessionId;
    httpRecords.value = [];
    nicPackets.value = [];
    if (!sessionId) return;
    try {
      const [http, nic] = await Promise.all([
        captureService.loadHttpIndex(sessionId),
        sessionService.loadNicIndex(sessionId),
      ]);
      httpRecords.value = http;
      nicPackets.value = nic;
    } catch (err) {
      toastErr(err, '加载会话索引失败');
    }
  }

  async function fetchHttpDetail(recordId: string): Promise<HttpRecord | null> {
    try {
      return await captureService.getHttpDetail(activeSessionId.value, recordId);
    } catch (err) {
      toastErr(err, '读取 HTTP 详情失败');
      return null;
    }
  }

  async function fetchNicDetail(packetId: string): Promise<NicPacket | null> {
    try {
      return await captureService.getNicPacketDetail(activeSessionId.value, packetId);
    } catch (err) {
      toastErr(err, '读取网卡包详情失败');
      return null;
    }
  }

  function clearRecords() {
    httpRecords.value = [];
    nicPackets.value = [];
    droppedCount.value = 0;
  }

  // ---- 活跃会话 / 结束录制 ----
  async function syncActiveSession() {
    try {
      activeSessionId.value = await captureService.getActiveSessionId();
    } catch (err) {
      toastErr(err, '读取活跃会话失败');
    }
  }

  async function endRecording() {
    if (engineBusy.value) return;
    engineBusy.value = true;
    try {
      await captureService.endRecording();
      httpRecords.value = [];
      nicPackets.value = [];
      activeSessionId.value = '';
      httpRunning.value = false;
      nicRunning.value = false;
      paused.value = false;
      droppedCount.value = 0;
      useToastStore().show('success', '已结束录制并归档当前会话');
    } catch (err) {
      toastErr(err, '结束录制失败');
    } finally {
      engineBusy.value = false;
    }
  }

  // ---- Events 推送入口（仅 services/events.ts 调用） ----
  function onEngineState(ev: EngineStateEvent) {
    if (ev.engine === 'http') httpRunning.value = ev.running;
    if (ev.engine === 'nic') nicRunning.value = ev.running;
    if (ev.error) useToastStore().show('error', ev.error);
    if (ev.info) useToastStore().show('info', ev.info);
  }

  /**
   * Go 侧引擎启动时惰性建会话后推送的活跃会话。
   * 不同步则 fetchHttpDetail / onExport 会带空会话 ID，详情与导出必然失败。
   */
  function onActiveSession(ev: ActiveSessionEvent) {
    if (!ev.sessionId || ev.sessionId === activeSessionId.value) return;
    activeSessionId.value = ev.sessionId;
    // 新会话目录为空：清掉上一会话残留列表，避免记录混入。
    httpRecords.value = [];
    nicPackets.value = [];
    droppedCount.value = 0;
  }

  function onHttpRecord(rec: HttpRecord) {
    // 暂停期间 Go 侧已丢弃且不推送（finalize 提前 return），此处只负责入列。
    // 自动跟随由 VirtualRecordList 监听 count 变化滚动到底部。
    httpRecords.value.push(rec);
  }

  function onNicPacket(pkt: NicPacket) {
    nicPackets.value.push(pkt);
  }

  return {
    httpRunning,
    nicRunning,
    paused,
    droppedCount,
    engineBusy,
    httpRecords,
    nicPackets,
    activeSessionId,
    autoFollow,
    proxyConfig,
    nicConfig,
    configLoaded,
    recordCount,
    toggleHttpEngine,
    toggleNicEngine,
    togglePause,
    loadConfigs,
    saveProxyConfig,
    saveNicConfig,
    loadSessionRecords,
    fetchHttpDetail,
    fetchNicDetail,
    clearRecords,
    syncActiveSession,
    endRecording,
    onEngineState,
    onHttpRecord,
    onNicPacket,
    onActiveSession,
  };
});
