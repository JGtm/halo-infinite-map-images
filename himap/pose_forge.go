// Package himap — pose_forge.go : OU ET A QUELLE TAILLE SE POSE LE MODELE D'UN OBJET FORGE.
//
// Un objet de variante porte une position, une base (avant, haut) et une ECHELLE par axe local
// (`mapvar.Object.Scale`). Appliquer l'echelle seule ne suffit pas, parce que le modele dessine
// n'a pas toujours son origine la ou l'objet a la sienne :
//
//   - la position d'un objet est l'origine du `mode` propre de l'objet (celui que sa definition
//     `bloc`/`scen`/`mach` atteint par son `hlmt`). Le `rtgo` dessine a sa place est la meme
//     geometrie RECENTREE sur sa propre origine : ses sommets se decalent du coin de la boite du
//     `mode` moins celui de la sienne. A l'echelle 1 l'ecart est petit ; mis a l'echelle, il
//     grandit d'autant (origineRtgo) ;
//   - un objet TELESCOPIQUE ne multiplie pas son modele : l'echelle stockee multiplie les
//     dimensions de reference de son type (telescopage_forge.go).
//
// La chaine (pivot du `rtgo`, telescopage, echelle) vient de llampwall (installation-08,
// internal/mapexport/origine_forge.go et telescopage_forge.go, AGPL-3.0), qui l'a mesuree sur des
// positions de joueurs a l'interieur des objets poses ; elle est reprise et adaptee ici. Ce qu'elle
// fait en plus et que la cuisson vue du dessus ne reprend pas : le choix de la representation d'un
// objet et les kits.
package himap

import (
	"context"
	"iter"
	"math"

	"github.com/JGtm/halo-infinite-files-reader/himodule"
	"github.com/JGtm/halo-infinite-files-reader/mapvar"
)

// toleranceBoite, toleranceBoiteRel : deux boites decrivent la meme geometrie quand chaque cote
// concorde a cette marge absolue (m) ou a cette fraction du cote.
const (
	toleranceBoite    = 0.02
	toleranceBoiteRel = 0.02
)

// poseTypeForge : comment la cuisson pose le modele d'un type d'objet Forge.
type poseTypeForge struct {
	// origine : le decalage, dans le repere du modele, qui met le pivot de l'objet sur sa position
	// (origineRtgo) ; nul pour un `mode`.
	origine [3]float64
	// telescopage : comment un objet telescopique du type dimensionne son modele.
	telescopage telescopage
}

// instance rend la pose de l'objet `o` : l'echelle stockee (ou, pour un objet telescopique,
// celle que son type en tire), puis le modele decale de son origine.
func (p poseTypeForge) instance(o mapvar.Object) Instance {
	o, decalage := echelleTelescopique(o, p.telescopage)
	origine := [3]float64{p.origine[0] + decalage[0], p.origine[1] + decalage[1], p.origine[2] + decalage[2]}
	return instanceDecalee(InstanceForge(o), origine)
}

// instanceDecalee rend la pose `in` deplacee pour que le point `o` du repere du modele (mis a
// l'echelle de la pose) s'ajoute a chaque sommet : position + o*echelle le long des trois axes.
func instanceDecalee(in Instance, o [3]float64) Instance {
	for a := range in.Position {
		in.Position[a] += o[0]*in.Scale[0]*in.Forward[a] + o[1]*in.Scale[1]*in.Left[a] + o[2]*in.Scale[2]*in.Up[a]
	}
	return in
}

// boiteDesMaillages rend la boite des maillages `maillages` de `a`, dans le repere du modele.
func boiteDesMaillages(a *RuntimeGeoAsset, maillages []int) (mn, mx [3]float64, ok bool) {
	for k := range 3 {
		mn[k], mx[k] = math.Inf(1), math.Inf(-1)
	}
	for _, k := range maillages {
		m := a.Mesh(k)
		if m == nil {
			continue
		}
		for _, v := range m.Vertices {
			for c := range 3 {
				mn[c], mx[c] = math.Min(mn[c], v[c]), math.Max(mx[c], v[c])
			}
			ok = true
		}
	}
	return mn, mx, ok
}

// tousLesMaillages rend les indices de tous les maillages de `a`.
func tousLesMaillages(a *RuntimeGeoAsset) []int {
	out := make([]int, a.MeshCount())
	for k := range out {
		out[k] = k
	}
	return out
}

// maillagesParDefaut rend les maillages du modele par defaut d'un `mode` (sectionsParDefaut), tous
// ceux d'un `rtgo` ou d'un `mode` sans region lisible.
func maillagesParDefaut(a *RuntimeGeoAsset, groupe string) []int {
	if groupe == GroupeMode {
		if regions, err := ModeRegions(a.Tag().Octets()); err == nil {
			if s := sectionsParDefaut(regions); s != nil {
				return s
			}
		}
	}
	return tousLesMaillages(a)
}

// sectionsParDefaut rend les sections de la premiere permutation de chaque region ; une
// permutation a SectionIndex negatif n'en dessine aucune.
func sectionsParDefaut(regions []Region) []int {
	var out []int
	for _, r := range regions {
		if len(r.Permutations) == 0 {
			continue
		}
		p := r.Permutations[0]
		for k := 0; p.SectionIndex >= 0 && k < p.SectionCount; k++ {
			out = append(out, p.SectionIndex+k)
		}
	}
	return out
}

// origineRtgo rend le decalage ajoute aux sommets du `rtgo` pour mettre le pivot de l'objet sur sa
// position : le coin de la boite du `mode` propre moins celui du `rtgo` quand les deux decrivent
// la meme boite ; sinon la base du `rtgo` posee sur la position.
func origineRtgo(rtgoMin, rtgoMax, modeMin, modeMax [3]float64, modeLu bool) [3]float64 {
	if modeLu && memeBoite(rtgoMin, rtgoMax, modeMin, modeMax) {
		return [3]float64{modeMin[0] - rtgoMin[0], modeMin[1] - rtgoMin[1], modeMin[2] - rtgoMin[2]}
	}
	return [3]float64{0, 0, -rtgoMin[2]}
}

// memeBoite dit si deux boites ont les memes cotes (toleranceBoite, toleranceBoiteRel).
func memeBoite(amin, amax, bmin, bmax [3]float64) bool {
	for k := range 3 {
		a, b := amax[k]-amin[k], bmax[k]-bmin[k]
		if math.Abs(a-b) > math.Max(toleranceBoite, toleranceBoiteRel*math.Max(a, b)) {
			return false
		}
	}
	return true
}

// origineParmi rend le decalage d'une boite de `rtgo` (origineRtgo) contre le premier des `modes`
// candidats qui decrit la meme boite ; la base sur la position quand aucun ne la decrit. Une
// definition peut atteindre un `mode` par taille : seul celui de la taille du `rtgo` place son pivot.
func origineParmi(rtgoMin, rtgoMax [3]float64, modes iter.Seq2[[3]float64, [3]float64]) [3]float64 {
	o, _ := pivotParmi(rtgoMin, rtgoMax, modes)
	return o
}

// pivotParmi est origineParmi, et dit si un candidat decrivait la boite du `rtgo`.
func pivotParmi(rtgoMin, rtgoMax [3]float64, modes iter.Seq2[[3]float64, [3]float64]) ([3]float64, bool) {
	for mmn, mmx := range modes {
		if memeBoite(rtgoMin, rtgoMax, mmn, mmx) {
			return origineRtgo(rtgoMin, rtgoMax, mmn, mmx, true), true
		}
	}
	return origineRtgo(rtgoMin, rtgoMax, [3]float64{}, [3]float64{}, false), false
}

// poseurForge resout, une fois par type, la pose de ses objets. Les modeles ouverts sont mis en
// commun avec le dessin (`assets`).
type poseurForge struct {
	ctx           context.Context
	idx           *ModuleIndex
	forge         *himodule.Module
	foods         map[uint32]himodule.File
	assets        map[uint32]*RuntimeGeoAsset
	telescopiques map[int32]bool
	poses         map[int32]poseTypeForge
	// pivotsSupposes : types a `rtgo` dont aucun `mode` propre de meme boite n'a ete trouve ; leur
	// base est posee sur la position.
	pivotsSupposes int
}

// nouveauPoseurForge prepare le poseur des objets `objets`.
func nouveauPoseurForge(ctx context.Context, idx *ModuleIndex, forge *himodule.Module,
	objets []mapvar.Object, assets map[uint32]*RuntimeGeoAsset) *poseurForge {
	foods := map[uint32]himodule.File{}
	for _, f := range forge.Files("food") {
		foods[f.GlobalID] = f
	}
	return &poseurForge{ctx: ctx, idx: idx, forge: forge, foods: foods, assets: assets,
		telescopiques: typesTelescopiques(objets), poses: map[int32]poseTypeForge{}}
}

// pose rend la pose du type `typeID`, dont le modele dessine est `a` (reference `m`).
func (p *poseurForge) pose(typeID int32, m RefModele, a *RuntimeGeoAsset) poseTypeForge {
	if ps, ok := p.poses[typeID]; ok {
		return ps
	}
	var ps poseTypeForge
	maillages := maillagesParDefaut(a, m.Groupe)
	var food []byte
	if f, ok := p.foods[uint32(typeID)]; ok {
		food, _ = p.forge.Extract(f)
	}
	if m.Groupe == GroupeRtgo && food != nil {
		if rmn, rmx, ok := boiteDesMaillages(a, maillages); ok {
			var trouve bool
			ps.origine, trouve = pivotParmi(rmn, rmx, p.boitesDesModes(food))
			if !trouve {
				p.pivotsSupposes++
			}
		}
	}
	ps.telescopage.rapport = [3]float64{1, 1, 1}
	if p.telescopiques[typeID] && food != nil {
		ps.telescopage = telescopageDuFood(p.ctx, p.idx, food, p.assets, a, maillages)
		for k := range 3 {
			ps.telescopage.centre[k] += ps.origine[k]
		}
	}
	p.poses[typeID] = ps
	return ps
}

// boitesDesModes rend, dans l'ordre, la boite du modele par defaut du premier `mode` que chaque
// objet `bloc`/`scen`/`mach` de la definition atteint par son `hlmt`. Chaque `mode` n'est ouvert
// que si le consommateur le demande.
func (p *poseurForge) boitesDesModes(food []byte) iter.Seq2[[3]float64, [3]float64] {
	return func(yield func([3]float64, [3]float64) bool) {
		for _, groupe := range groupesSautForge {
			for _, h := range RefsTypeesDuGroupe(food, p.idx, groupe) {
				objet, err := p.idx.Extract(h)
				if err != nil {
					continue
				}
				a := p.modeDuObjet(objet)
				if a == nil {
					continue
				}
				if mn, mx, ok := boiteDesMaillages(a, maillagesParDefaut(a, GroupeMode)); ok && !yield(mn, mx) {
					return
				}
			}
		}
	}
}

// modeDuObjet rend le premier `mode` que les modeles `hlmt` d'un tag d'objet referencent ; nil sans.
func (p *poseurForge) modeDuObjet(objet []byte) *RuntimeGeoAsset {
	for _, hModele := range RefsInlineDuGroupe(objet, p.idx, GroupeHlmt) {
		hlmt, err := p.idx.Extract(hModele)
		if err != nil {
			continue
		}
		for _, id := range RefsInlineDuGroupe(hlmt, p.idx, GroupeMode) {
			if a := p.ouvre(id, GroupeMode); a != nil {
				return a
			}
		}
	}
	return nil
}

// ouvre rend le modele `id`, ouvert une fois et mis en commun avec le dessin.
func (p *poseurForge) ouvre(id uint32, groupe string) *RuntimeGeoAsset {
	a, deja := p.assets[id]
	if !deja {
		a = OuvreAsset(p.ctx, p.idx, id, groupe)
		p.assets[id] = a
	}
	return a
}

// typesTelescopiques rend les types qui portent au moins un objet telescopique.
func typesTelescopiques(objets []mapvar.Object) map[int32]bool {
	out := map[int32]bool{}
	for _, o := range objets {
		if o.ModeForge == mapvar.ModeForgeTelescopique {
			out[o.TypeID] = true
		}
	}
	return out
}
