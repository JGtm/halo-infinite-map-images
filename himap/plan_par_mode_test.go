package himap

import (
	"context"
	"math"
	"testing"

	"github.com/JGtm/halo-infinite-files-reader/hinavmesh"
	"github.com/JGtm/halo-infinite-files-reader/mapvar"
)

// Types Forge des fermants des tests (table des fermants de mapvar).
const (
	typePorteLourde      int32 = -1909914527 // UNSC Heavy Door
	typeGrilleFer        int32 = 1210572661  // Iron Gate
	typeBloqueur16Cube   int32 = 2065109822  // Player Blocker 16x16x16
	typeBloqueur2Cube    int32 = 914504198   // Player Blocker 2x2x2
	typeBloqueurMince    int32 = 389427611   // Player Blocker 16x2x8
	typeBloqueurEquipe16 int32 = 973538166   // Team Blocker 16x16x16
	typeBloqueurEchelle  int32 = -949264406  // Scalable Player Blocker
	typeDecorQuelconque  int32 = 123456789   // pas un fermant
)

// cellules rend les cellules entieres du rectangle [x0, x1[ x [y0, y1[.
func cellules(x0, y0, x1, y1 int) [][2]int {
	var out [][2]int
	for x := x0; x < x1; x++ {
		for y := y0; y < y1; y++ {
			out = append(out, [2]int{x, y})
		}
	}
	return out
}

// maillageDeCellules rend un maillage plat a l'altitude z : une face carree de cote 1 par cellule,
// les sommets partages entre cellules voisines.
func maillageDeCellules(z float64, groupes ...[][2]int) *hinavmesh.Maillage {
	m := &hinavmesh.Maillage{}
	index := map[[2]int]int32{}
	sommet := func(x, y int) int32 {
		if i, ok := index[[2]int{x, y}]; ok {
			return i
		}
		i := int32(len(m.Sommets))
		m.Sommets = append(m.Sommets, hinavmesh.Point{X: float64(x), Y: float64(y), Z: z})
		index[[2]int{x, y}] = i
		return i
	}
	vues := map[[2]int]bool{}
	for _, g := range groupes {
		for _, c := range g {
			if vues[c] {
				continue
			}
			vues[c] = true
			x, y := c[0], c[1]
			m.Faces = append(m.Faces, hinavmesh.Face{Sommets: []int32{
				sommet(x, y), sommet(x+1, y), sommet(x+1, y+1), sommet(x, y+1)}})
		}
	}
	return m
}

// carteCouloir : une salle A de cote `cote` (cellules [0, cote[), un couloir d'une cellule de large
// en y = 1 de x = cote a cote+4, et une salle B 4 x 4 au bout. Aire : cote^2 + 4 + 16.
func carteCouloir(cote int) *hinavmesh.Maillage {
	return maillageDeCellules(0, cellules(0, 0, cote, cote), cellules(cote, 1, cote+4, 2),
		cellules(cote+4, 0, cote+8, 4))
}

func apparition(index int, x, y float64, etiquettes ...string) mapvar.Object {
	return objetTest(index, 0, x, y, 0, etiquettes...)
}

func objetTest(index int, typeID int32, x, y, z float64, etiquettes ...string) mapvar.Object {
	o := mapvar.Object{Index: index, TypeID: typeID, Pos: mapvar.Vec3{X: x, Y: y, Z: z},
		Up: mapvar.Vec3{Z: 1}, Forward: mapvar.Vec3{X: 1}, Flags: uint8(mapvar.ObjectTypeDefault),
		TeamIndex: mapvar.TeamUnset}
	if typeID == 0 {
		o.Flags = uint8(mapvar.ObjectTypeSpawnPoint)
	}
	for _, e := range etiquettes {
		o.Labels = append(o.Labels, mapvar.LabelHash(e))
	}
	return o
}

func variante(objets ...mapvar.Object) *mapvar.Variant { return &mapvar.Variant{Objects: objets} }

func calculeTest(t *testing.T, m *hinavmesh.Maillage, v *mapvar.Variant) PlanParMode {
	t.Helper()
	p, err := CalculePlanParMode(context.Background(), m, nil, v, OptionsPlanParMode{})
	if err != nil {
		t.Fatalf("CalculePlanParMode : %v", err)
	}
	return p
}

func bilanDe(t *testing.T, p PlanParMode, famille string) BilanFamilleMode {
	t.Helper()
	for _, b := range p.Bilan.Familles {
		if b.Famille == famille {
			return b
		}
	}
	t.Fatalf("famille %q absente du bilan %+v", famille, p.Bilan.Familles)
	return BilanFamilleMode{}
}

// Le couloir de la carte de test (cote 10) est en x de 10 a 14, y de 1 a 2 ; la salle B en x de 14
// a 18. Un fermant pose en (12, 1.5) le coupe : la cellule (12,1) et la suivante sont derriere, avec
// la salle B, soit 18 unites carrees ; la cellule (11,1), touchee par le fermant mais atteinte, reste.
const aireDerriereLeFermant = 18.0

func TestCouloirFermeHorsInfection(t *testing.T) {
	m := carteCouloir(10)
	v := variante(
		apparition(0, 2, 2),
		objetTest(1, typeBloqueur16Cube, 12, 1.5, 0.4, "infection_exclude"),
	)
	p := calculeTest(t, m, v)
	if p.Bilan.Degradation != "" {
		t.Fatalf("degradation inattendue : %q", p.Bilan.Degradation)
	}
	if len(p.Familles) != 1 || p.Familles[0].Famille != FamilleAutresModes {
		t.Fatalf("familles = %+v, veut la seule %q", p.Familles, FamilleAutresModes)
	}
	f := p.Familles[0]
	if len(f.Regions) != 1 {
		t.Fatalf("regions = %d, veut 1", len(f.Regions))
	}
	r := f.Regions[0]
	if math.Abs(r.Aire-aireDerriereLeFermant) > 1e-9 || math.Abs(f.Aire-r.Aire) > 1e-9 {
		t.Errorf("aire = %v (famille %v), veut %v", r.Aire, f.Aire, aireDerriereLeFermant)
	}
	if want := aireDerriereLeFermant / 120; math.Abs(f.Part-want) > 1e-9 {
		t.Errorf("part = %v, veut %v", f.Part, want)
	}
	if r.Min != [2]float64{12, 0} || r.Max != [2]float64{18, 4} {
		t.Errorf("emprise = %v %v, veut (12,0) (18,4)", r.Min, r.Max)
	}
	if len(r.Raisons) != 1 || r.Raisons[0].Objet != 1 || r.Raisons[0].Genre != mapvar.CloserPlayerBlocker ||
		r.Raisons[0].Nom != "Player Blocker 16x16x16" || len(r.Raisons[0].Etiquettes) != 1 ||
		r.Raisons[0].Etiquettes[0] != "infection_exclude" {
		t.Errorf("raisons = %+v", r.Raisons)
	}
	// Le bord de la region est dans l'encodage du plan : 5 aretes pour le bout de couloir (l'ouverture
	// vers la cellule gardee compte) et 15 pour la salle (son perimetre moins la jonction).
	if len(r.Aretes) != 20 {
		t.Errorf("aretes du bord = %d, veut 20", len(r.Aretes))
	}
	if b := bilanDe(t, p, "infection"); b.Statut != StatutFamilleIdentique {
		t.Errorf("infection : statut %q, veut %q", b.Statut, StatutFamilleIdentique)
	}
	if p.Bilan.FermantsEtiquetes != 1 || p.Bilan.FamillesDifferentes != 1 {
		t.Errorf("bilan = %+v", p.Bilan)
	}
}

func TestPorteOuverteSeulementEnInfection(t *testing.T) {
	m := carteCouloir(10)
	v := variante(
		apparition(0, 2, 2),
		objetTest(1, typePorteLourde, 12, 1.5, 0, "infection_exclude"),
	)
	p := calculeTest(t, m, v)
	if len(p.Familles) != 1 || p.Familles[0].Famille != FamilleAutresModes {
		t.Fatalf("familles = %+v", p.Familles)
	}
	if got := p.Familles[0].Aire; math.Abs(got-aireDerriereLeFermant) > 1e-9 {
		t.Errorf("aire retiree = %v, veut %v", got, aireDerriereLeFermant)
	}
	if r := p.Familles[0].Regions[0].Raisons; len(r) != 1 || r[0].Genre != mapvar.CloserDoor {
		t.Errorf("raisons = %+v", r)
	}
	if _, ok := p.RetraitDuRadical("infection"); ok {
		t.Error("infection : la porte y est ouverte, aucun retrait attendu")
	}
	if f, ok := p.RetraitDuRadical("slayer"); !ok || f.Famille != FamilleAutresModes {
		t.Errorf("slayer : retrait %+v %v, veut celui de %q", f, ok, FamilleAutresModes)
	}
	if got := p.FamilleDuRadical("ctf"); got != FamilleAutresModes {
		t.Errorf("FamilleDuRadical(ctf) = %q", got)
	}
	if got := p.FamilleDuRadical("infection"); got != "infection" {
		t.Errorf("FamilleDuRadical(infection) = %q", got)
	}
}

func TestGrilleFermeeSeulementEnInfection(t *testing.T) {
	m := carteCouloir(10)
	v := variante(
		apparition(0, 2, 2),
		objetTest(1, typeGrilleFer, 12, 1.5, 0, "infection_include"),
	)
	p := calculeTest(t, m, v)
	if len(p.Familles) != 1 || p.Familles[0].Famille != "infection" {
		t.Fatalf("familles = %+v, veut la seule infection", p.Familles)
	}
	if b := bilanDe(t, p, FamilleAutresModes); b.Statut != StatutFamilleIdentique {
		t.Errorf("%s : statut %q", FamilleAutresModes, b.Statut)
	}
	if r := p.Familles[0].Regions[0].Raisons; len(r) != 1 || r[0].Etiquettes[0] != "infection_include" ||
		r[0].Genre != mapvar.CloserGate {
		t.Errorf("raisons = %+v", r)
	}
}

func TestFermantDEquipeIgnore(t *testing.T) {
	m := carteCouloir(10)
	v := variante(
		apparition(0, 2, 2),
		objetTest(1, typeBloqueurEquipe16, 12, 1.5, 0.4, "infection_exclude"),
	)
	p := calculeTest(t, m, v)
	if len(p.Familles) != 0 {
		t.Fatalf("familles = %+v, un fermant d'equipe ne retire rien", p.Familles)
	}
	if p.Bilan.FermantsEquipe != 1 || p.Bilan.FermantsEtiquetes != 0 {
		t.Errorf("bilan = %+v", p.Bilan)
	}
	if p.Bilan.Degradation != DegradationPlanParModeSansFermantEtiquete {
		t.Errorf("degradation = %q", p.Bilan.Degradation)
	}
}

func TestAucunPointDApparitionActif(t *testing.T) {
	m := carteCouloir(10)
	v := variante(
		apparition(0, 2, 2, "infection_include"),
		objetTest(1, typePorteLourde, 12, 1.5, 0, "infection_exclude"),
	)
	p := calculeTest(t, m, v)
	if len(p.Familles) != 0 {
		t.Fatalf("familles = %+v, une famille sans apparition garde le plan commun", p.Familles)
	}
	if b := bilanDe(t, p, FamilleAutresModes); b.Statut != StatutFamilleSansApparition || b.Apparitions != 0 {
		t.Errorf("bilan %s = %+v", FamilleAutresModes, b)
	}
	if p.Bilan.FamillesSansApparition != 1 {
		t.Errorf("FamillesSansApparition = %d", p.Bilan.FamillesSansApparition)
	}
}

func TestRetraitExcessifRefuse(t *testing.T) {
	// Salle A 2 x 2 : la salle B et le couloir derriere la porte font 18 des 24 unites carrees.
	m := carteCouloir(2)
	v := variante(
		apparition(0, 1, 1),
		objetTest(1, typePorteLourde, 4, 1.5, 0, "infection_exclude"),
	)
	p := calculeTest(t, m, v)
	if len(p.Familles) != 0 {
		t.Fatalf("familles = %+v, le retrait excessif doit etre refuse", p.Familles)
	}
	b := bilanDe(t, p, FamilleAutresModes)
	if b.Statut != StatutFamilleRefusee || b.Part <= PartRetraitMax {
		t.Errorf("bilan = %+v", b)
	}
	if p.Bilan.FamillesRefusees != 1 {
		t.Errorf("FamillesRefusees = %d", p.Bilan.FamillesRefusees)
	}
}

func TestPetitBloqueurEnPleinSolNeRetireRien(t *testing.T) {
	m := carteCouloir(10)
	v := variante(
		apparition(0, 2, 2),
		objetTest(1, typeBloqueur2Cube, 6, 6, 0.1, "infection_include"),
	)
	p := calculeTest(t, m, v)
	if len(p.Familles) != 0 {
		t.Fatalf("familles = %+v", p.Familles)
	}
	if b := bilanDe(t, p, "infection"); b.Statut != StatutFamilleIdentique || b.FermantsActifs != 1 {
		t.Errorf("bilan = %+v", b)
	}
}

func TestFermantSansFiltreNeRetireRienSeul(t *testing.T) {
	m := carteCouloir(10)
	v := variante(
		apparition(0, 2, 2),
		objetTest(1, typeBloqueur16Cube, 12, 1.5, 0.4),
	)
	p := calculeTest(t, m, v)
	if len(p.Familles) != 0 || p.Bilan.Degradation != DegradationPlanParModeSansFermantEtiquete {
		t.Fatalf("familles = %+v, degradation %q", p.Familles, p.Bilan.Degradation)
	}
	if p.Bilan.Fermants != 1 {
		t.Errorf("Fermants = %d", p.Bilan.Fermants)
	}
}

func TestReplis(t *testing.T) {
	v := variante(apparition(0, 2, 2), objetTest(1, typePorteLourde, 12, 1.5, 0, "infection_exclude"))
	p := calculeTest(t, nil, v)
	if p.Bilan.Degradation != DegradationPlanParModeSansMaillage || len(p.Familles) != 0 {
		t.Errorf("sans maillage : %+v", p)
	}
	p = calculeTest(t, carteCouloir(10), nil)
	if p.Bilan.Degradation != DegradationPlanParModeSansVariante || len(p.Familles) != 0 {
		t.Errorf("sans variante : %+v", p)
	}
	if got := p.FamilleDuRadical("infection"); got != FamilleAutresModes {
		t.Errorf("FamilleDuRadical sans famille = %q", got)
	}
}

func TestMaillageIncoherentEstUneErreur(t *testing.T) {
	m := carteCouloir(10)
	m.Faces[0].Sommets[0] = 9999
	v := variante(apparition(0, 2, 2), objetTest(1, typePorteLourde, 12, 1.5, 0, "infection_exclude"))
	if _, err := CalculePlanParMode(context.Background(), m, nil, v, OptionsPlanParMode{}); err == nil {
		t.Fatal("veut une erreur pour un indice de sommet hors borne")
	}
}

func TestGardeDeLaFamilleDonneLePlanDeLaFamille(t *testing.T) {
	m := carteCouloir(10)
	v := variante(apparition(0, 2, 2), objetTest(1, typePorteLourde, 12, 1.5, 0, "infection_exclude"))
	p := calculeTest(t, m, v)
	f, ok := p.RetraitDuRadical("slayer")
	if !ok {
		t.Fatal("retrait attendu")
	}
	garde := f.Garde(m, nil)
	retirees := 0
	for _, g := range garde {
		if !g {
			retirees++
		}
	}
	if retirees != len(f.Regions[0].Faces) || retirees != 18 {
		t.Errorf("faces retirees = %d (region %d), veut 18", retirees, len(f.Regions[0].Faces))
	}
	plan, err := PlanDesMurs(m, garde)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range plan.Aretes {
		if a[0] > 12.5 || a[2] > 12.5 {
			t.Errorf("arete %v au-dela du fermant dans le plan de la famille", a)
		}
	}
	// Une garde de depart est respectee : une face deja ecartee le reste.
	base := make([]bool, len(m.Faces))
	for i := range base {
		base[i] = i != 0
	}
	if g := f.Garde(m, base); g[0] {
		t.Error("la face ecartee par la garde de depart doit le rester")
	}
}

func TestBloqueurMinceSuitLAxeGauche(t *testing.T) {
	// « 16x2x8 » : 1,6 le long de l'axe gauche, 0,2 le long de l'avant, 0,8 de haut (mesure sur
	// les cartes Forge, voir emprisesFermants). Avant = +X : la paroi est en travers d'un couloir
	// qui court le long de X et le ferme.
	m := carteCouloir(10)
	v := variante(apparition(0, 2, 2), objetTest(1, typeBloqueurMince, 12, 1.5, 0.4, "infection_exclude"))
	p := calculeTest(t, m, v)
	if len(p.Familles) != 1 {
		t.Fatalf("familles = %+v, la paroi en travers ferme le couloir", p.Familles)
	}
	// Tournee d'un quart de tour (avant = +Y), la paroi court le long du couloir et ne ferme rien.
	o := objetTest(1, typeBloqueurMince, 12, 1.5, 0.4, "infection_exclude")
	o.Forward = mapvar.Vec3{Y: 1}
	p = calculeTest(t, m, variante(apparition(0, 2, 2), o))
	if len(p.Familles) != 0 {
		t.Fatalf("familles = %+v, la paroi le long du couloir ne ferme rien", p.Familles)
	}
}

func TestBloqueurAEchelleSansReferenceEstCompte(t *testing.T) {
	m := carteCouloir(10)
	o := objetTest(1, typeBloqueurEchelle, 12, 1.5, 0.4, "infection_exclude")
	o.Scale = &mapvar.Vec3{X: 2, Y: 2, Z: 2}
	v := variante(apparition(0, 2, 2), o)
	p := calculeTest(t, m, v)
	if p.Bilan.FermantsSansEmprise != 1 || len(p.Familles) != 0 {
		t.Fatalf("sans reference : bilan %+v, familles %+v", p.Bilan, p.Familles)
	}
	// Avec la dimension de reference du type, l'echelle s'applique : 1 x 2 = 2 de cote, le couloir
	// est ferme.
	p, err := CalculePlanParMode(context.Background(), m, nil, v, OptionsPlanParMode{
		DimensionsDeReference: map[int32][3]float64{typeBloqueurEchelle: {1, 1, 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if p.Bilan.FermantsSansEmprise != 0 || len(p.Familles) != 1 {
		t.Fatalf("avec reference : bilan %+v, familles %+v", p.Bilan, p.Familles)
	}
}

func TestEtagesSansSommetCommunNeSeRejoignentPas(t *testing.T) {
	// Un pont au-dessus du couloir, sans sommet commun avec lui : l'apparition sur le pont n'atteint
	// pas le sol, et une porte au sol ne retire rien du pont.
	sol := carteCouloir(10)
	pont := maillageDeCellules(3, cellules(11, 0, 13, 3))
	m := &hinavmesh.Maillage{Sommets: append([]hinavmesh.Point{}, sol.Sommets...), Faces: append([]hinavmesh.Face{}, sol.Faces...)}
	decalage := int32(len(m.Sommets))
	m.Sommets = append(m.Sommets, pont.Sommets...)
	for _, f := range pont.Faces {
		g := hinavmesh.Face{}
		for _, s := range f.Sommets {
			g.Sommets = append(g.Sommets, s+decalage)
		}
		m.Faces = append(m.Faces, g)
	}
	v := variante(apparition(0, 2, 2), objetTest(1, 0, 12, 2.5, 3),
		objetTest(2, typePorteLourde, 12, 1.5, 0, "infection_exclude"))
	p := calculeTest(t, m, v)
	if len(p.Familles) != 1 {
		t.Fatalf("familles = %+v", p.Familles)
	}
	for _, r := range p.Familles[0].Regions {
		for _, f := range r.Faces {
			if f >= len(sol.Faces) {
				t.Errorf("face %d du pont retiree", f)
			}
		}
	}
	if got := p.Familles[0].Aire; math.Abs(got-aireDerriereLeFermant) > 1e-9 {
		t.Errorf("aire retiree = %v, veut %v", got, aireDerriereLeFermant)
	}
}

func TestDecorQuelconqueIgnore(t *testing.T) {
	m := carteCouloir(10)
	v := variante(apparition(0, 2, 2), objetTest(1, typeDecorQuelconque, 12, 1.5, 0, "infection_exclude"))
	p := calculeTest(t, m, v)
	if p.Bilan.Fermants != 0 || len(p.Familles) != 0 {
		t.Errorf("bilan = %+v", p.Bilan)
	}
}

func TestPortePoseeParSaCharniere(t *testing.T) {
	// Une grille posee par sa charniere sur le bord du couloir (y = 1), son battant de 1 de large
	// le long de l'axe gauche (+Y). Le cylindre centre sur la charniere laisse passer de y = 1,7 a
	// 2 ; la boite du modele au pivot ferme le couloir.
	m := carteCouloir(10)
	v := variante(apparition(0, 2, 2), objetTest(1, typeGrilleFer, 12, 1, 0, "infection_exclude"))
	p := calculeTest(t, m, v)
	if len(p.Familles) != 0 || p.Bilan.FermantsSansModele != 1 {
		t.Fatalf("cylindre : familles %+v, bilan %+v", p.Familles, p.Bilan)
	}
	p, err := CalculePlanParMode(context.Background(), m, nil, v, OptionsPlanParMode{
		BoitesDesModeles: map[int32][2][3]float64{typeGrilleFer: {{-0.05, 0, 0}, {0.05, 1, 1.2}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Familles) != 1 || p.Bilan.FermantsSansModele != 0 {
		t.Fatalf("boite du modele : familles %+v, bilan %+v", p.Familles, p.Bilan)
	}
	if got := p.Familles[0].Aire; math.Abs(got-aireDerriereLeFermant) > 1e-9 {
		t.Errorf("aire retiree = %v, veut %v", got, aireDerriereLeFermant)
	}
}
