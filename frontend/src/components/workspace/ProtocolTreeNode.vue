<script setup lang="ts">
// ProtocolTreeNode.vue —— NIC 协议树递归节点（FR-6-2：可折叠、点击选中、显示字节区间）。
// 作为 NicDetailInspector 的递归子组件，自身再递归渲染自身。
import { ref } from 'vue';
import type { ProtocolNode } from '../../types/capture';

const props = defineProps<{
  node: ProtocolNode;
  depth: number;
  selectedId: string | null;
}>();

const emit = defineEmits<{
  (e: 'select', node: ProtocolNode): void;
}>();

// 节点是否有子节点（决定是否显示折叠箭头）。
const hasChildren = (): boolean => (props.node.children?.length ?? 0) > 0;

// 折叠状态：仅对有子节点的节点生效。顶层节点默认展开，深层节点默认折叠（FR-6-2）。
const collapsed = ref(props.depth >= 1);

function toggleCollapse(ev: MouseEvent): void {
  ev.stopPropagation();
  if (hasChildren()) {
    collapsed.value = !collapsed.value;
  }
}

function selectNode(): void {
  emit('select', props.node);
}

// 偏移区间格式化：[start, end]（含两端）。
function offsetRange(): string {
  return `[${props.node.startOffset}..${props.node.endOffset}]`;
}
</script>

<template>
  <div :class="['select-none', depth === 0 ? 'mt-0.5' : 'mt-px']">
    <div
      :class="[
        'group flex items-center gap-1.5 py-1 pr-2 cursor-pointer rounded text-xs',
        'hover:bg-slate-100 dark:hover:bg-slate-800',
        selectedId === node.id ? 'bg-sky-50 dark:bg-sky-950/40 text-sky-700 dark:text-sky-300' : 'text-slate-600 dark:text-slate-300',
      ]"
      :style="{ paddingLeft: `${depth * 14 + 8}px` }"
      @click="selectNode"
    >
      <button
        :class="[
          'shrink-0 w-4 h-4 flex items-center justify-center text-[10px] leading-none',
          hasChildren() ? 'text-slate-400 hover:text-slate-600 dark:hover:text-slate-200' : 'text-transparent',
        ]"
        @click="toggleCollapse"
        :aria-label="hasChildren() ? (collapsed ? '展开' : '折叠') : undefined"
      >
        {{ hasChildren() ? (collapsed ? '▶' : '▼') : '' }}
      </button>
      <span class="shrink-0 font-medium">{{ node.label }}</span>
      <span class="flex-1 min-w-0 truncate text-slate-400 dark:text-slate-500" :title="node.summary">{{ node.summary }}</span>
      <span class="shrink-0 font-mono text-[10px] text-slate-400 dark:text-slate-500">{{ offsetRange() }}</span>
    </div>
    <div v-if="hasChildren() && !collapsed">
      <ProtocolTreeNode
        v-for="child in node.children"
        :key="child.id"
        :node="child"
        :depth="depth + 1"
        :selected-id="selectedId"
        @select="(n: ProtocolNode) => emit('select', n)"
      />
    </div>
  </div>
</template>
