import { reactive, readonly, type DeepReadonly } from 'vue'
import { api } from '../api/endpoints'
import type { Feed, Folder, RefreshResult } from '../types/models'

export interface FolderNode {
  id: number
  name: string
  sortOrder: number
  feeds: Feed[]
  unread: number
}

export interface TreeShape {
  folderNodes: FolderNode[]
  uncategorized: Feed[]
  uncategorizedUnread: number
  totalFeeds: number
  totalUnread: number
}

export interface TreeShapeOptions {
  folderUnread?: (folder: Folder, computed: number) => number
  uncategorizedUnread?: number
  totalFeeds?: number
  totalUnread?: number
}

export function buildTree(
  feeds: readonly Feed[],
  folders: readonly Folder[],
  options: TreeShapeOptions = {},
): TreeShape {
  const sorted = [...feeds].sort((a, b) => a.title.localeCompare(b.title))
  const folderNodes = folders
    .map((f) => {
      const folderFeeds = sorted.filter((x) => x.folder_id === f.id)
      const computed = folderFeeds.reduce((s, x) => s + x.unread, 0)
      return {
        id: f.id,
        name: f.name,
        sortOrder: f.sort_order,
        feeds: folderFeeds,
        unread: options.folderUnread ? options.folderUnread(f, computed) : computed,
      }
    })
    .sort((a, b) => a.sortOrder - b.sortOrder)
  const uncategorized = sorted.filter((x) => x.folder_id === null)
  return {
    folderNodes,
    uncategorized,
    uncategorizedUnread: options.uncategorizedUnread ?? uncategorized.reduce((s, x) => s + x.unread, 0),
    totalFeeds: options.totalFeeds ?? sorted.length,
    totalUnread: options.totalUnread ?? feeds.reduce((s, x) => s + x.unread, 0),
  }
}

export function moveFolderOrder(
  ids: readonly number[],
  dragId: number,
  targetId: number,
  position: 'before' | 'after',
): number[] {
  const out = ids.filter((id) => id !== dragId)
  const targetIndex = out.indexOf(targetId)
  if (targetIndex < 0) return [...ids]
  out.splice(position === 'before' ? targetIndex : targetIndex + 1, 0, dragId)
  return out
}

export interface UpdateFeedPatch {
  title: string
  feed_url?: string
  site_url?: string
  description?: string
  proxy_url?: string
  folder_id?: number | null
}

export interface AddFeedPatch {
  feed_url: string
  title?: string
  site_url?: string
  description?: string
  proxy_url?: string
  folder_id?: number | null
}

export interface RefreshState {
  running: boolean
  total: number
  done: number
  failed: number
  newItems: number
  currentTitle: string
}

export interface FeedsTreeState {
  feeds: Feed[]
  folders: Folder[]
  tree: TreeShape
  loading: boolean
  loadingFolders: string[]
  refresh: RefreshState
  totalFeeds: number
  totalUnread: number
}

export interface FeedsStore {
  state: DeepReadonly<FeedsTreeState>
  reload: () => Promise<void>
  loadFolder: (folderId: number | null) => Promise<void>
  loadAllFeeds: () => Promise<void>
  isFolderLoading: (folderId: number | null) => boolean
  ensureFeed: (id: number) => Promise<Feed>
  /** Adjust a feed's unread count by delta (e.g. an item marked read/unread) and rebuild derived badges. */
  adjustUnread: (feedId: number, delta: number, folderId?: number | null) => void
  addFeed: (patch: AddFeedPatch) => Promise<Feed>
  updateFeed: (id: number, patch: UpdateFeedPatch) => Promise<void>
  deleteFeed: (id: number) => Promise<void>
  moveFeed: (id: number, folderId: number | null) => Promise<void>
  addFolder: (name: string) => Promise<void>
  renameFolder: (id: number, name: string) => Promise<void>
  reorderFolders: (ids: number[]) => Promise<void>
  deleteFolder: (id: number) => Promise<void>
  refreshAll: () => Promise<void>
  refreshFeed: (id: number) => Promise<void>
  resumeRefresh: () => Promise<void>
  setRenderMode: (id: number, mode: number) => Promise<void>
  markAllRead: () => Promise<void>
  importOpmlForm: (form: FormData) => Promise<number>
  exportOpmlText: () => Promise<string>
}

const UNCATEGORIZED_KEY = 'uncategorized'

export function createFeedsStore(): FeedsStore {
  const raw = reactive<FeedsTreeState>({
    feeds: [],
    folders: [],
    tree: {
      folderNodes: [],
      uncategorized: [],
      uncategorizedUnread: 0,
      totalFeeds: 0,
      totalUnread: 0,
    },
    loading: false,
    loadingFolders: [],
    refresh: { running: false, total: 0, done: 0, failed: 0, newItems: 0, currentTitle: '' },
    totalFeeds: 0,
    totalUnread: 0,
  })

  const loadedFolders = new Set<string>()
  const pendingFolders = new Map<string, Promise<void>>()
  const demandedFeeds = new Set<number>()
  let allLoaded = false
  let pendingAll: Promise<void> | null = null

  function folderKey(folderId: number | null): string {
    return folderId === null ? UNCATEGORIZED_KEY : String(folderId)
  }

  function rebuild() {
    const folderUnread = new Map<number, number>()
    for (const folder of raw.folders) {
      const loadedUnread = raw.feeds
        .filter((f) => f.folder_id === folder.id)
        .reduce((sum, f) => sum + f.unread, 0)
      folderUnread.set(folder.id, typeof folder.unread === 'number' ? folder.unread : loadedUnread)
    }
    const foldersUnread = [...folderUnread.values()].reduce((sum, n) => sum + n, 0)
    raw.tree = buildTree(raw.feeds, raw.folders, {
      folderUnread: (folder, computed) => folderUnread.get(folder.id) ?? computed,
      uncategorizedUnread: Math.max(0, raw.totalUnread - foldersUnread),
      totalFeeds: raw.totalFeeds,
      totalUnread: raw.totalUnread,
    })
  }

  function applyRefresh(r: RefreshResult) {
    raw.refresh = {
      running: r.running,
      total: r.total,
      done: r.done,
      failed: r.failed,
      newItems: r.new_items,
      currentTitle: r.current_feed_title,
    }
  }

  // Poll the background refresh-all job until it stops, applying progress to
  // the tree state as it goes. Shared by refreshAll and resumeRefresh.
  async function pollRefresh() {
    for (;;) {
      const job = await api.refreshProgress()
      applyRefresh(job)
      if (!job.running) break
      await sleep(500)
    }
  }

  async function reload() {
    raw.loading = true
    try {
      const [folders, stats] = await Promise.all([api.listFolders(), api.stats()])
      raw.folders = folders
      raw.totalFeeds = stats.feeds
      raw.totalUnread = stats.unread
      const validKeys = new Set(folders.map((f) => folderKey(f.id)))
      for (const key of [...loadedFolders]) {
        if (key !== UNCATEGORIZED_KEY && !validKeys.has(key)) loadedFolders.delete(key)
      }
      if (allLoaded) {
        raw.feeds = await api.listFeeds()
      } else if (loadedFolders.size) {
        const groups = await Promise.all(
          [...loadedFolders].map((key) =>
            api.listFeeds(key === UNCATEGORIZED_KEY ? null : Number(key)),
          ),
        )
        raw.feeds = groups.flat()
      } else {
        raw.feeds = []
      }
      const missing = [...demandedFeeds].filter((id) => !raw.feeds.some((f) => f.id === id))
      if (missing.length) {
        const fetched = await Promise.all(
          missing.map(async (id) => {
            try {
              return await api.getFeed(id)
            } catch {
              demandedFeeds.delete(id)
              return null
            }
          }),
        )
        raw.feeds = raw.feeds.concat(fetched.filter((f): f is Feed => f != null))
      }
      rebuild()
    } finally {
      raw.loading = false
    }
  }

  async function loadFolder(folderId: number | null) {
    if (allLoaded) return
    const key = folderKey(folderId)
    if (loadedFolders.has(key)) return
    const pending = pendingFolders.get(key)
    if (pending) return pending
    raw.loadingFolders.push(key)
    const task = (async () => {
      const fetched = await api.listFeeds(folderId)
      raw.feeds = raw.feeds.filter((f) => f.folder_id !== folderId).concat(fetched)
      loadedFolders.add(key)
      rebuild()
    })()
    pendingFolders.set(key, task)
    try {
      await task
    } finally {
      pendingFolders.delete(key)
      raw.loadingFolders = raw.loadingFolders.filter((k) => k !== key)
    }
  }

  async function loadAllFeeds() {
    if (allLoaded) return
    if (pendingAll) return pendingAll
    const keys = [UNCATEGORIZED_KEY, ...raw.folders.map((f) => folderKey(f.id))]
    raw.loadingFolders = [...new Set([...raw.loadingFolders, ...keys])]
    const task = (async () => {
      const feeds = await api.listFeeds()
      raw.feeds = feeds
      allLoaded = true
      for (const folder of raw.folders) loadedFolders.add(folderKey(folder.id))
      loadedFolders.add(UNCATEGORIZED_KEY)
      rebuild()
    })()
    pendingAll = task
    try {
      await task
    } finally {
      pendingAll = null
      raw.loadingFolders = raw.loadingFolders.filter((k) => !keys.includes(k))
    }
  }

  async function ensureFeed(id: number): Promise<Feed> {
    const existing = raw.feeds.find((f) => f.id === id)
    if (existing) return existing
    demandedFeeds.add(id)
    let feed: Feed
    try {
      feed = await api.getFeed(id)
    } catch (e) {
      demandedFeeds.delete(id)
      throw e
    }
    const index = raw.feeds.findIndex((f) => f.id === id)
    if (index >= 0) raw.feeds[index] = feed
    else raw.feeds.push(feed)
    rebuild()
    return feed
  }

  return {
    state: readonly(raw),
    reload,
    loadFolder,
    loadAllFeeds,
    isFolderLoading: (folderId) => raw.loadingFolders.includes(folderKey(folderId)),
    ensureFeed,
    adjustUnread(feedId: number, delta: number, folderId?: number | null) {
      const feed = raw.feeds.find((f) => f.id === feedId)
      if (!feed && folderId === undefined) return
      const targetFolder = feed ? feed.folder_id : folderId ?? null
      let applied = delta
      if (feed) {
        const before = feed.unread
        feed.unread = Math.max(0, before + delta)
        applied = feed.unread - before
      }
      if (targetFolder != null) {
        const folder = raw.folders.find((f) => f.id === targetFolder)
        if (folder) {
          const before = typeof folder.unread === 'number'
            ? folder.unread
            : raw.feeds.filter((f) => f.folder_id === folder.id).reduce((sum, f) => sum + f.unread, 0)
          folder.unread = Math.max(0, before + applied)
        }
      }
      raw.totalUnread = Math.max(0, raw.totalUnread + applied)
      rebuild()
    },
    async addFeed(patch: AddFeedPatch) {
      const feed = await api.createFeed(patch)
      await reload()
      return feed
    },
    updateFeed: async (id, patch) => {
      await api.updateFeed(id, patch)
      await reload()
    },
    deleteFeed: async (id) => {
      await api.deleteFeed(id)
      await reload()
    },
    moveFeed: async (id, folderId) => {
      const feed = raw.feeds.find((f) => f.id === id)
      await api.updateFeed(id, { title: feed?.title ?? '', folder_id: folderId })
      await reload()
    },
    addFolder: async (name) => {
      await api.createFolder(name)
      await reload()
    },
    renameFolder: async (id, name) => {
      await api.updateFolder(id, name)
      await reload()
    },
    reorderFolders: async (ids) => {
      await api.reorderFolders(ids)
      await reload()
    },
    deleteFolder: async (id) => {
      await api.deleteFolder(id)
      await reload()
    },
    async refreshAll() {
      await api.refreshAllFeeds()
      await pollRefresh()
      await reload()
    },
    refreshFeed: async (id) => {
      await api.refreshFeed(id)
      await reload()
    },
    // Pick up a refresh-all still running on the server (e.g. after a page
    // reload): keep driving the progress bar, then resync the tree when done.
    async resumeRefresh() {
      const job = await api.refreshProgress()
      if (!job.running) return
      await pollRefresh()
      await reload()
    },
    setRenderMode: async (id, mode) => {
      const updated = await api.setFeedRenderMode(id, mode)
      const feed = raw.feeds.find((f) => f.id === id)
      if (feed) feed.render_mode = updated.render_mode
    },
    markAllRead: async () => {
      await api.readAll(null)
      await reload()
    },
    importOpmlForm: async (form) => {
      const res = await api.importOpml(form)
      await reload()
      return res.added
    },
    exportOpmlText: () => api.exportOpml(),
  }
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}
