// Package himap — bitmap_couches.go : une COUCHE d'un tableau de textures (`bitm` a profondeur).
//
// Disposition lue sur le tableau des emblemes d'equipe (932de821, 8 couches 512 x 512 BC7, pixels
// en ligne) : les niveaux de mip sont ranges NIVEAU PAR NIVEAU, toutes les couches d'un niveau
// a la suite ; la couche k du plus grand niveau commence donc a k fois sa taille. Seuls les
// formats compresses par blocs (taille calculable) et les pixels en ligne sont lus.
package himap

import (
	"fmt"

	"github.com/JGtm/halo-infinite-map-images/bitmapdecode"
)

// enteteDe lit l'en-tete du bitmap `id` et ses octets bruts.
func enteteDe(idx *ModuleIndex, id uint32) (EnteteBitmap, []byte, error) {
	m, f, ok := idx.Entree(id)
	if !ok || f.Group != GroupeBitmap {
		return EnteteBitmap{}, nil, fmt.Errorf("himap: bitmap %#x absent des modules indexes", id)
	}
	brut, err := m.Extract(f)
	if err != nil {
		return EnteteBitmap{}, nil, err
	}
	tag := brut
	if n := f.HeaderSize + f.TagDataSize; n > 0 && n <= len(brut) {
		tag = brut[:n]
	}
	e, err := LitEnteteBitmap(tag)
	if err != nil {
		return EnteteBitmap{}, nil, err
	}
	if f.ActualResourceSize <= 0 {
		return e, nil, nil
	}
	return e, f.Donnees(brut), nil
}

// ProfondeurBitmap rend le nombre de couches et le format (enumeration du moteur) du bitmap `id`.
func ProfondeurBitmap(idx *ModuleIndex, id uint32) (prof, format int, ok bool) {
	e, _, err := enteteDe(idx, id)
	if err != nil {
		return 0, 0, false
	}
	return e.Prof, e.Format, true
}

// LitCoucheBitmap decode la couche `couche` du premier bitmap d'un tableau de textures, a son plus
// grand niveau, reduite sous la cote.
func LitCoucheBitmap(idx *ModuleIndex, id uint32, couche, cote int) (Texture, error) {
	e, donnees, err := enteteDe(idx, id)
	if err != nil {
		return Texture{}, err
	}
	if couche < 0 || couche >= e.Prof {
		return Texture{}, fmt.Errorf("himap: bitmap %#x : couche %d hors des %d couches", id, couche, e.Prof)
	}
	fm, ok := bitmapdecode.Lookup(e.Format)
	if !ok || !fm.Compressed() {
		return Texture{}, fmt.Errorf("%w : %d", ErrFormatBitmap, e.Format)
	}
	if donnees == nil {
		return Texture{}, fmt.Errorf("himap: bitmap %#x : pixels hors du tag, non lus", id)
	}
	taille := fm.LevelSize(e.Larg, e.Haut)
	debut := couche * taille
	if debut+taille > len(donnees) {
		return Texture{}, fmt.Errorf("himap: bitmap %#x : couche %d hors des donnees", id, couche)
	}
	return decodeNiveau(donnees[debut:debut+taille], e.Larg, e.Haut, fm, bitmapdecode.Tight, cote)
}
