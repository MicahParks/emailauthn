<script setup lang="ts">
import { createStaticVNode } from 'vue'
import { action } from '../go'

const props = defineProps<{ field: string }>()

const Open = () => createStaticVNode(action(`range .${props.field}`), 1)
const Close = () => createStaticVNode(action('end'), 1)
</script>

<template>
  <Open />
  <slot />
  <Close />
</template>
