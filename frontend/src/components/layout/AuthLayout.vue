<template>
  <div class="mantapi-auth-shell relative flex min-h-screen items-center justify-center overflow-hidden px-4 py-8 sm:px-6 sm:py-12">
    <div class="mantapi-auth-backdrop pointer-events-none absolute inset-0" aria-hidden="true"></div>
    <div class="mantapi-auth-arc pointer-events-none absolute" aria-hidden="true"></div>

    <main class="relative z-10 w-full max-w-md" aria-labelledby="mantapi-auth-brand">
      <div class="mb-7 text-center sm:mb-8">
        <template v-if="settingsLoaded">
          <RouterLink to="/home" class="mantapi-brand-link inline-flex items-center gap-3 rounded-xl">
            <span class="mantapi-logo inline-flex h-14 w-14 flex-shrink-0 items-center justify-center overflow-hidden rounded-[14px]">
              <img src="/logo.svg" alt="" class="h-full w-full object-contain" />
            </span>
            <span id="mantapi-auth-brand" class="mantapi-wordmark">{{ siteName }}</span>
          </RouterLink>
          <p class="mantapi-subtitle mx-auto mt-4 max-w-sm text-sm leading-6">
            {{ siteSubtitle }}
          </p>
        </template>
      </div>

      <div class="mantapi-auth-card rounded-2xl p-6 sm:p-8">
        <slot />
      </div>

      <div class="mantapi-auth-footer mt-6 text-center text-sm">
        <slot name="footer" />
      </div>

      <div class="mantapi-copyright mt-7 text-center text-xs">
        &copy; {{ currentYear }} {{ siteName }}. All rights reserved.
      </div>
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { RouterLink } from 'vue-router'
import { useAppStore } from '@/stores'

const appStore = useAppStore()

const siteName = computed(() => appStore.siteName || 'MantAPI')
const siteSubtitle = computed(
  () => appStore.cachedPublicSettings?.site_subtitle || 'Subscription to API Conversion Platform'
)
const settingsLoaded = computed(() => appStore.publicSettingsLoaded)
const currentYear = computed(() => new Date().getFullYear())

onMounted(() => {
  appStore.fetchPublicSettings()
})
</script>

<style scoped>
.mantapi-auth-shell {
  --mantapi-deep: #002528;
  --mantapi-midnight: #001c20;
  --mantapi-ink: #0a292c;
  --mantapi-coral: #ff7966;
  --mantapi-paper: #f9faf6;
  --mantapi-mist: #d4e1df;
  --mantapi-body: #435d5e;
  --mantapi-border: #d2dfd9;
  background: var(--mantapi-paper);
  color: var(--mantapi-ink);
  font-family: Inter, -apple-system, BlinkMacSystemFont, "Helvetica Neue", Arial, "PingFang SC", "Hiragino Sans", sans-serif;
}

.mantapi-auth-backdrop {
  background:
    radial-gradient(circle at 82% 10%, rgba(255, 121, 102, 0.13), transparent 27rem),
    linear-gradient(145deg, var(--mantapi-midnight) 0, var(--mantapi-deep) 38%, #07383a 38.1%, #07383a 53%, var(--mantapi-paper) 53.1%);
}

.mantapi-auth-arc {
  right: -12rem;
  bottom: -18rem;
  width: 46rem;
  height: 46rem;
  border: 1px solid rgba(10, 41, 44, 0.12);
  border-radius: 50%;
  box-shadow: 0 0 0 7rem rgba(212, 225, 223, 0.2), 0 0 0 14rem rgba(212, 225, 223, 0.12);
}

.mantapi-brand-link {
  min-height: 56px;
  color: #fff;
}

.mantapi-logo {
  box-shadow: 0 14px 32px rgba(0, 18, 20, 0.3);
}

.mantapi-wordmark {
  font-size: clamp(1.75rem, 4vw, 2.25rem);
  font-weight: 760;
  letter-spacing: -0.055em;
  line-height: 1;
}

.mantapi-subtitle {
  color: rgba(241, 247, 246, 0.82);
}

.mantapi-auth-card {
  border: 1px solid rgba(210, 223, 217, 0.95);
  background: rgba(255, 255, 255, 0.98);
  box-shadow: 0 24px 70px rgba(0, 28, 32, 0.16);
}

.mantapi-auth-footer :deep(a),
.mantapi-auth-footer :deep(button) {
  color: var(--mantapi-deep);
}

.mantapi-copyright {
  color: var(--mantapi-body);
}

.mantapi-auth-shell :deep(.btn-primary) {
  border-color: var(--mantapi-coral);
  background: var(--mantapi-coral);
  color: #102024;
  box-shadow: none;
}

.mantapi-auth-shell :deep(.btn-primary:hover:not(:disabled)) {
  border-color: #ff9280;
  background: #ff9280;
  transform: translateY(-1px);
}

.mantapi-auth-shell :deep(.input:focus) {
  border-color: var(--mantapi-deep);
  box-shadow: 0 0 0 3px rgba(0, 37, 40, 0.12);
}

.mantapi-auth-shell :deep(a:focus-visible),
.mantapi-auth-shell :deep(button:focus-visible),
.mantapi-auth-shell :deep(input:focus-visible) {
  outline: 3px solid #ff9980;
  outline-offset: 3px;
}

@media (max-width: 640px) {
  .mantapi-auth-backdrop {
    background:
      radial-gradient(circle at 82% 6%, rgba(255, 121, 102, 0.15), transparent 16rem),
      linear-gradient(170deg, var(--mantapi-midnight) 0, var(--mantapi-deep) 27rem, var(--mantapi-paper) 27.1rem);
  }

  .mantapi-auth-arc {
    right: -25rem;
    bottom: -18rem;
  }
}

@media (prefers-reduced-motion: reduce) {
  .mantapi-auth-shell *,
  .mantapi-auth-shell *::before,
  .mantapi-auth-shell *::after {
    transition: none !important;
  }
}
</style>
