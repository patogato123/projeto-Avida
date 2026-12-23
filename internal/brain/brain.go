// Package brain implements a heritable neural graph with stable node IDs.
// Sensor IDs 0..13 and action IDs 14..18 retain their historical values.
// Extended sensors/actions use reserved IDs so hidden IDs 19..63 stay stable.
package brain

import (
	"math"
	"math/rand"
)

const (
	LegacyInputs  = 14
	LegacyOutputs = 5
	Inputs        = 20
	Outputs       = 6
	OutputFirst   = 14
	FirstHidden   = 19
	MaxNeurons    = 64
	MaxEdges      = 256
)

const (
	Rotate = iota
	Accelerate
	Brake
	Feed
	Reproduce
	Interact
)

const (
	Tanh uint8 = iota
	ReLU
	Sigmoid
	Linear
)

var SensorNodeIDs = [Inputs]uint8{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 64, 65, 66, 67, 68, 69}

var actionNodeIDs = [Outputs]uint8{14, 15, 16, 17, 18, 71}

func OutputNode(action int) uint8 {
	if action < 0 || action >= Outputs {
		return 255
	}
	return actionNodeIDs[action]
}

// Node is a graph edge endpoint ID, stable across saves. Hidden-node activation
// codes align with Network.Neurons; absent entries mean tanh for legacy saves.
type Edge struct {
	From   uint8   `json:"from"`
	To     uint8   `json:"to"`
	Weight float64 `json:"weight"`
}
type Network struct {
	Neurons     []uint8 `json:"neurons,omitempty"`
	Edges       []Edge  `json:"edges"`
	Activations []uint8 `json:"activations,omitempty"`
}

type Comparison struct {
	SharedEdges             int     `json:"shared_edges"`
	AddedEdges              int     `json:"added_edges"`
	RemovedEdges            int     `json:"removed_edges"`
	ChangedWeights          int     `json:"changed_weights"`
	AddedNeurons            int     `json:"added_neurons"`
	RemovedNeurons          int     `json:"removed_neurons"`
	ActivationChanges       int     `json:"activation_changes"`
	MeanAbsoluteWeightDelta float64 `json:"mean_absolute_weight_delta"`
	StructuralSimilarity    float64 `json:"structural_similarity"`
	WeightSimilarity        float64 `json:"weight_similarity"`
}

func (n Network) stateSize() int { return Outputs + len(n.Neurons) }
func (n Network) nodeIndex(id uint8) (int, bool) {
	for i, sensor := range SensorNodeIDs {
		if sensor == id {
			return i, true
		}
	}
	for action, node := range actionNodeIDs {
		if id == node {
			return Inputs + action, true
		}
	}
	for i, hidden := range n.Neurons {
		if hidden == id {
			return Inputs + Outputs + i, true
		}
	}
	return 0, false
}
func (n Network) valid() bool {
	if Inputs+Outputs+len(n.Neurons) > MaxNeurons || len(n.Edges) > MaxEdges {
		return false
	}
	var used [64]bool
	for i, id := range n.Neurons {
		if id < FirstHidden || id >= 64 || used[id] {
			return false
		}
		used[id] = true
		if i < len(n.Activations) && n.Activations[i] > Linear {
			return false
		}
	}
	return true
}

// Evaluate writes the next persistent state into nextState. Callers can pass
// the creature's current state as both state and nextState: the fixed workspace
// is local, so the state changes only after all recurrent passes finish.
func (n Network) Evaluate(input [Inputs]float64, state, nextState []float64) [Outputs]float64 {
	var out [Outputs]float64
	if !n.valid() {
		return out
	}
	count := Inputs + Outputs + len(n.Neurons)
	var a, next [MaxNeurons]float64
	var index [256]int
	var valid [256]bool
	for i, sensor := range SensorNodeIDs {
		index[sensor] = i
		valid[sensor] = true
	}
	for i := 0; i < Outputs; i++ {
		id := OutputNode(i)
		index[id] = Inputs + i
		valid[id] = true
	}
	for i, hidden := range n.Neurons {
		index[hidden] = Inputs + Outputs + i
		valid[hidden] = true
	}
	copy(a[:Inputs], input[:])
	copy(a[Inputs:count], state)
	for pass := 0; pass < 3; pass++ {
		copy(next[:Inputs], a[:Inputs])
		for _, edge := range n.Edges {
			from, to := index[edge.From], index[edge.To]
			if valid[edge.From] && valid[edge.To] && to >= Inputs && isFinite(edge.Weight) {
				next[to] += a[from] * edge.Weight
			}
		}
		for i := Inputs; i < count; i++ {
			if i < Inputs+Outputs {
				next[i] = math.Tanh(next[i])
				continue
			}
			hidden := i - Inputs - Outputs
			activation := Tanh
			if hidden < len(n.Activations) && n.Activations[hidden] <= Linear {
				activation = n.Activations[hidden]
			}
			next[i] = activate(activation, next[i])
		}
		a, next = next, a
	}
	copy(out[:], a[Inputs:Inputs+Outputs])
	if len(nextState) >= Outputs+len(n.Neurons) {
		copy(nextState, a[Inputs:count])
	}
	return out
}

// Step preserves the original API used by old saves and tests.
func (n Network) Step(input [Inputs]float64, state []float64) ([Outputs]float64, []float64) {
	next := make([]float64, n.stateSize())
	out := n.Evaluate(input, state, next)
	return out, next
}
func (n Network) Run(input [Inputs]float64) [Outputs]float64 { return n.Evaluate(input, nil, nil) }

func activate(kind uint8, x float64) float64 {
	switch kind {
	case ReLU:
		if x > 0 {
			return math.Min(x, 1)
		}
		return 0
	case Sigmoid:
		return 2/(1+math.Exp(-clamp(x, -30, 30))) - 1
	case Linear:
		return clamp(x, -1, 1)
	default:
		return math.Tanh(x)
	}
}
func isFinite(v float64) bool         { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func clamp(x, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, x)) }

// Mutate applies bounded weight, edge, topology and hidden-activation changes.
// Structural edits are independently rare and always keep the graph valid.
func (n Network) Mutate(r *rand.Rand, rate float64) (Network, bool) {
	c := Network{Neurons: append([]uint8(nil), n.Neurons...), Edges: append([]Edge(nil), n.Edges...), Activations: append([]uint8(nil), n.Activations...)}
	if len(c.Activations) != len(c.Neurons) {
		normalized := make([]uint8, len(c.Neurons))
		copy(normalized, c.Activations)
		c.Activations = normalized
	}
	changed := false
	for i := range c.Edges {
		if r.Float64() < rate {
			c.Edges[i].Weight = clamp(c.Edges[i].Weight+r.NormFloat64()*.2, -3, 3)
			changed = true
		}
	}
	// Hidden-node addition retains a two-edge path through the new node.
	if r.Float64() < rate*.2 && len(c.Neurons)+Inputs+Outputs < MaxNeurons && len(c.Edges)+2 <= MaxEdges {
		used := map[uint8]bool{}
		for _, id := range c.Neurons {
			used[id] = true
		}
		id := uint8(FirstHidden)
		for used[id] && id < 64 {
			id++
		}
		if id < 64 {
			c.Neurons = append(c.Neurons, id)
			c.Activations = append(c.Activations, Tanh)
			sortHidden(&c)
			from := SensorNodeIDs[r.Intn(Inputs)]
			to := OutputNode(r.Intn(Outputs))
			c.Edges = append(c.Edges, Edge{From: from, To: id, Weight: r.NormFloat64() * .5}, Edge{From: id, To: to, Weight: r.NormFloat64() * .5})
			changed = true
		}
	} else if len(c.Neurons) > 0 && r.Float64() < rate*.1 {
		id := c.Neurons[len(c.Neurons)-1]
		c.Neurons = c.Neurons[:len(c.Neurons)-1]
		if len(c.Activations) > len(c.Neurons) {
			c.Activations = c.Activations[:len(c.Neurons)]
		}
		kept := c.Edges[:0]
		for _, edge := range c.Edges {
			if edge.From != id && edge.To != id {
				kept = append(kept, edge)
			}
		}
		c.Edges = kept
		changed = true
	}
	if len(c.Edges) < MaxEdges && r.Float64() < rate*.12 {
		froms := append([]uint8(nil), SensorNodeIDs[:]...)
		for i := 0; i < Outputs; i++ {
			froms = append(froms, OutputNode(i))
		}
		froms = append(froms, c.Neurons...)
		tos := make([]uint8, 0, Outputs+len(c.Neurons))
		for i := 0; i < Outputs; i++ {
			tos = append(tos, OutputNode(i))
		}
		tos = append(tos, c.Neurons...)
		from, to := froms[r.Intn(len(froms))], tos[r.Intn(len(tos))]
		if from != to && !hasEdge(c.Edges, from, to) {
			c.Edges = append(c.Edges, Edge{From: from, To: to, Weight: r.NormFloat64() * .5})
			changed = true
		}
	} else if len(c.Edges) > 0 && r.Float64() < rate*.08 {
		i := r.Intn(len(c.Edges))
		c.Edges = append(c.Edges[:i], c.Edges[i+1:]...)
		changed = true
	}
	for i := range c.Activations {
		if r.Float64() < rate*.06 {
			next := uint8(r.Intn(4))
			if next == c.Activations[i] {
				next = (next + 1) % 4
			}
			c.Activations[i] = next
			changed = true
		}
	}
	return c, changed
}
func sortHidden(n *Network) {
	for i := 1; i < len(n.Neurons); i++ {
		for j := i; j > 0 && n.Neurons[j] < n.Neurons[j-1]; j-- {
			n.Neurons[j], n.Neurons[j-1] = n.Neurons[j-1], n.Neurons[j]
			if len(n.Activations) == len(n.Neurons) {
				n.Activations[j], n.Activations[j-1] = n.Activations[j-1], n.Activations[j]
			}
		}
	}
}
func hasEdge(edges []Edge, from, to uint8) bool {
	for _, e := range edges {
		if e.From == from && e.To == to {
			return true
		}
	}
	return false
}

func Compare(a, b Network) Comparison {
	var c Comparison
	am := make(map[[2]uint8]float64, len(a.Edges))
	bm := make(map[[2]uint8]float64, len(b.Edges))
	for _, e := range a.Edges {
		am[[2]uint8{e.From, e.To}] = e.Weight
	}
	for _, e := range b.Edges {
		bm[[2]uint8{e.From, e.To}] = e.Weight
	}
	union, intersection := 0, 0
	delta := 0.0
	for k, aw := range am {
		if bw, ok := bm[k]; ok {
			intersection++
			delta += math.Abs(aw - bw)
			if aw != bw {
				c.ChangedWeights++
			}
		} else {
			c.RemovedEdges++
		}
		union++
	}
	for k := range bm {
		if _, ok := am[k]; !ok {
			c.AddedEdges++
			union++
		}
	}
	c.SharedEdges = intersection
	c.MeanAbsoluteWeightDelta = delta / math.Max(1, float64(intersection))
	if union == 0 {
		c.StructuralSimilarity = 1
	} else {
		c.StructuralSimilarity = float64(intersection) / float64(union)
	}
	if intersection == 0 {
		c.WeightSimilarity = 0
	} else {
		c.WeightSimilarity = clamp(1-c.MeanAbsoluteWeightDelta/6, 0, 1)
	}
	an, bn := map[uint8]uint8{}, map[uint8]uint8{}
	for i, id := range a.Neurons {
		act := Tanh
		if i < len(a.Activations) {
			act = a.Activations[i]
		}
		an[id] = act
	}
	for i, id := range b.Neurons {
		act := Tanh
		if i < len(b.Activations) {
			act = b.Activations[i]
		}
		bn[id] = act
	}
	for id, aa := range an {
		if ba, ok := bn[id]; ok {
			if aa != ba {
				c.ActivationChanges++
			}
		} else {
			c.RemovedNeurons++
		}
	}
	for id := range bn {
		if _, ok := an[id]; !ok {
			c.AddedNeurons++
		}
	}
	return c
}
