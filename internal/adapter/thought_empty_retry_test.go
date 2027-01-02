package adapter

import (
	"context"
	"io"
	stdhttp "net/http"
	"slices"
	"testing"
	"time"

	"github.com/Mag1cFall/Gemini-Web2API/internal/balancer"
	"github.com/Mag1cFall/Gemini-Web2API/internal/config"
	"github.com/Mag1cFall/Gemini-Web2API/internal/gemini"
)

func TestDefaultFirstEventHedgeModelsIncludesGeminiCarbon(t *testing.T) {
	models := config.SplitList(config.Defaults["FIRST_EVENT_HEDGE_MODELS"])
	if !slices.Contains(models, "gemini-carbon") {
		t.Fatalf("default FIRST_EVENT_HEDGE_MODELS missing gemini-carbon: %v", models)
	}
}

func TestStreamRetriesThoughtOnlyEmptyCompletionWithoutDuplicateThought(t *testing.T) {
	srv, genCalls := newLocalTestUpstream(t, func(attempt int, w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if attempt == 1 {
			// First account emits thought only, then finishes with empty text.
			_, _ = io.WriteString(w, localTestStreamBody("first-account-thought", "", "cf41b0e0dd7d53e5", "4 Hydrogen"))
			return
		}
		// Second account emits thought + real answer.
		_, _ = io.WriteString(w, localTestStreamBody("second-account-thought", "final answer ok", "cf41b0e0dd7d53e5", "4 Hydrogen"))
	})

	pool := balancer.NewAccountPool(time.Minute, time.Minute)
	pool.SetStrategy("fill-first")
	pool.SetAccountOrder([]string{"acc-1", "acc-2"})
	pool.Add(newInitializedLocalClient(t, "acc-1", srv, true), "acc-1")
	pool.Add(newInitializedLocalClient(t, "acc-2", srv, true), "acc-2")

	proj := newStreamProjection(ToolBridge{}, true)
	var emittedThoughts []string
	var emittedTexts []string

	res, accountID, err := runGenerationAttempts(
		context.Background(), pool, "", sessionCreate, "gemini-4-hydrogen", "resp_thought_empty_retry",
		generationMedia{}, 0, ToolBridge{},
		func(*gemini.Client, bool) (string, []gemini.FileData, error) { return "hello", nil, nil },
		func(e gemini.Event) error {
			return proj.project(e, func(out gemini.Event) error {
				switch out.Kind {
				case gemini.EventThought:
					emittedThoughts = append(emittedThoughts, out.Delta)
				case gemini.EventText:
					emittedTexts = append(emittedTexts, out.Delta)
				}
				return nil
			})
		},
		proj,
	)
	if err != nil {
		t.Fatalf("expected retry recovery after thought-only empty completion, got error: %v", err)
	}
	if genCalls.Load() != 2 {
		t.Fatalf("expected 2 generation attempts, got %d", genCalls.Load())
	}
	if accountID != "acc-2" {
		t.Fatalf("expected fallback account acc-2, got %s", accountID)
	}
	if res.Accumulator.Primary().Text != "final answer ok" {
		t.Fatalf("unexpected final text: %q", res.Accumulator.Primary().Text)
	}
	if len(emittedThoughts) != 1 || emittedThoughts[0] != "first-account-thought" {
		t.Fatalf("expected only initial thought emitted (suppressing duplicate retry thought), got %v", emittedThoughts)
	}
	if len(emittedTexts) != 1 || emittedTexts[0] != "final answer ok" {
		t.Fatalf("expected streamed final text from retry account, got %v", emittedTexts)
	}
}
