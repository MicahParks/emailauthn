<script setup lang="ts">
import { createStaticVNode } from 'vue'
import { v } from '../go'

const MsoHead = () =>
  createStaticVNode(
    `<!--[if mso]>
    <style>
      td,th,div,p,a,h1,h2,h3,h4,h5,h6 {font-family: "Segoe UI", sans-serif; mso-line-height-rule: exactly;}
      .mso-break-all {word-break: break-all;}
    </style>
  <![endif]-->`,
    1,
  )
</script>

<template>
  <Html :lang="v('Lang')">
    <Head>
      <meta name="format-detection" content="telephone=no, date=no, address=no, email=no, url=no">
      <meta name="color-scheme" content="light dark">
      <meta name="supported-color-schemes" content="light dark">
      <MsoHead />
      <title>{{ v('Subject') }}</title>
      <style>
        @import "@maizzle/tailwindcss";
        @theme {
          --font-code: ui-monospace, SFMono-Regular, "SF Mono", Menlo, Consolas, "Liberation Mono", monospace;
          --color-brand: #fe0001;
          --color-brand-fg: #fe0002;
          --color-edge: rgba(255, 255, 255, 0.25);
        }
        @custom-variant narrow (@media (max-width: 359px));
        @custom-variant screen (@media screen);

        img {
          @apply max-w-full align-middle;
        }
      </style>
    </Head>
    <Body class="bg-zinc-100 font-sans dark:bg-zinc-950" :aria-label="v('Subject')">
      <Preheader>{{ v('Preheader') }}</Preheader>
      <Section class="bg-zinc-100 px-4 py-10 xs:px-3 xs:py-6 dark:bg-zinc-950">
        <Container class="max-w-[520px] overflow-hidden rounded-2xl border border-solid border-zinc-200 bg-white dark:border-zinc-800 dark:bg-zinc-900">
          <div class="h-1 bg-brand leading-1" aria-hidden="true">&zwj;</div>
          <Section class="px-10 pt-9 pb-10 text-center xs:px-5 xs:pt-7 xs:pb-8" mso-style="text-align: center">
            <Brand />
            <slot />
          </Section>
        </Container>
        <If field="FooterText">
          <Container class="max-w-[520px]">
            <Section class="px-6 pt-6 text-center xs:px-3" mso-style="text-align: center">
              <Text class="m-0 text-xs/5 text-zinc-600 dark:text-zinc-400">{{ v('FooterText') }}</Text>
            </Section>
          </Container>
        </If>
      </Section>
    </Body>
  </Html>
</template>
