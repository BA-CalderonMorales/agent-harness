# A real local session

The [README recording](../demo-tui.gif) runs Agent Harness against Lemonade with
Qwen 3.5 DFlash2 4B. The [still](../demo-tui.png) comes from the same run.

The tour opens on Home. Press `p` to compare two models, choose DFlash2 and
ask what `convert.go` does. Approve one file read. The follow-up asks for
the result at 20 °C. The answer should be 68 °F.

## Record it

Install VHS, Chromium, ttyd, ffmpeg and JetBrainsMono Nerd Font. Start
Lemonade on port 13305 with the model downloaded. From the checkout, run
the following commands.

```sh
make build
./scripts/demo/demo-boot-live.sh setup --test
vhs scripts/demo/tui.tape
ffmpeg -ss 25 -i docs/demo-tui.gif -frames:v 1 -update 1 -y docs/demo-tui.png
```

The [wrapper](../../scripts/demo/demo-boot-live.sh) creates a temporary Go project,
isolates settings and sessions, and requests read-only permissions. It uses live
inference. The [tape](../../scripts/demo/tui.tape) sends a single approval key on
a timer. Review the result before publishing. Adjust the waits and still time
if your machine loads more slowly. Check that the approval targets only the
sample file, the answer is visible and no personal data appears.

## Local evidence retention

The tracked `evals/evidence/README.md` keeps the recording output directory available
on a fresh clone. Generated evidence is ignored and excluded from Docker
build context. Keep useful recording recipes in source, and attach sanitized
recordings to a dated release or CI artifact when sharing them. Historical
recordings remain in Git history; observer notes are not current test proof.

The task evaluation runner uses its own ignored `evals/results/` directory.
Keep its independent graders and host-owned receipts intact.
