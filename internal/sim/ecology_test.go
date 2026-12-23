package sim

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"vida-artificial/internal/brain"
)

func sameSeedConfig() Config {
	c := DefaultConfig()
	c.InitialPopulation = 24
	c.MaxPopulation = 80
	c.ResourcePatches = 18
	c.Seed = 90125
	return c
}

func TestSameSeedReproducesEcologicalTrajectory(t *testing.T) {
	a, err := New(sameSeedConfig())
	if err != nil {
		t.Fatal(err)
	}
	b, err := New(sameSeedConfig())
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 35; i++ {
		a.Step()
		b.Step()
	}
	if !reflect.DeepEqual(a.Cells, b.Cells) || !reflect.DeepEqual(a.Patches, b.Patches) || !reflect.DeepEqual(a.Stats, b.Stats) || !reflect.DeepEqual(a.Lineages, b.Lineages) || !reflect.DeepEqual(a.Mutations, b.Mutations) || a.random.state != b.random.state {
		t.Fatal("same seed produced different ecological states")
	}
}

func TestZeroSeedIsReplacedByRecordedEffectiveSeed(t *testing.T) {
	c := sameSeedConfig()
	c.Seed = 0
	w, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	if w.Config.Seed == 0 {
		t.Fatal("effective random seed was not recorded")
	}
	path := filepath.Join(t.TempDir(), "seed.json")
	if err = w.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Config.Seed != w.Config.Seed {
		t.Fatal("effective seed did not survive save/load")
	}
}

func TestSaveLoadRestoresRandomStreamAndContinuesExactly(t *testing.T) {
	a, err := New(sameSeedConfig())
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 17; i++ {
		a.Step()
	}
	path := filepath.Join(t.TempDir(), "experiment-v7.json")
	if err = a.Save(path); err != nil {
		t.Fatal(err)
	}
	b, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if b.Config.Seed != a.Config.Seed || b.random.state != a.random.state || !reflect.DeepEqual(b.History, a.History) {
		t.Fatal("save lost seed, RNG state or statistics history")
	}
	a.Step()
	b.Step()
	if !reflect.DeepEqual(a.Cells, b.Cells) || !reflect.DeepEqual(a.Patches, b.Patches) || !reflect.DeepEqual(a.Stats, b.Stats) || !reflect.DeepEqual(a.Lineages, b.Lineages) || !reflect.DeepEqual(a.Mutations, b.Mutations) || a.random.state != b.random.state {
		t.Fatal("loaded experiment did not continue reproducibly")
	}
}

func TestDiversityGeneBinsLineageAndHistoryAreMeasured(t *testing.T) {
	w, err := New(sameSeedConfig())
	if err != nil {
		t.Fatal(err)
	}
	base := w.Cells[0].Genome
	base.Brain = Genome{}.Brain
	for i := range w.Cells {
		w.Cells[i].Genome = base
	}
	w.updateStats()
	if w.Stats.GeneticDiversity != 0 || w.Stats.NeuralDiversity != 0 {
		t.Fatalf("identical genomes/networks should have zero diversity: %+v", w.Stats)
	}
	for i := range w.Cells {
		w.Cells[i].Genome.BodySize = 4 + float64(i)
		w.Cells[i].Genome.Speed = .2 + float64(i)*.08
		w.Cells[i].Genome.Resistance = float64(i) / float64(len(w.Cells)-1)
		w.Cells[i].Genome.Brain.Edges = []brain.Edge{{From: 0, To: brain.OutputNode(0), Weight: float64(i)}}
	}
	w.Stats.Tick = 10
	w.Stats.Births = 24
	w.Stats.Deaths = 3
	w.updateStats()
	if w.Stats.GeneticDiversity <= 0 || w.Stats.NeuralDiversity <= 0 || w.Stats.DominantLineagePopulation < 1 || w.Stats.SurvivalRate <= 0 || w.Stats.DescendantsPerCreature != 1 || len(w.History) < 2 {
		t.Fatalf("population metrics/history missing: %+v history=%d", w.Stats, len(w.History))
	}
	var bodyBins, speedBins, resistanceBins uint64
	for i := 0; i < 8; i++ {
		bodyBins += w.Stats.BodySizeBins[i]
		speedBins += w.Stats.SpeedBins[i]
		resistanceBins += w.Stats.ResistanceBins[i]
	}
	if bodyBins != 24 || speedBins != 24 || resistanceBins != 24 {
		t.Fatal("gene distribution bins do not cover population")
	}
}

func TestEnergyExhaustionCausesDeathAndUpdatesStatistics(t *testing.T) {
	c := DefaultConfig()
	c.InitialPopulation = 1
	c.MaxPopulation = 2
	c.ResourcePatches = 1
	c.Seed = 77
	c.ResourceRegeneration = 0
	w, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	w.Cells[0].Energy = .001
	w.Cells[0].Genome.Brain = brain.Network{}
	w.Cells[0].Genome.Connections = nil
	w.Patches = nil
	cx, cy := int(math.Floor(w.Cells[0].X/float64(w.Config.ChunkSize))), int(math.Floor(w.Cells[0].Y/float64(w.Config.ChunkSize)))
	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			w.chunks[strconv.Itoa(cx+ox)+":"+strconv.Itoa(cy+oy)] = true
		}
	}
	w.Step()
	w.Step()
	if len(w.Cells) != 0 || w.Stats.Deaths != 1 || w.Stats.EnergyDeaths != 1 || w.Stats.NeverFedDeaths != 1 || w.Stats.NeverDetectedDeaths != 1 || w.Stats.Population != 0 || w.Stats.SurvivalRate != 0 {
		t.Fatalf("energy exhaustion did not remove creature/update stats: population=%d stats=%+v", len(w.Cells), w.Stats)
	}
	path := filepath.Join(t.TempDir(), "extinction.json")
	if err = w.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Cells) != 0 || loaded.Stats.Deaths != 1 || loaded.Stats.Extinctions != 1 || len(loaded.Lineages) != 1 || !loaded.Lineages[0].Extinct {
		t.Fatal("save/load lost mortality or extinct lineage state")
	}
}

func TestFeedingMetricsTrackRealNeuralAction(t *testing.T) {
	c := DefaultConfig()
	c.InitialPopulation = 1
	c.MaxPopulation = 2
	c.ResourcePatches = 1
	c.Seed = 9102
	w, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	w.Patches = []Patch{{X: w.Cells[0].X, Y: w.Cells[0].Y, Energy: 100, Capacity: 100, Kind: "nutriente"}}
	w.Cells[0].Genome.Brain = brain.Network{Edges: []brain.Edge{{From: 8, To: brain.OutputNode(brain.Feed), Weight: 3}}}
	w.Cells[0].Genome.Connections = nil
	w.Step()
	if w.Stats.FoodDetectedCreatureCycles != 1 || w.Stats.FoodContactCreatureCycles != 1 || w.Stats.FeedingAttempts != 1 || w.Stats.SuccessfulFeeds != 1 || !w.Cells[0].HasFed || w.Stats.EnergyObtainedFood <= 0 || w.Patches[0].Energy >= 100 {
		t.Fatalf("real neural feeding not reflected in metrics: stats=%+v patch=%+v", w.Stats, w.Patches[0])
	}
	path := filepath.Join(t.TempDir(), "fed-v8.json")
	if err = w.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Cells[0].HasFed || !loaded.Cells[0].HasDetectedFood || loaded.Stats.SuccessfulFeeds != 1 || loaded.Stats.FirstFoodDetectionCount != 1 || loaded.Stats.EnergyObtainedFood != w.Stats.EnergyObtainedFood {
		t.Fatal("save v8 lost first meal or feeding metrics")
	}
}

func TestCreaturesCompeteForFinitePatchEnergy(t *testing.T) {
	c := DefaultConfig()
	c.InitialPopulation = 2
	c.MaxPopulation = 2
	c.ResourcePatches = 1
	c.MaxActivePatches = 1
	c.ResourceRegeneration = 0
	c.Seed = 9103
	w, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	w.Patches = []Patch{{X: 500, Y: 500, Energy: 2, Capacity: 2, Kind: "nutriente"}}
	for i := range w.Cells {
		w.Cells[i].X = 500
		w.Cells[i].Y = 500
		w.Cells[i].Genome.Brain = brain.Network{Edges: []brain.Edge{{From: 8, To: brain.OutputNode(brain.Feed), Weight: 3}}}
		w.Cells[i].Genome.Connections = nil
	}
	w.Step()
	if w.Patches[0].Energy < 0 || w.Stats.FoodEnergyRemoved > 2.000001 || w.Stats.SuccessfulFeeds < 1 {
		t.Fatalf("patch energy was not contested/finite: patch=%+v stats=%+v", w.Patches[0], w.Stats)
	}
}

func TestSpatialAndTemporalResourceControls(t *testing.T) {
	c := DefaultConfig()
	c.InitialPopulation = 1
	c.MaxPopulation = 1
	c.ResourcePatches = 160
	c.ResourceClusterStrength = 1
	c.Seed = 404
	w, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	near := 0
	for _, p := range w.Patches {
		for _, center := range [][2]float64{{.25, .25}, {.75, .25}, {.25, .75}, {.75, .75}} {
			dx := p.X - center[0]*float64(c.WorldWidth)
			dy := p.Y - center[1]*float64(c.WorldHeight)
			if math.Hypot(dx, dy) < 100 {
				near++
				break
			}
		}
	}
	if near < 100 {
		t.Fatalf("cluster control did not concentrate patches: %d/160 near centers", near)
	}
	seasonal := c
	seasonal.ResourceClusterStrength = 0
	seasonal.ResourceSeasonality = 1
	seasonal.ResourceSeasonPeriod = 120
	a, _ := New(seasonal)
	flatCfg := seasonal
	flatCfg.ResourceSeasonality = 0
	b, _ := New(flatCfg)
	for _, world := range []*World{a, b} {
		world.Cells = nil
		world.Stats.Tick = 30
		world.Config.ResourceRegeneration = 2
		world.Step()
	}
	if a.Stats.ResourceEnergy == b.Stats.ResourceEnergy {
		t.Fatal("seasonal regeneration did not change resource energy")
	}
}

func TestV7SaveLoadsWithV8EcologyDefaults(t *testing.T) {
	w, err := New(sameSeedConfig())
	if err != nil {
		t.Fatal(err)
	}
	s := Snapshot{Version: 7, Config: w.Config, Stats: w.Stats, NextID: w.nextID, NextOrganismID: w.nextOrganismID, NextVirusID: w.nextVirusID, Cells: w.Cells, Patches: w.Patches, RandomState: w.random.state, History: w.History}
	s.Config.ResourceSeasonPeriod = 0
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "legacy-v7.json")
	if err = os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Config.ResourceSeasonPeriod != DefaultConfig().ResourceSeasonPeriod || loaded.Config.ResourceClusterStrength != 0 || loaded.Config.ResourceSeasonality != 0 || len(loaded.Cells) != len(w.Cells) {
		t.Fatalf("v7 migration failed: %+v", loaded.Config)
	}
}

func TestEcologyConditionsRemainObservable(t *testing.T) {
	for _, tc := range []struct {
		name                string
		population, patches int
		regen               float64
	}{{"scarce-small", 100, 5, 0}, {"renewing-small", 100, 60, 3.5}, {"scarce-medium", 300, 10, 0}, {"renewing-medium", 300, 120, 3.5}} {
		t.Run(tc.name, func(t *testing.T) {
			c := DefaultConfig()
			c.InitialPopulation = tc.population
			c.MaxPopulation = tc.population * 2
			c.ResourcePatches = tc.patches
			c.MaxActivePatches = tc.patches
			c.ResourceRegeneration = tc.regen
			c.Seed = 20261222
			w, err := New(c)
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 500; i++ {
				w.Step()
			}
			if w.Stats.Population > c.MaxPopulation || w.Stats.Deaths > uint64(tc.population)+w.Stats.Births || w.Stats.Population+int(w.Stats.Deaths) > tc.population+int(w.Stats.Births) {
				t.Fatalf("invalid population accounting: %+v", w.Stats)
			}
			t.Logf("ticks=%d population=%d births=%d deaths=%d mean_energy=%.3f mean_generation=%.2f genetic_diversity=%.4f neural_diversity=%.4f", w.Stats.Tick, w.Stats.Population, w.Stats.Births, w.Stats.Deaths, w.Stats.MeanEnergy, w.Stats.MeanGeneration, w.Stats.GeneticDiversity, w.Stats.NeuralDiversity)
		})
	}
}
