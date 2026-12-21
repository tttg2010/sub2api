<template>
  <div class="flex-1 min-h-0 flex flex-col">
    <!-- Mode: form | history -->
    <div v-if="mode === 'form'" class="flex-1 min-h-0 flex flex-col">
      <FeedbackForm @submitted="onSubmitted" @open-history="mode = 'history'" />
    </div>
    <div v-else class="flex-1 min-h-0 flex flex-col">
      <FeedbackHistory @back="mode = 'form'" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import FeedbackForm from './FeedbackForm.vue'
import FeedbackHistory from './FeedbackHistory.vue'

const mode = ref<'form' | 'history'>('form')

function onSubmitted() {
  mode.value = 'history'
}
</script>
