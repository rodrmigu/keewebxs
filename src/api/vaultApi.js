async function request(path, { method = 'GET', token = null, body = null, timeoutMs = 0 } = {}) {
  const headers = {}
  if (token) {
    headers['X-Vault-Token'] = token
  }
  if (body !== null) {
    headers['Content-Type'] = 'application/json'
  }

  let controller = null
  let timer = null
  if (timeoutMs > 0 && typeof AbortController !== 'undefined') {
    controller = new AbortController()
    timer = setTimeout(() => controller.abort(), timeoutMs)
  }

  let res
  try {
    res = await fetch(path, {
      method,
      headers,
      body: body !== null ? JSON.stringify(body) : undefined,
      signal: controller ? controller.signal : undefined,
    })
  } catch (err) {
    if (err?.name === 'AbortError') {
      throw new Error(`Request timed out after ${Math.round(timeoutMs / 1000)}s (${path}).`)
    }
    throw err
  } finally {
    if (timer) clearTimeout(timer)
  }

  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    const fallback =
      res.status >= 500
        ? `Backend API unavailable (${res.status}). Make sure the server is running (npm run dev:server).`
        : `Request failed (${res.status})`
    const err = new Error(data.error || fallback)
    err.status = res.status
    throw err
  }
  return data
}

export function fileToBase64(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => {
      const result = String(reader.result || '')
      const commaIdx = result.indexOf(',')
      resolve(commaIdx >= 0 ? result.slice(commaIdx + 1) : result)
    }
    reader.onerror = () => reject(new Error('Could not read selected file.'))
    reader.readAsDataURL(file)
  })
}

export async function fetchHealth() {
  return request('/api/health', { timeoutMs: 8000 })
}

export async function fetchVaults() {
  const data = await request('/api/vaults', { timeoutMs: 10000 })
  return data.vaults || []
}

export function createVault({ filename, password, createDefaultFolders }) {
  return request('/api/vaults/create', {
    method: 'POST',
    body: { filename, password, createDefaultFolders },
  })
}

export function unlockVault({ filename, password, keyFileBase64 }) {
  return request('/api/vaults/unlock', {
    method: 'POST',
    body: { filename, password, keyFileBase64 },
  })
}

export function importVault({
  originalFilename,
  targetFilename,
  password,
  exportPassword,
  contentBase64,
}) {
  return request('/api/vaults/import', {
    method: 'POST',
    body: { originalFilename, targetFilename, password, exportPassword, contentBase64 },
  })
}

export function exportProtectedJson(token, password) {
  return request('/api/vault/export/json', {
    method: 'POST',
    token,
    body: { password },
  })
}

export function fetchServerConfig(token) {
  return request('/api/server/config', {
    method: 'GET',
    token,
  })
}

export function saveServerConfig(token, tls) {
  return request('/api/server/config', {
    method: 'PUT',
    token,
    body: { tls },
  })
}

export function lockVault(token) {
  return request('/api/vault/lock', {
    method: 'POST',
    token,
  }).catch(() => ({ locked: true }))
}

export function createEntry(token, payload) {
  return request('/api/vault/entries', {
    method: 'POST',
    token,
    body: payload,
  })
}

export function updateEntry(token, entryId, payload) {
  return request(`/api/vault/entries/${encodeURIComponent(entryId)}`, {
    method: 'PUT',
    token,
    body: payload,
  })
}

export function toggleEntryFavorite(token, entryId) {
  return request(`/api/vault/entries/${encodeURIComponent(entryId)}/favorite`, {
    method: 'POST',
    token,
  })
}

export function deleteEntry(token, entryId) {
  return request(`/api/vault/entries/${encodeURIComponent(entryId)}`, {
    method: 'DELETE',
    token,
  })
}

export function createDirectory(token, payload) {
  return request('/api/vault/directories', {
    method: 'POST',
    token,
    body: payload,
  })
}

export function updateDirectory(token, dirId, payload) {
  return request(`/api/vault/directories/${encodeURIComponent(dirId)}`, {
    method: 'PUT',
    token,
    body: payload,
  })
}

export function deleteDirectory(token, dirId) {
  return request(`/api/vault/directories/${encodeURIComponent(dirId)}`, {
    method: 'DELETE',
    token,
  })
}
