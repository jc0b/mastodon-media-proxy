# mastodon-media-proxy
A quick golang binary that I'll use to migrate my Mastodon media away from S3 without downtime.
Basically just checks whether the file exists locally, and if it doesn't, tries to serve it from S3.

Doesn't use any credentials, just a little proxy. It works (at least) for passthrough. Requires some messing around with nginx proxy rules to pass specific paths to this thing, but it does work in the end.