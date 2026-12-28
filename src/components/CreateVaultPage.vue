<script setup>
import { ref, computed } from 'vue'
import VaultPageShell from './VaultPageShell.vue'
import { createVault } from '../api/vaultApi'
import { evaluatePasswordStrength, generateStrongPassword } from '../utils/password'

const props = defineProps({
  existingVaults: {
    type: Array,
    default: () => [],
  },
  isDark: {
    type: Boolean,
    required: true,
  },
  canGoBack: {
    type: Boolean,
    default: true,
  },
  appVersion: {
    type: String,
    default: '',
  },
})

const emit = defineEmits(['created', 'back', 'go-open', 'go-import', 'toggle-theme', 'open-generator'])

const name = ref('')
const password = ref('')
const confirmPassword = ref('')
const showPassword = ref(false)
const createDefaultFolders = ref(true)
const loading = ref(false)
const error = ref('')

const normalizedFilename = computed(() => {
  const cleaned = name.value.trim().replace(/[^a-zA-Z0-9._\- ]/g, '').trim()
  if (!cleaned) return ''
  return cleaned.toLowerCase().endsWith('.kdbx') ? cleaned : `${cleaned}.kdbx`
})

const nameConflict = computed(() => {
  if (!normalizedFilename.value) return false
  const lower = normalizedFilename.value.toLowerCase()
  return props.existingVaults.some((v) => v.filename.toLowerCase() === lower)
})

const strength = computed(() => evaluatePasswordStrength(password.value))
const passwordsMatch = computed(
  () => confirmPassword.value.length === 0 || password.value === confirmPassword.value
)

const canSubmit = computed(
  () =>
    normalizedFilename.value.length > 5 &&
    !nameConflict.value &&
    password.value.length > 0 &&
    password.value === confirmPassword.value &&
    !loading.value
)

function handleGenerate() {
  const generated = generateStrongPassword()
  password.value = generated
  confirmPassword.value = generated
  showPassword.value = true
}

function handleOpenGenerator() {
  emit('open-generator', (generated) => {
    password.value = generated
    confirmPassword.value = generated
    showPassword.value = true
  })
}

async function handleCreate() {
  if (!canSubmit.value) return
  loading.value = true
  error.value = ''
  try {
    const result = await createVault({
      filename: normalizedFilename.value,
      password: password.value,
      createDefaultFolders: createDefaultFolders.value,
    })
    emit('created', result)
  } catch (err) {
    error.value = err.message || 'Could not create vault.'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <VaultPageShell
    title="Create New Vault"
    subtitle="Creates an encrypted KDBX 4 database inside the data folder."
    icon="mdi-database-plus-outline"
    icon-color="primary"
    :is-dark="isDark"
    :app-version="appVersion"
    :show-back="canGoBack"
    @back="$emit('back')"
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

    <v-form @submit.prevent="handleCreate">
      <v-text-field
        v-model="name"
        label="Vault Name *"
        placeholder="e.g. personal"
        suffix=".kdbx"
        prepend-inner-icon="mdi-database-outline"
        autofocus
        :disabled="loading"
        :error-messages="nameConflict ? 'A vault with this name already exists.' : ''"
        class="mb-3"
      />

      <v-text-field
        v-model="password"
        :type="showPassword ? 'text' : 'password'"
        label="Master Password *"
        prepend-inner-icon="mdi-lock-outline"
        autocomplete="new-password"
        :disabled="loading"
        class="mb-1"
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
          <v-btn
            icon="mdi-auto-fix"
            variant="text"
            size="small"
            color="primary"
            density="compact"
            tabindex="-1"
            title="Generate password (global rules)"
            @click="handleGenerate"
          />
          <v-btn
            icon="mdi-tune-variant"
            variant="text"
            size="small"
            density="compact"
            tabindex="-1"
            title="Password generator options"
            @click="handleOpenGenerator"
          />
        </template>
      </v-text-field>

      <div v-if="password" class="d-flex align-center ga-2 mb-3 px-1">
        <v-progress-linear
          :model-value="strength.score"
          :color="strength.color"
          height="5"
          rounded
          class="flex-grow-1"
        />
        <span class="text-caption" :class="`text-${strength.color}`">
          {{ strength.label }}
        </span>
      </div>
      <div v-else class="mb-2" />

      <v-text-field
        v-model="confirmPassword"
        :type="showPassword ? 'text' : 'password'"
        label="Confirm Master Password *"
        prepend-inner-icon="mdi-lock-check-outline"
        autocomplete="new-password"
        :disabled="loading"
        :error-messages="!passwordsMatch ? 'Passwords do not match.' : ''"
        class="mb-2"
      />

      <v-switch
        v-model="createDefaultFolders"
        label="Create starter folders (Banking, Work, Social...)"
        color="primary"
        inset
        density="compact"
        hide-details
        class="mb-4"
        :disabled="loading"
      />

      <v-btn
        type="submit"
        color="primary"
        variant="flat"
        size="large"
        block
        prepend-icon="mdi-check"
        :disabled="!canSubmit"
        :loading="loading"
      >
        Create &amp; Unlock
      </v-btn>
    </v-form>

    <template #footer>
      <div class="d-flex flex-wrap align-center justify-center ga-1">
        <v-btn
          variant="text"
          size="small"
          prepend-icon="mdi-folder-open-outline"
          @click="$emit('go-open')"
        >
          Open Vault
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
