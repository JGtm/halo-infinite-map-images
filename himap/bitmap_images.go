// Package himap — bitmap_images.go : toutes les images d'un tag `bitm` a plusieurs images, cote a
// cote dans une seule bande.
//
// Un tag dont le bloc `bitmaps` porte plusieurs enregistrements (40 o chacun) garde une ressource
// par image, chacune avec ses propres niveaux de mip (LitBitmap ne lit que la premiere). Les
// compteurs de munitions du BR75, du Bandit et du Commando lient un tel bitmap : les dix chiffres
// 0 a 9, un par image, qu'un indice de trame choisit.
package himap

import (
	"fmt"
	"image"
	"image/draw"

	"github.com/JGtm/halo-infinite-files-reader/himodule"
	"github.com/JGtm/halo-infinite-map-images/bitmapdecode"
)

// LitBitmapImages decode toutes les images du tag `bitm` `id`, chacune au plus grand niveau de mip
// dont le plus grand cote ne depasse pas `cote`, de gauche a droite dans une bande ; n est le nombre
// d'images. Un tag a image unique se lit comme LitBitmap (n vaut 1) ; un tag a plusieurs images dont
// toutes ne se lisent pas a la taille de la premiere aussi.
func LitBitmapImages(idx *ModuleIndex, id uint32, cote int) (t Texture, n int, err error) {
	m, f, ok := idx.Entree(id)
	if !ok || f.Group != GroupeBitmap {
		return Texture{}, 0, fmt.Errorf("himap: bitmap %#x absent des modules indexes", id)
	}
	brut, err := m.Extract(f)
	if err != nil {
		return Texture{}, 0, err
	}
	tag := brut
	if k := f.HeaderSize + f.TagDataSize; k > 0 && k <= len(brut) {
		tag = brut[:k]
	}
	e, err := LitEnteteBitmap(tag)
	if err != nil {
		return Texture{}, 0, err
	}
	seule := func() (Texture, int, error) {
		t, err := LitBitmap(idx, id, cote)
		return t, 1, err
	}
	fm, ok := bitmapdecode.Lookup(e.Format)
	if !ok || e.Nombre < 2 || f.ActualResourceSize > 0 {
		return seule()
	}
	ressources, err := m.Ressources(f)
	if err != nil || len(ressources) < e.Nombre {
		return seule()
	}
	images, mono, ok := lisImages(m, ressources, e, fm, cote)
	if !ok {
		return seule()
	}
	return Texture{Image: bandeDImages(images), Monocanal: mono}, len(images), nil
}

// lisImages decode chacune des images d'un bitmap a plusieurs images, au plus grand niveau de mip
// qui tient sous `cote`. false quand une image ne se lit pas ou quand elles n'ont pas toutes la
// taille de la premiere.
func lisImages(m *himodule.Module, ressources []himodule.File, e EnteteBitmap, fm bitmapdecode.Format, cote int) (images []*image.NRGBA, mono, ok bool) {
	images = make([]*image.NRGBA, 0, e.Nombre)
	for i := range e.Nombre {
		niveaux, err := m.Ressources(ressources[i])
		if err != nil || len(niveaux) == 0 {
			niveaux = []himodule.File{ressources[i]}
		}
		im, err := lisNiveaux(m, niveaux, e, fm, cote)
		if err != nil || (i > 0 && im.Image.Rect.Size() != images[0].Rect.Size()) {
			return nil, false, false
		}
		images = append(images, im.Image)
		mono = im.Monocanal
	}
	return images, mono, true
}

// bandeDImages juxtapose des images de meme taille, de gauche a droite.
func bandeDImages(images []*image.NRGBA) *image.NRGBA {
	l, h := images[0].Rect.Dx(), images[0].Rect.Dy()
	bande := image.NewNRGBA(image.Rect(0, 0, l*len(images), h))
	for i, im := range images {
		draw.Draw(bande, image.Rect(i*l, 0, (i+1)*l, h), im, im.Rect.Min, draw.Src)
	}
	return bande
}
