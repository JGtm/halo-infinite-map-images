// Package himap — telescopage_forge.go : L'ECHELLE D'UN OBJET FORGE TELESCOPIQUE.
//
// Un objet de variante nomme son mode Forge (`mapvar.Object.ModeForge`, 3 = telescopique). Un
// type telescopique liste ses tailles comme representations (un `bloc` et un `mode` par taille) et
// ses objets n'en choisissent aucune : le jeu ajuste une taille a l'echelle de l'objet. Sur un axe
// ou toutes les tailles ont la meme etendue, le type ne telescope pas et le jeu ne l'etire pas : la
// composante stockee sur cet axe ne s'applique pas.
//
// TAILLE. L'echelle stockee multiplie les dimensions de REFERENCE du type (trois flottants a +0xE4
// de la racine de son `food`, apres les echelles par defaut, minimale et maximale a +0xC0, +0xCC,
// +0xD8), pas l'etendue du modele dessine. La reference de la plupart des types est la boite de
// leur modele par defaut, pas de tous : la poutre en I d'Outlook a une reference moitie de son
// modele.
//
// PIVOT. Sur un axe ou la reference redimensionne le modele (rapportDifferent), l'etirement est
// centre la ou la boite du modele est centree ; sur les autres, l'echelle s'applique autour de
// l'origine du modele, comme pour tout objet. Un type qui telescope sur TOUS les axes (libre) est
// une primitive libre, centree sur tous les axes.
//
// Regles mesurees et ecrites par llampwall (installation-08, internal/mapexport/telescopage_forge.go,
// AGPL-3.0) sur des positions de joueurs a l'interieur des objets poses (Outlook, Origin), reprises
// et adaptees ici.
package himap

import (
	"context"
	"math"

	"github.com/JGtm/halo-infinite-files-reader/mapvar"
)

// telescopage : comment un type telescopique transforme l'echelle stockee d'un objet en taille du
// modele dessine.
type telescopage struct {
	// fixes : les axes du modele que le type n'etire pas (axesFixes).
	fixes [3]bool
	// libre : les tailles du type different sur tous les axes (au moins deux tailles lues, aucun axe
	// fixe) ; l'etirement est centre sur tous les axes.
	libre bool
	// rapport : par axe du modele, dimension de reference / etendue du modele (1 si inconnu).
	rapport [3]float64
	// centre : le centre de la boite du modele, dans le repere que l'echelle s'applique (modele +
	// origine).
	centre [3]float64
}

// toleranceRapport : une reference a moins de cette fraction de l'etendue du modele ne le
// redimensionne pas.
const toleranceRapport = 0.05

// rapportDifferent dit si le rapport de reference `r` redimensionne le modele.
func rapportDifferent(r float64) bool {
	return r != 0 && math.Abs(r-1) > toleranceRapport
}

// Disposition de la racine d'un tag `food` (dimensionsReference) : echelle par defaut, puis les
// dimensions de reference.
const (
	foodRacineEchelle    = 0xC0
	foodRacineReference  = 0xE4
	foodRacineTailleMini = 0xF0
)

// Disposition des blocs de representations d'un `food` (refsRepresentations) : deux champs de la
// racine, des enregistrements de 0x5C octets, la reference du modele a +0x2C, ou a +0x0C quand le
// groupe a +0x18 est `rtgo`.
const (
	foodRepresentationsA      = 0x34
	foodRepresentationsB      = 0x48
	foodRepresentationTaille  = 0x5c
	foodRepresentationRef     = 0x2c
	foodRepresentationRefRtgo = 0x0c
	foodRepresentationGroupe  = 0x18
	fourCCRtgo                = 0x7274676f
)

// dimensionsReference rend les dimensions de reference de la definition Forge `food` ; faux quand
// sa racine ne porte pas une echelle par defaut unitaire suivie de dimensions positives.
func dimensionsReference(food []byte) ([3]float64, bool) {
	for _, ti := range TagCandidates(food) {
		rb, err := ti.RootBlockIndex()
		if err != nil {
			continue
		}
		start, size := ti.BlockAbs(rb)
		if start < 0 || size < foodRacineTailleMini || start+foodRacineTailleMini > len(food) {
			continue
		}
		var dims [3]float64
		for a := range 3 {
			if math.Abs(f32(food, start+foodRacineEchelle+4*a)-1) > 1e-3 {
				return dims, false
			}
			dims[a] = f32(food, start+foodRacineReference+4*a)
			if !(dims[a] > 0) || dims[a] > 1e4 {
				return dims, false
			}
		}
		return dims, true
	}
	return [3]float64{}, false
}

// rapportsReference rend, par axe, reference / etendue du modele pour la boite (mn, mx) ; 1 sur un
// axe sans rapport utilisable (reference non lue, modele plat, rapport hors de [0,1 ; 10]).
func rapportsReference(ref [3]float64, lu bool, mn, mx [3]float64) [3]float64 {
	out := [3]float64{1, 1, 1}
	if !lu {
		return out
	}
	for a := range 3 {
		if e := mx[a] - mn[a]; e > 1e-6 {
			if r := ref[a] / e; r >= 0.1 && r <= 10 {
				out[a] = r
			}
		}
	}
	return out
}

// telescopageDuFood lit comment le type de la definition Forge `food` telescope, son modele par
// defaut dessinant les maillages `maillages` de `a`.
func telescopageDuFood(ctx context.Context, idx *ModuleIndex, food []byte,
	assets map[uint32]*RuntimeGeoAsset, a *RuntimeGeoAsset, maillages []int) telescopage {
	fixes, tailles := axesFixesDuFood(ctx, idx, food, assets)
	t := telescopage{fixes: fixes, libre: estLibre(fixes, tailles), rapport: [3]float64{1, 1, 1}}
	mn, mx, ok := boiteDesMaillages(a, maillages)
	if !ok {
		return t
	}
	ref, lu := dimensionsReference(food)
	t.rapport = rapportsReference(ref, lu, mn, mx)
	for k := range 3 {
		t.centre[k] = (mn[k] + mx[k]) / 2
	}
	return t
}

// estLibre dit si un type dont `tailles` tailles ont ete lues, d'axes fixes `fixes`, telescope sur
// tous les axes ; moins de deux tailles ne disent rien.
func estLibre(fixes [3]bool, tailles int) bool {
	return tailles >= 2 && !fixes[0] && !fixes[1] && !fixes[2]
}

// refsRepresentations lit les blocs de representations du tag `food` : par nom de representation,
// la reference de son modele ou de son objet.
func refsRepresentations(tag []byte) map[int32]uint32 {
	out := map[int32]uint32{}
	for _, ti := range TagCandidates(tag) {
		offs, blocks, err := ti.RootBlockRefs()
		if err != nil {
			continue
		}
		for i, off := range offs {
			if off != foodRepresentationsA && off != foodRepresentationsB {
				continue
			}
			start, size := ti.BlockAbs(blocks[i])
			if start < 0 || size < 0 || start+size > len(tag) || size%foodRepresentationTaille != 0 {
				continue
			}
			for pos := start; pos < start+size; pos += foodRepresentationTaille {
				ref := pos + foodRepresentationRef
				if uint32(u32(tag, pos+foodRepresentationGroupe)) == fourCCRtgo {
					ref = pos + foodRepresentationRefRtgo
				}
				out[int32(u32(tag, pos))] = uint32(u32(tag, ref))
			}
		}
		return out
	}
	return out
}

// axesFixesDuFood rend, par axe du modele, si les tailles de la definition Forge `food` (les
// modeles de ses representations) y ont toutes la meme etendue, et combien de tailles ont ete lues.
func axesFixesDuFood(ctx context.Context, idx *ModuleIndex, food []byte, assets map[uint32]*RuntimeGeoAsset) ([3]bool, int) {
	var boites [][2][3]float64
	vus := map[uint32]bool{}
	for _, id := range refsRepresentations(food) {
		groupe, _, ok := idx.Lookup(id)
		if !ok {
			continue
		}
		ref := RefModele{ID: id, Groupe: groupe}
		if groupe != GroupeRtgo && groupe != GroupeMode {
			objet, err := idx.Extract(id)
			if err != nil {
				continue
			}
			if ref, ok = ModeleDuHlmt(ctx, idx, objet); !ok {
				continue
			}
		}
		if vus[ref.ID] {
			continue
		}
		vus[ref.ID] = true
		a, deja := assets[ref.ID]
		if !deja {
			a = OuvreAsset(ctx, idx, ref.ID, ref.Groupe)
			assets[ref.ID] = a
		}
		if a == nil {
			continue
		}
		if mn, mx, ok := boiteDesMaillages(a, maillagesParDefaut(a, ref.Groupe)); ok {
			boites = append(boites, [2][3]float64{mn, mx})
		}
	}
	return axesFixes(boites), len(boites)
}

// axesFixes dit, par axe, si les boites `boites` y ont toutes la meme etendue (toleranceBoite,
// toleranceBoiteRel) ; tout faux avec moins de deux boites, dont les tailles ne disent pas quels
// axes telescopent.
func axesFixes(boites [][2][3]float64) [3]bool {
	var fixes [3]bool
	if len(boites) < 2 {
		return fixes
	}
	for k := range 3 {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, b := range boites {
			e := b[1][k] - b[0][k]
			lo, hi = math.Min(lo, e), math.Max(hi, e)
		}
		fixes[k] = hi-lo <= math.Max(toleranceBoite, toleranceBoiteRel*hi)
	}
	return fixes
}

// echelleTelescopique rend l'objet telescopique `o` a l'echelle de son modele dessine : 1 sur les
// axes `t.fixes`, stockee x `t.rapport` sur les autres ; et le decalage, dans le repere du modele, a
// ajouter a l'origine du modele pour garder le centre de sa boite la ou il est a l'echelle 1, sur
// les axes que la reference redimensionne (ou sur tout axe etire d'un type libre), aucun sur les
// autres. Tout autre objet est rendu tel quel, sans decalage.
func echelleTelescopique(o mapvar.Object, t telescopage) (mapvar.Object, [3]float64) {
	var decalage [3]float64
	if o.ModeForge != mapvar.ModeForgeTelescopique || o.Scale == nil {
		return o, decalage
	}
	stockee := [3]float64{o.Scale.X, o.Scale.Y, o.Scale.Z}
	var e [3]float64
	for a := range 3 {
		e[a] = 1
		if !t.fixes[a] {
			r := t.rapport[a]
			if r == 0 {
				r = 1
			}
			e[a] = stockee[a] * r
		}
		// v' = c + e(v - c) = e(v + c(1-e)/e) : le decalage s'applique avant l'echelle.
		if e[a] != 0 && !t.fixes[a] && (t.libre || rapportDifferent(t.rapport[a])) {
			decalage[a] = t.centre[a] * (1 - e[a]) / e[a]
		}
	}
	o.Scale = &mapvar.Vec3{X: e[0], Y: e[1], Z: e[2]}
	return o, decalage
}
