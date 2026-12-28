<script setup>
import { ref, computed, watch } from 'vue'
import VaultPageShell from './VaultPageShell.vue'
import { importVault, fileToBase64 } from '../api/vaultApi'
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

const emit = defineEmits([
  'imported-kdbx',
  'imported-unlocked',
  'back',
  'go-open',
  'go-create',
  'toggle-theme',
  'open-generator',
])

const selectedFileInput = ref(null)
const targetName = ref('')
const exportPassword = ref('')
const showExportPassword = ref(false)
const useSamePassword = ref(true)
const password = ref('')
const confirmPassword = ref('')
const showPassword = ref(false)
const jsonSubtype = ref('vaultwarden') // 'vaultwarden' | 'protected' | 'encrypted-unsupported'
const loading = ref(false)
const error = ref('')

const file = computed(() =>
  Array.isArray(selectedFileInput.value)
    ? selectedFileInput.value[0] || null
    : selectedFileInput.value || null
)

const detectedFormat = computed(() => {
  if (!file.value?.name) return null
  const lower = file.value.name.toLowerCase()
  if (lower.endsWith('.kdbx')) return 'kdbx'
  if (lower.endsWith('.json')) return 'json'
  if (lower.endsWith('.csv')) return 'csv'
  return 'unsupported'
})

watch(file, async (f) => {
  error.value = ''
  exportPassword.value = ''
  useSamePassword.value = true
  jsonSubtype.value = 'vaultwarden'

  if (f?.name) {
    const stem = f.name
      .replace(/\.[^.]+$/, '')
      .replace(/-protected$/i, '')
      .replace(/[^a-zA-Z0-9._\- ]/g, '')
      .trim()
    targetName.value = stem || 'imported-vault'

    if (f.name.toLowerCase().endsWith('.json')) {
      try {
        const text = await f.text()
        const parsed = JSON.parse(text.replace(/^\uFEFF/, ''))
        if (parsed?.format === 'keewebxs-encrypted-json' && parsed?.encrypted === true) {
          jsonSubtype.value = 'protected'
        } else if (parsed?.encrypted === true) {
          jsonSubtype.value = 'encrypted-unsupported'
        }
      } catch {
        // let backend report parse error on submit
      }
    }
  } else {
    targetName.value = ''
  }
})

const normalizedFilename = computed(() => {
  const cleaned = targetName.value.trim().replace(/[^a-zA-Z0-9._\- ]/g, '').trim()
  if (!cleaned) return ''
  return cleaned.toLowerCase().endsWith('.kdbx') ? cleaned : `${cleaned}.kdbx`
})

const nameConflict = computed(() => {
  if (!normalizedFilename.value) return false
  const lower = normalizedFilename.value.toLowerCase()
  return props.existingVaults.some((v) => v.filename.toLowerCase() === lower)
})

const isProtectedJson = computed(
  () => detectedFormat.value === 'json' && jsonSubtype.value === 'protected'
)

const isUnsupportedEncryptedJson = computed(
  () => detectedFormat.value === 'json' && jsonSubtype.value === 'encrypted-unsupported'
)

const needsNewPassword = computed(() => {
  if (detectedFormat.value === 'csv') return true
  if (detectedFormat.value === 'json') {
    if (isUnsupportedEncryptedJson.value) return false
    if (isProtectedJson.value) return !useSamePassword.value
    return true
  }
  return false
})

const strength = computed(() => evaluatePasswordStrength(password.value))
const passwordsMatch = computed(
  () => confirmPassword.value.length === 0 || password.value === confirmPassword.value
)

const formatInfo = computed(() => {
  if (detectedFormat.value === 'kdbx') {
    return {
      label: 'KeePass (.kdbx)',
      color: 'success',
      icon: 'mdi-database-lock-outline',
      hint: 'Copies the .kdbx file directly into the data folder. You will unlock it with its existing password.',
    }
  }
  if (detectedFormat.value === 'json') {
    if (isProtectedJson.value) {
      return {
        label: 'KeeWebXS Protected JSON (.json)',
        color: 'primary',
        icon: 'mdi-file-lock-outline',
        hint: 'Decrypts an Argon2id + AES-256-GCM protected KeeWebXS JSON export and saves it as a new encrypted .kdbx vault.',
      }
    }
    if (isUnsupportedEncryptedJson.value) {
      return null
    }
    return {
      label: 'VaultWarden JSON (.json)',
      color: 'info',
      icon: 'mdi-code-json',
      hint: 'Imports folders, logins, cards, notes, and custom fields from an unencrypted VaultWarden/Bitwarden JSON export into a new encrypted .kdbx vault.',
    }
  }
  if (detectedFormat.value === 'csv') {
    return {
      label: 'CSV Passwords (.csv)',
      color: 'secondary',
      icon: 'mdi-file-delimited-outline',
      hint: 'Imports entries from VaultWarden, KeePass, Chrome/Firefox, or standard CSV into a new encrypted .kdbx vault.',
    }
  }
  return null
})

const canSubmit = computed(() => {
  if (!file.value || !detectedFormat.value || detectedFormat.value === 'unsupported') return false
  if (isUnsupportedEncryptedJson.value) return false
  if (!normalizedFilename.value || nameConflict.value) return false
  if (isProtectedJson.value && !exportPassword.value) return false
  if (needsNewPassword.value) {
    if (!password.value || password.value !== confirmPassword.value) return false
  }
  return !loading.value
})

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

async function handleImport() {
  if (!canSubmit.value || !file.value) return
  loading.value = true
  error.value = ''
  try {
    const contentBase64 = await fileToBase64(file.value)
    const vaultMasterPassword = isProtectedJson.value
      ? useSamePassword.value
        ? exportPassword.value
        : password.value
      : needsNewPassword.value
        ? password.value
        : undefined

    const result = await importVault({
      originalFilename: file.value.name,
      targetFilename: normalizedFilename.value,
      password: vaultMasterPassword,
      exportPassword: isProtectedJson.value ? exportPassword.value : undefined,
      contentBase64,
    })

    if (result.format === 'kdbx') {
      emit('imported-kdbx', result)
    } else {
      emit('imported-unlocked', result)
    }
  } catch (err) {
    error.value = err.message || 'Import failed.'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <VaultPageShell
    title="Import Vault"
    subtitle="Supported formats: .kdbx, .json (VaultWarden or KeeWebXS Protected), and .csv"
    icon="mdi-file-import-outline"
    icon-color="secondary"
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

    <v-form @submit.prevent="handleImport">
      <v-file-input
        v-model="selectedFileInput"
        label="Select file (.kdbx, .json, .csv)"
        accept=".kdbx,.json,.csv"
        prepend-icon=""
        prepend-inner-icon="mdi-paperclip"
        show-size
        clearable
        :disabled="loading"
        class="mb-2"
      />

      <!-- Unsupported extension error -->
      <v-alert
        v-if="detectedFormat === 'unsupported'"
        type="warning"
        variant="tonal"
        density="compact"
        rounded="lg"
        class="mb-4"
      >
        Unsupported file extension. Please choose a <strong>.kdbx</strong>, <strong>.json</strong>,
        or <strong>.csv</strong> file.
      </v-alert>

      <!-- Unsupported encrypted VaultWarden JSON error -->
      <v-alert
        v-if="isUnsupportedEncryptedJson"
        type="warning"
        variant="tonal"
        density="compact"
        rounded="lg"
        class="mb-4"
      >
        Encrypted VaultWarden/Bitwarden JSON exports are not supported. Export as unencrypted JSON from
        VaultWarden, or use a <strong>KeeWebXS Protected JSON</strong> file.
      </v-alert>

      <!-- Detected Format Info -->
      <v-card v-if="formatInfo" variant="tonal" :color="formatInfo.color" class="pa-3 mb-4">
        <div class="d-flex align-center ga-2 mb-1">
          <v-icon :icon="formatInfo.icon" size="18" />
          <span class="text-subtitle-2 font-weight-bold">{{ formatInfo.label }}</span>
        </div>
        <div class="text-caption">{{ formatInfo.hint }}</div>
      </v-card>

      <!-- Target Vault Name -->
      <v-text-field
        v-if="formatInfo"
        v-model="targetName"
        label="Save in data/ as *"
        suffix=".kdbx"
        prepend-inner-icon="mdi-database-outline"
        :disabled="loading"
        :error-messages="nameConflict ? 'A vault with this name already exists. Pick another name.' : ''"
        class="mb-3"
      />

      <!-- Protected JSON Decryption Password -->
      <template v-if="isProtectedJson">
        <v-text-field
          v-model="exportPassword"
          :type="showExportPassword ? 'text' : 'password'"
          label="Protected JSON Password *"
          prepend-inner-icon="mdi-file-key-outline"
          autocomplete="current-password"
          :disabled="loading"
          class="mb-2"
        >
          <template #append-inner>
            <v-btn
              :icon="showExportPassword ? 'mdi-eye-off-outline' : 'mdi-eye-outline'"
              variant="text"
              size="small"
              density="compact"
              tabindex="-1"
              @click="showExportPassword = !showExportPassword"
            />
          </template>
        </v-text-field>

        <v-switch
          v-model="useSamePassword"
          label="Use same password for new .kdbx vault"
          color="primary"
          inset
          density="compact"
          hide-details
          class="mb-3"
          :disabled="loading"
        />
      </template>

      <!-- Master Password (for unencrypted JSON, CSV, or protected JSON with custom master password) -->
      <template v-if="needsNewPassword">
        <v-text-field
          v-model="password"
          :type="showPassword ? 'text' : 'password'"
          label="New Vault Master Password *"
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
          class="mb-4"
        />
      </template>

      <v-btn
        type="submit"
        color="primary"
        variant="flat"
        size="large"
        block
        prepend-icon="mdi-file-import-outline"
        :disabled="!canSubmit"
        :loading="loading"
      >
        {{
          detectedFormat === 'kdbx'
            ? 'Copy to data/ & Unlock'
            : isProtectedJson
              ? 'Decrypt & Import Vault'
              : 'Import & Create Vault'
        }}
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
          prepend-icon="mdi-plus"
          @click="$emit('go-create')"
        >
          Create New
        </v-btn>
      </div>
    </template>
  </VaultPageShell>
</template>
