<script setup>
import { evaluatePasswordStrength } from '../utils/password'

defineProps({
  entries: {
    type: Array,
    required: true,
  },
  directoriesMap: {
    type: Object,
    required: true,
  },
  search: {
    type: String,
    default: '',
  },
  showStrength: {
    type: Boolean,
    default: true,
  },
  activeTitle: {
    type: String,
    default: 'All Passwords',
  },
})

defineEmits([
  'update:search',
  'select-entry',
  'copy-username',
  'copy-password',
  'add-entry',
])

function getStrength(password) {
  return evaluatePasswordStrength(password)
}
</script>

<template>
  <div class="password-panel d-flex flex-column fill-height">
    <!-- Search Bar -->
    <div class="px-3 pt-3 pb-2">
      <v-text-field
        :model-value="search"
        @update:model-value="$emit('update:search', $event)"
        :placeholder="`Search in ${activeTitle}...`"
        prepend-inner-icon="mdi-magnify"
        clearable
        hide-details
        density="compact"
        bg-color="surface"
        rounded="pill"
      />
    </div>

    <!-- Password Entries List -->
    <div class="flex-grow-1 overflow-y-auto px-3 pb-16">
      <template v-if="entries.length > 0">
        <v-card
          v-for="entry in entries"
          :key="entry.id"
          variant="flat"
          color="surface"
          class="entry-card mb-2 border"
          @click="$emit('select-entry', entry)"
        >
          <div class="d-flex align-center pa-3 ga-3">
            <!-- Service Icon -->
            <v-avatar
              :color="entry.color || 'primary'"
              size="42"
              rounded="lg"
              class="flex-shrink-0"
            >
              <v-icon :icon="entry.icon || 'mdi-key-variant'" color="white" size="22" />
            </v-avatar>

            <!-- Title & Username -->
            <div class="flex-grow-1 overflow-hidden">
              <div class="d-flex align-center ga-1">
                <span class="text-subtitle-2 font-weight-semibold text-truncate">
                  {{ entry.title }}
                </span>
                <v-icon
                  v-if="entry.favorite"
                  icon="mdi-star"
                  color="warning"
                  size="14"
                  class="flex-shrink-0"
                />
              </div>

              <div class="text-caption text-medium-emphasis text-truncate">
                {{ entry.username || 'No username' }}
              </div>

              <div class="d-flex align-center ga-2 mt-1">
                <span
                  v-if="directoriesMap[entry.directoryId]"
                  class="text-caption text-disabled text-truncate"
                  style="font-size: 0.7rem !important;"
                >
                  <v-icon icon="mdi-folder-outline" size="11" class="mr-1" />
                  {{ directoriesMap[entry.directoryId].name }}
                </span>
                <v-chip
                  v-if="showStrength"
                  :color="getStrength(entry.password).color"
                  size="x-small"
                  variant="tonal"
                  density="comfortable"
                  class="px-1"
                  style="height: 16px; font-size: 0.65rem;"
                >
                  {{ getStrength(entry.password).label }}
                </v-chip>
              </div>
            </div>

            <!-- Quick Smartphone Copy Actions -->
            <div class="d-flex align-center ga-1 flex-shrink-0">
              <v-btn
                icon="mdi-account-outline"
                variant="tonal"
                size="small"
                color="secondary"
                density="comfortable"
                :disabled="!entry.username"
                aria-label="Copy username"
                title="Copy username"
                @click.stop="$emit('copy-username', entry)"
              />
              <v-btn
                icon="mdi-key-variant"
                variant="tonal"
                size="small"
                color="primary"
                density="comfortable"
                aria-label="Copy password"
                title="Copy password"
                @click.stop="$emit('copy-password', entry)"
              />
            </div>
          </div>
        </v-card>
      </template>

      <!-- Empty State -->
      <div
        v-else
        class="d-flex flex-column align-center justify-center text-center py-12 px-4"
      >
        <v-avatar color="surface-variant" size="64" class="mb-4">
          <v-icon icon="mdi-key-remove" size="32" class="text-medium-emphasis" />
        </v-avatar>
        <div class="text-subtitle-1 font-weight-medium mb-1">
          No passwords found
        </div>
        <div class="text-body-2 text-medium-emphasis mb-4">
          {{
            search
              ? 'Try a different search term or switch directories.'
              : 'This directory has no saved passwords yet.'
          }}
        </div>
        <v-btn
          color="primary"
          variant="tonal"
          prepend-icon="mdi-plus"
          @click="$emit('add-entry')"
        >
          Add Password
        </v-btn>
      </div>
    </div>
  </div>
</template>
