<script setup lang="ts" generic="T">
import { computed, nextTick, onBeforeUnmount, ref, useId } from 'vue'
import { useEventListener } from '@vueuse/core'
import { autoUpdate, computePosition, flip, offset, shift, type Placement } from '@floating-ui/dom'

export interface SelectOption<V = string> {
  label: string
  value: V
}

export interface SelectProps<V = string> {
  options: readonly SelectOption<V>[]
  disabled?: boolean
  placeholder?: string
  placement?: Placement
}

export interface SelectEmits<V = string> {
  change: [value: V]
}

defineOptions({ inheritAttrs: false })

const props = withDefaults(defineProps<SelectProps<T>>(), {
  disabled: false,
  placeholder: '',
  placement: 'bottom-start',
})
const emit = defineEmits<SelectEmits<T>>()
const model = defineModel<T>({ required: true })

const isOpen = ref(false)
const activeIndex = ref(-1)
const triggerRef = ref<HTMLButtonElement | null>(null)
const listRef = ref<HTMLUListElement | null>(null)
const listId = useId()
let stopAutoUpdate: (() => void) | null = null

const selectedLabel = computed(
  () => props.options.find((option) => option.value === model.value)?.label ?? props.placeholder,
)
const activeDescendant = computed(() =>
  isOpen.value && activeIndex.value >= 0 ? optionId(activeIndex.value) : undefined,
)

function optionId(index: number) {
  return `${listId}-option-${index}`
}

async function updatePosition() {
  const trigger = triggerRef.value
  const list = listRef.value
  if (!trigger || !list) return
  const { x, y } = await computePosition(trigger, list, {
    strategy: 'fixed',
    placement: props.placement,
    middleware: [offset(4), flip({ padding: 8 }), shift({ padding: 8 })],
  })
  list.style.minWidth = `${trigger.offsetWidth}px`
  list.style.left = `${x}px`
  list.style.top = `${y}px`
}

function scrollActiveIntoView() {
  listRef.value?.querySelector('[data-active]')?.scrollIntoView({ block: 'nearest' })
}

function moveActive(delta: number) {
  const count = props.options.length
  if (!count) return
  activeIndex.value = (activeIndex.value + delta + count) % count
  nextTick(scrollActiveIntoView)
}

function open() {
  if (props.disabled || isOpen.value) return
  isOpen.value = true
  activeIndex.value = Math.max(
    props.options.findIndex((option) => option.value === model.value),
    0,
  )
  nextTick(() => {
    const trigger = triggerRef.value
    const list = listRef.value
    if (!trigger || !list) return
    stopAutoUpdate = autoUpdate(trigger, list, updatePosition)
    scrollActiveIntoView()
  })
}

function close() {
  isOpen.value = false
  activeIndex.value = -1
  stopAutoUpdate?.()
  stopAutoUpdate = null
}

function toggle() {
  if (isOpen.value) close()
  else open()
}

function select(value: T) {
  if (model.value !== value) {
    model.value = value
    emit('change', value)
  }
  close()
  triggerRef.value?.focus()
}

function onKeydown(event: KeyboardEvent) {
  if (props.disabled) return
  switch (event.key) {
    case 'ArrowDown':
    case 'ArrowUp':
      event.preventDefault()
      if (isOpen.value) moveActive(event.key === 'ArrowDown' ? 1 : -1)
      else open()
      break
    case 'Home':
    case 'End':
      if (!isOpen.value) return
      event.preventDefault()
      activeIndex.value = event.key === 'Home' ? 0 : props.options.length - 1
      nextTick(scrollActiveIntoView)
      break
    case 'Enter':
    case ' ':
      if (!isOpen.value) return
      event.preventDefault()
      if (activeIndex.value >= 0) select(props.options[activeIndex.value].value)
      break
    case 'Escape':
      if (!isOpen.value) return
      event.preventDefault()
      close()
      break
    case 'Tab':
      close()
      break
  }
}

useEventListener(document, 'pointerdown', (event) => {
  if (!isOpen.value) return
  const target = event.target as Node
  if (triggerRef.value?.contains(target) || listRef.value?.contains(target)) return
  close()
})

onBeforeUnmount(() => stopAutoUpdate?.())
</script>

<template>
  <button
    ref="triggerRef"
    v-bind="$attrs"
    type="button"
    class="select"
    :class="{ 'select--open': isOpen, 'select--placeholder': !selectedLabel }"
    role="combobox"
    aria-haspopup="listbox"
    :aria-expanded="isOpen"
    :aria-controls="isOpen ? listId : undefined"
    :aria-activedescendant="activeDescendant"
    :disabled="disabled"
    @click="toggle"
    @keydown="onKeydown"
  >
    <span class="select__label">{{ selectedLabel }}</span>
    <span class="select__chevron i-lucide-chevron-down" aria-hidden="true" />
  </button>
  <Teleport to="body">
    <ul
      v-if="isOpen"
      :id="listId"
      ref="listRef"
      class="select__list"
      role="listbox"
      @mousedown.prevent
    >
      <li
        v-for="(option, index) in options"
        :id="optionId(index)"
        :key="index"
        class="select__option"
        role="option"
        :aria-selected="option.value === model"
        :data-active="index === activeIndex || undefined"
        @click="select(option.value)"
        @mousemove="activeIndex = index"
      >
        {{ option.label }}
      </li>
    </ul>
  </Teleport>
</template>

<style scoped>
.select {
  display: inline-flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  min-width: 0;
  padding: 4px 6px;
  border: 1px solid var(--border-strong);
  border-radius: 6px;
  background: var(--surface);
  color: var(--text-muted);
  font: inherit;
  font-size: 13px;
  line-height: 1.4;
  text-align: left;
  cursor: pointer;
}
.select:hover:not(:disabled),
.select--open {
  border-color: var(--accent);
}
.select:focus-visible {
  border-color: var(--accent);
  outline: 2px solid var(--focus-ring);
  outline-offset: 1px;
}
.select:disabled {
  background: var(--bg-hover);
  cursor: wait;
  opacity: 0.65;
}
.select--placeholder {
  color: var(--text-faint);
}
.select__label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.select__chevron {
  flex: none;
  color: var(--text-faint);
  font-size: 13px;
  transition: transform 0.12s ease;
}
.select--open .select__chevron {
  transform: rotate(180deg);
}
.select__list {
  position: fixed;
  z-index: 1100;
  max-height: 240px;
  margin: 0;
  padding: 4px;
  overflow-y: auto;
  border: 1px solid var(--border-strong);
  border-radius: 6px;
  background: var(--surface);
  color: var(--text);
  font-size: 13px;
  list-style: none;
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.18);
}
.select__option {
  padding: 6px 8px;
  border-radius: 4px;
  white-space: nowrap;
  cursor: pointer;
}
.select__option[data-active] {
  background: var(--surface-active);
  color: var(--text);
}
.select__option[aria-selected='true'] {
  color: var(--accent);
  font-weight: 600;
}
</style>
