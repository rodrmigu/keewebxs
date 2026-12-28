<script setup>
import { ref, watch } from 'vue'
import VaultPageShell from './VaultPageShell.vue'
import { unlockVault, fileToBase64 } from '../api/vaultApi'

const props = defineProps({
  filename: {
    type: String,
    required: true,
  },
  vaultCount: {
    type: Number,
    default: 1,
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

const emit = defineEmits(['unlocked', 'go-open', 'go-create', 'go-import', 'toggle-theme'])

const password = ref('')
const showPassword = ref(false)
const useKeyFile = ref(false)
const keyFile = ref(null)
const loading = ref(false)
const error = ref('')

watch(
  () => props.filename,
  () => {
    password.value = ''
    keyFile.value = null
    useKeyFile.value = false
    error.value = ''
  }
)

async function handleUnlock() {
  if (loading.value) return
  const selectedKeyFile = Array.isArray(keyFile.value) ? keyFile.value[0] : keyFile.value
  if (!password.value && !selectedKeyFile) {
    error.value = 'Enter your master password or select a key file.'
    return
  }

  loading.value = true
  error.value = ''
  try {
    let keyFileBase64 = null
    if (useKeyFile.value && selectedKeyFile) {
      keyFileBase64 = await fileToBase64(selectedKeyFile)
    }
    const result = await unlockVault({
      filename: props.filename,
      password: password.value,
      keyFileBase64,
    })
    password.value = ''
    keyFile.value = null
    emit('unlocked', result)
  } catch (err) {
    error.value = err.message || 'Could not unlock vault.'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <VaultPageShell
    title="Unlock Vault"
    subtitle="Enter your master password to decrypt this database."
    icon="mdi-lock-outline"
    :is-dark="isDark"
    :app-version="appVersion"
    :show-back="vaultCount > 1"
    back-label="Choose another vault"
    @back="$emit('go-open')"
    @toggle-theme="$emit('toggle-theme')"
  >
    <!-- Selected Vault Badge -->
    <div class="d-flex justify-center mb-4">
      <v-chip
        color="primary"
        variant="tonal"
        prepend-icon="mdi-database-lock-outline"
        class="mono-text font-weight-medium"
      >
        {{ filename }}
      </v-chip>
    </div>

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

    <v-form @submit.prevent="handleUnlock">
      <v-text-field
        v-model="password"
        :type="showPassword ? 'text' : 'password'"
        label="Master Password"
        prepend-inner-icon="mdi-key-variant"
        autocomplete="current-password"
        autofocus
        :disabled="loading"
        class="mb-2"
      >
        <template #append-inner>
          <v-btn
            :icon="showPassword ? 'mdi-eye-off-outline' : 'mdi-eye-outline'"
            variant="text"
            size="small"
            density="compact"
            tabindex="-1"
            @click="showPassword = !showPassword"
          />
        </template>
      </v-text-field>

      <!-- Optional Key File -->
      <div class="mb-4">
        <v-btn
          variant="text"
          size="small"
          density="compact"
          :prepend-icon="useKeyFile ? 'mdi-chevron-up' : 'mdi-file-key-outline'"
          class="px-1 text-medium-emphasis"
          @click="useKeyFile = !useKeyFile"
        >
          {{ useKeyFile ? 'Hide key file option' : 'Use key file (optional)' }}
        </v-btn>

        <v-expand-transition>
          <div v-if="useKeyFile" class="mt-2">
            <v-file-input
              v-model="keyFile"
              label="Key File"
              prepend-icon=""
              prepend-inner-icon="mdi-file-key-outline"
              density="compact"
              variant="outlined"
              rounded="lg"
              hide-details
              clearable
              :disabled="loading"
            />
          </div>
        </v-expand-transition>
      </div>

      <v-btn
        type="submit"
        color="primary"
        variant="flat"
        size="large"
        block
        prepend-icon="mdi-lock-open-variant-outline"
        :loading="loading"
      >
        Unlock
      </v-btn>
    </v-form>

    <!-- Consistent Footer Navigation: Open Other, Create New, Import -->
    <template #footer>
      <div class="d-flex flex-wrap align-center justify-center ga-1">
        <v-btn
          v-if="vaultCount > 1"
          variant="text"
          size="small"
          prepend-icon="mdi-folder-open-outline"
          @click="$emit('go-open')"
        >
          Open Other
        </v-btn>
        <v-btn
          variant="text"
          size="small"
          prepend-icon="mdi-plus"
          @click="$emit('go-create')"
        >
          Create New
        </v-btn>
        <v-btn
          variant="text"
          size="small"
          prepend-icon="mdi-file-import-outline"
          @click="$emit('go-import')"
        >
          Import
        </v-btn>
      </div>
    </template>
  </VaultPageShell>
</template>
