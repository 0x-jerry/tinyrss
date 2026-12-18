import { reactive, readonly } from 'vue'
import { errorMessage } from '../i18n/errors'

export interface Toast {
  id: number
  kind: 'error' | 'success'
  message: string
}

export const TOAST_DURATION = 3500

interface Timer {
  timeout: ReturnType<typeof setTimeout> | null
  remaining: number
  startedAt: number
}

const state = reactive<{ list: Toast[] }>({ list: [] })
const toasts = readonly(state.list)
const timers = new Map<number, Timer>()
let isPaused = false
let nextId = 1

function schedule(id: number) {
  const timer = timers.get(id)
  if (!timer || isPaused) return
  timer.startedAt = Date.now()
  timer.timeout = setTimeout(() => {
    timers.delete(id)
    const i = state.list.findIndex((t) => t.id === id)
    if (i >= 0) state.list.splice(i, 1)
  }, timer.remaining)
}

function push(kind: Toast['kind'], message: string) {
  const id = nextId++
  state.list.push({ id, kind, message })
  timers.set(id, { timeout: null, remaining: TOAST_DURATION, startedAt: 0 })
  schedule(id)
}

function pause() {
  if (isPaused) return
  isPaused = true
  const now = Date.now()
  for (const timer of timers.values()) {
    if (timer.timeout === null) continue
    clearTimeout(timer.timeout)
    timer.timeout = null
    timer.remaining = Math.max(0, timer.remaining - (now - timer.startedAt))
  }
}

function resume() {
  if (!isPaused) return
  isPaused = false
  for (const id of timers.keys()) schedule(id)
}

export function useToast() {
  return {
    toasts,
    error: (message: string) => push('error', message),
    success: (message: string) => push('success', message),
    fromError: (e: unknown) => push('error', errorMessage(e)),
    pause,
    resume,
  }
}
