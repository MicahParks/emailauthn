<script setup lang="ts">
import { v } from '../go'
</script>

<template>
  <If field="LogoURL">
    <picture>
      <source :srcset="v('LogoDarkURL')" media="(prefers-color-scheme: dark)">
      <img :src="v('LogoURL')" :width="v('LogoWidth')" :height="v('LogoHeight')" :alt="v('ProductName')">
    </picture>
    <template #else>
      <span class="text-xl/7 font-semibold text-zinc-900 dark:text-zinc-50">{{ v('ProductName') }}</span>
    </template>
  </If>
</template>
