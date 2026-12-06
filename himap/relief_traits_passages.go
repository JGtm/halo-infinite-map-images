package himap

// relief_traits_passages.go — DEUX FAMILLES DE TRAITS TIREES DES SOLS DU MAILLAGE : LES CONTREMARCHES
// ET LES MURS DES PASSAGES COUVERTS.
//
// Les deux se lisent sur la pile des sols par pixel, refaite depuis DonneesRelief.Floors comme le web
// la refait (relief_sols_pile.go) : elles demandent que CalculeSols ait tourne, et restent vides sinon.
// Ce sont des pas du treillis des ruptures (traceDesPas), entre deux pixels voisins :
//
//   - une CONTREMARCHE separe deux marches d'un escalier. Le maillage de navigation lisse un escalier
//     en rampe et ses marches sautent de moins de SeuilRupture : aucune rupture ne les montre. Le pas
//     entre p et q en est une quand la hauteur du dessus y saute de plus de SeuilContremarche (et pas
//     plus de SeuilRupture), que le sol visible des deux cotes est une pente du maillage d'au moins
//     PenteMinContremarche, montant dans le meme sens, et que le saut vaut au moins RapportPalier fois
//     ce que la pente monte sur le pas : le dessus avance par paliers, la ou le maillage monte en
//     continu ;
//   - un MUR DE PASSAGE COUVERT est le bord d'un sol bas que le dessus couvre (un tunnel, le dessous
//     d'un pont, l'etage bas d'un batiment). Un sol est couvert a un pixel quand le dessus y passe au
//     moins HauteurMinCouvert plus haut ; les couverts plus etroits que LargeurMinCouvert (un rebord,
//     une corniche) sont ecartes par une ouverture morphologique. Le pas entre p et q en est un quand p
//     porte un sol couvert et que q n'a aucun sol a moins de SeuilRupture de celui-ci : le sol bas
//     s'arrete la. Une entree de tunnel, ou le sol continue a decouvert, n'est pas un mur.
//
// Aucun trait ne porte de hauteur, comme les autres familles : le lecteur les filtre par sa coupe.
//
// Le dessin de ces deux familles (tirets sur un lisere sombre) vient de OpenSpartan Cartographer (Den,
// licence MIT) ; son generateur n'est pas public, le calcul est ecrit ici.

import "math"

const (
	// SeuilContremarche : saut de hauteur, en u, entre deux pixels voisins au-dela duquel un pas peut
	// etre une contremarche (jusqu'a SeuilRupture compris ; au-dela, c'est une rupture).
	SeuilContremarche = 0.07

	// PenteMinContremarche : pente minimale du maillage (u de hauteur par u de distance) des deux cotes
	// d'une contremarche. Un saut sur un sol plat du maillage est un rebord, pas une marche.
	PenteMinContremarche = 0.2

	// RapportPalier : rapport minimal entre le saut du dessus et ce que la pente du maillage monte sur
	// le meme pas. Une rampe dessinee lisse monte autant que son maillage : rapport 1.
	RapportPalier = 2

	// LongueurMinContremarche : longueur totale, en u, sous laquelle une composante connexe de
	// contremarches est une miette et s'ote.
	LongueurMinContremarche = 0.5

	// HauteurMinCouvert : ecart, en u, entre le dessus et un sol du maillage a partir duquel ce sol est
	// couvert (environ la hauteur d'un joueur accroupi).
	HauteurMinCouvert = 0.6

	// LargeurMinCouvert : cote, en u, du carre de l'ouverture morphologique des sols couverts. Un
	// couvert plus etroit (le surplomb d'un rebord au pied d'un mur) ne fait pas un passage.
	LargeurMinCouvert = 1.0

	// LongueurMinDessous : longueur totale, en u, sous laquelle une composante connexe de murs de
	// passage couvert est une miette et s'ote.
	LongueurMinDessous = 0.5
)

// solsDesPixels : la pile des sols par pixel du cadre, refaite depuis Floors ; nil sans sol.
func (rel *Relief) solsDesPixels() *pileDeSols {
	f := rel.Donnees.Floors
	if len(f.Faces) == 0 {
		return nil
	}
	return empileLesSols(f.Sommets, f.Faces, rel.calage)
}

// sols rend les sols empiles au pixel p.
func (p *pileDeSols) sols(k int) []float32 {
	return p.couches[k*CouchesPile : k*CouchesPile+int(p.nb[k])]
}

// solVisible rend le sol de la pile au pixel k le plus proche de la hauteur du dessus `z`, s'il en est
// a SeuilRupture au plus : le sol que le dessus montre, et non un sol qu'il couvre.
func (p *pileDeSols) solVisible(k int, z float64) (float64, bool) {
	best, ok := 0.0, false
	for _, s := range p.sols(k) {
		if e := math.Abs(float64(s) - z); e <= SeuilRupture && (!ok || e < math.Abs(best-z)) {
			best, ok = float64(s), true
		}
	}
	return best, ok
}

// aUnSolPres dit si la pile au pixel k a un sol a SeuilRupture au plus de `z`.
func (p *pileDeSols) aUnSolPres(k int, z float64) bool {
	for _, s := range p.sols(k) {
		if math.Abs(float64(s)-z) <= SeuilRupture {
			return true
		}
	}
	return false
}

// contremarches rend la trace des contremarches ; vide sans sols.
func (g *grilleTraits) contremarches(pile *pileDeSols) trace {
	if pile == nil {
		return trace{position: g.positionDeRupture}
	}
	pente := PenteMinContremarche * g.mpp
	t, _ := g.traceDesPas(g.pasOu(func(p, q int) bool {
		if !g.connu[p] || !g.connu[q] || (!g.zone[p] && !g.zone[q]) {
			return false
		}
		d := g.haut[q] - g.haut[p]
		if math.Abs(d) <= SeuilContremarche || g.ecartDeRupture(p, q) {
			return false
		}
		zp, okp := pile.solVisible(p, g.haut[p])
		zq, okq := pile.solVisible(q, g.haut[q])
		if !okp || !okq {
			return false
		}
		m := zq - zp
		return math.Abs(m) >= pente && (m > 0) == (d > 0) && math.Abs(d) >= RapportPalier*math.Abs(m)
	}))
	return t
}

// dessous rend la trace des murs des passages couverts ; vide sans sols.
func (g *grilleTraits) dessous(pile *pileDeSols) trace {
	if pile == nil {
		return trace{position: g.positionDeRupture}
	}
	couvert := make([]bool, g.w*g.h)
	for k := range couvert {
		couvert[k] = g.connu[k] && g.solCouvert(pile, k, func(float64) bool { return true })
	}
	couvert = ouverture(couvert, g.w, g.h, int(math.Round(LargeurMinCouvert/(2*g.mpp))))
	mur := func(p, q int) bool {
		return couvert[p] && g.solCouvert(pile, p, func(z float64) bool { return !pile.aUnSolPres(q, z) })
	}
	t, _ := g.traceDesPas(g.pasOu(func(p, q int) bool {
		return (g.zone[p] || g.zone[q]) && (mur(p, q) || mur(q, p))
	}))
	return t
}

// solCouvert dit si un sol de la pile au pixel k est couvert (le dessus passe au moins
// HauteurMinCouvert plus haut) et verifie `et`.
func (g *grilleTraits) solCouvert(pile *pileDeSols, k int, et func(z float64) bool) bool {
	for _, s := range pile.sols(k) {
		if z := float64(s); g.haut[k]-z >= HauteurMinCouvert && et(z) {
			return true
		}
	}
	return false
}

// ouverture rend l'ouverture morphologique du masque `m` (w x h) par un carre de 2r+1 pixels de cote :
// ce que couvrent les carres entierement dans le masque. Hors de la grille, le masque est faux.
func ouverture(m []bool, w, h, r int) []bool {
	if r <= 0 {
		return m
	}
	cote := 2*r + 1
	erode := make([]bool, len(m))
	s := sommesDuMasque(m, w, h)
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			erode[j*w+i] = s.dans(i-r, j-r, i+r, j+r) == cote*cote
		}
	}
	e := sommesDuMasque(erode, w, h)
	out := make([]bool, len(m))
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			out[j*w+i] = m[j*w+i] && e.dans(i-r, j-r, i+r, j+r) > 0
		}
	}
	return out
}

// sommesCumulees : l'image integrale d'un masque, (w+1) x (h+1).
type sommesCumulees struct {
	w, h int
	s    []int32
}

// sommesDuMasque rend l'image integrale du masque `m` (w x h).
func sommesDuMasque(m []bool, w, h int) sommesCumulees {
	s := make([]int32, (w+1)*(h+1))
	for j := 0; j < h; j++ {
		var ligne int32
		for i := 0; i < w; i++ {
			if m[j*w+i] {
				ligne++
			}
			s[(j+1)*(w+1)+i+1] = s[j*(w+1)+i+1] + ligne
		}
	}
	return sommesCumulees{w: w, h: h, s: s}
}

// dans rend le nombre de pixels vrais du rectangle [i0, i1] x [j0, j1], coupe a la grille.
func (c sommesCumulees) dans(i0, j0, i1, j1 int) int {
	i0, j0 = max(i0, 0), max(j0, 0)
	i1, j1 = min(i1, c.w-1), min(j1, c.h-1)
	if i0 > i1 || j0 > j1 {
		return 0
	}
	l := c.w + 1
	return int(c.s[(j1+1)*l+i1+1] - c.s[j0*l+i1+1] - c.s[(j1+1)*l+i0] + c.s[j0*l+i0])
}
