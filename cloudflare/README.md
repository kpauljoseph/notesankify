# Usage counting for notesankify.com

The app fetches `https://notesankify.com/version.json` once a day. This
Worker sits on that route, proxies the file from GitHub Pages, and counts
one row per install per day in a D1 database. No identifier is stored:
the visitor hash cannot be reversed or joined across days.

## One-time setup

1. **Cloudflare account and zone.** Add `notesankify.com` to a free
   Cloudflare account. It imports the existing records: the four GitHub
   Pages A records on the apex and the `www` CNAME. Set each to Proxied.
   Under SSL/TLS choose **Full** (not Full strict: GitHub Pages renews
   its own certificate behind the proxy).

2. **Nameservers.** At Namecheap, Domain List, Manage, Nameservers, choose
   Custom DNS and enter the two nameservers Cloudflare shows. Records do
   not change, so the site stays up while this propagates. Verify with:

       dig +short NS notesankify.com
       curl -sI https://notesankify.com/version.json | grep -i '^server'

   The second line says `cloudflare` when the proxy is active.

3. **Worker and database**, from this folder:

       npm install -g wrangler
       wrangler login
       wrangler d1 create notesankify-pings

   Paste the printed `database_id` into `wrangler.toml`. Then:

       wrangler d1 execute notesankify-pings --remote --file schema.sql
       wrangler secret put SALT          # paste a long random string, keep it in the password manager
       wrangler deploy

4. **Check it works.** Request the file once with the app's User-Agent and
   look for the row:

       curl -s -A "NotesAnkify/1.1.0 (darwin; arm64)" https://notesankify.com/version.json > /dev/null
       wrangler d1 execute notesankify-pings --remote --command "SELECT * FROM pings ORDER BY day DESC LIMIT 5"

## Reading the numbers

    wrangler d1 execute notesankify-pings --remote --file stats.sql

The first query is daily active installs. Installs still on 1.0.0 show as
version `legacy`, because that build sends Go's default User-Agent.

## Changing the Worker

Edit `worker.js`, run `node --test` in this folder, then `wrangler deploy`.
If the Worker ever throws, it falls back to a plain proxy, so update checks
keep working.

## Free-tier fit

Expected traffic is on the order of ten thousand requests a day. The free
plan allows one hundred thousand Worker requests and one hundred thousand
D1 row writes a day.
