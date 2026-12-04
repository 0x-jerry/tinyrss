<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useStore } from '../../store'
import { useApiToast } from '../../api/useApiToast'
import { api } from '../../api/endpoints'
import { useLoading } from '../../composables/useLoading'
import { useI18n } from '../../i18n/useI18n'
import type { Feed } from '../../types/models'
import Modal from '../shared/Modal.vue'
import Button from '../shared/Button.vue'
import Select, { type SelectOption } from '../shared/Select.vue'

export interface EditFeedModalProps {
  feed: Feed | null
}

const props = defineProps<EditFeedModalProps>()

const open = defineModel<boolean>({ default: false })

const { feeds } = useStore()
const toast = useApiToast()
const { t } = useI18n()

const title = ref('')
const feedUrl = ref('')
const siteUrl = ref('')
const description = ref('')
const proxyUrl = ref('')
const folderId = ref<number | null>(null)

const folderOptions = computed<SelectOption<number | null>[]>(() => [
  { value: null, label: t('common.uncategorized') },
  ...feeds.state.folders.map((folder) => ({ value: folder.id, label: folder.name })),
])

watch(
  () => props.feed,
  (feed) => {
    if (!feed) return
    title.value = feed.title
    feedUrl.value = feed.feed_url
    siteUrl.value = feed.site_url
    description.value = feed.description
    proxyUrl.value = feed.proxy_url
    folderId.value = feed.folder_id
  },
  { immediate: true },
)

const save = useLoading(async () => {
  const feed = props.feed
  if (!feed || !title.value.trim() || !feedUrl.value.trim()) return
  try {
    await feeds.updateFeed(feed.id, {
      title: title.value.trim(),
      feed_url: feedUrl.value.trim(),
      site_url: siteUrl.value.trim(),
      description: description.value,
      proxy_url: proxyUrl.value.trim(),
      folder_id: folderId.value,
    })
    toast.success(t('feedForm.updated'))
    open.value = false
  } catch (e) {
    toast.fromError(e)
  }
})

// Detect fetches the feed to fill the metadata; it only changes the URL when
// discovery resolves a different one.
const detect = useLoading(async () => {
  const url = feedUrl.value.trim()
  if (!url) return
  try {
    const d = await api.discoverFeed(url, proxyUrl.value.trim())
    title.value = d.title
    if (d.feed_url) feedUrl.value = d.feed_url
    siteUrl.value = d.site_url
    description.value = d.description
    toast.success(t('feedForm.detected', { title: d.title || d.feed_url }))
  } catch (e) {
    toast.fromError(e)
  }
})
</script>

<template>
  <Modal v-model="open" :title="t('feedForm.editTitle')">
    <form class="edit" @submit.prevent="save">
      <label class="field">
        <span class="field__label">{{ t('feedForm.name') }}</span>
        <input v-model="title" class="field__input" type="text" :aria-label="t('feedForm.feedNameLabel')" />
      </label>
      <label class="field">
        <span class="field__label">{{ t('feedForm.feedUrl') }}</span>
        <div class="field__row">
          <input v-model="feedUrl" class="field__input field__input--row" type="url" :aria-label="t('feedForm.feedUrlLabel')" />
          <Button type="button" size="sm" :loading="detect.isLoading" :title="t('feedForm.detectTitle')" @click="detect">
            <span aria-hidden="true" class="i-lucide-search text-[14px]" /> {{ t('feedForm.detect') }}
          </Button>
        </div>
      </label>
      <label class="field">
        <span class="field__label">{{ t('feedForm.siteUrl') }}</span>
        <input v-model="siteUrl" class="field__input" type="url" :aria-label="t('feedForm.siteUrlLabel')" />
      </label>
      <label class="field">
        <span class="field__label">{{ t('feedForm.description') }}</span>
        <textarea v-model="description" class="field__input field__input--area" rows="3" :aria-label="t('feedForm.descriptionLabel')" />
      </label>
      <label class="field">
        <span class="field__label">{{ t('feedForm.proxy') }}</span>
        <input v-model="proxyUrl" class="field__input" type="text" :placeholder="t('feedForm.proxyPlaceholder')" :aria-label="t('feedForm.proxyLabel')" />
      </label>
      <label class="field">
        <span class="field__label">{{ t('feedForm.group') }}</span>
        <Select v-model="folderId" :options="folderOptions" :aria-label="t('feedForm.groupLabel')" />
      </label>
      <div class="actions">
        <Button variant="ghost" type="button" @click="open = false">{{ t('common.cancel') }}</Button>
        <Button variant="primary" type="submit" :loading="save.isLoading">{{ t('common.save') }}</Button>
      </div>
    </form>
  </Modal>
</template>

<style scoped>
.edit {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.field__label {
  font-size: 12px;
  color: var(--text-muted);
}
.field__input {
  padding: 6px 8px;
  border: 1px solid var(--border-strong);
  border-radius: 6px;
  font: inherit;
  font-size: 13px;
  resize: vertical;
}
.field__row {
  display: flex;
  gap: 6px;
}
.field__input--row {
  flex: 1;
}
.actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 4px;
}
</style>
