<script setup>
import { ref, watch } from 'vue'
import { directoryIconOptions } from '../utils/password'

const props = defineProps({
  modelValue: {
    type: Boolean,
    required: true,
  },
  directory: {
    type: Object,
    default: null,
  },
})

const emit = defineEmits(['update:modelValue', 'save'])

const name = ref('')
const icon = ref('mdi-folder-key-outline')

watch(
  () => props.modelValue,
  (open) => {
    if (open && props.directory) {
      name.value = props.directory.name || ''
      icon.value = props.directory.icon || 'mdi-folder-key-outline'
    }
  }
)

function submit() {
  if (!props.directory || !name.value.trim()) return
  emit('save', {
    id: props.directory.id,
    name: name.value.trim(),
    icon: icon.value,
  })
  emit('update:modelValue', false)
}
</script>

<template>
  <v-dialog
    :model-value="modelValue"
    @update:model-value="$emit('update:modelValue', $event)"
    max-width="400"
  >
    <v-card v-if="directory">
      <v-card-title class="text-subtitle-1 font-weight-bold pt-4 px-4">
        Rename Folder
      </v-card-title>

      <v-card-text class="px-4 pt-2">
        <v-text-field
          v-model="name"
          label="Folder Name"
          autofocus
          class="mb-3"
          @keyup.enter="submit"
        />

        <div class="text-caption text-medium-emphasis mb-2">Icon</div>
        <div class="d-flex flex-wrap ga-2">
          <v-btn
            v-for="ic in directoryIconOptions"
            :key="ic"
            :icon="ic"
            size="small"
            :variant="icon === ic ? 'flat' : 'tonal'"
            :color="icon === ic ? 'primary' : undefined"
            @click="icon = ic"
          />
        </div>
      </v-card-text>

      <v-card-actions class="pa-4 pt-2">
        <v-spacer />
        <v-btn variant="text" @click="$emit('update:modelValue', false)">
          Cancel
        </v-btn>
        <v-btn
          color="primary"
          variant="flat"
          :disabled="!name.trim()"
          @click="submit"
        >
          Save
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>
