<script setup lang="ts">
import Explore from './Explore.vue';

// Desktop-style shell only on the WeCom entry; file operations remain shared.
</script>

<template>
  <div class="wecom-entry" data-testid="wecom-entry">
    <Explore editor-page-base="/wecom/files/edit" desktop-shell />
  </div>
</template>
