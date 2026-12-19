<script setup lang="ts">
import { v } from '../go'
</script>

<template>
  <Spacer class="h-8" />
  <Hr class="m-0 bg-zinc-200 dark:bg-zinc-800" />
  <Spacer class="h-6" />
  <If field="ExpiryNote">
    <Text class="m-0 text-2xs/5 text-zinc-500 dark:text-zinc-400">{{ v('ExpiryNote') }}</Text>
    <Spacer class="h-2" />
  </If>
  <If field="SafetyNote">
    <Text class="m-0 text-2xs/5 text-zinc-500 dark:text-zinc-400">{{ v('SafetyNote') }}</Text>
  </If>
</template>
