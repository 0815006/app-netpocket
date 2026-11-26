<script setup lang="ts">
// BypassCard.vue —— 绕过规则管理（FR-7-10~7-11）。
import { onMounted, reactive, ref } from 'vue';
import type { BypassRule, ProxyConfig } from '../../types/capture';
import { useCaptureStore } from '../../stores/capture';
import { useToastStore } from '../../stores/toast';

const capture = useCaptureStore();
const toast = useToastStore();

const form = reactive<ProxyConfig>({
  listenHost: '127.0.0.1',
  listenPort: 8888,
  systemProxyEnabled: false,
  lanAccessEnabled: false,
  httpsDecryptEnabled: true,
  caGenerated: false,
  caTrusted: false,
  caFingerprint: '',
  caGeneratedAt: '',
  bypassRules: [],
});

const newPattern = ref('');
const newNote = ref('');

onMounted(() => {
  if (capture.proxyConfig) Object.assign(form, capture.proxyConfig);
});

function addRule(): void {
  const pattern = newPattern.value.trim();
  if (!pattern) {
    toast.show('warning', '请输入域名模式');
    return;
  }
  const rule: BypassRule = {
    id: `bypass-${Date.now()}`,
    pattern,
    enabled: true,
    note: newNote.value.trim(),
  };
  form.bypassRules.push(rule);
  newPattern.value = '';
  newNote.value = '';
  void save();
}

function removeRule(id: string): void {
  form.bypassRules = form.bypassRules.filter((r) => r.id !== id);
  void save();
}

function toggleRule(id: string, enabled: boolean): void {
  const rule = form.bypassRules.find((r) => r.id === id);
  if (rule) {
    rule.enabled = enabled;
    void save();
  }
}

async function save(): Promise<void> {
  await capture.saveProxyConfig({ ...form });
  toast.show('success', '绕过规则已保存');
}
</script>

<template>
  <section class="rounded-lg border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
    <h2 class="text-sm font-bold">绕过白名单（Bypass）</h2>
    <p class="mt-1 text-xs text-slate-500 dark:text-slate-400">
      命中白名单的 CONNECT 隧道直接透传不解密，记录标记 protocol=TUNNEL、bypassed=true，仍计入列表。
    </p>

    <div class="mt-3 flex gap-2 text-xs">
      <input
        v-model="newPattern"
        type="text"
        placeholder="*.bank.com 或 api.example.com"
        class="flex-1 rounded-md border border-slate-200 px-2 py-2 font-mono dark:border-slate-700 dark:bg-slate-800"
      />
      <input
        v-model="newNote"
        type="text"
        placeholder="备注（可选）"
        class="w-40 rounded-md border border-slate-200 px-2 py-2 dark:border-slate-700 dark:bg-slate-800"
      />
      <button class="rounded-md bg-sky-600 px-3 py-2 font-semibold text-white hover:bg-sky-500" @click="addRule">添加</button>
    </div>

    <div v-if="form.bypassRules.length" class="mt-3 divide-y divide-slate-100 dark:divide-slate-800">
      <div v-for="rule in form.bypassRules" :key="rule.id" class="flex items-center gap-2 py-2 text-xs">
        <input :checked="rule.enabled" type="checkbox" class="accent-sky-600" @change="toggleRule(rule.id, ($event.target as HTMLInputElement).checked)" />
        <span class="flex-1 min-w-0 truncate font-mono" :class="rule.enabled ? '' : 'text-slate-400 line-through'">{{ rule.pattern }}</span>
        <span class="w-40 truncate text-slate-400">{{ rule.note }}</span>
        <button class="text-rose-500 hover:text-rose-400" @click="removeRule(rule.id)">删除</button>
      </div>
    </div>
    <div v-else class="mt-3 text-center text-xs text-slate-400 dark:text-slate-500 py-4">暂无规则</div>
  </section>
</template>
