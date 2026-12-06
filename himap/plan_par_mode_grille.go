package himap

// plan_par_mode_grille.go — LA GRILLE D'ECHANTILLONS DU PLAN ET SES INONDATIONS, pour
// CalculePlanParMode.
//
// ECHANTILLONS. Chaque face gardee porte les centres des cellules de la grille monde (pas `pas`)
// qui tombent dans son contour XY, a l'altitude de son plan ; une face trop petite pour en porter
// un porte son barycentre. Deux etages superposes ont donc chacun leurs echantillons.
//
// CONNEXITE. Deux echantillons sont relies quand ils sont dans la meme cellule ou dans deux
// cellules voisines par un cote (4-voisinage : une paroi d'une cellule d'epaisseur ne se traverse
// pas en diagonale), sur la meme face ou sur deux faces qui partagent un sommet (la connexite de
// hinavmesh.Composantes), a moins de marcheMaxEchantillons l'un de l'autre en hauteur. Le
// barycentre d'une petite face se relie a moins de 1,5 pas.
//
// BLOCAGE. Un fermant bloque un echantillon quand son emprise contient l'un des points du corps
// d'un joueur debout dessus (hauteursCorps).

import (
	"math"

	"github.com/JGtm/halo-infinite-files-reader/hinavmesh"
)

const (
	// marcheMaxEchantillons : ecart de hauteur maximal entre deux echantillons voisins de faces
	// differentes (au-dela, ce sont deux etages qui se touchent par un sommet).
	marcheMaxEchantillons = 0.3
	// rayonApparition et ecartVerticalApparition : un point d'apparition se pose sur l'echantillon
	// le plus proche a moins de ce rayon en plan et de cet ecart en hauteur.
	rayonApparition         = 0.5
	ecartVerticalApparition = 1.0
	// echantillonsMax : au-dela, le pas double (memoire bornee sur les grandes cartes Forge).
	echantillonsMax = 4_000_000
	// toleranceContour : un point sur le bord d'une face est dedans.
	toleranceContour = 1e-9
)

// hauteursCorps : points du corps d'un joueur debout testes contre les emprises, au-dessus du sol
// (de 0,1 a 0,7, comme la recherche du 2026-11-18).
var hauteursCorps = [...]float64{0.1, 0.4, 0.7}

// echantillon est un point du plan sur une face.
type echantillon struct {
	x, y, z    float64
	face       int32
	horsGrille bool
}

// grillePlan porte les echantillons des faces gardees, leurs voisins et les fermants qui les
// couvrent.
type grillePlan struct {
	pas      float64
	ech      []echantillon
	cellules map[int64][]int32
	// debutFace : les echantillons de la face f sont ech[debutFace[f]:debutFace[f+1]].
	debutFace []int32
	// voisins (CSR) : voisins de s dans voisins[debutVoisins[s]:debutVoisins[s+1]].
	voisins, debutVoisins []int32
	// couvreurs (CSR) : fermants dont l'emprise bloque s.
	couvreurs, debutCouvreurs []int32
	garde                     []bool
	aireFace                  []float64
	facesGardees              int
	aireGardee                float64
	adjacentes                map[[2]int32]bool
}

func cleCellule(gx, gy int64) int64 { return gx<<32 | (gy & 0xffffffff) }

// nouvelleGrille echantillonne les faces gardees de `m`, les relie et y pose les fermants.
func nouvelleGrille(m *hinavmesh.Maillage, garde []bool, pas float64, fermants []fermant) *grillePlan {
	g := &grillePlan{garde: make([]bool, len(m.Faces)), aireFace: make([]float64, len(m.Faces)),
		cellules: map[int64][]int32{}}
	for f, face := range m.Faces {
		g.garde[f] = (garde == nil || (f < len(garde) && garde[f])) && len(face.Sommets) >= 3
		if g.garde[f] {
			g.aireFace[f] = aireAuSolFace(m, face)
			g.aireGardee += g.aireFace[f]
			g.facesGardees++
		}
	}
	for g.aireGardee/(pas*pas) > echantillonsMax {
		pas *= 2
	}
	g.pas = pas
	g.debutFace = make([]int32, len(m.Faces)+1)
	for f := range m.Faces {
		g.debutFace[f] = int32(len(g.ech))
		if g.garde[f] {
			g.echantillonneFace(m, f)
		}
	}
	g.debutFace[len(m.Faces)] = int32(len(g.ech))
	for i, e := range g.ech {
		k := cleCellule(int64(math.Floor(e.x/pas)), int64(math.Floor(e.y/pas)))
		g.cellules[k] = append(g.cellules[k], int32(i))
	}
	g.adjacentes = facesAdjacentes(m, g.garde)
	g.relie()
	g.poseFermants(fermants)
	return g
}

// aireAuSolFace rend l'aire XY d'une face (lacet).
func aireAuSolFace(m *hinavmesh.Maillage, face hinavmesh.Face) float64 {
	var s float64
	n := len(face.Sommets)
	for k := range n {
		a, b := m.Sommets[face.Sommets[k]], m.Sommets[face.Sommets[(k+1)%n]]
		s += a.X*b.Y - b.X*a.Y
	}
	return math.Abs(s) / 2
}

// echantillonneFace ajoute les echantillons de la face f.
func (g *grillePlan) echantillonneFace(m *hinavmesh.Maillage, f int) {
	pts := m.Contour(m.Faces[f])
	var cx, cy, cz, nx, ny, nz, aire float64
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for k, a := range pts {
		b := pts[(k+1)%len(pts)]
		cx, cy, cz = cx+a.X, cy+a.Y, cz+a.Z
		nx += (a.Y - b.Y) * (a.Z + b.Z)
		ny += (a.Z - b.Z) * (a.X + b.X)
		nz += (a.X - b.X) * (a.Y + b.Y)
		aire += a.X*b.Y - b.X*a.Y
		minX, maxX = math.Min(minX, a.X), math.Max(maxX, a.X)
		minY, maxY = math.Min(minY, a.Y), math.Max(maxY, a.Y)
	}
	n := float64(len(pts))
	cx, cy, cz = cx/n, cy/n, cz/n
	debut := len(g.ech)
	if math.Abs(nz) > 1e-9 && math.Abs(aire) > 1e-12 {
		for gx := math.Floor(minX / g.pas); (gx+0.5)*g.pas <= maxX; gx++ {
			for gy := math.Floor(minY / g.pas); (gy+0.5)*g.pas <= maxY; gy++ {
				x, y := (gx+0.5)*g.pas, (gy+0.5)*g.pas
				if dansContour(pts, aire, x, y) {
					z := cz - (nx*(x-cx)+ny*(y-cy))/nz
					g.ech = append(g.ech, echantillon{x: x, y: y, z: z, face: int32(f)})
				}
			}
		}
	}
	if len(g.ech) == debut {
		g.ech = append(g.ech, echantillon{x: cx, y: cy, z: cz, face: int32(f), horsGrille: true})
	}
}

// dansContour dit si (x, y) est dans le polygone convexe `pts` d'aire signee (double) `aire`.
func dansContour(pts []hinavmesh.Point, aire, x, y float64) bool {
	signe := 1.0
	if aire < 0 {
		signe = -1
	}
	for k, a := range pts {
		b := pts[(k+1)%len(pts)]
		if signe*((b.X-a.X)*(y-a.Y)-(b.Y-a.Y)*(x-a.X)) < -toleranceContour {
			return false
		}
	}
	return true
}

// facesAdjacentes rend les paires de faces gardees qui partagent un sommet.
func facesAdjacentes(m *hinavmesh.Maillage, garde []bool) map[[2]int32]bool {
	parSommet := make([][]int32, len(m.Sommets))
	for f, face := range m.Faces {
		if !garde[f] {
			continue
		}
		for _, s := range face.Sommets {
			parSommet[s] = append(parSommet[s], int32(f))
		}
	}
	out := map[[2]int32]bool{}
	for _, fs := range parSommet {
		for i, a := range fs {
			for _, b := range fs[i+1:] {
				if a != b {
					out[paireFaces(a, b)] = true
				}
			}
		}
	}
	return out
}

func paireFaces(a, b int32) [2]int32 {
	if a > b {
		a, b = b, a
	}
	return [2]int32{a, b}
}

// relie construit la liste des voisins de chaque echantillon (regles en tete du fichier).
func (g *grillePlan) relie() {
	g.debutVoisins = make([]int32, len(g.ech)+1)
	for s, e := range g.ech {
		g.debutVoisins[s] = int32(len(g.voisins))
		gx, gy := int64(math.Floor(e.x/g.pas)), int64(math.Floor(e.y/g.pas))
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for _, c := range g.cellules[cleCellule(gx+dx, gy+dy)] {
					if int(c) != s && g.relies(e, g.ech[c]) {
						g.voisins = append(g.voisins, c)
					}
				}
			}
		}
	}
	g.debutVoisins[len(g.ech)] = int32(len(g.voisins))
}

// relies dit si deux echantillons se touchent.
func (g *grillePlan) relies(a, b echantillon) bool {
	limite := g.pas * 1.01
	if a.horsGrille || b.horsGrille {
		limite = g.pas * 1.5
	}
	dx, dy := a.x-b.x, a.y-b.y
	if dx*dx+dy*dy > limite*limite {
		return false
	}
	if a.face == b.face {
		return true
	}
	return g.adjacentes[paireFaces(a.face, b.face)] && math.Abs(a.z-b.z) <= marcheMaxEchantillons
}

// poseFermants note, pour chaque echantillon, les fermants dont l'emprise le bloque.
func (g *grillePlan) poseFermants(fermants []fermant) {
	parEch := map[int32][]int32{}
	for i, f := range fermants {
		e := f.emprise
		for gx := int64(math.Floor(e.min[0] / g.pas)); float64(gx)*g.pas <= e.max[0]; gx++ {
			for gy := int64(math.Floor(e.min[1] / g.pas)); float64(gy)*g.pas <= e.max[1]; gy++ {
				for _, s := range g.cellules[cleCellule(gx, gy)] {
					if g.bloquePar(g.ech[s], e) {
						parEch[s] = append(parEch[s], int32(i))
					}
				}
			}
		}
	}
	g.debutCouvreurs = make([]int32, len(g.ech)+1)
	for s := range g.ech {
		g.debutCouvreurs[s] = int32(len(g.couvreurs))
		g.couvreurs = append(g.couvreurs, parEch[int32(s)]...)
	}
	g.debutCouvreurs[len(g.ech)] = int32(len(g.couvreurs))
}

// bloquePar dit si l'emprise coupe le corps d'un joueur debout sur l'echantillon.
func (g *grillePlan) bloquePar(e echantillon, em emprise) bool {
	for _, h := range hauteursCorps {
		if em.contient(e.x, e.y, e.z+h) {
			return true
		}
	}
	return false
}

// bloque dit si un fermant actif bloque l'echantillon s.
func (g *grillePlan) bloque(s int32, actifs []bool) bool {
	for _, c := range g.couvreurs[g.debutCouvreurs[s]:g.debutCouvreurs[s+1]] {
		if actifs[c] {
			return true
		}
	}
	return false
}

// inonde rend les echantillons atteints depuis `graines` sans traverser un echantillon bloque
// par un fermant actif.
func (g *grillePlan) inonde(graines []int32, actifs []bool) []bool {
	atteint := make([]bool, len(g.ech))
	file := make([]int32, 0, len(graines))
	for _, s := range graines {
		if !atteint[s] {
			atteint[s] = true
			file = append(file, s)
		}
	}
	for len(file) > 0 {
		s := file[len(file)-1]
		file = file[:len(file)-1]
		for _, c := range g.voisins[g.debutVoisins[s]:g.debutVoisins[s+1]] {
			if !atteint[c] && !g.bloque(c, actifs) {
				atteint[c] = true
				file = append(file, c)
			}
		}
	}
	return atteint
}

// graine rend l'echantillon non bloque le plus proche du point (x, y, z), a moins de
// rayonApparition en plan et ecartVerticalApparition en hauteur, ou -1.
func (g *grillePlan) graine(x, y, z float64, actifs []bool) int32 {
	meilleur, distMin := int32(-1), math.Inf(1)
	k := int64(math.Ceil(rayonApparition / g.pas))
	gx, gy := int64(math.Floor(x/g.pas)), int64(math.Floor(y/g.pas))
	for dx := -k; dx <= k; dx++ {
		for dy := -k; dy <= k; dy++ {
			for _, s := range g.cellules[cleCellule(gx+dx, gy+dy)] {
				e := g.ech[s]
				h2 := (e.x-x)*(e.x-x) + (e.y-y)*(e.y-y)
				dz := e.z - z
				if h2 > rayonApparition*rayonApparition || math.Abs(dz) > ecartVerticalApparition || g.bloque(s, actifs) {
					continue
				}
				if d := h2 + dz*dz; d < distMin || (d == distMin && s < meilleur) {
					meilleur, distMin = s, d
				}
			}
		}
	}
	return meilleur
}
