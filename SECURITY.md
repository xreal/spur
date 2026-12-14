# Security

Spur holds a shop's revenue, its customers' paths through the store and the keys to its order webhooks. We take reports seriously and answer them quickly.

## Reporting a vulnerability

Please **do not open a public issue**. Report it privately through GitHub instead: [Report a vulnerability](https://github.com/xreal/spur/security/advisories/new).

Include what you found, how to reproduce it and what an attacker could reach with it. A proof of concept helps, but is not required. You will hear back within three working days. We keep you informed while we fix it and credit you in the release notes, unless you prefer otherwise.

## Supported versions

Security fixes ship in the latest release. `spur update` moves a server there and takes a backup first.

## In scope

- The app: authentication, two-factor sign-in, team roles, API keys, share links, alert links and webhook verification.
- The collector (`spur-ingest`) and the browser script (`spur.js`).
- The installer and the `spur` command in `deploy/`.
- Any way to read another team's data, recover an IP address or other personal data from stored analytics, or book revenue that a shop never confirmed.

Out of scope are findings that need a compromised server or shop system, denial of service through sheer volume, and reports from automated scanners without a demonstrated impact.

## What Spur guarantees

These are the promises a report can hold us to:

- Raw IP addresses are never stored or logged. Visits are counted with a salted hash whose salt changes daily and is never written to disk.
- Before consent the browser script never reads or writes cookies, local storage or any other storage.
- Revenue only comes from signed server events, verified against keys Spur fetched itself, and is booked once however often a delivery repeats.
- Every analytics query is scoped to one site, and every screen checks the viewer's membership of that site's team.
