package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

func TestKBService(t *testing.T) {
	kb := NewKBService(newStore(t))
	ctx := context.Background()

	var verr *ValidationError
	if _, err := kb.Create(ctx, KBInput{Title: "  ", Body: "x"}); !errors.As(err, &verr) {
		t.Errorf("blank title: err = %v", err)
	}
	if _, err := kb.Create(ctx, KBInput{Title: "x", Body: "  "}); !errors.As(err, &verr) {
		t.Errorf("blank body: err = %v", err)
	}

	a, err := kb.Create(ctx, KBInput{Title: " Refund policy ", Body: "Refunds within 14 days."})
	if err != nil || a.Title != "Refund policy" {
		t.Fatalf("create = %+v, %v", a, err)
	}
	kb.Create(ctx, KBInput{Title: "Invoices", Body: "Download invoices."})

	found, _ := kb.List(ctx, " refunds ")
	all, _ := kb.List(ctx, "")
	if len(found) != 1 || len(all) != 2 {
		t.Errorf("search %d, all %d", len(found), len(all))
	}

	updated, err := kb.Update(ctx, a.ID, KBInput{Title: "Refunds", Body: "New body"})
	if err != nil || updated.Title != "Refunds" {
		t.Errorf("update = %+v, %v", updated, err)
	}
	if _, err := kb.Update(ctx, a.ID, KBInput{Title: "", Body: "x"}); !errors.As(err, &verr) {
		t.Errorf("blank update: err = %v", err)
	}
	if _, err := kb.Update(ctx, 9999, KBInput{Title: "x", Body: "y"}); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("missing: err = %v", err)
	}
	if err := kb.Delete(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := kb.Get(ctx, a.ID); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("deleted: err = %v", err)
	}
}
