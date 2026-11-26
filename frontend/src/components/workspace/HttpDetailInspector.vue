<script setup lang="ts">
/**
 * HttpDetailInspector —— HTTP 详情抽屉：概览 / 请求头与体 / 响应头与体 / WebSocket 帧 / 磁盘索引。
 * 正文经 BodyViewer 三态查看；cURL 复制与响应体导出为快捷操作。
 */
import { computed, ref, watch } from 'vue';
import type { HttpRecord } from '../../types/capture';
import BodyViewer from './BodyViewer.vue';

const props = defineProps<{
  record: HttpRecord | null;
}>();

type Tab = 'overview' | 'request' | 'response' | 'ws' | 'disk';
const activeTab = ref<Tab>('overview');

watch(
  () => props.record?.id,
  () => {
    activeTab.value = 'overview';
  },
);

const tabs = computed<Array<{ key: Tab; label: string; show: boolean }>>(() => {
  const r = props.record;
  const items: Array<{ key: Tab; label: string; show: boolean }> = [
    { key: 'overview', label: '概览', show: true },
    { key: 'request', label: '请求', show: true },
    { key: 'response', label: '响应', show: true },
    { key: 'ws', label: 'WS 帧', show: !!r?.wsFrames?.length },
    { key: 'disk', label: '磁盘索引', show: true },
  ];
  return items.filter((t) => t.show);
});

const statusColor = computed(() => {
  const c = props.record?.statusCode ?? 0;
  if (c >= 500) return 'text-rose-600 dark:text-rose-400';
  if (c >= 400) return 'text-amber-600 dark:text-amber-400';
  if (c >= 300) return 'text-sky-600 dark:text-sky-400';
  return 'text-emerald-600 dark:text-emerald-400';
});

const decryptState = computed(() => {
  const r = props.record;
  if (!r) return '';
  if (r.bypassed) return '命中绕过白名单 · TUNNEL 直通（不解密）';
  if (r.protocol === 'HTTPS' || r.protocol === 'WSS') return '本地 CA 已解密（明文）';
  return '明文 HTTP';
});

const reqHeaderEntries = computed(() =>
  Object.entries(props.record?.requestHeaders ?? {}),
);
const resHeaderEntries = computed(() =>
  Object.entries(props.record?.responseHeaders ?? {}),
);

function generateCurl(): string {
  const r = props.record;
  if (!r) return '';
  const lines = [`curl -X ${r.method} '${r.url}'`];
  for (const [k, v] of Object.entries(r.requestHeaders ?? {})) {
    if (k.toLowerCase() === 'content-length') continue;
    lines.push(`  -H '${k}: ${v}'`);
  }
  if (r.requestBody) lines.push(`  --data-raw '${r.requestBody.replace(/'/g, "'\\''")}'`);
  return lines.join(' \\\n');
}

async function copyCurl() {
  try {
    await navigator.clipboard.writeText(generateCurl());
  } catch {
    /* 剪贴板失败静默 */
  }
}

function exportResponseBody() {
  const r = props.record;
  if (!r?.responseBody) return;
  const ext = (r.contentType.includes('json') ? 'json' : 'txt');
  const blob = new Blob([r.responseBody], { type: r.contentType || 'text/plain' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = `response-${r.id}.${ext}`;
  a.click();
  URL.revokeObjectURL(url);
}
</script>

<template>
  <div v-if="record" class="flex min-h-0 flex-1 flex-col">
    <!-- 头部摘要 -->
    <div class="border-b border-slate-200 px-3 py-2.5 dark:border-slate-800">
      <div class="flex items-center gap-2 text-xs">
        <span class="font-bold">{{ record.method }}</span>
        <span class="font-bold" :class="statusColor">{{ record.statusCode || '-' }}</span>
        <span class="text-slate-500">{{ record.protocol }}</span>
        <span class="text-slate-400">{{ record.durationMs }}ms</span>
        <span v-if="record.gzipped" class="text-amber-500">Gzip</span>
      </div>
      <div class="mt-1 truncate font-mono text-[11px] text-slate-500 dark:text-slate-400">{{ record.url }}</div>
      <div class="mt-1.5 flex gap-2">
        <button class="rounded border border-slate-200 px-2 py-0.5 text-[11px] dark:border-slate-700" @click="copyCurl">
          复制 cURL
        </button>
        <button
          v-if="record.responseBody"
          class="rounded border border-slate-200 px-2 py-0.5 text-[11px] dark:border-slate-700"
          @click="exportResponseBody"
        >
          导出响应体
        </button>
      </div>
    </div>

    <!-- Tab 切换 -->
    <div class="flex border-b border-slate-200 dark:border-slate-800">
      <button
        v-for="t in tabs"
        :key="t.key"
        class="px-3 py-1.5 text-[11px]"
        :class="activeTab === t.key ? 'border-b-2 border-sky-500 text-sky-600 dark:text-sky-400' : 'text-slate-500 dark:text-slate-400'"
        @click="activeTab = t.key"
      >
        {{ t.label }}
      </button>
    </div>

    <!-- Tab 内容 -->
    <div class="min-h-0 flex-1 overflow-auto">
      <!-- 概览 -->
      <div v-if="activeTab === 'overview'" class="space-y-1.5 p-3 text-[11px]">
        <div class="flex justify-between"><span class="text-slate-500">请求 URL</span><span class="truncate font-mono">{{ record.url }}</span></div>
        <div class="flex justify-between"><span class="text-slate-500">方法 / 协议</span><span>{{ record.method }} / {{ record.protocol }}</span></div>
        <div class="flex justify-between"><span class="text-slate-500">状态码</span><span :class="statusColor">{{ record.statusCode || '-' }}</span></div>
        <div class="flex justify-between"><span class="text-slate-500">流量方向</span><span>{{ record.direction === 'outbound' ? '本机出站' : '外部接入 ' + record.clientIp }}</span></div>
        <div class="flex justify-between"><span class="text-slate-500">远端目标 IP</span><span class="font-mono">{{ record.remoteIp || '-' }}</span></div>
        <div class="flex justify-between"><span class="text-slate-500">MIME</span><span class="font-mono">{{ record.contentType || '-' }}</span></div>
        <div class="flex justify-between"><span class="text-slate-500">耗时</span><span>{{ record.durationMs }}ms</span></div>
        <div class="flex justify-between"><span class="text-slate-500">请求体 / 响应体</span><span>{{ record.requestSizeBytes }}B / {{ record.responseSizeBytes }}B</span></div>
        <div class="flex justify-between"><span class="text-slate-500">HTTPS 解密状态</span><span>{{ decryptState }}</span></div>
      </div>

      <!-- 请求 -->
      <div v-else-if="activeTab === 'request'" class="flex min-h-0 flex-col">
        <div class="border-b border-slate-200 p-2 dark:border-slate-800">
          <div class="mb-1 text-[10px] font-semibold text-slate-500">请求头</div>
          <div v-if="reqHeaderEntries.length === 0" class="text-[11px] text-slate-400">（无请求头）</div>
          <table v-else class="w-full text-[11px]">
            <tbody>
              <tr v-for="[k, v] in reqHeaderEntries" :key="k" class="border-b border-slate-100 dark:border-slate-800/60">
                <td class="py-0.5 pr-2 font-mono text-slate-500">{{ k }}</td>
                <td class="break-all py-0.5 font-mono">{{ v }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="flex min-h-0 flex-1 flex-col">
          <div class="px-2 pt-1.5 text-[10px] font-semibold text-slate-500">请求体</div>
          <BodyViewer :raw="record.requestBody ?? ''" :gzipped="record.gzipped" />
        </div>
      </div>

      <!-- 响应 -->
      <div v-else-if="activeTab === 'response'" class="flex min-h-0 flex-col">
        <div class="border-b border-slate-200 p-2 dark:border-slate-800">
          <div class="mb-1 text-[10px] font-semibold text-slate-500">响应头</div>
          <div v-if="resHeaderEntries.length === 0" class="text-[11px] text-slate-400">（无响应头）</div>
          <table v-else class="w-full text-[11px]">
            <tbody>
              <tr v-for="[k, v] in resHeaderEntries" :key="k" class="border-b border-slate-100 dark:border-slate-800/60">
                <td class="py-0.5 pr-2 font-mono text-slate-500">{{ k }}</td>
                <td class="break-all py-0.5 font-mono">{{ v }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="flex min-h-0 flex-1 flex-col">
          <div class="px-2 pt-1.5 text-[10px] font-semibold text-slate-500">响应体</div>
          <BodyViewer :raw="record.responseBody ?? ''" :gzipped="record.gzipped" />
        </div>
      </div>

      <!-- WebSocket 帧 -->
      <div v-else-if="activeTab === 'ws'" class="p-2">
        <div v-if="!record.wsFrames?.length" class="text-[11px] text-slate-400">（无 WebSocket 帧）</div>
        <div v-else class="space-y-1">
          <div v-for="f in record.wsFrames" :key="f.id" class="rounded border border-slate-200 p-1.5 text-[11px] dark:border-slate-800">
            <div class="flex items-center gap-2">
              <span :class="f.direction === 'send' ? 'text-emerald-500' : 'text-sky-500'">
                {{ f.direction === 'send' ? '↑ Send' : '↓ Recv' }}
              </span>
              <span class="text-slate-500">{{ f.opcode }}</span>
              <span class="ml-auto text-slate-400">{{ f.sizeBytes }}B</span>
            </div>
            <div class="mt-1 truncate font-mono text-slate-600 dark:text-slate-300">{{ f.payload }}</div>
          </div>
        </div>
      </div>

      <!-- 磁盘索引 -->
      <div v-else class="space-y-2 p-3 text-[11px]">
        <p class="text-slate-500">无数据库目录化按需读取：列表仅存轻量索引，正文按 id 定位读取独立文件。</p>
        <div class="flex justify-between"><span class="text-slate-500">索引文件</span><span class="font-mono">http_index.jsonl</span></div>
        <div class="flex justify-between"><span class="text-slate-500">请求体文件</span><span class="font-mono">{{ record.reqBodyFile || '（无）' }}</span></div>
        <div class="flex justify-between"><span class="text-slate-500">响应体文件</span><span class="font-mono">{{ record.resBodyFile || '（无）' }}</span></div>
        <div class="mt-2 text-[10px] font-semibold text-slate-500">索引行 JSON 预览</div>
        <pre class="overflow-auto rounded bg-slate-950 p-2 font-mono text-[10px] text-slate-200">{{ JSON.stringify({ ...record, requestBody: undefined, responseBody: undefined }, null, 2) }}</pre>
      </div>
    </div>
  </div>
</template>
