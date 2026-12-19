<template>
  <Shell>
    <Intro />
    <If field="Link">
      <Spacer class="h-8" />
      <Action primary />
    </If>
    <If field="SafetyNote">
      <Notes />
    </If>
  </Shell>
</template>
