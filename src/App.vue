<script setup>
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { useDisplay, useTheme } from 'vuetify'
import {
  fetchHealth,
  fetchVaults,
  lockVault,
  createEntry,
  updateEntry,
  toggleEntryFavorite,
  deleteEntry,
  createDirectory,
  updateDirectory,
  deleteDirectory,
} from './api/vaultApi'
import OpenVaultPage from './components/OpenVaultPage.vue'
import UnlockVaultPage from './components/UnlockVaultPage.vue'
import CreateVaultPage from './components/CreateVaultPage.vue'
import ImportVaultPage from './components/ImportVaultPage.vue'
import DirectoryDrawer from './components/DirectoryDrawer.vue'
import PasswordList from './components/PasswordList.vue'
import PasswordDetailDialog from './components/PasswordDetailDialog.vue'
import EntryFormDialog from './components/EntryFormDialog.vue'
import ConfigDialog from './components/ConfigDialog.vue'
import AddDirectoryDialog from './components/AddDirectoryDialog.vue'
import EditDirectoryDialog from './components/EditDirectoryDialog.vue'
import DeleteDirectoryDialog from './components/DeleteDirectoryDialog.vue'
import PasswordGeneratorDialog from './components/PasswordGeneratorDialog.vue'

const LAST_VAULT_KEY = 'keewebxs_last_vault'
const CONFIG_KEY = 'keewebxs_config'
const THEME_KEY = 'keewebxs_theme'

const { smAndDown } = useDisplay()
const theme = useTheme()

const isMobile = computed(() => smAndDown.value)
const isDark = computed(() => theme.global.current.value.dark)

// Safe localStorage helpers (protects Safari private mode / restricted WebViews)
function safeGetStorage(key, fallback = '') {
  try {
    const val = localStorage.getItem(key)
    return val !== null ? val : fallback
  } catch {
    return fallback
  }
}

// Restore saved theme & config
const savedTheme = safeGetStorage(THEME_KEY)
if (savedTheme === 'vaultDark' || savedTheme === 'vaultLight') {
  theme.global.name.value = savedTheme
}

// Keep browser / Android PWA status bar color synced with the active theme
watch(
  isDark,
  (dark) => {
    const meta = document.querySelector('meta[name="theme-color"]')
    if (meta) {
      meta.setAttribute('content', dark ? '#161b22' : '#ffffff')
    }
  },
  { immediate: true }
)

function loadConfig() {
  try {
    const raw = localStorage.getItem(CONFIG_KEY)
    if (raw) {
      return {
        autoCollapseDrawer: true,
        showStrength: true,
        autoLockMinutes: 5,
        clipboardClearSeconds: 30,
        ...JSON.parse(raw),
      }
    }
  } catch {
    // ignore invalid localStorage
  }
  return {
    autoCollapseDrawer: true,
    showStrength: true,
    autoLockMinutes: 5,
    clipboardClearSeconds: 30,
  }
}

// Page / Navigation state: 'loading' | 'open' | 'unlock' | 'create' | 'import' | 'vault'
const currentView = ref('loading')
const previousAuthView = ref('open')
const vaults = ref([])
const vaultsLoading = ref(false)
const lastOpened = ref(safeGetStorage(LAST_VAULT_KEY, ''))
const selectedVaultFilename = ref('')
const loadError = ref('')
const appVersion = ref(typeof __APP_VERSION__ !== 'undefined' ? __APP_VERSION__ : '0.1.0-alpha.1')

// Active unlocked session state
const sessionToken = ref('')
const vaultMeta = ref(null)
const directories = ref([])
const entries = ref([])
const selectedDirectoryId = ref('all')
const search = ref('')

// Left panel drawer state
const drawer = ref(!smAndDown.value)
watch(smAndDown, (mobile) => {
  drawer.value = !mobile
})

// Configuration state
const config = ref(loadConfig())
watch(
  config,
  (val) => {
    try {
      localStorage.setItem(CONFIG_KEY, JSON.stringify(val))
    } catch {
      // ignore storage quota issues
    }
    resetAutoLockTimer()
  },
  { deep: true }
)

// Dialog states
const configOpen = ref(false)
const generatorOpen = ref(false)
const generatorSelectCallback = ref(null)
const addDirectoryOpen = ref(false)
const editDirectoryOpen = ref(false)
const deleteDirectoryOpen = ref(false)
const targetDirectory = ref(null)
const detailOpen = ref(false)
const formOpen = ref(false)
const selectedEntry = ref(null)
const editingEntry = ref(null)

// Snackbar notification state
const snackbar = ref({
  show: false,
  text: '',
  color: 'primary',
})

function notify(text, color = 'primary') {
  snackbar.value = { show: true, text, color }
}

// Auto-lock & clipboard timers
let autoLockTimer = null
let clipboardClearTimer = null

function clearAutoLockTimer() {
  if (autoLockTimer) {
    clearTimeout(autoLockTimer)
    autoLockTimer = null
  }
}

function resetAutoLockTimer() {
  clearAutoLockTimer()
  if (currentView.value !== 'vault') return
  const minutes = Number(config.value.autoLockMinutes || 0)
  if (minutes <= 0) return
  autoLockTimer = setTimeout(() => {
    handleLockVault('Vault auto-locked due to inactivity.')
  }, minutes * 60 * 1000)
}

function handleUserActivity() {
  if (currentView.value === 'vault') {
    resetAutoLockTimer()
  }
}

// Startup discovery logic
async function refreshVaults({ applyStartupRouting = false } = {}) {
  vaultsLoading.value = true
  loadError.value = ''
  try {
    const list = await fetchVaults()
    vaults.value = list

    if (applyStartupRouting) {
      if (list.length === 0) {
        selectedVaultFilename.value = ''
        currentView.value = 'open'
      } else {
        const lastExists =
          lastOpened.value && list.some((v) => v.filename === lastOpened.value)
        if (lastExists) {
          selectedVaultFilename.value = lastOpened.value
          currentView.value = 'unlock'
        } else if (list.length === 1) {
          selectedVaultFilename.value = list[0].filename
          currentView.value = 'unlock'
        } else {
          selectedVaultFilename.value = ''
          currentView.value = 'open'
        }
      }
    }
  } catch (err) {
    loadError.value = err.message || 'Could not reach the local server.'
    if (applyStartupRouting) {
      currentView.value = 'open'
    }
  } finally {
    vaultsLoading.value = false
  }
}

async function loadServerHealth() {
  try {
    const info = await fetchHealth()
    if (info?.version) appVersion.value = info.version
  } catch {
    // fallback to build-time __APP_VERSION__
  }
}

onMounted(() => {
  loadServerHealth()
  refreshVaults({ applyStartupRouting: true })
  window.addEventListener('pointerdown', handleUserActivity, { passive: true })
  window.addEventListener('keydown', handleUserActivity, { passive: true })
})

onUnmounted(() => {
  clearAutoLockTimer()
  if (clipboardClearTimer) clearTimeout(clipboardClearTimer)
  window.removeEventListener('pointerdown', handleUserActivity)
  window.removeEventListener('keydown', handleUserActivity)
})

// Page transitions
function goOpen() {
  previousAuthView.value = 'open'
  currentView.value = 'open'
  refreshVaults()
}

function goUnlock(filename) {
  selectedVaultFilename.value = filename
  previousAuthView.value = 'unlock'
  currentView.value = 'unlock'
}

function goCreate() {
  if (currentView.value === 'open' || currentView.value === 'unlock') {
    previousAuthView.value = currentView.value
  }
  currentView.value = 'create'
}

function goImport() {
  if (currentView.value === 'open' || currentView.value === 'unlock') {
    previousAuthView.value = currentView.value
  }
  currentView.value = 'import'
}

function goBackFromAuth() {
  if (
    previousAuthView.value === 'unlock' &&
    selectedVaultFilename.value &&
    vaults.value.some((v) => v.filename === selectedVaultFilename.value)
  ) {
    currentView.value = 'unlock'
  } else {
    goOpen()
  }
}

function applyVaultPayload(vault) {
  vaultMeta.value = vault.meta
  directories.value = vault.directories || []
  entries.value = vault.entries || []
  if (selectedEntry.value) {
    selectedEntry.value = entries.value.find((e) => e.id === selectedEntry.value.id) || null
    if (!selectedEntry.value) detailOpen.value = false
  }
}

function enterUnlockedVault(result, message = '') {
  sessionToken.value = result.token
  applyVaultPayload(result.vault)
  const fname = result.vault.meta.filename
  selectedVaultFilename.value = fname
  lastOpened.value = fname
  try {
    localStorage.setItem(LAST_VAULT_KEY, fname)
  } catch {
    // ignore storage errors
  }
  selectedDirectoryId.value = 'all'
  search.value = ''
  drawer.value = !isMobile.value
  currentView.value = 'vault'
  resetAutoLockTimer()
  refreshVaults()
  if (message) {
    notify(message, 'success')
  }
}

function handleUnlocked(result) {
  enterUnlockedVault(result, `Unlocked ${result.vault.meta.filename}`)
}

function handleCreated(result) {
  enterUnlockedVault(result, `Vault "${result.vault.meta.filename}" created`)
}

async function handleImportedKdbx(result) {
  await refreshVaults()
  selectedVaultFilename.value = result.filename
  currentView.value = 'unlock'
  notify(`Copied "${result.filename}" to data/. Enter password to unlock.`, 'success')
}

function handleImportedUnlocked(result) {
  const count = result.stats?.entries ?? result.vault?.entries?.length ?? 0
  enterUnlockedVault(
    result,
    `Imported ${count} ${count === 1 ? 'entry' : 'entries'} into ${result.filename}`
  )
}

async function handleLockVault(reason = 'Vault locked') {
  clearAutoLockTimer()
  const token = sessionToken.value
  const fname = vaultMeta.value?.filename || selectedVaultFilename.value
  sessionToken.value = ''
  vaultMeta.value = null
  directories.value = []
  entries.value = []
  selectedEntry.value = null
  editingEntry.value = null
  detailOpen.value = false
  formOpen.value = false
  configOpen.value = false
  generatorOpen.value = false
  generatorSelectCallback.value = null
  addDirectoryOpen.value = false
  editDirectoryOpen.value = false
  deleteDirectoryOpen.value = false
  targetDirectory.value = null

  if (token) {
    await lockVault(token)
  }
  await refreshVaults()

  if (fname && vaults.value.some((v) => v.filename === fname)) {
    selectedVaultFilename.value = fname
    currentView.value = 'unlock'
  } else {
    currentView.value = 'open'
  }
  if (reason) {
    notify(reason, 'info')
  }
}

function handleApiError(err, fallbackMsg) {
  if (err?.status === 401) {
    handleLockVault('Session expired. Please unlock your vault again.')
    return
  }
  notify(err?.message || fallbackMsg, 'error')
}

// Computed maps and filtered lists
const directoriesMap = computed(() => {
  const map = {}
  for (const dir of directories.value) {
    map[dir.id] = dir
  }
  return map
})

const rootDirectories = computed(() =>
  directories.value.filter((d) => !d.parentId && !d.isRoot)
)

const favoriteCount = computed(() => entries.value.filter((e) => e.favorite).length)

function getDescendantDirectoryIds(rootId) {
  const ids = new Set([rootId])
  let added = true
  while (added) {
    added = false
    for (const dir of directories.value) {
      if (dir.parentId && ids.has(dir.parentId) && !ids.has(dir.id)) {
        ids.add(dir.id)
        added = true
      }
    }
  }
  return ids
}

const entryCounts = computed(() => {
  const counts = {}
  for (const dir of directories.value) {
    counts[dir.id] = 0
  }
  for (const entry of entries.value) {
    let currId = entry.directoryId
    const visited = new Set()
    while (currId && !visited.has(currId)) {
      visited.add(currId)
      if (counts[currId] !== undefined) {
        counts[currId] += 1
      }
      currId = directoriesMap.value[currId]?.parentId || null
    }
  }
  return counts
})

const activeDirectoryTitle = computed(() => {
  if (selectedDirectoryId.value === 'all') return 'All Passwords'
  if (selectedDirectoryId.value === 'favorites') return 'Favorites'
  return directoriesMap.value[selectedDirectoryId.value]?.name || 'Vault'
})

const filteredEntries = computed(() => {
  const query = (search.value || '').trim().toLowerCase()
  const allowedDirIds =
    selectedDirectoryId.value !== 'all' && selectedDirectoryId.value !== 'favorites'
      ? getDescendantDirectoryIds(selectedDirectoryId.value)
      : null

  return entries.value.filter((entry) => {
    if (selectedDirectoryId.value === 'favorites') {
      if (!entry.favorite) return false
    } else if (allowedDirIds) {
      if (!allowedDirIds.has(entry.directoryId)) return false
    }

    if (!query) return true
    return (
      entry.title.toLowerCase().includes(query) ||
      (entry.username || '').toLowerCase().includes(query) ||
      (entry.url || '').toLowerCase().includes(query) ||
      (entry.notes || '').toLowerCase().includes(query)
    )
  })
})

// Vault UI actions
function handleSelectDirectory(id) {
  selectedDirectoryId.value = id
  if (isMobile.value && config.value.autoCollapseDrawer) {
    drawer.value = false
  }
}

function toggleTheme() {
  const next = isDark.value ? 'vaultLight' : 'vaultDark'
  theme.global.name.value = next
  try {
    localStorage.setItem(THEME_KEY, next)
  } catch {
    // ignore storage errors
  }
}

async function writeTextToClipboard(value) {
  if (navigator.clipboard && window.isSecureContext) {
    await navigator.clipboard.writeText(value)
    return
  }
  const textarea = document.createElement('textarea')
  textarea.value = value
  textarea.style.position = 'fixed'
  textarea.style.opacity = '0'
  document.body.appendChild(textarea)
  textarea.focus()
  textarea.select()
  document.execCommand('copy')
  document.body.removeChild(textarea)
}

async function copyToClipboard({ label, value }) {
  try {
    await writeTextToClipboard(value)
    if (clipboardClearTimer) {
      clearTimeout(clipboardClearTimer)
      clipboardClearTimer = null
    }
    const clearSec = Number(config.value.clipboardClearSeconds || 0)
    if (label === 'Password' && clearSec > 0) {
      clipboardClearTimer = setTimeout(() => {
        writeTextToClipboard('').catch(() => {})
      }, clearSec * 1000)
    }
    const suffix = label === 'Password' && clearSec > 0 ? ` (clears in ${clearSec}s)` : ''
    notify(`${label} copied${suffix}`, 'success')
  } catch {
    notify(`Could not copy ${label.toLowerCase()}`, 'error')
  }
}

function openEntryDetail(entry) {
  selectedEntry.value = entry
  detailOpen.value = true
}

function openNewEntry() {
  editingEntry.value = null
  formOpen.value = true
}

function openEditEntry(entry) {
  detailOpen.value = false
  editingEntry.value = entry
  formOpen.value = true
}

function openGeneratorStandalone() {
  generatorSelectCallback.value = null
  generatorOpen.value = true
}

function openGeneratorPicker(callback) {
  generatorSelectCallback.value = typeof callback === 'function' ? callback : null
  generatorOpen.value = true
}

function handleUseGeneratedPassword(password) {
  if (typeof generatorSelectCallback.value === 'function') {
    generatorSelectCallback.value(password)
  }
  generatorSelectCallback.value = null
}

async function handleSaveEntry(payload) {
  try {
    if (payload.id) {
      const res = await updateEntry(sessionToken.value, payload.id, payload)
      applyVaultPayload(res.vault)
      notify('Password updated & saved', 'success')
    } else {
      const res = await createEntry(sessionToken.value, payload)
      applyVaultPayload(res.vault)
      notify('Password saved to vault', 'success')
    }
  } catch (err) {
    handleApiError(err, 'Could not save entry.')
  }
}

async function handleToggleFavorite(entry) {
  try {
    const res = await toggleEntryFavorite(sessionToken.value, entry.id)
    applyVaultPayload(res.vault)
  } catch (err) {
    handleApiError(err, 'Could not update favorite.')
  }
}

async function handleDeleteEntry(id) {
  try {
    const res = await deleteEntry(sessionToken.value, id)
    applyVaultPayload(res.vault)
    detailOpen.value = false
    selectedEntry.value = null
    notify('Password deleted', 'warning')
  } catch (err) {
    handleApiError(err, 'Could not delete entry.')
  }
}

const deleteTargetSubfolderCount = computed(() => {
  if (!targetDirectory.value) return 0
  return Math.max(0, getDescendantDirectoryIds(targetDirectory.value.id).size - 1)
})

function openEditDirectory(dir) {
  targetDirectory.value = dir
  editDirectoryOpen.value = true
}

function openDeleteDirectory(dir) {
  targetDirectory.value = dir
  deleteDirectoryOpen.value = true
}

async function handleCreateDirectory({ name, icon, parentId }) {
  try {
    const res = await createDirectory(sessionToken.value, { name, icon, parentId })
    applyVaultPayload(res.vault)
    if (res.id) {
      selectedDirectoryId.value = res.id
    }
    if (isMobile.value && config.value.autoCollapseDrawer) {
      drawer.value = false
    }
    notify(`Directory "${name}" created`, 'success')
  } catch (err) {
    handleApiError(err, 'Could not create directory.')
  }
}

async function handleRenameDirectory({ id, name, icon }) {
  try {
    const res = await updateDirectory(sessionToken.value, id, { name, icon })
    applyVaultPayload(res.vault)
    notify(`Folder renamed to "${name}"`, 'success')
  } catch (err) {
    handleApiError(err, 'Could not rename folder.')
  }
}

async function handleDeleteDirectory(dir) {
  try {
    const removedIds = getDescendantDirectoryIds(dir.id)
    const res = await deleteDirectory(sessionToken.value, dir.id)
    applyVaultPayload(res.vault)
    if (removedIds.has(selectedDirectoryId.value)) {
      selectedDirectoryId.value = 'all'
    }
    targetDirectory.value = null
    notify(`Folder "${dir.name}" and its contents deleted`, 'warning')
  } catch (err) {
    handleApiError(err, 'Could not delete folder.')
  }
}
</script>

<template>
  <v-app>
    <!-- Loading Screen -->
    <template v-if="currentView === 'loading'">
      <v-main class="bg-background">
        <div class="d-flex flex-column align-center justify-center fill-height pa-6">
          <v-progress-circular indeterminate color="primary" size="42" class="mb-3" />
          <div class="text-body-2 text-medium-emphasis">Scanning data folder...</div>
        </div>
      </v-main>
    </template>

    <!-- Open Page (No vaults OR Choose vault) -->
    <OpenVaultPage
      v-else-if="currentView === 'open'"
      :vaults="vaults"
      :last-opened="lastOpened"
      :loading="vaultsLoading"
      :error="loadError"
      :is-dark="isDark"
      :app-version="appVersion"
      @select-vault="goUnlock"
      @go-create="goCreate"
      @go-import="goImport"
      @refresh="refreshVaults()"
      @toggle-theme="toggleTheme"
    />

    <!-- Unlock Page -->
    <UnlockVaultPage
      v-else-if="currentView === 'unlock'"
      :filename="selectedVaultFilename"
      :vault-count="vaults.length"
      :is-dark="isDark"
      :app-version="appVersion"
      @unlocked="handleUnlocked"
      @go-open="goOpen"
      @go-create="goCreate"
      @go-import="goImport"
      @toggle-theme="toggleTheme"
    />

    <!-- Create Page -->
    <CreateVaultPage
      v-else-if="currentView === 'create'"
      :existing-vaults="vaults"
      :is-dark="isDark"
      :app-version="appVersion"
      :can-go-back="true"
      @created="handleCreated"
      @back="goBackFromAuth"
      @go-open="goOpen"
      @go-import="goImport"
      @toggle-theme="toggleTheme"
      @open-generator="openGeneratorPicker"
    />

    <!-- Import Page -->
    <ImportVaultPage
      v-else-if="currentView === 'import'"
      :existing-vaults="vaults"
      :is-dark="isDark"
      :app-version="appVersion"
      :can-go-back="true"
      @imported-kdbx="handleImportedKdbx"
      @imported-unlocked="handleImportedUnlocked"
      @back="goBackFromAuth"
      @go-open="goOpen"
      @go-create="goCreate"
      @toggle-theme="toggleTheme"
      @open-generator="openGeneratorPicker"
    />

    <!-- Unlocked Vault View -->
    <template v-else-if="currentView === 'vault'">
      <DirectoryDrawer
        v-model="drawer"
        :directories="directories"
        :selected-id="selectedDirectoryId"
        :entry-counts="entryCounts"
        :total-count="entries.length"
        :favorite-count="favoriteCount"
        :is-mobile="isMobile"
        :vault-filename="vaultMeta?.filename || selectedVaultFilename"
        :app-version="appVersion"
        @select="handleSelectDirectory"
        @open-generator="openGeneratorStandalone"
        @open-config="configOpen = true"
        @open-add-directory="addDirectoryOpen = true"
        @edit-directory="openEditDirectory"
        @delete-directory="openDeleteDirectory"
        @lock-vault="handleLockVault()"
      />

      <v-app-bar flat color="surface" class="border-b" density="comfortable">
        <v-app-bar-nav-icon
          :icon="drawer ? 'mdi-menu-open' : 'mdi-menu'"
          aria-label="Toggle directories panel"
          @click="drawer = !drawer"
        />

        <v-app-bar-title class="text-subtitle-1 font-weight-bold">
          <div class="d-flex align-center ga-2">
            <span class="text-truncate">{{ activeDirectoryTitle }}</span>
            <v-chip size="x-small" variant="tonal" color="primary">
              {{ filteredEntries.length }}
            </v-chip>
          </div>
        </v-app-bar-title>

        <template #append>
          <v-btn
            icon="mdi-lock-outline"
            variant="text"
            size="small"
            aria-label="Lock vault"
            title="Lock vault"
            @click="handleLockVault()"
          />
          <v-btn
            :icon="isDark ? 'mdi-weather-sunny' : 'mdi-weather-night'"
            variant="text"
            size="small"
            aria-label="Toggle theme"
            @click="toggleTheme"
          />
        </template>
      </v-app-bar>

      <v-main class="bg-background">
        <PasswordList
          :entries="filteredEntries"
          :directories-map="directoriesMap"
          v-model:search="search"
          :show-strength="config.showStrength"
          :active-title="activeDirectoryTitle"
          @select-entry="openEntryDetail"
          @copy-username="copyToClipboard({ label: 'Username', value: $event.username })"
          @copy-password="copyToClipboard({ label: 'Password', value: $event.password })"
          @add-entry="openNewEntry"
        />

        <v-fab
          icon="mdi-plus"
          color="primary"
          location="bottom end"
          app
          appear
          size="large"
          aria-label="Add new password"
          @click="openNewEntry"
        />
      </v-main>

      <PasswordDetailDialog
        v-model="detailOpen"
        :entry="selectedEntry"
        :directory-name="
          selectedEntry ? directoriesMap[selectedEntry.directoryId]?.name || 'General' : ''
        "
        :is-mobile="isMobile"
        @copy-text="copyToClipboard"
        @toggle-favorite="handleToggleFavorite"
        @edit="openEditEntry"
        @delete="handleDeleteEntry"
      />

      <EntryFormDialog
        v-model="formOpen"
        :entry="editingEntry"
        :directories="directories"
        :default-directory-id="selectedDirectoryId"
        :is-mobile="isMobile"
        @save="handleSaveEntry"
        @open-generator="openGeneratorPicker"
      />

      <ConfigDialog
        v-model="configOpen"
        :config="config"
        :is-dark="isDark"
        :is-mobile="isMobile"
        :total-entries="entries.length"
        :total-directories="directories.length"
        :vault-meta="vaultMeta"
        :session-token="sessionToken"
        :app-version="appVersion"
        @toggle-theme="toggleTheme"
        @update-config="config = $event"
        @lock-vault="handleLockVault()"
        @notify="notify($event.text, $event.color)"
      />

      <AddDirectoryDialog
        v-model="addDirectoryOpen"
        :root-directories="rootDirectories"
        @create="handleCreateDirectory"
      />

      <EditDirectoryDialog
        v-model="editDirectoryOpen"
        :directory="targetDirectory"
        @save="handleRenameDirectory"
      />

      <DeleteDirectoryDialog
        v-model="deleteDirectoryOpen"
        :directory="targetDirectory"
        :entry-count="targetDirectory ? entryCounts[targetDirectory.id] || 0 : 0"
        :subfolder-count="deleteTargetSubfolderCount"
        @confirm="handleDeleteDirectory"
      />
    </template>

    <!-- Global Password Generator Dialog -->
    <PasswordGeneratorDialog
      v-model="generatorOpen"
      :is-mobile="isMobile"
      :select-mode="Boolean(generatorSelectCallback)"
      @copy-text="copyToClipboard"
      @use-password="handleUseGeneratedPassword"
    />

    <!-- Feedback Snackbar -->
    <v-snackbar
      v-model="snackbar.show"
      :color="snackbar.color"
      :timeout="2600"
      location="bottom"
      rounded="pill"
    >
      {{ snackbar.text }}
    </v-snackbar>
  </v-app>
</template>
