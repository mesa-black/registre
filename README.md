# Registre

The state of BlackMesa's sites, which cannot be rewritten.

Every five minutes, a GitHub runner — a machine that is not ours — opens each
of our sites and writes down what it answered: up or down, the HTTP status,
the time taken, the TLS version and key exchange (X25519MLKEM768 or not), the
certificate's fingerprint and days left. The page is at
<https://mesa-black.github.io/registre/>.

## Why it cannot be rewritten

- **A chain.** Each line of `journal/YYYY/MM/YYYY-MM-DD.jsonl` carries the
  SHA-256 of the line before it, across days. Removing, changing, inserting or
  reordering a line breaks every line after it.
- **Git.** Each round is a commit by the runner, in a public repository.
- **Outside.** The probe runs on GitHub, the page is served by GitHub Pages:
  when our servers fall, the register keeps writing, and stays readable.

Coming: the day's last hash signed (Ed25519 and ML-DSA-65) and anchored in
Bitcoin with OpenTimestamps, so that not even a rewritten Git history could
change a past day unnoticed.

## Check it yourself

    git clone https://github.com/mesa-black/registre
    cd registre
    go run ./cmd/registre verify journal

or, with a container engine and no Go: `make verify`.

## What it does not say

What a visitor sees from elsewhere than the runner's region; an outage shorter
than the interval between two rounds (GitHub may start a scheduled run late,
never early). What it says, it can no longer take back.

## Commands

    registre probe  [--targets=targets.json] [--journal=journal] [--from=NAME]
    registre verify [journal]
    registre site   [--targets=targets.json] [--journal=journal] [--out=site/index.html] [--days=90]

`make test`, `make probe`, `make verify`, `make page`, `make serve`.

## Licence

MIT. Fonts in `site/fonts` (Instrument Serif, IBM Plex Mono, Bricolage
Grotesque) are under the SIL Open Font License.
