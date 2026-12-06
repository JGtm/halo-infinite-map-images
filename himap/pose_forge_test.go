package himap

// Tests de la pose d'un objet Forge (pose_forge.go, telescopage_forge.go). Les valeurs mesurees
// (Outlook, Origin, Fortress) et la plupart des cas viennent des tests de llampwall
// (installation-08, internal/mapexport), adaptes ici.

import (
	"iter"
	"math"
	"testing"

	"github.com/JGtm/halo-infinite-files-reader/mapvar"
)

func procheVec(a, b [3]float64, tol float64) bool {
	for k := range 3 {
		if math.Abs(a[k]-b[k]) > tol {
			return false
		}
	}
	return true
}

// TestInstanceForgeAppliqueLEchelle : l'echelle stockee s'applique par axe local (avant, gauche,
// haut) ; sans echelle, l'objet garde l'echelle unitaire de son type.
func TestInstanceForgeAppliqueLEchelle(t *testing.T) {
	s := mapvar.Vec3{X: 2, Y: 3, Z: 4}
	o := mapvar.Object{Pos: mapvar.Vec3{X: 10, Y: 20, Z: 30}, Forward: mapvar.Vec3{Y: 1}, Up: mapvar.Vec3{Z: 1}, Scale: &s}
	// avant = +Y, haut = +Z, gauche = haut x avant = -X.
	if got := InstanceForge(o).LocalToWorld([3]float64{1, 1, 1}); !procheVec(got, [3]float64{7, 22, 34}, 1e-12) {
		t.Errorf("avec echelle : %v, attendu [7 22 34]", got)
	}
	o.Scale = nil
	if got := InstanceForge(o).LocalToWorld([3]float64{1, 1, 1}); !procheVec(got, [3]float64{9, 21, 31}, 1e-12) {
		t.Errorf("sans echelle : %v, attendu [9 21 31]", got)
	}
}

// TestInstanceDecalee : le decalage suit l'echelle par axe local et la base de la pose.
func TestInstanceDecalee(t *testing.T) {
	in := Instance{
		Position: [3]float64{10, 20, 30},
		Scale:    [3]float64{2, 3, 4},
		Forward:  [3]float64{0, 1, 0},
		Left:     [3]float64{-1, 0, 0},
		Up:       [3]float64{0, 0, 1},
	}
	if p := instanceDecalee(in, [3]float64{1, 1, 0.5}).Position; p != [3]float64{7, 22, 32} {
		t.Errorf("position %v, attendue [7 22 32]", p)
	}
}

// TestOrigineRtgo : un `rtgo` recentre prend le pivot de son propre `mode` (coin ou centre de la
// boite) ; un `mode` d'une autre taille, ou aucun, pose la base du `rtgo` sur la position.
func TestOrigineRtgo(t *testing.T) {
	rmn, rmx := [3]float64{-0.3, -1, -0.2}, [3]float64{0.3, 1, 0.2}
	cas := []struct {
		nom      string
		mmn, mmx [3]float64
		lu       bool
		veut     [3]float64
	}{
		{"pivot au coin", [3]float64{0, -1, -0.4}, [3]float64{0.6, 1, 0}, true, [3]float64{0.3, 0, -0.2}},
		{"pivot au centre", rmn, rmx, true, [3]float64{}},
		{"autre boite", [3]float64{0, 0, 0}, [3]float64{2, 2, 2}, true, [3]float64{0, 0, 0.2}},
		{"sans mode", [3]float64{}, [3]float64{}, false, [3]float64{0, 0, 0.2}},
	}
	for _, c := range cas {
		if got := origineRtgo(rmn, rmx, c.mmn, c.mmx, c.lu); !procheVec(got, c.veut, 1e-9) {
			t.Errorf("%s : %v, attendu %v", c.nom, got, c.veut)
		}
	}
}

// TestOrigineParmi : le `rtgo` prend le pivot du premier `mode` candidat de sa taille, pas du
// premier candidat (type de rocher d'Origin, trois tailles) ; la lecture s'arrete a ce candidat.
func TestOrigineParmi(t *testing.T) {
	rmn, rmx := [3]float64{-10.67, -4.44, -3.99}, [3]float64{10.75, 4.43, 4.00}
	petit := [2][3]float64{{-2.15, -0.89, -0.81}, {2.16, 0.91, 0.80}}
	moyen := [2][3]float64{{-10.76, -4.46, -4.07}, {10.77, 4.56, 4.00}}
	grand := [2][3]float64{{-17.22, -7.14, -6.50}, {17.23, 7.30, 6.40}}
	base := [3]float64{0, 0, 3.99}
	cas := []struct {
		nom    string
		boites [][2][3]float64
		veut   [3]float64
		lus    int
	}{
		{"second candidat de la taille", [][2][3]float64{petit, moyen, grand}, [3]float64{-0.09, -0.02, -0.08}, 2},
		{"premier candidat de la taille", [][2][3]float64{moyen, petit}, [3]float64{-0.09, -0.02, -0.08}, 1},
		{"aucun candidat de la taille", [][2][3]float64{petit, grand}, base, 2},
		{"aucun candidat", nil, base, 0},
	}
	for _, c := range cas {
		lus := 0
		var seq iter.Seq2[[3]float64, [3]float64] = func(yield func([3]float64, [3]float64) bool) {
			for _, b := range c.boites {
				lus++
				if !yield(b[0], b[1]) {
					return
				}
			}
		}
		if got := origineParmi(rmn, rmx, seq); !procheVec(got, c.veut, 1e-9) {
			t.Errorf("%s : %v, attendu %v", c.nom, got, c.veut)
		}
		if lus != c.lus {
			t.Errorf("%s : %d candidats lus, %d attendus", c.nom, lus, c.lus)
		}
	}
}

// TestSectionsParDefaut : un `mode` dessine la premiere permutation de chaque region ; une
// permutation sans section n'en dessine aucune.
func TestSectionsParDefaut(t *testing.T) {
	regions := []Region{
		{Name: 1, Permutations: []Permutation{{Name: 1, SectionIndex: 0, SectionCount: 2}, {Name: 2, SectionIndex: 2, SectionCount: 2}}},
		{Name: 3, Permutations: []Permutation{{Name: 1, SectionIndex: -1}}},
		{Name: 4, Permutations: []Permutation{{Name: 1, SectionIndex: 5, SectionCount: 1}}},
		{Name: 5},
	}
	got := sectionsParDefaut(regions)
	if len(got) != 3 || got[0] != 0 || got[1] != 1 || got[2] != 5 {
		t.Errorf("sections %v, attendues [0 1 5]", got)
	}
}

// TestAxesFixes : un axe est fixe quand toutes les tailles y ont la meme etendue (plaques
// d'Outlook, toutes epaisses de 0,41 m) ; une seule taille n'en fixe aucun.
func TestAxesFixes(t *testing.T) {
	plaque := func(x, y float64) [2][3]float64 {
		return [2][3]float64{{-x / 2, -y / 2, 0}, {x / 2, y / 2, 0.408}}
	}
	plaques := [][2][3]float64{plaque(0.8, 3.2), plaque(3.2, 3.2), plaque(12.8, 3.2), plaque(3.2, 6.4)}
	if got := axesFixes(plaques); got != [3]bool{false, false, true} {
		t.Errorf("plaques : fixes %v, attendu [false false true]", got)
	}
	if got := axesFixes(plaques[:1]); got != [3]bool{} {
		t.Errorf("une taille : fixes %v, attendu aucun", got)
	}
}

// TestEstLibre : libre = au moins deux tailles et aucun axe fixe.
func TestEstLibre(t *testing.T) {
	for _, c := range []struct {
		fixes   [3]bool
		tailles int
		veut    bool
	}{
		{[3]bool{}, 7, true},
		{[3]bool{true, false, false}, 5, false},
		{[3]bool{}, 1, false},
		{[3]bool{}, 0, false},
	} {
		if got := estLibre(c.fixes, c.tailles); got != c.veut {
			t.Errorf("estLibre(%v, %d) = %v, attendu %v", c.fixes, c.tailles, got, c.veut)
		}
	}
}

// TestRapportsReference : reference sur etendue du modele par axe ; 1 sans reference lue, sur un
// axe plat, ou pour un rapport invraisemblable.
func TestRapportsReference(t *testing.T) {
	mn, mx := [3]float64{-0.1, -0.3, 0}, [3]float64{0.1, 0.3, 0.8}
	got := rapportsReference([3]float64{0.2038, 0.4028, 0.8017}, true, mn, mx)
	if !procheVec(got, [3]float64{1.019, 0.6713, 1.0021}, 1e-3) {
		t.Fatalf("rapports %v", got)
	}
	if got := rapportsReference([3]float64{0.2, 0.4, 0.8}, false, mn, mx); got != [3]float64{1, 1, 1} {
		t.Errorf("reference non lue : %v, attendu des 1", got)
	}
	if got := rapportsReference([3]float64{0.2, 40, 0.8}, true, mn, [3]float64{0.1, 0.3, 0}); got[1] != 1 || got[2] != 1 {
		t.Errorf("rapport invraisemblable ou axe plat : %v, attendu 1 en Y et Z", got)
	}
}

// TestEchelleTelescopique : un objet telescopique garde ses axes fixes a 1 ; un objet statique,
// ou sans echelle, est rendu tel quel ; l'echelle de l'objet d'origine n'est pas modifiee.
func TestEchelleTelescopique(t *testing.T) {
	s := mapvar.Vec3{X: 5.09, Y: 1.28, Z: 5.09}
	o := mapvar.Object{ModeForge: mapvar.ModeForgeTelescopique, Scale: &s}
	plaque := telescopage{fixes: [3]bool{false, false, true}, rapport: [3]float64{1, 1, 1}}
	got, d := echelleTelescopique(o, plaque)
	if *got.Scale != (mapvar.Vec3{X: 5.09, Y: 1.28, Z: 1}) || d != [3]float64{} {
		t.Errorf("telescopique : echelle %v decalage %v", *got.Scale, d)
	}
	if s.Z != 5.09 {
		t.Errorf("echelle de l'objet modifiee : %v", s)
	}
	o.ModeForge = 2
	if got, _ := echelleTelescopique(o, telescopage{fixes: [3]bool{true, true, true}}); *got.Scale != s {
		t.Errorf("statique : echelle %v, attendue %v", *got.Scale, s)
	}
	o.ModeForge, o.Scale = mapvar.ModeForgeTelescopique, nil
	if got, _ := echelleTelescopique(o, telescopage{fixes: [3]bool{true, true, true}}); got.Scale != nil {
		t.Errorf("sans echelle : %v, attendu nil", *got.Scale)
	}
}

// TestEchelleTelescopiqueReference : poutre en I d'Outlook (reference moitie de son modele de
// 0,4 x 0,4 x 0,8, origine a un bout), echelle stockee (1,332 ; 3,732 ; 10,547) : dessinee
// 0,27 x 0,75 x 4,22, centree ou la boite du modele est centree.
func TestEchelleTelescopiqueReference(t *testing.T) {
	s := mapvar.Vec3{X: 1.332, Y: 3.732, Z: 10.547}
	o := mapvar.Object{ModeForge: mapvar.ModeForgeTelescopique, Scale: &s}
	poutre := telescopage{rapport: [3]float64{0.5, 0.5, 0.5}, centre: [3]float64{0, 0, 0.4}}
	got, d := echelleTelescopique(o, poutre)
	e := [3]float64{got.Scale.X, got.Scale.Y, got.Scale.Z}
	if !procheVec(e, [3]float64{0.666, 1.866, 5.2735}, 1e-9) {
		t.Fatalf("echelle %v", e)
	}
	lo, hi := (0+d[2])*e[2], (0.8+d[2])*e[2]
	if math.Abs((lo+hi)/2-0.4) > 1e-9 || math.Abs(hi-lo-4.2188) > 1e-9 {
		t.Errorf("Z de %.4f a %.4f, attendu 4,2188 de long centre sur 0,4", lo, hi)
	}
	if d[0] != 0 || d[1] != 0 {
		t.Errorf("decalage %v sur des axes centres, attendu 0", d)
	}
}

// TestEchelleTelescopiqueLibre : chapeau de socle d'Origin (telescopique sur les trois axes,
// reference = modele de 0,2 m, origine au pied, pose a z 61,57), echelle (5,90 ; 5,90 ; 6,12) :
// etire autour du centre de sa boite, son sommet finit a 62,28.
func TestEchelleTelescopiqueLibre(t *testing.T) {
	s := mapvar.Vec3{X: 5.90, Y: 5.90, Z: 6.12}
	o := mapvar.Object{ModeForge: mapvar.ModeForgeTelescopique, Scale: &s}
	cylindre := telescopage{libre: true, rapport: [3]float64{1.0086, 1.0074, 1.0000051}, centre: [3]float64{-0.0005, -0.00016, 0.0994}}
	got, d := echelleTelescopique(o, cylindre)
	e := [3]float64{got.Scale.X, got.Scale.Y, got.Scale.Z}
	lo, hi := (-0.0012+d[2])*e[2], (0.2+d[2])*e[2]
	if math.Abs((lo+hi)/2-0.0994) > 1e-3 || math.Abs(61.57+hi-62.28) > 0.01 {
		t.Errorf("Z de %.4f a %.4f, sommet %.3f", lo, hi, 61.57+hi)
	}
	for a := range 2 {
		if c := (cylindre.centre[a] + d[a]) * e[a]; math.Abs(c-cylindre.centre[a]) > 1e-9 {
			t.Errorf("axe %d : centre deplace en %.5f", a, c)
		}
	}
	cylindre.libre = false
	if _, d := echelleTelescopique(o, cylindre); d != [3]float64{} {
		t.Errorf("non libre : decalage %v, attendu aucun", d)
	}
}

// TestPoseTypeForgeSurUnCube : chaine complete sur un cube synthetique. Le `rtgo` est centre sur
// son origine, le `mode` du type a son pivot au coin bas : l'objet pose a l'echelle (2, 3, 4)
// occupe la boite [pos, pos + (2, 3, 4)] le long de ses axes locaux.
func TestPoseTypeForgeSurUnCube(t *testing.T) {
	rmn, rmx := [3]float64{-0.5, -0.5, -0.5}, [3]float64{0.5, 0.5, 0.5}
	mmn, mmx := [3]float64{0, 0, 0}, [3]float64{1, 1, 1}
	p := poseTypeForge{origine: origineRtgo(rmn, rmx, mmn, mmx, true)}
	s := mapvar.Vec3{X: 2, Y: 3, Z: 4}
	o := mapvar.Object{Pos: mapvar.Vec3{X: 100, Y: 50, Z: 10}, Forward: mapvar.Vec3{X: 1}, Up: mapvar.Vec3{Z: 1}, Scale: &s}
	in := p.instance(o)
	// gauche = haut x avant = +Y : les coins du cube vont de pos a pos + (2, 3, 4).
	if got := in.LocalToWorld(rmn); !procheVec(got, [3]float64{100, 50, 10}, 1e-9) {
		t.Errorf("coin bas : %v, attendu [100 50 10]", got)
	}
	if got := in.LocalToWorld(rmx); !procheVec(got, [3]float64{102, 53, 14}, 1e-9) {
		t.Errorf("coin haut : %v, attendu [102 53 14]", got)
	}
}

// TestPoseTypeForgeTelescopiqueCentree : une poutre telescopique dont la reference est la moitie
// du modele s'etire autour du centre de sa boite, decalee de l'origine de son `rtgo`.
func TestPoseTypeForgeTelescopiqueCentree(t *testing.T) {
	// Modele : Z de 0 a 0,8 (origine a un bout), deja a la base de la position (origine nulle).
	p := poseTypeForge{telescopage: telescopage{rapport: [3]float64{1, 1, 0.5}, centre: [3]float64{0, 0, 0.4}}}
	s := mapvar.Vec3{X: 1, Y: 1, Z: 10}
	o := mapvar.Object{ModeForge: mapvar.ModeForgeTelescopique, Forward: mapvar.Vec3{X: 1}, Up: mapvar.Vec3{Z: 1}, Scale: &s}
	in := p.instance(o)
	bas, haut := in.LocalToWorld([3]float64{0, 0, 0}), in.LocalToWorld([3]float64{0, 0, 0.8})
	if math.Abs((bas[2]+haut[2])/2-0.4) > 1e-9 || math.Abs(haut[2]-bas[2]-4) > 1e-9 {
		t.Errorf("Z de %.3f a %.3f, attendu 4 de long centre sur 0,4", bas[2], haut[2])
	}
	statique := o
	statique.ModeForge = 2
	if h := p.instance(statique).LocalToWorld([3]float64{0, 0, 0.8}); math.Abs(h[2]-8) > 1e-9 {
		t.Errorf("objet statique : sommet %.3f, attendu 8 (echelle stockee, autour de l'origine)", h[2])
	}
}
