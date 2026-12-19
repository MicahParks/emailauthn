<script setup lang="ts">
import { v } from '../go'
</script>

<template>
  <Heading level="1" class="text-2xl font-semibold tracking-tight text-zinc-900 narrow:text-xl dark:text-zinc-50">{{ v('Heading') }}</Heading>
  <Text class="m-0 mt-3 whitespace-pre-line text-base/[26px] text-zinc-600 dark:text-zinc-300">{{ v('Body') }}</Text>
</template>
