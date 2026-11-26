<script setup lang="ts">
/**
 * 会话存储页（FR-8）：页头统计 + 存储策略横幅 + 会话列表（批量删除）+ 文件浏览器 + 回放/导出。
 * 视图层仅与 Pinia Store / services 交互，不直连 Wails 绑定。
 */
import { computed, onMounted, ref } from 'vue';
import type { SessionFolder } from '../types/capture';
import { useSessionStore } from '../stores/session';
import { useCaptureStore } from '../stores/capture';
import { useToastStore } from '../stores/toast';
import * as sessionService from '../services/sessionService';
import { isBindError } from '../services/bridge';
import { formatBytes } from '../utils/captureFilters';
import SessionFileBrowser from '../components/sessions/SessionFileBrowser.vue';

const emit = defineEmits<{ replay: [] }>();

const sessionStore = useSessionStore();
const capture = useCaptureStore();
const toast = useToastStore();

const checked = ref<Set<string>>(new Set());
const inspectedId = ref('');
const exporting = ref(false);

onMounted(() => {
  void sessionStore.refresh();
});

const inspectedSession = computed<SessionFolder | null>(() => {
  return sessionStore.sessions.find((s) => s.id === inspectedId.value) ?? sessionStore.sessions[0] ?? null;
});

const totalSizeBytes = computed(() => sessionStore.sessions.reduce((acc, s) => acc + s.sizeBytes, 0));

/** 7 天前过期会话数（当前活跃会话豁免，FR-8-1）。 */
const expiredCount = computed(
  () => sessionStore.sessions.filter((s) => s.daysAgo >= 7 && s.id !== capture.activeSessionId).length,
);

/** 可勾选删除的会话（当前使用中的会话禁止勾选，FR-8-3）。 */
const checkedList = computed(() => [...checked.value].filter((id) => id !== capture.activeSessionId));

function toggleCheck(id: string) {
  const next = new Set(checked.value);
  if (next.has(id)) next.delete(id);
  else next.add(id);
  checked.value = next;
}

async function deleteChecked() {
  if (checkedList.value.length === 0) return;
  await sessionStore.deleteSessions(checkedList.value);
  checked.value = new Set();
}

async function deleteOne(sess: SessionFolder) {
  await sessionStore.deleteSessions([sess.id]);
  if (inspectedId.value === sess.id) inspectedId.value = '';
}

async function cleanupExpired() {
  try {
    const n = await sessionService.cleanupExpiredSessions();
    toast.show('success', n > 0 ? `已清理 ${n} 个过期会话` : '没有可清理的过期会话');
    await sessionStore.refresh();
  } catch (err) {
    if (isBindError(err)) toast.show('error', `清理过期会话失败：${err.message}`);
    else toast.show('error', '清理过期会话失败');
  }
}

async function openInWorkspace(sess: SessionFolder) {
  sessionStore.openSession(sess);
  await capture.loadSessionRecords(sess.id);
  emit('replay');
}

async function exportAs(sess: SessionFolder, kind: 'har' | 'json' | 'pcapng') {
  if (exporting.value) return;
  exporting.value = true;
  try {
    const sum = await sessionService.exportSession(sess.id, kind);
    toast.show('success', `已导出 ${sum.count} 条记录 → ${sum.path}`);
  } catch (err) {
    if (isBindError(err)) toast.show('error', `导出 ${kind.toUpperCase()} 失败：${err.message}`);
    else toast.show('error', `导出 ${kind.toUpperCase()} 失败`);
  } finally {
    exporting.value = false;
  }
}
</script>

<template>
  <section class="min-h-0 flex-1 overflow-auto bg-slate-50 p-5 dark:bg-slate-950">
    <div class="mx-auto max-w-6xl space-y-4">
      <!-- 页头统计（FR-8-1） -->
      <div class="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 pb-3 dark:border-slate-800">
        <div>
          <h1 class="text-base font-bold">本地文件存储与会话目录管理</h1>
          <p class="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
            无数据库目录化存储：每个会话独立文件夹隔离保存 meta.json、轻量索引与原始载荷，支持离线回放与空间清理。
          </p>
        </div>
        <div class="flex items-center gap-3 text-xs">
          <div class="text-right">
            <div class="text-slate-500 dark:text-slate-400">本地会话总占用</div>
            <div class="font-mono font-semibold tabular-nums">
              {{ sessionStore.sessions.length }} 个会话 · {{ formatBytes(totalSizeBytes) }}
            </div>
          </div>
          <button
            v-if="expiredCount > 0"
            class="rounded-md border border-slate-200 bg-white px-3 py-1.5 font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-200 dark:hover:bg-slate-800"
            @click="cleanupExpired"
          >
            清理 7 天前过期录制 ({{ expiredCount }})
          </button>
        </div>
      </div>

      <!-- 存储路径策略横幅（FR-8-2） -->
      <div
        v-if="sessionStore.storageInfo"
        class="flex flex-wrap items-center justify-between gap-3 rounded-lg border p-3"
        :class="
          sessionStore.storageInfo.degraded
            ? 'border-amber-300 bg-amber-50 dark:border-amber-800 dark:bg-amber-950/40'
            : 'border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900'
        "
      >
        <div class="min-w-0 space-y-0.5">
          <div class="text-xs font-semibold">
            {{ sessionStore.storageInfo.degraded ? '⚠ 存储路径降级：程序目录只读，已自动切换至用户可写目录' : '💾 存储路径策略：绿色便携程序同级目录（可写）' }}
          </div>
          <div class="break-all font-mono text-xs text-slate-600 dark:text-slate-300">
            当前数据根目录: {{ sessionStore.storageInfo.rootDir }}
          </div>
        </div>
      </div>

      <!-- 双栏：会话列表 + 文件浏览器 -->
      <div class="grid grid-cols-1 items-stretch gap-4 lg:grid-cols-12">
        <!-- 左：会话目录列表（FR-8-3） -->
        <div class="flex flex-col overflow-hidden rounded-lg border border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900 lg:col-span-5">
          <div class="flex items-center justify-between gap-2 border-b border-slate-200 px-4 py-2.5 dark:border-slate-800">
            <span class="text-xs font-semibold">会话目录列表（{{ sessionStore.sessions.length }}）</span>
            <button
              v-if="checkedList.length > 0"
              class="text-xs font-medium text-rose-600 hover:underline dark:text-rose-400"
              @click="deleteChecked"
            >
              🗑 批量删除 ({{ checkedList.length }})
            </button>
          </div>

          <div v-if="sessionStore.loading" class="max-h-[520px] space-y-2 overflow-y-auto p-3" aria-busy="true">
            <div v-for="i in 4" :key="i" class="h-16 animate-pulse rounded-md bg-slate-200 dark:bg-slate-800" />
          </div>

          <div v-else-if="sessionStore.sessions.length === 0" class="p-10 text-center text-xs text-slate-400">
            暂无会话 —— 启动引擎开始录制后自动生成
          </div>

          <div v-else class="max-h-[520px] divide-y divide-slate-100 overflow-y-auto dark:divide-slate-800">
            <div
              v-for="sess in sessionStore.sessions"
              :key="sess.id"
              class="cursor-pointer p-3 transition-colors"
              :class="
                inspectedSession?.id === sess.id
                  ? 'bg-sky-50/70 dark:bg-sky-950/40'
                  : 'hover:bg-slate-50 dark:hover:bg-slate-800/50'
              "
              @click="inspectedId = sess.id"
            >
              <div class="flex items-start gap-2.5">
                <input
                  type="checkbox"
                  class="mt-1 accent-sky-600 disabled:opacity-35"
                  :disabled="sess.id === capture.activeSessionId"
                  :checked="checked.has(sess.id)"
                  :title="sess.id === capture.activeSessionId ? '当前正在使用的会话不可批量删除' : '勾选用于批量删除'"
                  @click.stop
                  @change="toggleCheck(sess.id)"
                />
                <div class="min-w-0 flex-1 space-y-1">
                  <div class="flex items-center justify-between gap-2">
                    <span class="truncate text-xs font-semibold">{{ sess.title }}</span>
                    <span
                      class="shrink-0 text-[11px] font-medium"
                      :class="
                        sess.id === capture.activeSessionId
                          ? 'text-sky-600 dark:text-sky-400'
                          : 'text-slate-500 dark:text-slate-400'
                      "
                    >
                      {{ sess.id === capture.activeSessionId ? '当前打开' : '离线归档' }}
                    </span>
                  </div>
                  <div class="truncate font-mono text-[11px] text-slate-500 dark:text-slate-400">{{ sess.folderName }}/</div>
                  <div class="flex items-center gap-2 font-mono text-[11px] tabular-nums text-slate-500 dark:text-slate-400">
                    <span>{{ sess.createdAt }}</span>
                    <span>·</span>
                    <span>HTTP {{ sess.httpCount }}</span>
                    <span>·</span>
                    <span>NIC {{ sess.nicCount }}</span>
                    <span>·</span>
                    <span>{{ formatBytes(sess.sizeBytes) }}</span>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- 右：文件浏览器 + 会话操作（FR-8-4 / FR-8-5） -->
        <div class="flex flex-col overflow-hidden rounded-lg border border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900 lg:col-span-7">
          <template v-if="inspectedSession">
            <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 px-4 py-2.5 dark:border-slate-800">
              <div class="min-w-0">
                <div class="flex items-center gap-2 text-xs font-semibold">
                  <span>📂</span>
                  <span class="truncate font-mono">{{ inspectedSession.folderName }}</span>
                </div>
                <p class="mt-0.5 text-[11px] text-slate-500 dark:text-slate-400">{{ inspectedSession.notes }}</p>
              </div>
              <div class="flex shrink-0 items-center gap-1.5">
                <button
                  class="rounded-md bg-sky-600 px-3 py-1.5 text-xs font-medium text-white transition-colors hover:bg-sky-700"
                  @click="openInWorkspace(inspectedSession)"
                >
                  ▶ 在工作台回放
                </button>
                <button
                  class="rounded-md border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-200 dark:hover:bg-slate-800"
                  :disabled="exporting"
                  @click="exportAs(inspectedSession, 'har')"
                >
                  HAR
                </button>
                <button
                  class="rounded-md border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-200 dark:hover:bg-slate-800"
                  :disabled="exporting"
                  @click="exportAs(inspectedSession, 'json')"
                >
                  JSON
                </button>
                <button
                  class="rounded-md border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-200 dark:hover:bg-slate-800"
                  :disabled="exporting"
                  @click="exportAs(inspectedSession, 'pcapng')"
                >
                  PCAP
                </button>
                <button
                  v-if="inspectedSession.id !== capture.activeSessionId"
                  class="rounded-md border border-slate-200 p-1.5 text-slate-500 hover:text-rose-600 dark:border-slate-700 dark:hover:text-rose-400"
                  title="删除该会话文件夹"
                  @click="deleteOne(inspectedSession)"
                >
                  🗑
                </button>
              </div>
            </div>

            <SessionFileBrowser :session="inspectedSession" />
          </template>
          <div v-else class="p-10 text-center text-xs text-slate-400">暂无会话目录</div>
        </div>
      </div>
    </div>
  </section>
</template>
