# Add a feed with the add_feed URL

Open TinyRSS with the `add_feed` query parameter set to the site URL or feed URL:

```
/?add_feed=https%3A%2F%2Fexample.com
```

TinyRSS opens the Add feed dialog with the URL already in the Feed URL field.
Click Detect to fill in the feed URL, title, site URL, and description, or click
Add feed to save it as entered. Optionally pick a folder or set a proxy before
adding it.

URL-encode the value so characters such as `:` and `/` stay inside the query
parameter. The parameter is cleared from the address bar once the dialog opens.
