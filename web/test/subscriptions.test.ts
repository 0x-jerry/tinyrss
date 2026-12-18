import { describe, it, expect, vi } from 'vitest'
import { createFeedsStore, moveFolderOrder } from '../src/store/feeds'
import { api } from '../src/api/endpoints'
import type { Feed, Folder, RefreshResult } from '../src/types/models'

vi.mock('../src/api/endpoints', () => ({
  api: {
    listFeeds: vi.fn(),
    listFolders: vi.fn(),
    createFeed: vi.fn(),
    updateFeed: vi.fn(),
    deleteFeed: vi.fn(),
    refreshFeed: vi.fn(),
    setFeedRenderMode: vi.fn(),
    refreshAllFeeds: vi.fn(),
    refreshProgress: vi.fn(),
    readAll: vi.fn(),
    createFolder: vi.fn(),
    updateFolder: vi.fn(),
    reorderFolders: vi.fn(),
    deleteFolder: vi.fn(),
    importOpml: vi.fn(),
    exportOpml: vi.fn(),
    stats: vi.fn(),
    getFeed: vi.fn(),
  },
}))

function withFeedsTree(feeds: Feed[], folders: Folder[] = []) {
  vi.mocked(api.listFeeds).mockReset()
  vi.mocked(api.listFolders).mockReset()
  vi.mocked(api.stats).mockReset()
  vi.mocked(api.listFeeds).mockImplementation(async (folderId?: number | null) => {
    if (folderId === undefined) return feeds
    return feeds.filter((f) => f.folder_id === folderId)
  })
  vi.mocked(api.listFolders).mockResolvedValue(folders)
  vi.mocked(api.stats).mockResolvedValue({
    feeds: feeds.length,
    items: 0,
    unread: feeds.reduce((sum, f) => sum + f.unread, 0),
  })
  return createFeedsStore()
}

describe('feedsTree provider import/export', () => {
  it('imports an OPML file and reloads the tree', async () => {
    vi.mocked(api.importOpml).mockResolvedValue({ added: 3 })
    withFeedsTree([] as Feed[])

    const provider = createFeedsStore()
    const added = await provider.importOpmlForm(new FormData())

    expect(added).toBe(3)
    expect(api.importOpml).toHaveBeenCalledWith(expect.any(FormData))
    // reload() refreshes folder metadata; no folder is open, so no feeds load.
    expect(api.listFeeds).not.toHaveBeenCalled()
    expect(api.listFolders).toHaveBeenCalled()
  })

  it('returns the exported OPML text', async () => {
    const opml = '<?xml version="1.0"?><opml version="2.0"><body/></opml>'
    vi.mocked(api.exportOpml).mockResolvedValue(opml)

    const provider = createFeedsStore()

    await expect(provider.exportOpmlText()).resolves.toBe(opml)
  })

  it('adds a feed into the chosen group and reloads the tree', async () => {
    const feed = { id: 9, title: 'New', render_mode: 0 } as Feed
    vi.mocked(api.createFeed).mockResolvedValue(feed)
    withFeedsTree([] as Feed[])

    const provider = createFeedsStore()
    const created = await provider.addFeed({ feed_url: 'https://x.example/rss', folder_id: 3 })

    expect(created).toBe(feed)
    expect(api.createFeed).toHaveBeenCalledWith({ feed_url: 'https://x.example/rss', folder_id: 3 })
    expect(api.listFolders).toHaveBeenCalled()
  })

  it('updates a feed and reloads the tree', async () => {
    const feed = { id: 10, title: 'Old', render_mode: 0 } as Feed
    vi.mocked(api.updateFeed).mockResolvedValue({ ...feed, title: 'New' })
    withFeedsTree([feed])

    const provider = createFeedsStore()
    const patch = {
      title: 'New',
      feed_url: 'https://x.example/rss2',
      site_url: 'https://x.example',
      description: 'desc',
      folder_id: 3,
    }
    await provider.updateFeed(10, patch)

    expect(api.updateFeed).toHaveBeenCalledWith(10, patch)
    expect(api.listFolders).toHaveBeenCalled()
  })

  it('sets the render mode on a feed and reflects it in state', async () => {
    const feed = { id: 7, folder_id: null, render_mode: 0 } as Feed
    vi.mocked(api.setFeedRenderMode).mockResolvedValue({ ...feed, render_mode: 1 })
    const provider = withFeedsTree([feed])
    await provider.reload()
    await provider.loadFolder(null)

    await provider.setRenderMode(7, 1)

    expect(api.setFeedRenderMode).toHaveBeenCalledWith(7, 1)
    expect(provider.state.feeds.find((f) => f.id === 7)?.render_mode).toBe(1)
  })

  it('persists server render mode', async () => {
    const feed = { id: 8, folder_id: null, render_mode: 0 } as Feed
    vi.mocked(api.setFeedRenderMode).mockResolvedValue({ ...feed, render_mode: 2 })
    const provider = withFeedsTree([feed])
    await provider.reload()
    await provider.loadFolder(null)

    await provider.setRenderMode(8, 2)

    expect(provider.state.feeds.find((f) => f.id === 8)?.render_mode).toBe(2)
  })

  it('polls refresh progress until idle then reloads', async () => {
    const running: RefreshResult = {
      running: true,
      total: 2,
      done: 1,
      failed: 0,
      new_items: 0,
      current_feed_id: 1,
      current_feed_title: 'A',
    }
    const idle: RefreshResult = {
      running: false,
      total: 2,
      done: 2,
      failed: 0,
      new_items: 3,
      current_feed_id: 0,
      current_feed_title: '',
    }
    vi.mocked(api.refreshAllFeeds).mockResolvedValue(running)
    vi.mocked(api.refreshProgress)
      .mockResolvedValueOnce(running)
      .mockResolvedValueOnce(idle)
    withFeedsTree([] as Feed[])

    const provider = createFeedsStore()
    await provider.refreshAll()

    expect(api.refreshAllFeeds).toHaveBeenCalled()
    expect(api.refreshProgress).toHaveBeenCalledTimes(2)
    // reload() refreshes folders once the job is idle.
    expect(api.listFolders).toHaveBeenCalled()
    expect(provider.state.refresh).toMatchObject({ running: false, total: 2, done: 2, failed: 0 })
  })

  it('resumeRefresh is a no-op when no job is running', async () => {
    const idle: RefreshResult = {
      running: false,
      total: 2,
      done: 2,
      failed: 0,
      new_items: 0,
      current_feed_id: 0,
      current_feed_title: '',
    }
    vi.mocked(api.refreshProgress).mockResolvedValue(idle)
    const provider = withFeedsTree([{ id: 5, title: 'F', render_mode: 0 } as Feed])

    await provider.resumeRefresh()

    // No polling continues and the tree is not reloaded.
    expect(api.refreshProgress).toHaveBeenCalledTimes(1)
    expect(api.listFeeds).not.toHaveBeenCalled()
    expect(provider.state.refresh).toMatchObject({ running: false })
  })

  it('resumeRefresh polls an in-flight job to idle then reloads', async () => {
    const running: RefreshResult = {
      running: true,
      total: 3,
      done: 1,
      failed: 0,
      new_items: 2,
      current_feed_id: 2,
      current_feed_title: 'B',
    }
    const idle: RefreshResult = {
      running: false,
      total: 3,
      done: 3,
      failed: 0,
      new_items: 2,
      current_feed_id: 0,
      current_feed_title: '',
    }
    vi.mocked(api.refreshProgress)
      .mockResolvedValueOnce(running)
      .mockResolvedValueOnce(idle)
    const provider = withFeedsTree([{ id: 1, title: 'A', render_mode: 0 } as Feed])

    await provider.resumeRefresh()

    expect(api.refreshProgress).toHaveBeenCalledTimes(2)
    // reload() refreshes folders once the resumed job is idle.
    expect(api.listFolders).toHaveBeenCalled()
    expect(provider.state.refresh).toMatchObject({ running: false, total: 3, done: 3 })
  })
})

describe('moveFolderOrder', () => {
  it('moves a folder before or after a target', () => {
    expect(moveFolderOrder([1, 2, 3], 3, 1, 'before')).toEqual([3, 1, 2])
    expect(moveFolderOrder([1, 2, 3], 1, 2, 'after')).toEqual([2, 1, 3])
    expect(moveFolderOrder([1, 2, 3], 1, 1, 'before')).toEqual([1, 2, 3])
    expect(moveFolderOrder([1, 2, 3], 1, 9, 'after')).toEqual([1, 2, 3])
  })
})

describe('feedsTree reorderFolders', () => {
  it('persists the new folder order and reloads the tree', async () => {
    const folders = [
      { id: 1, name: 'A', sort_order: 0 },
      { id: 2, name: 'B', sort_order: 1 },
    ] as Folder[]
    vi.mocked(api.reorderFolders).mockResolvedValue(folders)
    const provider = withFeedsTree([], folders)
    await provider.reload()

    await provider.reorderFolders([2, 1])

    expect(api.reorderFolders).toHaveBeenCalledWith([2, 1])
    expect(api.listFolders).toHaveBeenCalled()
  })
})

describe('feedsTree adjustUnread', () => {
  it('adjusts feed, folder, and total unread badges and clamps at zero', async () => {
    const feeds = [
      { id: 1, title: 'A', folder_id: 10, unread: 5 },
      { id: 2, title: 'B', folder_id: 10, unread: 2 },
      { id: 3, title: 'C', folder_id: null, unread: 4 },
    ] as Feed[]
    const folders = [{ id: 10, name: 'F', sort_order: 0, unread: 7 }] as Folder[]
    const provider = withFeedsTree(feeds, folders)
    await provider.reload()
    await provider.loadFolder(10)
    await provider.loadFolder(null)

    // Marking an item read on feed 1: its row, folder, and grand total all drop by 1.
    provider.adjustUnread(1, -1)
    expect(provider.state.feeds.find((f) => f.id === 1)?.unread).toBe(4)
    expect(provider.state.tree.folderNodes.find((n) => n.id === 10)?.unread).toBe(6)
    expect(provider.state.tree.uncategorizedUnread).toBe(4)
    expect(provider.state.tree.totalUnread).toBe(10)

    // Marking an uncategorized item unread bumps only that bucket and the total.
    provider.adjustUnread(3, 1)
    expect(provider.state.tree.uncategorizedUnread).toBe(5)
    expect(provider.state.tree.totalUnread).toBe(11)

    // Counts never go negative even if local state lags the server.
    provider.adjustUnread(2, -10)
    expect(provider.state.feeds.find((f) => f.id === 2)?.unread).toBe(0)
    expect(provider.state.tree.totalUnread).toBe(9)
  })

  it('ignores unknown feed ids', async () => {
    const provider = withFeedsTree([{ id: 1, title: 'A', folder_id: null, unread: 2 }] as Feed[])
    await provider.reload()
    await provider.loadFolder(null)

    provider.adjustUnread(999, -1)
    expect(provider.state.feeds[0].unread).toBe(2)
    expect(provider.state.tree.totalUnread).toBe(2)
  })
})

describe('feedsTree lazy folder loading', () => {
  it('loads only the folder that is opened', async () => {
    const folders = [
      { id: 1, name: 'A', sort_order: 0, unread: 1 },
      { id: 2, name: 'B', sort_order: 1, unread: 2 },
    ] as Folder[]
    const feeds = [
      { id: 1, title: 'A1', folder_id: 1, unread: 1 },
      { id: 2, title: 'B1', folder_id: 2, unread: 2 },
    ] as Feed[]
    const provider = withFeedsTree(feeds, folders)

    await provider.reload()
    expect(api.listFeeds).not.toHaveBeenCalled()
    expect(provider.state.feeds).toEqual([])

    await provider.loadFolder(1)
    expect(api.listFeeds).toHaveBeenCalledTimes(1)
    expect(api.listFeeds).toHaveBeenLastCalledWith(1)
    expect(provider.state.feeds.map((f) => f.id)).toEqual([1])

    await provider.reload()
    expect(api.listFeeds).toHaveBeenCalledTimes(2)
    expect(api.listFeeds).toHaveBeenLastCalledWith(1)

    await provider.loadAllFeeds()
    expect(api.listFeeds).toHaveBeenLastCalledWith()
    expect(provider.state.feeds.map((f) => f.id)).toEqual([1, 2])
  })
})
