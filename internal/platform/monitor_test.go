package platform

import (
	"testing"

	"github.com/jirugenpeak/bifrost/internal/handoff"
)

func TestMonitorOriginAndPartialNeighbor(t *testing.T) {
	external := Monitor{
		ID:      "DISPLAY2",
		Display: handoff.Display{Width: 1200, Height: 900},
		Origin:  handoff.Point{X: -1200, Y: -200},
	}
	primary := Monitor{
		ID:      "DISPLAY1",
		Display: handoff.Display{Width: 1920, Height: 1080},
		Primary: true,
	}
	monitors := []Monitor{primary, external}
	selected, err := selectMonitor(monitors, "display2")
	if err != nil || selected != external {
		t.Fatalf("external selection = %+v, %v", selected, err)
	}
	selected, err = selectMonitor(monitors, "primary")
	if err != nil || selected != primary {
		t.Fatalf("primary selection = %+v, %v", selected, err)
	}
	if _, err := selectMonitor(monitors, "missing"); err == nil {
		t.Fatal("expected missing display error")
	}
	if got := external.desktopPoint(handoff.Point{X: 1199, Y: 0}); got != (handoff.Point{X: -1, Y: -200}) {
		t.Fatalf("desktop position = %+v", got)
	}
	if !external.edgeExposed(handoff.Point{X: 1199, Y: 199}, handoff.Right, monitors) {
		t.Fatal("edge above the primary monitor should be exposed")
	}
	if external.edgeExposed(handoff.Point{X: 1199, Y: 200}, handoff.Right, monitors) {
		t.Fatal("edge beside the primary monitor should remain local")
	}
}
