<script setup lang="ts">
import { v } from '../go'
</script>

<template>
  <Spacer class="h-7" />
  <table class="w-full">
    <tr>
      <td class="rounded-xl bg-zinc-100 px-5 py-2 text-left dark:bg-zinc-800">
        <Each field="Details">
          <table class="w-full">
            <tr>
              <td class="py-2 pr-3 align-top text-2xs/5 font-medium whitespace-nowrap text-zinc-500 xs:block xs:w-full xs:pb-0 xs:whitespace-normal dark:text-zinc-400">{{ v('Label') }}</td>
              <td class="mso-break-all py-2 text-right align-top text-sm/5 font-medium break-all text-zinc-900 screen:[word-break:break-word] xs:block xs:w-full xs:pt-0 xs:text-left dark:text-zinc-50">{{ v('Value') }}</td>
            </tr>
          </table>
        </Each>
      </td>
    </tr>
  </table>
</template>
