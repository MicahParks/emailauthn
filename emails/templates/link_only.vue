<script setup lang="ts">
import { v } from '../go'
</script>

<template>
  <Shell>
    <Intro />
    <Spacer class="h-8" />
    <Action primary />
    <Spacer class="h-6" />
    <If field="LinkCaption">
      <Text class="m-0 text-2xs/5 text-zinc-500 dark:text-zinc-400">{{ v('LinkCaption') }}</Text>
      <Spacer class="h-1" />
    </If>
    <Text class="mso-break-all m-0 text-xs/5 break-all text-zinc-500 dark:text-zinc-400">{{ v('Link') }}</Text>
    <Notes />
  </Shell>
</template>
