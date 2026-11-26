<script setup lang="ts">
// ProxyConfigCard.vue —— HTTP/HTTPS 代理监听配置（FR-7-1~7-5）。
import { computed, onMounted, reactive, ref } from 'vue';
import type { NetworkInterface, ProxyConfig } from '../../types/capture';
import { checkPort } from '../../services/captureService';
import { setSystemProxy, listNicInterfaces } from '../../services/envService';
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

const portStatus = ref<'idle' | 'checking' | 'free' | 'busy'>('idle');
const portMessage = ref('');
const lanIps = ref<string[]>([]);

const engineBusy = computed(() => capture.engineBusy);
const httpRunning = computed(() => capture.httpRunning);

onMounted(async () => {
  if (capture.proxyConfig) Object.assign(form, capture.proxyConfig);
  await refreshLanIps();
});

async function refreshLanIps(): Promise<void> {
  try {
    const ifaces = await listNicInterfaces();
    lanIps.value = ifaces
      .filter((i: NetworkInterface) => i.kind !== 'Loopback' && i.status === 'Up' && i.ip)
      .map((i: NetworkInterface) => i.ip);
  } catch {
    lanIps.value = [];
  }
}

async function applyPort(): Promise<void> {
  if (form.listenPort < 1024 || form.listenPort > 65535) {
    toast.show('warning', '端口需在 1024 – 65535 之间');
    return;
  }
  portStatus.value = 'checking';
  portMessage.value = '';
  try {
    const free = await checkPort(form.listenPort);
    portStatus.value = free ? 'free' : 'busy';
    portMessage.value = free ? '端口可用' : '端口已被占用，请更换';
    if (free) {
      await capture.saveProxyConfig({ ...form });
      toast.show('success', `端口 ${form.listenPort} 可用，配置已保存`);
    }
  } catch (err) {
    portStatus.value = 'busy';
    portMessage.value = err instanceof Error ? err.message : '端口检测失败';
  } finally {
    if (portStatus.value === 'checking') portStatus.value = 'idle';
  }
}

async function applySystemProxy(): Promise<void> {
  try {
    await setSystemProxy(form.systemProxyEnabled, form.listenHost, form.listenPort);
    await capture.saveProxyConfig({ ...form });
    toast.show('success', form.systemProxyEnabled ? '已接管系统代理' : '已关闭系统代理');
  } catch (err) {
    toast.show('error', err instanceof Error ? err.message : '系统代理设置失败');
  }
}

async function saveProxy(): Promise<void> {
  await capture.saveProxyConfig({ ...form });
  toast.show('success', '代理配置已保存');
}

const inputCls = 'w-full rounded-md border border-slate-200 px-2 py-2 text-xs dark:border-slate-700 dark:bg-slate-800';
</script>

<template>
  <section class="rounded-lg border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
    <div class="flex items-center justify-between">
      <h2 class="text-sm font-bold">HTTP/HTTPS 代理引擎</h2>
      <span :class="['flex items-center gap-1.5 text-xs', httpRunning ? 'text-emerald-600 dark:text-emerald-400' : 'text-slate-400']">
        <span :class="['h-2 w-2 rounded-full', httpRunning ? 'bg-emerald-500' : 'bg-slate-300 dark:bg-slate-600']" />
        {{ httpRunning ? '代理运行中' : '已停止' }}
      </span>
    </div>

    <!-- 监听绑定地址（FR-7-1） -->
    <div class="mt-4 grid grid-cols-2 gap-3 text-xs">
      <button
        type="button"
        :class="['rounded-md border p-3 text-left', form.listenHost === '127.0.0.1' ? 'border-sky-500 bg-sky-50 dark:bg-sky-950/40' : 'border-slate-200 dark:border-slate-700']"
        @click="form.listenHost = '127.0.0.1'"
      >
        <div class="font-semibold">127.0.0.1（仅本机）</div>
        <div class="mt-1 text-slate-500 dark:text-slate-400">仅本机回环，自动关闭局域网接入</div>
      </button>
      <button
        type="button"
        :class="['rounded-md border p-3 text-left', form.listenHost === '0.0.0.0' ? 'border-sky-500 bg-sky-50 dark:bg-sky-950/40' : 'border-slate-200 dark:border-slate-700']"
        @click="form.listenHost = '0.0.0.0'"
      >
        <div class="font-semibold">0.0.0.0（局域网可访问）</div>
        <div class="mt-1 text-slate-500 dark:text-slate-400">允许手机与外部设备接入</div>
      </button>
    </div>

    <!-- 端口（FR-7-2） -->
    <div class="mt-4 flex items-end gap-2">
      <label class="flex-1 space-y-1.5 text-xs">
        <span class="text-slate-500 dark:text-slate-400">监听端口（1024 – 65535）</span>
        <input v-model.number="form.listenPort" type="number" min="1024" max="65535" :class="inputCls" />
      </label>
      <button
        type="button"
        class="rounded-md border border-slate-200 px-3 py-2 text-xs font-medium hover:bg-slate-100 dark:border-slate-700 dark:hover:bg-slate-800"
        :disabled="portStatus === 'checking'"
        @click="applyPort"
      >
        {{ portStatus === 'checking' ? '检测中…' : '检测并应用' }}
      </button>
    </div>
    <p v-if="portMessage" :class="['mt-1 text-xs', portStatus === 'busy' ? 'text-rose-600 dark:text-rose-400' : 'text-emerald-600 dark:text-emerald-400']">
      {{ portMessage }}
    </p>

    <!-- 系统代理 / HTTPS 解密（FR-7-3 / 7-6） -->
    <div class="mt-4 space-y-2 text-xs">
      <label class="flex items-center justify-between gap-2 rounded border border-slate-200 p-2 dark:border-slate-700">
        <span>一键接管操作系统代理（退出工具时自动还原）</span>
        <input v-model="form.systemProxyEnabled" type="checkbox" class="accent-sky-600" @change="applySystemProxy" />
      </label>
      <label class="flex items-center justify-between gap-2 rounded border border-slate-200 p-2 dark:border-slate-700">
        <span>HTTPS 动态 CA 解密</span>
        <input v-model="form.httpsDecryptEnabled" type="checkbox" class="accent-sky-600" />
      </label>
    </div>

    <!-- 局域网连入指引（FR-7-4） -->
    <div v-if="form.listenHost === '0.0.0.0'" class="mt-4 rounded border border-sky-200 bg-sky-50 p-3 text-xs dark:border-sky-900 dark:bg-sky-950/40">
      <div class="font-semibold text-sky-700 dark:text-sky-300">局域网设备连入指引</div>
      <div class="mt-1 text-slate-600 dark:text-slate-300">
        代理地址：<span class="font-mono">{{ lanIps[0] || '（未检测到局域网 IP）' }}:{{ form.listenPort }}</span>
      </div>
      <div class="mt-1 text-slate-500 dark:text-slate-400">
        设备 Wi-Fi 手动代理填入上述地址；证书下载：<span class="font-mono">http://netpocket.local/ca.crt</span>
      </div>
    </div>

    <div class="mt-4 flex justify-end">
      <button class="rounded-md bg-sky-600 px-4 py-2 text-xs font-semibold text-white hover:bg-sky-500 disabled:opacity-40" :disabled="engineBusy" @click="saveProxy">
        保存代理配置
      </button>
    </div>
  </section>
</template>
