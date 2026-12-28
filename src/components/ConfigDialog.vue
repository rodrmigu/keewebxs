<script setup>
import { ref, computed, watch } from 'vue'
import {
  fetchServerConfig,
  saveServerConfig,
  exportProtectedJson,
} from '../api/vaultApi'
import { evaluatePasswordStrength, generateStrongPassword } from '../utils/password'

const props = defineProps({
  modelValue: {
    type: Boolean,
    required: true,
  },
  config: {
    type: Object,
    required: true,
  },
  isDark: {
    type: Boolean,
    required: true,
  },
  isMobile: {
    type: Boolean,
    default: true,
  },
  totalEntries: {
    type: Number,
    default: 0,
  },
  totalDirectories: {
    type: Number,
    default: 0,
  },
  vaultMeta: {
    type: Object,
    default: null,
  },
  sessionToken: {
    type: String,
    default: '',
  },
  appVersion: {
    type: String,
    default: '',
  },
})

const emit = defineEmits([
  'update:modelValue',
  'toggle-theme',
  'update-config',
  'lock-vault',
  'notify',
])

const autoLockOptions = [
  { title: '1 minute', value: 1 },
  { title: '5 minutes', value: 5 },
  { title: '15 minutes', value: 15 },
  { title: '30 minutes', value: 30 },
  { title: 'Never', value: 0 },
]

const clipboardOptions = [
  { title: '15 seconds', value: 15 },
  { title: '30 seconds', value: 30 },
  { title: '60 seconds', value: 60 },
  { title: 'Disabled', value: 0 },
]

const tlsModeOptions = [
  { title: 'Disabled — HTTP (recommended behind Caddy)', value: 'none' },
  { title: 'TLS 1.3 — Self-signed (auto-generated local cert)', value: 'self-signed' },
  { title: 'TLS 1.3 — Custom certificate (cert & key files)', value: 'custom' },
]

// Protected JSON Export state
const exportPassword = ref('')
const exportConfirm = ref('')
const showExportPassword = ref(false)
const exporting = ref(false)
const exportError = ref('')

const exportStrength = computed(() => evaluatePasswordStrength(exportPassword.value))
const exportPasswordsMatch = computed(
  () => exportConfirm.value.length === 0 || exportPassword.value === exportConfirm.value
)
const canExport = computed(
  () =>
    exportPassword.value.length > 0 &&
    exportPassword.value === exportConfirm.value &&
    !exporting.value
)

// Server TLS 1.3 state
const tlsLoading = ref(false)
const tlsSaving = ref(false)
const tlsError = ref('')
const tlsWarning = ref('')
const activeTlsMode = ref('none')
const restartRequired = ref(false)
const tlsForm = ref({
  mode: 'none',
  certPath: '',
  keyPath: '',
  hosts: '',
})

const activeTlsLabel = computed(() => {
  if (activeTlsMode.value === 'self-signed') return 'TLS 1.3 • Self-signed'
  if (activeTlsMode.value === 'custom') return 'TLS 1.3 • Custom cert'
  return 'HTTP (No TLS)'
})

const canSaveTls = computed(() => {
  if (tlsSaving.value || tlsLoading.value) return false
  if (tlsForm.value.mode === 'custom') {
    return Boolean(tlsForm.value.certPath.trim() && tlsForm.value.keyPath.trim())
  }
  return true
})

async function loadTlsConfig() {
  if (!props.sessionToken) return
  tlsLoading.value = true
  tlsError.value = ''
  tlsWarning.value = ''
  try {
    const res = await fetchServerConfig(props.sessionToken)
    tlsForm.value = {
      mode: res.tls?.mode || 'none',
      certPath: res.tls?.certPath || '',
      keyPath: res.tls?.keyPath || '',
      hosts: res.tls?.hosts || '',
    }
    activeTlsMode.value = res.activeTlsMode || 'none'
    restartRequired.value = Boolean(res.restartRequired)
  } catch (err) {
    tlsError.value = err.message || 'Could not load server TLS configuration.'
  } finally {
    tlsLoading.value = false
  }
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      exportPassword.value = ''
      exportConfirm.value = ''
      showExportPassword.value = false
      exportError.value = ''
      loadTlsConfig()
    }
  }
)

function updateField(key, value) {
  emit('update-config', { ...props.config, [key]: value })
}

function handleGenerateExportPassword() {
  const pw = generateStrongPassword()
  exportPassword.value = pw
  exportConfirm.value = pw
  showExportPassword.value = true
}

async function handleExportProtectedJson() {
  if (!canExport.value || !props.sessionToken) return
  exporting.value = true
  exportError.value = ''
  try {
    const res = await exportProtectedJson(props.sessionToken, exportPassword.value)
    const blob = new Blob([res.content], { type: 'application/json;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = res.filename || 'vault-protected.json'
    document.body.appendChild(a)
    a.click()
    document.body.removeChild(a)
    URL.revokeObjectURL(url)

    exportPassword.value = ''
    exportConfirm.value = ''
    showExportPassword.value = false
    emit('notify', { text: `Exported ${res.filename}`, color: 'success' })
  } catch (err) {
    exportError.value = err.message || 'Failed to export protected JSON.'
  } finally {
    exporting.value = false
  }
}

async function handleSaveTls() {
  if (!canSaveTls.value || !props.sessionToken) return
  tlsSaving.value = true
  tlsError.value = ''
  tlsWarning.value = ''
  try {
    const res = await saveServerConfig(props.sessionToken, tlsForm.value)
    tlsForm.value = {
      mode: res.tls?.mode || 'none',
      certPath: res.tls?.certPath || '',
      keyPath: res.tls?.keyPath || '',
      hosts: res.tls?.hosts || '',
    }
    activeTlsMode.value = res.activeTlsMode || 'none'
    restartRequired.value = Boolean(res.restartRequired)
    tlsWarning.value = res.warning || ''
    emit('notify', {
      text: restartRequired.value
        ? 'TLS settings saved. Restart container or service to apply.'
        : 'TLS settings saved.',
      color: 'success',
    })
  } catch (err) {
    tlsError.value = err.message || 'Failed to save TLS settings.'
  } finally {
    tlsSaving.value = false
  }
}
</script>

<template>
  <v-dialog
    :model-value="modelValue"
    @update:model-value="$emit('update:modelValue', $event)"
    :fullscreen="isMobile"
    max-width="520"
    transition="dialog-bottom-transition"
    scrollable
  >
    <v-card :rounded="isMobile ? '0' : 'xl'">
      <v-toolbar color="surface" class="border-b">
        <v-btn
          icon="mdi-close"
          @click="$emit('update:modelValue', false)"
        />
        <v-toolbar-title class="text-subtitle-1 font-weight-bold">
          Configuration
        </v-toolbar-title>
      </v-toolbar>

      <v-card-text class="pa-4">
        <!-- Appearance -->
        <div class="text-overline text-primary font-weight-bold mb-1">
          Appearance
        </div>
        <v-card variant="tonal" class="mb-4">
          <v-list bg-color="transparent" lines="two">
            <v-list-item
              prepend-icon="mdi-theme-light-dark"
              title="Dark Theme"
              subtitle="Easier on the eyes in low light"
            >
              <template #append>
                <v-switch
                  :model-value="isDark"
                  color="primary"
                  hide-details
                  inset
                  @update:model-value="$emit('toggle-theme')"
                />
              </template>
            </v-list-item>

            <v-divider />

            <v-list-item
              prepend-icon="mdi-menu-open"
              title="Auto-collapse Directories"
              subtitle="Close left panel after selecting a directory"
            >
              <template #append>
                <v-switch
                  :model-value="config.autoCollapseDrawer"
                  color="primary"
                  hide-details
                  inset
                  @update:model-value="updateField('autoCollapseDrawer', $event)"
                />
              </template>
            </v-list-item>

            <v-divider />

            <v-list-item
              prepend-icon="mdi-shield-check-outline"
              title="Show Password Strength"
              subtitle="Display strength indicator on password items"
            >
              <template #append>
                <v-switch
                  :model-value="config.showStrength"
                  color="primary"
                  hide-details
                  inset
                  @update:model-value="updateField('showStrength', $event)"
                />
              </template>
            </v-list-item>
          </v-list>
        </v-card>

        <!-- Security -->
        <div class="text-overline text-primary font-weight-bold mb-1">
          Security
        </div>
        <v-card variant="tonal" class="pa-4 mb-4">
          <v-select
            :model-value="config.autoLockMinutes"
            :items="autoLockOptions"
            label="Auto-lock Vault"
            prepend-inner-icon="mdi-lock-clock"
            class="mb-3"
            hide-details
            @update:model-value="updateField('autoLockMinutes', $event)"
          />

          <v-select
            :model-value="config.clipboardClearSeconds"
            :items="clipboardOptions"
            label="Clear Clipboard After Copy"
            prepend-inner-icon="mdi-clipboard-clock-outline"
            hide-details
            @update:model-value="updateField('clipboardClearSeconds', $event)"
          />
        </v-card>

        <!-- Protected JSON Export -->
        <div class="text-overline text-primary font-weight-bold mb-1">
          Export Protected JSON
        </div>
        <v-card variant="tonal" class="pa-4 mb-4">
          <div class="text-caption text-medium-emphasis mb-3">
            Exports all vault entries and folders into an encrypted JSON file (Argon2id + AES-256-GCM) that can be imported back into KeeWebXS.
          </div>

          <v-alert
            v-if="exportError"
            type="error"
            variant="tonal"
            density="compact"
            rounded="lg"
            class="mb-3"
          >
            {{ exportError }}
          </v-alert>

          <v-text-field
            v-model="exportPassword"
            :type="showExportPassword ? 'text' : 'password'"
            label="Protection Password *"
            prepend-inner-icon="mdi-file-lock-outline"
            density="compact"
            autocomplete="new-password"
            :disabled="exporting"
            class="mb-1"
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
              <v-btn
                icon="mdi-auto-fix"
                variant="text"
                size="small"
                color="primary"
                density="compact"
                tabindex="-1"
                title="Generate password (global rules)"
                @click="handleGenerateExportPassword"
              />
            </template>
          </v-text-field>

          <div v-if="exportPassword" class="d-flex align-center ga-2 mb-3 px-1">
            <v-progress-linear
              :model-value="exportStrength.score"
              :color="exportStrength.color"
              height="4"
              rounded
              class="flex-grow-1"
            />
            <span class="text-caption" :class="`text-${exportStrength.color}`">
              {{ exportStrength.label }}
            </span>
          </div>
          <div v-else class="mb-2" />

          <v-text-field
            v-model="exportConfirm"
            :type="showExportPassword ? 'text' : 'password'"
            label="Confirm Protection Password *"
            prepend-inner-icon="mdi-lock-check-outline"
            density="compact"
            autocomplete="new-password"
            :disabled="exporting"
            :error-messages="!exportPasswordsMatch ? 'Passwords do not match.' : ''"
            class="mb-3"
          />

          <v-btn
            color="primary"
            variant="flat"
            block
            prepend-icon="mdi-download-lock-outline"
            :disabled="!canExport"
            :loading="exporting"
            @click="handleExportProtectedJson"
          >
            Export Protected JSON
          </v-btn>
        </v-card>

        <!-- Server & TLS 1.3 -->
        <div class="text-overline text-primary font-weight-bold mb-1">
          Server &amp; TLS 1.3 (Optional)
        </div>
        <v-card variant="tonal" class="pa-4 mb-4">
          <div class="d-flex justify-space-between align-center mb-3">
            <span class="text-body-2 text-medium-emphasis">Currently Active</span>
            <v-chip
              size="x-small"
              :color="activeTlsMode === 'none' ? 'default' : 'success'"
              variant="tonal"
            >
              {{ activeTlsLabel }}
            </v-chip>
          </div>

          <v-alert
            v-if="tlsError"
            type="error"
            variant="tonal"
            density="compact"
            rounded="lg"
            class="mb-3"
          >
            {{ tlsError }}
          </v-alert>

          <v-alert
            v-if="tlsWarning"
            type="warning"
            variant="tonal"
            density="compact"
            rounded="lg"
            class="mb-3"
          >
            {{ tlsWarning }}
          </v-alert>

          <v-alert
            v-if="restartRequired"
            type="info"
            variant="tonal"
            density="compact"
            rounded="lg"
            class="mb-3"
          >
            TLS configuration saved. Restart your Docker container
            (<code class="mono-text">docker compose restart</code>) or systemd service
            (<code class="mono-text">sudo systemctl restart keewebxs</code>) to apply changes.
          </v-alert>

          <v-select
            v-model="tlsForm.mode"
            :items="tlsModeOptions"
            label="TLS 1.3 Mode"
            prepend-inner-icon="mdi-shield-lock-outline"
            density="compact"
            :disabled="tlsLoading || tlsSaving"
            hide-details
            class="mb-3"
          />

          <template v-if="tlsForm.mode === 'self-signed'">
            <v-text-field
              v-model="tlsForm.hosts"
              label="Extra Hostnames / IPs (optional)"
              placeholder="e.g. 192.168.1.50, keewebxs.local"
              prepend-inner-icon="mdi-lan"
              density="compact"
              :disabled="tlsLoading || tlsSaving"
              hint="Comma-separated SANs added to the auto-generated certificate in data/.tls/"
              persistent-hint
              class="mb-3"
            />
          </template>

          <template v-else-if="tlsForm.mode === 'custom'">
            <v-text-field
              v-model="tlsForm.certPath"
              label="Certificate Path (.pem / .crt) *"
              placeholder="/app/certs/cert.pem"
              prepend-inner-icon="mdi-certificate-outline"
              density="compact"
              :disabled="tlsLoading || tlsSaving"
              class="mb-3"
            />
            <v-text-field
              v-model="tlsForm.keyPath"
              label="Private Key Path (.pem / .key) *"
              placeholder="/app/certs/key.pem"
              prepend-inner-icon="mdi-key-outline"
              density="compact"
              :disabled="tlsLoading || tlsSaving"
              class="mb-3"
            />
          </template>

          <div v-else class="text-caption text-medium-emphasis mb-3">
            Keep TLS disabled if you terminate HTTPS in Caddy or another reverse proxy.
          </div>

          <v-btn
            color="secondary"
            variant="tonal"
            block
            prepend-icon="mdi-content-save-outline"
            :disabled="!canSaveTls"
            :loading="tlsSaving"
            @click="handleSaveTls"
          >
            Save TLS Settings
          </v-btn>
        </v-card>

        <!-- Vault Info -->
        <div class="text-overline text-primary font-weight-bold mb-1">
          Vault &amp; App Information
        </div>
        <v-card variant="tonal" class="pa-4 mb-4">
          <div class="d-flex justify-space-between align-center mb-2">
            <span class="text-body-2 text-medium-emphasis">Database</span>
            <span class="text-body-2 font-weight-medium mono-text">
              {{ vaultMeta?.filename || '—' }}
            </span>
          </div>
          <div class="d-flex justify-space-between align-center mb-2">
            <span class="text-body-2 text-medium-emphasis">Format</span>
            <v-chip size="x-small" color="success" variant="tonal">
              {{ vaultMeta ? `${vaultMeta.version} • ${vaultMeta.kdf}` : 'KDBX' }}
            </v-chip>
          </div>
          <div class="d-flex justify-space-between align-center mb-2">
            <span class="text-body-2 text-medium-emphasis">Directories</span>
            <span class="text-body-2 font-weight-medium">{{ totalDirectories }}</span>
          </div>
          <div class="d-flex justify-space-between align-center mb-2">
            <span class="text-body-2 text-medium-emphasis">Stored Passwords</span>
            <span class="text-body-2 font-weight-medium">{{ totalEntries }}</span>
          </div>
          <div class="d-flex justify-space-between align-center">
            <span class="text-body-2 text-medium-emphasis">Version</span>
            <span class="text-body-2 font-weight-medium mono-text">
              v{{ appVersion || '0.1.0-alpha.1' }}
            </span>
          </div>
        </v-card>

        <v-btn
          color="warning"
          variant="tonal"
          block
          prepend-icon="mdi-lock-outline"
          @click="$emit('lock-vault')"
        >
          Lock Vault
        </v-btn>
      </v-card-text>
    </v-card>
  </v-dialog>
</template>
