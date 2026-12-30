# Recover a conversation after reading web pages

A real local session filled a 16K window during four page fetches. Context
recovery left a tool reply without its original question. The model rejected
the retry. The interface interpreted the first three digits of a 4,014-token
count as an authentication failure.

The fixture uses synthetic pages and a fictional event. It makes no web
requests or changes to saved sessions. The first command runs offline.

```sh
go test -count=1 -v ./internal/agent/loop ./internal/interface/tui \
  -run 'Test(ChangedInstructionSurvivesRepeatedCompaction|ContextRecoveryDuringWebFetch|SummaryRecoveryKeepsWebQueryAndParallelResults|TokenCountsAreNotHTTPStatuses|LocalReplyRecoveryAfterSuccess)$'
```

## Check an installed Lemonade model

This optional test sends the recovered conversation to the local server on
port 13305. It calls the recovery path directly and checks whether the model
can answer from the remaining tool evidence.

```sh
AH_EVAL_LEMONADE_MODEL=qwen3.5-dflash2-4b-FLM \
  go test -count=1 -v ./internal/agent/loop -run '^TestLemonadeCompactedWebTurn$'
```

The December 2026 DFlash2 4B run reduced an estimated 8,351 history tokens to
2,145 and returned Lisbon. This measures a single recovered turn. It does
not measure live search quality or induce an actual server overflow.

Check that each tool result follows its matching call, the latest question
stays verbatim and the answer reflects the retained evidence. With record
compaction enabled, at most four older requests of up to 120 runes each
carry forward. A tight summary budget can drop the oldest request sooner.
