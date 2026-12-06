package himap

// relief_traits_passages_test.go — les contremarches et les murs des passages couverts, sur des rendus
// et des maillages synthetiques. Le cadre est celui de renduDe (100 x 100 cellules de 0,1 u) : le monde
// va de (0, 0) a (10, 10), la colonne i du cadre est x = (i + 0,5) / 10 et la ligne j y = 10 - (j + 0,5) / 10.

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/JGtm/halo-infinite-files-reader/hinavmesh"
)

// traitsAvecSols calcule le relief, les sols puis les traits du rendu `h` et du maillage `m`.
func traitsAvecSols(t *testing.T, h func(i, j int) (float64, bool), m *hinavmesh.Maillage) (*Relief, BilanTraits) {
	t.Helper()
	r := renduDe(100, 100, celluleTest, [2]float64{0, 0}, h)
	rel := calcule(t, r, m, nil, CalageFondDuRendu(r))
	if err := rel.CalculeSols(context.Background(), m, nil); err != nil {
		t.Fatal(err)
	}
	return rel, traits(t, rel)
}

// xDe rend l'abscisse monde du centre de la cellule i.
func xDe(i int) float64 { return (float64(i) + 0.5) * celluleTest }

// pontSurCouloir : un couloir bas a z = 0 de (2, 4) a (8, 6), sous un pont a z = 3 de x = 4 a x = 6
// sur toute la hauteur du cadre. Le rendu voit le pont la ou il passe, le sol ailleurs.
func pontSurCouloir(x0, x1 float64) (func(i, j int) (float64, bool), *hinavmesh.Maillage) {
	h := func(i, _ int) (float64, bool) {
		if x := xDe(i); x >= x0 && x < x1 {
			return 3, true
		}
		return 0, true
	}
	return h, maillageDe(rect{2, 4, 8, 6, 0}, rect{x0, 0, x1, 10, 3})
}

// Un couloir sous un pont : deux murs couverts, le long des deux bords du couloir et sous le pont
// seulement. Les entrees du tunnel, ou le sol continue a decouvert, ne sont pas des murs.
func TestDessousMursDuCouloirSousLePont(t *testing.T) {
	h, m := pontSurCouloir(4, 6)
	rel, b := traitsAvecSols(t, h, m)
	d := rel.Donnees.Lines.Dessous
	if len(d) != 2 {
		t.Fatalf("%d murs couverts, attendu 2 : %v", len(d), d)
	}
	if b.Dessous.Longueur < 3.5 || b.Dessous.Longueur > 4.5 {
		t.Errorf("longueur des murs couverts %.2f u, attendu environ 2 x 2 u", b.Dessous.Longueur)
	}
	for _, poly := range d {
		for _, p := range decodePolyligne(poly) {
			// Bords du couloir : y = 6 et y = 4, soit les pas entre les lignes 39 et 40, et 59 et 60.
			if math.Abs(p.y-39.5) > 1 && math.Abs(p.y-59.5) > 1 {
				t.Errorf("point %v hors des bords du couloir", p)
			}
			if p.x < 39 || p.x > 60 {
				t.Errorf("point %v hors de l'emprise du pont", p)
			}
		}
	}
	if len(rel.Donnees.Lines.Contremarches) != 0 {
		t.Errorf("contremarches %v sur des sols plats", rel.Donnees.Lines.Contremarches)
	}
}

// Un couvert de 0,8 u de large (un surplomb) est plus etroit que LargeurMinCouvert : aucun mur, bien
// que chaque bord couvert depasse LongueurMinDessous.
func TestDessousCouvertEtroitEcarte(t *testing.T) {
	h, m := pontSurCouloir(4, 4.8)
	rel, _ := traitsAvecSols(t, h, m)
	if d := rel.Donnees.Lines.Dessous; len(d) != 0 {
		t.Errorf("%d murs couverts sous un surplomb de 0,8 u, attendu aucun : %v", len(d), d)
	}
}

// rampe : une face du maillage de (x0, y0) a (x1, y1), de z0 en x0 a z1 en x1.
func rampe(m *hinavmesh.Maillage, x0, y0, x1, y1, z0, z1 float64) {
	n := int32(len(m.Sommets))
	m.Sommets = append(m.Sommets,
		hinavmesh.Point{X: x0, Y: y0, Z: z0}, hinavmesh.Point{X: x1, Y: y0, Z: z1},
		hinavmesh.Point{X: x1, Y: y1, Z: z1}, hinavmesh.Point{X: x0, Y: y1, Z: z0})
	m.Faces = append(m.Faces, hinavmesh.Face{Sommets: []int32{n, n + 1, n + 2, n + 3}})
}

// escalier : un palier a z = 0 jusqu'a x = 2, une rampe du maillage de x = 2 a x = 8 (pente 0,5) et un
// palier a z = 3, sur y de 3 a 7. Le rendu `marches` dit la hauteur du dessus sur la rampe.
func escalier(marches func(x float64) float64) (func(i, j int) (float64, bool), *hinavmesh.Maillage) {
	m := maillageDe(rect{0, 3, 2, 7, 0}, rect{8, 3, 10, 7, 3})
	rampe(m, 2, 3, 8, 7, 0, 3)
	h := func(i, _ int) (float64, bool) {
		switch x := xDe(i); {
		case x < 2:
			return 0, true
		case x >= 8:
			return 3, true
		default:
			return marches(x), true
		}
	}
	return h, m
}

// Un escalier de marches de 0,2 u tous les 0,4 u, sur une rampe du maillage : une contremarche par
// marche (14 sur la rampe, une au palier du haut), aucune rupture entre elles.
func TestContremarchesDUnEscalier(t *testing.T) {
	h, m := escalier(func(x float64) float64 { return 0.2 * math.Floor((x-2)/0.4) })
	rel, b := traitsAvecSols(t, h, m)
	c := rel.Donnees.Lines.Contremarches
	if len(c) != 15 {
		t.Fatalf("%d contremarches, attendu 15", len(c))
	}
	for _, poly := range c {
		pts := decodePolyligne(poly)
		if len(pts) != 2 || pts[0].x != pts[1].x {
			t.Errorf("contremarche %v : attendu un segment a x constant", pts)
		}
	}
	if b.Contremarches.Longueur < 15*3.8 || b.Contremarches.Longueur > 15*4.2 {
		t.Errorf("longueur des contremarches %.1f u, attendu environ 15 x 4 u", b.Contremarches.Longueur)
	}
	for _, poly := range rel.Donnees.Lines.Ruptures {
		for _, p := range decodePolyligne(poly) {
			if p.x > 21 && p.x < 79 && p.y > 32 && p.y < 68 {
				t.Errorf("rupture %v au milieu de l'escalier : les marches sont sous SeuilRupture", p)
			}
		}
	}
	if len(rel.Donnees.Lines.Dessous) != 0 {
		t.Errorf("murs couverts %v sur un escalier a decouvert", rel.Donnees.Lines.Dessous)
	}
}

// Une rampe dessinee lisse (le dessus suit le maillage) n'a pas de contremarche, ni un rebord de 0,2 u
// sur un sol plat du maillage.
func TestContremarchesNiRampeLisseNiRebordSurSolPlat(t *testing.T) {
	h, m := escalier(func(x float64) float64 { return 0.5 * (x - 2) })
	if rel, _ := traitsAvecSols(t, h, m); len(rel.Donnees.Lines.Contremarches) != 0 {
		t.Errorf("rampe lisse : %d contremarches, attendu aucune", len(rel.Donnees.Lines.Contremarches))
	}
	rebord := func(i, _ int) (float64, bool) {
		if xDe(i) >= 5 {
			return 0.2, true
		}
		return 0, true
	}
	if rel, _ := traitsAvecSols(t, rebord, maillageDe(rect{0, 0, 10, 10, 0.1})); len(rel.Donnees.Lines.Contremarches) != 0 {
		t.Errorf("rebord sur sol plat : %d contremarches, attendu aucune", len(rel.Donnees.Lines.Contremarches))
	}
}

// Sans CalculeSols, les deux familles sont vides et ecrites `[]` sous leurs cles publiees.
func TestPassagesSansSolsVidesEtPublies(t *testing.T) {
	h, m := escalier(func(x float64) float64 { return 0.2 * math.Floor((x-2)/0.4) })
	r := renduDe(100, 100, celluleTest, [2]float64{0, 0}, h)
	rel := calcule(t, r, m, nil, CalageFondDuRendu(r))
	traits(t, rel)
	l := rel.Donnees.Lines
	if l.Contremarches == nil || l.Dessous == nil || len(l.Contremarches) != 0 || len(l.Dessous) != 0 {
		t.Fatalf("sans sols : contremarches %v, dessous %v, attendu deux listes vides", l.Contremarches, l.Dessous)
	}
	brut, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	for _, cle := range []string{`"treads":[]`, `"under":[]`} {
		if !strings.Contains(string(brut), cle) {
			t.Errorf("JSON des traits %s : %s absent", brut, cle)
		}
	}
}

// L'ouverture garde un carre plein et tout ce qu'un carre plein couvre, ote une bande plus etroite que
// le carre.
func TestOuvertureDuMasque(t *testing.T) {
	const w, h = 20, 20
	m := make([]bool, w*h)
	for j := 2; j < 9; j++ { // carre de 7 x 7
		for i := 2; i < 9; i++ {
			m[j*w+i] = true
		}
	}
	for j := 12; j < 14; j++ { // bande de 2 de haut
		for i := 0; i < w; i++ {
			m[j*w+i] = true
		}
	}
	o := ouverture(m, w, h, 2)
	for k := range m {
		i, j := k%w, k/w
		dansLeCarre := i >= 2 && i < 9 && j >= 2 && j < 9
		if o[k] != dansLeCarre {
			t.Fatalf("pixel (%d, %d) : ouverture %v, attendu %v", i, j, o[k], dansLeCarre)
		}
	}
}
