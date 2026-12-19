<script setup lang="ts">
import { v } from '../go'
</script>

<template>
  <Shell>
    <Intro />
    <Code />
    <Spacer class="h-7" />
    <Text class="m-0 text-sm/5 text-zinc-600 dark:text-zinc-300">{{ v('LinkCaption') }}</Text>
    <Spacer class="h-3" />
    <Action />
    <Notes />
  </Shell>
</template>
