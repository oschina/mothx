package context

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/oschina/mothx/internal/provider"
)

func TestCompactionReaderCoverage(t *testing.T) {
	body := strings.Repeat("请保留已有决定。", 800) + "终点"
	reader := NewCompactionReader([]provider.Message{
		provider.NewSystemInjectedUserMessage("prior checkpoint"),
		provider.NewUserMessage(body),
		provider.NewToolResultMessage("call", "read", "终点", false),
	})
	if overview := reader.Overview(512); !strings.Contains(overview, "prior checkpoint") || reader.Pending() == "" {
		t.Fatal("expected prior checkpoint and remaining user pages")
	}
	ctx := context.Background()
	pending := reader.Pending()
	hits, err := reader.Search(ctx, "终点", []string{"toolResult"}, 1, 256)
	if err != nil || !strings.Contains(hits, "[3]") || reader.Pending() != pending {
		t.Fatalf("search=%q err=%v", hits, err)
	}
	if _, err := reader.Read(ctx, 2, 2, 1, "full", 256); err == nil {
		t.Fatal("accepted a partial UTF-8 character")
	}
	if _, err := reader.Read(ctx, 2, 2, len(body)-6, "full", 256); err != nil || reader.Pending() != pending {
		t.Fatal("out of order read skipped a user instruction")
	}
	for reader.Pending() != "" {
		offset := reader.entries[1].shown
		page, err := reader.Read(ctx, 2, 2, offset, "full", 256)
		next := reader.entries[1].shown
		if err != nil || next <= offset || !utf8.ValidString(page) || !strings.Contains(page, body[offset:next]) || EstimateTextTokens(page) > 256 {
			t.Fatalf("invalid page %d..%d err=%v", offset, next, err)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := reader.Read(cancelled, 1, 3, 0, "compact", 256); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled read: %v", err)
	}
}

func TestCompactionReadingBudgetFallback(t *testing.T) {
	messages := []provider.Message{provider.NewUserMessage(strings.Repeat(" first", 400)), provider.NewUserMessage(strings.Repeat(" second", 400)), provider.NewUserMessage("keep")}
	calls := 0
	result, err := CompactWithOptions(context.Background(), messages, nil, &provider.Model{ContextWindow: 8192}, "", nil, CompactionSettings{ReserveTokens: 128}, "", CompactOptions{
		Plan: &CompactionPlan{FirstKept: 2, PinnedUser: -1},
		Summarize: func(_ context.Context, batch []provider.Message, _ int) (string, error) {
			calls++
			switch calls {
			case 1:
				return "", ErrReadingBudget
			case 2:
				return "previous", nil
			}
			if batch[0].Content != "previous" || batch[1].Content != messages[1].Content {
				t.Fatal("missing previous checkpoint or second segment")
			}
			return "combined", nil
		},
	})
	if err != nil || calls != 3 || result.Summary != "combined" {
		t.Fatalf("result=%v err=%v calls=%d", result, err, calls)
	}
}
