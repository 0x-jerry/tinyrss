# Add a feed with the add_feed URL

Open TinyRSS with the `add_feed` query parameter set to the site URL or feed URL:

```
/?add_feed=https%3A%2F%2Fexample.com
```

TinyRSS opens the Add feed dialog with the URL already in the Feed URL field and
runs Detect automatically to fill in the feed URL, title, site URL, and
description. Optionally pick a folder or set a proxy, then click Add feed. You
can run Detect again if you change the URL or proxy.

URL-encode the value so characters such as `:` and `/` stay inside the query
parameter. The parameter is cleared from the address bar once the dialog opens.
