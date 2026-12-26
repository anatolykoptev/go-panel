package components

import (
	"context"
	"strings"
	"testing"
)

func TestQueueRow_AlertIsASecondLine(t *testing.T) {
	var b strings.Builder
	if err := QueueRowView(QueueRow{Title: "T", Alert: "Owes 5"}).Render(context.Background(), &b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `<div class="queue-alert">Owes 5</div>`) {
		t.Errorf("no alert line: %s", b.String())
	}
}
