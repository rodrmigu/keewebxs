<script setup>
import { ref, computed, watch } from 'vue'
import { evaluatePasswordStrength } from '../utils/password'

const props = defineProps({
  modelValue: {
    type: Boolean,
    required: true,
  },
  entry: {
    type: Object,
    default: null,
  },
  directoryName: {
    type: String,
    default: 'General',
  },
  isMobile: {
    type: Boolean,
    default: true,
  },
})

const emit = defineEmits([
  'update:modelValue',
  'copy-text',
  'toggle-favorite',
  'edit',
  'delete',
])

const showPassword = ref(false)
const confirmDelete = ref(false)

watch(
  () => props.entry,
  () => {
    showPassword.value = false
    confirmDelete.value = false
  }
)

watch(
  () => props.modelValue,
  (open) => {
    if (!open) {
      showPassword.value = false
      confirmDelete.value = false
    }
  }
)

const strength = computed(() =>
  props.entry ? evaluatePasswordStrength(props.entry.password) : null
)
</script>

<template>
  <v-dialog
    :model-value="modelValue"
    @update:model-value="$emit('update:modelValue', $event)"
    :fullscreen="isMobile"
    max-width="480"
    transition="dialog-bottom-transition"
    scrollable
  >
    <v-card v-if="entry" :rounded="isMobile ? '0' : 'xl'">
      <v-toolbar color="surface" class="border-b">
        <v-btn icon="mdi-close" @click="$emit('update:modelValue', false)" />
        <v-toolbar-title class="text-subtitle-1 font-weight-bold text-truncate">
          Entry Details
        </v-toolbar-title>
        <v-btn
          :icon="entry.favorite ? 'mdi-star' : 'mdi-star-outline'"
          :color="entry.favorite ? 'warning' : undefined"
          @click="$emit('toggle-favorite', entry)"
        />
        <v-btn
          icon="mdi-pencil-outline"
          @click="$emit('edit', entry)"
        />
      </v-toolbar>

      <v-card-text class="pa-4">
        <!-- Header Banner -->
        <div class="d-flex align-center ga-3 mb-5">
          <v-avatar :color="entry.color || 'primary'" size="52" rounded="lg">
            <v-icon :icon="entry.icon || 'mdi-key-variant'" color="white" size="28" />
          </v-avatar>
          <div class="overflow-hidden">
            <div class="text-h6 font-weight-bold text-truncate">
              {{ entry.title }}
            </div>
            <v-chip size="x-small" variant="tonal" color="primary" prepend-icon="mdi-folder-outline">
              {{ directoryName }}
            </v-chip>
          </div>
        </div>

        <!-- Username Field -->
        <v-card variant="tonal" class="pa-3 mb-3">
          <div class="text-caption text-medium-emphasis mb-1">Username / Email</div>
          <div class="d-flex align-center justify-space-between ga-2">
            <div class="text-body-1 mono-text text-truncate">
              {{ entry.username || '—' }}
            </div>
            <v-btn
              v-if="entry.username"
              icon="mdi-content-copy"
              variant="text"
              size="small"
              color="primary"
              @click="$emit('copy-text', { label: 'Username', value: entry.username })"
            />
          </div>
        </v-card>

        <!-- Password Field -->
        <v-card variant="tonal" class="pa-3 mb-3">
          <div class="d-flex align-center justify-space-between mb-1">
            <span class="text-caption text-medium-emphasis">Password</span>
            <v-chip
              v-if="strength"
              :color="strength.color"
              size="x-small"
              variant="tonal"
            >
              {{ strength.label }}
            </v-chip>
          </div>
          <div class="d-flex align-center justify-space-between ga-1">
            <div class="text-body-1 mono-text text-break flex-grow-1">
              {{ showPassword ? entry.password : '••••••••••••••••' }}
            </div>
            <div class="d-flex align-center flex-shrink-0">
              <v-btn
                :icon="showPassword ? 'mdi-eye-off-outline' : 'mdi-eye-outline'"
                variant="text"
                size="small"
                @click="showPassword = !showPassword"
              />
              <v-btn
                icon="mdi-content-copy"
                variant="text"
                size="small"
                color="primary"
                @click="$emit('copy-text', { label: 'Password', value: entry.password })"
              />
            </div>
          </div>
          <v-progress-linear
            v-if="strength"
            :model-value="strength.score"
            :color="strength.color"
            height="4"
            rounded
            class="mt-2"
          />
        </v-card>

        <!-- URL Field -->
        <v-card v-if="entry.url" variant="tonal" class="pa-3 mb-3">
          <div class="text-caption text-medium-emphasis mb-1">Website / URL</div>
          <div class="d-flex align-center justify-space-between ga-2">
            <a
              :href="entry.url"
              target="_blank"
              rel="noopener noreferrer"
              class="text-body-2 text-primary text-truncate text-decoration-none"
            >
              {{ entry.url }}
            </a>
            <div class="d-flex align-center flex-shrink-0">
              <v-btn
                icon="mdi-open-in-new"
                variant="text"
                size="small"
                :href="entry.url"
                target="_blank"
              />
              <v-btn
                icon="mdi-content-copy"
                variant="text"
                size="small"
                color="primary"
                @click="$emit('copy-text', { label: 'URL', value: entry.url })"
              />
            </div>
          </div>
        </v-card>

        <!-- Notes Field -->
        <v-card v-if="entry.notes" variant="tonal" class="pa-3 mb-3">
          <div class="text-caption text-medium-emphasis mb-1">Notes</div>
          <div class="text-body-2" style="white-space: pre-wrap;">
            {{ entry.notes }}
          </div>
        </v-card>

        <div class="text-caption text-disabled text-right mt-2">
          Last updated: {{ entry.updatedAt }}
        </div>
      </v-card-text>

      <!-- Delete / Action Footer -->
      <v-divider />
      <v-card-actions class="pa-3 safe-bottom-pad">
        <template v-if="!confirmDelete">
          <v-btn
            color="error"
            variant="text"
            prepend-icon="mdi-delete-outline"
            @click="confirmDelete = true"
          >
            Delete
          </v-btn>
          <v-spacer />
          <v-btn
            color="primary"
            variant="flat"
            prepend-icon="mdi-content-copy"
            @click="$emit('copy-text', { label: 'Password', value: entry.password })"
          >
            Copy Password
          </v-btn>
        </template>
        <template v-else>
          <span class="text-body-2 text-error ml-2">Delete this entry?</span>
          <v-spacer />
          <v-btn variant="text" @click="confirmDelete = false">Cancel</v-btn>
          <v-btn color="error" variant="flat" @click="$emit('delete', entry.id)">
            Confirm
          </v-btn>
        </template>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>
