<script setup lang="ts">
/**
 * 环境检测（FR-9-1~9-3）+ 界面偏好（FR-9-4 / FR-9-5）。
 * 快捷键卡片已按用户要求砍掉（不实现 FR-9-6）。
 */
import { onMounted, ref } from 'vue';
import type { EnvCheckItem } from '../types/capture';
import { getEnvChecks, runEnvCheck, installNpcap } from '../services/envService';
import { isBindError } from '../services/bridge';
import { useToastStore } from '../stores/toast';

const toast = useToastStore();
const checks = ref<EnvCheckItem[]>([]);
const loading = ref(true);
const runningId = ref('');
const runningAll = ref(false);
const installing = ref(false);

const statusStyle: Record<string, string> = {
  ok: 'bg-emerald-100 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300',
  warn: 'bg-amber-100 text-amber-700 dark:bg-amber-950 dark:text-amber-300',
  error: 'bg-rose-100 text-rose-700 dark:bg-rose-950 dark:text-rose-300',
};
const statusIcon: Record<string, string> = {
  ok: '✔',
  warn: '⚠',
  error: '✘',
};

function styleFor(status: string): string {
  return statusStyle[status] ?? statusStyle['warn']!;
}

async function refreshAll(silent = false) {
  try {
    const items = await getEnvChecks();
    checks.value = items;
    if (!silent) toast.show('success', '环境自检已完成');
  } catch (err) {
    toast.show('error', isBindError(err) ? `环境自检失败：${err.message}` : '环境自检失败');
  }
}

async function runAll() {
  if (runningAll.value) return;
  runningAll.value = true;
  try {
    await refreshAll();
  } finally {
    runningAll.value = false;
  }
}

async function runOne(id: string) {
  if (runningId.value) return;
  runningId.value = id;
  try {
    const item = await runEnvCheck(id);
    const idx = checks.value.findIndex((c) => c.id === id);
    if (idx >= 0) checks.value[idx] = item;
    toast.show('success', `${item.name} 重新检测完成`);
  } catch (err) {
    toast.show('error', isBindError(err) ? `重新检测失败：${err.message}` : '重新检测失败');
  } finally {
    runningId.value = '';
  }
}

/** 轮询单项自检直到通过（安装器异步执行），超时返回 false。 */
async function pollUntilOk(id: string, attempts = 60, intervalMs = 2000): Promise<boolean> {
  for (let i = 0; i < attempts; i++) {
    await new Promise((r) => window.setTimeout(r, intervalMs));
    try {
      const item = await runEnvCheck(id);
      const idx = checks.value.findIndex((c) => c.id === id);
      if (idx >= 0) checks.value[idx] = item;
      if (item.status === 'ok') return true;
    } catch {
      // 安装期间绑定偶发失败，继续轮询
    }
  }
  return false;
}

/** 一键安装 Npcap（使用程序内嵌安装包，安装器异步执行）。 */
async function installNpcapFor(id: string) {
  if (installing.value) return;
  installing.value = true;
  try {
    const res = await installNpcap();
    if (res.status === 'already') {
      toast.show('success', res.message);
      await runOne(id);
      return;
    }
    toast.show('info', res.message);
    const ok = await pollUntilOk(id);
    if (ok) toast.show('success', 'Npcap 安装完成，驱动已就绪');
    else toast.show('warning', '尚未检测到 Npcap，请完成安装后点击「校验驱动」重新检测');
  } catch (err) {
    toast.show('error', isBindError(err) ? err.message : '启动 Npcap 安装失败');
  } finally {
    installing.value = false;
  }
}

onMounted(() => {
  loading.value = true;
  void getEnvChecks()
    .then((items) => {
      checks.value = items;
    })
    .catch((err) => {
      toast.show('error', isBindError(err) ? `环境自检失败：${err.message}` : '环境自检失败');
    })
    .finally(() => {
      loading.value = false;
    });
});
</script>

<template>
  <section class="min-h-0 flex-1 overflow-auto bg-slate-50 p-5 dark:bg-slate-950">
    <div class="mx-auto max-w-4xl space-y-5">
      <div class="flex items-center justify-between">
        <div>
          <h2 class="text-sm font-bold">环境自检</h2>
          <p class="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
            运行时 / 驱动 / 证书 / 权限四项检测，异常项会影响对应功能引导。
          </p>
        </div>
        <button
          class="rounded-md bg-sky-600 px-4 py-1.5 text-xs font-semibold text-white disabled:opacity-50"
          :disabled="runningAll"
          @click="runAll"
        >
          {{ runningAll ? '检测中…' : '一键全面自检' }}
        </button>
      </div>

      <div v-if="loading" class="space-y-2" aria-busy="true">
        <div v-for="i in 5" :key="i" class="h-16 animate-pulse rounded-md bg-slate-200 dark:bg-slate-800" />
      </div>

      <ul
        v-else
        class="divide-y divide-slate-200 rounded-lg border border-slate-200 bg-white dark:divide-slate-800 dark:border-slate-800 dark:bg-slate-900"
      >
        <li v-for="item in checks" :key="item.id" class="flex items-start gap-3 px-4 py-3">
          <span
            class="mt-0.5 inline-flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-[11px] font-bold"
            :class="styleFor(item.status)"
          >
            {{ statusIcon[item.status] ?? '⚠' }}
          </span>
          <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center gap-2">
              <span class="text-xs font-semibold">{{ item.name }}</span>
              <code class="text-[10px] text-slate-400">{{ item.versionOrDetail }}</code>
            </div>
            <div class="mt-0.5 text-[11px] text-slate-500 dark:text-slate-400">{{ item.description }}</div>
            <div v-if="item.guidance && item.status !== 'ok'" class="mt-1 text-[11px] text-amber-600 dark:text-amber-400">
              💡 {{ item.guidance }}
            </div>
          </div>
          <div class="flex shrink-0 flex-col items-stretch gap-1.5">
            <button
              v-if="item.id === 'env-npcap' && item.status !== 'ok'"
              class="rounded-md bg-sky-600 px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-sky-500 disabled:opacity-40"
              :disabled="installing || runningId !== ''"
              @click="installNpcapFor(item.id)"
            >
              {{ installing ? '安装中…' : '一键安装 Npcap' }}
            </button>
            <button
              class="rounded-md border border-slate-200 px-2.5 py-1 text-[11px] text-slate-600 hover:bg-slate-50 disabled:opacity-40 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
              :disabled="runningId !== '' || installing"
              @click="runOne(item.id)"
            >
              {{ runningId === item.id ? '检测中…' : (item.actionLabel || '重新检测') }}
            </button>
          </div>
        </li>
      </ul>

      <!-- 界面偏好（FR-9-4 / FR-9-5） -->
      <section class="rounded-lg border border-slate-200 bg-white p-4 dark:border-slate-800 dark:bg-slate-900">
        <h3 class="text-xs font-semibold">界面偏好</h3>
        <div class="mt-3 grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div>
            <div class="mb-1.5 text-[11px] text-slate-500 dark:text-slate-400">颜色主题</div>
            <div class="flex gap-2">
              <button
                v-for="mode in (['light', 'dark'] as const)"
                :key="mode"
                class="rounded-md border px-3 py-1.5 text-xs font-medium transition-colors"
                :class="
                  toast.theme === mode
                    ? 'border-sky-600 bg-sky-50 text-sky-700 dark:bg-sky-950 dark:text-sky-300'
                    : 'border-slate-200 text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800'
                "
                @click="toast.setTheme(mode)"
              >
                {{ mode === 'light' ? '☀️ 浅色工作台' : '🌙 深色夜览' }}
              </button>
            </div>
          </div>
          <div>
            <div class="mb-1.5 text-[11px] text-slate-500 dark:text-slate-400">列表行高密度</div>
            <div class="flex gap-2">
              <button
                v-for="d in (['compact', 'standard'] as const)"
                :key="d"
                class="rounded-md border px-3 py-1.5 text-xs font-medium transition-colors"
                :class="
                  toast.density === d
                    ? 'border-sky-600 bg-sky-50 text-sky-700 dark:bg-sky-950 dark:text-sky-300'
                    : 'border-slate-200 text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800'
                "
                @click="toast.setDensity(d)"
              >
                {{ d === 'compact' ? '紧凑 32px' : '标准 40px' }}
              </button>
            </div>
          </div>
        </div>
      </section>
    </div>
  </section>
</template>
