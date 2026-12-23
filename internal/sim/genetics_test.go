package sim

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"vida-artificial/internal/brain"
)

func TestPhenotypeExpressionIsStableAndGenetic(t *testing.T) {
	a := Genome{BodySize: 8, BodyLength: 1.4, BodyWidth: .7, ColorHue: 30, PigmentShift: 12, Speed: 1.2, Acceleration: .5, Resistance: .8, Efficiency: 1.3, DigestiveEfficiency: 1.4, SensoryRange: 600, ReproductiveCapacity: .7, Shape: 2}
	p1, p2 := Express(a), Express(a)
	if p1 != p2 {
		t.Fatal("phenotype changed without a genetic change")
	}
	a.BodyWidth = 1.2
	a.ColorHue = 80
	p3 := Express(a)
	if p3.Width == p1.Width || p3.Hue == p1.Hue || p3.Shape != p1.Shape {
		t.Fatal("genetic differences were not expressed as stable phenotype")
	}
}

func TestMutationKeepsNewGenesWithinValidBounds(t *testing.T) {
	w := controlledWorld(t)
	w.Config.MutationRate = 1
	g := w.Cells[0].Genome
	m := w.mutate(g)
	if m.BodyLength < .5 || m.BodyLength > 2 || m.BodyWidth < .5 || m.BodyWidth > 1.8 || m.Acceleration < .05 || m.Acceleration > 1 || m.Resistance < 0 || m.Resistance > 1 || m.DigestiveEfficiency < .3 || m.DigestiveEfficiency > 1 || m.SensoryRange < 80 || m.SensoryRange > 900 || m.ReproductiveCapacity < .05 || m.ReproductiveCapacity > 1 {
		t.Fatalf("mutation escaped gene bounds: %#v", m)
	}
}

func TestSensoryRangeChangesRealFoodDetection(t *testing.T) {
	w := controlledWorld(t)
	c := w.Cells[0]
	w.Patches = []Patch{{X: c.X + 300, Y: c.Y, Energy: 80, Capacity: 80, Kind: "nutriente"}}
	grid := map[uint64][]int{spatialKey(w.Patches[0].X, w.Patches[0].Y, 128): {0}}
	_, _, low := w.foodVector(c.X, c.Y, grid, 120)
	_, _, high := w.foodVector(c.X, c.Y, grid, 500)
	if low != 0 || high == 0 {
		t.Fatalf("sensory range did not alter detection: low=%f high=%f", low, high)
	}
}

func TestSizeMetabolismAndDigestiveGeneAffectEnergy(t *testing.T) {
	small, large := controlledWorld(t), controlledWorld(t)
	for _, w := range []*World{small, large} {
		c := &w.Cells[0]
		w.Patches = nil
		c.Genome.Brain = brain.Network{}
		c.Genome.Connections = nil
		c.Genome.BodySize = 4
		c.Genome.Efficiency = 1
	}
	large.Cells[0].Genome.BodySize = 18
	smallBefore, largeBefore := small.Cells[0].Energy, large.Cells[0].Energy
	small.Step()
	large.Step()
	smallCost, largeCost := smallBefore-small.Cells[0].Energy, largeBefore-large.Cells[0].Energy
	if largeCost <= smallCost {
		t.Fatalf("large body did not pay higher metabolic cost: small=%f large=%f", smallCost, largeCost)
	}

	low, high := controlledWorld(t), controlledWorld(t)
	for _, w := range []*World{low, high} {
		w.Config.ResourceRegeneration = 0
		c := &w.Cells[0]
		c.Genome.Brain = brain.Network{Edges: []brain.Edge{{From: 2, To: brain.OutputNode(brain.Feed), Weight: 4}}}
		c.Genome.Connections = nil
	}
	low.Cells[0].Genome.DigestiveEfficiency = .5
	high.Cells[0].Genome.DigestiveEfficiency = 1
	lowBefore, highBefore := low.Cells[0].Energy, high.Cells[0].Energy
	low.Step()
	high.Step()
	if high.Cells[0].Energy-highBefore <= low.Cells[0].Energy-lowBefore {
		t.Fatalf("higher digestive efficiency did not improve energy uptake: low=%f high=%f", low.Cells[0].Energy-lowBefore, high.Cells[0].Energy-highBefore)
	}
}

func TestResistanceReducesCollisionDamage(t *testing.T) {
	weak, strong := controlledWorld(t), controlledWorld(t)
	for _, w := range []*World{weak, strong} {
		aGenome := w.Cells[0].Genome
		b := w.newCell(0, aGenome)
		w.Cells = append(w.Cells, b)
		a, bptr := &w.Cells[0], &w.Cells[1]
		a.X, a.Y = 400, 400
		bptr.X, bptr.Y = 410, 400
		a.VX, bptr.VX = 2, -2
		a.Genome.Resistance = 0
		bptr.Genome.Resistance = 0
	}
	strong.Cells[0].Genome.Resistance = 1
	strong.Cells[1].Genome.Resistance = 1
	weak.resolveCollisions()
	strong.resolveCollisions()
	if weak.Cells[0].Health >= strong.Cells[0].Health {
		t.Fatalf("resistance did not reduce collision damage: weak=%f strong=%f", weak.Cells[0].Health, strong.Cells[0].Health)
	}
}

func TestReproductiveCapacityChangesEnergyThreshold(t *testing.T) {
	ready, notReady := controlledWorld(t), controlledWorld(t)
	for _, w := range []*World{ready, notReady} {
		c := &w.Cells[0]
		c.Energy = 160
		c.Genome.Connections = nil
		c.Genome.Brain = brain.Network{Edges: []brain.Edge{{From: 8, To: brain.OutputNode(brain.Reproduce), Weight: 4}}}
	}
	ready.Cells[0].Genome.ReproductiveCapacity = 1
	notReady.Cells[0].Genome.ReproductiveCapacity = 0
	ready.Step()
	notReady.Step()
	if ready.Stats.Births != 1 || notReady.Stats.Births != 0 {
		t.Fatalf("reproductive capacity did not affect eligibility: high=%d low=%d", ready.Stats.Births, notReady.Stats.Births)
	}
}

func TestMutatedOffspringHistoryAndGenomePersist(t *testing.T) {
	w := controlledWorld(t)
	w.Config.MutationRate = 1
	p := &w.Cells[0]
	p.Energy = 300
	p.Genome.BodyLength = 1.3
	p.Genome.BodyWidth = .8
	p.Genome.DigestiveEfficiency = 1.2
	p.Genome.SensoryRange = 520
	p.Genome.ReproductiveCapacity = .8
	p.MutationHistory = []MutationEvent{{Tick: 2, Changes: []string{"ancestral"}}}
	p.Genome.Brain = brain.Network{Edges: []brain.Edge{{From: 8, To: brain.OutputNode(brain.Reproduce), Weight: 4}}}
	w.Step()
	var child *Cell
	for i := range w.Cells {
		if w.Cells[i].ParentID == p.ID {
			child = &w.Cells[i]
			break
		}
	}
	if child == nil || len(child.MutationHistory) < 2 || child.MutationHistory[0].Changes[0] != "ancestral" {
		t.Fatal("offspring did not record inherited mutation history")
	}
	path := filepath.Join(t.TempDir(), "v7.json")
	if err := w.Save(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot Snapshot
	if err = json.Unmarshal(data, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Version != 10 {
		t.Fatalf("expected save v10, got v%d", snapshot.Version)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	var restored *Cell
	for i := range loaded.Cells {
		if loaded.Cells[i].ID == child.ID {
			restored = &loaded.Cells[i]
			break
		}
	}
	if restored == nil || restored.Genome.BodyLength != child.Genome.BodyLength || restored.Genome.DigestiveEfficiency != child.Genome.DigestiveEfficiency || len(restored.MutationHistory) != len(child.MutationHistory) {
		t.Fatal("phenotype genes or individual mutation history did not persist")
	}
}
