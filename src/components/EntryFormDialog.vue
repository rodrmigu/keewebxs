<script setup>
import { ref, computed, watch } from 'vue'
import { generateStrongPassword, evaluatePasswordStrength } from '../utils/password'

const props = defineProps({
  modelValue: {
    type: Boolean,
    required: true,
  },
  entry: {
    type: Object,
    default: null,
  },
  directories: {
    type: Array,
    required: true,
  },
  defaultDirectoryId: {
    type: String,
    default: 'general',
  },
  isMobile: {
    type: Boolean,
    default: true,
  },
})

const emit = defineEmits(['update:modelValue', 'save', 'open-generator'])

const showPassword = ref(false)
const form = ref(createEmptyForm())

function createEmptyForm() {
  const fallbackDirId = props.directories[0]?.id || ''
  return {
    id: null,
    title: '',
    directoryId:
      props.defaultDirectoryId &&
      props.defaultDirectoryId !== 'all' &&
      props.defaultDirectoryId !== 'favorites'
        ? props.defaultDirectoryId
        : fallbackDirId,
    username: '',
    password: '',
    url: '',
    notes: '',
    favorite: false,
    icon: 'mdi-key-variant',
    color: '#0284c7',
  }
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      showPassword.value = false
      if (props.entry) {
        form.value = { ...props.entry }
      } else {
        form.value = createEmptyForm()
      }
    }
  }
)

const isEditing = computed(() => Boolean(props.entry))
const strength = computed(() => evaluatePasswordStrength(form.value.password))
const canSave = computed(() => form.value.title.trim().length > 0 && form.value.password.length > 0)

function handleGenerate() {
  form.value.password = generateStrongPassword()
  showPassword.value = true
}

function handleOpenGenerator() {
  emit('open-generator', (pw) => {
    form.value.password = pw
    showPassword.value = true
  })
}

function handleSubmit() {
  if (!canSave.value) return
  emit('save', {
    ...form.value,
    title: form.value.title.trim(),
    username: form.value.username.trim(),
    url: form.value.url.trim(),
    updatedAt: new Date().toISOString().slice(0, 10),
  })
  emit('update:modelValue', false)
}
</script>

<template>
  <v-dialog
    :model-value="modelValue"
    @update:model-value="$emit('update:modelValue', $event)"
    :fullscreen="isMobile"
    max-width="500"
    transition="dialog-bottom-transition"
    scrollable
  >
    <v-card :rounded="isMobile ? '0' : 'xl'">
      <v-toolbar color="surface" class="border-b">
        <v-btn icon="mdi-close" @click="$emit('update:modelValue', false)" />
        <v-toolbar-title class="text-subtitle-1 font-weight-bold">
          {{ isEditing ? 'Edit Password' : 'New Password' }}
        </v-toolbar-title>
        <v-btn
          color="primary"
          variant="text"
          :disabled="!canSave"
          @click="handleSubmit"
        >
          Save
        </v-btn>
      </v-toolbar>

      <v-card-text class="pa-4">
        <v-text-field
          v-model="form.title"
          label="Title *"
          placeholder="e.g. GitHub, Home Bank"
          prepend-inner-icon="mdi-label-outline"
          class="mb-3"
          autofocus
        />

        <v-select
          v-model="form.directoryId"
          :items="directories"
          item-title="name"
          item-value="id"
          label="Directory"
          prepend-inner-icon="mdi-folder-outline"
          class="mb-3"
        />

        <v-text-field
          v-model="form.username"
          label="Username / Email"
          placeholder="user@example.com"
          prepend-inner-icon="mdi-account-outline"
          class="mb-3"
        />

        <v-text-field
          v-model="form.password"
          :type="showPassword ? 'text' : 'password'"
          label="Password *"
          prepend-inner-icon="mdi-lock-outline"
          class="mb-1"
        >
          <template #append-inner>
            <v-btn
              :icon="showPassword ? 'mdi-eye-off-outline' : 'mdi-eye-outline'"
              variant="text"
              size="small"
              density="compact"
              @click="showPassword = !showPassword"
            />
            <v-btn
              icon="mdi-auto-fix"
              variant="text"
              size="small"
              color="primary"
              density="compact"
              title="Generate password (global rules)"
              @click="handleGenerate"
            />
            <v-btn
              icon="mdi-tune-variant"
              variant="text"
              size="small"
              density="compact"
              title="Password generator options"
              @click="handleOpenGenerator"
            />
          </template>
        </v-text-field>

        <div v-if="form.password" class="d-flex align-center ga-2 mb-4 px-1">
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
        <div v-else class="mb-3" />

        <v-text-field
          v-model="form.url"
          label="Website / URL"
          placeholder="https://example.com"
          prepend-inner-icon="mdi-web"
          class="mb-3"
        />

        <v-textarea
          v-model="form.notes"
          label="Notes"
          placeholder="Recovery codes, security questions, etc."
          rows="3"
          auto-grow
          class="mb-2"
        />

        <v-switch
          v-model="form.favorite"
          color="warning"
          label="Mark as Favorite"
          inset
          hide-details
        />
      </v-card-text>
    </v-card>
  </v-dialog>
</template>
