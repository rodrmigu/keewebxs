import { WORDLIST } from './wordlist.js'

export const directoryIconOptions = [
  'mdi-folder-key-outline',
  'mdi-folder-outline',
  'mdi-bank-outline',
  'mdi-briefcase-outline',
  'mdi-server-security',
  'mdi-account-group-outline',
  'mdi-shopping-outline',
  'mdi-wifi-lock',
  'mdi-cloud-lock-outline',
  'mdi-credit-card-outline',
  'mdi-gamepad-variant-outline',
  'mdi-shield-lock-outline',
]

export const GENERATOR_OPTIONS_KEY = 'keewebxs_generator_options'

export const DEFAULT_GENERATOR_OPTIONS = Object.freeze({
  type: 'password', // 'password' | 'passphrase'
  // Password mode
  length: 14,
  uppercase: true,
  lowercase: true,
  numbers: true,
  special: true,
  minNumbers: 1,
  minSpecial: 1,
  avoidAmbiguous: false,
  // Passphrase mode
  numWords: 4,
  wordSeparator: '-',
  capitalize: true,
  includeNumber: true,
})

const UPPER_ALL = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ'
const UPPER_CLEAR = 'ABCDEFGHJKLMNPQRSTUVWXYZ' // excludes I, O
const LOWER_ALL = 'abcdefghijklmnopqrstuvwxyz'
const LOWER_CLEAR = 'abcdefghijkmnopqrstuvwxyz' // excludes l
const DIGITS_ALL = '0123456789'
const DIGITS_CLEAR = '23456789' // excludes 0, 1
const SPECIAL_CHARS = '!@#$%^&*'

function clampInt(val, min, max, fallback) {
  const n = Number.parseInt(val, 10)
  if (!Number.isFinite(n)) return fallback
  return Math.min(max, Math.max(min, n))
}

export function normalizeGeneratorOptions(raw = {}) {
  const merged = { ...DEFAULT_GENERATOR_OPTIONS, ...(raw && typeof raw === 'object' ? raw : {}) }

  const type = merged.type === 'passphrase' ? 'passphrase' : 'password'
  const length = clampInt(merged.length, 5, 128, DEFAULT_GENERATOR_OPTIONS.length)
  let uppercase = Boolean(merged.uppercase)
  let lowercase = Boolean(merged.lowercase)
  let numbers = Boolean(merged.numbers)
  let special = Boolean(merged.special)

  // Ensure at least one character set is enabled
  if (!uppercase && !lowercase && !numbers && !special) {
    lowercase = true
  }

  const minNumbers = numbers ? clampInt(merged.minNumbers, 0, Math.min(9, length), 0) : 0
  const minSpecial = special ? clampInt(merged.minSpecial, 0, Math.min(9, length), 0) : 0
  const avoidAmbiguous = Boolean(merged.avoidAmbiguous)

  const numWords = clampInt(merged.numWords, 3, 20, DEFAULT_GENERATOR_OPTIONS.numWords)
  const wordSeparator =
    typeof merged.wordSeparator === 'string'
      ? merged.wordSeparator.slice(0, 3)
      : DEFAULT_GENERATOR_OPTIONS.wordSeparator
  const capitalize = Boolean(merged.capitalize)
  const includeNumber = Boolean(merged.includeNumber)

  return {
    type,
    length,
    uppercase,
    lowercase,
    numbers,
    special,
    minNumbers,
    minSpecial,
    avoidAmbiguous,
    numWords,
    wordSeparator,
    capitalize,
    includeNumber,
  }
}

export function loadGeneratorOptions() {
  try {
    const raw = localStorage.getItem(GENERATOR_OPTIONS_KEY)
    if (raw) {
      return normalizeGeneratorOptions(JSON.parse(raw))
    }
  } catch {
    // ignore invalid localStorage
  }
  return normalizeGeneratorOptions(DEFAULT_GENERATOR_OPTIONS)
}

export function saveGeneratorOptions(options) {
  const normalized = normalizeGeneratorOptions(options)
  try {
    localStorage.setItem(GENERATOR_OPTIONS_KEY, JSON.stringify(normalized))
  } catch {
    // ignore storage quota errors
  }
  return normalized
}

// Rejection-sampled CSPRNG integer in [0, max)
function secureRandomInt(max) {
  if (max <= 1) return 0
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    const arr = new Uint32Array(1)
    const limit = Math.floor(0x100000000 / max) * max
    let val
    do {
      crypto.getRandomValues(arr)
      val = arr[0]
    } while (val >= limit)
    return val % max
  }
  return Math.floor(Math.random() * max)
}

function shuffleInPlace(arr) {
  for (let i = arr.length - 1; i > 0; i--) {
    const j = secureRandomInt(i + 1)
    ;[arr[i], arr[j]] = [arr[j], arr[i]]
  }
  return arr
}

export function generatePasswordFromOptions(rawOptions) {
  const opts = normalizeGeneratorOptions(rawOptions)

  if (opts.type === 'passphrase') {
    const words = []
    for (let i = 0; i < opts.numWords; i++) {
      let word = WORDLIST[secureRandomInt(WORDLIST.length)]
      if (opts.capitalize) {
        word = word.charAt(0).toUpperCase() + word.slice(1)
      }
      words.push(word)
    }
    if (opts.includeNumber && words.length > 0) {
      const targetIdx = secureRandomInt(words.length)
      words[targetIdx] = `${words[targetIdx]}${secureRandomInt(10)}`
    }
    return words.join(opts.wordSeparator)
  }

  const upper = opts.avoidAmbiguous ? UPPER_CLEAR : UPPER_ALL
  const lower = opts.avoidAmbiguous ? LOWER_CLEAR : LOWER_ALL
  const digits = opts.avoidAmbiguous ? DIGITS_CLEAR : DIGITS_ALL
  const special = SPECIAL_CHARS

  let all = ''
  if (opts.uppercase) all += upper
  if (opts.lowercase) all += lower
  if (opts.numbers) all += digits
  if (opts.special) all += special
  if (!all) all = lower

  const chars = []

  // Guarantee requested minimums (bounded to length)
  let remaining = opts.length
  const reqNumbers = opts.numbers ? Math.min(opts.minNumbers, remaining) : 0
  remaining -= reqNumbers
  const reqSpecial = opts.special ? Math.min(opts.minSpecial, remaining) : 0
  remaining -= reqSpecial

  for (let i = 0; i < reqNumbers; i++) {
    chars.push(digits[secureRandomInt(digits.length)])
  }
  for (let i = 0; i < reqSpecial; i++) {
    chars.push(special[secureRandomInt(special.length)])
  }

  // Guarantee at least one character from uppercase/lowercase if enabled and room remains
  if (opts.uppercase && remaining > 0) {
    chars.push(upper[secureRandomInt(upper.length)])
    remaining -= 1
  }
  if (opts.lowercase && remaining > 0) {
    chars.push(lower[secureRandomInt(lower.length)])
    remaining -= 1
  }

  // Fill remaining positions from combined pool
  for (let i = 0; i < remaining; i++) {
    chars.push(all[secureRandomInt(all.length)])
  }

  return shuffleInPlace(chars).join('')
}

/**
 * Generates a password using the globally saved generator rules (or optional override options).
 */
export function generateStrongPassword(optionsOrLength) {
  if (typeof optionsOrLength === 'object' && optionsOrLength !== null) {
    return generatePasswordFromOptions(optionsOrLength)
  }
  const globalOpts = loadGeneratorOptions()
  if (typeof optionsOrLength === 'number' && Number.isFinite(optionsOrLength)) {
    return generatePasswordFromOptions({ ...globalOpts, length: optionsOrLength })
  }
  return generatePasswordFromOptions(globalOpts)
}

export function evaluatePasswordStrength(password) {
  if (!password) return { label: 'Empty', score: 0, color: 'grey' }
  let score = 0
  if (password.length >= 8) score += 25
  if (password.length >= 14) score += 20
  if (/[a-z]/.test(password) && /[A-Z]/.test(password)) score += 20
  if (/\d/.test(password)) score += 15
  if (/[^A-Za-z0-9]/.test(password)) score += 20

  if (score >= 85) return { label: 'Strong', score: 100, color: 'success' }
  if (score >= 60) return { label: 'Good', score: 70, color: 'info' }
  if (score >= 40) return { label: 'Fair', score: 45, color: 'warning' }
  return { label: 'Weak', score: 25, color: 'error' }
}
