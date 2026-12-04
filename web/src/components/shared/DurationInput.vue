<script setup lang="ts">
import { computed } from 'vue'
import type { DurationUnit } from '../../helpers/duration'
import { useI18n } from '../../i18n/useI18n'
import Select, { type SelectOption } from './Select.vue'

export interface DurationInputProps {
  disabled?: boolean
  min?: number
}

export interface DurationInputEmits {
  change: []
}

const props = defineProps<DurationInputProps>()
const emit = defineEmits<DurationInputEmits>()
const value = defineModel<number>('value', { required: true })
const unit = defineModel<DurationUnit>('unit', { required: true })
const { t } = useI18n()

const units = computed<SelectOption<DurationUnit>[]>(() =>
  (['seconds', 'minutes', 'hours', 'days'] as const).map((unit) => ({
    label: t(`units.${unit}`),
    value: unit,
  })),
)
</script>

<template>
  <span class="duration">
    <input
      v-model="value"
      class="duration__input"
      type="number"
      :min="min ?? 1"
      step="1"
      :disabled="disabled"
      @change="emit('change')"
    />
    <Select v-model="unit" :options="units" :disabled="disabled" @change="emit('change')" />
  </span>
</template>

<style scoped>
.duration {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}
.duration__input {
  width: 58px;
  padding: 6px 7px;
  border: 1px solid var(--border-strong);
  border-radius: 6px;
  background: var(--surface);
  color: var(--text);
  font: inherit;
  font-size: 12px;
  text-align: right;
}
.duration__input:focus {
  border-color: var(--accent);
  outline: 2px solid var(--focus-ring);
  outline-offset: 1px;
}
.duration__input:disabled {
  background: var(--bg-hover);
  cursor: wait;
  opacity: 0.65;
}
</style>
