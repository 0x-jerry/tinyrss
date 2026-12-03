<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useStore } from '../../store'
import { useApiToast } from '../../api/useApiToast'
import { api } from '../../api/endpoints'
import { useLoading } from '../../composables/useLoading'
import Modal from '../shared/Modal.vue'
import Button from '../shared/Button.vue'
import Select, { type SelectOption } from '../shared/Select.vue'

export interface AddFeedModalProps {
  // A ?add_feed= URL prefills the field; the user still clicks Detect to
  // autodiscover a homepage.
  presetUrl?: string
}

const props = defineProps<AddFeedModalProps>()

const { feeds } = useStore()
const toast = useApiToast()

const open = defineModel<boolean>({ default: false })

const title = ref('')
const feedUrl = ref('')
const siteUrl = ref('')
const description = ref('')
const proxyUrl = ref('')
const folderId = ref<number | null>(null)

const folderOptions = computed<SelectOption<number | null>[]>(() => [
  { value: null, label: 'Uncategorized' },
  ...feeds.state.folders.map((folder) => ({ value: folder.id, label: folder.name })),
])

watch(
  () => props.presetUrl,
  (v) => {
    if (v) feedUrl.value = v
  },
)

// Detect fetches the feed to fill the form; add/update never fetch on their own.
const detect = useLoading(async () => {
  const url = feedUrl.value.trim()
  if (!url) return
  try {
    const d = await api.discoverFeed(url, proxyUrl.value.trim())
    title.value = d.title
    if (d.feed_url) feedUrl.value = d.feed_url
    siteUrl.value = d.site_url
    description.value = d.description
    toast.success(`Detected feed ${d.title || d.feed_url}`)
  } catch (e) {
    toast.fromError(e)
  }
})

const addFeed = useLoading(async () => {
  const url = feedUrl.value.trim()
  if (!url) return
  try {
    await feeds.addFeed({
      feed_url: url,
      title: title.value.trim(),
      site_url: siteUrl.value.trim(),
      description: description.value,
      proxy_url: proxyUrl.value.trim(),
      folder_id: folderId.value,
    })
    toast.success('Feed added')
    open.value = false
    title.value = ''
    feedUrl.value = ''
    siteUrl.value = ''
    description.value = ''
    proxyUrl.value = ''
    folderId.value = null
  } catch (e) {
    toast.fromError(e)
  }
})
</script>

<template>
  <Modal v-model="open" title="Add feed">
    <form class="add" @submit.prevent="addFeed">
      <label class="field">
        <span class="field__label">Name</span>
        <input v-model="title" class="field__input" type="text" aria-label="Feed name" />
      </label>
      <label class="field">
        <span class="field__label">Feed URL</span>
        <div class="field__row">
          <input v-model="feedUrl" class="field__input field__input--row" type="url" placeholder="https://example.com (site or feed URL)" aria-label="Feed URL" />
          <Button type="button" size="sm" :loading="detect.isLoading" title="Detect feed metadata" @click="detect">
            <span aria-hidden="true" class="i-lucide-search text-[14px]" /> Detect
          </Button>
        </div>
      </label>
      <label class="field">
        <span class="field__label">Site URL</span>
        <input v-model="siteUrl" class="field__input" type="url" aria-label="Site URL" />
      </label>
      <label class="field">
        <span class="field__label">Description</span>
        <textarea v-model="description" class="field__input field__input--area" rows="3" aria-label="Description" />
      </label>
      <label class="field">
        <span class="field__label">Proxy</span>
        <input v-model="proxyUrl" class="field__input" type="text" placeholder="http:// or socks5://host:port (optional)" aria-label="Proxy URL" />
      </label>
      <label class="field">
        <span class="field__label">Group</span>
        <Select v-model="folderId" :options="folderOptions" aria-label="Group" />
      </label>
      <div class="actions">
        <Button variant="ghost" type="button" @click="open = false">Cancel</Button>
        <Button variant="primary" type="submit" :loading="addFeed.isLoading">Add feed</Button>
      </div>
    </form>
  </Modal>
</template>

<style scoped>
.add {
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
