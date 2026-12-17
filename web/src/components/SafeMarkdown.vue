<script setup lang="ts">
import { computed } from 'vue'
import { parseMarkdown } from '../lib/markdown'

const props = defineProps<{
  content: string
}>()

const blocks = computed(() => parseMarkdown(props.content))
</script>

<template>
  <div class="md">
    <template v-for="(block, idx) in blocks" :key="idx">
      <component :is="`h${Math.min(6, Math.max(2, block.level))}`" v-if="block.type === 'heading'" class="md-h">
        <template v-for="(inl, j) in block.inlines" :key="j">
          <strong v-if="inl.bold">{{ inl.text }}</strong>
          <template v-else>{{ inl.text }}</template>
        </template>
      </component>

      <p v-else-if="block.type === 'paragraph'" class="md-p">
        <template v-for="(line, li) in block.lines" :key="li">
          <br v-if="li > 0" />
          <template v-for="(inl, j) in line" :key="j">
            <strong v-if="inl.bold">{{ inl.text }}</strong>
            <template v-else>{{ inl.text }}</template>
          </template>
        </template>
      </p>

      <component :is="block.ordered ? 'ol' : 'ul'" v-else-if="block.type === 'list'" class="md-list">
        <li v-for="(item, ii) in block.items" :key="ii">
          <template v-for="(inl, j) in item" :key="j">
            <strong v-if="inl.bold">{{ inl.text }}</strong>
            <template v-else>{{ inl.text }}</template>
          </template>
        </li>
      </component>
    </template>
  </div>
</template>

<style scoped>
.md {
  color: var(--ink);
  font-size: 14px;
  line-height: 1.7;
  word-break: break-word;
}

.md > :first-child {
  margin-top: 0;
}

.md > :last-child {
  margin-bottom: 0;
}

.md-h {
  margin: 14px 0 6px;
  font-weight: 650;
  color: var(--ink);
  line-height: 1.35;
}

h2.md-h {
  font-size: 16px;
}

h3.md-h {
  font-size: 14.5px;
}

h4.md-h,
h5.md-h,
h6.md-h {
  font-size: 14px;
}

.md-p {
  margin: 8px 0;
}

.md-list {
  margin: 6px 0 10px;
  padding-left: 20px;
}

.md-list li {
  margin: 3px 0;
}

.md strong {
  font-weight: 650;
  color: var(--ink);
}
</style>
