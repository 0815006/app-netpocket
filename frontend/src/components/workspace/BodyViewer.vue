<script setup lang="ts">
/**
 * BodyViewer —— HTTP 请求/响应正文查看器：JSON 格式化 / 原始文本 / Hex Dump 三态切换。
 * 供 HttpDetailInspector 复用；不直接接触 Wails 绑定。
 */
import { computed, ref, watch } from 'vue';

const props = defineProps<{
  raw: string;
  gzipped?: boolean;
}>();

type BodyFormat = 'pretty' | 'raw' | 'hex';

const format = ref<BodyFormat>('pretty');

const isJson = computed(() => {
  const t = props.raw.trim();
  if (!t) return false;
  try {
    JSON.parse(t);
    return true;
  } catch {
    return false;
  }
});

const prettyJson = computed(() => {
  if (!isJson.value) return '';
  try {
    return JSON.stringify(JSON.parse(props.raw), null, 2);
  } catch {
    return props.raw;
  }
});

const hexRows = computed(() => {
  const bytes = new TextEncoder().encode(props.raw);
  const rows: Array<{ offset: string; hex: string[]; ascii: string }> = [];
  for (let i = 0; i < bytes.length; i += 16) {
    const chunk = bytes.slice(i, i + 16);
    const hex = Array.from(chunk, (b) => b.toString(16).padStart(2, '0'));
    const ascii = Array.from(chunk, (b) => (b >= 32 && b <= 126 ? String.fromCharCode(b) : '.')).join('');
    rows.push({
      offset: i.toString(16).padStart(8, '0'),
      hex: hex.concat(Array(16 - hex.length).fill('  ')),
      ascii,
    });
  }
  return rows;
});

const displayText = computed(() => {
  if (format.value === 'pretty') return isJson.value ? prettyJson.value : props.raw;
  return props.raw;
});

watch(() => props.raw, () => {
  if (!props.raw.trim()) format.value = 'pretty';
});

async function copyPayload() {
  try {
    await navigator.clipboard.writeText(props.raw);
  } catch {
    // 剪贴板失败时静默降级，不做额外副作用。
  }
}
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col">
    <div class="flex items-center gap-1 border-b border-slate-200 px-2 py-1.5 dark:border-slate-800">
      <span
        v-for="f in (['pretty', 'raw', 'hex'] as const)"
        :key="f"
        class="cursor-pointer rounded px-2 py-1 text-[11px]"
        :class="format === f ? 'bg-sky-600 text-white' : 'text-slate-500 hover:bg-slate-100 dark:text-slate-400 dark:hover:bg-slate-800'"
        @click="format = f"
      >
        {{ f === 'pretty' ? 'JSON' : f === 'raw' ? '原始' : 'Hex' }}
      </span>
      <button class="ml-auto text-[11px] text-sky-600 dark:text-sky-400" @click="copyPayload">复制载荷</button>
    </div>

    <div v-if="!props.raw" class="flex h-24 items-center justify-center text-[11px] text-slate-400">
      空载荷（无正文内容）
    </div>

    <pre
      v-else-if="format !== 'hex'"
      class="min-h-0 flex-1 overflow-auto whitespace-pre-wrap break-all p-2 font-mono text-[11px] leading-relaxed"
    >{{ displayText }}</pre>

    <div v-else class="min-h-0 flex-1 overflow-auto p-2 font-mono text-[11px] leading-relaxed">
      <div v-for="row in hexRows" :key="row.offset" class="flex gap-3 whitespace-pre">
        <span class="text-slate-400">{{ row.offset }}</span>
        <span class="text-slate-600 dark:text-slate-300">
          <span v-for="(h, i) in row.hex" :key="i" :class="i === 7 ? 'mr-2' : ''">{{ h }} </span>
        </span>
        <span class="text-slate-400">{{ row.ascii }}</span>
      </div>
    </div>

    <div v-if="props.gzipped" class="border-t border-slate-200 px-2 py-1 text-[10px] text-amber-500 dark:border-slate-800">
      内容经 Gzip 压缩标记（显示为解压后明文）
    </div>
  </div>
</template>
