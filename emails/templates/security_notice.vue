<script setup lang="ts">
import { v } from '../go'
</script>

<template>
  <Shell>
    <Intro />
    <If field="Details">
      <Details />
    </If>
    <Spacer class="h-7" />
    <Text class="m-0 text-sm/6 text-zinc-600 dark:text-zinc-300">{{ v('Reassurance') }}</Text>
    <Spacer class="h-2" />
    <Text class="m-0 text-sm/6 font-semibold text-zinc-900 dark:text-zinc-50">{{ v('Warning') }}</Text>
    <If field="Link">
      <Spacer class="h-6" />
      <Action />
    </If>
  </Shell>
</template>
