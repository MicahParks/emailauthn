<script setup lang="ts">
import { v } from '../go'
</script>

<template>
  <div class="text-center">
    <If field="LogoLinkURL">
      <a :href="v('LogoLinkURL')" class="text-zinc-900 no-underline dark:text-zinc-50"><BrandMark /></a>
      <template #else>
        <BrandMark />
      </template>
    </If>
  </div>
  <Spacer class="h-7" />
</template>
