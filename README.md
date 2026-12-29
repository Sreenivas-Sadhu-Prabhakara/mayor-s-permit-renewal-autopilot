# Mayor's-Permit Renewal Autopilot

A free, offline tool that helps a Philippine tourism establishment through the
annual January business-permit renewal. Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)**,
a set of free tools for micro and small businesses.

One Go binary, no dependencies outside the standard library. It serves a small
web interface on `127.0.0.1` and stores everything in one local JSON file. It
makes **no outbound network call of any kind** — no telemetry, no update check,
no connection to any government portal.

## What it does

- **Keeps the per-LGU document set** — barangay clearance, mayor's/business
  permit, BIR certificate of registration, fire safety inspection certificate
  (FSIC) and sanitary permit — each with its issuing office, whether it gates
  the business permit, and a checklist. You edit it to match your own LGU.
- **Estimates the fees** — the local business tax from last year's gross, plus
  the flat regulatory fees you were assessed, plus the surcharge and interest if
  you pay late. Every estimate is stamped **DRAFT** until you confirm the rates
  came from your own ordinance.
- **Counts down to the deadline** — 20 January by default, editable per LGU, with
  escalating reminders before each document's own expiry.
- **Notes where each paper is** — a reference, in your words, to where the
  document is kept. The tool never stores the document itself.

## Who it's for

Small Philippine tourism establishments: homestays and guest houses, small
hotels, inns and pensions, caterers and restaurants, tour and travel operators —
the operators who renew their own permits.

## The rules it implements

Every rate is a labelled constant in `internal/renewal/params.go` and is editable
in the tool, because a local business tax rate, a fee and a deadline are set by
your own LGU and change. The Local Government Code gives only the ceilings.

| Rule | What the tool does | Source | Verified |
|------|--------------------|--------|----------|
| Local business tax on last year's gross; retailers 2% ≤₱400k / 1% above (s.143(d)); contractors & wholesalers up to 0.5% top bracket (s.143(b),(e)); manufacturers up to 0.375% (s.143(a)); others up to 2% (s.143(h)); exporters/essential half (s.143(c)) | Computes the tax; uses your ordinance rate where entered, else the Code **ceiling**, labelled a maximum | RA 7160 s.143 — [lawphil](https://lawphil.net/statutes/repacts/ra1991/ra_7160_1991.html) | law_check, 2026-12-22 |
| Code rates are ceilings a sanggunian may raise by up to 10% every 5 years | Labels Code rates "base ceiling, may have been raised"; uses your rate when given | RA 7160 s.191 — [lawphil](https://lawphil.net/statutes/repacts/ra1991/ra_7160_1991.html) | law_check, 2026-12-22 |
| Cities / Metro-Manila municipalities may levy up to 50% above the ceilings | Optional "+50% city adjustment" toggle | RA 7160 s.144, s.151 — [lawphil](https://lawphil.net/statutes/repacts/ra1991/ra_7160_1991.html) | law_check, 2026-12-22 |
| Very small retailer (gross ≤₱50k city / ≤₱30k municipality) taxed by the barangay only, up to 1% | "Barangay-only" option; warns if gross exceeds the threshold | RA 7160 s.152 — [lawphil](https://lawphil.net/statutes/repacts/ra1991/ra_7160_1991.html) | law_check, 2026-12-22 |
| Payment within the first 20 days of January (or each quarter) | Default deadline 20 January, editable | RA 7160 s.167 — [lawphil](https://lawphil.net/statutes/repacts/ra1991/ra_7160_1991.html) · [2026 renewal guide](https://www.aureadalaw.com/post/2026-business-permit-renewal-guide-philippines) | law_check, 2026-12-22 |
| Late: surcharge ≤25%, interest ≤2%/month on amount incl. surcharge, interest capped at 36 months | Computes the late charge; rates default to these ceilings and are editable | RA 7160 s.168 — [lawphil](https://lawphil.net/statutes/repacts/ra1991/ra_7160_1991.html) | law_check, 2026-12-22 |
| Barangay clearance before the business permit | Marks the clearance as gating the permit, "fixed by law" | RA 7160 s.152 — [lawphil](https://lawphil.net/statutes/repacts/ra1991/ra_7160_1991.html) | law_check, 2026-12-22 |
| FSIC before the business permit; fire bureau deemed to issue within 3 working days on renewal | Marks the FSIC as gating the permit; notes the 3-day provisional rule | RA 9514 — [lawphil](https://lawphil.net/statutes/repacts/ra2008/ra_9514_2008.html) · RA 11032 — [lawphil](https://lawphil.net/statutes/repacts/ra2018/ra_11032_2018.html) | law_check, 2026-12-22 |
| Annual ₱500 BIR registration fee and Form 0605 abolished; certificate of registration does not expire; invoice (not official receipt) is the sales document; keep books 5 years | Ships **no** annual BIR fee/task; BIR row is no-expiry; notes the abolition and the invoice rule | RA 11976 — [lawphil](https://lawphil.net/statutes/repacts/ra2024/ra_11976_2024.html) | law_check, 2026-12-22 |
| Taxpayer size by gross: micro <₱3M, small ₱3M–<₱20M, medium ₱20M–<₱1B, large ≥₱1B | Recorded on the profile | RA 11976 — [lawphil](https://lawphil.net/statutes/repacts/ra2024/ra_11976_2024.html) | law_check, 2026-12-22 |

Reminder tiers (60/30/7 days) and the processing lead time are **this tool's own
conventions**, not statutory, and are editable.

## Install and run

Go 1.25 or later:

```sh
go build -o mayor-s-permit-renewal-autopilot .
./mayor-s-permit-renewal-autopilot
# or: go run .
# options: -addr 127.0.0.1:8137   -data ~/renewal.json
go test ./...
```

Open `http://127.0.0.1:8080/`. It binds to loopback only.

## What it stores, and who can read it

One JSON file at `-data` (printed on start-up, shown under Settings). It holds
your establishment details, documents, dates, checklist ticks, fee-estimate
entries and settings — including your permit numbers. It is written
owner-readable only (mode `0600`) and written atomically; an empty or truncated
file is refused on start-up rather than opened as blank. **Only the owner of the
machine account can read it.** Back it up by copying the one file. The file is
git-ignored and never committed. No identifier appears in any log or export
filename.

## Scope and accuracy — what it does NOT do

- It is **not legal or tax advice, not a filing service**, and connected to no
  government system. It does not submit anything or make you compliant or
  eligible, and it never gives a bare yes/no.
- The fee figures are an **estimate**. The Code rates it falls back on are
  ceilings, not your rate; your LGU's own assessment is the figure you pay.
- It does **not** reproduce the graduated fixed-peso business-tax schedules the
  Code sets for brackets below the top one — enter your assessed rate/amount for
  those.
- It does not know your LGU's actual fees, deadline or extra requirements — set
  them yourself and confirm with the office named against each document.
- Money is held in integer centavos (never binary floats); amounts round half-up
  to the centavo, and a figure that rounds below a centavo is flagged, not
  silently shown as zero.

## Licence

MIT. See `LICENSE`.
