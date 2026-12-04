-- ListFeeds counts unread items per feed with a correlated subquery. Without a
-- (feed_id, is_read) index SQLite falls back to idx_items_unread, which only
-- narrows on is_read, so it walks every unread row once per feed: O(feeds x
-- unread). This covering index turns each count into a single range search.
CREATE INDEX idx_items_feed_read ON items(feed_id, is_read);
