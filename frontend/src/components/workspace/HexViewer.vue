<script setup lang="ts">
/**
 * HexViewer —— 网卡原始字节 Hex + ASCII 视图（供 NicDetailInspector 联动高亮）。
 * 高亮区间由 selectedStart/selectedEnd 控制（协议树选中节点驱动）。
 */
import { computed } from 'vue';

const props = defineProps<{
  bytes: number[];
  selectedStart?: number;
  selectedEnd?: number;
}>();

const emit = defineEmits<{
  (e: 'hover', offset: number | null): void;
}>();

const rows = computed(() => {
  const out: Array<{ offset: number; bytes: Array<{ value: number; idx: number }> }> = [];
  for (let i = 0; i < props.bytes.length; i += 16) {
    out.push({
      offset: i,
      bytes: Array.from({ length: 16 }, (_, k) => ({ value: props.bytes[i + k] ?? -1, idx: i + k })),
    });
  }
  return out;
});

function inRange(idx: number): boolean {
  if (props.selectedStart === undefined || props.selectedEnd === undefined) return false;
  return idx >= props.selectedStart && idx < props.selectedEnd;
}

function hexOf(v: number): string {
  return v < 0 ? '  ' : v.toString(16).padStart(2, '0');
}

function asciiOf(v: number): string {
  return v < 0 ? ' ' : v >= 32 && v <= 126 ? String.fromCharCode(v) : '.';
}
</script>

<template>
  <div class="min-h-0 flex-1 overflow-auto bg-slate-950 p-2 font-mono text-[11px] leading-relaxed text-slate-200">
    <div v-for="row in rows" :key="row.offset" class="flex gap-3 whitespace-pre">
      <span class="text-slate-500">{{ row.offset.toString(16).padStart(8, '0') }}</span>
      <span>
        <span
          v-for="(b, i) in row.bytes"
          :key="i"
          class="inline-block w-6 cursor-default"
          :class="{
            'mr-3': i === 7,
            'bg-sky-600 text-white': inRange(b.idx),
            'text-slate-700 dark:text-slate-600': b.value < 0,
          }"
          @mouseenter="emit('hover', b.value >= 0 ? b.idx : null)"
          @mouseleave="emit('hover', null)"
        >
          {{ hexOf(b.value) }}
        </span>
      </span>
      <span>
        <span
          v-for="(b, i) in row.bytes"
          :key="'a' + i"
          class="inline-block w-3 cursor-default"
          :class="inRange(b.idx) ? 'bg-sky-600 text-white' : 'text-slate-400'"
          @mouseenter="emit('hover', b.value >= 0 ? b.idx : null)"
          @mouseleave="emit('hover', null)"
        >
          {{ asciiOf(b.value) }}
        </span>
      </span>
    </div>
  </div>
</template>
