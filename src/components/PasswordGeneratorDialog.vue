<script setup>
import { ref, computed, watch } from 'vue'
import {
  loadGeneratorOptions,
  saveGeneratorOptions,
  generatePasswordFromOptions,
  evaluatePasswordStrength,
} from '../utils/password'

const props = defineProps({
  modelValue: {
    type: Boolean,
    required: true,
  },
  isMobile: {
    type: Boolean,
    default: true,
  },
  selectMode: {
    type: Boolean,
    default: false,
  },
})

const emit = defineEmits(['update:modelValue', 'use-password', 'copy-text'])

const options = ref(loadGeneratorOptions())
const generated = ref('')
const lengthInput = ref(String(options.value.length))
const minNumbersInput = ref(String(options.value.minNumbers))
const minSpecialInput = ref(String(options.value.minSpecial))
const numWordsInput = ref(String(options.value.numWords))

function syncInputsFromOptions(opts) {
  lengthInput.value = String(opts.length)
  minNumbersInput.value = String(opts.minNumbers)
  minSpecialInput.value = String(opts.minSpecial)
  numWordsInput.value = String(opts.numWords)
}

function regenerate() {
  generated.value = generatePasswordFromOptions(options.value)
}

function persistAndRegenerate() {
  const saved = saveGeneratorOptions(options.value)
  options.value = saved
  regenerate()
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      const loaded = loadGeneratorOptions()
      options.value = loaded
      syncInputsFromOptions(loaded)
      regenerate()
    }
  },
  { immediate: true }
)

const activeCharsetCount = computed(() => {
  let count = 0
  if (options.value.uppercase) count += 1
  if (options.value.lowercase) count += 1
  if (options.value.numbers) count += 1
  if (options.value.special) count += 1
  return count
})

const lengthInvalid = computed(() => {
  const n = Number.parseInt(lengthInput.value, 10)
  return !Number.isFinite(n) || n < 5 || n > 128
})

const numWordsInvalid = computed(() => {
  const n = Number.parseInt(numWordsInput.value, 10)
  return !Number.isFinite(n) || n < 3 || n > 20
})

const strength = computed(() => evaluatePasswordStrength(generated.value))

const highlightedChars = computed(() =>
  Array.from(generated.value).map((ch) => {
    if (/[0-9]/.test(ch)) return { ch, cls: 'pw-num' }
    if (/[^A-Za-z0-9]/.test(ch)) return { ch, cls: 'pw-sym' }
    return { ch, cls: '' }
  })
)

function setType(type) {
  if (options.value.type === type) return
  options.value.type = type
  persistAndRegenerate()
}

function handleLengthInput(val) {
  lengthInput.value = val
  const n = Number.parseInt(val, 10)
  if (Number.isFinite(n) && n >= 5 && n <= 128) {
    options.value.length = n
    persistAndRegenerate()
  }
}

function handleLengthBlur() {
  const n = Number.parseInt(lengthInput.value, 10)
  const clamped = Number.isFinite(n) ? Math.min(128, Math.max(5, n)) : 14
  options.value.length = clamped
  persistAndRegenerate()
  syncInputsFromOptions(options.value)
}

function handleCharsetToggle(key, value) {
  // Keep at least one character set enabled
  if (!value && activeCharsetCount.value <= 1) return
  options.value[key] = Boolean(value)
  if (key === 'numbers' && !value) {
    options.value.minNumbers = 0
    minNumbersInput.value = '0'
  }
  if (key === 'special' && !value) {
    options.value.minSpecial = 0
    minSpecialInput.value = '0'
  }
  persistAndRegenerate()
  syncInputsFromOptions(options.value)
}

function handleMinInput(key, val) {
  if (key === 'minNumbers') minNumbersInput.value = val
  if (key === 'minSpecial') minSpecialInput.value = val
  const n = Number.parseInt(val, 10)
  if (Number.isFinite(n) && n >= 0 && n <= 9) {
    options.value[key] = n
    persistAndRegenerate()
  }
}

function handleMinBlur(key) {
  const raw = key === 'minNumbers' ? minNumbersInput.value : minSpecialInput.value
  const n = Number.parseInt(raw, 10)
  const maxVal = Math.min(9, options.value.length)
  options.value[key] = Number.isFinite(n) ? Math.min(maxVal, Math.max(0, n)) : 0
  persistAndRegenerate()
  syncInputsFromOptions(options.value)
}

function handleAvoidAmbiguous(val) {
  options.value.avoidAmbiguous = Boolean(val)
  persistAndRegenerate()
}

function handleNumWordsInput(val) {
  numWordsInput.value = val
  const n = Number.parseInt(val, 10)
  if (Number.isFinite(n) && n >= 3 && n <= 20) {
    options.value.numWords = n
    persistAndRegenerate()
  }
}

function handleNumWordsBlur() {
  const n = Number.parseInt(numWordsInput.value, 10)
  options.value.numWords = Number.isFinite(n) ? Math.min(20, Math.max(3, n)) : 4
  persistAndRegenerate()
  syncInputsFromOptions(options.value)
}

function handleSeparatorInput(val) {
  options.value.wordSeparator = String(val ?? '').slice(0, 3)
  persistAndRegenerate()
}

function handlePassphraseBool(key, val) {
  options.value[key] = Boolean(val)
  persistAndRegenerate()
}

function handleCopy() {
  if (!generated.value) return
  emit('copy-text', { label: 'Password', value: generated.value })
}

function handleUsePassword() {
  if (!generated.value) return
  saveGeneratorOptions(options.value)
  emit('use-password', generated.value)
  emit('update:modelValue', false)
}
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
    <v-card :rounded="isMobile ? '0' : 'xl'" color="surface">
      <v-toolbar color="surface" class="border-b">
        <v-toolbar-title class="text-subtitle-1 font-weight-bold ml-4">
          Password generator
        </v-toolbar-title>
        <v-btn
          icon="mdi-close"
          aria-label="Close password generator"
          @click="$emit('update:modelValue', false)"
        />
      </v-toolbar>

      <v-card-text class="pa-4">
        <!-- Password / Passphrase Segmented Switch -->
        <div class="gen-segmented border pa-1 mb-4 d-flex">
          <button
            type="button"
            class="gen-seg-btn flex-grow-1 text-body-2 font-weight-medium"
            :class="{ 'gen-seg-active': options.type === 'password' }"
            @click="setType('password')"
          >
            Password
          </button>
          <button
            type="button"
            class="gen-seg-btn flex-grow-1 text-body-2 font-weight-medium"
            :class="{ 'gen-seg-active': options.type === 'passphrase' }"
            @click="setType('passphrase')"
          >
            Passphrase
          </button>
        </div>

        <!-- Generated Output Preview Card -->
        <v-card variant="outlined" rounded="lg" class="pa-4 mb-5 gen-card">
          <div class="d-flex align-center justify-space-between ga-3">
            <div class="mono-text text-body-1 font-weight-medium text-break flex-grow-1 pw-preview">
              <span
                v-for="(item, idx) in highlightedChars"
                :key="idx"
                :class="item.cls"
              >{{ item.ch }}</span>
            </div>

            <div class="d-flex align-center ga-1 flex-shrink-0">
              <v-btn
                icon="mdi-autorenew"
                variant="text"
                size="small"
                aria-label="Regenerate password"
                title="Regenerate"
                @click="regenerate"
              />
              <v-btn
                icon="mdi-content-copy"
                variant="text"
                size="small"
                aria-label="Copy password"
                title="Copy"
                @click="handleCopy"
              />
            </div>
          </div>

          <div class="d-flex align-center ga-2 mt-3">
            <v-progress-linear
              :model-value="strength.score"
              :color="strength.color"
              height="4"
              rounded
              class="flex-grow-1"
            />
            <span class="text-caption font-weight-medium" :class="`text-${strength.color}`">
              {{ strength.label }}
            </span>
          </div>
        </v-card>

        <!-- Options Section -->
        <div class="text-subtitle-2 font-weight-bold mb-2">
          Options
        </div>

        <!-- PASSWORD MODE OPTIONS -->
        <template v-if="options.type === 'password'">
          <!-- Length Card -->
          <v-card variant="outlined" rounded="lg" class="pa-4 mb-4 gen-card">
            <div class="text-body-2 font-weight-bold mb-2">Length</div>
            <v-text-field
              :model-value="lengthInput"
              type="number"
              min="5"
              max="128"
              density="compact"
              :error="lengthInvalid"
              hide-details
              @update:model-value="handleLengthInput"
              @blur="handleLengthBlur"
            />
            <div
              class="text-caption mt-2"
              :class="lengthInvalid ? 'text-error' : 'text-medium-emphasis'"
            >
              Value must be between 5 and 128. Use 14 characters or more to generate a strong password.
            </div>
          </v-card>

          <!-- Include Card -->
          <v-card variant="outlined" rounded="lg" class="pa-4 gen-card">
            <div class="text-body-2 font-weight-bold mb-2">Include</div>

            <div class="d-flex flex-wrap align-center ga-x-4 ga-y-1 mb-3">
              <v-checkbox
                :model-value="options.uppercase"
                label="A-Z"
                color="primary"
                density="compact"
                hide-details
                :disabled="options.uppercase && activeCharsetCount <= 1"
                @update:model-value="handleCharsetToggle('uppercase', $event)"
              />
              <v-checkbox
                :model-value="options.lowercase"
                label="a-z"
                color="primary"
                density="compact"
                hide-details
                :disabled="options.lowercase && activeCharsetCount <= 1"
                @update:model-value="handleCharsetToggle('lowercase', $event)"
              />
              <v-checkbox
                :model-value="options.numbers"
                label="0-9"
                color="primary"
                density="compact"
                hide-details
                :disabled="options.numbers && activeCharsetCount <= 1"
                @update:model-value="handleCharsetToggle('numbers', $event)"
              />
              <v-checkbox
                :model-value="options.special"
                label="!@#$%^&*"
                color="primary"
                density="compact"
                hide-details
                :disabled="options.special && activeCharsetCount <= 1"
                @update:model-value="handleCharsetToggle('special', $event)"
              />
            </div>

            <v-row dense class="mb-2">
              <v-col cols="6">
                <div class="text-caption font-weight-bold mb-1">Minimum numbers</div>
                <v-text-field
                  :model-value="minNumbersInput"
                  type="number"
                  min="0"
                  max="9"
                  density="compact"
                  hide-details
                  :disabled="!options.numbers"
                  @update:model-value="handleMinInput('minNumbers', $event)"
                  @blur="handleMinBlur('minNumbers')"
                />
              </v-col>
              <v-col cols="6">
                <div class="text-caption font-weight-bold mb-1">Minimum special</div>
                <v-text-field
                  :model-value="minSpecialInput"
                  type="number"
                  min="0"
                  max="9"
                  density="compact"
                  hide-details
                  :disabled="!options.special"
                  @update:model-value="handleMinInput('minSpecial', $event)"
                  @blur="handleMinBlur('minSpecial')"
                />
              </v-col>
            </v-row>

            <v-checkbox
              :model-value="options.avoidAmbiguous"
              label="Avoid ambiguous characters"
              color="primary"
              density="compact"
              hide-details
              class="mt-1"
              @update:model-value="handleAvoidAmbiguous"
            />
          </v-card>
        </template>

        <!-- PASSPHRASE MODE OPTIONS -->
        <template v-else>
          <v-card variant="outlined" rounded="lg" class="pa-4 mb-4 gen-card">
            <div class="text-body-2 font-weight-bold mb-2">Number of words</div>
            <v-text-field
              :model-value="numWordsInput"
              type="number"
              min="3"
              max="20"
              density="compact"
              :error="numWordsInvalid"
              hide-details
              @update:model-value="handleNumWordsInput"
              @blur="handleNumWordsBlur"
            />
            <div
              class="text-caption mt-2"
              :class="numWordsInvalid ? 'text-error' : 'text-medium-emphasis'"
            >
              Value must be between 3 and 20. Use 4 words or more to generate a strong passphrase.
            </div>
          </v-card>

          <v-card variant="outlined" rounded="lg" class="pa-4 gen-card">
            <div class="text-body-2 font-weight-bold mb-2">Word separator</div>
            <v-text-field
              :model-value="options.wordSeparator"
              density="compact"
              maxlength="3"
              placeholder="-"
              hide-details
              class="mb-3"
              @update:model-value="handleSeparatorInput"
            />

            <v-checkbox
              :model-value="options.capitalize"
              label="Capitalize"
              color="primary"
              density="compact"
              hide-details
              class="mb-1"
              @update:model-value="handlePassphraseBool('capitalize', $event)"
            />
            <v-checkbox
              :model-value="options.includeNumber"
              label="Include number"
              color="primary"
              density="compact"
              hide-details
              @update:model-value="handlePassphraseBool('includeNumber', $event)"
            />
          </v-card>
        </template>

        <div class="text-caption text-medium-emphasis mt-3 px-1">
          Rules are saved globally for all quick-generate buttons.
        </div>
      </v-card-text>

      <!-- Footer Primary Action -->
      <v-divider />
      <v-card-actions class="pa-4 safe-bottom-pad">
        <v-btn
          v-if="selectMode"
          color="primary"
          variant="flat"
          rounded="pill"
          size="large"
          class="px-6"
          @click="handleUsePassword"
        >
          Use this password
        </v-btn>
        <v-btn
          v-else
          color="primary"
          variant="flat"
          rounded="pill"
          size="large"
          prepend-icon="mdi-content-copy"
          class="px-6"
          @click="handleCopy"
        >
          Copy password
        </v-btn>
        <v-spacer />
        <v-btn
          variant="text"
          @click="$emit('update:modelValue', false)"
        >
          Close
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<style scoped>
.gen-segmented {
  border-radius: 999px;
  background: rgba(var(--v-theme-on-surface), 0.04);
}

.gen-seg-btn {
  border: none;
  background: transparent;
  color: rgba(var(--v-theme-on-surface), 0.72);
  padding: 8px 16px;
  border-radius: 999px;
  cursor: pointer;
  transition: background-color 0.15s ease, color 0.15s ease;
}

.gen-seg-active {
  background: rgb(var(--v-theme-primary));
  color: rgb(var(--v-theme-on-primary));
}

.gen-card {
  border-color: rgba(var(--v-theme-on-surface), 0.14);
  background: rgba(var(--v-theme-on-surface), 0.02);
}

.pw-preview {
  font-size: 1.05rem;
  letter-spacing: 0.03em;
  line-height: 1.5;
}

.pw-num {
  color: rgb(var(--v-theme-primary));
}

.pw-sym {
  color: rgb(var(--v-theme-secondary));
}
</style>
