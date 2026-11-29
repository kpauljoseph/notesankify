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
   its own certificate behind the proxy). A zone on the free plan that
   is still pending after 28 days is deleted and has to be added again.

2. **Turn DNSSEC off first.** The domain is signed at Namecheap and the
   registry holds a DS record for it. If the nameservers change while
   that record exists, validating resolvers reject every answer: the
   website and the app's update check fail for the people behind them.
   So, before touching the nameservers:

   1. At Namecheap, Domain List, Manage, Advanced DNS, switch DNSSEC off.
   2. Confirm the registry has dropped the DS record. This prints
      nothing when it is gone:

          dig +short DS notesankify.com @a.gtld-servers.net

   3. Wait at least 48 hours from that point. The DS record is cached
      for up to a day; the rest is margin.

   For those two days and until step 4 the domain's DNS answers are
   unsigned, as they are for most domains.

3. **Nameservers.** At Namecheap, Domain List, Manage, Nameservers, choose
   Custom DNS and enter the two nameservers Cloudflare shows. Records do
   not change, so the site stays up while this propagates. Verify with:

       dig +short NS notesankify.com
       curl -sI https://notesankify.com/version.json | grep -i '^server'

   The second line says `cloudflare` when the proxy is active.

   Cloudflare issues its certificate for the domain between 15 minutes
   and 24 hours after the zone becomes active. To avoid HTTPS errors in
   that window, the records can be left on "DNS only" for the switch
   and set to Proxied once SSL/TLS, Edge Certificates shows the
   certificate as Active.

   To undo the move, set the nameservers at Namecheap back to
   Namecheap BasicDNS. The records there are untouched.

4. **Turn DNSSEC back on.** Once the zone is active on Cloudflare: DNS,
   Settings, enable DNSSEC, and copy the DS record it shows into
   Namecheap (Advanced DNS, DNSSEC, with Custom DNS selected). Verify:

       dig +short DS notesankify.com @a.gtld-servers.net
       dig +dnssec notesankify.com @1.1.1.1 | grep -E 'flags|RRSIG'

   The first prints the new record. The second shows the `ad` flag once
   validation works end to end.

5. **Worker and database**, from this folder:

       npm install -g wrangler
       wrangler login
       wrangler d1 create notesankify-pings

   Paste the printed `database_id` into `wrangler.toml`. Then:

       wrangler d1 execute notesankify-pings --remote --file schema.sql
       wrangler secret put SALT          # paste a long random string, keep it in the password manager
       wrangler deploy

6. **Check it works.** Request the file once with the app's User-Agent and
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
