# Registre

The state of BlackMesa's sites, which cannot be rewritten.

Every five minutes, a GitHub runner — a machine that is not ours — opens each
of our sites and writes down what it answered: up or down, the HTTP status,
the time taken, the TLS version and key exchange (X25519MLKEM768 or not), the
certificate's fingerprint and days left. The page is at
<https://registre.mesa.black/>.

What starts each round is a CronJob on our cluster
([`tick.yaml`](https://github.com/mesa-black/k3s-stack/blob/main/spoke/apps/registre/tick.yaml)):
it only asks GitHub to run the probe, with a token that can start a workflow
and nothing else. GitHub's own schedule, tried first, fired twice in a day. If
our cluster stops, rounds stop, and the gap shows in the journal as hours with
no measurement: the page says "pas de mesure", never "up".

## Why it cannot be rewritten

- **A chain.** Each line of `journal/YYYY/MM/YYYY-MM-DD.jsonl` carries the
  SHA-256 of the line before it, across days. Removing, changing, inserting or
  reordering a line breaks every line after it.
- **Git.** Each round is a commit by the runner, in a public repository.
- **Outside.** The probe runs on GitHub, the page is served by GitHub Pages:
  when our servers fall, the register keeps writing, and stays readable.

- **Bitcoin, every night.** Once a day closes (UTC), the Seal workflow
  writes `sceaux/YYYY-MM-DD/manifest.json`: the day file's SHA-256, its line
  count, the hash it starts from and its last line's hash, which stands for
  the whole journal up to there. It anchors that manifest in Bitcoin through
  the public OpenTimestamps calendars (`manifest.json.ots`), and completes
  the proof once a block holds it. No key is involved.
- **Our key, then.** Once a day's anchoring is complete, the owner signs the
  day's directory from their own machine with [Sablier](https://github.com/mesa-black/sablier)
  (`make seal`): Ed25519 and ML-DSA-65 over the manifest and its Bitcoin
  proof, dated by two RFC 3161 authorities (`seal.sig`, `seal.tsr`,
  `seal.2.tsr`) and anchored again (`seal.ots`). The private key stays on that
  machine; its fingerprint is

      11E9 C5C8 B9BB 02C2 EEE3 DA54 DFA6 3F04

  So a past day cannot be changed unnoticed, not even by rewriting this
  repository's history: its manifest no longer matches, and the manifest
  itself is in a Bitcoin block and under our signature.

## Check it yourself

    git clone https://github.com/mesa-black/registre
    cd registre
    go run ./cmd/registre verify journal

or, with a container engine and no Go: `make verify`. It also checks every
sealed day's manifest against its file. Then a day's seal, with Sablier:

    sablier verify sceaux/2026-12-16/seal.sig --fingerprint=11E9C5C8B9BB02C2EEE3DA54DFA63F04
    sablier anchor sceaux/2026-12-16/manifest.json.ots

## What it does not say

What a visitor sees from elsewhere than the runner's region; an outage shorter
than the interval between two rounds (a run starts when a runner is free,
sometimes a minute or two after the tick). What it says, it can no longer take back.

## Commands

    registre probe  [--targets=targets.json] [--journal=journal] [--from=NAME]
    registre verify [journal] [sceaux]
    registre manifest [--journal=journal] [--out=sceaux]
    registre site   [--targets=targets.json] [--journal=journal] [--out=site/index.html] [--days=90]

`make test`, `make probe`, `make verify`, `make page`, `make serve`; for the
seals, `make manifest` and `make anchor` (nightly), `make key` (once) and
`make seal` (the owner).

## Licence

MIT. Fonts in `site/fonts` (Instrument Serif, IBM Plex Mono, Bricolage
Grotesque) are under the SIL Open Font License.
