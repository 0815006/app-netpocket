<script setup lang="ts">
// NicConfigCard.vue —— 网卡抓包引擎配置（FR-7-12~7-14）。
import { computed, onMounted, reactive, ref } from 'vue';
import type { NetworkInterface, NicConfig } from '../../types/capture';
import { getEnvChecks, installNpcap, listNicInterfaces } from '../../services/envService';
import { isBindError } from '../../services/bridge';
import { useCaptureStore } from '../../stores/capture';
import { useToastStore } from '../../stores/toast';

const capture = useCaptureStore();
const toast = useToastStore();

const form = reactive<NicConfig>({
  selectedInterfaceId: '',
  bpfFilter: '',
  maxPackets: 5000,
  snaplenBytes: 2048,
  promiscuousMode: true,
});

const interfaces = ref<NetworkInterface[]>([]);
const loading = ref(false);
const installing = ref(false);
const npcapMissing = ref(false);
const loadError = ref('');
const nicRunning = computed(() => capture.nicRunning);
const engineBusy = computed(() => capture.engineBusy);

onMounted(async () => {
  if (capture.nicConfig) Object.assign(form, capture.nicConfig);
  await loadCapability();
  await refresh();
});

/** 读取环境自检结果，判断是否需要引导安装 Npcap。 */
async function loadCapability(): Promise<void> {
  try {
    const items = await getEnvChecks();
    npcapMissing.value = items.find((i) => i.id === 'env-npcap')?.status !== 'ok';
  } catch {
    // 环境自检失败不阻塞网卡列表
  }
}

async function refresh(): Promise<void> {
  loading.value = true;
  loadError.value = '';
  try {
    interfaces.value = await listNicInterfaces();
    if (!form.selectedInterfaceId && interfaces.value.length) {
      form.selectedInterfaceId = interfaces.value[0]!.id;
    }
  } catch (err) {
    loadError.value = isBindError(err) ? err.message : '枚举网卡失败（缺 Npcap？）';
    toast.show('error', loadError.value);
  } finally {
    loading.value = false;
  }
}

/** 一键安装 Npcap（内嵌安装包），安装器异步执行后轮询驱动状态。 */
async function installNpcapAndRefresh(): Promise<void> {
  if (installing.value) return;
  installing.value = true;
  try {
    const res = await installNpcap();
    toast.show('info', res.message);
    if (res.status === 'launched') {
      for (let i = 0; i < 60; i++) {
        await new Promise((r) => window.setTimeout(r, 2000));
        await loadCapability();
        if (!npcapMissing.value) break;
      }
    }
    await loadCapability();
    await refresh();
    if (!npcapMissing.value) toast.show('success', 'Npcap 驱动已就绪');
  } catch (err) {
    toast.show('error', isBindError(err) ? err.message : '启动 Npcap 安装失败');
  } finally {
    installing.value = false;
  }
}

async function selectIface(id: string): Promise<void> {
  form.selectedInterfaceId = id;
  await save();
  toast.show('success', '已切换捕获网卡');
}

async function save(): Promise<void> {
  await capture.saveNicConfig({ ...form });
  toast.show('success', '网卡配置已保存');
}

const inputCls = 'w-full rounded-md border border-slate-200 px-2 py-2 text-xs dark:border-slate-700 dark:bg-slate-800';
</script>

<template>
  <section class="rounded-lg border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
    <div class="flex items-center justify-between">
      <h2 class="text-sm font-bold">网卡抓包引擎</h2>
      <span :class="['flex items-center gap-1.5 text-xs', nicRunning ? 'text-emerald-600 dark:text-emerald-400' : 'text-slate-400']">
        <span :class="['h-2 w-2 rounded-full', nicRunning ? 'bg-emerald-500' : 'bg-slate-300 dark:bg-slate-600']" />
        {{ nicRunning ? '正在捕获链路帧' : '已停止' }}
      </span>
    </div>

    <!-- 网卡选择表（FR-7-13） -->
    <div class="mt-4 overflow-x-auto rounded-md border border-slate-200 dark:border-slate-700">
      <table class="w-full text-left text-xs">
        <thead class="bg-slate-50 dark:bg-slate-950 text-slate-500 dark:text-slate-400">
          <tr>
            <th class="px-3 py-2 font-medium">选择</th>
            <th class="px-3 py-2 font-medium">网卡</th>
            <th class="px-3 py-2 font-medium">描述</th>
            <th class="px-3 py-2 font-medium">IPv4</th>
            <th class="px-3 py-2 font-medium">状态</th>
            <th class="px-3 py-2 font-medium">收 / 发包</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-100 dark:divide-slate-800">
          <tr v-if="loading">
            <td colspan="6" class="px-3 py-4 text-center text-slate-400">枚举网卡中…</td>
          </tr>
          <tr
            v-for="iface in interfaces"
            :key="iface.id"
            :class="['cursor-pointer', form.selectedInterfaceId === iface.id ? 'bg-sky-50 dark:bg-sky-950/40' : 'hover:bg-slate-50 dark:hover:bg-slate-900']"
            @click="selectIface(iface.id)"
          >
            <td class="px-3 py-2">
              <input :checked="form.selectedInterfaceId === iface.id" type="radio" class="accent-sky-600" @click.stop="selectIface(iface.id)" />
            </td>
            <td class="px-3 py-2 font-mono">{{ iface.name }}</td>
            <td class="px-3 py-2">{{ iface.description }}</td>
            <td class="px-3 py-2 font-mono">{{ iface.ip || '—' }}</td>
            <td class="px-3 py-2">
              <span :class="['inline-flex items-center gap-1', iface.status === 'Up' ? 'text-emerald-600 dark:text-emerald-400' : 'text-slate-400']">
                <span :class="['h-1.5 w-1.5 rounded-full', iface.status === 'Up' ? 'bg-emerald-500' : 'bg-slate-400']" />
                {{ iface.status === 'Up' ? 'Up' : 'Down' }}
              </span>
            </td>
            <td class="px-3 py-2 font-mono text-slate-500">{{ iface.rxPackets }} / {{ iface.txPackets }}</td>
          </tr>
          <tr v-if="!loading && interfaces.length === 0">
            <td colspan="6" class="px-3 py-4 text-center text-slate-400">
              {{ loadError || '未发现网卡（请安装 Npcap）' }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- 参数（FR-7-14） -->
    <div class="mt-4 grid grid-cols-2 gap-3 text-xs">
      <label class="space-y-1.5">
        <span class="text-slate-500 dark:text-slate-400">默认 BPF 表达式</span>
        <input v-model="form.bpfFilter" type="text" placeholder="tcp port 443" :class="[inputCls, 'font-mono']" />
      </label>
      <label class="space-y-1.5">
        <span class="text-slate-500 dark:text-slate-400">单次录制最大包数上限</span>
        <select v-model.number="form.maxPackets" :class="inputCls">
          <option :value="1000">1,000</option>
          <option :value="5000">5,000（推荐）</option>
          <option :value="20000">20,000</option>
          <option :value="50000">50,000</option>
        </select>
      </label>
      <label class="space-y-1.5">
        <span class="text-slate-500 dark:text-slate-400">Snaplen 截断档位</span>
        <select v-model.number="form.snaplenBytes" :class="inputCls">
          <option :value="128">128（仅协议头）</option>
          <option :value="512">512</option>
          <option :value="2048">2048（标准均衡）</option>
          <option :value="65535">65535（全包）</option>
        </select>
      </label>
      <label class="flex items-end gap-2 pb-2">
        <input v-model="form.promiscuousMode" type="checkbox" class="accent-sky-600" />
        <span>混杂模式</span>
      </label>
    </div>

    <div class="mt-4 flex justify-end gap-2">
      <button
        v-if="npcapMissing"
        class="rounded-md bg-sky-600 px-4 py-2 text-xs font-semibold text-white hover:bg-sky-500 disabled:opacity-40"
        :disabled="installing"
        @click="installNpcapAndRefresh"
      >
        {{ installing ? '安装中…' : '安装 Npcap（内置安装包）' }}
      </button>
      <button class="rounded-md border border-slate-200 px-3 py-2 text-xs hover:bg-slate-100 dark:border-slate-700 dark:hover:bg-slate-800" @click="refresh">
        刷新网卡
      </button>
      <button class="rounded-md bg-sky-600 px-4 py-2 text-xs font-semibold text-white hover:bg-sky-500 disabled:opacity-40" :disabled="engineBusy" @click="save">
        保存网卡配置
      </button>
    </div>
  </section>
</template>
