<script setup>
import VaultPageShell from './VaultPageShell.vue'

defineProps({
  vaults: {
    type: Array,
    required: true,
  },
  lastOpened: {
    type: String,
    default: '',
  },
  loading: {
    type: Boolean,
    default: false,
  },
  error: {
    type: String,
    default: '',
  },
  isDark: {
    type: Boolean,
    required: true,
  },
  appVersion: {
    type: String,
    default: '',
  },
})

defineEmits(['select-vault', 'go-create', 'go-import', 'refresh', 'toggle-theme'])

function formatBytes(bytes) {
  if (!bytes || bytes < 1024) return `${bytes || 0} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
}

function formatDate(iso) {
  if (!iso) return ''
  try {
    return new Date(iso).toLocaleDateString(undefined, {
      year: 'numeric',
      month: 'short',
      day: 'numeric',
    })
  } catch {
    return iso.slice(0, 10)
  }
}
</script>

<template>
  <VaultPageShell
    :title="vaults.length > 0 ? 'Open Vault' : 'Welcome to KeeWebXS'"
    :subtitle="
      vaults.length > 0
        ? 'Select a .kdbx database from the data folder to unlock.'
        : 'No .kdbx vault found in the data folder yet. Create a new vault or import an existing one.'
    "
    :icon="vaults.length > 0 ? 'mdi-folder-key-outline' : 'mdi-shield-key-outline'"
    :is-dark="isDark"
    :app-version="appVersion"
    @toggle-theme="$emit('toggle-theme')"
  >
    <v-alert
      v-if="error"
      type="error"
      variant="tonal"
      density="compact"
      rounded="lg"
      class="mb-4"
    >
      {{ error }}
    </v-alert>

    <!-- Vaults List when >= 1 .kdbx exists -->
    <template v-if="vaults.length > 0">
      <div class="d-flex align-center justify-space-between mb-2">
        <span class="text-caption text-uppercase font-weight-bold text-medium-emphasis">
          Available Vaults ({{ vaults.length }})
        </span>
        <v-btn
          variant="text"
          size="x-small"
          prepend-icon="mdi-refresh"
          :loading="loading"
          @click="$emit('refresh')"
        >
          Refresh
        </v-btn>
      </div>

      <v-list nav density="comfortable" class="pa-0 mb-4" bg-color="transparent">
        <v-list-item
          v-for="v in vaults"
          :key="v.filename"
          rounded="lg"
          class="mb-2 border"
          @click="$emit('select-vault', v.filename)"
        >
          <template #prepend>
            <v-avatar color="primary" variant="tonal" size="40" rounded="lg">
              <v-icon icon="mdi-database-lock-outline" size="22" />
            </v-avatar>
          </template>

          <v-list-item-title class="font-weight-semibold text-body-1 text-truncate">
            {{ v.filename }}
          </v-list-item-title>
          <v-list-item-subtitle class="text-caption">
            {{ formatBytes(v.size) }} • Updated {{ formatDate(v.updatedAt) }}
          </v-list-item-subtitle>

          <template #append>
            <v-chip
              v-if="lastOpened === v.filename"
              size="x-small"
              color="primary"
              variant="tonal"
              class="mr-2"
            >
              Last
            </v-chip>
            <v-icon icon="mdi-chevron-right" size="20" class="text-medium-emphasis" />
          </template>
        </v-list-item>
      </v-list>

      <div class="d-flex ga-2">
        <v-btn
          color="primary"
          variant="tonal"
          prepend-icon="mdi-plus"
          class="flex-grow-1"
          @click="$emit('go-create')"
        >
          Create New
        </v-btn>
        <v-btn
          color="secondary"
          variant="tonal"
          prepend-icon="mdi-import"
          class="flex-grow-1"
          @click="$emit('go-import')"
        >
          Import
        </v-btn>
      </div>
    </template>

    <!-- Empty State when no .kdbx exists -->
    <template v-else>
      <div class="d-flex flex-column ga-3 mt-1">
        <v-btn
          color="primary"
          variant="flat"
          size="large"
          block
          prepend-icon="mdi-plus-circle-outline"
          @click="$emit('go-create')"
        >
          Create New Vault
        </v-btn>

        <v-btn
          color="secondary"
          variant="tonal"
          size="large"
          block
          prepend-icon="mdi-file-import-outline"
          @click="$emit('go-import')"
        >
          Import (.kdbx, .json, .csv)
        </v-btn>

        <v-btn
          variant="text"
          size="small"
          prepend-icon="mdi-refresh"
          :loading="loading"
          class="mt-1"
          @click="$emit('refresh')"
        >
          Rescan data folder
        </v-btn>
      </div>
    </template>
  </VaultPageShell>
</template>
