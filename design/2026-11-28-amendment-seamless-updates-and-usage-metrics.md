# Amendment: seamless updates and usage metrics

Date: 2026-11-28
Status: proposed. Section 2 was answered on 2026-11-28 (no); the rest is open
Amends: `design/2026-09-13-seamless-updates-and-usage-metrics.md` and its plan

The approved design stands as written until the maintainer answers each
question below. Sections 1 to 4 change what v1.1.0 ships. Sections 5 to 7
correct the plan. Section 8 proposes the order of work. Sections 9 and 10,
added on 2026-11-29, correct the nameserver steps.

## 1. Backup public key

Compile two minisign public keys into `pkg/updater/pubkey.go`. A payload is
accepted if its signature verifies against either. The second private key
is created once, never kept on the release Mac, and used only if the first
is lost or leaked. Without it, losing the one key means every user installs
by hand again, and this cannot be added later without that same manual
install.

Cost: a second key pair to create and store offline; a few lines and one
more test in plan task 4.

**Question: ship v1.1.0 with a backup public key? Recommended: yes.**

## 2. Usage statistics switch and disclosure line

Add a checkbox "Send anonymous usage statistics" (preference
`stats.enabled`, default on) beside "Download updates automatically", with
one line under it: "Once a day the app tells notesankify.com its version
and operating system. Nothing identifies you."

The update check and the usage signal are the same request, so "off" cannot
mean "no request". Off means the app still checks, with the User-Agent
`NotesAnkify` and no version or OS. The Worker already ignores that string,
so it needs no change.

What it does to the count: every install that switches it off disappears
from the numbers, including the daily total, and there is no way to know
how many did. Version 1.0.0 has no switch and is counted either way; the
privacy page has to say so.

Cost: a lower and less certain count; one preference, one checkbox and one
branch in the fetch code; tests for both states.

**Question: add the switch, default on, with the disclosure line?
Recommended: yes. A cheaper alternative is the disclosure line alone, with
no switch and no loss of count.**

**Answer, 2026-11-28: no.** No switch and no line in the app for now. The
approved design stands for this point: the privacy page sentence is the
disclosure. A switch can be added in a later version through auto-update.
Where sections 3 and 4 refer to this section, read them without it.

## 3. First-check flags for weekly and monthly users

The visitor hash changes every day, so the approved design can only count
daily installs. To count weekly and monthly users without an install ID,
the app remembers the date of its last successful check (one local
preference) and adds one header to the request:

    X-NotesAnkify-First: week, month

`week` is present when this is the install's first check in the current
ISO week (UTC), `month` when it is the first in the current calendar month.
On most days the header is absent. That is everything extra the app sends:
two yes-or-no facts, no date, no identifier. The Worker adds one to a
counter row keyed by period, OS and version. Each install sends each flag
once per period, so no hash is involved.

Limits: a reinstall or a cleared preference counts again; an install with
statistics switched off (section 2) sends nothing.

Cost: one stored date in the app; a second table, a few lines in the Worker
and two real queries in `stats.sql`; a wider privacy sentence; changes to
plan tasks 3, 11, 19 and 20.

**Question: send the two first-check flags from v1.1.0? Recommended: yes.**

## 4. Privacy page corrections

The page promises "Opt-out of analytics collection" with no way to do it,
and says nothing about the update check that version 1.0.0 already makes.
Proposed text changes: the update-check paragraph from the approved design,
widened to cover whatever sections 2 and 3 decide; a statement that 1.0.0
is counted without a switch; the opt-out promise replaced by a link to
Google's own opt-out tool. This should go live on the day the Worker is
deployed, not with v1.1.0, because counting starts that day.

Cost: one edit to the website repository, pushed by the maintainer. Whether
to keep Google Analytics cookies, add a consent banner or move to cookieless
analytics is a separate, later decision.

**Question: correct the privacy page as above, timed with the Worker
deploy? Recommended: yes.**

## 5. The weekly and monthly queries

The design says `stats.sql` has daily, weekly and monthly queries. The
plan's file has no monthly query, and its weekly one counts install-days,
not installs. If section 3 is yes, weekly and monthly come from the
counters. If no, add a monthly install-days query and change the design
sentence to say that weekly and monthly figures are averages of daily
installs.

Cost: a few lines of SQL and one sentence.

**Question: correct the design sentence and `stats.sql` to say what is
really counted? Recommended: yes.**

## 6. Mail records and the Cloudflare move

Corrected on 2026-11-28 after the registrar's settings were read. The
domain carries the registrar's email-forwarding MX and SPF records, but no
forwarder is defined: they are the defaults of that setting, and no mail is
delivered through the domain. So there is nothing to move. The approved
design's DNS steps stay as they are, with three additions: leave the MX and
SPF records out when the zone is created at Cloudflare, so only the four
apex A records and the `www` CNAME remain; confirm the domain's renewal
before touching DNS; and switch on "Always Use HTTPS" at Cloudflare, since
the Pages setting that enforces HTTPS is off.

Cost: none beyond the move itself. If an address on the domain is ever
wanted, Cloudflare Email Routing can add it later.

**Question: drop the unused MX and SPF records in the move? Recommended:
yes.**

## 7. Test command and parser in plan task 19

`node --test cloudflare/` and `node --test .` fail on current Node, which
runs the folder as a file. The working commands are
`node --test cloudflare/worker.test.mjs`, or `node --test` inside the
folder. The plan's parser also fails its own length test; the fix on
`feat/usage-metrics` matches any length and then cuts the fields.

Cost: none.

**Question: correct the plan text to match? Recommended: yes.**

## 8. Order of work

Revised on 2026-11-29. The two finished branches,
`fix/macos-folder-dialog-prompts` and `ci/publish-version-on-release`, were
merged into `main` on 2026-11-28, so that step is gone.

1. Part C first, in the order section 9 requires: DNSSEC off, the wait,
   the nameserver move, DNSSEC on again, Worker deploy, privacy text. It
   is independent of the app and gives a 1.0.0 baseline from the day
   after the deploy, before anything else changes.
2. Part A on `feat/seamless-updates`, which needs the public key or keys,
   then Part B, the rehearsal and the release. Part A does not depend on
   Part C and can run during the waits in step 1.

**Question: work in this order? Recommended: yes.**

## 9. DNSSEC and the nameserver switch

The approved design and the plan say to change the nameservers and nothing
more. They miss that the domain has DNSSEC switched on at the registrar,
with a DS record at the registry (key tag 6883, algorithm 13, seen on
2026-11-29). If the nameservers move while that record exists, validating
resolvers reject every answer for the domain: the website, and the update
check of every installed copy, fail for the people behind those resolvers
until it is put right.

The safe order:

1. Switch DNSSEC off at the registrar.
2. Confirm the DS record is gone from the registry:
   `dig +short DS notesankify.com @a.gtld-servers.net` prints nothing.
3. Wait at least 48 hours. The record is cached for up to 24.
4. Change the nameservers.
5. When the zone is active at Cloudflare, switch DNSSEC on there and add
   the DS record it shows at the registrar.

`cloudflare/README.md` on `feat/usage-metrics` carries these steps, so
plan task 21's "steps 1 to 4" becomes "steps 1 to 6".

Cost: the domain's DNS answers are unsigned from step 1 to step 5, two
days at the least, which is how most domains run all the time; and the
move takes two days longer.

What step 1 did in practice (5 December 2026). Namecheap's single
DNSSEC switch removed the DS record from the registry and stopped
signing the zone together, within about five minutes; it offers no way
to do the two a day apart. Validating resolvers that still held the old
DS record refused names under the domain with `SERVFAIL` until their
copy expired, at most 24 hours: some nodes of Google, Cloudflare and
Quad9 failed within minutes, and Quad9 still held the record with about
twelve hours left. The app was not affected (it falls back to GitHub);
part of the website's visitors were. Corrections that follow:

- The check after the switch has to ask several resolvers about names
  they have not cached (the apex, `www` and a random label) and compare
  with `+cd`. Asking one resolver about the apex says nothing for an
  hour, because the apex is answered from cache.
- "If it fails, switch DNSSEC back on at once" does not hold. It helps
  only if the registrar signs again with the old key, which is unknown;
  with a new key the same resolvers keep failing and the outage comes
  back at the next attempt. Waiting out the cached record is the
  reliable way through.
- Google and Cloudflare let anyone flush their cached copy:
  https://developers.google.com/speed/public-dns/cache and
  https://one.one.one.one/purge-cache/ .
- In step 2 of the safe order, also check that the registrar stopped
  signing, and before step 4 that no public resolver still holds the
  DS record.
- When DNSSEC is later removed from Cloudflare (a rollback), remove the
  DS record at the registrar first and keep signing on until resolvers
  have forgotten it. That order avoids the outage.

`cloudflare/README.md` carries these corrections on branch
`fix/cloudflare-guide-dnssec-findings`.

**Question: switch DNSSEC off before the move and on again after it?
Recommended: yes. The alternative is not to move at all.** Answered yes
on 5 December 2026; DNSSEC was switched off the same day.

## 10. Proxy status during the switch

Cloudflare issues its certificate for the domain between 15 minutes and 24
hours after the zone becomes active. If the records are already proxied at
that moment, visitors can get HTTPS errors until it arrives. The app falls
back to the GitHub API when the version check fails, so updates are not at
risk, but the website is. Cloudflare's own advice for a live site is to
keep the records on "DNS only" through the switch and set them to Proxied
once the certificate shows as Active.

Cost: one more visit to the dashboard; counting starts a few hours later.

**Question: keep the records on DNS only until the certificate is active?
Recommended: yes.**
