<script setup lang="ts">
import { v } from '../go'
</script>

<template>
  <Spacer class="h-8" />
  <Text class="m-0 text-2xs/5 font-medium text-zinc-500 dark:text-zinc-400">{{ v('CodeCaption') }}</Text>
  <Spacer class="h-2" />
  <table class="w-full">
    <tr>
      <td class="rounded-xl bg-zinc-100 px-2 py-5 text-center font-code text-[36px]/[44px] font-bold tracking-[7px] whitespace-nowrap text-zinc-900 sm:text-[32px]/[40px] sm:tracking-[6px] xs:py-4 xs:text-[28px]/[36px] xs:tracking-[5px] dark:bg-zinc-800 dark:text-zinc-50">
        <span class="pl-[7px] sm:pl-[6px] xs:pl-[5px]">{{ v('Code') }}</span>
      </td>
    </tr>
  </table>
</template>
