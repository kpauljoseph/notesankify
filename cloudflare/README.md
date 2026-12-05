# Usage counting for notesankify.com

The app fetches `https://notesankify.com/version.json` when it starts and
once a day after that. This Worker sits on that one address, passes the
file through from GitHub Pages unchanged, and counts one row per install
per day in a D1 database.

It counts version 1.0.0 as it is today, with no release: that build
sends Go's default User-Agent (`Go-http-client/1.1` or `/2.0`) and is
recorded as `legacy`. Browsers are ignored, including the website's own
request for the file.

Two things depend on that file being served. The app is the lesser one:
if the request fails it asks GitHub instead. The website's home page
fills its download buttons from the same file and has no fallback, so
when the file is not served the buttons do nothing. Every step below
that could stop the file is marked.

## What is stored, and what is not

One row per install per day, with these columns and nothing else:

| Column | Example | Note |
|---|---|---|
| `day` | `2026-12-01` | UTC |
| `visitor` | 32 hex characters | hash of day, client address, kind of client, system, processor and a secret salt |
| `os`, `arch` | `darwin`, `arm64` | `unknown` for 1.0.0 |
| `version` | `1.1.0` | `legacy` for 1.0.0 |
| `client` | `app` or `legacy` | |
| `first_week`, `first_month` | 0 or 1 | from 1.1.0, see `design/2026-11-29-first-check-flags.md` |

- The client address is used for the hash and then dropped. It is never
  written anywhere. The raw User-Agent is not stored either.
- Only values the app can really send are accepted: three systems, two
  processors, a version number of the usual form. Anything else is not
  counted, so nobody can put text of their own into the table.
- The hash includes the day, so the same install gets a different value
  every day, and rows of different days are not linked to each other.
  One limit: a combination that only one install has (say, the only
  Linux arm64 user) is recognisable as the same line each day.
- Without the salt a hash cannot be turned back into an address. With
  the salt and the table it can, by trying every address. So the salt is
  created straight into Cloudflare's secret store and no copy is kept
  (step 9). If the salt is not set the Worker serves the file and
  records nothing.
- Worker request logs are switched off in `wrangler.toml`, and the
  Worker writes nothing to the log.
- If anything in the Worker fails, the file is still served. The count
  is best effort; update checks never depend on it.
- The rows are kept. Nothing deletes old days.

Cloudflare and GitHub Pages, as the networks that carry the request, see
the client address in passing, as any web host does. Cloudflare's
dashboard shows the account owner a sample of security events, with
addresses, for a limited time. This project does not store or export
them.

## Setting it up, start to finish

Order matters. Steps 2 and 5 are separated by a wait of two days, and
nothing is counted until step 9. Commands are for macOS.

### The DNS records the domain has today

Read from public DNS on 2026-11-29. Cloudflare has to end up with the
first five rows.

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
| TXT | `@` | `v=spf1 include:spf.efwd.registrar-servers.com ~all` | no, replaced below |

There is no AAAA, CAA, DMARC or DKIM record and no GitHub Pages
verification record. Public DNS cannot list every subdomain, so before
step 5 open Namecheap, Domain List, Manage, Advanced DNS and compare the
host records there with this table. Anything extra there has to be
recreated at Cloudflare too.

The MX and TXT rows are the defaults of Namecheap's email forwarding.
Before dropping them, open Namecheap, Domain List, Manage, and look at
the email forwarding section (Redirect Email): confirm that no
forwarding address is defined. If one is, mail to it stops when the
nameservers move, and it needs a new home first (Cloudflare Email
Routing can do that). If none is defined, leave the MX and the old TXT
row out and add two records that tell other mail servers the domain
sends no mail, so nobody can send mail in its name:

| Type | Name | Value |
|---|---|---|
| TXT | `@` | `v=spf1 -all` |
| TXT | `_dmarc` | `v=DMARC1; p=reject` |

### 1. Cloudflare account and zone

1. Create a free account at https://dash.cloudflare.com/sign-up, or sign
   in to an existing one. Switch on two-factor authentication.
2. Add a domain: enter `notesankify.com`, choose the Free plan.
3. Cloudflare scans the existing records and shows "Review your DNS
   records". Make the list match the tables above: the four A records
   and the `www` CNAME must be there. After the forwarding check above,
   delete the five MX rows and the old TXT row and add the two new TXT
   rows.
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

Expect a partial outage of up to a day. When this was done on
5 December 2026, Namecheap's single DNSSEC switch removed the DS record
from the registry and stopped signing the zone together, within about
five minutes. Namecheap gives no way to remove the DS record first and
stop signing a day later, which is the order that avoids an outage.
Resolvers that validate DNSSEC and still hold the old DS record in
their cache (up to 24 hours, the record's TTL) then refuse the unsigned
answers with `SERVFAIL`. That day, within minutes of the switch, some
nodes of Google, Cloudflare and Quad9 refused names under the domain,
and Quad9 still held the old record with about twelve hours left.
Visitors behind those resolvers could not reach the website. The app
kept working: a failed check falls back to GitHub.

So do this at a quiet hour, and read the checks below before starting.

1. Namecheap, Domain List, Manage, Advanced DNS: switch DNSSEC off. Note
   the time.
2. Confirm the registry has dropped the DS record and Namecheap has
   stopped signing:

       dig DS notesankify.com @a.gtld-servers.net +noall +comments | grep -E 'status|ANSWER'
       dig +dnssec A notesankify.com @dns1.registrar-servers.com | grep -c RRSIG

   Expected, within minutes: `status: NOERROR` and `ANSWER: 0`, then
   `0`. An empty answer with any other status means the question
   failed, not that the record is gone. Note the time the DS check
   first passes; the wait in point 5 counts from it.
3. Check resolution on several public resolvers, with names they have
   not cached. A check of the apex alone says nothing for up to an hour,
   because the apex is answered from cache (its TTL is 3600 seconds).
   For each of 8.8.8.8, 8.8.4.4, 1.1.1.1, 1.0.0.1, 9.9.9.9 and
   149.112.112.112:

       dig A notesankify.com @8.8.8.8 | grep status
       dig A www.notesankify.com @8.8.8.8 | grep status
       dig A x$RANDOM.notesankify.com @8.8.8.8 | grep status
       dig DS notesankify.com @8.8.8.8 +noall +answer

   Good: `NOERROR` for the first two and `NXDOMAIN` for the random
   name, and no DS line. A `SERVFAIL` on any of them is DNSSEC
   validation if the same question with `+cd` added (checking
   disabled) succeeds. A DS line shows the resolver still holds the old
   record; its second column is the seconds left.
4. Straight after the DS check passes, flush the domain at Google and
   Cloudflare, without waiting for failures: record types DS, DNSKEY
   and A for `notesankify.com`, and A for `www.notesankify.com`.
   https://developers.google.com/speed/public-dns/cache (CAPTCHA) and
   https://one.one.one.one/purge-cache/ (no CAPTCHA). On 5 December
   2026 this ended the failures on Google's and Cloudflare's resolvers
   within minutes; only Quad9, which was not flushed, kept failing
   until its copy ran out.

   If `SERVFAIL` shows up: switching DNSSEC back on does not reliably
   restore service. It only helps if Namecheap signs again with the
   same key as before (the old key tag, 6883 here), which is not known;
   with a new key the same resolvers keep failing and the outage has to
   be gone through a second time later. Leave it off, flush again if
   Google or Cloudflare still fail, and wait the rest out. Repeat
   point 3 every hour or so until it is clean everywhere.
5. Wait at least 48 hours from the moment the DS check first passed.
   The record is cached for up to a day; the rest is margin. Before
   step 5, point 3 must be clean on every resolver.

During the wait, and until step 11, the domain's DNS answers are
unsigned, as they are for most domains.

### 3. SSL/TLS and security settings (during the wait)

In the Cloudflare dashboard, inside the `notesankify.com` zone. A wrong
setting here can stop the file and the whole site.

- SSL/TLS, Overview, Configure: choose **Full** and press Save; the
  page confirms "Encryption mode updated successfully". On the live
  dashboard (5 December 2026) the Configure page is one list of
  choices: Automatic, Full (strict), Full, Flexible, Off. While
  Automatic is in force it says "Currently running: Full" and Full can
  already look selected; save Full explicitly anyway, so that the zone
  is on a fixed mode. Not "Automatic SSL/TLS", which is the default: it
  picks the strictest mode the origin supports today and never steps back, so it
  would choose Full (strict). GitHub's certificate for the domain is
  valid until 21 February 2027, and behind the proxy GitHub is reported
  not to be able to renew it. On that day a strict zone would answer
  every request with error 526: website, downloads and `version.json`
  together. Not Flexible either, which sends traffic to GitHub
  unencrypted.
- Never accept a suggestion to upgrade to Full (strict) while the site
  is on GitHub Pages. Look at this setting again a week after step 6.
- SSL/TLS, Edge Certificates: **Always Use HTTPS** on.
- Security, Settings, group "Bot traffic": **Bot Fight Mode** off. It
  can challenge programs that are not browsers, the app is one, and no
  rule can exempt a path from it. AI Labyrinth in the same group stays
  off.
- Security, Security rules, Create rule, Custom rule:
  - name `version.json for the app`;
  - when: URI Path equals `/version.json` (the expression reads
    `(http.request.uri.path eq "/version.json")`);
  - action **Skip**: "All remaining custom rules", and under "More
    components to skip", Browser Integrity Check. Do not tick rate
    limiting rules.
  - Deploy. The dashboard asks for a second confirmation. The rule then
    shows as active, first in order.

  Browser Integrity Check is on by default and challenges requests with
  an unusual User-Agent. Version 1.0.0 sends Go's default one.
- Security, Security rules, Create rule, Rate limiting rule (the Free
  plan has one):
  - when: URI Path equals `/version.json`;
  - more than 20 requests in 10 seconds from the same IP address;
  - action Block, for 10 seconds.

  This keeps one machine in a loop from using up the day's allowance
  (step 9). Rate limiting runs before the Worker.

The SSL/TLS, Always Use HTTPS, Bot Fight Mode and custom rule screens
above were seen on the live dashboard on 2026-12-05. The rate limiting
rule screen was not opened (the Free plan shows "0 of 1" rules used);
its wording comes from Cloudflare's documentation and may differ.

The step 1 records can be finished on the zone's DNS, Records page
after the zone was added: delete the MX rows, and edit the old SPF row
into `v=spf1 -all` rather than deleting it and adding a new one.

### 4. Check the renewal date

Do not move nameservers on a domain that is about to expire.

    curl -s https://rdap.verisign.com/com/v1/domain/notesankify.com | grep -o '"expiration","eventDate":"[^"]*"'

### 5. Change the nameservers at Namecheap

Not before the 48 hours of step 2 are over. Run the DS check of step 2
once more; it must say `NOERROR` and `ANSWER: 0`. Run the resolver
checks of step 2, point 3, too: no resolver may still show a DS line
or answer `SERVFAIL`.

1. Namecheap, Domain List, Manage, Domain tab, Nameservers: choose
   **Custom DNS**, enter the two Cloudflare nameservers exactly as
   shown, save with the green tick.
2. Wait. It takes from minutes to 24 hours. Cloudflare sends an email
   when the zone is active.

       dig +short NS notesankify.com @a.gtld-servers.net
       dig +short NS notesankify.com

Both sides hold the same A and CNAME records, so the site stays up
throughout.

### 6. Wait for the certificate, then switch the proxy on

1. SSL/TLS, Edge Certificates: wait until the Universal certificate is
   listed as **Active**. This takes 15 minutes to 24 hours after the
   zone became active.
2. DNS, Records: set the four A records and the `www` CNAME to
   **Proxied** (orange cloud).
3. Check:

       curl -sI https://notesankify.com/version.json | grep -i '^server'
       curl -sI http://notesankify.com/ | head -n 1

   Expected: `server: cloudflare`, and a `301` to HTTPS.
4. Check that version 1.0.0 gets the file. curl with a Go User-Agent is
   not the same as Go, and starting the app proves nothing, because a
   blocked check falls back to GitHub without a word. Use Go itself:

       printf 'package main\nimport ("fmt";"net/http")\nfunc main(){r,e:=http.Get("https://notesankify.com/version.json");if e!=nil{panic(e)};fmt.Println(r.StatusCode,r.Header.Get("server"))}\n' > /tmp/vc.go && go run /tmp/vc.go

   Expected: `200 cloudflare`. If it prints 403 or 503, look under
   Security, Events for the rule or feature that blocked it and switch
   that off before going on. Do not deploy the Worker while 1.0.0 is
   blocked.
5. Open the website, the docs and the download buttons in a browser.
6. A day later, look at Security, Events for anything on
   `/version.json`. There should be nothing, apart from the rate
   limiting rule if someone tripped it.

GitHub's Pages settings may now warn that the domain's DNS does not
point at GitHub. That is expected with the proxy on; the site is still
served.

### 7. Tools on the Mac

    brew install node
    git clone https://github.com/kpauljoseph/notesankify.git   # or use the existing checkout
    cd notesankify && git checkout feat/usage-metrics && cd cloudflare
    node --test

Expected: every test passes, none fail (49 at the time of writing). Then
sign in:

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

### 9. Deploy the Worker, set the salt, check the route

    npx wrangler deploy

Then create the salt straight into Cloudflare's secret store:

    openssl rand -hex 32 | npx wrangler secret put SALT

Nothing is shown and nothing is saved, and that is the point: whoever
held the salt and the table could work out the addresses behind a day's
rows. Do not keep a copy anywhere. If the salt is ever lost or replaced,
run the same line again; the only cost is one day in which installs
seen before and after the change are counted twice. Until the salt is
set the Worker serves the file and counts nothing.

**Required: make sure the route fails open.** On the Free plan all
Workers of an account share 100,000 requests a day, with any other
site's Workers in the same account, in both directions. Above that, a
route either lets requests through without the Worker ("fail open") or
answers with error 1027 ("fail closed"), and then the website's
download buttons stop working. Cloudflare's documentation says the mode
is set on the route and does not say which is the default.

1. In the zone, open Workers Routes, edit the route
   `notesankify.com/version.json`, and set "Request limit failure mode"
   to **Fail open (proceed)**.
2. Do this check again after every `npx wrangler deploy`. It is not
   known whether a deploy resets it.

The place and the wording of that switch come from Cloudflare's
documentation and other people's descriptions, not from the live
dashboard. If it is not there, look in the Worker's own Settings,
Domains & Routes. Do not leave this step undone.

### 10. Check that it works

    curl -s -A 'NotesAnkify/1.1.0 (darwin; arm64)' https://notesankify.com/version.json
    curl -s -A 'Mozilla/5.0 (Macintosh) Safari/605' https://notesankify.com/version.json > /dev/null
    go run /tmp/vc.go
    npx wrangler d1 execute notesankify-pings --remote --command "SELECT * FROM pings ORDER BY day DESC LIMIT 5"

Expected: the first command prints the JSON; the Go program prints
`200 cloudflare`; the query shows one row with `client = app`, one with
`client = legacy` (from the Go program) and none for the browser
request. Within a few minutes to hours more `legacy` rows appear by
themselves: those are real 1.0.0 installs.

The `app` row is a test, written before version 1.1.0 exists. Remove
it, so the version figures start clean. Only do this before 1.1.0 is
released:

    npx wrangler d1 execute notesankify-pings --remote --command "DELETE FROM pings WHERE client = 'app'"

Then confirm the route is fail open (step 9).

The website's privacy page has to describe this counting from the day it
starts. Publish the updated page on the same day as this step, and not
before the proxy is on, because it names Cloudflare.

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
- `legacy` is 1.0.0. Every 1.0.0 install sends the same User-Agent, so
  this figure is in effect "distinct addresses per day", and it errs in
  both directions. Too high: one laptop on two networks in a day is two,
  and any other Go program that fetches the file is counted. Too low:
  three installs behind one shared address (a campus, an office) are
  one. Addresses over IPv6 add to the first kind.
- For 1.1.0 and later, two installs with the same system and processor
  behind one address on one day count as one.
- A check is counted even when GitHub answered with an error: the app
  was opened either way.
- `weekly-users` and `monthly-users` are real counts of installs, but
  only for 1.1.0 and later, which send the first-check flags. They are
  zero until that version is out.
- `weekly-daily-average` covers every client. Its `busiest_day` is a
  floor for the week's users; `install_days` is a ceiling. Both weekly
  queries start at a Monday, so the oldest week shown is a whole week.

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
- Undo a bad deploy of the Worker: `npx wrangler rollback`. Then check
  the route's fail-open setting again (step 9).
- Trouble with the proxy (challenge pages, certificate errors): DNS,
  Records, set the five records to **DNS only**. DNS stays at
  Cloudflare and traffic goes straight to GitHub Pages; the Worker does
  not run while the records are DNS only. Until 21 February 2027 this
  takes effect within minutes, because GitHub still holds a valid
  certificate for the domain. After that date, if GitHub could not
  renew it behind the proxy, visitors get a certificate warning until
  GitHub has issued a new one: GitHub says up to an hour, and removing
  and re-adding the custom domain in the Pages settings may be needed.
- Undo the whole move: Namecheap, Nameservers, back to **Namecheap
  BasicDNS**. Then check under Advanced DNS that the records of the
  table above are still there and add any that are missing. If step 11
  has been done, first remove the DS record at Namecheap, confirm with
  the check of step 2 that it is gone and wait 48 hours. Leave DNSSEC
  switched on at Cloudflare during that wait, so the zone stays signed
  while resolvers forget the DS record; switched off at the same time,
  it causes the partial outage described in step 2. The same remark
  about GitHub's certificate applies.
- Delete the collected data: `npx wrangler d1 delete notesankify-pings`.

## Changing the Worker

Edit `worker.js`, run `node --test` in this folder, then
`npx wrangler deploy`, then check the route's fail-open setting
(step 9). Running `node --test cloudflare/` from the repository root
does not work on current Node; use `node --test cloudflare/*.test.mjs`
there.

The tests run the Worker against stand-ins for Cloudflare and run every
SQL statement against SQLite. They do not replace step 10: only a
request to the live address shows that the route, the database binding
and the salt are in place. `stats.mjs` has been tested against a
stand-in for the Cloudflare API; its wrangler path has not been run
against a real database yet. If it fails there, use the D1 Console.

`schema.sql` only creates the table. If a column is ever added after the
database exists, it needs an `ALTER TABLE` run by hand.

## Free-plan fit

Read from Cloudflare's pricing and limits pages on 2026-11-29:

- 100,000 Worker requests a day, for the whole account. Every request
  for `version.json` counts, browsers included.
- 100,000 D1 rows written a day. Each install writes one row a day; a
  repeat on the same day writes nothing. Cloudflare counts a write to an
  index as a further row, which is why the table has no index besides
  its primary key and is declared `WITHOUT ROWID`. Whether Cloudflare
  then bills one row or two for a new line has not been measured; plan
  for 50,000 new lines a day at the least.
- One database on the Free plan holds 500 MB; the account 5 GB in all.
  At roughly a hundred bytes a line that is some millions of lines.
