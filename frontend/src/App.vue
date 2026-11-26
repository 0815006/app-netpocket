<script setup lang="ts">
/**
 * 根组件：导航分区切换 + 主题类挂载 + Events 订阅初始化。
 * 视图之间经 Pinia Store 通信，禁止直传业务数据。
 */
import { ref, onMounted, onBeforeUnmount, watchEffect } from 'vue';
import type { NavSection } from './types/capture';
import LeftSidebar from './components/LeftSidebar.vue';
import ToastHost from './components/ToastHost.vue';
import WorkspaceView from './views/WorkspaceView.vue';
import EngineConfigView from './views/EngineConfigView.vue';
import SessionsView from './views/SessionsView.vue';
import EnvironmentView from './views/EnvironmentView.vue';
import { initEngineEvents } from './services/events';
import { useToastStore } from './stores/toast';
import { useCaptureStore } from './stores/capture';

const activeSection = ref<NavSection>('workspace');
const toastStore = useToastStore();
const capture = useCaptureStore();

let unsubscribe: (() => void) | null = null;

onMounted(() => {
  unsubscribe = initEngineEvents();
  void capture.loadConfigs();
});

onBeforeUnmount(() => {
  unsubscribe?.();
});

// 主题类挂到根元素（Tailwind v4 custom variant）
watchEffect(() => {
  document.documentElement.classList.toggle('dark', toastStore.theme === 'dark');
});
</script>

<template>
  <div
    class="flex h-screen w-screen flex-row overflow-hidden bg-slate-50 text-slate-900 dark:bg-slate-950 dark:text-slate-100"
  >
    <LeftSidebar :active="activeSection" @navigate="activeSection = $event" />

    <main class="flex min-w-0 flex-1 flex-col overflow-hidden">
      <WorkspaceView v-show="activeSection === 'workspace'" />
      <EngineConfigView v-if="activeSection === 'engine'" />
      <SessionsView v-if="activeSection === 'sessions'" @replay="activeSection = 'workspace'" />
      <EnvironmentView v-if="activeSection === 'environment'" />
    </main>

    <ToastHost />
  </div>
</template>
