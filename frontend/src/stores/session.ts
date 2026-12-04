/**
 * session store —— 会话列表与当前录制会话。
 */
import { defineStore } from 'pinia';
import { ref, computed } from 'vue';
import type { ActiveSessionEvent, SessionFolder, StorageInfo } from '../types/capture';
import * as sessionService from '../services/sessionService';
import { isBindError } from '../services/bridge';
import { useToastStore } from './toast';

export const useSessionStore = defineStore('session', () => {
  const sessions = ref<SessionFolder[]>([]);
  const loading = ref(false);
  const activeSession = ref<SessionFolder | null>(null);
  const storageInfo = ref<StorageInfo | null>(null);
  const loaded = ref(false);

  const activeSessionId = computed(() => activeSession.value?.id ?? '');

  function toastErr(err: unknown, fallback: string) {
    const toast = useToastStore();
    if (isBindError(err)) toast.show('error', `${fallback}：${err.message}`);
    else toast.show('error', fallback);
  }

  async function refresh() {
    loading.value = true;
    try {
      const [list, info] = await Promise.all([sessionService.listSessions(), sessionService.getStorageInfo()]);
      sessions.value = list;
      storageInfo.value = info;
      loaded.value = true;
      // 降级提示（绿色目录不可写时 Go 侧已切换根目录）
      if (info.degraded) {
        useToastStore().show('warning', `安装目录不可写，会话数据已降级保存至：${info.rootDir}`);
      }
    } catch (err) {
      toastErr(err, '读取会话列表失败');
    } finally {
      loading.value = false;
    }
  }

  async function createSession(title: string): Promise<SessionFolder | null> {
    try {
      const sess = await sessionService.createSession(title);
      sessions.value.unshift(sess);
      activeSession.value = sess;
      useToastStore().show('success', `已新建会话：${sess.title}`);
      return sess;
    } catch (err) {
      toastErr(err, '新建会话失败');
      return null;
    }
  }

  async function deleteSessions(ids: string[]) {
    if (ids.length === 0) return;
    try {
      const n = await sessionService.deleteSessions(ids);
      sessions.value = sessions.value.filter((s) => !ids.includes(s.id));
      if (activeSession.value && ids.includes(activeSession.value.id)) {
        activeSession.value = null;
      }
      useToastStore().show('success', `已删除 ${n} 个会话`);
    } catch (err) {
      toastErr(err, '删除会话失败');
    }
  }

  function openSession(sess: SessionFolder) {
    activeSession.value = sess;
  }

  /**
   * 引擎启动时 Go 侧惰性创建了录制会话（ensureActiveSession），
   * 经 session:active 事件同步目录名，否则详情/导出会带空会话 ID 而失败。
   */
  function onActiveSession(ev: ActiveSessionEvent) {
    if (!ev.sessionId) return;
    const known = sessions.value.find((s) => s.id === ev.sessionId);
    const sess = ev.session ?? known;
    if (sess) {
      if (!known) sessions.value.unshift(sess);
      activeSession.value = sess;
    } else {
      // 只拿到目录名（无 meta）时刷新列表补全元信息。
      void refresh();
    }
  }

  return {
    sessions,
    loading,
    activeSession,
    activeSessionId,
    storageInfo,
    loaded,
    refresh,
    createSession,
    deleteSessions,
    openSession,
    onActiveSession,
  };
});
