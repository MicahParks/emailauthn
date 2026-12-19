<script setup lang="ts">
import { v } from '../go'

defineProps<{ primary?: boolean }>()
</script>

<template>
  <Button
    :href="v('Link')"
    align="center"
    :class="['rounded-lg border border-solid border-brand bg-brand font-semibold text-brand-fg dark:border-edge', primary ? 'px-8 py-4 text-base/6' : 'px-6 py-3 text-2sm/6']"
  >
    {{ v('ButtonLabel') }}
  </Button>
</template>
