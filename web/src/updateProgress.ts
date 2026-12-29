import { ref } from 'vue'
import { api } from './api'

interface Progress {
  stage: 'checking' | 'downloading' | 'verifying' | 'installing' | 'restarting'
  received: number
  total: number
}

export const installing = ref(false)
export const progress = ref<Progress>({ stage: 'checking', received: 0, total: 0 })

// One polling loop for both entry points. Ignore late replies after a retry.
export async function downloadUpdate() {
  if (installing.value) return
  installing.value = true
  progress.value = { stage: 'checking', received: 0, total: 0 }
  let active = true
  let timer: number | undefined
  async function poll() {
    try {
      const next = await api<Progress | null>('updateProgress')
      if (active && next) progress.value = next
    } catch {
      // Only the installation request determines success or failure.
    }
    if (active) timer = window.setTimeout(poll, 300)
  }
  try {
    timer = window.setTimeout(poll, 150)
    await api('installUpdate')
    progress.value = { ...progress.value, stage: 'restarting' }
  } catch (err) {
    installing.value = false
    throw err
  } finally {
    active = false
    window.clearTimeout(timer)
  }
}
