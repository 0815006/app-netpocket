<script setup lang="ts">
// FilterBar.vue —— 工作台过滤栏（FR-2-1~2-9）。
// HTTP 视图：方向 / 协议 / 状态档位 / IP 前缀 / 关键字 / 预设；NIC 视图：BPF 表达式 + 443/DNS 快捷按钮。
import { ref } from 'vue';
import type { CaptureViewMode } from '../../types/capture';
import { HTTP_PROTOCOLS, STATUS_CLASSES, type HttpFilters, type StatusClass } from '../../utils/captureFilters';

const props = defineProps<{
  viewMode: CaptureViewMode;
  httpFilters: HttpFilters;
  bpfExpr: string;
  direction: 'all' | 'outbound' | 'inbound';
  ipPrefix: string;
  keyword: string;
}>();

const emit = defineEmits<{
  (e: 'update:httpFilters', v: HttpFilters): void;
  (e: 'update:bpfExpr', v: string): void;
  (e: 'update:direction', v: 'all' | 'outbound' | 'inbound'): void;
  (e: 'update:ipPrefix', v: string): void;
  (e: 'update:keyword', v: string): void;
  (e: 'reset'): void;
}>();

const searchInput = ref<HTMLInputElement | null>(null);

function focusSearch(): void {
  searchInput.value?.focus();
}

defineExpose({ focusSearch });

function patchHttp(patch: Partial<HttpFilters>): void {
  emit('update:httpFilters', { ...props.httpFilters, ...patch });
}

function setPreset(p: '' | 'json' | 'slow' | 'error'): void {
  patchHttp({ preset: props.httpFilters.preset === p ? '' : p });
}

const inputCls =
  'h-7 px-2 rounded border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 text-xs text-slate-700 dark:text-slate-200 focus:outline-none focus:ring-1 focus:ring-sky-500';
const btnCls =
  'h-7 px-2 rounded border text-xs transition-colors';
const btnIdle = 'border-slate-200 dark:border-slate-700 text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800';
const btnActive = 'border-sky-500 bg-sky-50 dark:bg-sky-950/40 text-sky-700 dark:text-sky-300';
</script>

<template>
  <div class="shrink-0 flex items-center gap-2 flex-wrap px-3 py-2 border-b border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900">
    <!-- 方向 -->
    <select
      :class="inputCls"
      :value="direction"
      @change="emit('update:direction', ($event.target as HTMLSelectElement).value as 'all' | 'outbound' | 'inbound')"
      aria-label="方向过滤"
    >
      <option value="all">全部方向</option>
      <option value="outbound">出站 →</option>
      <option value="inbound">入站 ←</option>
    </select>

    <!-- IP 前缀 -->
    <input
      :class="[inputCls, 'w-28']"
      :value="ipPrefix"
      placeholder="IP 前缀"
      @input="emit('update:ipPrefix', ($event.target as HTMLInputElement).value)"
    />

    <!-- 关键字搜索（Ctrl+K 聚焦） -->
    <input
      ref="searchInput"
      :class="[inputCls, 'flex-1 min-w-40']"
      :value="keyword"
      placeholder="搜索 host / path / 状态码…（Ctrl+K）"
      @input="emit('update:keyword', ($event.target as HTMLInputElement).value)"
    />

    <template v-if="viewMode === 'http'">
      <!-- 协议 -->
      <select
        :class="inputCls"
        :value="httpFilters.protocol"
        @change="patchHttp({ protocol: ($event.target as HTMLSelectElement).value })"
        aria-label="协议过滤"
      >
        <option value="">全部协议</option>
        <option v-for="p in HTTP_PROTOCOLS" :key="p" :value="p">{{ p }}</option>
      </select>

      <!-- 状态档位 -->
      <select
        :class="inputCls"
        :value="httpFilters.statusClass"
        @change="patchHttp({ statusClass: ($event.target as HTMLSelectElement).value as StatusClass | '' })"
        aria-label="状态过滤"
      >
        <option v-for="s in STATUS_CLASSES" :key="s.value" :value="s.value">{{ s.label }}</option>
      </select>

      <!-- 预设 -->
      <button :class="[btnCls, httpFilters.preset === 'json' ? btnActive : btnIdle]" @click="setPreset('json')">JSON</button>
      <button :class="[btnCls, httpFilters.preset === 'slow' ? btnActive : btnIdle]" @click="setPreset('slow')">慢请求 >100ms</button>
      <button :class="[btnCls, httpFilters.preset === 'error' ? btnActive : btnIdle]" @click="setPreset('error')">错误</button>
    </template>

    <template v-else>
      <!-- BPF 二次过滤 -->
      <input
        :class="[inputCls, 'w-44 font-mono']"
        :value="bpfExpr"
        placeholder="BPF：tcp port 443"
        @input="emit('update:bpfExpr', ($event.target as HTMLInputElement).value)"
      />
      <button :class="[btnCls, bpfExpr === 'port 443' ? btnActive : btnIdle]" @click="emit('update:bpfExpr', bpfExpr === 'port 443' ? '' : 'port 443')">443</button>
      <button :class="[btnCls, bpfExpr === 'dns' ? btnActive : btnIdle]" @click="emit('update:bpfExpr', bpfExpr === 'dns' ? '' : 'dns')">DNS</button>
    </template>

    <!-- 重置 -->
    <button :class="[btnCls, btnIdle]" title="重置全部过滤条件" @click="emit('reset')">重置</button>
  </div>
</template>
