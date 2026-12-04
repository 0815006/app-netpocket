<script setup lang="ts">
import { computed } from 'vue';
import type { NavSection } from '../types/capture';
import { useToastStore } from '../stores/toast';

const props = defineProps<{
  active: NavSection;
}>();
const emit = defineEmits<{
  (e: 'navigate', section: NavSection): void;
}>();

const toastStore = useToastStore();

const navItems: Array<{ key: NavSection; label: string; icon: string }> = [
  { key: 'workspace', label: '抓包工作区', icon: '📡' },
  { key: 'engine', label: '引擎配置', icon: '⚙️' },
  { key: 'sessions', label: '会话存储', icon: '🗂️' },
  { key: 'environment', label: '环境检测', icon: '🧪' },
];

const themeIcon = computed(() => (toastStore.theme === 'dark' ? '🌙' : '☀️'));

function toggleTheme() {
  toastStore.setTheme(toastStore.theme === 'dark' ? 'light' : 'dark');
}
</script>

<template>
  <aside
    class="flex w-56 shrink-0 select-none flex-col justify-between border-r border-slate-200 bg-white text-slate-900 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-100"
  >
    <div>
      <div class="border-b border-slate-200 px-4 py-3.5 dark:border-slate-800">
        <div class="flex items-center gap-2.5">
          <img src="/logo.png" alt="NetPocket" class="h-8 w-8 shrink-0 rounded-lg" width="32" height="32" />
          <div class="min-w-0">
            <div class="text-sm font-bold tracking-wide">NetPocket</div>
            <div class="mt-0.5 text-[10px] text-slate-500 dark:text-slate-400">绿色版网络抓包工具</div>
          </div>
        </div>
      </div>
      <nav aria-label="主导航" class="space-y-1 p-2.5">
        <button
          v-for="item in navItems"
          :key="item.key"
          class="flex w-full items-center gap-2.5 rounded-md px-3 py-2 text-left text-xs font-medium transition-colors"
          :class="
            props.active === item.key
              ? 'bg-sky-100 text-sky-700 dark:bg-sky-950 dark:text-sky-300'
              : 'text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800'
          "
          @click="emit('navigate', item.key)"
        >
          <span aria-hidden="true">{{ item.icon }}</span>
          {{ item.label }}
        </button>
      </nav>
    </div>
    <div class="border-t border-slate-200 p-2.5 dark:border-slate-800">
      <button
        class="flex w-full items-center gap-2.5 rounded-md px-3 py-2 text-left text-xs font-medium text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
        @click="toggleTheme"
      >
        <span aria-hidden="true">{{ themeIcon }}</span>
        {{ toastStore.theme === 'dark' ? '切换亮色' : '切换暗色' }}
      </button>
    </div>
  </aside>
</template>
