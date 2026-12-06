package himap

// plan_par_mode_modeles.go — LA BOITE DU MODELE DES FERMANTS QUI EN ONT UN (portes, grilles,
// barrieres), lue dans les fichiers du jeu pour CalculePlanParMode.
//
// La variante ne donne pas la forme d'une porte : seule sa position, qui est le PIVOT de l'objet,
// pas le centre de son modele. Une grille de Live Fire est posee par sa charniere : centree sur sa
// position, elle laisserait ouverte la moitie de l'embrasure qu'elle ferme. La boite est donc celle
// du modele que la cuisson Forge dessine, decalee du pivot que la cuisson retrouve
// (poseurForge.pose, regles de llampwall reprises en K.2).

import (
	"context"

	"github.com/JGtm/halo-infinite-files-reader/himodule"
	"github.com/JGtm/halo-infinite-files-reader/mapvar"
)

// BoitesDesFermants rend, par type Forge, la boite du modele des fermants de `objets` qui ne sont
// pas des bloqueurs (portes, grilles, barrieres) : coins min et max dans le repere de l'objet
// (avant, gauche, haut), pivot compris, a l'echelle 1, en metres monde. C'est la table
// qu'attend OptionsPlanParMode.BoitesDesModeles. `idx` et `forge` sont ceux de la cuisson Forge
// (NewModuleIndex sur le module des definitions Forge, celui de leur geometrie et les globaux ;
// himodule.Open sur CheminDefinitionsForge). Un type dont le modele ne se lit pas est absent.
func BoitesDesFermants(ctx context.Context, objets []mapvar.Object, idx *ModuleIndex,
	forge *himodule.Module) map[int32][2][3]float64 {
	var fermants []mapvar.Object
	vus := map[int32]bool{}
	for _, o := range objets {
		c, ok := o.Closer()
		if !ok || vus[o.TypeID] || estBloqueur(c.Kind) {
			continue
		}
		vus[o.TypeID] = true
		fermants = append(fermants, mapvar.Object{TypeID: o.TypeID})
	}
	out := map[int32][2][3]float64{}
	if len(fermants) == 0 {
		return out
	}
	refs := ModeleParType(ctx, fermants, idx, forge)
	assets := map[uint32]*RuntimeGeoAsset{}
	p := nouveauPoseurForge(ctx, idx, forge, nil, assets)
	for _, o := range fermants {
		ref, ok := refs[o.TypeID]
		if !ok {
			continue
		}
		a := p.ouvre(ref.ID, ref.Groupe)
		if a == nil {
			continue
		}
		mn, mx, ok := boiteDesMaillages(a, maillagesParDefaut(a, ref.Groupe))
		if !ok {
			continue
		}
		origine := p.pose(o.TypeID, ref, a).origine
		for k := range 3 {
			mn[k] += origine[k]
			mx[k] += origine[k]
		}
		out[o.TypeID] = [2][3]float64{mn, mx}
	}
	return out
}

// estBloqueur dit si le fermant est un bloqueur (sa forme vient de son nom ou de sa reference).
func estBloqueur(k mapvar.CloserKind) bool {
	return k == mapvar.CloserPlayerBlocker || k == mapvar.CloserUniversalBlocker || k == mapvar.CloserTeamBlocker
}
