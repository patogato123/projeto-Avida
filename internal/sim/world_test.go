package sim

import (
	"math"
	"testing"
)

func TestInitialPopulationAndConnections(t *testing.T) {
	c := DefaultConfig()
	c.InitialPopulation = 12
	c.MaxPopulation = 20
	c.ResourcePatches = 3
	w, e := New(c)
	if e != nil {
		t.Fatal(e)
	}
	if len(w.Cells) != 12 {
		t.Fatalf("got %d cells", len(w.Cells))
	}
	for _, x := range w.Cells {
		if len(x.Genome.Connections) != 64 {
			t.Fatalf("got %d connections", len(x.Genome.Connections))
		}
	}
}
func TestStepAndPersistence(t *testing.T) {
	c := DefaultConfig()
	c.InitialPopulation = 10
	c.MaxPopulation = 20
	c.ResourcePatches = 3
	w, e := New(c)
	if e != nil {
		t.Fatal(e)
	}
	w.Step()
	if w.Stats.Tick != 1 {
		t.Fatal("tick did not advance")
	}
	p := t.TempDir() + "/save.json"
	if e = w.Save(p); e != nil {
		t.Fatal(e)
	}
	loaded, e := Load(p)
	if e != nil {
		t.Fatal(e)
	}
	if loaded.Stats.Tick != 1 || len(loaded.Cells) != len(w.Cells) {
		t.Fatal("save did not restore state")
	}
}
func TestPopulationNeverExceedsLimit(t *testing.T) {
	c := DefaultConfig()
	c.InitialPopulation = 20
	c.MaxPopulation = 20
	c.ResourcePatches = 3
	w, e := New(c)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 100; i++ {
		w.Step()
		if len(w.Cells) > 20 {
			t.Fatal("population limit exceeded")
		}
	}
}

func TestWorldCanExpandBeyondItsStartingRectangle(t *testing.T) {
	c := DefaultConfig()
	c.InitialPopulation = 1
	c.MaxPopulation = 2
	c.ResourcePatches = 1
	c.Seed = 7
	w, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	w.Cells[0].X, w.Cells[0].Y = 995, 350
	w.Cells[0].Genome.Speed = 2.5
	w.Patches[0] = Patch{X: 1015, Y: 350, Energy: 200, Capacity: 200, Kind: "nutriente"}
	before := w.Cells[0].X
	w.Step()
	if w.Cells[0].X == before {
		t.Fatal("cell did not move")
	}
	if w.Cells[0].X < 900 {
		t.Fatalf("cell wrapped to old world boundary: x=%f", w.Cells[0].X)
	}
	if len(w.chunks) == 0 {
		t.Fatal("world chunks were not generated")
	}
}

func TestPopulationSurvivesInitialEcologicalPeriod(t *testing.T) {
	c := DefaultConfig()
	c.InitialPopulation = 200
	c.MaxPopulation = 1500
	c.Seed = 42
	w, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 250; i++ {
		w.Step()
	}
	if len(w.Cells) == 0 {
		t.Fatal("entire population died during the first 250 cycles")
	}
	if len(w.Cells) > c.MaxPopulation {
		t.Fatalf("population exceeded limit: %d", len(w.Cells))
	}
	if w.Stats.Births == 0 {
		t.Fatal("no reproduction occurred")
	}
}

func TestNewVisualTraitsAndOptionalFormations(t *testing.T) {
	c := DefaultConfig()
	c.InitialPopulation = 24
	c.MaxPopulation = 40
	c.ResourcePatches = 5
	c.Seed = 91
	w, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	for _, cell := range w.Cells {
		if cell.Genome.ColorHue < 0 || cell.Genome.ColorHue >= 360 {
			t.Fatalf("invalid hue: %v", cell.Genome.ColorHue)
		}
		if cell.Genome.Formation > 3 {
			t.Fatalf("invalid formation: %d", cell.Genome.Formation)
		}
		if cell.Genome.Sociality < 0 || cell.Genome.Sociality > 1 {
			t.Fatalf("invalid sociality: %v", cell.Genome.Sociality)
		}
	}
	if c.WorldWidth != 1800 || c.WorldHeight != 1200 {
		t.Fatalf("unexpected world dimensions: %dx%d", c.WorldWidth, c.WorldHeight)
	}
}

func TestCollisionResolutionKeepsBodiesApart(t *testing.T) {
	c := DefaultConfig()
	c.InitialPopulation = 2
	c.MaxPopulation = 2
	c.ResourcePatches = 1
	c.Seed = 123
	w, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	w.Cells[0].X, w.Cells[0].Y = 400, 400
	w.Cells[1].X, w.Cells[1].Y = 401, 400
	w.Cells[0].Genome.BodySize = 8
	w.Cells[1].Genome.BodySize = 8
	w.Cells[0].Genome.BodyLength, w.Cells[0].Genome.BodyWidth = 1, 1
	w.Cells[1].Genome.BodyLength, w.Cells[1].Genome.BodyWidth = 1, 1
	w.resolveCollisions(w.Cells)
	dx := toroidalDelta(w.Cells[0].X, w.Cells[1].X, float64(c.WorldWidth))
	dy := toroidalDelta(w.Cells[0].Y, w.Cells[1].Y, float64(c.WorldHeight))
	d := math.Hypot(dx, dy)
	if d < 17.5 {
		t.Fatalf("bodies still overlap: distance %.2f", d)
	}
}
