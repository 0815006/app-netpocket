<script setup lang="ts">
/**
 * 引擎配置页（FR-7）：代理监听 / CA 管理 / Bypass 白名单 / 网卡参数。
 * 拆分为四个子卡片组件，本视图只负责布局与数据加载。
 */
import { onMounted } from 'vue';
import { useCaptureStore } from '../stores/capture';
import ProxyConfigCard from '../components/config/ProxyConfigCard.vue';
import CaCard from '../components/config/CaCard.vue';
import BypassCard from '../components/config/BypassCard.vue';
import NicConfigCard from '../components/config/NicConfigCard.vue';

const capture = useCaptureStore();

onMounted(async () => {
  if (!capture.configLoaded) await capture.loadConfigs();
});
</script>

<template>
  <section class="min-h-0 flex-1 overflow-auto bg-slate-50 p-5 dark:bg-slate-950">
    <div class="mx-auto max-w-5xl space-y-5">
      <div class="flex items-center justify-between">
        <h1 class="text-base font-bold text-slate-800 dark:text-slate-100">引擎配置</h1>
        <span class="text-xs text-slate-400 dark:text-slate-500">修改即时生效（除网卡捕获需重启引擎）</span>
      </div>

      <ProxyConfigCard />
      <CaCard />
      <BypassCard />
      <NicConfigCard />
    </div>
  </section>
</template>
