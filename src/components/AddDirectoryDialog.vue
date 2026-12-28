<script setup>
import { ref, watch } from 'vue'
import { directoryIconOptions } from '../utils/password'

const props = defineProps({
  modelValue: {
    type: Boolean,
    required: true,
  },
  rootDirectories: {
    type: Array,
    required: true,
  },
})

const emit = defineEmits(['update:modelValue', 'create'])

const name = ref('')
const icon = ref('mdi-folder-key-outline')
const parentId = ref(null)

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      name.value = ''
      icon.value = 'mdi-folder-key-outline'
      parentId.value = null
    }
  }
)

function submit() {
  if (!name.value.trim()) return
  emit('create', {
    name: name.value.trim(),
    icon: icon.value,
    parentId: parentId.value,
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
    <v-card>
      <v-card-title class="text-subtitle-1 font-weight-bold pt-4 px-4">
        New Directory
      </v-card-title>

      <v-card-text class="px-4 pt-2">
        <v-text-field
          v-model="name"
          label="Directory Name"
          placeholder="e.g. Travel, Crypto, Personal"
          autofocus
          class="mb-3"
          @keyup.enter="submit"
        />

        <v-select
          v-model="parentId"
          :items="[{ id: null, name: 'None (Top-level)' }, ...rootDirectories]"
          item-title="name"
          item-value="id"
          label="Parent Directory"
          class="mb-3"
          hide-details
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
          Create
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>
