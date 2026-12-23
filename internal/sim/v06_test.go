package sim

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"vida-artificial/internal/brain"
)

func smallWorld(t *testing.T) *World {
	t.Helper()
	c := DefaultConfig()
	c.InitialPopulation = 2
	c.MaxPopulation = 20
	c.ResourcePatches = 2
	c.ConnectionsPerCell = 4
	c.Seed = 77
	w, e := New(c)
	if e != nil {
		t.Fatal(e)
	}
	return w
}
func TestAdhesionCreatesMulticellularOrganism(t *testing.T) {
	w := smallWorld(t)
	a, b := &w.Cells[0], &w.Cells[1]
	a.X, a.Y = 100, 100
	b.X, b.Y = 115, 100
	a.Genome.Adhesion = .9
	b.Genome.Adhesion = .9
	a.Genome.ColorHue = 120
	b.Genome.ColorHue = 125
	w.formOrganisms()
	if a.OrganismID != b.OrganismID {
		t.Fatal("cells with compatible adhesion did not join")
	}
	w.updateStats()
	if w.Stats.Multicellular != 1 {
		t.Fatalf("expected one multicellular organism, got %d", w.Stats.Multicellular)
	}
}
func TestChunkGenerationFollowsCellsBeyondStartingWorld(t *testing.T) {
	w := smallWorld(t)
	w.Cells[0].X = 5000
	w.Cells[0].Y = -2400
	w.ensureChunks()
	if len(w.chunks) == 0 {
		t.Fatal("no procedural chunks generated")
	}
	found := false
	for _, p := range w.Patches {
		if p.X > 4000 || p.Y < -1000 {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no resources generated in distant chunk")
	}
}

func TestCellsOutsideStartingRegionContinueEvolving(t *testing.T) {
	w := smallWorld(t)
	c := &w.Cells[0]
	c.X, c.Y = 4800, -2300
	c.VX, c.VY = 1.2, .4
	id, beforeX, beforeY := c.ID, c.X, c.Y
	w.Step()
	var after *Cell
	for i := range w.Cells {
		if w.Cells[i].ID == id {
			after = &w.Cells[i]
			break
		}
	}
	if after == nil || (after.X == beforeX && after.Y == beforeY) {
		t.Fatal("off-camera cell did not move")
	}
	if len(w.chunks) == 0 {
		t.Fatal("off-camera region was not generated")
	}
}
func TestSaveLoadPreservesMulticellularAndChunkState(t *testing.T) {
	w := smallWorld(t)
	w.Cells[0].OrganismID = 900
	w.Cells[1].OrganismID = 900
	w.Cells[0].Genome.PigmentShift = 24
	w.Cells[0].LineageID = 901
	w.Lineages = []Lineage{{ID: 900, FounderCellID: 1, FoundedTick: 2}, {ID: 901, ParentID: 900, FounderCellID: 2, Generation: 1, FoundedTick: 3}}
	w.chunks["8:-4"] = true
	path := filepath.Join(t.TempDir(), "v06.json")
	if e := w.Save(path); e != nil {
		t.Fatal(e)
	}
	loaded, e := Load(path)
	if e != nil {
		t.Fatal(e)
	}
	if loaded.Cells[0].OrganismID != 900 || loaded.Cells[0].Genome.PigmentShift != 24 || loaded.Cells[0].LineageID != 901 || len(loaded.Lineages) != 2 || loaded.Lineages[1].ParentID != 900 || !loaded.chunks["8:-4"] {
		t.Fatal("v0.6 state was not preserved")
	}
}
func TestVirusParticlesAreSeparateFromCellPopulation(t *testing.T) {
	w := smallWorld(t)
	w.Viruses = []Virus{{ID: 1, X: 0, Y: 0, HostID: 999, Energy: .01}}
	before := len(w.Cells)
	w.infect()
	if len(w.Cells) != before {
		t.Fatal("virus particle incorrectly counted as a cell")
	}
	if len(w.Viruses) != 0 {
		t.Fatal("expired virus should disappear")
	}
}

func TestBondsPersistAndDefineOrganisms(t *testing.T) {
	w := smallWorld(t)
	a, b := &w.Cells[0], &w.Cells[1]
	a.X, a.Y = 100, 100
	b.X, b.Y = 115, 100
	a.Genome.Adhesion = 1
	b.Genome.Adhesion = 1
	w.formOrganisms()
	if len(w.Bonds) != 1 || a.OrganismID != b.OrganismID {
		t.Fatalf("expected a persistent graph bond: %#v", w.Bonds)
	}
	id := a.OrganismID
	for i := 0; i < 4; i++ {
		w.Step()
	}
	if len(w.Bonds) != 1 || w.Cells[0].OrganismID != id || w.Cells[1].OrganismID != id {
		t.Fatal("bond or organism identity did not persist")
	}
}

func TestDivisionAddsConnectedDaughter(t *testing.T) {
	w := smallWorld(t)
	w.Config.MutationRate = 0
	w.Cells[0].Energy = 300
	w.Cells[0].Genome.Adhesion = 1
	w.Cells[0].Genome.Brain = brain.Network{Edges: []brain.Edge{{From: 8, To: brain.OutputNode(brain.Reproduce), Weight: 4}}}
	parentID := w.Cells[0].ID
	w.Step()
	var child *Cell
	for i := range w.Cells {
		if w.Cells[i].ParentID == parentID {
			child = &w.Cells[i]
			break
		}
	}
	if child == nil {
		t.Fatal("expected a daughter cell")
	}
	found := false
	for _, b := range w.Bonds {
		if (b.A == parentID && b.B == child.ID) || (b.B == parentID && b.A == child.ID) {
			found = true
		}
	}
	if !found {
		t.Fatal("daughter was not connected to parent")
	}
}

func TestCellDeathFragmentsGraphInsteadOfKillingAll(t *testing.T) {
	w := smallWorld(t)
	for i := 0; i < 3; i++ {
		w.Cells[i%len(w.Cells)].X = float64(100 + i*14)
	}
	// Add a third living cell using an inherited genome, then make a three-cell chain.
	c := w.newCell(w.Cells[0].ID, w.Cells[0].Genome)
	c.X = 128
	c.Y = 100
	w.Cells = append(w.Cells, c)
	w.Bonds = []Bond{{A: w.Cells[0].ID, B: w.Cells[1].ID, Integrity: 1, RestLength: 14}, {A: w.Cells[1].ID, B: w.Cells[2].ID, Integrity: 1, RestLength: 14}}
	w.rebuildOrganisms()
	middle := w.Cells[1].ID
	kept := w.Cells[:0]
	for _, v := range w.Cells {
		if v.ID != middle {
			kept = append(kept, v)
		}
	}
	w.Cells = kept
	w.rebuildOrganisms()
	if len(w.Organisms) != 2 || len(w.Bonds) != 0 {
		t.Fatalf("middle-cell death should fragment the graph: orgs=%d bonds=%d", len(w.Organisms), len(w.Bonds))
	}
}

func TestSharedEnergyAndVelocityCoordinateCells(t *testing.T) {
	w := smallWorld(t)
	a, b := &w.Cells[0], &w.Cells[1]
	a.OrganismID = 77
	b.OrganismID = 77
	a.Energy = 20
	b.Energy = 100
	a.VX = 2
	b.VX = -2
	a.Genome.Specialty = 0
	a.Genome.SpecialtyStrength = 1
	w.shareEnergy()
	if a.Energy <= 20 || b.Energy >= 100 {
		t.Fatal("connected organism failed to share energy")
	}
	if math.Abs(a.VX-b.VX) >= 4 {
		t.Fatal("organism velocities did not coordinate")
	}
}

func TestSharedEnergyConservesTotalEnergy(t *testing.T) {
	w := smallWorld(t)
	a, b := &w.Cells[0], &w.Cells[1]
	a.OrganismID = 77
	b.OrganismID = 77
	a.Energy = 20
	b.Energy = 100
	a.Genome.Sociality = 0
	b.Genome.Sociality = 1
	a.Genome.SpecialtyStrength = 0
	b.Genome.SpecialtyStrength = 1
	before := a.Energy + b.Energy
	w.shareEnergy()
	after := w.Cells[0].Energy + w.Cells[1].Energy
	if math.Abs(before-after) > 1e-10 {
		t.Fatalf("energy sharing created/lost energy: before=%f after=%f", before, after)
	}
}

func TestPreyAndThreatSignalsArePerceivedWithoutAutomatingMovement(t *testing.T) {
	w := smallWorld(t)
	p, q := &w.Cells[0], &w.Cells[1]
	p.X, p.Y = 0, 0
	q.X, q.Y = 60, 0
	p.Genome.Predation = .9
	p.Genome.Speed = 1.5
	q.Genome.BodySize = 4
	p.Genome.BodySize = 12
	g := w.buildGrid(128)
	hx, hy, h := w.huntVector(p, g)
	if h == 0 || hx <= 0 || math.Abs(hy) > .01 {
		t.Fatal("predator did not orient toward prey")
	}
	tx, _, threat := w.threatVector(*q, g)
	if threat == 0 || tx >= 0 {
		t.Fatal("prey did not perceive predator direction")
	}
}

func TestPredatorCapturesAndFeedsOnPrey(t *testing.T) {
	w := smallWorld(t)
	p, q := &w.Cells[0], &w.Cells[1]
	p.X, p.Y = 100, 100
	q.X, q.Y = 110, 100
	p.Genome.Predation = .9
	p.LastOutputs[brain.Interact] = .9
	p.Genome.BodySize = 15
	q.Genome.BodySize = 4
	q.Genome.Camouflage = 0
	q.Genome.Defense = 0
	q.Energy = 40
	before := p.Energy
	w.predation()
	if len(w.Cells) != 1 || w.Cells[0].Energy <= before || w.Stats.Predations != 1 {
		t.Fatal("predator failed to capture and consume nearby prey")
	}
}

func TestCellularParasiteDrainsDistinctHost(t *testing.T) {
	w := smallWorld(t)
	p, h := &w.Cells[0], &w.Cells[1]
	p.X, p.Y = 100, 100
	h.X, h.Y = 104, 100
	p.Genome.Parasitism = .9
	h.Genome.Defense = 0
	p.Energy = 30
	h.Energy = 100
	w.parasitism()
	if h.Energy >= 100 || p.Energy <= 30 {
		t.Fatal("cellular parasite did not drain a host")
	}
}

func TestResourcesAreConsumedAndRegenerated(t *testing.T) {
	w := smallWorld(t)
	w.Config.ResourceRegeneration = 0
	w.Cells[0].X, w.Cells[0].Y = 500, 500
	w.Patches = []Patch{{X: 500, Y: 500, Energy: 2, Capacity: 10, Kind: "nutriente"}}
	w.Cells[0].Genome.Brain = brain.Network{Edges: []brain.Edge{{From: 2, To: brain.OutputNode(3), Weight: 4}}}
	w.Step()
	if w.Patches[0].Energy >= 2 {
		t.Fatal("nearby nutrient was not consumed")
	}
	w.Cells[0].X = 9000
	w.Cells[0].Y = 9000
	w.Config.ResourceRegeneration = 4
	before := w.Patches[0].Energy
	w.Step()
	if w.Patches[0].Energy <= before {
		t.Fatal("resource did not regenerate")
	}
}

func TestVirusMovesAndTransmitsInfection(t *testing.T) {
	w := smallWorld(t)
	w.Cells = w.Cells[:1]
	w.Cells[0].X, w.Cells[0].Y = 0, 0
	w.Viruses = []Virus{{ID: 4, X: 0, Y: 0, HostID: w.Cells[0].ID, Energy: 1, Spread: 1}}
	w.infect()
	if len(w.Viruses) != 1 || (w.Viruses[0].X == 0 && w.Viruses[0].Y == 0) {
		t.Fatal("virus particle did not disperse")
	}
	target := w.newCell(0, Genome{})
	target.X, target.Y = 1, 0
	target.Genome.Defense = 0
	w.Cells = append(w.Cells, target)
	w.Viruses = []Virus{{ID: 5, X: 0, Y: 0, HostID: w.Cells[0].ID, Energy: 1, Spread: .1}}
	w.infect()
	if w.Cells[1].Infection == 0 {
		t.Fatal("virus did not infect a nearby compatible host")
	}
}

func TestSaveLoadPreservesBondGraphAndMutationHistory(t *testing.T) {
	w := smallWorld(t)
	w.Cells[0].LineageID = 11
	w.Cells[1].LineageID = 12
	w.Bonds = []Bond{{A: w.Cells[0].ID, B: w.Cells[1].ID, Strength: .8, Elasticity: .3, RestLength: 14, Maintenance: .01, Integrity: .91}}
	w.Mutations = []Mutation{{LineageID: 12, ParentID: 11, Tick: 7, Changes: []string{"adesão"}, Ancestor: w.Cells[0].Genome, Descendant: w.Cells[1].Genome}}
	w.rebuildOrganisms()
	path := filepath.Join(t.TempDir(), "graph.json")
	if err := w.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Bonds) != 1 || len(loaded.Organisms) != 1 || len(loaded.Mutations) != 1 || loaded.Mutations[0].ParentID != 11 {
		t.Fatal("save/load lost multicellular evolutionary state")
	}
}

func TestLegacyV3SaveRemainsLoadable(t *testing.T) {
	w := smallWorld(t)
	snapshot := Snapshot{Version: 3, Config: w.Config, Cells: w.Cells, Patches: w.Patches, NextID: w.nextID, NextOrganismID: w.nextOrganismID, NextVirusID: w.nextVirusID}
	data, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "v3.json")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Cells) != len(w.Cells) || len(loaded.Organisms) == 0 {
		t.Fatal("legacy v3 cells not reconstructed")
	}
}

func TestLegacyV1V2AndV3SaveVersionsLoad(t *testing.T) {
	w := smallWorld(t)
	for version := 1; version <= 3; version++ {
		snapshot := Snapshot{Version: version, Config: w.Config, Stats: w.Stats, NextID: w.nextID, NextOrganismID: w.nextOrganismID, NextVirusID: w.nextVirusID, Cells: w.Cells, Patches: w.Patches, Viruses: w.Viruses}
		if version >= 3 {
			snapshot.Lineages = w.Lineages
		}
		data, err := json.Marshal(snapshot)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "legacy.json")
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		loaded, err := Load(path)
		if err != nil {
			t.Fatalf("v%d load: %v", version, err)
		}
		if len(loaded.Cells) != len(w.Cells) || len(loaded.Organisms) == 0 {
			t.Fatalf("v%d did not rebuild organisms", version)
		}
	}
}

func BenchmarkStepPopulation100(b *testing.B)   { benchmarkStepPopulation(b, 100) }
func BenchmarkStepPopulation500(b *testing.B)   { benchmarkStepPopulation(b, 500) }
func BenchmarkStepPopulation1000(b *testing.B)  { benchmarkStepPopulation(b, 1000) }
func BenchmarkStepPopulation1500(b *testing.B)  { benchmarkStepPopulation(b, 1500) }
func BenchmarkStepPopulation5000(b *testing.B)  { benchmarkStepPopulation(b, 5000) }
func BenchmarkStepPopulation10000(b *testing.B) { benchmarkStepPopulation(b, 10000) }
func benchmarkStepPopulation(b *testing.B, n int) {
	c := DefaultConfig()
	c.InitialPopulation = n
	c.MaxPopulation = n
	c.ResourcePatches = 220
	c.Seed = 20261222
	w, err := New(c)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.Step()
	}
}
