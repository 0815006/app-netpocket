<script setup lang="ts">
// VirtualRecordList.vue —— 高密度抓包列表的虚拟滚动容器（FR-3-2）。
// 仅渲染可视窗口 ± overscan 行；表头 sticky；autoFollow 时自动滚到最新行。
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';

const props = withDefaults(
  defineProps<{
    /** 总行数 */
    count: number;
    /** 单行高度（px），由密度偏好决定 */
    rowHeight: number;
    /** 是否自动跟随最新记录 */
    autoFollow?: boolean;
    /** 选中行下标（高亮） */
    selectedIndex?: number | null;
    /** 空态提示文案 */
    emptyText?: string;
  }>(),
  { autoFollow: false, selectedIndex: null, emptyText: '暂无数据' },
);

const emit = defineEmits<{
  (e: 'row-click', index: number): void;
}>();

const scroller = ref<HTMLDivElement | null>(null);
const scrollTop = ref(0);
const viewportH = ref(480);
const OVERSCAN = 8;

let resizeObs: ResizeObserver | null = null;

onMounted(() => {
  const el = scroller.value;
  if (!el) return;
  viewportH.value = el.clientHeight;
  resizeObs = new ResizeObserver(() => {
    viewportH.value = el.clientHeight;
  });
  resizeObs.observe(el);
});

onBeforeUnmount(() => {
  resizeObs?.disconnect();
  resizeObs = null;
});

function onScroll(): void {
  const el = scroller.value;
  if (el) scrollTop.value = el.scrollTop;
}

const totalHeight = computed(() => props.count * props.rowHeight);

const startIdx = computed(() => Math.max(0, Math.floor(scrollTop.value / props.rowHeight) - OVERSCAN));
const endIdx = computed(() =>
  Math.min(props.count, Math.ceil((scrollTop.value + viewportH.value) / props.rowHeight) + OVERSCAN),
);

/** 可视窗口内的行下标数组。 */
const visibleRows = computed<number[]>(() => {
  const rows: number[] = [];
  for (let i = startIdx.value; i < endIdx.value; i++) rows.push(i);
  return rows;
});

const offsetY = computed(() => startIdx.value * props.rowHeight);

// autoFollow：新记录到达时滚到底部（用户手动上滚后由父层关闭 autoFollow）。
watch(
  () => [props.count, props.autoFollow] as const,
  async ([, follow]) => {
    if (!follow) return;
    await nextTick();
    const el = scroller.value;
    if (el) el.scrollTop = el.scrollHeight;
  },
);

defineExpose({
  scrollToBottom(): void {
    const el = scroller.value;
    if (el) el.scrollTop = el.scrollHeight;
  },
});
</script>

<template>
  <div class="flex flex-col h-full min-h-0">
    <!-- sticky 表头插槽 -->
    <div class="shrink-0 border-b border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 text-slate-500 dark:text-slate-400 font-medium text-xs">
      <slot name="header" />
    </div>
    <div v-if="count === 0" class="flex-1 flex items-center justify-center text-xs text-slate-400 dark:text-slate-500 px-6 text-center">
      {{ emptyText }}
    </div>
    <div v-else ref="scroller" class="flex-1 min-h-0 overflow-y-auto relative" @scroll.passive="onScroll">
      <div :style="{ height: `${totalHeight}px`, position: 'relative' }">
        <div :style="{ transform: `translateY(${offsetY}px)` }">
          <div
            v-for="idx in visibleRows"
            :key="idx"
            :class="[
              'cursor-pointer border-b border-slate-100 dark:border-slate-800/70 text-xs',
              idx === selectedIndex
                ? 'bg-sky-50 dark:bg-sky-950/40'
                : 'hover:bg-slate-50 dark:hover:bg-slate-900',
            ]"
            :style="{ height: `${rowHeight}px` }"
            @click="emit('row-click', idx)"
          >
            <slot name="row" :index="idx" />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
