package sim

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
	"vida-artificial/internal/brain"
)

type World struct {
	Config                              Config
	Stats                               Stats
	Cells                               []Cell
	Patches                             []Patch
	Viruses                             []Virus
	nextID, nextOrganismID, nextVirusID uint64
	nextLineageID                       uint64
	Lineages                            []Lineage
	Bonds                               []Bond
	Organisms                           []Organism
	Mutations                           []Mutation
	rng                                 *rand.Rand
	chunks                              map[string]bool
	random                              *simSource
	History                             []Stats
	sense                               []creatureSense
}

type creatureSense struct {
	ID, OrganismID                  uint64
	X, Y, VX, VY                    float64
	BodySize, BodyLength, BodyWidth float64
	Predation, SpecialtyStrength    float64
	Specialty                       uint8
}

func senseOf(c *Cell) creatureSense {
	return creatureSense{ID: c.ID, OrganismID: c.OrganismID, X: c.X, Y: c.Y, VX: c.VX, VY: c.VY, BodySize: c.Genome.BodySize, BodyLength: c.Genome.BodyLength, BodyWidth: c.Genome.BodyWidth, Predation: c.Genome.Predation, Specialty: c.Genome.Specialty, SpecialtyStrength: c.Genome.SpecialtyStrength}
}

func (w *World) sensed(i int) creatureSense {
	if i >= 0 && i < len(w.sense) {
		return w.sense[i]
	}
	return senseOf(&w.Cells[i])
}

func New(c Config) (*World, error) {
	if c.ChunkSize <= 0 {
		c.ChunkSize = 600
	}
	if c.MaxActivePatches <= 0 {
		c.MaxActivePatches = 12000
	}
	if e := c.Validate(); e != nil {
		return nil, e
	}
	seed := c.Seed
	if seed == 0 {
		seed = time.Now().UnixNano()
	}
	c.Seed = seed
	source := newSimSource(seed)
	w := &World{Config: c, random: source, rng: rand.New(source), nextID: 1, nextOrganismID: 1, nextVirusID: 1, nextLineageID: 1, chunks: map[string]bool{}}
	for i := 0; i < c.ResourcePatches; i++ {
		x, y := w.resourcePosition()
		w.Patches = append(w.Patches, w.randomPatch(x, y))
	}
	for i := 0; i < c.InitialPopulation; i++ {
		w.Cells = append(w.Cells, w.newCell(0, Genome{}))
	}
	w.rebuildOrganisms()
	w.updateStats()
	return w, nil
}
func (w *World) resourcePosition() (float64, float64) {
	if w.Config.ResourceClusterStrength > 0 && w.rng.Float64() < w.Config.ResourceClusterStrength {
		centers := [][2]float64{{.25, .25}, {.75, .25}, {.25, .75}, {.75, .75}}
		center := centers[w.rng.Intn(len(centers))]
		x := center[0]*float64(w.Config.WorldWidth) + w.rng.NormFloat64()*float64(w.Config.WorldWidth)*.045
		y := center[1]*float64(w.Config.WorldHeight) + w.rng.NormFloat64()*float64(w.Config.WorldHeight)*.045
		return math.Max(0, math.Min(float64(w.Config.WorldWidth), x)), math.Max(0, math.Min(float64(w.Config.WorldHeight), y))
	}
	return w.rng.Float64() * float64(w.Config.WorldWidth), w.rng.Float64() * float64(w.Config.WorldHeight)
}
func (w *World) newGenome() Genome {
	g := Genome{Lifespan: w.Config.InitialLifespan, Speed: .65 + w.rng.Float64()*.7, Efficiency: .8 + w.rng.Float64()*.4, ColorHue: w.rng.Float64() * 360, Sociality: w.rng.Float64() * .7, Formation: uint8(w.rng.Intn(4)), FormationStrength: w.rng.Float64() * .6, BodySize: 5.5 + w.rng.Float64()*3.5, BodyLength: .7 + w.rng.Float64()*.8, BodyWidth: .65 + w.rng.Float64()*.7, Acceleration: .12 + w.rng.Float64()*.5, Resistance: w.rng.Float64() * .7, DigestiveEfficiency: .65 + w.rng.Float64()*.35, SensoryRange: 180 + w.rng.Float64()*420, ReproductiveCapacity: .2 + w.rng.Float64()*.8, Shape: uint8(w.rng.Intn(5)), Adhesion: w.rng.Float64() * .5, Predation: w.rng.Float64() * .12, Defense: w.rng.Float64() * .3, Camouflage: w.rng.Float64() * .3, Decomposition: w.rng.Float64() * .15, PigmentShift: w.rng.Float64() * 12, Specialty: uint8(w.rng.Intn(7)), SpecialtyStrength: w.rng.Float64() * .35}
	for i := range g.Diet {
		g.Diet[i] = .35 + w.rng.Float64()*1.3
	}
	for i := 0; i < w.Config.ConnectionsPerCell; i++ {
		g.Connections = append(g.Connections, Connection{uint8(w.rng.Intn(brain.Inputs)), uint8(w.rng.Intn(brain.Outputs)), w.rng.NormFloat64() * .5})
	}
	for _, e := range g.Connections {
		g.Brain.Edges = append(g.Brain.Edges, brain.Edge{From: brain.SensorNodeIDs[e.From], To: brain.OutputNode(int(e.To)), Weight: e.Weight})
	}
	return g
}
func (w *World) newCell(parent uint64, g Genome) Cell {
	if parent == 0 && len(g.Connections) == 0 && len(g.Brain.Edges) == 0 {
		g = w.newGenome()
	}
	g = normalizeGenome(g)
	id := w.nextID
	w.nextID++
	org := w.nextOrganismID
	w.nextOrganismID++
	lineage := uint64(0)
	var inheritedHistory []MutationEvent
	if parent != 0 {
		for _, p := range w.Cells {
			if p.ID == parent {
				lineage = p.LineageID
				inheritedHistory = append(inheritedHistory, p.MutationHistory...)
				break
			}
		}
	}
	if len(inheritedHistory) > 32 {
		inheritedHistory = append([]MutationEvent(nil), inheritedHistory[len(inheritedHistory)-32:]...)
	}
	if lineage == 0 {
		lineage = w.nextLineageID
		w.nextLineageID++
		w.Lineages = append(w.Lineages, Lineage{ID: lineage, FounderCellID: id, FoundedTick: w.Stats.Tick})
	}
	return Cell{ID: id, ParentID: parent, LineageID: lineage, OrganismID: org, X: w.rng.Float64() * float64(w.Config.WorldWidth), Y: w.rng.Float64() * float64(w.Config.WorldHeight), Energy: w.Config.InitialEnergy, Health: 100, Genome: g, BrainState: make([]float64, len(g.Brain.Neurons)+brain.Outputs), MutationHistory: inheritedHistory, Role: "generalista"}
}
func (w *World) mutate(g Genome) Genome {
	b, _ := json.Marshal(g)
	var n Genome
	_ = json.Unmarshal(b, &n)
	n.Brain, _ = n.Brain.Mutate(w.rng, w.Config.MutationRate)
	mut := func(v, sd, lo, hi float64) float64 {
		if w.rng.Float64() < w.Config.MutationRate {
			return clamp(v+w.rng.NormFloat64()*sd, lo, hi)
		}
		return v
	}
	rare := func(v, lo, hi float64) float64 {
		if w.rng.Float64() < w.Config.MutationRate*.04 {
			return lo + w.rng.Float64()*(hi-lo)
		}
		return v
	}
	n.Speed = mut(n.Speed, .12, .15, 2.5)
	n.Efficiency = mut(n.Efficiency, .08, .4, 1.8)
	n.ColorHue = math.Mod(mut(n.ColorHue, 18, 0, 360)+360, 360)
	n.Sociality = mut(n.Sociality, .12, 0, 1)
	n.Adhesion = mut(n.Adhesion, .13, 0, 1)
	n.Predation = mut(n.Predation, .1, 0, 1)
	n.Defense = mut(n.Defense, .1, 0, 1)
	n.Camouflage = mut(n.Camouflage, .1, 0, 1)
	n.Decomposition = mut(n.Decomposition, .08, 0, 1)
	n.PigmentShift = mut(n.PigmentShift, 8, -60, 60)
	n.SpecialtyStrength = mut(n.SpecialtyStrength, .12, 0, 1)
	n.Parasitism = mut(n.Parasitism, .1, 0, 1)
	for i := range n.Diet {
		n.Diet[i] = mut(n.Diet[i], .15, .05, 2)
	}
	if w.rng.Float64() < w.Config.MutationRate*.2 {
		n.Specialty = uint8(w.rng.Intn(7))
	}
	n.BodySize = mut(n.BodySize, .6, 4, 18)
	n.BodyLength = rare(mut(n.BodyLength, .09, .5, 2), .5, 2)
	n.BodyWidth = rare(mut(n.BodyWidth, .08, .5, 1.8), .5, 1.8)
	n.Acceleration = rare(mut(n.Acceleration, .06, .05, 1), .05, 1)
	n.Resistance = rare(mut(n.Resistance, .08, 0, 1), 0, 1)
	n.DigestiveEfficiency = rare(mut(n.DigestiveEfficiency, .07, .3, 1), .3, 1)
	n.SensoryRange = rare(mut(n.SensoryRange, 28, 80, 900), 80, 900)
	n.ReproductiveCapacity = rare(mut(n.ReproductiveCapacity, .08, .05, 1), .05, 1)
	n.Lifespan = int(mut(float64(n.Lifespan), 30, 100, 2000))
	if w.rng.Float64() < w.Config.MutationRate*.3 {
		n.Shape = uint8(w.rng.Intn(5))
	}
	return n
}

func normalizeGenome(g Genome) Genome {
	if g.BodySize <= 0 {
		g.BodySize = 7
	}
	if g.BodyLength <= 0 {
		g.BodyLength = 1
	}
	if g.BodyWidth <= 0 {
		g.BodyWidth = 1
	}
	if g.Acceleration <= 0 {
		g.Acceleration = .3
	}
	if g.DigestiveEfficiency <= 0 {
		g.DigestiveEfficiency = 1
	}
	if g.SensoryRange <= 0 {
		g.SensoryRange = 360
	}
	if g.ReproductiveCapacity <= 0 {
		g.ReproductiveCapacity = .5
	}
	return g
}
func genomeChanges(a, b Genome) []string {
	changes := make([]string, 0, 6)
	if !reflect.DeepEqual(a.Brain, b.Brain) {
		changes = append(changes, "rede neural")
	}
	if a.ColorHue != b.ColorHue || a.PigmentShift != b.PigmentShift {
		changes = append(changes, "pigmentação")
	}
	if a.BodySize != b.BodySize {
		changes = append(changes, "tamanho")
	}
	if a.BodyLength != b.BodyLength || a.BodyWidth != b.BodyWidth || a.Shape != b.Shape {
		changes = append(changes, "proporção e forma")
	}
	if a.Acceleration != b.Acceleration || a.Resistance != b.Resistance {
		changes = append(changes, "movimento e resistência")
	}
	if a.DigestiveEfficiency != b.DigestiveEfficiency || a.SensoryRange != b.SensoryRange {
		changes = append(changes, "digestão e percepção")
	}
	if a.ReproductiveCapacity != b.ReproductiveCapacity {
		changes = append(changes, "reprodução")
	}
	if a.Efficiency != b.Efficiency || a.Decomposition != b.Decomposition {
		changes = append(changes, "metabolismo")
	}
	if a.Adhesion != b.Adhesion {
		changes = append(changes, "adesão")
	}
	if a.Specialty != b.Specialty || a.SpecialtyStrength != b.SpecialtyStrength {
		changes = append(changes, "especialização")
	}
	if a.Parasitism != b.Parasitism {
		changes = append(changes, "parasitismo")
	}
	if a.Speed != b.Speed || a.Predation != b.Predation || a.Defense != b.Defense {
		changes = append(changes, "comportamento")
	}
	if a.Diet != b.Diet {
		changes = append(changes, "preferência alimentar")
	}
	if a.Lifespan != b.Lifespan {
		changes = append(changes, "longevidade")
	}
	if a.Sociality != b.Sociality || a.Formation != b.Formation || a.FormationStrength != b.FormationStrength {
		changes = append(changes, "sociabilidade")
	}
	if a.Camouflage != b.Camouflage || a.Parasitism != b.Parasitism || a.Specialty != b.Specialty || a.SpecialtyStrength != b.SpecialtyStrength {
		changes = append(changes, "interação ecológica")
	}
	if len(changes) == 0 {
		changes = append(changes, "rede neural")
	}
	return changes
}
func (w *World) Step() {
	for i := range w.Patches {
		p := &w.Patches[i]
		rate := w.Config.ResourceRegeneration
		if p.Kind == "mineral" {
			rate *= .35
		} else if p.Kind == "organico" {
			rate *= .2
		}
		if w.Config.ResourceSeasonality > 0 {
			phase := 2 * math.Pi * (float64(w.Stats.Tick)/float64(w.Config.ResourceSeasonPeriod) + (p.X/float64(w.Config.WorldWidth)+p.Y/float64(w.Config.WorldHeight))*.5)
			rate *= math.Max(0, 1+w.Config.ResourceSeasonality*math.Sin(phase))
		}
		p.Energy = math.Min(p.Capacity, p.Energy+rate)
	}
	w.ensureChunks()
	patchGrid := make(map[uint64][]int, len(w.Patches))
	for i, p := range w.Patches {
		patchGrid[spatialKey(p.X, p.Y, 128)] = append(patchGrid[spatialKey(p.X, p.Y, 128)], i)
	}
	old := w.Cells
	if cap(w.sense) < len(old) {
		w.sense = make([]creatureSense, len(old))
	} else {
		w.sense = w.sense[:len(old)]
	}
	for i := range old {
		w.sense[i] = senseOf(&old[i])
	}
	threatGrid := w.buildGrid(128)
	alive := make([]Cell, 0, len(old)+8)
	start := 0
	if len(old) > 0 {
		start = int(w.Stats.Tick % uint64(len(old)))
	}
	for n := range old {
		i := (start + n) % len(old)
		c := &old[i]
		c.Age++
		if c.Age >= c.Genome.Lifespan || c.Energy <= 0 || c.Health <= 0 {
			w.Stats.Deaths++
			w.Stats.DeathsByQuadrant[worldQuadrant(c.X, c.Y, w.Config.WorldWidth, w.Config.WorldHeight)]++
			if c.Age >= c.Genome.Lifespan {
				w.Stats.AgeDeaths++
			} else if c.Energy <= 0 {
				w.Stats.EnergyDeaths++
			} else {
				w.Stats.HealthDeaths++
			}
			if !c.HasFed {
				w.Stats.NeverFedDeaths++
			}
			if !c.HasDetectedFood {
				w.Stats.NeverDetectedDeaths++
			}
			w.Patches = append(w.Patches, Patch{X: c.X, Y: c.Y, Energy: 0, Capacity: 45 + c.Genome.BodySize*2, Kind: "organico"})
			continue
		}
		phenotype := Express(c.Genome)
		fx, fy, food, foodDistance, resourceDensity := w.resourceSensors(c.X, c.Y, patchGrid, phenotype.SensoryRange)
		angle := c.Orientation
		if c.VX*c.VX+c.VY*c.VY > .0025 {
			angle = math.Atan2(c.VY, c.VX)
		}
		ca, sa := math.Cos(angle), math.Sin(angle)
		foodLocalX, foodLocalY := fx*ca+fy*sa, -fx*sa+fy*ca
		neighborSignal, neighborBearing, neighborDistance, threatX, threatY, threat, sizeDifference, speedDifference, preyProximity := w.observeCreatures(c, i, angle, threatGrid, phenotype.SensoryRange)
		threatLocalX, threatLocalY := -threatX*ca-threatY*sa, threatX*sa-threatY*ca
		seasonSignal := w.resourceSeasonSensor(c.X, c.Y)
		maxEnergy := math.Max(w.Config.ReproductionEnergy*1.5, 200)
		inputs := [brain.Inputs]float64{foodLocalX, foodLocalY, clamp(food/240, 0, 1), foodDistance, neighborSignal, threatLocalX, threatLocalY, threat, clamp(c.Energy/maxEnergy, 0, 1), clamp(c.Health/100, 0, 1), clamp((w.Config.ReproductionEnergy-c.Energy)/w.Config.ReproductionEnergy, 0, 1), clamp(math.Hypot(c.VX, c.VY)/math.Max(.1, phenotype.MaxSpeed), 0, 1), clamp(c.Collision, 0, 1), clamp(c.Infection/100, 0, 1), neighborBearing, neighborDistance, resourceDensity, sizeDifference, speedDifference, seasonSignal}
		w.Stats.CreatureCycles++
		if food > 0 {
			w.Stats.FoodDetectedCreatureCycles++
			if !c.HasDetectedFood {
				c.HasDetectedFood = true
				c.FirstFoodDetectionAge = c.Age
				w.Stats.FirstFoodDetectionAgeTotal += uint64(c.Age)
				w.Stats.FirstFoodDetectionCount++
			}
		}
		if len(c.BrainState) != len(c.Genome.Brain.Neurons)+brain.Outputs {
			c.BrainState = make([]float64, len(c.Genome.Brain.Neurons)+brain.Outputs)
		}
		out := c.Genome.Brain.Evaluate(inputs, c.BrainState, c.BrainState)
		c.LastSensors = inputs
		if food > 0 && out[brain.Feed] > 0 {
			w.Stats.PositiveFeedWithFood++
		}
		c.Collision = 0
		c.LastOutputs = out
		c.LastActionResults = [brain.Outputs]float64{}
		c.Orientation = math.Atan2(math.Sin(angle+out[brain.Rotate]*.28), math.Cos(angle+out[brain.Rotate]*.28))
		accel := clamp((out[brain.Accelerate]+1)*.5, 0, 1)
		brake := clamp((out[brain.Brake]+1)*.5, 0, 1)
		priorSpeed := math.Hypot(c.VX, c.VY)
		brakeEffect := priorSpeed * .55 * brake
		speed := priorSpeed*(1-.55*brake) + accel*phenotype.Acceleration
		speed = math.Min(speed, phenotype.MaxSpeed)
		c.VX = math.Cos(c.Orientation) * speed
		c.VY = math.Sin(c.Orientation) * speed
		c.LastActionResults[brain.Rotate] = out[brain.Rotate] * .28
		c.LastActionResults[brain.Accelerate] = speed / math.Max(.1, phenotype.MaxSpeed)
		c.LastActionResults[brain.Brake] = brakeEffect / math.Max(.1, phenotype.MaxSpeed)
		w.Stats.MovementDistanceTotal += speed
		if threat > 0 && speed > .015 {
			awayX, awayY := threatLocalX*ca-threatLocalY*sa, threatLocalX*sa+threatLocalY*ca
			w.Stats.ThreatResponseAlignmentTotal += math.Cos(c.Orientation)*awayX + math.Sin(c.Orientation)*awayY
			w.Stats.ThreatResponseSamples++
		}
		if food > 0 && speed > .015 {
			w.Stats.FoodMovementAlignmentTotal += math.Cos(c.Orientation)*fx + math.Sin(c.Orientation)*fy
			w.Stats.FoodMovementSamples++
		}
		c.X += c.VX
		c.Y += c.VY
		energyCost := w.Config.BaseMetabolism/math.Max(.4, phenotype.MetabolicEfficiency) + .035*math.Hypot(c.VX, c.VY) + phenotype.MassFactor*.001 + phenotype.SensoryRange*.00008 + w.Config.BrainCostPerConnection*float64(len(c.Genome.Brain.Edges)) + c.Genome.SpecialtyStrength*.015
		interactionEffort := clamp(out[brain.Interact], 0, 1)
		if interactionEffort > 0 {
			energyCost += .03 * interactionEffort
			w.Stats.InteractionAttempts++
		}
		if preyProximity > 0 && interactionEffort > 0 {
			energyCost += .09 * preyProximity * interactionEffort
		}
		w.Stats.EnergyConsumed += energyCost
		c.Energy -= energyCost
		if math.Hypot(c.VX, c.VY) < .015 {
			w.Stats.ImmobileCreatureCycles++
		}
		if idx := w.closestPatch(c.X, c.Y, 30, patchGrid); idx >= 0 {
			w.Stats.FoodContactCreatureCycles++
			if out[brain.Feed] > 0 {
				w.Stats.FeedingAttempts++
				p := &w.Patches[idx]
				feeding := clamp(out[brain.Feed], 0, 1)
				if c.Genome.Specialty == 1 {
					feeding += c.Genome.SpecialtyStrength * .8
				}
				dietIndex := map[string]int{"nutriente": 0, "vegetal": 1, "mineral": 2, "organico": 3, "quimico": 4}[p.Kind]
				preference := c.Genome.Diet[dietIndex]
				if preference == 0 {
					preference = 1
				}
				take := math.Min(p.Energy, 2.5*feeding*preference)
				switch p.Kind {
				case "mineral":
					if c.Genome.Specialty == 6 {
						take *= .75
					} else {
						take *= .35
					}
				case "organico":
					take *= .45 + c.Genome.Decomposition*.9
				case "vegetal":
					take *= .7 + c.Genome.DigestiveEfficiency*.2
				}
				take = math.Min(p.Energy, take)
				p.Energy -= take
				c.LastActionResults[brain.Feed] = take
				w.Stats.FoodEnergyRemoved += take
				absorbed := take * phenotype.DigestiveEfficiency
				c.Energy += absorbed
				if take > 0 {
					w.Stats.SuccessfulFeeds++
					w.Stats.EnergyObtainedFood += absorbed
					if !c.HasFed {
						c.HasFed = true
						c.FirstMealAge = c.Age
						w.Stats.FirstMealAgeTotal += uint64(c.Age)
						w.Stats.FirstMealCount++
					}
				}
			}
		}
		if c.Infection > 0 {
			resistance := clamp(c.Genome.Defense, 0, .85)
			if c.Genome.Specialty == 3 {
				resistance = clamp(resistance+c.Genome.SpecialtyStrength*.35, 0, .9)
			}
			c.Health -= c.Infection * .025 * (1 - resistance)
			infectionCost := c.Infection * .03 * (1 - resistance)
			c.Energy -= infectionCost
			w.Stats.EnergyConsumed += infectionCost
			c.Infection = math.Max(0, c.Infection-.002-resistance*.002)
		}
		reproductionThreshold := w.Config.ReproductionEnergy
		reproductionThreshold *= 1.25 - .5*phenotype.ReproductiveCapacity
		if c.Genome.Specialty == 4 {
			reproductionThreshold *= 1 - c.Genome.SpecialtyStrength*.28
		}
		if out[brain.Reproduce] > 0 && c.Energy >= reproductionThreshold && len(alive) < w.Config.MaxPopulation-1 {
			ce := math.Min(60, c.Energy*.38)
			if ce >= 30 {
				c.Energy -= ce
				w.Stats.EnergyConsumed += ce
				w.Stats.ReproductionEnergySpent += ce
				genome := w.mutate(c.Genome)
				neuralChange := brain.Compare(c.Genome.Brain, genome.Brain)
				w.Stats.NeuralSimilaritySamples++
				w.Stats.NeuralStructuralSimilarityTotal += neuralChange.StructuralSimilarity
				w.Stats.NeuralWeightSimilarityTotal += neuralChange.WeightSimilarity
				if neuralChange.AddedEdges+neuralChange.RemovedEdges+neuralChange.AddedNeurons+neuralChange.RemovedNeurons+neuralChange.ActivationChanges > 0 {
					w.Stats.NeuralStructuralChanges++
				}
				child := w.newCell(c.ID, genome)
				child.Energy = ce
				child.X = c.X + w.rng.NormFloat64()*12
				child.Y = c.Y + w.rng.NormFloat64()*12
				child.Generation = c.Generation + 1
				child.OrganismID = c.OrganismID
				if !reflect.DeepEqual(genome, c.Genome) {
					changes := genomeChanges(c.Genome, genome)
					child.MutationHistory = append(child.MutationHistory, MutationEvent{Tick: w.Stats.Tick, Changes: append([]string(nil), changes...)})
					if len(child.MutationHistory) > 32 {
						child.MutationHistory = append([]MutationEvent(nil), child.MutationHistory[len(child.MutationHistory)-32:]...)
					}
					for i := range w.Lineages {
						if w.Lineages[i].ID == child.LineageID {
							w.Lineages[i].Extinct = false
							break
						}
					}
					parentLineage := c.LineageID
					child.LineageID = w.nextLineageID
					w.Lineages = append(w.Lineages, Lineage{ID: child.LineageID, ParentID: parentLineage, FounderCellID: child.ID, Generation: child.Generation, FoundedTick: w.Stats.Tick})
					w.nextLineageID++
					w.Stats.Mutations++
					w.Mutations = append(w.Mutations, Mutation{LineageID: child.LineageID, ParentID: parentLineage, Tick: w.Stats.Tick, Changes: changes, Ancestor: c.Genome, Descendant: genome})
				}
				if c.Genome.Adhesion*child.Genome.Adhesion > .22 {
					d := math.Hypot(child.X-c.X, child.Y-c.Y)
					w.Bonds = append(w.Bonds, Bond{A: c.ID, B: child.ID, Strength: clamp((c.Genome.Adhesion+child.Genome.Adhesion)*.5, .05, 1), Elasticity: .35, RestLength: d, Maintenance: .015, Integrity: 1})
				}
				alive = append(alive, child)
				w.Stats.Births++
				c.LastActionResults[brain.Reproduce] = 1
			}
		}
		alive = append(alive, *c)
	}
	if len(alive) > w.Config.MaxPopulation {
		alive = alive[:w.Config.MaxPopulation]
	}
	w.Cells = alive
	w.sense = w.sense[:0]
	w.solveBonds()
	w.resolveCollisions()
	w.formOrganisms()
	w.fuseOrganismsVoluntarily()
	w.shareEnergy()
	w.predation()
	w.parasitism()
	w.infect()
	w.rebuildOrganisms()
	w.cleanupPatches()
	w.Stats.Tick++
	w.updateStats()
}
func (w *World) randomPatch(x, y float64) Patch {
	kinds := []string{"nutriente", "vegetal", "mineral", "organico", "quimico"}
	kind := kinds[w.rng.Intn(len(kinds))]
	cap := 220.0
	if kind == "mineral" {
		cap = 160
	} else if kind == "quimico" {
		cap = 190
	}
	return Patch{X: x, Y: y, Energy: 80 + w.rng.Float64()*120, Capacity: cap, Kind: kind}
}
func (w *World) chunkKey(x, y float64) string {
	s := float64(w.Config.ChunkSize)
	return strconv.Itoa(int(math.Floor(x/s))) + ":" + strconv.Itoa(int(math.Floor(y/s)))
}
func (w *World) ensureChunks() {
	s := float64(w.Config.ChunkSize)
	for i := range w.Cells {
		c := &w.Cells[i]
		cx, cy := int(math.Floor(c.X/s)), int(math.Floor(c.Y/s))
		for oy := -1; oy <= 1; oy++ {
			for ox := -1; ox <= 1; ox++ {
				key := strconv.Itoa(cx+ox) + ":" + strconv.Itoa(cy+oy)
				if w.chunks[key] || len(w.Patches) >= w.Config.MaxActivePatches {
					continue
				}
				w.chunks[key] = true
				px := float64(cx+ox)*s + w.rng.Float64()*s
				py := float64(cy+oy)*s + w.rng.Float64()*s
				w.Patches = append(w.Patches, w.randomPatch(px, py))
			}
		}
	}
}
func (w *World) foodVector(x, y float64, grid map[uint64][]int, rangeLimit float64) (float64, float64, float64) {
	best := 0.0
	var bx, by float64
	cx, cy := int(math.Floor(x/128)), int(math.Floor(y/128))
	steps := int(math.Ceil(rangeLimit / 128))
	for oy := -steps; oy <= steps; oy++ {
		for ox := -steps; ox <= steps; ox++ {
			for _, i := range grid[spatialCellKey(cx+ox, cy+oy)] {
				p := w.Patches[i]
				if p.Energy < 1 {
					continue
				}
				dx, dy := p.X-x, p.Y-y
				d := math.Hypot(dx, dy)
				if d > rangeLimit {
					continue
				}
				score := p.Energy / (1 + d*.02)
				if score > best {
					best = score
					bx, by = dx, dy
				}
			}
		}
	}
	d := math.Hypot(bx, by)
	if d > 0 {
		bx /= d
		by /= d
	}
	return bx, by, best
}

// foodDistanceSignal is 1 at a resource and decreases to 0 at 640 world units.
func (w *World) foodDistanceSignal(x, y float64, grid map[uint64][]int, rangeLimit float64) float64 {
	best := rangeLimit
	cx, cy := int(math.Floor(x/128)), int(math.Floor(y/128))
	steps := int(math.Ceil(rangeLimit / 128))
	for oy := -steps; oy <= steps; oy++ {
		for ox := -steps; ox <= steps; ox++ {
			for _, i := range grid[spatialCellKey(cx+ox, cy+oy)] {
				p := w.Patches[i]
				if p.Energy <= 0 {
					continue
				}
				d := math.Hypot(p.X-x, p.Y-y)
				if d < best {
					best = d
				}
			}
		}
	}
	return clamp(1-best/rangeLimit, 0, 1)
}

// resourceSensors obtains direction/intensity, nearest-resource distance and
// local energy density from the same real patches and one bounded spatial scan.
func (w *World) resourceSensors(x, y float64, grid map[uint64][]int, rangeLimit float64) (bx, by, food, distanceSignal, density float64) {
	bestScore, nearest, total := 0.0, rangeLimit, 0.0
	cx, cy := int(math.Floor(x/128)), int(math.Floor(y/128))
	steps, range2 := int(math.Ceil(rangeLimit/128)), rangeLimit*rangeLimit
	for oy := -steps; oy <= steps; oy++ {
		for ox := -steps; ox <= steps; ox++ {
			for _, i := range grid[spatialCellKey(cx+ox, cy+oy)] {
				p := w.Patches[i]
				if p.Energy <= 0 {
					continue
				}
				dx, dy := p.X-x, p.Y-y
				d2 := dx*dx + dy*dy
				if d2 > range2 {
					continue
				}
				d := math.Sqrt(d2)
				if d < nearest {
					nearest = d
				}
				if p.Energy >= 1 {
					score := p.Energy / (1 + d*.02)
					if score > bestScore {
						bestScore, bx, by = score, dx, dy
					}
				}
				total += math.Min(p.Energy, p.Capacity)
			}
		}
	}
	if bestScore > 0 {
		d := math.Hypot(bx, by)
		if d > 0 {
			bx, by = bx/d, by/d
		}
	}
	return bx, by, bestScore, clamp(1-nearest/rangeLimit, 0, 1), clamp(total/1200, 0, 1)
}

// observeCreatures derives all near-creature signals from one local spatial
// pass. Bearing is relative to the creature's heading; size/speed differences
// refer only to its closest detectable other creature.
func (w *World) observeCreatures(c *Cell, selfIndex int, heading float64, grid map[uint64][]int, rangeLimit float64) (neighbor, bearing, proximity, threatX, threatY, threat, sizeDifference, speedDifference, preyProximity float64) {
	neighborRange := rangeLimit
	bestNeighborD2 := neighborRange * neighborRange
	bestCreatureD2 := rangeLimit * rangeLimit
	bestX, bestY := 0.0, 0.0
	detectionRange := math.Max(70, rangeLimit)
	if c.Genome.Specialty == 2 {
		detectionRange += c.Genome.SpecialtyStrength * 100
	}
	detectionRange2 := detectionRange * detectionRange
	scanRange := math.Max(neighborRange, detectionRange)
	visitNearbyIndicesRadius(grid, c.X, c.Y, 128, scanRange, func(i int) {
		o := w.sensed(i)
		if i == selfIndex || o.OrganismID == c.OrganismID {
			return
		}
		dx, dy := o.X-c.X, o.Y-c.Y
		d2 := dx*dx + dy*dy
		if d2 < bestNeighborD2 {
			bestNeighborD2 = d2
		}
		if d2 < bestCreatureD2 {
			bestCreatureD2, bestX, bestY = d2, dx, dy
			sizeDifference = clamp((o.BodySize-c.Genome.BodySize)/math.Max(1, c.Genome.BodySize), -1, 1)
			speedDifference = clamp((math.Hypot(o.VX, o.VY)-math.Hypot(c.VX, c.VY))/math.Max(.1, Express(c.Genome).MaxSpeed), -1, 1)
		}
		otherRadius := o.BodySize * math.Max(o.BodyLength, o.BodyWidth)
		selfRadius := c.Genome.BodySize * math.Max(c.Genome.BodyLength, c.Genome.BodyWidth)
		preyRange := 65 + c.Genome.Speed*35
		preyRange2 := preyRange * preyRange
		if o.Predation >= .35 && otherRadius >= selfRadius*.85 && d2 > 0 && d2 < detectionRange2 {
			d := math.Sqrt(d2)
			value := (1 - d/detectionRange) * o.Predation
			if value > threat {
				threat = value
				threatX, threatY = dx/d, dy/d
			}
		}
		if c.Genome.Predation >= .35 && otherRadius < selfRadius*.9 && d2 > 0 && d2 < preyRange2 {
			d := math.Sqrt(d2)
			score := (1 - d/preyRange) * (c.Genome.Predation*.7 + math.Min(.3, c.Genome.Speed*.1))
			if score > preyProximity {
				preyProximity = score
			}
		}
	})
	if bestNeighborD2 < neighborRange*neighborRange {
		neighbor = 1 - math.Sqrt(bestNeighborD2)/neighborRange
	}
	if bestCreatureD2 < rangeLimit*rangeLimit {
		d := math.Sqrt(bestCreatureD2)
		bearing = math.Atan2(bestY, bestX) - heading
		bearing = clamp(math.Atan2(math.Sin(bearing), math.Cos(bearing))/math.Pi, -1, 1)
		proximity = clamp(1-d/rangeLimit, 0, 1)
	}
	return neighbor, bearing, proximity, threatX, threatY, clamp(threat, 0, 1), sizeDifference, speedDifference, clamp(preyProximity, 0, 1)
}

// nearestCreatureSensor is retained for package-level compatibility tests.
func (w *World) nearestCreatureSensor(c *Cell, selfIndex int, heading float64, grid map[uint64][]int, rangeLimit float64) (float64, float64) {
	_, bearing, proximity, _, _, _, _, _, _ := w.observeCreatures(c, selfIndex, heading, grid, rangeLimit)
	return bearing, proximity
}

func (w *World) threatVector(c Cell, grid map[uint64][]int) (float64, float64, float64) {
	selfIndex := -1
	for i := range w.Cells {
		if w.Cells[i].ID == c.ID {
			selfIndex = i
			break
		}
	}
	_, _, _, tx, ty, threat, _, _, _ := w.observeCreatures(&c, selfIndex, c.Orientation, grid, c.Genome.SensoryRange)
	return tx, ty, threat
}

// resourceDensitySensor summarizes energetic material currently detectable in
// range; it reveals no patch position beyond the directional food sensors.
func (w *World) resourceDensitySensor(x, y float64, grid map[uint64][]int, rangeLimit float64) float64 {
	total := 0.0
	cx, cy := int(math.Floor(x/128)), int(math.Floor(y/128))
	steps, r2 := int(math.Ceil(rangeLimit/128)), rangeLimit*rangeLimit
	for oy := -steps; oy <= steps; oy++ {
		for ox := -steps; ox <= steps; ox++ {
			for _, i := range grid[spatialCellKey(cx+ox, cy+oy)] {
				p := w.Patches[i]
				dx, dy := p.X-x, p.Y-y
				if dx*dx+dy*dy <= r2 {
					total += math.Min(p.Energy, p.Capacity)
				}
			}
		}
	}
	return clamp(total/1200, 0, 1)
}

func (w *World) resourceSeasonSensor(x, y float64) float64 {
	if w.Config.ResourceSeasonality <= 0 {
		return .5
	}
	phase := 2 * math.Pi * (float64(w.Stats.Tick)/float64(w.Config.ResourceSeasonPeriod) + (x/float64(w.Config.WorldWidth)+y/float64(w.Config.WorldHeight))*.5)
	factor := 1 + w.Config.ResourceSeasonality*math.Sin(phase)
	return clamp(factor/2, 0, 1)
}

func (w *World) huntVector(c *Cell, grid map[uint64][]int) (float64, float64, float64) {
	if c.Genome.Predation < .35 {
		return 0, 0, 0
	}
	var bx, by, best float64
	rangeLimit := 65 + c.Genome.Speed*35
	visitNearbyIndicesRadius(grid, c.X, c.Y, 128, 128, func(i int) {
		q := w.sensed(i)
		if q.ID == c.ID || q.OrganismID == c.OrganismID || q.BodySize*math.Max(q.BodyLength, q.BodyWidth) >= Express(c.Genome).CollisionRadius*.9 {
			return
		}
		dx, dy := q.X-c.X, q.Y-c.Y
		d2 := dx*dx + dy*dy
		if d2 == 0 || d2 >= rangeLimit*rangeLimit {
			return
		}
		d := math.Sqrt(d2)
		score := (1 - d/rangeLimit) * (c.Genome.Predation*.7 + math.Min(.3, c.Genome.Speed*.1))
		if score > best {
			best = score
			bx, by = dx/d, dy/d
		}
	})
	return bx, by, clamp(best, 0, 1)
}
func (w *World) closestPatch(x, y, r float64, grid map[uint64][]int) int {
	idx := -1
	best := r
	cx, cy := int(math.Floor(x/128)), int(math.Floor(y/128))
	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			for _, i := range grid[spatialCellKey(cx+ox, cy+oy)] {
				p := w.Patches[i]
				if p.Energy <= .5 {
					continue
				}
				d := math.Hypot(x-p.X, y-p.Y)
				if d < best {
					best = d
					idx = i
				}
			}
		}
	}
	return idx
}

func spatialKey(x, y, size float64) uint64 {
	return spatialCellKey(int(math.Floor(x/size)), int(math.Floor(y/size)))
}
func spatialCellKey(x, y int) uint64 { return uint64(uint32(x))<<32 | uint64(uint32(y)) }
func (w *World) buildGrid(size float64) map[uint64][]int {
	g := make(map[uint64][]int, len(w.Cells))
	for i, c := range w.Cells {
		k := spatialKey(c.X, c.Y, size)
		g[k] = append(g[k], i)
	}
	return g
}
func nearbyIndices(grid map[uint64][]int, x, y, size float64) []int {
	return nearbyIndicesRadius(grid, x, y, size, size)
}
func nearbyIndicesRadius(grid map[uint64][]int, x, y, gridSize, radius float64) []int {
	cx, cy := int(math.Floor(x/gridSize)), int(math.Floor(y/gridSize))
	out := make([]int, 0, 24)
	steps := int(math.Ceil(radius / gridSize))
	for oy := -steps; oy <= steps; oy++ {
		for ox := -steps; ox <= steps; ox++ {
			out = append(out, grid[spatialCellKey(cx+ox, cy+oy)]...)
		}
	}
	return out
}
func visitNearbyIndicesRadius(grid map[uint64][]int, x, y, gridSize, radius float64, visit func(int)) {
	cx, cy := int(math.Floor(x/gridSize)), int(math.Floor(y/gridSize))
	steps := int(math.Ceil(radius / gridSize))
	for oy := -steps; oy <= steps; oy++ {
		for ox := -steps; ox <= steps; ox++ {
			for _, i := range grid[spatialCellKey(cx+ox, cy+oy)] {
				visit(i)
			}
		}
	}
}
func (w *World) resolveCollisions(input ...[]Cell) {
	if len(input) > 0 {
		w.Cells = input[0]
	}
	if len(w.Cells) < 2 {
		return
	}
	bonded := make(map[[2]uint64]bool, len(w.Bonds))
	for _, b := range w.Bonds {
		bonded[[2]uint64{b.A, b.B}] = true
		bonded[[2]uint64{b.B, b.A}] = true
	}
	const size = 48.0
	// Two local passes resolve overlaps without an all-pairs scan.
	for pass := 0; pass < 2; pass++ {
		grid := w.buildGrid(size)
		for i := range w.Cells {
			a := &w.Cells[i]
			visitNearbyIndicesRadius(grid, a.X, a.Y, size, size, func(j int) {
				if j <= i {
					return
				}
				b := &w.Cells[j]
				dx, dy := b.X-a.X, b.Y-a.Y
				d := math.Hypot(dx, dy)
				min := Express(a.Genome).CollisionRadius + Express(b.Genome).CollisionRadius + 1.5
				if bonded[[2]uint64{a.ID, b.ID}] {
					min *= .52
				}
				if d < .001 || d >= min {
					return
				}
				if pass == 0 {
					impact := math.Max(0, math.Hypot(a.VX-b.VX, a.VY-b.VY)-.35)
					resistance := (clamp(a.Genome.Resistance, 0, 1) + clamp(b.Genome.Resistance, 0, 1)) * .5
					damage := impact * .12 * (1 - resistance)
					a.Health = math.Max(0, a.Health-damage)
					b.Health = math.Max(0, b.Health-damage)
				}
				a.Collision, b.Collision = 1, 1
				nx, ny := dx/d, dy/d
				push := (min - d) * .58
				a.X -= nx * push
				a.Y -= ny * push
				b.X += nx * push
				b.Y += ny * push
			})
		}
	}
}
func (w *World) formOrganisms() {
	if len(w.Cells) > 1 {
		grid := w.buildGrid(48)
		bonded := make(map[[2]uint64]bool, len(w.Bonds))
		for _, b := range w.Bonds {
			bonded[[2]uint64{b.A, b.B}] = true
			bonded[[2]uint64{b.B, b.A}] = true
		}
		for i := range w.Cells {
			a := &w.Cells[i]
			visitNearbyIndicesRadius(grid, a.X, a.Y, 48, 48, func(j int) {
				if j <= i {
					return
				}
				b := &w.Cells[j]
				if a.Genome.Adhesion*b.Genome.Adhesion <= .22 {
					return
				}
				d := math.Hypot(a.X-b.X, a.Y-b.Y)
				if d >= Express(a.Genome).CollisionRadius+Express(b.Genome).CollisionRadius+3 || bonded[[2]uint64{a.ID, b.ID}] {
					return
				}
				structureA, structureB := 0.0, 0.0
				if a.Genome.Specialty == 5 {
					structureA = a.Genome.SpecialtyStrength
				}
				if b.Genome.Specialty == 5 {
					structureB = b.Genome.SpecialtyStrength
				}
				structure := (structureA + structureB) * .5
				w.Bonds = append(w.Bonds, Bond{A: a.ID, B: b.ID, Strength: clamp((a.Genome.Adhesion+b.Genome.Adhesion)*.5+structure*.3, .05, 1), Elasticity: .28 + structure*.35, RestLength: d, Maintenance: .015, Integrity: 1})
			})
		}
	}
	w.rebuildOrganisms()
}

func (w *World) solveBonds() {
	index := make(map[uint64]int, len(w.Cells))
	for i := range w.Cells {
		index[w.Cells[i].ID] = i
	}
	kept := w.Bonds[:0]
	for _, b := range w.Bonds {
		i, okA := index[b.A]
		j, okB := index[b.B]
		if !okA || !okB || b.Integrity <= .05 {
			continue
		}
		a, c := &w.Cells[i], &w.Cells[j]
		dx, dy := c.X-a.X, c.Y-a.Y
		d := math.Hypot(dx, dy)
		if d < 1e-5 {
			d = 1e-5
		}
		strain := math.Abs(d-b.RestLength) / math.Max(1, b.RestLength)
		b.Integrity -= math.Max(0, strain-.65)*.015 + b.Maintenance*.001
		if b.Integrity <= .05 {
			continue
		}
		limit := math.Max(1, b.RestLength*.38)
		err := clamp(d-b.RestLength, -limit, limit)
		correction := err * clamp(b.Elasticity*b.Integrity, .04, .7) * .5
		nx, ny := dx/d, dy/d
		a.X += nx * correction
		a.Y += ny * correction
		c.X -= nx * correction
		c.Y -= ny * correction
		a.VX += nx * correction * .08
		a.VY += ny * correction * .08
		c.VX -= nx * correction * .08
		c.VY -= ny * correction * .08
		a.Energy -= b.Maintenance * .5
		c.Energy -= b.Maintenance * .5
		w.Stats.EnergyConsumed += b.Maintenance
		kept = append(kept, b)
	}
	w.Bonds = kept
}

func (w *World) rebuildOrganisms() {
	if len(w.Cells) == 0 {
		w.Organisms = nil
		w.Bonds = nil
		return
	}
	index := make(map[uint64]int, len(w.Cells))
	parent := make([]int, len(w.Cells))
	rank := make([]uint8, len(w.Cells))
	for i := range w.Cells {
		index[w.Cells[i].ID] = i
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		if parent[x] != x {
			parent[x] = find(parent[x])
		}
		return parent[x]
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		if rank[ra] < rank[rb] {
			parent[ra] = rb
		} else if rank[ra] > rank[rb] {
			parent[rb] = ra
		} else {
			parent[rb] = ra
			rank[ra]++
		}
	}
	kept := w.Bonds[:0]
	for _, b := range w.Bonds {
		a, okA := index[b.A]
		c, okB := index[b.B]
		if !okA || !okB {
			continue
		}
		kept = append(kept, b)
		union(a, c)
	}
	w.Bonds = kept
	old := make(map[uint64]Organism, len(w.Organisms))
	for _, o := range w.Organisms {
		old[o.ID] = o
	}
	next := make([]Organism, 0, len(w.Cells))
	used := map[uint64]bool{}
	rootOrg := make([]int, len(w.Cells))
	for i := range rootOrg {
		rootOrg[i] = -1
	}
	for i := range w.Cells {
		root := find(i)
		oi := rootOrg[root]
		if oi < 0 {
			id := w.Cells[i].OrganismID
			if id == 0 || used[id] {
				id = w.nextOrganismID
				w.nextOrganismID++
			}
			used[id] = true
			o := old[id]
			o.ID = id
			o.CellIDs = make([]uint64, 0, 1)
			o.Energy = 0
			o.StructuralIntegrity = 1
			o.LineageID = w.Cells[i].LineageID
			o.CanReproduce = false
			next = append(next, o)
			oi = len(next) - 1
			rootOrg[root] = oi
		}
		o := &next[oi]
		o.CellIDs = append(o.CellIDs, w.Cells[i].ID)
		o.Energy += w.Cells[i].Energy
		w.Cells[i].OrganismID = o.ID
	}
	integrity := make([]float64, len(next))
	bondCount := make([]int, len(next))
	for _, b := range w.Bonds {
		a, okA := index[b.A]
		c, okB := index[b.B]
		if !okA || !okB {
			continue
		}
		oi := rootOrg[find(a)]
		if oi == rootOrg[find(c)] {
			integrity[oi] += b.Integrity
			bondCount[oi]++
		}
	}
	for i := range next {
		o := &next[i]
		o.CanReproduce = o.Energy >= w.Config.ReproductionEnergy && len(w.Cells) < w.Config.MaxPopulation
		if bondCount[i] > 0 {
			o.StructuralIntegrity = integrity[i] / float64(bondCount[i])
		}
		n := uint64(len(o.CellIDs))
		if n > 1 && (len(o.GrowthHistory) == 0 || o.GrowthHistory[len(o.GrowthHistory)-1] != n) {
			o.GrowthHistory = append(o.GrowthHistory, n)
		}
	}
	w.Organisms = next
}
func (w *World) shareEnergy() {
	groups := map[uint64][]int{}
	for i, c := range w.Cells {
		groups[c.OrganismID] = append(groups[c.OrganismID], i)
	}
	for _, ids := range groups {
		if len(ids) < 2 {
			continue
		}
		sum := 0.0
		mixing := 0.0
		vx, vy, drive := 0.0, 0.0, 0.0
		for _, i := range ids {
			sum += w.Cells[i].Energy
			c := w.Cells[i]
			mixing += .08 + c.Genome.Sociality*.18 + c.Genome.SpecialtyStrength*.08
			weight := 1.0
			if c.Genome.Specialty == 0 {
				weight += c.Genome.SpecialtyStrength
			}
			vx += c.VX * weight
			vy += c.VY * weight
			drive += weight
		}
		avg := sum / float64(len(ids))
		mixing = clamp(mixing/float64(len(ids)), 0, .5)
		for _, i := range ids {
			c := &w.Cells[i]
			c.Energy += (avg - c.Energy) * mixing
			if drive > 0 {
				sync := .24
				if c.Genome.Specialty == 0 {
					sync = .45
				}
				c.VX = c.VX*(1-sync) + (vx/drive)*sync
				c.VY = c.VY*(1-sync) + (vy/drive)*sync
			}
			if c.Genome.Specialty == 3 || c.Genome.Predation > .65 {
				c.Role = "defensiva"
			} else if c.Genome.Specialty == 1 || c.Genome.Efficiency > 1.25 {
				c.Role = "coletora"
			} else if c.Genome.Specialty == 5 || c.Genome.Adhesion > .65 {
				c.Role = "estrutural"
			} else if c.Genome.Specialty == 2 {
				c.Role = "perceptiva"
			} else if c.Genome.Specialty == 4 {
				c.Role = "reprodutiva"
			} else {
				c.Role = "generalista"
			}
		}
	}
}
func (w *World) predation() {
	if len(w.Cells) < 2 {
		return
	}
	grid := w.buildGrid(64)
	dead := map[uint64]bool{}
	for i := range w.Cells {
		p := &w.Cells[i]
		attack := clamp(p.LastOutputs[brain.Interact], 0, 1)
		if p.Genome.Predation < .48 || attack <= 0 {
			continue
		}
		for _, j := range nearbyIndices(grid, p.X, p.Y, 64) {
			q := &w.Cells[j]
			if p.ID == q.ID || p.OrganismID == q.OrganismID || dead[q.ID] || Express(q.Genome).CollisionRadius >= Express(p.Genome).CollisionRadius*.9 {
				continue
			}
			defense := q.Genome.Camouflage*.45 + q.Genome.Defense*.2 + q.Genome.Resistance*.2
			if q.Genome.Specialty == 3 {
				defense += q.Genome.SpecialtyStrength * .25
			}
			neuralDefense := clamp(defense+(1-attack)*.6, 0, .98)
			if math.Hypot(p.X-q.X, p.Y-q.Y) < Express(p.Genome).CollisionRadius+Express(q.Genome).CollisionRadius+4 && w.rng.Float64() > neuralDefense {
				p.Energy += math.Min(45, q.Energy*.65)
				p.LastActionResults[brain.Interact] = 1
				dead[q.ID] = true
				w.Stats.Predations++
				w.Stats.InteractionSuccesses++
				break
			}
		}
	}
	if len(dead) > 0 {
		out := w.Cells[:0]
		for i := range w.Cells {
			c := &w.Cells[i]
			if !dead[c.ID] {
				out = append(out, *c)
			} else {
				w.Stats.Deaths++
				w.Stats.DeathsByQuadrant[worldQuadrant(c.X, c.Y, w.Config.WorldWidth, w.Config.WorldHeight)]++
				w.Stats.PredationDeaths++
				if !c.HasFed {
					w.Stats.NeverFedDeaths++
				}
				if !c.HasDetectedFood {
					w.Stats.NeverDetectedDeaths++
				}
				w.Patches = append(w.Patches, Patch{X: c.X, Y: c.Y, Energy: 0, Capacity: 45 + c.Genome.BodySize*2, Kind: "organico"})
			}
		}
		w.Cells = out
	}
}
func (w *World) parasitism() {
	if len(w.Cells) < 2 {
		return
	}
	grid := w.buildGrid(48)
	for i := range w.Cells {
		p := &w.Cells[i]
		if p.Genome.Parasitism < .55 {
			continue
		}
		for _, j := range nearbyIndices(grid, p.X, p.Y, 48) {
			h := &w.Cells[j]
			if p.ID == h.ID || p.OrganismID == h.OrganismID || math.Hypot(p.X-h.X, p.Y-h.Y) > Express(p.Genome).CollisionRadius+Express(h.Genome).CollisionRadius+4 {
				continue
			}
			resist := clamp(h.Genome.Defense*.55+boolFloat(h.Genome.Specialty == 3)*h.Genome.SpecialtyStrength*.35, 0, .9)
			if w.rng.Float64() < resist {
				h.Energy -= .03
				w.Stats.EnergyConsumed += .03
				continue
			}
			stolen := math.Min(1.4, math.Max(0, h.Energy)*(.012+p.Genome.Parasitism*.012))
			h.Energy -= stolen
			h.Health -= .025 * p.Genome.Parasitism
			p.Energy += stolen * .72
			p.Energy -= .035
			w.Stats.EnergyConsumed += stolen*.28 + .035
			break
		}
	}
}
func boolFloat(v bool) float64 {
	if v {
		return 1
	}
	return 0
}
func (w *World) infect() {
	// Vírus são partículas independentes, não células; precisam de hospedeiro.
	for i := range w.Cells {
		c := &w.Cells[i]
		if c.Infection > .15 && w.rng.Float64() < .025 && len(w.Viruses) < 4000 {
			w.Viruses = append(w.Viruses, Virus{ID: w.nextVirusID, X: c.X + w.rng.NormFloat64()*8, Y: c.Y + w.rng.NormFloat64()*8, HostID: c.ID, Energy: 1, Spread: .4 + w.rng.Float64()*.8})
			w.nextVirusID++
		}
		if c.Infection < .01 && len(w.Viruses) < 4000 && w.rng.Float64() < .000025 {
			// Rare environmental virions expose nearby cells through contact; they
			// do not directly set host infection state.
			w.Viruses = append(w.Viruses, Virus{ID: w.nextVirusID, X: c.X + w.rng.NormFloat64()*12, Y: c.Y + w.rng.NormFloat64()*12, Energy: 1, Spread: .3 + w.rng.Float64()*.7})
			w.nextVirusID++
		}
	}
	grid := w.buildGrid(64)
	alive := w.Viruses[:0]
	for _, v := range w.Viruses {
		v.Age++
		v.Energy -= .02
		v.X += w.rng.NormFloat64() * v.Spread * 2.5
		v.Y += w.rng.NormFloat64() * v.Spread * 2.5
		if v.Energy <= 0 || v.Age > 320 {
			continue
		}
		infected := false
		for _, i := range nearbyIndices(grid, v.X, v.Y, 64) {
			t := &w.Cells[i]
			if t.ID != v.HostID && t.Infection < .1 && math.Hypot(t.X-v.X, t.Y-v.Y) < 18 && w.rng.Float64() > t.Genome.Defense*.7 {
				t.Infection = .8
				w.Stats.Infections++
				infected = true
				break
			}
		}
		if !infected {
			alive = append(alive, v)
		}
	}
	w.Viruses = alive
}
func (w *World) cleanupPatches() {
	if len(w.Patches) > w.Config.MaxActivePatches {
		w.Patches = w.Patches[len(w.Patches)-w.Config.MaxActivePatches:]
	}
}
func (w *World) updateStats() {
	previous := w.Stats
	s := Stats{Tick: previous.Tick, Births: previous.Births, Deaths: previous.Deaths, Predations: previous.Predations, Infections: previous.Infections, Population: len(w.Cells), Mutations: previous.Mutations, Extinctions: previous.Extinctions,
		EnergyConsumed: previous.EnergyConsumed, EnergyObtainedFood: previous.EnergyObtainedFood, FoodEnergyRemoved: previous.FoodEnergyRemoved, ReproductionEnergySpent: previous.ReproductionEnergySpent,
		FoodDetectedCreatureCycles: previous.FoodDetectedCreatureCycles, PositiveFeedWithFood: previous.PositiveFeedWithFood, FoodMovementAlignmentTotal: previous.FoodMovementAlignmentTotal, FoodMovementSamples: previous.FoodMovementSamples, FoodContactCreatureCycles: previous.FoodContactCreatureCycles, FeedingAttempts: previous.FeedingAttempts, SuccessfulFeeds: previous.SuccessfulFeeds,
		FirstMealAgeTotal: previous.FirstMealAgeTotal, FirstMealCount: previous.FirstMealCount, FirstFoodDetectionAgeTotal: previous.FirstFoodDetectionAgeTotal, FirstFoodDetectionCount: previous.FirstFoodDetectionCount, NeverFedDeaths: previous.NeverFedDeaths, NeverDetectedDeaths: previous.NeverDetectedDeaths, EnergyDeaths: previous.EnergyDeaths, AgeDeaths: previous.AgeDeaths, HealthDeaths: previous.HealthDeaths, PredationDeaths: previous.PredationDeaths,
		CreatureCycles: previous.CreatureCycles, ImmobileCreatureCycles: previous.ImmobileCreatureCycles, DeathsByQuadrant: previous.DeathsByQuadrant,
		NeuralSimilaritySamples: previous.NeuralSimilaritySamples, NeuralStructuralSimilarityTotal: previous.NeuralStructuralSimilarityTotal, NeuralWeightSimilarityTotal: previous.NeuralWeightSimilarityTotal, NeuralStructuralChanges: previous.NeuralStructuralChanges,
		MovementDistanceTotal: previous.MovementDistanceTotal, ThreatResponseAlignmentTotal: previous.ThreatResponseAlignmentTotal, ThreatResponseSamples: previous.ThreatResponseSamples, InteractionAttempts: previous.InteractionAttempts, InteractionSuccesses: previous.InteractionSuccesses}
	org := map[uint64]int{}
	lineageCounts := map[uint64]int{}
	genotypes, brains := map[geneticKey]int{}, map[uint64]int{}
	behaviors := map[[brain.Outputs]uint8]int{}
	for i := range w.Cells {
		c := &w.Cells[i]
		org[c.OrganismID]++
		lineageCounts[c.LineageID]++
		s.MeanAge += float64(c.Age)
		s.MeanLifespan += float64(c.Genome.Lifespan)
		s.MeanEnergy += c.Energy
		s.MeanGeneration += float64(c.Generation)
		s.MeanBodySize += c.Genome.BodySize
		s.MeanSpeed += c.Genome.Speed
		s.MeanResistance += c.Genome.Resistance
		s.MeanDigestiveEfficiency += c.Genome.DigestiveEfficiency
		s.MeanSensoryRange += c.Genome.SensoryRange
		s.MeanReproductiveCapacity += c.Genome.ReproductiveCapacity
		s.BodySizeBins[geneBin(c.Genome.BodySize, 4, 18)]++
		s.SpeedBins[geneBin(c.Genome.Speed, .15, 2.5)]++
		s.ResistanceBins[geneBin(c.Genome.Resistance, 0, 1)]++
		s.DigestiveEfficiencyBins[geneBin(c.Genome.DigestiveEfficiency, .3, 1)]++
		s.SensoryRangeBins[geneBin(c.Genome.SensoryRange, 80, 900)]++
		s.ReproductiveCapacityBins[geneBin(c.Genome.ReproductiveCapacity, .05, 1)]++
		genotypes[geneticSignature(c.Genome)]++
		brains[neuralSignature(c.Genome.Brain)]++
		var behavior [brain.Outputs]uint8
		for i, output := range c.LastOutputs {
			if output < -.33 {
				behavior[i] = 0
			} else if output > .33 {
				behavior[i] = 2
			} else {
				behavior[i] = 1
			}
		}
		behaviors[behavior]++
		if !c.HasFed {
			s.NeverFedPopulation++
		}
		if !c.HasDetectedFood {
			s.NeverDetectedPopulation++
		}
		q := worldQuadrant(c.X, c.Y, w.Config.WorldWidth, w.Config.WorldHeight)
		s.PopulationByQuadrant[q]++
	}
	for _, p := range w.Patches {
		s.ResourceEnergy += p.Energy
		if p.Energy > .5 {
			s.OccupiedResourcePatches++
		}
		q := worldQuadrant(p.X, p.Y, w.Config.WorldWidth, w.Config.WorldHeight)
		s.FoodEnergyByQuadrant[q] += p.Energy
	}
	s.Organisms = len(org)
	activeLineages := map[uint64]bool{}
	for i := range w.Cells {
		c := &w.Cells[i]
		if c.LineageID != 0 {
			activeLineages[c.LineageID] = true
		}
	}
	s.Lineages = len(w.Lineages)
	for id, n := range lineageCounts {
		if n > s.DominantLineagePopulation || (n == s.DominantLineagePopulation && id < s.DominantLineageID) {
			s.DominantLineageID = id
			s.DominantLineagePopulation = n
		}
	}
	for i := range w.Lineages {
		if !activeLineages[w.Lineages[i].ID] && !w.Lineages[i].Extinct {
			w.Lineages[i].Extinct = true
			s.Extinctions++
		}
	}
	for _, n := range org {
		if n > 1 {
			s.Multicellular++
		}
	}
	if len(w.Cells) > 0 {
		n := float64(len(w.Cells))
		s.MeanAge /= n
		s.MeanLifespan /= n
		s.MeanEnergy /= n
		s.MeanGeneration /= n
		s.MeanBodySize /= n
		s.MeanSpeed /= n
		s.MeanResistance /= n
		s.MeanDigestiveEfficiency /= n
		s.MeanSensoryRange /= n
		s.MeanReproductiveCapacity /= n
		s.GeneticDiversity = simpsonDiversity(genotypes, len(w.Cells))
		s.NeuralDiversity = simpsonDiversity(brains, len(w.Cells))
		s.BehavioralDiversity = simpsonDiversity(behaviors, len(w.Cells))
	}
	totalBorn := float64(w.Config.InitialPopulation) + float64(s.Births)
	if totalBorn > 0 {
		s.SurvivalRate = float64(len(w.Cells)) / totalBorn
		s.DescendantsPerCreature = float64(s.Births) / math.Max(1, float64(w.Config.InitialPopulation))
	}
	w.Stats = s
	if s.Tick%10 == 0 && (len(w.History) == 0 || w.History[len(w.History)-1].Tick < s.Tick) {
		if len(w.History) >= 10000 {
			copy(w.History, w.History[1:])
			w.History[len(w.History)-1] = s
		} else {
			w.History = append(w.History, s)
		}
	}
}

func geneBin(v, lo, hi float64) int {
	i := int((v - lo) / (hi - lo) * 8)
	if i < 0 {
		return 0
	}
	if i > 7 {
		return 7
	}
	return i
}
func worldQuadrant(x, y float64, width, height int) int {
	q := 0
	if x >= float64(width)/2 {
		q++
	}
	if y >= float64(height)/2 {
		q += 2
	}
	return q
}

func simpsonDiversity[K comparable](counts map[K]int, total int) float64 {
	if total < 2 {
		return 0
	}
	var sumSquares uint64
	for _, n := range counts {
		sumSquares += uint64(n) * uint64(n)
	}
	return 1 - float64(sumSquares)/float64(total*total)
}

type geneticKey [30]int64

func geneticSignature(g Genome) geneticKey {
	var key geneticKey
	key[0] = int64(g.Shape)
	key[1] = int64(math.Mod(g.ColorHue+g.PigmentShift+360, 360) / 20)
	values := []float64{g.BodySize * 2, g.BodyLength * 10, g.BodyWidth * 10, g.Speed * 10, g.Acceleration * 10, g.Efficiency * 10, g.Resistance * 10, g.DigestiveEfficiency * 10, g.SensoryRange / 25, float64(int(g.Lifespan / 50)), g.Predation * 10, g.Defense * 10, g.Camouflage * 10, g.Decomposition * 10, g.ReproductiveCapacity * 10, g.Sociality * 10, g.Adhesion * 10, float64(g.Specialty), g.SpecialtyStrength * 10, g.FormationStrength * 10, float64(g.Formation), g.Parasitism * 10, g.PigmentShift / 10}
	for i, v := range values {
		key[i+2] = int64(math.Round(v))
	}
	for i, v := range g.Diet {
		key[i+25] = int64(math.Round(math.Round(v*4) / 4 * 10))
	}
	return key
}
func neuralSignature(n brain.Network) uint64 {
	h := fnv.New64a()
	var buf [8]byte
	for _, id := range n.Neurons {
		h.Write([]byte{id})
	}
	for _, activation := range n.Activations {
		h.Write([]byte{activation})
	}
	h.Write([]byte{0xff})
	for _, e := range n.Edges {
		buf[0] = e.From
		buf[1] = e.To
		binary.LittleEndian.PutUint32(buf[2:6], uint32(int32(math.Round(e.Weight*10))))
		h.Write(buf[:6])
	}
	return h.Sum64()
}
func (w *World) Save(path string) error {
	keys := make([]string, 0, len(w.chunks))
	for k := range w.chunks {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	s := Snapshot{Version: 10, Config: w.Config, Stats: w.Stats, NextID: w.nextID, NextOrganismID: w.nextOrganismID, NextVirusID: w.nextVirusID, Cells: w.Cells, Patches: w.Patches, Viruses: w.Viruses, Chunks: keys, Lineages: w.Lineages, Bonds: w.Bonds, Organisms: w.Organisms, Mutations: w.Mutations, RandomState: w.random.state, History: w.History}
	b, e := json.Marshal(s)
	if e != nil {
		return e
	}
	tmp := path + ".tmp"
	if e = os.WriteFile(tmp, b, 0600); e != nil {
		return e
	}
	return os.Rename(tmp, path)
}
func Load(path string) (*World, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	var s Snapshot
	if e = json.Unmarshal(b, &s); e != nil {
		return nil, e
	}
	if s.Version < 1 || s.Version > 10 {
		return nil, fmt.Errorf("versão de save não suportada: %d", s.Version)
	}
	if s.Config.ChunkSize <= 0 {
		s.Config.ChunkSize = 600
	}
	if s.Config.MaxActivePatches <= 0 {
		s.Config.MaxActivePatches = 12000
	}
	if s.Config.ResourceSeasonPeriod <= 0 {
		s.Config.ResourceSeasonPeriod = DefaultConfig().ResourceSeasonPeriod
	}
	if s.Version < 7 && s.Config.BrainCostPerConnection == 0 {
		s.Config.BrainCostPerConnection = DefaultConfig().BrainCostPerConnection
	}
	if e = s.Config.Validate(); e != nil {
		return nil, e
	}
	seed := s.Config.Seed
	if seed == 0 {
		seed = time.Now().UnixNano()
		s.Config.Seed = seed
	}
	source := newSimSource(seed)
	if s.Version >= 7 {
		source.state = s.RandomState
	}
	w := &World{Config: s.Config, Stats: s.Stats, Cells: s.Cells, Patches: s.Patches, Viruses: s.Viruses, Lineages: s.Lineages, Bonds: s.Bonds, Organisms: s.Organisms, Mutations: s.Mutations, nextID: s.NextID, nextOrganismID: s.NextOrganismID, nextVirusID: s.NextVirusID, random: source, rng: rand.New(source), chunks: map[string]bool{}, History: s.History}
	for _, l := range w.Lineages {
		if l.ID >= w.nextLineageID {
			w.nextLineageID = l.ID + 1
		}
	}
	if w.nextID == 0 {
		w.nextID = 1
	}
	if w.nextOrganismID == 0 {
		w.nextOrganismID = 1
	}
	for _, k := range s.Chunks {
		w.chunks[k] = true
	}
	if s.Version <= 2 {
		for i := range w.Cells {
			w.Cells[i].LineageID = w.nextLineageID
			w.Lineages = append(w.Lineages, Lineage{ID: w.nextLineageID, FounderCellID: w.Cells[i].ID, Generation: w.Cells[i].Generation})
			w.nextLineageID++
		}
	}
	if s.Version == 1 {
		for i := range w.Cells {
			w.Cells[i].OrganismID = w.nextOrganismID
			w.nextOrganismID++
			if w.Cells[i].OrganismID == 0 {
				w.Cells[i].OrganismID = uint64(i + 1)
			}
			if w.Cells[i].Genome.Adhesion == 0 {
				w.Cells[i].Genome.Adhesion = .1
			}
		}
	}
	if s.Version <= 3 {
		oldOrg := map[uint64][]Cell{}
		for _, c := range w.Cells {
			oldOrg[c.OrganismID] = append(oldOrg[c.OrganismID], c)
		}
		for _, group := range oldOrg {
			for i := 0; i < len(group); i++ {
				for j := i + 1; j < len(group); j++ {
					a, b := group[i], group[j]
					d := math.Hypot(a.X-b.X, a.Y-b.Y)
					if d < Express(a.Genome).CollisionRadius+Express(b.Genome).CollisionRadius+8 {
						w.Bonds = append(w.Bonds, Bond{A: a.ID, B: b.ID, Strength: .25, Elasticity: .25, RestLength: d, Maintenance: .01, Integrity: .75})
					}
				}
			}
		}
	}
	// Saves before v9 still used the legacy Connections field as their
	// active neural genome. From v9 onward Brain.Edges is authoritative: an
	// intentionally empty graph must remain empty rather than being rebuilt
	// from the archival legacy field.
	for i := range w.Cells {
		c := &w.Cells[i]
		if s.Version < 6 {
			c.Genome = normalizeGenome(c.Genome)
		}
		if s.Version < 9 && len(c.Genome.Brain.Edges) == 0 {
			for _, e := range c.Genome.Connections {
				if int(e.From) < brain.Inputs && int(e.To) < brain.LegacyOutputs {
					c.Genome.Brain.Edges = append(c.Genome.Brain.Edges, brain.Edge{From: brain.SensorNodeIDs[e.From], To: brain.OutputNode(int(e.To)), Weight: e.Weight})
				}
			}
		}
		if s.Version < 10 && len(c.BrainState) == brain.LegacyOutputs+len(c.Genome.Brain.Neurons) {
			oldState := c.BrainState
			c.BrainState = make([]float64, brain.Outputs+len(c.Genome.Brain.Neurons))
			copy(c.BrainState[:brain.LegacyOutputs], oldState[:brain.LegacyOutputs])
			copy(c.BrainState[brain.Outputs:], oldState[brain.LegacyOutputs:])
		}
		if len(c.BrainState) != len(c.Genome.Brain.Neurons)+brain.Outputs {
			c.BrainState = make([]float64, len(c.Genome.Brain.Neurons)+brain.Outputs)
		}
	}
	w.rebuildOrganisms()
	w.updateStats()
	return w, nil
}
func (w *World) WorldBounds() (float64, float64, float64, float64) {
	minX, minY, maxX, maxY := 0.0, 0.0, float64(w.Config.WorldWidth), float64(w.Config.WorldHeight)
	for _, c := range w.Cells {
		minX = math.Min(minX, c.X-100)
		minY = math.Min(minY, c.Y-100)
		maxX = math.Max(maxX, c.X+100)
		maxY = math.Max(maxY, c.Y+100)
	}
	return minX, minY, maxX, maxY
}

var _ = strings.TrimSpace

func toroidalDelta(from, to, size float64) float64 { return to - from }
