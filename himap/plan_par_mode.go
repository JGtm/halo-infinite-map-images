package himap

// plan_par_mode.go — LE PLAN PAR FAMILLE DE MODE : CE QUE LES FERMANTS D'UN MODE RETIRENT DU PLAN.
//
// Le plan commun (PlanDesMurs, PlanPNG) est tire du seul maillage de navigation : il ne connait
// pas les objets de la variante de carte. Or une variante ferme des passages selon le mode joue :
// une porte, une grille, une barriere ou un bloqueur de joueur porte des etiquettes
// `<mode>_include` / `<mode>_exclude`, et n'existe que dans les modes que la regle d'apparition
// lui accorde (mapvar.Object.SpawnsIn). Sur Live Fire, la porte lourde du fond n'est posee que
// hors Infection ; sur Streets, deux ruelles.
//
// LE PRINCIPE vient d'OpenSpartan Cartographer (Den, licence MIT) : le plan d'une carte montre ou
// l'on peut aller dans le mode joue, et une carte sans mode connu montre le plan commun. Son
// generateur n'est pas public ; le calcul est ecrit ici.
//
// METHODE, pour une famille F (un radical d'etiquette, ou FamilleAutresModes) :
//
//  1. Fermants : les objets de la variante que mapvar reconnait comme fermants (Object.Closer).
//     Un bloqueur d'equipe est ignore : il ne ferme que pour une equipe. Un fermant sans filtre de
//     mode existe dans tous les modes ; un fermant etiquete n'existe que dans les modes que sa
//     regle d'apparition lui accorde. Emprise : emprisesFermants ; celle d'une porte vient de son
//     modele (BoitesDesFermants), que l'appelant lit dans les fichiers du jeu.
//  2. Echantillons : les faces gardees du plan commun, en grille de pas PasPlanParMode. Un
//     echantillon est bloque par un fermant dont l'emprise coupe le corps d'un joueur debout
//     dessus (de 0,1 a 0,7 au-dessus du sol).
//  3. Deux inondations depuis les points d'apparition actifs dans F : A, bloquee par les seuls
//     fermants sans filtre ; B, bloquee en plus par les fermants etiquetes actifs dans F.
//  4. Une face gardee est retiree quand A l'atteint, que B n'en atteint aucun echantillon et
//     qu'un de ses echantillons coupes est hors de tout fermant : la face sous une porte, que la
//     porte couvre entiere, reste. Les faces retirees reliees forment une region ; ses raisons
//     sont les fermants etiquetes qui bordent la zone coupee.
//
// On ne retire que ce que les etiquettes de F coupent : un fermant sans filtre (present dans tous
// les modes) ne retire rien seul, un sol que la marche n'atteint pas depuis les apparitions (saut,
// toit) n'est jamais retire, et une zone coupee qui ne fait que l'emprise d'un fermant non plus.
//
// GARDE-FOUS. Une region de moins de AireRegionRetireeMin est ignoree et comptee. Une famille
// dont le retrait depasse PartRetraitMax du plan commun est refusee et comptee : son plan reste
// le plan commun. Une famille sans point d'apparition actif pose sur le plan garde aussi le plan
// commun.
//
// REPLIS (plan commun seul, sans erreur) : pas de maillage, pas de variante, aucun fermant
// etiquete (hors bloqueurs d'equipe). Un maillage incoherent est une erreur, comme pour
// PlanDesMurs.

import (
	"context"
	"log/slog"
	"sort"

	"github.com/JGtm/halo-infinite-files-reader/hinavmesh"
	"github.com/JGtm/halo-infinite-files-reader/mapvar"
)

// FamilleAutresModes est la famille des modes dont aucune etiquette de fermant de la carte ne
// porte le radical : sur Live Fire, tous les modes sauf Infection.
const FamilleAutresModes = "other_modes"

// Statuts d'une famille dans le bilan.
const (
	// StatutFamilleDifferente : la famille retire au moins une region ; elle figure dans
	// PlanParMode.Familles.
	StatutFamilleDifferente = "differente"
	// StatutFamilleIdentique : ses fermants ne coupent rien ; son plan est le plan commun.
	StatutFamilleIdentique = "identique"
	// StatutFamilleRefusee : son retrait depasse PartRetraitMax ; son plan reste le plan commun.
	StatutFamilleRefusee = "refusee"
	// StatutFamilleSansApparition : aucun point d'apparition actif n'est pose sur le plan.
	StatutFamilleSansApparition = "sans_apparition"
)

// Degradations du plan par mode : la carte n'a que le plan commun.
const (
	DegradationPlanParModeSansMaillage        = "plan par mode : aucun maillage de navigation, plan commun seul"
	DegradationPlanParModeSansVariante        = "plan par mode : aucune variante de carte, plan commun seul"
	DegradationPlanParModeSansFermantEtiquete = "plan par mode : aucun fermant etiquete par mode, plan commun seul"
)

const (
	// PasPlanParMode : pas par defaut, en metres monde, de la grille d'echantillons des faces.
	PasPlanParMode = 0.1
	// PartRetraitMax : part maximale du plan commun qu'une famille peut retirer. Sur les cartes
	// natives, une fermeture de mode retire au plus 7 % du plan (Streets hors Infection) ; au-dela
	// du triple, une erreur d'emprise ou de connexite est plus probable qu'une vraie fermeture.
	// Une carte Forge peut fermer une aile entiere derriere une porte (38 % sur l'une d'elles) :
	// l'appelant qui l'accepte releve OptionsPlanParMode.PartMax.
	PartRetraitMax = 0.25
	// AireRegionRetireeMin : aire minimale, en m2, d'une region retiree. En dessous, la zone est
	// un recoin contre un petit bloqueur, pas un passage ferme. Sur les cartes mesurees, aucune
	// region n'est sous ce seuil ; la plus petite fait 1,6 m2 (une niche d'une carte Forge).
	AireRegionRetireeMin = 1.0
)

// OptionsPlanParMode regle CalculePlanParMode. La valeur zero prend les defauts.
type OptionsPlanParMode struct {
	// Pas de la grille d'echantillons, en metres monde ; 0 : PasPlanParMode.
	Pas float64
	// PartMax : part maximale retiree par famille ; 0 : PartRetraitMax.
	PartMax float64
	// AireRegionMin : aire minimale d'une region retiree ; 0 : AireRegionRetireeMin.
	AireRegionMin float64
	// DimensionsDeReference : par type Forge de bloqueur, les dimensions de reference (avant,
	// gauche, haut), en metres monde, que l'echelle de l'objet multiplie. Elles sont exigees pour
	// un bloqueur « Scalable » (sans elles, il est compte dans FermantsSansEmprise et ignore) et
	// remplacent celles du nom pour un autre bloqueur.
	DimensionsDeReference map[int32][3]float64
	// BoitesDesModeles : par type Forge de porte, grille ou barriere, la boite de son modele au
	// pivot (BoitesDesFermants). Un type absent prend le cylindre de RayonFermantSansForme.
	BoitesDesModeles map[int32][2][3]float64
}

// PlanParMode est le resultat de CalculePlanParMode : ce qui differe du plan commun, par famille.
type PlanParMode struct {
	// Familles : les familles dont le plan differe du plan commun, triees par nom. Une famille
	// absente garde le plan commun.
	Familles []RetraitFamille
	Bilan    BilanPlanParMode
}

// RetraitFamille est ce qu'une famille de mode retire du plan commun.
type RetraitFamille struct {
	// Famille : le radical d'etiquette (`infection`, `firefight`...) ou FamilleAutresModes.
	Famille string
	// Regions retirees, par aire decroissante.
	Regions []RegionRetiree
	// Aire : aire au sol cumulee des regions, en m2. Part : Aire / aire du plan commun.
	Aire, Part float64
}

// RegionRetiree est un ensemble connexe de faces du plan commun qu'une famille retire.
type RegionRetiree struct {
	// Faces : indices dans Maillage.Faces, croissants (la meme indexation que la garde du plan).
	Faces []int
	// Aretes : le bord de la region, dans l'encodage de PlanMurs.Aretes (`{x1, y1, x2, y2}`, metres
	// monde) : les aretes qu'une seule face de la region porte.
	Aretes [][4]float64
	// Aire au sol, en m2 ; Centre : barycentre des faces pondere par leur aire ; Min et Max :
	// emprise XY des sommets.
	Aire     float64
	Centre   [2]float64
	Min, Max [2]float64
	// Raisons : les fermants etiquetes qui bordent la zone coupee, par indice d'objet croissant.
	Raisons []RaisonRetrait
}

// RaisonRetrait designe un fermant qui coupe une region.
type RaisonRetrait struct {
	// Objet : mapvar.Object.Index du fermant dans la variante.
	Objet  int
	TypeID int32
	// Nom anglais du type dans le jeu et Genre du fermant (table des fermants de mapvar).
	Nom   string
	Genre mapvar.CloserKind
	// Etiquettes : ses filtres de mode, `<radical>_include` puis `<radical>_exclude`.
	Etiquettes []string
	// Position du fermant, metres monde.
	Position [3]float64
}

// BilanPlanParMode compte ce que le calcul a vu et decide, pour le rapport d'une carte.
type BilanPlanParMode struct {
	// Degradation : vide, ou la raison pour laquelle la carte n'a que le plan commun.
	Degradation string
	// Pas effectif de la grille (il double quand le plan depasserait echantillonsMax) et nombre
	// d'echantillons.
	Pas          float64
	Echantillons int
	// FacesGardees et AirePlanCommun : le plan commun dont les retraits sont tires.
	FacesGardees   int
	AirePlanCommun float64
	// Fermants : objets que mapvar reconnait comme fermants, hors bloqueurs d'equipe ;
	// FermantsEtiquetes : ceux d'entre eux qui portent un filtre de mode ; FermantsEquipe :
	// bloqueurs d'equipe ignores ; FermantsSansEmprise : fermants ignores faute de dimensions ;
	// FermantsSansModele : portes, grilles et barrieres posees en cylindre faute de boite.
	Fermants, FermantsEtiquetes, FermantsEquipe, FermantsSansEmprise, FermantsSansModele int
	// Apparitions : points d'apparition de joueur de la variante ; ApparitionsHorsPlan : ceux
	// qu'aucun echantillon du plan ne porte (a plus de rayonApparition en plan ou
	// ecartVerticalApparition en hauteur).
	Apparitions, ApparitionsHorsPlan int
	// Familles : une ligne par famille evaluee, triee par nom.
	Familles []BilanFamilleMode
	// Comptes par statut.
	FamillesDifferentes, FamillesIdentiques, FamillesRefusees, FamillesSansApparition int
}

// BilanFamilleMode est la ligne d'une famille dans le bilan.
type BilanFamilleMode struct {
	Famille string
	// Statut : StatutFamilleDifferente, Identique, Refusee ou SansApparition.
	Statut string
	// FermantsActifs : fermants etiquetes qui existent dans la famille ; Apparitions : points
	// d'apparition actifs poses sur le plan.
	FermantsActifs, Apparitions int
	// AireCoupee : aire des echantillons que les fermants de la famille coupent des apparitions,
	// hors emprise des fermants (y compris les faces gardees en partie et les petites regions).
	AireCoupee float64
	// AireRetiree et Part : ce que les regions retenues retirent (ou retireraient, pour une
	// famille refusee).
	AireRetiree, Part float64
	// Regions retenues et RegionsIgnorees (moins de AireRegionMin).
	Regions, RegionsIgnorees int
}

// FamilleDuRadical rend la famille qui s'applique a un mode de radical d'etiquette `radical`
// (`infection`, `slayer`...) : le radical lui-meme quand une etiquette de fermant de la carte le
// porte, FamilleAutresModes sinon.
func (p PlanParMode) FamilleDuRadical(radical string) string {
	for _, b := range p.Bilan.Familles {
		if b.Famille == radical && radical != FamilleAutresModes {
			return radical
		}
	}
	return FamilleAutresModes
}

// RetraitDuRadical rend le retrait qui s'applique a un mode de radical `radical`, ou false quand
// ce mode garde le plan commun.
func (p PlanParMode) RetraitDuRadical(radical string) (RetraitFamille, bool) {
	f := p.FamilleDuRadical(radical)
	for _, r := range p.Familles {
		if r.Famille == f {
			return r, true
		}
	}
	return RetraitFamille{}, false
}

// Garde rend la garde du plan de la famille : celle du plan commun (`garde`, nil : toutes les
// faces de `m`) moins les faces des regions retirees. PlanDesMurs et PlanPNG la prennent telle
// quelle. Le resultat est une copie.
func (f RetraitFamille) Garde(m *hinavmesh.Maillage, garde []bool) []bool {
	if m == nil {
		return nil
	}
	out := make([]bool, len(m.Faces))
	for i := range out {
		out[i] = garde == nil || (i < len(garde) && garde[i])
	}
	for _, r := range f.Regions {
		for _, i := range r.Faces {
			if i >= 0 && i < len(out) {
				out[i] = false
			}
		}
	}
	return out
}

// CalculePlanParMode calcule, pour chaque famille de mode de la variante `v`, les regions du plan
// commun (les faces `garde` de `m`, nil : toutes) que ses fermants retirent ; methode et replis en
// tete du fichier. Le resultat est deterministe.
func CalculePlanParMode(ctx context.Context, m *hinavmesh.Maillage, garde []bool, v *mapvar.Variant,
	opts OptionsPlanParMode) (PlanParMode, error) {
	opts = opts.resolues()
	var p PlanParMode
	switch {
	case m == nil || len(m.Faces) == 0:
		p.Bilan.Degradation = DegradationPlanParModeSansMaillage
		return p, nil
	case v == nil:
		p.Bilan.Degradation = DegradationPlanParModeSansVariante
		return p, nil
	}
	if err := verifieIndicesDeSommets(m); err != nil {
		return p, err
	}
	fs := fermantsDeLaVariante(v, opts)
	p.Bilan.Fermants, p.Bilan.FermantsEtiquetes = len(fs.liste), fs.etiquetes
	p.Bilan.FermantsEquipe, p.Bilan.FermantsSansEmprise = fs.equipe, fs.sansEmprise
	p.Bilan.FermantsSansModele = fs.sansModele
	apparitions := apparitionsDeLaVariante(v)
	p.Bilan.Apparitions = len(apparitions)
	if fs.etiquetes == 0 {
		p.Bilan.Degradation = DegradationPlanParModeSansFermantEtiquete
		return p, nil
	}
	g := nouvelleGrille(m, garde, opts.Pas, fs.liste)
	p.Bilan.Pas, p.Bilan.Echantillons = g.pas, len(g.ech)
	p.Bilan.FacesGardees, p.Bilan.AirePlanCommun = g.facesGardees, g.aireGardee
	horsPlan := map[int]bool{}
	for _, famille := range fs.familles() {
		retrait, bilan := g.retraitDeFamille(m, famille, fs, apparitions, opts, horsPlan)
		p.Bilan.Familles = append(p.Bilan.Familles, bilan)
		p.Bilan.compte(bilan.Statut)
		if bilan.Statut == StatutFamilleDifferente {
			p.Familles = append(p.Familles, retrait)
		}
		if bilan.Statut == StatutFamilleRefusee {
			slog.WarnContext(ctx, "plan par mode : retrait refuse", "famille", famille,
				"part", bilan.Part, "part_max", opts.PartMax)
		}
	}
	p.Bilan.ApparitionsHorsPlan = len(horsPlan)
	return p, nil
}

// resolues remplace les zeros des options par les defauts.
func (o OptionsPlanParMode) resolues() OptionsPlanParMode {
	if o.Pas <= 0 {
		o.Pas = PasPlanParMode
	}
	if o.PartMax <= 0 {
		o.PartMax = PartRetraitMax
	}
	if o.AireRegionMin <= 0 {
		o.AireRegionMin = AireRegionRetireeMin
	}
	return o
}

// compte ajoute une famille de statut `statut` aux comptes du bilan.
func (b *BilanPlanParMode) compte(statut string) {
	switch statut {
	case StatutFamilleDifferente:
		b.FamillesDifferentes++
	case StatutFamilleIdentique:
		b.FamillesIdentiques++
	case StatutFamilleRefusee:
		b.FamillesRefusees++
	case StatutFamilleSansApparition:
		b.FamillesSansApparition++
	}
}

// apparitionsDeLaVariante rend les points d'apparition de joueur de la variante.
func apparitionsDeLaVariante(v *mapvar.Variant) []mapvar.Object {
	var out []mapvar.Object
	for _, o := range v.Objects {
		if o.Type() == mapvar.ObjectTypeSpawnPoint {
			out = append(out, o)
		}
	}
	return out
}

// triRegions range les regions par aire decroissante, puis par plus petite face.
func triRegions(rs []RegionRetiree) {
	sort.SliceStable(rs, func(i, j int) bool {
		if rs[i].Aire != rs[j].Aire {
			return rs[i].Aire > rs[j].Aire
		}
		return rs[i].Faces[0] < rs[j].Faces[0]
	})
}
