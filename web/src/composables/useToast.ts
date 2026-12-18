import { reactive, readonly } from 'vue'
import { errorMessage } from '../i18n/errors'

export interface Toast {
  id: number
  kind: 'error' | 'success'
  message: string
}

const state = reactive<{ list: Toast[] }>({ list: [] })
const toasts = readonly(state.list)

let nextId = 1

function push(kind: Toast['kind'], message: string) {
  const id = nextId++
  state.list.push({ id, kind, message })
  setTimeout(() => {
    const i = state.list.findIndex((t) => t.id === id)
    if (i >= 0) state.list.splice(i, 1)
  }, 3500)
}

export function useToast() {
  return {
    toasts,
    error: (message: string) => push('error', message),
    success: (message: string) => push('success', message),
    fromError: (e: unknown) => push('error', errorMessage(e)),
  }
}
