package brain

import (
	"math/rand"
	"reflect"
	"testing"
)

func TestHiddenNodeExecutesAndMutatesStructurally(t *testing.T) {
	n := Network{Neurons: []uint8{FirstHidden}, Edges: []Edge{{From: 0, To: FirstHidden, Weight: 1}, {From: FirstHidden, To: OutputNode(0), Weight: 1}}}
	var in [Inputs]float64
	in[0] = 1
	if n.Run(in)[0] <= 0 {
		t.Fatal("hidden neuron did not drive output")
	}
	r := rand.New(rand.NewSource(4))
	got, changed := n.Mutate(r, 1)
	if !changed {
		t.Fatal("mutation was not reported")
	}
	if reflect.DeepEqual(got, n) {
		t.Fatal("mutation produced no structural/weight change")
	}
}

func TestPersistentStateCarriesRecurrentActivation(t *testing.T) {
	n := Network{Neurons: []uint8{FirstHidden}, Edges: []Edge{{From: 0, To: FirstHidden, Weight: 1}, {From: FirstHidden, To: FirstHidden, Weight: .8}, {From: FirstHidden, To: OutputNode(0), Weight: 1}}}
	var in [Inputs]float64
	in[0] = 1
	first, state := n.Step(in, nil)
	in[0] = 0
	second, next := n.Step(in, state)
	if len(state) != Outputs+1 || len(next) != Outputs+1 || first[0] == 0 || second[0] == 0 || state[Outputs] == next[Outputs] {
		t.Fatalf("expected recurrent activation to persist: first=%v second=%v state=%v", first, second, state)
	}
}

func TestActionOutputsRespondIndependentlyToInputs(t *testing.T) {
	n := Network{Edges: []Edge{{From: 0, To: OutputNode(0), Weight: 2}, {From: 1, To: OutputNode(1), Weight: 2}}}
	var a, b [Inputs]float64
	a[0], b[1] = 1, 1
	outA, outB := n.Run(a), n.Run(b)
	if outA[0] <= 0 || outA[1] != 0 || outB[1] <= 0 || outB[0] != 0 {
		t.Fatalf("action channels are coupled or inactive: %v %v", outA, outB)
	}
}

func TestWeightMutationChangesActionUnderFixedSensorInput(t *testing.T) {
	n := Network{Edges: []Edge{{From: 0, To: OutputNode(Rotate), Weight: .2}}}
	var in [Inputs]float64
	in[0] = 1
	before := n.Run(in)[Rotate]
	mutated, _ := n.Mutate(rand.New(rand.NewSource(177)), 1)
	after := mutated.Run(in)[Rotate]
	if before == after {
		t.Fatalf("heritable mutation did not change controlled action: %.5f", before)
	}
}

func TestHiddenActivationChangesNetworkResponse(t *testing.T) {
	base := Network{Neurons: []uint8{FirstHidden}, Edges: []Edge{{From: 0, To: FirstHidden, Weight: 1}, {From: FirstHidden, To: OutputNode(Rotate), Weight: 1}}}
	relu := base
	relu.Activations = []uint8{ReLU}
	var input [Inputs]float64
	input[0] = -.5
	if base.Run(input)[Rotate] == relu.Run(input)[Rotate] {
		t.Fatal("activation gene did not change response")
	}
	cmp := Compare(base, relu)
	if cmp.ActivationChanges != 1 {
		t.Fatalf("activation difference not reported: %+v", cmp)
	}
}

func TestEvaluateUpdatesIndividualStateInPlace(t *testing.T) {
	n := Network{Neurons: []uint8{FirstHidden}, Edges: []Edge{{From: 0, To: FirstHidden, Weight: 1}, {From: FirstHidden, To: FirstHidden, Weight: .8}, {From: FirstHidden, To: OutputNode(Feed), Weight: 1}}}
	var state [Outputs + 1]float64
	var input [Inputs]float64
	input[0] = 1
	first := n.Evaluate(input, state[:], state[:])
	before := state[Outputs]
	input[0] = 0
	second := n.Evaluate(input, state[:], state[:])
	if first[Feed] == 0 || second[Feed] == 0 || state[Outputs] == before {
		t.Fatalf("in-place recurrent state did not persist: %v %v %v", first, second, state)
	}
}

func TestCompareFindsTopologyAndWeightDifferences(t *testing.T) {
	a := Network{Edges: []Edge{{From: 0, To: OutputNode(Feed), Weight: 1}}}
	b := Network{Neurons: []uint8{FirstHidden}, Edges: []Edge{{From: 1, To: OutputNode(Feed), Weight: 2}}}
	c := Compare(a, b)
	if c.AddedEdges != 1 || c.RemovedEdges != 1 || c.AddedNeurons != 1 || c.StructuralSimilarity != 0 {
		t.Fatalf("incorrect comparison: %+v", c)
	}
}
