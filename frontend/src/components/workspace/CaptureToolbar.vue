<script setup lang="ts">
// CaptureToolbar.vue —— 工作台顶部工具栏（FR-1-1~1-8）。
// 引擎启停 / 系统代理开关 / 暂停恢复 / 结束录制 / 清空 / 导出 / 视图切换 / 会话上下文。
import { computed, ref } from 'vue';
import { useCaptureStore } from '../../stores/capture';
import { useSessionStore } from '../../stores/session';
import { useToastStore } from '../../stores/toast';
import { setSystemProxy } from '../../services/envService';
import type { CaptureViewMode } from '../../types/capture';

defineProps<{
  viewMode: CaptureViewMode;
  /** 当前过滤后的记录数（导出范围提示用） */
  filteredCount: number;
}>();

const emit = defineEmits<{
  (e: 'update:viewMode', v: CaptureViewMode): void;
  (e: 'export', kind: 'har' | 'json' | 'pcapng'): void;
  (e: 'clear'): void;
}>();

const capture = useCaptureStore();
const session = useSessionStore();
const toast = useToastStore();

const exportMenuOpen = ref(false);
const anyRunning = computed(() => capture.httpRunning || capture.nicRunning);

const listenAddr = computed(() => {
  const cfg = capture.proxyConfig;
  return cfg ? `${cfg.listenHost}:${cfg.listenPort}` : '…';
});

const sessionLabel = computed(() => {
  if (!session.activeSession) return '未开始录制';
  const prefix = anyRunning.value ? '' : '离线回放 · ';
  return `${prefix}${session.activeSession.title}`;
});

async function toggleSystemProxy(): Promise<void> {
  const cfg = capture.proxyConfig;
  if (!cfg) return;
  try {
    await setSystemProxy(!cfg.systemProxyEnabled, cfg.listenHost, cfg.listenPort);
    await capture.saveProxyConfig({ ...cfg, systemProxyEnabled: !cfg.systemProxyEnabled });
    toast.show('success', cfg.systemProxyEnabled ? '已关闭系统代理' : '已开启系统代理');
  } catch (err) {
    toast.show('error', err instanceof Error ? err.message : '系统代理设置失败');
  }
}

async function endRecording(): Promise<void> {
  await capture.endRecording();
  await session.refresh();
}

function pickExport(kind: 'har' | 'json' | 'pcapng'): void {
  exportMenuOpen.value = false;
  emit('export', kind);
}

const btnBase = 'h-8 px-3 rounded text-xs font-medium transition-colors disabled:opacity-40 disabled:cursor-not-allowed';
const btnIdle = 'border border-slate-200 dark:border-slate-700 text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800';
</script>

<template>
  <div class="shrink-0 flex items-center gap-2 flex-wrap px-3 py-2 border-b border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900">
    <!-- HTTP 引擎 -->
    <button
      :class="[btnBase, capture.httpRunning ? 'bg-emerald-600 text-white hover:bg-emerald-500' : btnIdle]"
      :disabled="capture.engineBusy"
      @click="capture.toggleHttpEngine()"
    >
      {{ capture.httpRunning ? `■ HTTP 代理 ${listenAddr}` : '▶ 启动 HTTP 代理' }}
    </button>

    <!-- NIC 引擎 -->
    <button
      :class="[btnBase, capture.nicRunning ? 'bg-violet-600 text-white hover:bg-violet-500' : btnIdle]"
      :disabled="capture.engineBusy"
      @click="capture.toggleNicEngine()"
    >
      {{ capture.nicRunning ? '■ 停止网卡抓包' : '▶ 启动网卡抓包' }}
    </button>

    <!-- 系统代理 -->
    <button
      :class="[btnBase, capture.proxyConfig?.systemProxyEnabled ? 'bg-sky-600 text-white hover:bg-sky-500' : btnIdle]"
      @click="toggleSystemProxy"
    >
      系统代理 {{ capture.proxyConfig?.systemProxyEnabled ? 'ON' : 'OFF' }}
    </button>

    <!-- 暂停 / 恢复 -->
    <button
      :class="[btnBase, capture.paused ? 'bg-amber-500 text-white hover:bg-amber-400' : btnIdle]"
      :disabled="!anyRunning"
      @click="capture.togglePause()"
      :title="capture.paused ? `已丢弃 ${capture.droppedCount} 条` : '暂停采集（Space）'"
    >
      {{ capture.paused ? `▶ 恢复（丢 ${capture.droppedCount}）` : '⏸ 暂停' }}
    </button>

    <!-- 结束录制（任一引擎运行时红色高亮，FR-1-7） -->
    <button
      v-if="anyRunning"
      :class="[btnBase, 'bg-rose-600 text-white hover:bg-rose-500']"
      @click="endRecording"
    >
      ● 结束录制
    </button>

    <div class="flex-1" />

    <!-- 视图切换（1/2 快捷键） -->
    <div class="flex rounded border border-slate-200 dark:border-slate-700 overflow-hidden text-xs">
      <button
        :class="['h-8 px-3', viewMode === 'http' ? 'bg-sky-600 text-white' : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800']"
        @click="emit('update:viewMode', 'http')"
      >HTTP {{ capture.httpRecords.length }}</button>
      <button
        :class="['h-8 px-3', viewMode === 'nic' ? 'bg-sky-600 text-white' : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800']"
        @click="emit('update:viewMode', 'nic')"
      >网卡 {{ capture.nicPackets.length }}</button>
    </div>

    <!-- 自动跟随 -->
    <label class="flex items-center gap-1 text-xs text-slate-500 dark:text-slate-400 cursor-pointer select-none">
      <input type="checkbox" :checked="capture.autoFollow" @change="capture.autoFollow = ($event.target as HTMLInputElement).checked" />
      跟随最新
    </label>

    <!-- 导出（当前过滤范围） -->
    <div class="relative">
      <button :class="[btnBase, btnIdle]" @click="exportMenuOpen = !exportMenuOpen">
        导出（{{ filteredCount }}）▾
      </button>
      <div
        v-if="exportMenuOpen"
        class="absolute right-0 top-9 z-20 w-40 rounded border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 shadow-lg py-1 text-xs"
      >
        <button class="w-full text-left px-3 py-1.5 hover:bg-slate-100 dark:hover:bg-slate-800" @click="pickExport('har')">HAR 1.2（HTTP）</button>
        <button class="w-full text-left px-3 py-1.5 hover:bg-slate-100 dark:hover:bg-slate-800" @click="pickExport('json')">结构化 JSON</button>
        <button class="w-full text-left px-3 py-1.5 hover:bg-slate-100 dark:hover:bg-slate-800" @click="pickExport('pcapng')">pcapng（网卡）</button>
      </div>
    </div>

    <!-- 清空 -->
    <button :class="[btnBase, btnIdle]" title="清空当前列表（Delete）" @click="emit('clear')">清空</button>

    <!-- 会话上下文（FR-1-8） -->
    <span class="text-xs text-slate-400 dark:text-slate-500 max-w-48 truncate" :title="sessionLabel">{{ sessionLabel }}</span>
  </div>
</template>
