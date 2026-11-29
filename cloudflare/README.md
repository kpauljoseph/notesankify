# Usage counting for notesankify.com

The app fetches `https://notesankify.com/version.json` when it starts and
once a day after that. This Worker sits on that one address, passes the
file through from GitHub Pages unchanged, and counts one row per install
per day in a D1 database.

It counts version 1.0.0 as it is today, with no release: that build
sends Go's default User-Agent (`Go-http-client/...`) and is recorded as
`legacy`. Browsers are ignored, including the website's own request for
the file.

## What is stored, and what is not

One row per install per day, with these columns and nothing else:

| Column | Example | Note |
|---|---|---|
| `day` | `2026-12-01` | UTC |
| `visitor` | 32 hex characters | hash of day, client address, User-Agent and a secret salt |
| `os`, `arch` | `darwin`, `arm64` | `unknown` for 1.0.0 |
| `version` | `1.1.0` | `legacy` for 1.0.0 |
| `client` | `app` or `legacy` | |
| `first_week`, `first_month` | 0 or 1 | from 1.1.0, see `design/2026-11-29-first-check-flags.md` |

- The client address is used for the hash and then dropped. It is never
  written anywhere. The raw User-Agent is not stored either.
- The hash includes the day, so the same install gets a different value
  every day. Rows from different days cannot be linked.
- Without the salt nobody can recompute a hash. If the salt is not set
  the Worker serves the file and records nothing.
- Worker request logs are switched off in `wrangler.toml`.
- If anything in the Worker fails, the file is still served. The count
  is best effort; update checks never depend on it.

Cloudflare and GitHub Pages, as the networks that carry the request, see
the client address in passing, as any web host does. This project keeps
no copy of it.

## Setting it up, start to finish

Order matters. Steps 2 and 5 are separated by a wait of two days, and
nothing is counted until step 9. Commands are for macOS.

### The DNS records the domain has today

Read from public DNS on 2026-11-29. Cloudflare has to end up with the
first two rows; everything else is optional.

| Type | Name | Value | Needed |
|---|---|---|---|
| A | `@` (notesankify.com) | `185.199.108.153` | yes, GitHub Pages |
| A | `@` | `185.199.109.153` | yes |
| A | `@` | `185.199.110.153` | yes |
| A | `@` | `185.199.111.153` | yes |
| CNAME | `www` | `notesankify.github.io` | yes, GitHub Pages |
| MX | `@` | `eforward1.registrar-servers.com` (priority 10) | no, see below |
| MX | `@` | `eforward2.registrar-servers.com` (10) | no |
| MX | `@` | `eforward3.registrar-servers.com` (10) | no |
| MX | `@` | `eforward4.registrar-servers.com` (15) | no |
| MX | `@` | `eforward5.registrar-servers.com` (20) | no |
| TXT | `@` | `v=spf1 include:spf.efwd.registrar-servers.com ~all` | no |

There is no AAAA, CAA, DMARC or DKIM record and no GitHub Pages
verification record. Public DNS cannot list every subdomain, so before
step 5 open Namecheap, Domain List, Manage, Advanced DNS and compare the
host records there with this table. Anything extra there has to be
recreated at Cloudflare too.

The MX and TXT rows are the defaults of Namecheap's email forwarding. No
forwarding address is defined on the domain, so no mail passes through
them, and they can be left out. Keeping them does no harm either: set
them to "DNS only".

### 1. Cloudflare account and zone

1. Create a free account at https://dash.cloudflare.com/sign-up, or sign
   in to an existing one. Switch on two-factor authentication.
2. Add a domain: enter `notesankify.com`, choose the Free plan.
3. Cloudflare scans the existing records and shows "Review your DNS
   records". Make the list match the table above: the four A records and
   the `www` CNAME must be there. Delete the MX and TXT rows, or keep
   them as "DNS only".
4. Set the four A records and the `www` CNAME to **DNS only** (grey
   cloud) for now. They are switched to Proxied in step 6.
5. Continue. Cloudflare shows two nameservers ending in
   `.ns.cloudflare.com`. Note them for step 5. Change nothing at
   Namecheap yet.

Until the nameservers change, the zone is "pending" and has no effect on
the live site. A pending zone on the Free plan is deleted after 28 days
and then has to be added again.

### 2. Switch DNSSEC off at Namecheap, then wait two days

The domain is signed, and the registry holds a DS record for it. If the
nameservers change while that record exists, resolvers that validate
DNSSEC reject every answer for the domain: the website and the app's
update check fail for the people behind them.

1. Namecheap, Domain List, Manage, Advanced DNS: switch DNSSEC off.
2. Confirm the registry has dropped the record. This prints nothing when
   it is gone:

       dig +short DS notesankify.com @a.gtld-servers.net

3. Wait at least 48 hours from the moment that command first prints
   nothing. The record is cached for up to a day; the rest is margin.

During the wait, and until step 11, the domain's DNS answers are
unsigned, as they are for most domains. The site and the app keep
working.

### 3. SSL/TLS and security settings (during the wait)

In the Cloudflare dashboard, inside the `notesankify.com` zone:

- SSL/TLS, Overview: encryption mode **Full**. Not Flexible, which
  sends traffic to GitHub unencrypted. Not Full (strict): behind the
  proxy GitHub Pages may fail to renew its own certificate, and strict
  mode would then take the site down.
- SSL/TLS, Edge Certificates: **Always Use HTTPS** on.
- Security: **Bot Fight Mode** off. It can challenge programs that are
  not browsers, and the app is one.

### 4. Check the renewal date

Do not move nameservers on a domain that is about to expire.

    curl -s https://rdap.verisign.com/com/v1/domain/notesankify.com | grep -o '"expiration","eventDate":"[^"]*"'

### 5. Change the nameservers at Namecheap

Not before the 48 hours of step 2 are over. Run the `dig` command of
step 2 once more; it must print nothing.

1. Namecheap, Domain List, Manage, Domain tab, Nameservers: choose
   **Custom DNS**, enter the two Cloudflare nameservers exactly as
   shown, save with the green tick.
2. Wait. It takes from minutes to 24 hours. Cloudflare sends an email
   when the zone is active.

       dig +short NS notesankify.com @a.gtld-servers.net
       dig +short NS notesankify.com

Both sides hold the same records, so the site stays up throughout.

### 6. Wait for the certificate, then switch the proxy on

1. SSL/TLS, Edge Certificates: wait until the Universal certificate is
   listed as **Active**. This takes 15 minutes to 24 hours after the
   zone became active.
2. DNS, Records: set the four A records and the `www` CNAME to
   **Proxied** (orange cloud).
3. Check:

       curl -sI https://notesankify.com/version.json | grep -i '^server'
       curl -s -A 'Go-http-client/2.0' -o /dev/null -w '%{http_code}\n' https://notesankify.com/version.json
       curl -sI http://notesankify.com/ | head -n 1

   Expected: `server: cloudflare`; `200` (this is what every 1.0.0
   install sends, and it must get the file, not a challenge page); and a
   `301` to HTTPS. Then open the website, the docs and the download
   links in a browser, and start the installed app once.

   If the second command does not answer 200, look under Security,
   Events for the rule or feature that blocked it and switch that off
   before going on. Do not deploy the Worker while 1.0.0 is blocked.

GitHub's Pages settings may now warn that the domain's DNS does not
point at GitHub. That is expected with the proxy on; the site is still
served.

### 7. Tools on the Mac

    brew install node
    git clone https://github.com/kpauljoseph/notesankify.git   # or use the existing checkout
    cd notesankify && git checkout feat/usage-metrics && cd cloudflare
    node --test

Expected: 31 tests pass, none fail. Then sign in:

    npx wrangler login

`npx` downloads wrangler on first use and asks to confirm. The login
opens a browser. If it asks which account, choose the one that holds
`notesankify.com`.

### 8. Create the database

    npx wrangler d1 create notesankify-pings

If wrangler offers to add the binding to the configuration for you,
answer no. Copy the `database_id` it prints into `wrangler.toml`, between
the quotes of the last line. The id is not a secret; commit it.

    npx wrangler d1 execute notesankify-pings --remote --file schema.sql

### 9. Deploy the Worker and set the salt

    npx wrangler deploy

Then create the salt and give it to Cloudflare. The salt is a secret:
keep it in the password manager, and never put it in a file in this
repository, a chat or an email.

    openssl rand -hex 32
    npx wrangler secret put SALT

The second command asks for the value; paste the line printed by the
first. Until the salt is set the Worker serves the file and counts
nothing.

On the Free plan all Workers of an account share 100,000 requests a day.
Above that, a route either lets requests through without the Worker
("fail open") or answers with an error page ("fail closed").
Cloudflare's documentation says the mode is set on the route. Open the
Worker in the dashboard, Settings, Domains & Routes, edit the route and
make sure it is set to **fail open**. The exact place of that switch
was not checked against the live dashboard.

### 10. Check that it works

    curl -s -A 'NotesAnkify/1.1.0 (darwin; arm64)' https://notesankify.com/version.json
    curl -s -A 'Mozilla/5.0 (Macintosh) Safari/605' https://notesankify.com/version.json > /dev/null
    npx wrangler d1 execute notesankify-pings --remote --command "SELECT * FROM pings ORDER BY day DESC LIMIT 5"

Expected: the first command prints the JSON; the query shows a row with
`client = app` and none for the browser request. Within a few minutes to
hours, rows with `client = legacy` appear by themselves: those are real
1.0.0 installs.

The website's privacy page has to describe this counting from the day it
starts. Publish the updated page on the same day as this step.

### 11. Switch DNSSEC back on (some days later)

Once the move has been stable for some days:

1. Cloudflare, DNS, Settings: enable DNSSEC. It shows a DS record.
2. Namecheap, Advanced DNS, DNSSEC: add that DS record (key tag,
   algorithm, digest type, digest).
3. Check:

       dig +short DS notesankify.com @a.gtld-servers.net
       dig +dnssec notesankify.com @1.1.1.1 | grep flags

   The first prints the new record; the second shows the `ad` flag once
   validation works.

After this step, moving the nameservers back needs the DNSSEC-off wait
of step 2 again.

## Reading the numbers

    node stats.mjs                  # every query in stats.sql
    node stats.mjs daily-by-client  # one of them
    node stats.mjs --list           # what there is

Or without any tools: Cloudflare dashboard, Storage & Databases, D1,
`notesankify-pings`, Console, and paste one query from `stats.sql`.

`wrangler d1 execute --remote --file stats.sql` does not work for this:
on a remote database it imports the file and prints only a summary.

How to read them:

- `daily` and `daily-by-client`: installs that checked for an update on
  each day. This is the daily-user figure. The first full day is the day
  after the deploy; today's row is still filling. Days are UTC.
- `legacy` is 1.0.0. Any other Go program that fetches the file is
  counted with it, so treat it as an upper bound.
- Two installs of the same version behind one public address on one day
  count as one.
- `weekly-users` and `monthly-users` are real counts of installs, but
  only for 1.1.0 and later, which send the first-check flags. They are
  zero until that version is out.
- `weekly-daily-average` covers every client. Its `busiest_day` is a
  floor for the week's users; `install_days` is a ceiling.

## A read-only token, to read the numbers from another machine

`stats.mjs` calls the Cloudflare API directly when these three
environment variables are set:

    CLOUDFLARE_API_TOKEN   the token created below (a secret)
    CLOUDFLARE_ACCOUNT_ID  shown on the account's overview page (not a secret)
    D1_DATABASE_ID         the database_id in wrangler.toml (not a secret)

Creating the token:

1. Cloudflare dashboard, My Profile, API Tokens, Create Token, then
   "Create Custom Token".
2. Name: `notesankify-stats-read`.
3. Permissions: one row, **Account**, **D1**, **Read**.
4. Account Resources: Include, the one account that holds the database.
   No zone resources.
5. Optional and recommended: under Client IP Address Filtering allow
   only the address of the machine that will use it, and set an expiry.
6. Continue to summary, Create Token. The token is shown once. Put it
   straight into the password manager and into the environment of the
   machine that reads the numbers. Do not paste it into a chat or commit
   it.

Check it:

    curl -s https://api.cloudflare.com/client/v4/user/tokens/verify -H "Authorization: Bearer $CLOUDFLARE_API_TOKEN"

What was checked against Cloudflare's documentation on 2026-11-29, and
what was not:

- Checked: the permission is called "D1 Read" in the API token
  permissions reference, and the D1 query endpoint
  (`POST /accounts/{account_id}/d1/database/{database_id}/query`) lists
  "D1 Read" among the permissions it accepts.
- Not confirmed: that Cloudflare refuses a writing statement sent with a
  D1 Read token. The documentation does not say either way. Until that
  is tested against the live database, treat the token as able to read
  everything in the account's D1 databases and possibly more.
- Not confirmed: a way to limit the token to one database. It covers
  every D1 database in the account.
- The token gives no access to the Worker, the salt, DNS or anything
  else in the account.

To withdraw it: API Tokens, the token's menu, Delete.

## Rolling back

From the smallest step to the largest. Each is independent of the count
already stored.

- Stop counting, keep everything else: open the Worker in the dashboard,
  Settings, Domains & Routes, delete the route. Or remove the Worker
  altogether with `npx wrangler delete`; the database stays. Requests
  then go through the proxy straight to GitHub Pages.
- Undo a bad deploy of the Worker: `npx wrangler rollback`.
- Trouble with the proxy (challenge pages, certificate errors): DNS,
  Records, set the five records to **DNS only**. DNS stays at
  Cloudflare, traffic goes straight to GitHub Pages, within minutes.
  The Worker does not run while the records are DNS only.
- Undo the whole move: Namecheap, Nameservers, back to **Namecheap
  BasicDNS**. Then check under Advanced DNS that the records of the
  table above are still there and add any that are missing. If step 11
  has been done, first remove the DS record at Namecheap, confirm with
  `dig` that it is gone and wait 48 hours, exactly as in step 2.
- Delete the collected data: `npx wrangler d1 delete notesankify-pings`.

## Changing the Worker

Edit `worker.js`, run `node --test` in this folder, then
`npx wrangler deploy`. Running `node --test cloudflare/` from the
repository root does not work on current Node; use
`node --test cloudflare/*.test.mjs` there.

The tests run the Worker against stand-ins for Cloudflare and run every
SQL statement against SQLite. They do not replace step 10: only a
request to the live address shows that the route, the database binding
and the salt are in place. `stats.mjs` has been tested against a
stand-in for the Cloudflare API; its wrangler path has not been run
against a real database yet. If it fails there, use the D1 Console.

`schema.sql` only creates the table. If a column is ever added after the
database exists, it needs an `ALTER TABLE` run by hand.

## Free-plan fit

Read from Cloudflare's pricing pages on 2026-11-29: 100,000 Worker
requests a day for the account, 100,000 D1 rows written a day, 5 GB of
storage. Each install writes one row a day. Every request for
`version.json` counts as a Worker request, browsers included.
