<script setup>
defineProps({
  modelValue: {
    type: Boolean,
    required: true,
  },
  directory: {
    type: Object,
    default: null,
  },
  entryCount: {
    type: Number,
    default: 0,
  },
  subfolderCount: {
    type: Number,
    default: 0,
  },
})

const emit = defineEmits(['update:modelValue', 'confirm'])

function handleConfirm(dir) {
  if (!dir) return
  emit('confirm', dir)
  emit('update:modelValue', false)
}
</script>

<template>
  <v-dialog
    :model-value="modelValue"
    @update:model-value="$emit('update:modelValue', $event)"
    max-width="420"
  >
    <v-card v-if="directory">
      <v-card-title class="d-flex align-center ga-2 text-subtitle-1 font-weight-bold pt-4 px-4 text-error">
        <v-icon icon="mdi-alert-outline" color="error" size="22" />
        <span>Delete Folder</span>
      </v-card-title>

      <v-card-text class="px-4 pt-2">
        <p class="text-body-2 mb-3">
          Are you sure you want to permanently delete
          <strong>"{{ directory.name }}"</strong>?
        </p>

        <v-alert
          type="error"
          variant="tonal"
          density="compact"
          rounded="lg"
          class="text-caption"
        >
          Deleting this folder will permanently remove everything inside it
          <template v-if="entryCount > 0 || subfolderCount > 0">
            — including
            <strong v-if="entryCount > 0">
              {{ entryCount }} {{ entryCount === 1 ? 'password entry' : 'password entries' }}
            </strong>
            <template v-if="entryCount > 0 && subfolderCount > 0"> and </template>
            <strong v-if="subfolderCount > 0">
              {{ subfolderCount }} {{ subfolderCount === 1 ? 'subfolder' : 'subfolders' }}
            </strong>
          </template>
          . This action cannot be undone.
        </v-alert>
      </v-card-text>

      <v-card-actions class="pa-4 pt-2">
        <v-spacer />
        <v-btn variant="text" @click="$emit('update:modelValue', false)">
          Cancel
        </v-btn>
        <v-btn
          color="error"
          variant="flat"
          prepend-icon="mdi-delete-outline"
          @click="handleConfirm(directory)"
        >
          Delete Everything
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>
