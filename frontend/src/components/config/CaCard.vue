<script setup lang="ts">
// CaCard.vue —— CA 证书信息与操作（FR-7-7~7-9）。
import { onMounted, ref } from 'vue';
import type { CaInfo } from '../../types/capture';
import { exportCaCert, getCaInfo, regenerateCa } from '../../services/envService';
import { useCaptureStore } from '../../stores/capture';
import { useToastStore } from '../../stores/toast';

const capture = useCaptureStore();
const toast = useToastStore();

const caInfo = ref<CaInfo | null>(null);
const loading = ref(false);

onMounted(refresh);

async function refresh(): Promise<void> {
  loading.value = true;
  try {
    caInfo.value = await getCaInfo();
  } catch (err) {
    toast.show('error', err instanceof Error ? err.message : '读取 CA 信息失败');
  } finally {
    loading.value = false;
  }
}

async function doExport(): Promise<void> {
  try {
    const path = await exportCaCert();
    toast.show('success', `CA 根证书已导出：${path}`);
  } catch (err) {
    toast.show('error', err instanceof Error ? err.message : '导出 CA 失败');
  }
}

async function doRegenerate(): Promise<void> {
  try {
    caInfo.value = await regenerateCa();
    toast.show('warning', '已重新生成 CA，请在设备上重新安装并信任新证书');
    await capture.loadConfigs();
  } catch (err) {
    toast.show('error', err instanceof Error ? err.message : '重新生成 CA 失败');
  }
}
</script>

<template>
  <section class="rounded-lg border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
    <h2 class="text-sm font-bold">HTTPS 解密 · CA 根证书</h2>

    <div v-if="loading" class="mt-3 space-y-2">
      <div class="h-4 w-2/3 animate-pulse rounded bg-slate-100 dark:bg-slate-800" />
      <div class="h-4 w-1/3 animate-pulse rounded bg-slate-100 dark:bg-slate-800" />
    </div>

    <div v-else-if="caInfo" class="mt-3 space-y-2 text-xs">
      <div class="flex items-center gap-2">
        <span
          :class="['inline-flex items-center gap-1 rounded px-2 py-0.5', caInfo.trusted ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-950/50 dark:text-emerald-300' : 'bg-amber-100 text-amber-700 dark:bg-amber-950/50 dark:text-amber-300']"
        >
          {{ caInfo.trusted ? '已受系统信任' : '未信任' }}
        </span>
        <span v-if="!caInfo.generated" class="text-slate-400">尚未生成</span>
      </div>
      <div class="text-slate-500 dark:text-slate-400">
        指纹：<span class="font-mono">{{ caInfo.fingerprint || '—' }}</span>
      </div>
      <div class="text-slate-500 dark:text-slate-400">签发时间：{{ caInfo.generatedAt || '—' }}</div>
    </div>

    <div class="mt-4 flex flex-wrap gap-2 text-xs">
      <button class="rounded-md border border-slate-200 px-3 py-1.5 hover:bg-slate-100 dark:border-slate-700 dark:hover:bg-slate-800" @click="doExport">
        导出 .crt 根证书
      </button>
      <button class="rounded-md border border-slate-200 px-3 py-1.5 hover:bg-slate-100 dark:border-slate-700 dark:hover:bg-slate-800" @click="refresh">
        检测信任状态
      </button>
      <button class="rounded-md border border-rose-300 px-3 py-1.5 text-rose-600 hover:bg-rose-50 dark:border-rose-900 dark:text-rose-400 dark:hover:bg-rose-950/40" @click="doRegenerate">
        重新生成 CA
      </button>
    </div>
  </section>
</template>
