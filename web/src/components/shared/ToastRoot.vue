<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, type ComponentPublicInstance } from 'vue'
import { TOAST_DURATION, useToast } from '../../composables/useToast'

const GAP = 8

const { toasts, pause, resume } = useToast()
const heights = reactive<Record<number, number>>({})
const elements = new Map<number, HTMLElement>()

const observer = new ResizeObserver((entries) => {
  for (const entry of entries) {
    const el = entry.target as HTMLElement
    heights[Number(el.dataset.toastId)] = el.offsetHeight
  }
})

onBeforeUnmount(() => {
  observer.disconnect()
  elements.clear()
})

function setToastRef(id: number, el: Element | ComponentPublicInstance | null) {
  const existing = elements.get(id)
  if (el instanceof HTMLElement) {
    if (existing === el) return
    if (existing) observer.unobserve(existing)
    elements.set(id, el)
    observer.observe(el)
    heights[id] = el.offsetHeight
  } else if (existing) {
    observer.unobserve(existing)
    elements.delete(id)
    delete heights[id]
  }
}

const stack = computed(() => {
  const items = toasts.map((toast, i) => {
    const depth = toasts.length - 1 - i
    const layer = Math.min(depth, 2)
    return {
      ...toast,
      icon: toast.kind === 'error' ? 'i-lucide-circle-alert' : 'i-lucide-circle-check',
      style: {
        '--stack-y': `${layer * GAP}px`,
        '--expand-y': '0px',
        '--scale': String(1 - layer * 0.04),
        '--opacity': String(1 - layer * 0.2),
        zIndex: 3 - layer,
      },
    }
  })

  let expandedY = 0
  for (let i = items.length - 1; i >= 0; i--) {
    items[i].style['--expand-y'] = `${expandedY}px`
    expandedY += (heights[items[i].id] ?? 0) + GAP
  }
  return items
})

const containerStyle = computed(() => {
  const count = stack.value.length
  const stackHeight = stack.value.reduce((max, t) => Math.max(max, heights[t.id] ?? 0), 0)
  const expandedHeight =
    count === 0
      ? 0
      : stack.value.reduce((sum, t) => sum + (heights[t.id] ?? 0), 0) + (count - 1) * GAP
  return {
    '--stack-height': `${stackHeight}px`,
    '--expanded-height': `${expandedHeight}px`,
    '--toast-duration': `${TOAST_DURATION}ms`,
  }
})
</script>

<template>
  <TransitionGroup
    name="toast"
    tag="div"
    class="toasts"
    aria-live="polite"
    :style="containerStyle"
    @mouseenter="pause"
    @mouseleave="resume"
  >
    <div
      v-for="t in stack"
      :key="t.id"
      :ref="(el) => setToastRef(t.id, el)"
      :data-toast-id="t.id"
      class="toast"
      :class="`toast--${t.kind}`"
      :style="t.style"
    >
      <span class="toast__icon" :class="t.icon" aria-hidden="true" />
      <span class="toast__message">{{ t.message }}</span>
    </div>
  </TransitionGroup>
</template>

<style scoped>
.toasts {
  position: fixed;
  top: 16px;
  right: 16px;
  z-index: 200;
  display: grid;
  align-content: start;
  width: min(340px, calc(100vw - 32px));
  height: var(--stack-height);
  transition: height 0.25s cubic-bezier(0.22, 1, 0.36, 1);
}
.toast {
  position: relative;
  grid-area: 1 / 1;
  align-self: start;
  display: flex;
  align-items: flex-start;
  gap: 10px;
  overflow: hidden;
  padding: 11px 14px;
  border-radius: 12px;
  color: var(--on-accent);
  font-size: 13px;
  line-height: 1.45;
  box-shadow: 0 12px 32px rgba(15, 20, 30, 0.16), 0 2px 8px rgba(15, 20, 30, 0.08);
  transform-origin: top right;
  transform: translateY(var(--stack-y)) scale(var(--scale));
  opacity: var(--opacity);
  transition: transform 0.25s cubic-bezier(0.22, 1, 0.36, 1), opacity 0.25s ease;
}
.toasts:hover {
  height: var(--expanded-height);
}
.toasts:hover .toast::before {
  animation-play-state: paused;
}
.toasts:hover .toast:not(.toast-leave-active):not(.toast-enter-active) {
  opacity: 1;
  transform: translateY(var(--expand-y)) scale(1);
}
.toast.toast-enter-from,
.toast.toast-leave-to {
  opacity: 0;
  transform: translateX(24px) scale(0.96);
}
.toast::before {
  content: '';
  position: absolute;
  top: 0;
  left: 0;
  width: 100%;
  height: 3px;
  background: var(--toast-progress);
  transform-origin: left;
  animation: toast-progress var(--toast-duration) linear forwards;
}
.toast--error {
  --toast-progress: color-mix(in srgb, var(--danger) 55%, white);
  background: var(--danger);
}
.toast--success {
  --toast-progress: color-mix(in srgb, var(--success) 55%, white);
  background: var(--success);
}
.toast__icon {
  flex: none;
  margin-top: 2px;
  font-size: 16px;
  opacity: 0.9;
}
.toast__message {
  min-width: 0;
  overflow-wrap: anywhere;
}
@keyframes toast-progress {
  from {
    transform: scaleX(1);
  }
  to {
    transform: scaleX(0);
  }
}
@media (prefers-reduced-motion: reduce) {
  .toasts,
  .toast {
    transition: none;
  }
}
</style>
