<script setup lang="ts">
// NicDetailInspector.vue —— NIC 报文详情抽屉（FR-6-1~6-4：概览头 + 协议树 + Hex 联动）。
// 协议树节点的 endOffset 为含端点偏移，HexViewer 的 selectedEnd 为开区间 → 传 endOffset + 1。
import { ref, watch } from 'vue';
import type { NicPacket, ProtocolNode } from '../../types/capture';
import HexViewer from './HexViewer.vue';
import ProtocolTreeNode from './ProtocolTreeNode.vue';

const props = defineProps<{
  packet: NicPacket | null;
}>();

const selectedNode = ref<ProtocolNode | null>(null);
const hoverOffset = ref<number | null>(null);

// 切换报文时清空选中节点与悬浮指针。
watch(
  () => props.packet?.id,
  () => {
    selectedNode.value = null;
    hoverOffset.value = null;
  }
);

// 协议树（副本渲染，避免直接改入参）。
const treeNodes = (): ProtocolNode[] => props.packet?.protocolTree ?? [];

// 原始字节（详情接口按 id 拉取时携带，列表索引不含）。
const hexBytes = (): number[] => props.packet?.rawBytes ?? [];

// 选中节点的偏移区间：HexViewer 高亮需开区间右端。
const selStart = (): number | undefined => (selectedNode.value ? selectedNode.value.startOffset : undefined);
const selEnd = (): number | undefined => (selectedNode.value ? selectedNode.value.endOffset + 1 : undefined);

function onSelectNode(node: ProtocolNode): void {
  selectedNode.value = node;
}

function onHexHover(offset: number | null): void {
  hoverOffset.value = offset;
}
</script>

<template>
  <div v-if="packet" class="flex flex-col h-full text-xs text-slate-700 dark:text-slate-200">
    <!-- 概览头（FR-6-1） -->
    <div class="shrink-0 px-3 py-2 border-b border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-900">
      <div class="flex items-center gap-2 flex-wrap">
        <span class="font-mono font-semibold">Frame #{{ packet.index }}</span>
        <span class="px-1.5 py-0.5 rounded bg-sky-100 dark:bg-sky-950/50 text-sky-700 dark:text-sky-300">{{ packet.protocol }}</span>
        <span class="text-slate-400 dark:text-slate-500">捕获 {{ packet.length }} / 原始 {{ packet.capturedLength }} Bytes</span>
        <span class="text-slate-400 dark:text-slate-500 truncate" :title="packet.info">{{ packet.info }}</span>
      </div>
      <div v-if="packet.truncated" class="mt-1 text-amber-600 dark:text-amber-400">
        ⚠ 该包已被截断（snaplen 限制），仅展示前 {{ packet.capturedLength }} 字节。
      </div>
    </div>

    <!-- 主体：协议树 + Hex（FR-6-2/6-3/6-4） -->
    <div class="flex-1 min-h-0 flex">
      <div class="flex-1 min-w-0 overflow-y-auto py-1 px-1" role="tree" aria-label="协议树">
        <div v-if="treeNodes().length === 0" class="px-2 py-6 text-center text-slate-400 dark:text-slate-500">无协议树数据</div>
        <ProtocolTreeNode
          v-for="node in treeNodes()"
          :key="node.id"
          :node="node"
          :depth="0"
          :selected-id="selectedNode?.id ?? null"
          @select="onSelectNode"
        />
      </div>

      <div class="flex flex-col shrink-0 border-l border-slate-200 dark:border-slate-800" style="width: 220px">
        <div class="shrink-0 px-2 py-1.5 text-[10px] text-slate-500 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800 flex items-center justify-between">
          <span>Hex 视图</span>
          <span v-if="hoverOffset !== null" class="font-mono text-sky-600 dark:text-sky-400">
            当前指针偏移 0x{{ hoverOffset.toString(16).toUpperCase() }} ({{ hoverOffset }})
          </span>
          <span v-else-if="selectedNode" class="font-mono">
            [{{ selectedNode.startOffset }}..{{ selectedNode.endOffset }}]
          </span>
        </div>
        <div class="flex-1 min-h-0 overflow-auto bg-slate-950">
          <HexViewer
            :bytes="hexBytes()"
            :selected-start="selStart()"
            :selected-end="selEnd()"
            @hover="onHexHover"
          />
          <div v-if="hexBytes().length === 0" class="py-6 text-center text-slate-500">无原始字节（请经「会话存储」回放查看详情）</div>
        </div>
      </div>
    </div>
  </div>
  <div v-else class="h-full flex items-center justify-center text-slate-400 dark:text-slate-500 text-xs">
    选择一条网卡报文查看详情
  </div>
</template>
