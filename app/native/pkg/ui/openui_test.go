package ui

import "testing"

func TestParseOpenUIForwardRefsAndCharts(t *testing.T) {
	dsl := `
root = Card([metrics, chart, table, actions], "Summary", "Details")
metrics = Stack([m1, m2], "horizontal")
m1 = Metric("Status", "Ready", "up")
m2 = Metric("Errors", "0", "down")
chart = BarChart(["Jan", "Feb", "Mar"], [10, 25, 18], "Requests")
table = Table(["Fase", "Status"], [["Fase 1", "Selesai"], ["Fase 2", "Pending"]])
actions = Stack([b1], "horizontal")
b1 = Button("Continue", @send_prompt("Next task"))
`
	root, err := ParseOpenUI(dsl)
	if err != nil {
		t.Fatalf("ParseOpenUI failed: %v", err)
	}
	if root.Component != "Card" || len(root.Args) != 3 {
		t.Fatalf("unexpected root: %+v", root)
	}
	children := root.Args[0].Arr
	if len(children) != 4 {
		t.Fatalf("expected 4 card children, got %d", len(children))
	}
	if children[1].Node == nil || children[1].Node.Component != "BarChart" {
		t.Fatalf("expected BarChart child, got %+v", children[1])
	}
	btn := children[3].Node.Args[0].Arr[0].Node
	if btn == nil || btn.Args[1].Act == nil || btn.Args[1].Act.Kind != "send_prompt" || btn.Args[1].Act.Arg != "Next task" {
		t.Fatalf("unexpected button action: %+v", btn)
	}
}
