package sim

import "math"
import "vida-artificial/internal/brain"

type Config struct {
	WorldWidth              int     `json:"world_width"`
	WorldHeight             int     `json:"world_height"`
	InitialPopulation       int     `json:"initial_population"`
	MaxPopulation           int     `json:"max_population"`
	InitialLifespan         int     `json:"initial_lifespan"`
	ConnectionsPerCell      int     `json:"connections_per_cell"`
	ResourcePatches         int     `json:"resource_patches"`
	ResourceRegeneration    float64 `json:"resource_regeneration"`
	InitialEnergy           float64 `json:"initial_energy"`
	ReproductionEnergy      float64 `json:"reproduction_energy"`
	BaseMetabolism          float64 `json:"base_metabolism"`
	MutationRate            float64 `json:"mutation_rate"`
	AutosaveEveryTicks      int     `json:"autosave_every_ticks"`
	TickIntervalMS          int     `json:"tick_interval_ms"`
	Seed                    int64   `json:"seed"`
	ChunkSize               int     `json:"chunk_size"`
	MaxActivePatches        int     `json:"max_active_patches"`
	BrainCostPerConnection  float64 `json:"brain_cost_per_connection"`
	ResourceClusterStrength float64 `json:"resource_cluster_strength"`
	ResourceSeasonality     float64 `json:"resource_seasonality"`
	ResourceSeasonPeriod    int     `json:"resource_season_period"`
}

func DefaultConfig() Config {
	return Config{WorldWidth: 1800, WorldHeight: 1200, InitialPopulation: 200, MaxPopulation: 1500, InitialLifespan: 500, ConnectionsPerCell: 64, ResourcePatches: 220, ResourceRegeneration: 3.5, InitialEnergy: 85, ReproductionEnergy: 150, BaseMetabolism: .22, MutationRate: .035, AutosaveEveryTicks: 25, TickIntervalMS: 45, ChunkSize: 600, MaxActivePatches: 12000, BrainCostPerConnection: .00015, ResourceSeasonPeriod: 240}
}
func (c Config) Validate() error {
	if c.WorldWidth < 100 || c.WorldHeight < 100 || c.InitialPopulation < 1 || c.MaxPopulation < c.InitialPopulation || c.InitialLifespan < 10 || c.ConnectionsPerCell < 1 || c.ResourcePatches < 1 || c.ResourceRegeneration < 0 || c.InitialEnergy <= 0 || c.ReproductionEnergy <= c.InitialEnergy || c.BaseMetabolism < 0 || c.MutationRate < 0 || c.MutationRate > 1 || c.AutosaveEveryTicks < 1 || c.TickIntervalMS < 1 || c.BrainCostPerConnection < 0 || c.ResourceClusterStrength < 0 || c.ResourceClusterStrength > 1 || c.ResourceSeasonality < 0 || c.ResourceSeasonality > 1 || c.ResourceSeasonPeriod < 1 {
		return ErrInvalidConfig
	}
	return nil
}

var ErrInvalidConfig = &configError{}

type configError struct{}

func (*configError) Error() string {
	return "configuração inválida: verifique limites, população, energia e taxas"
}

type Connection struct {
	From   uint8   `json:"from"`
	To     uint8   `json:"to"`
	Weight float64 `json:"weight"`
}
type Genome struct {
	Connections          []Connection  `json:"connections"`
	Brain                brain.Network `json:"brain,omitempty"`
	Lifespan             int           `json:"lifespan"`
	Speed                float64       `json:"speed"`
	Efficiency           float64       `json:"efficiency"`
	ColorHue             float64       `json:"color_hue"`
	Sociality            float64       `json:"sociality"`
	Formation            uint8         `json:"formation"`
	FormationStrength    float64       `json:"formation_strength"`
	BodySize             float64       `json:"body_size"`
	BodyLength           float64       `json:"body_length"`
	BodyWidth            float64       `json:"body_width"`
	Acceleration         float64       `json:"acceleration"`
	Resistance           float64       `json:"resistance"`
	DigestiveEfficiency  float64       `json:"digestive_efficiency"`
	SensoryRange         float64       `json:"sensory_range"`
	ReproductiveCapacity float64       `json:"reproductive_capacity"`
	Shape                uint8         `json:"shape"`
	Adhesion             float64       `json:"adhesion"`
	Predation            float64       `json:"predation"`
	Defense              float64       `json:"defense"`
	Camouflage           float64       `json:"camouflage"`
	Decomposition        float64       `json:"decomposition"`
	PigmentShift         float64       `json:"pigment_shift"`
	Specialty            uint8         `json:"specialty"`
	SpecialtyStrength    float64       `json:"specialty_strength"`
	Diet                 [5]float64    `json:"diet"`
	Parasitism           float64       `json:"parasitism"`
}

// Phenotype is the deterministic expression of heritable genes used by the
// body, movement and ecological systems. It contains no per-frame randomness.
type Phenotype struct {
	Radius               float64 `json:"radius"`
	CollisionRadius      float64 `json:"collision_radius"`
	MassFactor           float64 `json:"mass_factor"`
	Length               float64 `json:"length"`
	Width                float64 `json:"width"`
	Hue                  float64 `json:"hue"`
	Shape                uint8   `json:"shape"`
	MaxSpeed             float64 `json:"max_speed"`
	Acceleration         float64 `json:"acceleration"`
	Resistance           float64 `json:"resistance"`
	MetabolicEfficiency  float64 `json:"metabolic_efficiency"`
	DigestiveEfficiency  float64 `json:"digestive_efficiency"`
	SensoryRange         float64 `json:"sensory_range"`
	ReproductiveCapacity float64 `json:"reproductive_capacity"`
}

func Express(g Genome) Phenotype {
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
	if g.Efficiency <= 0 {
		g.Efficiency = 1
	}
	if g.DigestiveEfficiency <= 0 {
		g.DigestiveEfficiency = 1
	}
	if g.SensoryRange <= 0 {
		g.SensoryRange = 360
	}
	hue := math.Mod(g.ColorHue+g.PigmentShift+360, 360)
	return Phenotype{Radius: g.BodySize, CollisionRadius: g.BodySize * math.Max(g.BodyLength, g.BodyWidth), MassFactor: g.BodySize * g.BodySize * g.BodyLength * g.BodyWidth, Length: g.BodyLength, Width: g.BodyWidth, Hue: hue, Shape: g.Shape, MaxSpeed: g.Speed, Acceleration: g.Acceleration, Resistance: g.Resistance, MetabolicEfficiency: g.Efficiency, DigestiveEfficiency: g.DigestiveEfficiency, SensoryRange: g.SensoryRange, ReproductiveCapacity: g.ReproductiveCapacity}
}

type Cell struct {
	ID                    uint64                 `json:"id"`
	ParentID              uint64                 `json:"parent_id"`
	LineageID             uint64                 `json:"lineage_id"`
	OrganismID            uint64                 `json:"organism_id"`
	X                     float64                `json:"x"`
	Y                     float64                `json:"y"`
	VX                    float64                `json:"vx"`
	VY                    float64                `json:"vy"`
	Orientation           float64                `json:"orientation"`
	BrainState            []float64              `json:"brain_state,omitempty"`
	LastSensors           [brain.Inputs]float64  `json:"last_sensors,omitempty"`
	LastOutputs           [brain.Outputs]float64 `json:"last_outputs,omitempty"`
	LastActionResults     [brain.Outputs]float64 `json:"last_action_results,omitempty"`
	HasFed                bool                   `json:"has_fed,omitempty"`
	FirstMealAge          int                    `json:"first_meal_age,omitempty"`
	HasDetectedFood       bool                   `json:"has_detected_food,omitempty"`
	FirstFoodDetectionAge int                    `json:"first_food_detection_age,omitempty"`
	Collision             float64                `json:"collision,omitempty"`
	Age                   int                    `json:"age"`
	Energy                float64                `json:"energy"`
	Health                float64                `json:"health"`
	Genome                Genome                 `json:"genome"`
	Generation            int                    `json:"generation"`
	Role                  string                 `json:"role"`
	Infection             float64                `json:"infection"`
	Specialty             string                 `json:"specialty"`
	MutationHistory       []MutationEvent        `json:"mutation_history,omitempty"`
}

type MutationEvent struct {
	Tick    uint64   `json:"tick"`
	Changes []string `json:"changes"`
}
type Bond struct {
	A           uint64  `json:"a"`
	B           uint64  `json:"b"`
	Strength    float64 `json:"strength"`
	Elasticity  float64 `json:"elasticity"`
	RestLength  float64 `json:"rest_length"`
	Maintenance float64 `json:"maintenance"`
	Integrity   float64 `json:"integrity"`
}
type Organism struct {
	ID                  uint64   `json:"id"`
	LineageID           uint64   `json:"lineage_id"`
	CellIDs             []uint64 `json:"cell_ids"`
	Energy              float64  `json:"energy"`
	StructuralIntegrity float64  `json:"structural_integrity"`
	GrowthHistory       []uint64 `json:"growth_history"`
	CanReproduce        bool     `json:"can_reproduce"`
}
type Mutation struct {
	LineageID  uint64   `json:"lineage_id"`
	ParentID   uint64   `json:"parent_id"`
	Tick       uint64   `json:"tick"`
	Changes    []string `json:"changes"`
	Ancestor   Genome   `json:"ancestor"`
	Descendant Genome   `json:"descendant"`
}
type Patch struct {
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Energy   float64 `json:"energy"`
	Capacity float64 `json:"capacity"`
	Kind     string  `json:"kind"`
}
type Virus struct {
	ID     uint64  `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	HostID uint64  `json:"host_id"`
	Energy float64 `json:"energy"`
	Age    int     `json:"age"`
	Spread float64 `json:"spread"`
}
type Stats struct {
	Tick                            uint64     `json:"tick"`
	Population                      int        `json:"population"`
	Organisms                       int        `json:"organisms"`
	Multicellular                   int        `json:"multicellular"`
	Births                          uint64     `json:"births"`
	Deaths                          uint64     `json:"deaths"`
	Predations                      uint64     `json:"predations"`
	Infections                      uint64     `json:"infections"`
	MeanAge                         float64    `json:"mean_age"`
	MeanLifespan                    float64    `json:"mean_lifespan"`
	MeanEnergy                      float64    `json:"mean_energy"`
	MeanGeneration                  float64    `json:"mean_generation"`
	Lineages                        int        `json:"lineages"`
	Mutations                       uint64     `json:"mutations"`
	Extinctions                     uint64     `json:"extinctions"`
	SurvivalRate                    float64    `json:"survival_rate"`
	DescendantsPerCreature          float64    `json:"descendants_per_creature"`
	GeneticDiversity                float64    `json:"genetic_diversity"`
	NeuralDiversity                 float64    `json:"neural_diversity"`
	DominantLineageID               uint64     `json:"dominant_lineage_id"`
	DominantLineagePopulation       int        `json:"dominant_lineage_population"`
	MeanBodySize                    float64    `json:"mean_body_size"`
	MeanSpeed                       float64    `json:"mean_speed"`
	MeanResistance                  float64    `json:"mean_resistance"`
	MeanDigestiveEfficiency         float64    `json:"mean_digestive_efficiency"`
	MeanSensoryRange                float64    `json:"mean_sensory_range"`
	MeanReproductiveCapacity        float64    `json:"mean_reproductive_capacity"`
	BodySizeBins                    [8]uint64  `json:"body_size_bins"`
	SpeedBins                       [8]uint64  `json:"speed_bins"`
	ResistanceBins                  [8]uint64  `json:"resistance_bins"`
	DigestiveEfficiencyBins         [8]uint64  `json:"digestive_efficiency_bins"`
	SensoryRangeBins                [8]uint64  `json:"sensory_range_bins"`
	ReproductiveCapacityBins        [8]uint64  `json:"reproductive_capacity_bins"`
	EnergyConsumed                  float64    `json:"energy_consumed"`
	EnergyObtainedFood              float64    `json:"energy_obtained_food"`
	FoodEnergyRemoved               float64    `json:"food_energy_removed"`
	ReproductionEnergySpent         float64    `json:"reproduction_energy_spent"`
	FoodDetectedCreatureCycles      uint64     `json:"food_detected_creature_cycles"`
	PositiveFeedWithFood            uint64     `json:"positive_feed_with_food"`
	FoodMovementAlignmentTotal      float64    `json:"food_movement_alignment_total"`
	FoodMovementSamples             uint64     `json:"food_movement_samples"`
	FoodContactCreatureCycles       uint64     `json:"food_contact_creature_cycles"`
	FeedingAttempts                 uint64     `json:"feeding_attempts"`
	SuccessfulFeeds                 uint64     `json:"successful_feeds"`
	FirstMealAgeTotal               uint64     `json:"first_meal_age_total"`
	FirstMealCount                  uint64     `json:"first_meal_count"`
	FirstFoodDetectionAgeTotal      uint64     `json:"first_food_detection_age_total"`
	FirstFoodDetectionCount         uint64     `json:"first_food_detection_count"`
	NeverFedDeaths                  uint64     `json:"never_fed_deaths"`
	NeverFedPopulation              int        `json:"never_fed_population"`
	NeverDetectedDeaths             uint64     `json:"never_detected_deaths"`
	NeverDetectedPopulation         int        `json:"never_detected_population"`
	EnergyDeaths                    uint64     `json:"energy_deaths"`
	AgeDeaths                       uint64     `json:"age_deaths"`
	HealthDeaths                    uint64     `json:"health_deaths"`
	PredationDeaths                 uint64     `json:"predation_deaths"`
	CreatureCycles                  uint64     `json:"creature_cycles"`
	ImmobileCreatureCycles          uint64     `json:"immobile_creature_cycles"`
	ResourceEnergy                  float64    `json:"resource_energy"`
	OccupiedResourcePatches         int        `json:"occupied_resource_patches"`
	FoodEnergyByQuadrant            [4]float64 `json:"food_energy_by_quadrant"`
	PopulationByQuadrant            [4]int     `json:"population_by_quadrant"`
	DeathsByQuadrant                [4]uint64  `json:"deaths_by_quadrant"`
	NeuralSimilaritySamples         uint64     `json:"neural_similarity_samples"`
	NeuralStructuralSimilarityTotal float64    `json:"neural_structural_similarity_total"`
	NeuralWeightSimilarityTotal     float64    `json:"neural_weight_similarity_total"`
	NeuralStructuralChanges         uint64     `json:"neural_structural_changes"`
	MovementDistanceTotal           float64    `json:"movement_distance_total"`
	ThreatResponseAlignmentTotal    float64    `json:"threat_response_alignment_total"`
	ThreatResponseSamples           uint64     `json:"threat_response_samples"`
	InteractionAttempts             uint64     `json:"interaction_attempts"`
	InteractionSuccesses            uint64     `json:"interaction_successes"`
	BehavioralDiversity             float64    `json:"behavioral_diversity"`
}

// Lineage records a branch created by an inheritable genome change.
type Lineage struct {
	ID            uint64 `json:"id"`
	ParentID      uint64 `json:"parent_id"`
	FounderCellID uint64 `json:"founder_cell_id"`
	Generation    int    `json:"generation"`
	FoundedTick   uint64 `json:"founded_tick"`
	Extinct       bool   `json:"extinct"`
}
type Snapshot struct {
	Version        int        `json:"version"`
	Config         Config     `json:"config"`
	Stats          Stats      `json:"stats"`
	NextID         uint64     `json:"next_id"`
	NextOrganismID uint64     `json:"next_organism_id"`
	NextVirusID    uint64     `json:"next_virus_id"`
	Cells          []Cell     `json:"cells"`
	Patches        []Patch    `json:"patches"`
	Viruses        []Virus    `json:"viruses"`
	Chunks         []string   `json:"chunks"`
	Lineages       []Lineage  `json:"lineages,omitempty"`
	Bonds          []Bond     `json:"bonds,omitempty"`
	Organisms      []Organism `json:"organisms,omitempty"`
	Mutations      []Mutation `json:"mutations,omitempty"`
	RandomState    uint64     `json:"random_state,omitempty"`
	History        []Stats    `json:"history,omitempty"`
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
