# A real local session

The [README recording](../demo-tui.gif) runs Agent Harness (`v0.5.0`) against
Lemonade with `qwen3.5-dflash2-4b-FLM`. The [still](../demo-tui.png) comes from
the same run.

The tour opens on `Home` (6-tab layout: `Home`, `Chat`, `Projects`, `Sessions`,
`Logs`, `Settings`), presses `M` to open the hardware-ranked model picker and
filter for `dflash`, switches to `Chat` (`2`), reads `convert.py` with a live
`tok/s` readout, answers the 20 C follow-up (`68`), visits `Projects` (`3`),
`Logs` (`5`), and `Settings` (`6`), and returns to `Chat`.

## Record it

Install VHS, Chromium, ttyd, ffmpeg, and JetBrainsMono Nerd Font. Start
Lemonade on port 13305 with `qwen3.5-dflash2-4b-FLM` downloaded. From the
checkout, run:

```sh
make build
./scripts/demo/demo-boot-live.sh setup --test
vhs scripts/demo/tui.tape
ffmpeg -ss 31.0 -i docs/demo-tui.gif -frames:v 1 -update 1 -y docs/demo-tui.png
```

The [wrapper](../../scripts/demo/demo-boot-live.sh) creates a temporary
`weather-station` repository with `convert.py`, isolates `HOME`,
`AGENT_HARNESS_CONFIG_HOME`, and `AGENT_HARNESS_DATA_HOME`, pre-seeds the
`catppuccin` theme and a sample `Weather Station` project, and runs with
read-only permissions against live local inference. The
[tape](../../scripts/demo/tui.tape) records the 6-tab tour at `1320x784`
(`FontSize 16`, `Framerate 15`).

Review every recorded frame before publishing: adjust the waits and still
timestamp if your machine loads more slowly, and confirm no personal paths or
sessions appear.

## Local evidence retention

The tracked `evals/evidence/README.md` keeps the recording output directory
available on a fresh clone. Generated evidence is ignored and excluded from the
Docker build context. Keep useful recording recipes in source, and attach
sanitized recordings to a dated release or CI artifact when sharing them.

The task evaluation runner uses its own ignored `evals/results/` directory.
Keep its independent graders and host-owned receipts intact.
