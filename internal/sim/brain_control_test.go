package sim

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"vida-artificial/internal/brain"
)

func controlledWorld(t *testing.T) *World {
	t.Helper()
	c := DefaultConfig()
	c.InitialPopulation = 1
	c.MaxPopulation = 4
	c.ResourcePatches = 1
	c.Seed = 81
	c.MutationRate = 0
	w, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	w.Patches = []Patch{{X: w.Cells[0].X + 8, Y: w.Cells[0].Y, Energy: 100, Capacity: 100, Kind: "nutriente"}}
	return w
}

func TestRealFoodSensorDrivesNeuralFeeding(t *testing.T) {
	w := controlledWorld(t)
	c := &w.Cells[0]
	fx, _, signal := w.foodVector(c.X, c.Y, map[uint64][]int{spatialKey(w.Patches[0].X, w.Patches[0].Y, 128): {0}}, c.Genome.SensoryRange)
	if fx == 0 || signal == 0 {
		t.Fatal("sensor fixture has no detectable food")
	}
	c.Genome.Brain = brain.Network{Edges: []brain.Edge{{From: 2, To: brain.OutputNode(3), Weight: 4}}}
	energyBefore, foodBefore := c.Energy, w.Patches[0].Energy
	w.Step()
	if w.Patches[0].Energy >= foodBefore || w.Cells[0].Energy <= energyBefore {
		t.Fatalf("neural feeding did not consume and transfer energy: cell %.2f→%.2f patch %.2f→%.2f", energyBefore, w.Cells[0].Energy, foodBefore, w.Patches[0].Energy)
	}
}

func TestNeuralReproductionGateAndBrainInheritance(t *testing.T) {
	w := controlledWorld(t)
	p := &w.Cells[0]
	p.Energy = 300
	p.Genome.Brain = brain.Network{Neurons: []uint8{brain.FirstHidden}, Edges: []brain.Edge{{From: 8, To: brain.FirstHidden, Weight: 2}, {From: brain.FirstHidden, To: brain.OutputNode(brain.Reproduce), Weight: 2}}}
	w.Step()
	if w.Stats.Births != 1 || len(w.Cells) != 2 {
		t.Fatalf("neural reproduction gate did not produce a child: births=%d population=%d", w.Stats.Births, len(w.Cells))
	}
	var child Cell
	for _, c := range w.Cells {
		if c.ParentID == p.ID {
			child = c
			break
		}
	}
	if child.ParentID != p.ID || len(child.Genome.Brain.Neurons) != 1 || child.Genome.Brain.Neurons[0] != brain.FirstHidden {
		t.Fatalf("child did not inherit neural topology: %#v", child.Genome.Brain)
	}
	if child.Genome.BodyLength != p.Genome.BodyLength || child.Genome.DigestiveEfficiency != p.Genome.DigestiveEfficiency || child.Genome.SensoryRange != p.Genome.SensoryRange {
		t.Fatal("asexual offspring did not inherit functional phenotype genes")
	}
	if child.Generation != p.Generation+1 || child.ParentID != p.ID {
		t.Fatal("offspring ancestry/generation is inconsistent")
	}
	parentEnergy := 0.0
	for _, c := range w.Cells {
		if c.ID == p.ID {
			parentEnergy = c.Energy
		}
	}
	if parentEnergy+child.Energy >= 300 {
		t.Fatal("reproduction did not transfer energy at a real parent cost")
	}
}

func TestBrainStateSaveLoadAndContinue(t *testing.T) {
	w := controlledWorld(t)
	c := &w.Cells[0]
	c.Genome.Brain = brain.Network{Neurons: []uint8{brain.FirstHidden}, Edges: []brain.Edge{{From: 0, To: brain.FirstHidden, Weight: 1}, {From: brain.FirstHidden, To: brain.FirstHidden, Weight: .5}, {From: brain.FirstHidden, To: brain.OutputNode(0), Weight: 1}}}
	var input [brain.Inputs]float64
	input[0] = 1
	_, c.BrainState = c.Genome.Brain.Step(input, nil)
	path := filepath.Join(t.TempDir(), "v7.json")
	if err := w.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Cells[0].BrainState) != len(c.BrainState) || loaded.Cells[0].BrainState[0] != c.BrainState[0] {
		t.Fatal("individual neural state was not restored")
	}
	before := loaded.Cells[0].BrainState[0]
	loaded.Step()
	if loaded.Stats.Tick != 1 || loaded.Cells[0].BrainState[0] == before {
		t.Fatal("loaded neural state did not continue evolving")
	}
}

func TestNeuralRotationAndAccelerationChangeMotion(t *testing.T) {
	left, right := controlledWorld(t), controlledWorld(t)
	for _, w := range []*World{left, right} {
		w.Patches = nil
		w.Cells[0].VX = 0
		w.Cells[0].VY = 0
	}
	left.Cells[0].Genome.Brain = brain.Network{Edges: []brain.Edge{{From: 8, To: brain.OutputNode(brain.Rotate), Weight: 3}, {From: 8, To: brain.OutputNode(brain.Accelerate), Weight: 3}}}
	right.Cells[0].Genome.Brain = brain.Network{Edges: []brain.Edge{{From: 8, To: brain.OutputNode(brain.Rotate), Weight: -3}, {From: 8, To: brain.OutputNode(brain.Accelerate), Weight: -3}}}
	left.Step()
	right.Step()
	if left.Cells[0].Orientation <= right.Cells[0].Orientation || left.Cells[0].VX <= right.Cells[0].VX {
		t.Fatalf("neural actions did not create distinct movement: left=(%.3f,%.3f) right=(%.3f,%.3f)", left.Cells[0].Orientation, left.Cells[0].VX, right.Cells[0].Orientation, right.Cells[0].VX)
	}
}

func TestNeuralFoodBearingTurnsCreatureTowardResource(t *testing.T) {
	w := controlledWorld(t)
	c := &w.Cells[0]
	c.X, c.Y, c.Orientation, c.VX, c.VY = 500, 500, 0, 0, 0
	c.Genome.Brain = brain.Network{Edges: []brain.Edge{
		{From: 1, To: brain.OutputNode(brain.Rotate), Weight: 3},
		{From: 8, To: brain.OutputNode(brain.Accelerate), Weight: 3},
	}}
	w.Patches = []Patch{{X: 500, Y: 650, Energy: 100, Capacity: 100, Kind: "nutriente"}}
	w.Step()
	if w.Cells[0].VY <= 0 || w.Stats.FoodMovementAlignmentTotal <= 0 || w.Stats.FoodMovementSamples == 0 {
		t.Fatalf("neural bearing did not steer toward food: velocity=(%.3f, %.3f) stats=%+v", w.Cells[0].VX, w.Cells[0].VY, w.Stats)
	}
}

func TestPreV9SavesMigrateNeuralGenomeAndPhenotype(t *testing.T) {
	w := controlledWorld(t)
	c := &w.Cells[0]
	c.Genome = Genome{Connections: []Connection{{From: 1, To: 2, Weight: .75}}, Lifespan: 500, Speed: 1, Efficiency: 1, BodySize: 7, Diet: [5]float64{1, 1, 1, 1, 1}}
	for _, version := range []int{4, 5, 6, 7, 8} {
		s := Snapshot{Version: version, Config: w.Config, Stats: w.Stats, NextID: w.nextID, NextOrganismID: w.nextOrganismID, NextVirusID: w.nextVirusID, Cells: w.Cells, Patches: w.Patches, Lineages: w.Lineages}
		wantLength, wantDigest, wantRange := 1.0, 1.0, 360.0
		if version >= 6 {
			s.Cells[0].Genome.BodyLength = 1.25
			s.Cells[0].Genome.DigestiveEfficiency = .8
			s.Cells[0].Genome.SensoryRange = 777
			wantLength, wantDigest, wantRange = 1.25, .8, 777
		}
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), fmt.Sprintf("v%d.json", version))
		if err = os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
		loaded, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(loaded.Cells[0].Genome.Brain.Edges) != 1 || loaded.Cells[0].Genome.Brain.Edges[0].To != brain.OutputNode(2) || len(loaded.Cells[0].BrainState) != brain.Outputs || loaded.Cells[0].Genome.BodyLength != wantLength || loaded.Cells[0].Genome.DigestiveEfficiency != wantDigest || loaded.Cells[0].Genome.SensoryRange != wantRange {
			t.Fatalf("v%d genome migration failed: %#v state=%v", version, loaded.Cells[0].Genome.Brain, loaded.Cells[0].BrainState)
		}
	}
}

func TestStepStoresRealSensorsOutputsAndUsesNewCreatureSensors(t *testing.T) {
	w := controlledWorld(t)
	w.Cells[0].X, w.Cells[0].Y, w.Cells[0].Orientation = 100, 100, 0
	w.Cells[0].Genome.SensoryRange = 500
	w.Cells = append(w.Cells, Cell{ID: 99, OrganismID: 99, X: 160, Y: 120, Genome: normalizeGenome(Genome{}), Energy: 100, Health: 100})
	w.Patches = []Patch{{X: 120, Y: 100, Energy: 100, Capacity: 100, Kind: "nutriente"}}
	bearing, proximity := w.nearestCreatureSensor(&w.Cells[0], 0, 0, w.buildGrid(128), 500)
	if bearing == 0 || proximity <= 0 {
		t.Fatalf("nearby creature sensor failed: bearing=%v proximity=%v", bearing, proximity)
	}
	w.Cells[0].Genome.Brain = brain.Network{Edges: []brain.Edge{{From: brain.SensorNodeIDs[brain.Inputs-3], To: brain.OutputNode(brain.Rotate), Weight: 2}}}
	w.Step()
	c := w.Cells[0]
	if c.LastSensors[2] <= 0 || c.LastSensors[3] <= 0 || c.LastSensors[14] == 0 || c.LastSensors[15] == 0 || c.LastSensors[16] == 0 || c.LastSensors[17] == 0 || c.LastSensors[19] != .5 {
		t.Fatalf("real environment was not reflected in saved sensors: %v", c.LastSensors)
	}
	if c.LastOutputs[brain.Rotate] == 0 || c.Orientation == 0 {
		t.Fatalf("neural output did not control rotation: out=%v angle=%v", c.LastOutputs, c.Orientation)
	}
}

func TestV9EmptyBrainDoesNotResurrectLegacyConnections(t *testing.T) {
	w := controlledWorld(t)
	w.Cells[0].Genome.Connections = []Connection{{From: 8, To: 2, Weight: 3}}
	w.Cells[0].Genome.Brain = brain.Network{}
	w.Cells[0].BrainState = make([]float64, brain.Outputs)

	snapshot := Snapshot{
		Version: 9, Config: w.Config, Stats: w.Stats,
		NextID: w.nextID, NextOrganismID: w.nextOrganismID,
		NextVirusID: w.nextVirusID, Cells: w.Cells, Patches: w.Patches,
		Lineages: w.Lineages, Bonds: w.Bonds, Organisms: w.Organisms,
		Mutations: w.Mutations, RandomState: w.random.state, History: w.History,
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "v9-empty-brain.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(loaded.Cells[0].Genome.Brain.Edges); got != 0 {
		t.Fatalf("v9 empty neural graph was rebuilt from legacy connections: %d edges", got)
	}

	mutated := loaded.mutate(loaded.Cells[0].Genome)
	if len(mutated.Brain.Edges) != 0 {
		t.Fatalf("mutation resurrected legacy neural edges: %d", len(mutated.Brain.Edges))
	}
	offspringGenome := loaded.Cells[0].Genome
	offspringGenome.Connections = nil
	child := loaded.newCell(loaded.Cells[0].ID, offspringGenome)
	if len(child.Genome.Brain.Edges) != 0 || len(child.Genome.Connections) != 0 {
		t.Fatalf("offspring creation replaced an intentionally empty inherited genome: %#v", child.Genome)
	}

	loaded.Step()
	if got := loaded.Cells[0].LastOutputs[2]; got != 0 {
		t.Fatalf("legacy connections still affected live neural actions: brake output=%v", got)
	}
}

func TestNeuralDiagnosticsSurviveSaveLoad(t *testing.T) {
	w := controlledWorld(t)
	c := &w.Cells[0]
	c.Genome.Brain = brain.Network{Edges: []brain.Edge{{From: 2, To: brain.OutputNode(brain.Feed), Weight: 4}}}
	w.Step()
	path := filepath.Join(t.TempDir(), "v10.json")
	if err := w.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Cells[0].LastSensors != w.Cells[0].LastSensors || loaded.Cells[0].LastOutputs != w.Cells[0].LastOutputs || !reflect.DeepEqual(loaded.Cells[0].BrainState, w.Cells[0].BrainState) {
		t.Fatal("neural runtime diagnostics/state did not survive save")
	}
}

func TestV9SaveMigratesToV10BrainRuntimeDefaults(t *testing.T) {
	w := controlledWorld(t)
	w.Cells[0].Genome.Brain = brain.Network{Neurons: []uint8{brain.FirstHidden}, Edges: []brain.Edge{{From: 64, To: brain.FirstHidden, Weight: .7}, {From: brain.FirstHidden, To: brain.OutputNode(brain.Rotate), Weight: -.4}}}
	path := filepath.Join(t.TempDir(), "legacy-v8.json")
	if err := w.Save(path); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var snap Snapshot
	if err = json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	snap.Version = 9
	snap.Cells[0].LastSensors = [brain.Inputs]float64{}
	snap.Cells[0].LastOutputs = [brain.Outputs]float64{}
	snap.Cells[0].BrainState = []float64{.3, 0, 0, 0, 0, .75}
	snap.Cells[0].Genome.Brain.Activations = nil
	raw, err = json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Cells[0].Genome.Brain.Edges) != 2 || len(loaded.Cells[0].BrainState) != brain.Outputs+1 || loaded.Cells[0].BrainState[0] != .3 || loaded.Cells[0].BrainState[brain.Outputs] != .75 {
		t.Fatal("v8 brain graph/runtime was not migrated")
	}
	if out := loaded.Cells[0].Genome.Brain.Run([brain.Inputs]float64{}); out[brain.Rotate] != 0 {
		t.Fatal("legacy default network output should remain deterministic")
	}
}

func TestThreatResponseIsNeuralMovementNotAutomaticEscape(t *testing.T) {
	w := smallWorld(t)
	prey, predator := &w.Cells[0], &w.Cells[1]
	prey.X, prey.Y, prey.Orientation = 100, 100, 0
	predator.X, predator.Y = 160, 100
	predator.Genome.Predation = .9
	predator.Genome.BodySize = 12
	prey.Genome.BodySize = 7
	prey.Genome.SensoryRange = 300
	prey.Genome.Brain = brain.Network{Edges: []brain.Edge{{From: 5, To: brain.OutputNode(brain.Rotate), Weight: 3}}}
	w.Step()
	observed := &w.Cells[0]
	if observed.LastSensors[7] <= 0 || observed.LastOutputs[brain.Rotate] >= 0 || observed.Orientation >= 0 {
		t.Fatalf("threat did not produce neural movement response: sensors=%v outputs=%v angle=%v", observed.LastSensors, observed.LastOutputs, observed.Orientation)
	}
}

func TestPredationRequiresAndRespondsToNeuralInteractionOutput(t *testing.T) {
	w := smallWorld(t)
	p, q := &w.Cells[0], &w.Cells[1]
	p.X, p.Y, q.X, q.Y = 100, 100, 110, 100
	p.Genome.Predation, p.Genome.BodySize = .9, 15
	q.Genome.BodySize, q.Genome.Camouflage, q.Genome.Defense, q.Energy = 4, 0, 0, 40
	w.predation()
	if len(w.Cells) != 2 {
		t.Fatal("predation occurred without a neural interaction attempt")
	}
	w.Cells[0].LastOutputs[brain.Interact] = .99
	before := w.Cells[0].Energy
	w.predation()
	if len(w.Cells) != 1 || w.Cells[0].Energy <= before || w.Stats.InteractionSuccesses != 1 || w.Cells[0].LastActionResults[brain.Interact] != 1 {
		t.Fatal("neural interaction did not affect physical predation resolution")
	}
}

func TestResourceSensorsUseOnlyPatchesInsideSensoryRange(t *testing.T) {
	w := controlledWorld(t)
	w.Patches = []Patch{{X: 110, Y: 100, Energy: 80, Capacity: 100, Kind: "nutriente"}, {X: 500, Y: 100, Energy: 1000, Capacity: 1000, Kind: "nutriente"}}
	grid := map[uint64][]int{spatialKey(110, 100, 128): {0}, spatialKey(500, 100, 128): {1}}
	bx, by, food, distance, density := w.resourceSensors(100, 100, grid, 200)
	if bx <= 0 || by != 0 || food <= 0 || distance <= .9 || density <= 0 || density >= 1 {
		t.Fatalf("local resource sensors are invalid or included distant resources: %v %v %v %v %v", bx, by, food, distance, density)
	}
}

func TestNeuralActionStateAndResultsPersistInV10(t *testing.T) {
	w := controlledWorld(t)
	w.Cells[0].Genome.Brain = brain.Network{Edges: []brain.Edge{{From: 8, To: brain.OutputNode(brain.Interact), Weight: 3}}}
	w.Cells[0].LastActionResults[brain.Interact] = .4
	path := filepath.Join(t.TempDir(), "v10.json")
	if err := w.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Cells[0].LastActionResults[brain.Interact] != .4 || loaded.Cells[0].Genome.Brain.Edges[0].To != brain.OutputNode(brain.Interact) || len(loaded.Cells[0].BrainState) != brain.Outputs {
		t.Fatal("new neural action/runtime did not persist in v10")
	}
}

func TestNetworkOutputTriggersNeuralInteractionThroughWorldStep(t *testing.T) {
	w := smallWorld(t)
	predator, prey := &w.Cells[0], &w.Cells[1]
	predator.X, predator.Y, prey.X, prey.Y = 100, 100, 110, 100
	predator.Genome.Predation, predator.Genome.BodySize, predator.Energy = .9, 15, 300
	prey.Genome.BodySize, prey.Genome.Camouflage, prey.Genome.Defense = 4, 0, 0
	predator.Genome.Brain = brain.Network{Edges: []brain.Edge{{From: 8, To: brain.OutputNode(brain.Interact), Weight: 4}}}
	w.Step()
	if len(w.Cells) != 1 || w.Stats.InteractionAttempts == 0 || w.Stats.InteractionSuccesses != 1 || w.Cells[0].LastOutputs[brain.Interact] <= 0 || w.Cells[0].LastActionResults[brain.Interact] != 1 {
		t.Fatalf("neural interaction output had no physical consequence: population=%d stats=%+v", len(w.Cells), w.Stats)
	}
}

func TestCreatureSensorsRespectGeneticRangeAndExposeObservedDifferences(t *testing.T) {
	w := smallWorld(t)
	w.Cells[0].X, w.Cells[0].Y, w.Cells[0].Genome.SensoryRange = 100, 100, 100
	w.Cells[1].X, w.Cells[1].Y, w.Cells[1].Genome.BodySize, w.Cells[1].VX = 150, 100, w.Cells[0].Genome.BodySize*2, 1
	w.Cells[0].VX = .2
	g := w.buildGrid(128)
	neighbor, bearing, proximity, _, _, _, sizeDiff, speedDiff, _ := w.observeCreatures(&w.Cells[0], 0, 0, g, 100)
	if neighbor <= 0 || bearing != 0 || math.Abs(proximity-.5) > 1e-9 || sizeDiff < .99 || speedDiff <= 0 {
		t.Fatalf("nearby physical differences were not sensed: %v %v %v %v %v", neighbor, bearing, proximity, sizeDiff, speedDiff)
	}
	w.Cells[1].X = 201
	g = w.buildGrid(128)
	neighbor, bearing, proximity, _, _, _, sizeDiff, speedDiff, _ = w.observeCreatures(&w.Cells[0], 0, 0, g, 100)
	if neighbor != 0 || bearing != 0 || proximity != 0 || sizeDiff != 0 || speedDiff != 0 {
		t.Fatalf("creature outside genetic range leaked into sensors: %v %v %v %v %v", neighbor, bearing, proximity, sizeDiff, speedDiff)
	}
}
