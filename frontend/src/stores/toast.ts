/**
 * toast store —— 函数式全局通知（自实现，禁用外部 UI 库）。
 * UI 偏好（主题/密度）走 localStorage；toast 常驻内存即可。
 */
import { defineStore } from 'pinia';
import { ref } from 'vue';
import type { AppToast, ThemeMode, TableDensity } from '../types/capture';

const MAX_TOASTS = 3;
const TOAST_TTL_MS = 3000;

const THEME_KEY = 'netpocket.theme';
const DENSITY_KEY = 'netpocket.density';

export const useToastStore = defineStore('toast', () => {
  const toasts = ref<AppToast[]>([]);
  const theme = ref<ThemeMode>((localStorage.getItem(THEME_KEY) as ThemeMode) ?? 'dark');
  const density = ref<TableDensity>((localStorage.getItem(DENSITY_KEY) as TableDensity) ?? 'compact');

  let seq = 0;

  function show(type: AppToast['type'], message: string) {
    const toast: AppToast = { id: `t-${Date.now()}-${seq++}`, type, message };
    toasts.value.push(toast);
    if (toasts.value.length > MAX_TOASTS) toasts.value.shift();
    window.setTimeout(() => dismiss(toast.id), TOAST_TTL_MS);
  }

  function dismiss(id: string) {
    toasts.value = toasts.value.filter((t) => t.id !== id);
  }

  function setTheme(mode: ThemeMode) {
    theme.value = mode;
    localStorage.setItem(THEME_KEY, mode);
  }

  function setDensity(d: TableDensity) {
    density.value = d;
    localStorage.setItem(DENSITY_KEY, d);
  }

  return { toasts, theme, density, show, dismiss, setTheme, setDensity };
});
