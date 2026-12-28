<script setup>
defineProps({
  title: {
    type: String,
    required: true,
  },
  subtitle: {
    type: String,
    default: '',
  },
  icon: {
    type: String,
    default: 'mdi-shield-key',
  },
  iconColor: {
    type: String,
    default: 'primary',
  },
  isDark: {
    type: Boolean,
    required: true,
  },
  showBack: {
    type: Boolean,
    default: false,
  },
  backLabel: {
    type: String,
    default: 'Back',
  },
  appVersion: {
    type: String,
    default: '',
  },
})

defineEmits(['toggle-theme', 'back'])
</script>

<template>
  <v-app-bar flat color="surface" class="border-b" density="comfortable">
    <template #prepend>
      <v-btn
        v-if="showBack"
        icon="mdi-arrow-left"
        variant="text"
        size="small"
        :aria-label="backLabel"
        @click="$emit('back')"
      />
      <v-avatar v-else color="primary" variant="tonal" size="32" rounded="lg" class="ml-3">
        <v-icon icon="mdi-shield-key" size="18" />
      </v-avatar>
    </template>

    <v-app-bar-title class="text-subtitle-1 font-weight-bold">
      KeeWebXS
    </v-app-bar-title>

    <template #append>
      <v-chip size="x-small" variant="tonal" color="success" prepend-icon="mdi-lan" class="mr-2">
        Local
      </v-chip>
      <v-btn
        :icon="isDark ? 'mdi-weather-sunny' : 'mdi-weather-night'"
        variant="text"
        size="small"
        aria-label="Toggle theme"
        @click="$emit('toggle-theme')"
      />
    </template>
  </v-app-bar>

  <v-main class="bg-background">
    <div class="auth-shell d-flex flex-column align-center justify-center pa-4 safe-bottom-pad">
      <v-card
        variant="flat"
        color="surface"
        class="border w-100"
        max-width="460"
      >
        <div class="pa-5 pb-3 text-center">
          <v-avatar :color="iconColor" variant="tonal" size="56" rounded="xl" class="mb-3">
            <v-icon :icon="icon" size="30" />
          </v-avatar>
          <div class="text-h6 font-weight-bold">{{ title }}</div>
          <div v-if="subtitle" class="text-body-2 text-medium-emphasis mt-1">
            {{ subtitle }}
          </div>
        </div>

        <v-card-text class="px-5 pt-2 pb-5">
          <slot />
        </v-card-text>

        <template v-if="$slots.footer">
          <v-divider />
          <div class="pa-3 px-5">
            <slot name="footer" />
          </div>
        </template>
      </v-card>

      <div
        v-if="appVersion"
        class="text-caption text-disabled mt-4 text-center mono-text"
      >
        <a
          href="https://github.com/rodrmigu/keewebxs"
          target="_blank"
          rel="noopener noreferrer"
          class="version-link"
        >
          KeeWebXS v{{ appVersion }}
        </a>
      </div>
    </div>
  </v-main>
</template>

<style scoped>
.auth-shell {
  min-height: calc(100vh - 56px);
  min-height: calc(100dvh - 56px);
}
.version-link {
  color: inherit;
  text-decoration: none;
  opacity: 0.85;
  transition: opacity 0.15s ease;
}
.version-link:hover {
  opacity: 1;
  text-decoration: underline;
}
</style>
