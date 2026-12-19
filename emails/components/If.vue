<script setup lang="ts">
import { createStaticVNode } from 'vue'
import { action } from '../go'

const props = defineProps<{ field: string }>()

const Open = () => createStaticVNode(action(`if .${props.field}`), 1)
const Else = () => createStaticVNode(action('else'), 1)
const Close = () => createStaticVNode(action('end'), 1)
</script>

<template>
  <Open />
  <slot />
  <template v-if="$slots.else">
    <Else />
    <slot name="else" />
  </template>
  <Close />
</template>
