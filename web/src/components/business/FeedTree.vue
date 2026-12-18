<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { useRoute, useRouter } from 'vue-router'
import { useStore } from '../../store'
import { buildTree, moveFolderOrder } from '../../store/feeds'
import { useViewNav } from '../../composables/useViewNav'
import { useApiToast } from '../../api/useApiToast'
import { useI18n } from '../../i18n/useI18n'
import { useFeedFolds } from '../../composables/useFeedFolds'
import { useLoading } from '../../composables/useLoading'
import type { Feed } from '../../types/models'
import pkg from '../../../package.json'
import Button from '../shared/Button.vue'
import AppMark from '../shared/AppMark.vue'
import Badge from '../shared/Badge.vue'
import SiteFavicon from '../shared/SiteFavicon.vue'
import Tooltip from '../shared/Tooltip.vue'
import ConfirmDialog from '../shared/ConfirmDialog.vue'
import SettingsModal from './SettingsModal.vue'
import AddFeedModal from './AddFeedModal.vue'
import EditFeedModal from './EditFeedModal.vue'
import RenameFolderModal from './RenameFolderModal.vue'

export interface FeedTreeProps {
  /** Whether this pane is the active full-screen view (mobile screen == feeds). */
  active?: boolean
}

export interface FeedTreeEmits {
  close: []
}

const props = defineProps<FeedTreeProps>()
const emit = defineEmits<FeedTreeEmits>()

const { auth, feeds } = useStore()
const nav = useViewNav()
const toast = useApiToast()
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { uncategorizedCollapsed, isCollapsed, toggleFolder, toggleUncategorized } = useFeedFolds()
// Fetch-error tooltips are a hover/focus affordance; pointless on touch screens.
const isMobile = useMediaQuery('(max-width: 768px)')

// ?add_feed=<url> opens the Add feed dialog for a new feed and detects its
// metadata automatically (e.g. a subscribe button on another site).
const addFeedPreset = ref('')
onMounted(() => {
  const url = route.query.add_feed
  if (typeof url === 'string' && url.trim()) {
    addFeedPreset.value = url.trim()
    addFeedOpen.value = true
    router.replace({ query: {} })
  }
})

const newFolderName = ref('')
const newFolderInput = ref<HTMLInputElement | null>(null)
const confirmOpen = ref(false)
const pendingDelete = ref<{ kind: 'feed' | 'folder'; id: number; name: string } | null>(null)
const draggingFeedId = ref<number | null>(null)
const draggingFolderId = ref<number | null>(null)
const dropTarget = ref<{ folderId: number | null } | null>(null)
const folderDrop = ref<{ folderId: number; position: 'before' | 'after' } | null>(null)
const settingsOpen = ref(false)
const addFeedOpen = ref(false)
const editOpen = ref(false)
const feedToEdit = ref<Feed | null>(null)
const renameOpen = ref(false)
const folderToRename = ref<{ id: number; name: string } | null>(null)
const search = ref('')

const filteredTree = computed(() => {
  const q = search.value.trim().toLowerCase()
  if (!q) return feeds.state.tree
  const tree = buildTree(
    feeds.state.feeds.filter((f) => f.title.toLowerCase().includes(q)),
    feeds.state.folders,
  )
  return {
    ...tree,
    // While filtering, drop folders that contain no matching feeds so search
    // results only show folders that actually have a match inside.
    folderNodes: tree.folderNodes.filter((node) => node.feeds.length > 0),
  }
})

// While searching, expand every folder so matches inside collapsed ones are visible.
const expanded = computed(() => search.value.trim().length > 0)
const canReorderFolders = computed(() => !search.value.trim())

const treeRef = ref<HTMLElement | null>(null)

function isFolderOpen(folderId: number): boolean {
  return expanded.value || !isCollapsed(folderId)
}

async function ensureFolder(folderId: number | null) {
  try {
    await feeds.loadFolder(folderId)
  } catch (e) {
    toast.fromError(e)
  }
}

function syncOpenFolders() {
  if (expanded.value) {
    feeds.loadAllFeeds().catch((e) => toast.fromError(e))
    return
  }
  for (const folder of feeds.state.folders) {
    if (!isCollapsed(folder.id)) void ensureFolder(folder.id)
  }
  if (!uncategorizedCollapsed.value) void ensureFolder(null)
}
watch(() => feeds.state.folders, syncOpenFolders, { immediate: true })

async function onFolderClick(folderId: number) {
  const opening = isCollapsed(folderId)
  toggleFolder(folderId)
  if (opening) await ensureFolder(folderId)
}

async function onUncategorizedClick() {
  const opening = uncategorizedCollapsed.value
  toggleUncategorized()
  if (opening) await ensureFolder(null)
}

function onSearchInput(event: Event) {
  search.value = (event.target as HTMLInputElement).value
  if (search.value.trim()) {
    feeds.loadAllFeeds().catch((e) => toast.fromError(e))
  }
}

async function revealFeed(feedId: number | null) {
  if (feedId == null) return
  let feed: Feed
  try {
    feed = await feeds.ensureFeed(feedId)
  } catch (e) {
    toast.fromError(e)
    return
  }
  if (feed.folder_id != null) {
    if (isCollapsed(feed.folder_id)) {
      toggleFolder(feed.folder_id)
      await ensureFolder(feed.folder_id)
    }
  } else if (uncategorizedCollapsed.value) {
    toggleUncategorized()
    await ensureFolder(null)
  }
  await nextTick()
  treeRef.value?.querySelector<HTMLElement>('.row--feed.active')?.scrollIntoView({ block: 'nearest' })
}

// When the feeds pane becomes the active mobile screen, reveal and scroll to the
// currently selected feed so the user lands on the context they left. A feed
// inside a collapsed folder has no rendered row, so expand its container first,
// then scroll once the row is on screen (after the next render).
function revealActiveFeed() {
  void revealFeed(nav.state.feedId)
}
watch(
  () => props.active,
  (active) => {
    if (active) revealActiveFeed()
  },
)

// Scroll the feed tree so the given feed's row is visible: expand its container
// first (a collapsed folder/group has no rendered row), clearing a name search
// that would otherwise hide it. Used when selecting a feed from the reader.
async function scrollToFeed(feedId: number | null) {
  if (feedId == null) return
  if (search.value.trim()) search.value = ''
  await revealFeed(feedId)
}

defineExpose({ scrollToFeed })

const addFolder = useLoading(async () => {
  const name = newFolderName.value.trim()
  if (!name) {
    toast.error(t('errors.folder_name_required'))
    newFolderInput.value?.focus()
    return
  }
  try {
    await feeds.addFolder(name)
    newFolderName.value = ''
  } catch (e) {
    toast.fromError(e)
  }
})

function openEdit(feed: Feed) {
  feedToEdit.value = feed
  editOpen.value = true
}

function openRenameFolder(folder: { id: number; name: string }) {
  folderToRename.value = folder
  renameOpen.value = true
}

function confirmDelete(kind: 'feed' | 'folder', id: number, name: string) {
  pendingDelete.value = { kind, id, name }
  confirmOpen.value = true
}

async function doDelete() {
  const target = pendingDelete.value
  if (!target) return
  try {
    if (target.kind === 'feed') {
      if (nav.state.feedId === target.id) {
        nav.selectFeed(null)
      }
      await feeds.deleteFeed(target.id)
    } else {
      await feeds.deleteFolder(target.id)
    }
    toast.success(target.kind === 'feed' ? t('feeds.feedDeleted') : t('feeds.folderDeleted'))
    pendingDelete.value = null
  } catch (e) {
    toast.fromError(e)
    throw e
  }
}

function selectAll() {
  nav.clear()
}

function selectFeed(id: number) {
  nav.selectFeed(id)
}

function onDragStart(feed: Feed, event: DragEvent) {
  draggingFeedId.value = feed.id
  event.dataTransfer?.setData('text/plain', `feed:${feed.id}`)
  if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move'
}

function onFolderDragStart(folder: { id: number }, event: DragEvent) {
  if (!canReorderFolders.value) return
  draggingFolderId.value = folder.id
  event.dataTransfer?.setData('text/plain', `folder:${folder.id}`)
  if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move'
}

function onDragEnd() {
  draggingFeedId.value = null
  draggingFolderId.value = null
  dropTarget.value = null
  folderDrop.value = null
}

function onDragOver(target: number | null) {
  if (draggingFeedId.value == null) return
  dropTarget.value = { folderId: target }
}

function onFolderDragOver(folderId: number, event: DragEvent) {
  if (draggingFolderId.value != null) {
    if (draggingFolderId.value === folderId) {
      folderDrop.value = null
      return
    }
    const rect = (event.currentTarget as HTMLElement).getBoundingClientRect()
    const position = event.clientY < rect.top + rect.height / 2 ? 'before' : 'after'
    folderDrop.value = { folderId, position }
    if (event.dataTransfer) event.dataTransfer.dropEffect = 'move'
    return
  }
  onDragOver(folderId)
}

async function onDrop(target: number | null) {
  dropTarget.value = null
  const id = draggingFeedId.value
  draggingFeedId.value = null
  if (id == null) return
  const feed = feeds.state.feeds.find((f) => f.id === id)
  if (!feed || feed.folder_id === target) return
  try {
    await feeds.moveFeed(id, target)
  } catch (e) {
    toast.fromError(e)
  }
}

async function onFolderDrop(folderId: number) {
  if (draggingFolderId.value != null) {
    await dropFolder(folderId)
    return
  }
  await onDrop(folderId)
}

async function dropFolder(targetId: number) {
  const id = draggingFolderId.value
  const drop = folderDrop.value
  draggingFolderId.value = null
  folderDrop.value = null
  if (id == null || id === targetId || !drop) return
  const current = feeds.state.tree.folderNodes.map((node) => node.id)
  const ids = moveFolderOrder(current, id, targetId, drop.position)
  if (ids.every((folderId, i) => folderId === current[i])) return
  try {
    await feeds.reorderFolders(ids)
  } catch (e) {
    toast.fromError(e)
  }
}

function folderIcon(id: number): string {
  if (feeds.isFolderLoading(id)) return 'i-lucide-loader-circle spin'
  return isCollapsed(id) ? 'i-lucide-folder' : 'i-lucide-folder-open'
}

function folderTitle(id: number): string {
  return isCollapsed(id) ? t('feeds.expandFolder') : t('feeds.collapseFolder')
}

function uncategorizedFolderIcon(): string {
  if (feeds.isFolderLoading(null)) return 'i-lucide-loader-circle spin'
  return uncategorizedCollapsed.value ? 'i-lucide-folder' : 'i-lucide-folder-open'
}

function uncategorizedFolderTitle(): string {
  return uncategorizedCollapsed.value ? t('feeds.expand') : t('feeds.collapse')
}

async function refreshAll() {
  if (feeds.state.refresh.running) return
  try {
    await feeds.refreshAll()
    const { failed } = feeds.state.refresh
    toast.success(failed > 0 ? t('feeds.refreshedFailed', { count: failed }) : t('feeds.refreshed'))
  } catch (e) {
    toast.fromError(e)
  }
}

const refreshPercent = computed(() => {
  const { total, done } = feeds.state.refresh
  return total > 0 ? Math.round((done / total) * 100) : 0
})

const deleteMessage = computed(() => {
  const target = pendingDelete.value
  if (!target) return ''
  return t(target.kind === 'feed' ? 'feeds.deleteFeedMessage' : 'feeds.deleteFolderMessage', {
    name: target.name,
  })
})
</script>

<template>
  <aside class="feeds">
    <header class="feeds__header">
      <Button variant="ghost" size="sm" :title="t('feeds.closeMenu')" class="feeds__close" @click="emit('close')">
        <span aria-hidden="true" class="i-lucide-chevron-left text-[16px]" />
      </Button>
      <span class="brand"><AppMark :size="16" /> TinyRSS</span>
      <div class="feeds__actions">
        <Button variant="ghost" size="sm" :disabled="feeds.state.refresh.running" :title="t('feeds.refreshAll')" @click="refreshAll">
          <span aria-hidden="true" class="i-lucide-refresh-cw text-[16px]" :class="{ spin: feeds.state.refresh.running }" />
        </Button>
      </div>
    </header>

    <div v-if="feeds.state.refresh.running" class="refresh-bar" role="progressbar"
      aria-valuemin="0" aria-valuemax="100" :aria-valuenow="refreshPercent">
      <div class="refresh-bar__track">
        <div class="refresh-bar__fill" :style="{ width: refreshPercent + '%' }" />
      </div>
      <span class="refresh-bar__label">
        {{ t('feeds.refreshing', { done: feeds.state.refresh.done, total: feeds.state.refresh.total }) }}<template v-if="feeds.state.refresh.currentTitle"> · {{ feeds.state.refresh.currentTitle }}</template>
      </span>
    </div>

    <div class="add">
      <input :value="search" class="add__input" :placeholder="t('feeds.searchPlaceholder')" :aria-label="t('feeds.searchPlaceholder')" @input="onSearchInput" />
      <Button size="sm" :title="t('feeds.addFeed')" @click="addFeedOpen = true"><span aria-hidden="true" class="i-lucide-plus text-[16px]" /></Button>
    </div>

    <nav ref="treeRef" class="tree">
      <div v-if="feeds.state.loading && !feeds.state.folders.length && !feeds.state.feeds.length" class="tree__loading" role="status" aria-live="polite">
        <span aria-hidden="true" class="spin i-lucide-loader-circle" />
        {{ t('feeds.loading') }}
      </div>
      <template v-else>
        <div class="row row--inbox" :class="{ active: nav.state.feedId === null }" @click="selectAll">
          <span aria-hidden="true" class="i-lucide-rss text-[16px]" />
          <span class="row__label">{{ t('feeds.allArticles') }}</span>
          <Badge :count="filteredTree.totalUnread" />
        </div>

        <div class="row row--inbox" :class="{ active: route.path === '/stats' }" @click="router.push('/stats')">
          <span aria-hidden="true" class="i-lucide-chart-line text-[16px]" />
          <span class="row__label">{{ t('feeds.statistics') }}</span>
        </div>

        <section v-for="folder in filteredTree.folderNodes" :key="folder.id" class="folder">
          <div
            class="row"
            :class="{
              dragging: draggingFolderId === folder.id,
              'drop-target': draggingFeedId != null && dropTarget?.folderId === folder.id,
              'drop-before': folderDrop?.folderId === folder.id && folderDrop.position === 'before',
              'drop-after': folderDrop?.folderId === folder.id && folderDrop.position === 'after',
            }"
            :title="folderTitle(folder.id)"
            :draggable="canReorderFolders"
            @click="onFolderClick(folder.id)"
            @dragstart="onFolderDragStart(folder, $event)"
            @dragend="onDragEnd"
            @dragover.prevent="onFolderDragOver(folder.id, $event)"
            @drop="onFolderDrop(folder.id)"
          >
            <span
              aria-hidden="true"
              class="text-[16px]"
              :class="folderIcon(folder.id)"
            />
            <span class="row__label">{{ folder.name }}</span>
            <Badge :count="folder.unread" />
            <button class="row__act" :title="t('feeds.renameFolder')" @click.stop="openRenameFolder({ id: folder.id, name: folder.name })">
              <span aria-hidden="true" class="i-lucide-pencil text-[13px]" />
            </button>
            <button class="row__act row__act--danger" :title="t('feeds.deleteFolder')" @click.stop="confirmDelete('folder', folder.id, folder.name)">
              <span aria-hidden="true" class="i-lucide-trash text-[13px]" />
            </button>
          </div>
          <div v-if="isFolderOpen(folder.id)" class="folder__feeds">
            <Tooltip
              v-for="feed in folder.feeds"
              :key="feed.id"
              :text="feed.fetch_error"
              :disabled="!feed.fetch_error || isMobile"
            >
              <div
                class="row row--feed"
                :class="{ active: nav.state.feedId === feed.id, dragging: draggingFeedId === feed.id }"
                draggable="true"
                @click="selectFeed(feed.id)"
                @dragstart="onDragStart(feed, $event)"
                @dragend="onDragEnd"
              >
                <SiteFavicon :url="feed.site_url || feed.feed_url" :size="14" />
                <span class="row__label row__label--clip">{{ feed.title }}</span>
                <Badge :count="feed.unread" />
                <span v-if="feed.fetch_error" class="feed__err" :aria-label="t('feeds.fetchError')" />
                <button class="row__act" :title="t('feeds.editFeed')" @click.stop="openEdit(feed)"><span aria-hidden="true" class="i-lucide-pencil text-[13px]" /></button>
                <button class="row__act row__act--danger" :title="t('feeds.deleteFeed')" @click.stop="confirmDelete('feed', feed.id, feed.title)"><span aria-hidden="true" class="i-lucide-trash text-[13px]" /></button>
              </div>
            </Tooltip>
          </div>
        </section>

        <section class="folder">
          <div
            class="row row--inbox"
            :class="{ 'drop-target': dropTarget !== null && dropTarget.folderId === null }"
            :title="uncategorizedFolderTitle()"
            @click="onUncategorizedClick()"
            @dragover.prevent="onDragOver(null)"
            @drop="onDrop(null)"
          >
            <span
              aria-hidden="true"
              class="text-[16px]"
              :class="uncategorizedFolderIcon()"
            />
            <span class="row__label">{{ t('feeds.uncategorized') }}</span>
            <Badge :count="filteredTree.uncategorizedUnread" />
          </div>
          <div v-if="expanded || !uncategorizedCollapsed" class="folder__feeds">
            <Tooltip
              v-for="feed in filteredTree.uncategorized"
              :key="feed.id"
              :text="feed.fetch_error"
              :disabled="!feed.fetch_error || isMobile"
            >
              <div
                class="row row--feed"
                :class="{ active: nav.state.feedId === feed.id, dragging: draggingFeedId === feed.id }"
                draggable="true"
                @click="selectFeed(feed.id)"
                @dragstart="onDragStart(feed, $event)"
                @dragend="onDragEnd"
              >
                <SiteFavicon :url="feed.site_url || feed.feed_url" :size="14" />
                <span class="row__label row__label--clip">{{ feed.title }}</span>
                <Badge :count="feed.unread" />
                <span v-if="feed.fetch_error" class="feed__err" :aria-label="t('feeds.fetchError')" />
                <button class="row__act" :title="t('feeds.editFeed')" @click.stop="openEdit(feed)"><span aria-hidden="true" class="i-lucide-pencil text-[13px]" /></button>
                <button class="row__act row__act--danger" :title="t('feeds.deleteFeed')" @click.stop="confirmDelete('feed', feed.id, feed.title)"><span aria-hidden="true" class="i-lucide-trash text-[13px]" /></button>
              </div>
            </Tooltip>
          </div>
        </section>
      </template>
    </nav>

    <footer class="feeds__footer">
      <form class="add" @submit.prevent="addFolder">
        <input ref="newFolderInput" v-model="newFolderName" class="add__input" :placeholder="t('feeds.newFolderPlaceholder')" :aria-label="t('feeds.newFolderPlaceholder')" />
        <Button size="sm" type="submit" :title="t('feeds.addFolder')" :loading="addFolder.isLoading"><span aria-hidden="true" class="i-lucide-plus text-[16px]" /></Button>
      </form>
      <div class="footer__bar">
        <Button variant="ghost" size="sm" class="logout" @click="auth.logout()">
          <span aria-hidden="true" class="i-lucide-log-out text-[16px]" /> {{ t('feeds.logOut') }}
        </Button>
        <div class="footer__actions">
          <span class="version" :title="`TinyRSS v${pkg.version}`">v{{ pkg.version }}</span>
          <Button variant="ghost" size="sm" :title="t('feeds.settings')" @click="settingsOpen = true">
            <span aria-hidden="true" class="i-lucide-settings text-[16px]" />
          </Button>
        </div>
      </div>
    </footer>

    <SettingsModal v-model="settingsOpen" />
    <AddFeedModal v-model="addFeedOpen" :preset-url="addFeedPreset" />
    <EditFeedModal :feed="feedToEdit" v-model="editOpen" />
    <RenameFolderModal :folder="folderToRename" v-model="renameOpen" />
    <ConfirmDialog
      v-model="confirmOpen"
      :title="t('common.delete')"
      :message="deleteMessage"
      :confirm-text="t('common.delete')"
      :confirm-fn="doDelete"
    />
  </aside>
</template>

<style scoped>
.feeds {
  display: flex;
  flex-direction: column;
  width: 280px;
  min-width: 280px;
  height: 100%;
  border-right: 1px solid var(--border);
  background: var(--bg-subtle);
}
.feeds__close {
  display: none;
}
@media (max-width: 768px) {
  .feeds__close {
    display: inline-flex;
  }
  .feeds {
    width: 100%;
    min-width: 0;
    flex: 1 1 auto;
    border-right: 0;
  }
}
.feeds__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px;
  border-bottom: 1px solid var(--border-subtle);
}
.feeds__actions {
  display: flex;
  align-items: center;
  gap: 8px;
}
.brand {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-weight: 700;
  color: var(--accent);
}
.add {
  display: flex;
  gap: 6px;
  padding: 8px 12px;
}
.refresh-bar {
  padding: 6px 12px;
  border-bottom: 1px solid var(--border-subtle);
}
.refresh-bar__track {
  height: 4px;
  border-radius: 2px;
  background: var(--accent-soft);
  overflow: hidden;
}
.refresh-bar__fill {
  height: 100%;
  background: var(--accent);
  transition: width 0.2s ease;
}
.refresh-bar__label {
  display: block;
  margin-top: 5px;
  font-size: 12px;
  color: var(--text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.add__input {
  flex: 1;
  min-width: 0;
  padding: 6px 8px;
  border: 1px solid var(--border-strong);
  border-radius: 6px;
  font: inherit;
  font-size: 13px;
}
.tree {
  flex: 1;
  overflow-y: auto;
  padding: 6px 8px 12px;
}
.tree__loading {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 24px 0;
  font-size: 13px;
  color: var(--text-faint);
}
.row {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 7px;
  border-radius: 6px;
  color: var(--text-secondary);
  cursor: pointer;
  font-size: 13px;
}
.row:hover {
  background: var(--bg-hover);
}
.row.active {
  background: var(--surface-active);
  color: var(--accent-soft-text);
}
.row--feed {
  padding-left: 22px;
  font-size: 12.5px;
}
.row__label {
  flex: 1;
  min-width: 0;
}
.row__label--clip {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.row__act {
  display: none;
  border: 0;
  background: none;
  color: var(--text-faint);
  cursor: pointer;
  padding: 3px;
  border-radius: 5px;
  transition: background-color 0.12s ease, color 0.12s ease;
}
.row__act:hover {
  background: var(--bg-hover);
  color: var(--text);
}
.row__act--danger:hover {
  background: var(--danger-bg);
  color: var(--danger);
}
.row__act:active {
  transform: translateY(0.5px);
}
.row__act:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: -1px;
}
.feed__err {
  flex: none;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--danger);
}
.row:hover .row__act {
  display: inline-flex;
}
.row.dragging {
  opacity: 0.4;
}
.row.drop-target {
  outline: 1px dashed var(--accent);
  outline-offset: -1px;
  background: var(--accent-soft);
}
.row.drop-before {
  box-shadow: inset 0 2px 0 var(--accent);
}
.row.drop-after {
  box-shadow: inset 0 -2px 0 var(--accent);
}
.feeds__footer {
  display: flex;
  flex-direction: column;
  gap: 4px;
  border-top: 1px solid var(--border-subtle);
}
.footer__bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 12px 12px;
}
.footer__actions {
  display: flex;
  align-items: center;
  gap: 8px;
}
.version {
  font-size: 12px;
  color: var(--text-faint);
  white-space: nowrap;
}
.spin {
  animation: refresh-spin 1s linear infinite;
}
@keyframes refresh-spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
