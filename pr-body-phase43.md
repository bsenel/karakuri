## What this does not show

- No live provider was called; every response is a recorded fixture served by a local httptest server, with a fake key.
- Both clients could be pointed at a local server. The Anthropic one through `ANTHROPIC_BASE_URL` (as `NewClaudeProvider` does). The Google one has no base URL option in `NewGeminiProvider`, so the test builds `googleai.New` with the same options plus an HTTP client that redirects to the server; `NewGeminiProvider` itself is not exercised.
- No web source was read in this action. The fixtures are the shapes as I know them; they are not copied from a provider's current documentation, so "current shape" is not verified against the vendor's site.

## Summary

Step 1 of Phase 43: tests and the finding only, no production code changed. Two recorded-fixture tests per provider shape, plus a round-trip test for the Gemini `thoughtSignature`.

## Evidence

Request versions in langchaingo v0.1.15 (module cache, `/home/bsenel/go/pkg/mod/github.com/tmc/langchaingo@v0.1.15`):

- Anthropic: header `anthropic-version: 2023-06-01`, `llms/anthropic/internal/anthropicclient/anthropicclient.go:191`; default base `https://api.anthropic.com/v1`, same file line 16; path `{base}/messages`.
- Google: `llms/googleai/new.go:69` calls `genai.NewClient` of `github.com/google/generative-ai-go` v0.15.1, which builds the REST clients (`genai/client.go:66`) of `cloud.google.com/go/ai` v0.7.0, `apiv1beta`: `POST {endpoint}/v1beta/{model}:generateContent` (`generative_client.go:578`). Neither genai nor the protobuf has a thought signature field (no match for `thought` in genai v0.15.1). `convertCandidates` (`googleai.go:151-162`) keeps only the name and args of a `FunctionCall`.

Test output (`go test -count=1 -v -run 'Fixture|ThoughtSignature' ./internal/platform/agent/`):

```
--- PASS: TestAnthropicToolUseFixture
--- PASS: TestGeminiFunctionCallFixture
--- FAIL: TestGeminiThoughtSignatureSurvivesTheRoundTrip
    langchaingo v0.1.15 dropped the thoughtSignature field of the functionCall part: the response carried "c2lnbmF0dXJlLWZpeHR1cmU=", the next request did not send it back
```

`go test ./internal/platform/llm/...` passes. `scripts/check_langchaingo_imports.sh` passes.

Findings:

- The Anthropic `tool_use` block parses (ID, name, arguments), the request carries `anthropic-version: 2023-06-01` and the tool definition. langchaingo returns one choice per content block, so a text block and a tool call arrive as two choices.
- The Gemini `functionCall` parses (name, arguments, no ID) and the request carries the tool declaration.
- The Gemini `thoughtSignature` is dropped: the parsed `llms.ToolCall` has no field for it and the next request omits it. This is the n8n #22181 failure, reproduced locally. A call with history goes through `streamGenerateContent`, whose body is a JSON array.
- The kill criterion does not apply: a fixture fails today.

## What changed

- `internal/platform/agent/toolcall_fixture_test.go` (new): the fixtures and three tests.

## Checklist

- [x] Step 1: recorded fixtures and request versions (6332216)
- [ ] Step 2: fix the parse path if a fixture fails or a provider change is found, or mark the phase Dropped under the kill criterion
- [ ] Step 3: move the Claude model ID to config/default.yaml

Opened by Karakuri standing objective delivery; a human reviews and merges.
