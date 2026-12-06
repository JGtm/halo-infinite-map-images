package himap

// plan_par_mode_fermants.go — LES FERMANTS D'UNE VARIANTE ET LEUR EMPRISE, pour CalculePlanParMode.
//
// EMPRISE (emprisesFermants) :
//
//   - bloqueur de joueur ou universel a taille fixe : une boite orientee centree sur la position,
//     aux dimensions du nom (« Player Blocker 16x2x8 ») en dixiemes de metre monde, multipliees
//     par l'echelle de l'objet quand il en porte une ; ordreAxesNom dit quel axe local chaque
//     nombre mesure ;
//   - bloqueur « Scalable » : la meme boite, aux dimensions de reference que l'appelant donne
//     (OptionsPlanParMode.DimensionsDeReference) ; sans elles, il est ignore et compte ;
//   - porte, grille, barriere : la boite de son modele au pivot (OptionsPlanParMode.BoitesDesModeles,
//     lue par BoitesDesFermants), a l'echelle de l'objet ; sans elle, un cylindre vertical de rayon
//     RayonFermantSansForme (multiplie par la plus grande composante de l'echelle), de
//     piedFermantSansForme sous la position a hauteurFermantSansForme au-dessus, compte dans
//     FermantsSansModele.
//
// Un bloqueur d'equipe n'a pas d'emprise : il ne ferme que pour une equipe.

import (
	"math"
	"regexp"
	"sort"
	"strconv"

	"github.com/JGtm/halo-infinite-files-reader/mapvar"
)

const (
	// RayonFermantSansForme : rayon, en metres monde, de l'emprise d'une porte, d'une grille ou
	// d'une barriere dont la boite du modele n'est pas fournie. Repris de la recherche du
	// 2026-11-18 ; une porte posee par sa charniere deborde de ce disque (BoitesDesFermants).
	RayonFermantSansForme = 0.7
	// piedFermantSansForme et hauteurFermantSansForme : etendue verticale de ce cylindre autour
	// de la position (les portes des cartes natives sont posees au niveau du sol).
	piedFermantSansForme    = 0.5
	hauteurFermantSansForme = 1.5
	// echelleNomBloqueur : les dimensions du nom d'un bloqueur sont en dixiemes de metre monde
	// (le 32x32x16 de Streets fait 3,2 de cote).
	echelleNomBloqueur = 0.1
)

// ordreAxesNom : pour chaque nombre du nom d'un bloqueur (dans l'ordre), l'axe local de l'objet
// qu'il mesure (0 avant, 1 gauche, 2 haut). Le premier nombre va sur l'axe gauche : sur Streets,
// trois « 16x4x4 » d'avant +X, decales en Y, ne forment la paroi qui prolonge les portes de la
// ruelle que dans cette lecture. Sur les cartes Forge, le maillage sous les parois minces ne
// tranche pas : aucune des deux lectures n'y laisse nettement moins de maillage.
var ordreAxesNom = [3]int{1, 0, 2}

var reDimensionsNom = regexp.MustCompile(`(\d+)x(\d+)x(\d+)$`)

// emprise est le volume qu'un fermant interdit : une boite orientee ou un cylindre vertical.
type emprise struct {
	boite  bool
	centre [3]float64
	// axes : avant, gauche, haut, unitaires et orthogonaux (boite).
	axes [3][3]float64
	demi [3]float64
	// rayon : cylindre, centre en XY sur centre, de min[2] a max[2].
	rayon float64
	// min et max : boite englobante monde.
	min, max [3]float64
}

// contient dit si le point monde est dans l'emprise.
func (e emprise) contient(x, y, z float64) bool {
	if x < e.min[0] || x > e.max[0] || y < e.min[1] || y > e.max[1] || z < e.min[2] || z > e.max[2] {
		return false
	}
	if !e.boite {
		dx, dy := x-e.centre[0], y-e.centre[1]
		return dx*dx+dy*dy <= e.rayon*e.rayon
	}
	d := [3]float64{x - e.centre[0], y - e.centre[1], z - e.centre[2]}
	for a := range 3 {
		if math.Abs(d[0]*e.axes[a][0]+d[1]*e.axes[a][1]+d[2]*e.axes[a][2]) > e.demi[a] {
			return false
		}
	}
	return true
}

// fermant est un fermant de la variante avec son emprise.
type fermant struct {
	objet      mapvar.Object
	closer     mapvar.Closer
	etiquete   bool
	etiquettes []string
	radicaux   []string
	emprise    emprise
}

// actifDans dit si le fermant existe dans la famille ; un fermant sans filtre existe partout.
func (f fermant) actifDans(famille string) bool {
	return !f.etiquete || f.objet.SpawnsIn(famille)
}

// raison rend la raison de retrait que le fermant donne.
func (f fermant) raison() RaisonRetrait {
	return RaisonRetrait{Objet: f.objet.Index, TypeID: f.objet.TypeID, Nom: f.closer.Name, Genre: f.closer.Kind,
		Etiquettes: f.etiquettes, Position: [3]float64{f.objet.Pos.X, f.objet.Pos.Y, f.objet.Pos.Z}}
}

// fermantsVariante : les fermants retenus d'une variante et les comptes du tri.
type fermantsVariante struct {
	liste                                      []fermant
	etiquetes, equipe, sansEmprise, sansModele int
}

// fermantsDeLaVariante trie les fermants de la variante : bloqueurs d'equipe ecartes, emprise
// calculee, filtres de mode lus.
func fermantsDeLaVariante(v *mapvar.Variant, opts OptionsPlanParMode) fermantsVariante {
	var fs fermantsVariante
	for _, o := range v.Objects {
		c, ok := o.Closer()
		if !ok {
			continue
		}
		if c.Kind == mapvar.CloserTeamBlocker {
			fs.equipe++
			continue
		}
		e, source := emprisesFermants(o, c, opts)
		switch source {
		case sourceAucune:
			fs.sansEmprise++
			continue
		case sourceCylindre:
			fs.sansModele++
		}
		f := fermant{objet: o, closer: c, emprise: e}
		in, ex := o.ModeFilters()
		for _, r := range in {
			f.etiquettes = append(f.etiquettes, r+"_include")
		}
		for _, r := range ex {
			f.etiquettes = append(f.etiquettes, r+"_exclude")
		}
		f.radicaux = append(append(f.radicaux, in...), ex...)
		// Un filtre d'inclusion sans nom (la colline) se voit a la regle d'apparition.
		f.etiquete = len(f.etiquettes) > 0 || !o.SpawnsIn(FamilleAutresModes)
		if f.etiquete {
			fs.etiquetes++
		}
		fs.liste = append(fs.liste, f)
	}
	return fs
}

// familles rend, triees, les familles a evaluer : les radicaux des fermants etiquetes, et
// FamilleAutresModes.
func (fs fermantsVariante) familles() []string {
	vus := map[string]bool{FamilleAutresModes: true}
	for _, f := range fs.liste {
		for _, r := range f.radicaux {
			vus[r] = true
		}
	}
	out := make([]string, 0, len(vus))
	for r := range vus {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}

// actifs rend, par fermant, s'il bloque une inondation de la famille : les fermants sans filtre
// toujours, les etiquetes actifs dans la famille seulement quand `etiquetes` est vrai.
func (fs fermantsVariante) actifs(famille string, etiquetes bool) []bool {
	out := make([]bool, len(fs.liste))
	for i, f := range fs.liste {
		out[i] = !f.etiquete || (etiquetes && f.actifDans(famille))
	}
	return out
}

// Source de l'emprise d'un fermant.
const (
	sourceAucune = iota
	sourceBoite
	sourceCylindre
)

// emprisesFermants rend l'emprise du fermant `o` de type `c` (regles en tete du fichier) et sa
// source ; sourceAucune quand ses dimensions sont inconnues.
func emprisesFermants(o mapvar.Object, c mapvar.Closer, opts OptionsPlanParMode) (emprise, int) {
	echelle := [3]float64{1, 1, 1}
	if o.Scale != nil {
		echelle = [3]float64{o.Scale.X, o.Scale.Y, o.Scale.Z}
	}
	if estBloqueur(c.Kind) {
		dims, ok := opts.DimensionsDeReference[o.TypeID]
		if !ok {
			dims, ok = dimensionsDuNom(c.Name)
		}
		if !ok {
			return emprise{}, sourceAucune
		}
		var boite [2][3]float64
		for k := range 3 {
			boite[0][k], boite[1][k] = -dims[k]/2, dims[k]/2
		}
		return boiteOrientee(o, boite, echelle), sourceBoite
	}
	if boite, ok := opts.BoitesDesModeles[o.TypeID]; ok {
		return boiteOrientee(o, boite, echelle), sourceBoite
	}
	k := math.Max(echelle[0], math.Max(echelle[1], echelle[2]))
	r := RayonFermantSansForme * k
	e := emprise{centre: [3]float64{o.Pos.X, o.Pos.Y, o.Pos.Z}, rayon: r}
	e.min = [3]float64{o.Pos.X - r, o.Pos.Y - r, o.Pos.Z - piedFermantSansForme*k}
	e.max = [3]float64{o.Pos.X + r, o.Pos.Y + r, o.Pos.Z + hauteurFermantSansForme*k}
	return e, sourceCylindre
}

// dimensionsDuNom lit « AxBxC » a la fin du nom d'un bloqueur et rend ses dimensions par axe
// local (avant, gauche, haut), en metres monde.
func dimensionsDuNom(nom string) ([3]float64, bool) {
	m := reDimensionsNom.FindStringSubmatch(nom)
	if m == nil {
		return [3]float64{}, false
	}
	var dims [3]float64
	for k := range 3 {
		n, err := strconv.Atoi(m[k+1])
		if err != nil || n <= 0 {
			return [3]float64{}, false
		}
		dims[ordreAxesNom[k]] = float64(n) * echelleNomBloqueur
	}
	return dims, true
}

// boiteOrientee rend la boite `boite` (coins min et max dans le repere avant, gauche, haut de
// l'objet), mise a l'echelle par axe et posee sur l'objet. Un repere degenere (avant parallele
// au haut) prend les axes du monde.
func boiteOrientee(o mapvar.Object, boite [2][3]float64, echelle [3]float64) emprise {
	haut, ok1 := unitaire([3]float64{o.Up.X, o.Up.Y, o.Up.Z})
	avant, ok2 := unitaire([3]float64{o.Forward.X, o.Forward.Y, o.Forward.Z})
	gauche, ok3 := unitaire(vectoriel(haut, avant))
	if !ok1 || !ok2 || !ok3 {
		avant, gauche, haut = [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}
	} else {
		avant = vectoriel(gauche, haut)
	}
	e := emprise{boite: true, axes: [3][3]float64{avant, gauche, haut},
		centre: [3]float64{o.Pos.X, o.Pos.Y, o.Pos.Z}}
	for a := range 3 {
		milieu := (boite[0][a] + boite[1][a]) / 2 * echelle[a]
		e.demi[a] = math.Abs(boite[1][a]-boite[0][a]) / 2 * echelle[a]
		for k := range 3 {
			e.centre[k] += milieu * e.axes[a][k]
		}
	}
	for k := range 3 {
		var ext float64
		for a := range 3 {
			ext += math.Abs(e.axes[a][k]) * e.demi[a]
		}
		e.min[k], e.max[k] = e.centre[k]-ext, e.centre[k]+ext
	}
	return e
}

func vectoriel(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func unitaire(a [3]float64) ([3]float64, bool) {
	n := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if n < 1e-9 {
		return a, false
	}
	return [3]float64{a[0] / n, a[1] / n, a[2] / n}, true
}
