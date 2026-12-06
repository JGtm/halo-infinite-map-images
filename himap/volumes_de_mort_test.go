package himap

import (
	"context"
	"testing"

	"github.com/JGtm/halo-infinite-files-reader/mapvar"
)

// Identifiants de type des deux objets que la table rangeait a tort parmi les volumes de mort :
// la sonde de lumiere (une par carte) et la coupe de maillage de navigation.
const (
	typeSondeLumiere   int32 = -588988541
	typeCoupeMaillage  int32 = 176825834
	typeVolumeDeMort   int32 = 937132837
	typeVolumeMortDoux int32 = -1751270658
)

// boiteForgeTest : un objet de type `id` pose en (x, y), de forme boite de cote `cote` metres.
func boiteForgeTest(id int32, x, y, cote float64) mapvar.Object {
	brut := int64(cote * 65536)
	return mapvar.Object{
		TypeID:   id,
		Pos:      mapvar.Vec3{X: x, Y: y},
		Forward:  mapvar.Vec3{X: 1},
		Up:       mapvar.Vec3{Z: 1},
		ShapeRaw: &mapvar.ShapeRaw{Family: 3, S5: brut, S6: brut},
	}
}

// TestTypesVolumesDeMortSansSondeNiCoupe : la table ne garde que les deux volumes de mort du jeu.
// La sonde de lumiere et la coupe de maillage n'en sont pas : leur forme agrandissait la boite du
// bornage aux volumes de mort.
func TestTypesVolumesDeMortSansSondeNiCoupe(t *testing.T) {
	for _, id := range []int32{typeVolumeDeMort, typeVolumeMortDoux} {
		if _, ok := TypesVolumesDeMort[id]; !ok {
			t.Errorf("type %d absent de la table", id)
		}
	}
	for _, id := range []int32{typeSondeLumiere, typeCoupeMaillage} {
		if nom, ok := TypesVolumesDeMort[id]; ok {
			t.Errorf("type %d encore range parmi les volumes de mort (%q)", id, nom)
		}
	}
	if len(TypesVolumesDeMort) != 2 {
		t.Errorf("table : %d types, 2 attendus", len(TypesVolumesDeMort))
	}
}

// TestBoiteDesVolumesDeMortIgnoreSondeEtCoupe : seule la forme du volume de mort borne la boite.
func TestBoiteDesVolumesDeMortIgnoreSondeEtCoupe(t *testing.T) {
	objets := []mapvar.Object{
		boiteForgeTest(typeVolumeDeMort, 0, 0, 4),
		boiteForgeTest(typeSondeLumiere, 100, 100, 2),
		boiteForgeTest(typeCoupeMaillage, -50, 0, 6),
	}
	boite, n := BoiteDesVolumesDeMort(objets)
	if n != 1 {
		t.Fatalf("volumes retenus : %d, 1 attendu", n)
	}
	// Boite de 4 m de cote : demi-diagonale 2*sqrt(2).
	const d = 2.8284271247461903
	attendue := [4]float64{-d, -d, d, d}
	for k := range boite {
		if diff := boite[k] - attendue[k]; diff > 1e-9 || diff < -1e-9 {
			t.Fatalf("boite %v, attendue %v", boite, attendue)
		}
	}
}

// TestSondeEtCoupeSontDesOutilsDeLEditeur : sortis des volumes de mort, les deux types restent
// hors du dessin. Ils ont un modele : sans cette table, ils seraient dessines.
func TestSondeEtCoupeSontDesOutilsDeLEditeur(t *testing.T) {
	for _, id := range []int32{typeSondeLumiere, typeCoupeMaillage} {
		if _, ok := typesOutilsEditeur[id]; !ok {
			t.Errorf("type %d absent des outils de l'editeur", id)
		}
	}
	for id := range typesOutilsEditeur {
		if _, ok := TypesVolumesDeMort[id]; ok {
			t.Errorf("type %d range a la fois parmi les outils et les volumes de mort", id)
		}
	}
}

// TestBornageRefuseQuandLaBoiteLaisseUneAncreDehors : un volume de mort borne un danger local
// (une fosse, un vide) aussi bien que la carte. Une boite qui laisse une ancre d'objectif dehors
// couperait le jeu : le bornage n'est pas applique et la carte est degradee.
func TestBornageRefuseQuandLaBoiteLaisseUneAncreDehors(t *testing.T) {
	ctx := context.Background()
	objets := []mapvar.Object{boiteForgeTest(typeVolumeDeMort, 0, 0, 4)}
	dedans := OptionsCuissonForge{RogneAuxVolumesDeMort: true, Objets: objets,
		Ancres: [][3]float64{{0.5, -0.5, 0}}}
	var b BilanCuisson
	if boite := boiteForge(ctx, &b, dedans); boite[2] <= boite[0] {
		t.Fatalf("ancre dans la boite : bornage attendu, boite %v", boite)
	}
	if len(b.Degradations) != 0 {
		t.Errorf("bornage applique mais carte degradee : %v", b.Degradations)
	}
	dehors := dedans
	dehors.Ancres = [][3]float64{{0.5, -0.5, 0}, {30, 0, 0}}
	b = BilanCuisson{}
	if boite := boiteForge(ctx, &b, dehors); boite != ([4]float64{}) {
		t.Errorf("ancre hors de la boite : bornage refuse attendu, boite %v", boite)
	}
	if len(b.Degradations) != 1 {
		t.Errorf("bornage refuse : %d degradations, 1 attendue", len(b.Degradations))
	}
	manuelle := dehors
	manuelle.BoiteUtile = [4]float64{-1, -1, 1, 1}
	b = BilanCuisson{}
	if boite := boiteForge(ctx, &b, manuelle); boite != manuelle.BoiteUtile {
		t.Errorf("boite declaree a la main : %v rendue, %v attendue", boite, manuelle.BoiteUtile)
	}
}

// TestVolumesDeMortAbsentsDegradeSeulementLeBornage : une carte sans volume de mort n'est
// degradee que si elle demande d'etre bornee a leur emprise.
func TestVolumesDeMortAbsentsDegradeSeulementLeBornage(t *testing.T) {
	ctx := context.Background()
	var libre BilanCuisson
	jugeVolumesDeMort(ctx, &libre, OptionsCuissonForge{})
	if len(libre.Degradations) != 0 {
		t.Errorf("carte sans bornage degradee : %v", libre.Degradations)
	}
	var bornee BilanCuisson
	jugeVolumesDeMort(ctx, &bornee, OptionsCuissonForge{RogneAuxVolumesDeMort: true})
	if len(bornee.Degradations) != 1 {
		t.Errorf("carte bornee sans volume : %d degradations, 1 attendue", len(bornee.Degradations))
	}
	avec := BilanCuisson{VolumesDeMort: 2}
	jugeVolumesDeMort(ctx, &avec, OptionsCuissonForge{RogneAuxVolumesDeMort: true})
	if len(avec.Degradations) != 0 {
		t.Errorf("carte bornee avec volumes degradee : %v", avec.Degradations)
	}
}
