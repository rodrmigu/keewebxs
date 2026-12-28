<script setup>
import { ref, computed } from 'vue'

const props = defineProps({
  modelValue: {
    type: Boolean,
    required: true,
  },
  directories: {
    type: Array,
    required: true,
  },
  selectedId: {
    type: String,
    required: true,
  },
  entryCounts: {
    type: Object,
    required: true,
  },
  totalCount: {
    type: Number,
    required: true,
  },
  favoriteCount: {
    type: Number,
    required: true,
  },
  isMobile: {
    type: Boolean,
    default: true,
  },
  vaultFilename: {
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
  'select',
  'open-generator',
  'open-config',
  'open-add-directory',
  'edit-directory',
  'delete-directory',
  'lock-vault',
])

const expandedParents = ref({})

const rootDirectories = computed(() =>
  props.directories.filter((d) => !d.parentId)
)

function getChildren(parentId) {
  return props.directories.filter((d) => d.parentId === parentId)
}

const visibleDirectories = computed(() => {
  const result = []
  function walk(parentId, depth) {
    const items = parentId === null ? rootDirectories.value : getChildren(parentId)
    for (const dir of items) {
      const children = getChildren(dir.id)
      result.push({ ...dir, depth, hasChildren: children.length > 0 })
      if (children.length > 0 && expandedParents.value[dir.id]) {
        walk(dir.id, depth + 1)
      }
    }
  }
  walk(null, 0)
  return result
})

function toggleParentExpand(id) {
  expandedParents.value[id] = !expandedParents.value[id]
}

function selectDirectory(id) {
  emit('select', id)
}

function collapseDrawer() {
  emit('update:modelValue', false)
}
</script>

<template>
  <v-navigation-drawer
    :model-value="modelValue"
    @update:model-value="$emit('update:modelValue', $event)"
    :temporary="isMobile"
    :width="284"
    color="surface"
    class="directory-drawer"
  >
    <!-- Top Branding + Collapse Button -->
    <div class="d-flex align-center justify-space-between px-4 py-3 border-b">
      <div class="d-flex align-center ga-3 overflow-hidden">
        <v-avatar color="primary" variant="tonal" size="38" rounded="lg">
          <v-icon icon="mdi-shield-key" size="22" />
        </v-avatar>
        <div class="overflow-hidden">
          <div class="text-subtitle-1 font-weight-bold text-truncate leading-tight">
            KeeWebXS
          </div>
          <div class="text-caption text-medium-emphasis text-truncate mono-text">
            {{ vaultFilename || 'vault.kdbx' }}
          </div>
        </div>
      </div>

      <v-btn
        icon="mdi-backburger"
        variant="text"
        size="small"
        aria-label="Collapse directories panel"
        title="Collapse panel"
        @click="collapseDrawer"
      />
    </div>

    <!-- Scrollable Directories List -->
    <v-list nav density="comfortable" class="px-2 py-2">
      <!-- Quick Views -->
      <v-list-subheader class="text-uppercase text-caption font-weight-bold">
        Vault
      </v-list-subheader>

      <v-list-item
        rounded="lg"
        :active="selectedId === 'all'"
        color="primary"
        prepend-icon="mdi-key-chain"
        title="All Passwords"
        @click="selectDirectory('all')"
      >
        <template #append>
          <v-chip size="x-small" variant="tonal" color="primary">
            {{ totalCount }}
          </v-chip>
        </template>
      </v-list-item>

      <v-list-item
        rounded="lg"
        :active="selectedId === 'favorites'"
        color="warning"
        prepend-icon="mdi-star-outline"
        title="Favorites"
        @click="selectDirectory('favorites')"
      >
        <template #append>
          <v-chip size="x-small" variant="tonal" color="warning">
            {{ favoriteCount }}
          </v-chip>
        </template>
      </v-list-item>

      <v-divider class="my-2" />

      <!-- Directories Header + Add Button -->
      <div class="d-flex align-center justify-space-between px-3 py-1">
        <span class="text-uppercase text-caption font-weight-bold text-medium-emphasis">
          Directories
        </span>
        <v-btn
          icon="mdi-folder-plus-outline"
          variant="text"
          size="x-small"
          color="primary"
          aria-label="Add directory"
          title="New directory"
          @click="$emit('open-add-directory')"
        />
      </div>

      <!-- Directory Tree (supports arbitrary nesting depth) -->
      <v-list-item
        v-for="dir in visibleDirectories"
        :key="dir.id"
        rounded="lg"
        :active="selectedId === dir.id"
        color="primary"
        class="mb-1"
        :density="dir.depth > 0 ? 'compact' : 'comfortable'"
        :style="dir.depth > 0 ? { paddingInlineStart: `${16 + dir.depth * 18}px` } : undefined"
        @click="selectDirectory(dir.id)"
      >
        <template #prepend>
          <v-icon
            :icon="dir.icon"
            :color="selectedId === dir.id ? 'primary' : dir.color"
            :size="dir.depth > 0 ? 18 : 22"
          />
        </template>

        <v-list-item-title
          class="text-body-2"
          :class="dir.depth === 0 ? 'font-weight-medium' : ''"
        >
          {{ dir.name }}
        </v-list-item-title>

        <template #append>
          <div class="d-flex align-center ga-1">
            <v-chip
              size="x-small"
              variant="tonal"
              :color="selectedId === dir.id ? 'primary' : undefined"
            >
              {{ entryCounts[dir.id] || 0 }}
            </v-chip>
            <v-btn
              v-if="dir.hasChildren"
              :icon="expandedParents[dir.id] ? 'mdi-chevron-down' : 'mdi-chevron-right'"
              variant="text"
              size="x-small"
              density="compact"
              @click.stop="toggleParentExpand(dir.id)"
            />
            <v-menu location="bottom end">
              <template #activator="{ props: menuProps }">
                <v-btn
                  v-bind="menuProps"
                  icon="mdi-dots-vertical"
                  variant="text"
                  size="x-small"
                  density="compact"
                  aria-label="Folder options"
                  title="Folder options"
                  @click.stop
                />
              </template>
              <v-list density="compact" nav min-width="150">
                <v-list-item
                  prepend-icon="mdi-pencil-outline"
                  title="Rename"
                  @click="$emit('edit-directory', dir)"
                />
                <v-list-item
                  v-if="!dir.isRoot"
                  prepend-icon="mdi-delete-outline"
                  title="Delete"
                  base-color="error"
                  @click="$emit('delete-directory', dir)"
                />
              </v-list>
            </v-menu>
          </div>
        </template>
      </v-list-item>
    </v-list>

    <!-- Bottom Pinned Generator, Configuration & Lock Section -->
    <template #append>
      <div class="border-t pa-2 safe-bottom-pad">
        <v-list density="comfortable" nav class="pa-0">
          <v-list-item
            rounded="lg"
            prepend-icon="mdi-auto-fix"
            title="Password Generator"
            subtitle="Generate & configure rules"
            @click="$emit('open-generator')"
          >
            <template #append>
              <v-icon icon="mdi-chevron-right" size="18" class="text-medium-emphasis" />
            </template>
          </v-list-item>
          <v-list-item
            rounded="lg"
            prepend-icon="mdi-cog-outline"
            title="Configuration"
            subtitle="Theme, security & vault"
            @click="$emit('open-config')"
          >
            <template #append>
              <v-icon icon="mdi-chevron-right" size="18" class="text-medium-emphasis" />
            </template>
          </v-list-item>
          <v-list-item
            rounded="lg"
            prepend-icon="mdi-lock-outline"
            title="Lock Vault"
            base-color="warning"
            @click="$emit('lock-vault')"
          />
        </v-list>

        <div
          v-if="appVersion"
          class="text-caption text-disabled text-center pt-2 mono-text"
          style="font-size: 0.7rem !important;"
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
    </template>
  </v-navigation-drawer>
</template>

<style scoped>
.leading-tight {
  line-height: 1.2;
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
