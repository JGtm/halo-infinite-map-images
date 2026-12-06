package himap

// plan_par_mode_famille.go — LE RETRAIT D'UNE FAMILLE DE MODE, pour CalculePlanParMode (etapes 3
// et 4 de la methode, en tete de plan_par_mode.go).

import (
	"math"
	"sort"

	"github.com/JGtm/halo-infinite-files-reader/hinavmesh"
	"github.com/JGtm/halo-infinite-files-reader/mapvar"
)

// etatFamille porte les deux inondations d'une famille.
type etatFamille struct {
	actifsB  []bool
	atteintA []bool
	atteintB []bool
}

// coupe dit si l'echantillon est atteint sans les fermants etiquetes et ne l'est plus avec.
func (e etatFamille) coupe(s int32) bool { return e.atteintA[s] && !e.atteintB[s] }

// retraitDeFamille calcule le retrait de la famille et sa ligne de bilan. `horsPlan` recoit
// l'index des points d'apparition actifs qu'aucun echantillon ne porte.
func (g *grillePlan) retraitDeFamille(m *hinavmesh.Maillage, famille string, fs fermantsVariante,
	apparitions []mapvar.Object, opts OptionsPlanParMode, horsPlan map[int]bool) (RetraitFamille, BilanFamilleMode) {
	b := BilanFamilleMode{Famille: famille}
	for _, f := range fs.liste {
		if f.etiquete && f.actifDans(famille) {
			b.FermantsActifs++
		}
	}
	actifsA := fs.actifs(famille, false)
	et := etatFamille{actifsB: fs.actifs(famille, true)}
	var grainesA, grainesB []int32
	for _, o := range apparitions {
		if !o.SpawnsIn(famille) {
			continue
		}
		sa := g.graine(o.Pos.X, o.Pos.Y, o.Pos.Z, actifsA)
		if sa < 0 {
			horsPlan[o.Index] = true
			continue
		}
		b.Apparitions++
		grainesA = append(grainesA, sa)
		if sb := g.graine(o.Pos.X, o.Pos.Y, o.Pos.Z, et.actifsB); sb >= 0 {
			grainesB = append(grainesB, sb)
		}
	}
	if b.Apparitions == 0 {
		b.Statut = StatutFamilleSansApparition
		return RetraitFamille{}, b
	}
	et.atteintA = g.inonde(grainesA, actifsA)
	et.atteintB = g.inonde(grainesB, et.actifsB)
	retirees := g.facesRetirees(et, &b)
	r := RetraitFamille{Famille: famille}
	raisons := g.raisonsDesZonesCoupees(et, fs)
	for _, faces := range regionsDeFaces(m, retirees) {
		reg := g.region(m, faces, raisons, fs)
		if reg.Aire < opts.AireRegionMin {
			b.RegionsIgnorees++
			continue
		}
		r.Regions = append(r.Regions, reg)
		r.Aire += reg.Aire
	}
	triRegions(r.Regions)
	b.Regions, b.AireRetiree = len(r.Regions), r.Aire
	if g.aireGardee > 0 {
		r.Part = r.Aire / g.aireGardee
	}
	b.Part = r.Part
	switch {
	case len(r.Regions) == 0:
		b.Statut = StatutFamilleIdentique
	case r.Part > opts.PartMax:
		b.Statut = StatutFamilleRefusee
	default:
		b.Statut = StatutFamilleDifferente
	}
	return r, b
}

// facesRetirees rend, par face, si elle est retiree : atteinte par A, aucun echantillon atteint
// par B, et au moins un echantillon coupe hors de tout fermant actif. Cumule l'aire coupee.
func (g *grillePlan) facesRetirees(et etatFamille, b *BilanFamilleMode) []bool {
	out := make([]bool, len(g.garde))
	aireEch := g.pas * g.pas
	for f := range g.garde {
		if !g.garde[f] {
			continue
		}
		var a, atteintB, libres int
		for s := g.debutFace[f]; s < g.debutFace[f+1]; s++ {
			if et.atteintA[s] {
				a++
			}
			if et.atteintB[s] {
				atteintB++
			}
			if et.coupe(s) && !g.bloque(s, et.actifsB) {
				libres++
				b.AireCoupee += aireEch
			}
		}
		out[f] = a > 0 && atteintB == 0 && libres > 0
	}
	return out
}

// raisonsDesZonesCoupees rend, par echantillon coupe, l'ensemble (trie) des fermants etiquetes
// actifs qui couvrent un echantillon de sa zone coupee (composante des echantillons coupes).
func (g *grillePlan) raisonsDesZonesCoupees(et etatFamille, fs fermantsVariante) map[int32][]int32 {
	zone := make([]int32, len(g.ech))
	for i := range zone {
		zone[i] = -1
	}
	out := map[int32][]int32{}
	var parZone [][]int32
	for s0 := range g.ech {
		if zone[s0] >= 0 || !et.coupe(int32(s0)) {
			continue
		}
		id := int32(len(parZone))
		vus := map[int32]bool{}
		file := []int32{int32(s0)}
		zone[s0] = id
		for len(file) > 0 {
			s := file[len(file)-1]
			file = file[:len(file)-1]
			for _, c := range g.couvreurs[g.debutCouvreurs[s]:g.debutCouvreurs[s+1]] {
				if fs.liste[c].etiquete && et.actifsB[c] {
					vus[c] = true
				}
			}
			for _, v := range g.voisins[g.debutVoisins[s]:g.debutVoisins[s+1]] {
				if zone[v] < 0 && et.coupe(v) {
					zone[v] = id
					file = append(file, v)
				}
			}
		}
		liste := make([]int32, 0, len(vus))
		for c := range vus {
			liste = append(liste, c)
		}
		sort.Slice(liste, func(i, j int) bool { return liste[i] < liste[j] })
		parZone = append(parZone, liste)
	}
	for s, id := range zone {
		if id >= 0 {
			out[int32(s)] = parZone[id]
		}
	}
	return out
}

// regionsDeFaces rend les composantes des faces retirees (sommet partage), chacune triee.
func regionsDeFaces(m *hinavmesh.Maillage, retirees []bool) [][]int {
	parent := make([]int, len(m.Faces))
	for i := range parent {
		parent[i] = i
	}
	trouve := func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	premiere := map[int32]int{}
	for f, face := range m.Faces {
		if !retirees[f] {
			continue
		}
		for _, s := range face.Sommets {
			if p, ok := premiere[s]; ok {
				parent[trouve(f)] = trouve(p)
			} else {
				premiere[s] = f
			}
		}
	}
	groupes := map[int][]int{}
	var racines []int
	for f := range m.Faces {
		if !retirees[f] {
			continue
		}
		r := trouve(f)
		if _, ok := groupes[r]; !ok {
			racines = append(racines, r)
		}
		groupes[r] = append(groupes[r], f)
	}
	out := make([][]int, 0, len(racines))
	for _, r := range racines {
		out = append(out, groupes[r])
	}
	return out
}

// region decrit les faces `faces` comme une region retiree.
func (g *grillePlan) region(m *hinavmesh.Maillage, faces []int,
	raisons map[int32][]int32, fs fermantsVariante) RegionRetiree {
	r := RegionRetiree{Faces: faces, Min: [2]float64{math.Inf(1), math.Inf(1)},
		Max: [2]float64{math.Inf(-1), math.Inf(-1)}}
	dedans := make([]bool, len(m.Faces))
	vus := map[int32]bool{}
	var cx, cy float64
	for _, f := range faces {
		dedans[f] = true
		a := g.aireFace[f]
		r.Aire += a
		var fx, fy float64
		pts := m.Contour(m.Faces[f])
		for _, p := range pts {
			fx, fy = fx+p.X, fy+p.Y
			r.Min = [2]float64{math.Min(r.Min[0], p.X), math.Min(r.Min[1], p.Y)}
			r.Max = [2]float64{math.Max(r.Max[0], p.X), math.Max(r.Max[1], p.Y)}
		}
		n := float64(len(pts))
		cx, cy = cx+a*fx/n, cy+a*fy/n
		for s := g.debutFace[f]; s < g.debutFace[f+1]; s++ {
			for _, c := range raisons[s] {
				vus[c] = true
			}
		}
	}
	if r.Aire > 0 {
		r.Centre = [2]float64{cx / r.Aire, cy / r.Aire}
	}
	if plan, err := PlanDesMurs(m, dedans); err == nil {
		r.Aretes = plan.Aretes
	}
	idx := make([]int32, 0, len(vus))
	for c := range vus {
		idx = append(idx, c)
	}
	sort.Slice(idx, func(i, j int) bool { return fs.liste[idx[i]].objet.Index < fs.liste[idx[j]].objet.Index })
	for _, c := range idx {
		r.Raisons = append(r.Raisons, fs.liste[c].raison())
	}
	return r
}
