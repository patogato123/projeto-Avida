package sim

import (
	"math"
	"vida-artificial/internal/brain"
)

const (
	maxOrganismCells   = 10
	minFusionAdhesion  = 0.35
	minFusionSociality = 0.35
)

func (w *World) fuseOrganismsVoluntarily() {
	if len(w.Cells) < 2 {
		return
	}
	orgSizes := make(map[uint64]int, len(w.Organisms))
	for _, o := range w.Organisms {
		orgSizes[o.ID] = len(o.CellIDs)
	}
	bonded := make(map[[2]uint64]bool, len(w.Bonds))
	for _, b := range w.Bonds {
		bonded[[2]uint64{b.A, b.B}] = true
		bonded[[2]uint64{b.B, b.A}] = true
	}

	wantsFuse := func(c *Cell) bool {
		if c.Energy < 35 || c.Health < 40 {
			return false
		}
		if c.Genome.Adhesion < minFusionAdhesion && c.Genome.Specialty != 5 {
			return false
		}
		if c.Genome.Sociality < minFusionSociality && c.Genome.Specialty != 0 {
			return false
		}
		// Usa o canal Interact negativo como sinal cooperativo/acoplamento,
		// mantendo o positivo reservado para ataque/interação agressiva.
		return c.LastOutputs[brain.Interact] < -0.25
	}

	grid := w.buildGrid(48)
	added := 0
	for i := range w.Cells {
		a := &w.Cells[i]
		if !wantsFuse(a) || orgSizes[a.OrganismID] >= maxOrganismCells {
			continue
		}
		visitNearbyIndicesRadius(grid, a.X, a.Y, 48, 48, func(j int) {
			if j <= i || added >= 32 {
				return
			}
			b := &w.Cells[j]
			if a.OrganismID == b.OrganismID || !wantsFuse(b) {
				return
			}
			if orgSizes[a.OrganismID]+orgSizes[b.OrganismID] > maxOrganismCells {
				return
			}
			if bonded[[2]uint64{a.ID, b.ID}] {
				return
			}
			d := math.Hypot(a.X-b.X, a.Y-b.Y)
			reach := Express(a.Genome).CollisionRadius + Express(b.Genome).CollisionRadius + 5
			if d > reach {
				return
			}
			strength := clamp((a.Genome.Adhesion+b.Genome.Adhesion)*0.5+0.15, 0.2, 1)
			w.Bonds = append(w.Bonds, Bond{
				A:           a.ID,
				B:           b.ID,
				Strength:    strength,
				Elasticity:  0.35,
				RestLength:  math.Max(2, d),
				Maintenance: 0.012,
				Integrity:   1,
			})
			bonded[[2]uint64{a.ID, b.ID}] = true
			bonded[[2]uint64{b.ID, a.ID}] = true
			orgSizes[a.OrganismID] += orgSizes[b.OrganismID]
			added++
		})
	}
	if added > 0 {
		w.rebuildOrganisms()
	}
}
