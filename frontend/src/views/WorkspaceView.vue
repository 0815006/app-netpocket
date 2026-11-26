<script setup lang="ts">
// WorkspaceView.vue —— 抓包工作台（FR-1~FR-6：工具栏 / 过滤栏 / 虚拟滚动列表 / 详情抽屉）。
// 视图层只与 Pinia Store 交互；绑定调用经 services/ 封装。
import { computed, onMounted, ref, watch } from 'vue';
import { useCaptureStore } from '../stores/capture';
import { useSessionStore } from '../stores/session';
import { useToastStore } from '../stores/toast';
import { exportSession } from '../services/sessionService';
import CaptureToolbar from '../components/workspace/CaptureToolbar.vue';
import FilterBar from '../components/workspace/FilterBar.vue';
import VirtualRecordList from '../components/workspace/VirtualRecordList.vue';
import HttpDetailInspector from '../components/workspace/HttpDetailInspector.vue';
import NicDetailInspector from '../components/workspace/NicDetailInspector.vue';
import type { CaptureViewMode, HttpRecord, NicPacket } from '../types/capture';
import {
  filterHttpRecords,
  filterNicPackets,
  formatBytes,
  formatDuration,
  statusBadgeClass,
  statusClassOf,
  type HttpFilters,
} from '../utils/captureFilters';

const capture = useCaptureStore();
const session = useSessionStore();
const toast = useToastStore();

const viewMode = ref<CaptureViewMode>('http');
const filterBarRef = ref<InstanceType<typeof FilterBar> | null>(null);
const listRef = ref<InstanceType<typeof VirtualRecordList> | null>(null);

// —— 过滤条件 ——
const httpFilters = ref<HttpFilters>({
  direction: 'all',
  protocol: '',
  statusClass: '',
  ipPrefix: '',
  keyword: '',
  preset: '',
});
const bpfExpr = ref('');
const direction = ref<'all' | 'outbound' | 'inbound'>('all');
const ipPrefix = ref('');
const keyword = ref('');

const rowHeight = computed(() => (toast.density === 'compact' ? 32 : 40));

const filteredHttp = computed(() => filterHttpRecords(capture.httpRecords, httpFilters.value));
const filteredNic = computed(() =>
  filterNicPackets(capture.nicPackets, bpfExpr.value, direction.value, ipPrefix.value, keyword.value),
);

// —— 详情抽屉 ——
const drawerOpen = ref(false);
const drawerWidth = ref(520);
const selectedHttp = ref<HttpRecord | null>(null);
const selectedNic = ref<NicPacket | null>(null);

// —— 会话加载 / 离线回放 ——
onMounted(async () => {
  await capture.loadConfigs();
  await session.refresh();
  if (session.activeSessionId) await capture.loadSessionRecords(session.activeSessionId);
});

watch(
  () => session.activeSessionId,
  (sid) => {
    if (sid) {
      capture.clearRecords();
      void capture.loadSessionRecords(sid);
    }
  },
);

async function openHttp(record: HttpRecord): Promise<void> {
  selectedHttp.value = record;
  drawerOpen.value = true;
  if (capture.autoFollow) capture.autoFollow = false; // 手动查看后锁定跟随
}

async function openNic(packet: NicPacket): Promise<void> {
  selectedNic.value = packet;
  drawerOpen.value = true;
  if (capture.autoFollow) capture.autoFollow = false;
}

async function onHttpRowClick(index: number): Promise<void> {
  const rec = filteredHttp.value[index];
  if (!rec) return;
  const full = await capture.fetchHttpDetail(rec.id);
  await openHttp(full ?? rec);
}

async function onNicRowClick(index: number): Promise<void> {
  const pkt = filteredNic.value[index];
  if (!pkt) return;
  const full = await capture.fetchNicDetail(pkt.id);
  await openNic(full ?? pkt);
}

function resetFilters(): void {
  httpFilters.value = { direction: 'all', protocol: '', statusClass: '', ipPrefix: '', keyword: '', preset: '' };
  bpfExpr.value = '';
  direction.value = 'all';
  ipPrefix.value = '';
  keyword.value = '';
}

function clearList(): void {
  capture.clearRecords();
  drawerOpen.value = false;
  selectedHttp.value = null;
  selectedNic.value = null;
}

async function onExport(kind: 'har' | 'json' | 'pcapng'): Promise<void> {
  const sid = capture.activeSessionId;
  if (!sid) {
    toast.show('warning', '当前没有活跃会话，请先开始录制');
    return;
  }
  const ids =
    viewMode.value === 'http'
      ? filteredHttp.value.map((r) => r.id)
      : filteredNic.value.map((p) => p.id);
  try {
    const summary = await exportSession(sid, kind, ids);
    toast.show('success', `已导出 ${summary.count} 条 → ${summary.path}`);
  } catch (err) {
    toast.show('error', err instanceof Error ? err.message : '导出失败');
  }
}

// —— 抽屉拖宽（420px ~ 视口 80%） ——
let dragging = false;
let dragStartX = 0;
let dragStartW = 0;

function startDrag(ev: MouseEvent): void {
  dragging = true;
  dragStartX = ev.clientX;
  dragStartW = drawerWidth.value;
  window.addEventListener('mousemove', onDrag);
  window.addEventListener('mouseup', endDrag);
}

function onDrag(ev: MouseEvent): void {
  if (!dragging) return;
  const maxW = Math.round(window.innerWidth * 0.8);
  drawerWidth.value = Math.min(maxW, Math.max(420, dragStartW - (ev.clientX - dragStartX)));
}

function endDrag(): void {
  dragging = false;
  window.removeEventListener('mousemove', onDrag);
  window.removeEventListener('mouseup', endDrag);
}

function closeDrawer(): void {
  drawerOpen.value = false;
  selectedHttp.value = null;
  selectedNic.value = null;
}

function focusSearch(): void {
  filterBarRef.value?.focusSearch();
}

function setViewMode(m: CaptureViewMode): void {
  viewMode.value = m;
  closeDrawer();
}

function togglePause(): void {
  void capture.togglePause();
}

function methodBadgeClass(method: string): string {
  if (method === 'GET') return 'bg-emerald-100 dark:bg-emerald-950/50 text-emerald-700 dark:text-emerald-300';
  if (method === 'POST') return 'bg-amber-100 dark:bg-amber-950/50 text-amber-700 dark:text-amber-300';
  if (method === 'DELETE' || method === 'CONNECT') return 'bg-rose-100 dark:bg-rose-950/50 text-rose-700 dark:text-rose-300';
  return 'bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300';
}

function shortTime(ts: string): string {
  const d = new Date(ts);
  return Number.isNaN(d.getTime()) ? ts.slice(11, 23) : `${d.toTimeString().slice(0, 8)}.${String(d.getMilliseconds()).padStart(3, '0')}`;
}

defineExpose({ focusSearch, closeDrawer, setViewMode, togglePause });
</script>

<template>
  <div class="h-full flex flex-col min-h-0 bg-slate-50 dark:bg-slate-950">
    <CaptureToolbar
      :view-mode="viewMode"
      :filtered-count="viewMode === 'http' ? filteredHttp.length : filteredNic.length"
      @update:view-mode="setViewMode"
      @export="onExport"
      @clear="clearList"
    />

    <FilterBar
      ref="filterBarRef"
      :view-mode="viewMode"
      :http-filters="httpFilters"
      :bpf-expr="bpfExpr"
      :direction="direction"
      :ip-prefix="ipPrefix"
      :keyword="keyword"
      @update:http-filters="httpFilters = $event"
      @update:bpf-expr="bpfExpr = $event"
      @update:direction="direction = $event"
      @update:ip-prefix="ipPrefix = $event"
      @update:keyword="keyword = $event"
      @reset="resetFilters"
    />

    <div class="flex flex-1 min-h-0">
      <div class="flex-1 min-w-0">
        <VirtualRecordList
          v-if="viewMode === 'http'"
          ref="listRef"
          :count="filteredHttp.length"
          :row-height="rowHeight"
          :auto-follow="capture.autoFollow"
          empty-text="没有匹配的 HTTP 记录。启动 HTTP 代理，或在「会话存储」中离线回放历史会话。"
          @row-click="onHttpRowClick"
        >
          <template #header>
            <div class="flex px-2 h-8 items-center gap-2 font-medium whitespace-nowrap" style="width: 1200px">
              <span class="w-12">#</span><span class="w-24">时间</span><span class="w-12">方法</span>
              <span class="w-12">协议</span><span class="flex-1 min-w-0">主机 / 路径</span>
              <span class="w-12">状态</span><span class="w-20">大小</span><span class="w-16">耗时</span>
            </div>
          </template>
          <template #row="{ index }">
            <div class="flex h-full items-center gap-2 px-2 whitespace-nowrap" style="width: 1200px">
              <span class="w-12 text-slate-400 font-mono">{{ capture.httpRecords.indexOf(filteredHttp[index]!) }}</span>
              <span class="w-24 font-mono text-slate-500">{{ shortTime(filteredHttp[index]!.timestamp) }}</span>
              <span class="w-12"><span :class="['px-1.5 py-0.5 rounded', methodBadgeClass(filteredHttp[index]!.method)]">{{ filteredHttp[index]!.method }}</span></span>
              <span class="w-12 text-slate-500">{{ filteredHttp[index]!.protocol }}</span>
              <span class="flex-1 min-w-0 truncate text-slate-700 dark:text-slate-200" :title="filteredHttp[index]!.url">{{ filteredHttp[index]!.host }}{{ filteredHttp[index]!.path }}</span>
              <span class="w-12"><span :class="['px-1.5 py-0.5 rounded font-mono', statusBadgeClass(statusClassOf(filteredHttp[index]!.statusCode))]">{{ filteredHttp[index]!.statusCode }}</span></span>
              <span class="w-20 font-mono text-slate-500">{{ formatBytes(filteredHttp[index]!.requestSizeBytes) }} → {{ formatBytes(filteredHttp[index]!.responseSizeBytes) }}</span>
              <span class="w-16 font-mono text-slate-500">{{ formatDuration(filteredHttp[index]!.durationMs) }}</span>
            </div>
          </template>
        </VirtualRecordList>

        <VirtualRecordList
          v-else
          :count="filteredNic.length"
          :row-height="rowHeight"
          :auto-follow="capture.autoFollow"
          empty-text="没有匹配的网卡报文。启动网卡抓包，或在「会话存储」中离线回放历史会话。"
          @row-click="onNicRowClick"
        >
          <template #header>
            <div class="flex px-2 h-8 items-center gap-2 font-medium whitespace-nowrap" style="width: 1200px">
              <span class="w-12">#</span><span class="w-24">时间</span><span class="w-10">方向</span>
              <span class="flex-1 min-w-0">源</span><span class="flex-1 min-w-0">目标</span>
              <span class="w-14">协议</span><span class="w-16">长度</span><span class="flex-1 min-w-0">信息</span>
            </div>
          </template>
          <template #row="{ index }">
            <div class="flex h-full items-center gap-2 px-2 whitespace-nowrap" style="width: 1200px">
              <span class="w-12 text-slate-400 font-mono">{{ capture.nicPackets.indexOf(filteredNic[index]!) }}</span>
              <span class="w-24 font-mono text-slate-500">{{ shortTime(filteredNic[index]!.timestamp) }}</span>
              <span class="w-10 text-slate-500">{{ filteredNic[index]!.direction === 'outbound' ? '→' : '←' }}</span>
              <span class="flex-1 min-w-0 truncate font-mono text-slate-600 dark:text-slate-300">{{ filteredNic[index]!.srcIp }}:{{ filteredNic[index]!.srcPort ?? '-' }}</span>
              <span class="flex-1 min-w-0 truncate font-mono text-slate-600 dark:text-slate-300">{{ filteredNic[index]!.dstIp }}:{{ filteredNic[index]!.dstPort ?? '-' }}</span>
              <span class="w-14 text-slate-500">{{ filteredNic[index]!.protocol }}</span>
              <span class="w-16 font-mono text-slate-500">{{ formatBytes(filteredNic[index]!.length) }}</span>
              <span class="flex-1 min-w-0 truncate text-slate-400" :title="filteredNic[index]!.info">{{ filteredNic[index]!.info }}</span>
            </div>
          </template>
        </VirtualRecordList>
      </div>

      <aside
        v-if="drawerOpen"
        :style="{ width: `${drawerWidth}px` }"
        class="shrink-0 border-l border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 flex flex-col"
      >
        <div class="shrink-0 h-7 cursor-col-resize flex items-center justify-center group" @mousedown="startDrag">
          <div class="w-8 h-0.5 bg-slate-300 dark:bg-slate-700 group-hover:bg-sky-500" />
        </div>
        <HttpDetailInspector v-if="viewMode === 'http'" :record="selectedHttp" />
        <NicDetailInspector v-else :packet="selectedNic" />
      </aside>
    </div>
  </div>
</template>
