package himap

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"
)

func posef32(b []byte, o int, v float32) { binary.LittleEndian.PutUint32(b[o:], math.Float32bits(v)) }

// assetBornes fabrique un asset sans octet du jeu : une boite de quantification a 20 (paires min/max
// entrelacees a +4) et, pour un rtgo, deux enregistrements `Per Mesh Data` a 200 dont les bornes
// propres (trois minima puis trois maxima, a +0x44 et +0x50) different de la boite du tag.
func assetBornes(rtgo bool) *RuntimeGeoAsset {
	tag := make([]byte, 600)
	boite := [3][2]float32{{-10, 10}, {-20, 20}, {0, 8}}
	for i, ax := range boite {
		posef32(tag, 20+bboxOffBounds+i*8, ax[0])
		posef32(tag, 20+bboxOffBounds+4+i*8, ax[1])
	}
	geo := RuntimeGeo{MeshCount: 2, PerMeshAbs: -1, BoundsAbs: 20}
	if rtgo {
		geo.PerMeshAbs = 200
		for m := 0; m < 2; m++ {
			o := 200 + m*perMeshStride
			for i := 0; i < 3; i++ {
				posef32(tag, o+meshOffBoundsMin+i*4, float32(m+1)*float32(i))
				posef32(tag, o+meshOffBoundsMax+i*4, float32(m+1)*float32(i)+1)
			}
		}
	}
	return &RuntimeGeoAsset{info: TagInfo{tag: tag}, geo: geo}
}

// TestBornesDeQuantificationDUnRtgo : la dequantification d'un rtgo se fait entre la boite du tag,
// commune a ses maillages ; les bornes propres d'un maillage sont celles de son rendu.
func TestBornesDeQuantificationDUnRtgo(t *testing.T) {
	a := assetBornes(true)
	for m := 0; m < 2; m++ {
		mn, mx, ok := a.Bounds(m)
		if !ok || mn != [3]float64{-10, -20, 0} || mx != [3]float64{10, 20, 8} {
			t.Fatalf("Bounds(%d) = %v %v %v, attendu la boite du tag", m, mn, mx, ok)
		}
	}
	mn, mx, ok := a.BornesRendu(1)
	if !ok || mn != [3]float64{0, 2, 4} || mx != [3]float64{1, 3, 5} {
		t.Fatalf("BornesRendu(1) = %v %v %v, attendu les bornes propres du maillage", mn, mx, ok)
	}
	if _, _, ok := a.Bounds(2); ok {
		t.Fatal("un maillage hors du tag n'a pas de bornes")
	}
	if _, _, ok := a.BornesRendu(-1); ok {
		t.Fatal("un maillage hors du tag n'a pas de bornes de rendu")
	}
}

// TestBornesDUnMode : un mode n'a qu'une boite, qui est a la fois celle de sa quantification et celle
// de son rendu.
func TestBornesDUnMode(t *testing.T) {
	a := assetBornes(false)
	mn, mx, ok := a.Bounds(0)
	rmn, rmx, rok := a.BornesRendu(0)
	if !ok || !rok || mn != rmn || mx != rmx || mx != [3]float64{10, 20, 8} {
		t.Fatalf("Bounds %v %v, BornesRendu %v %v", mn, mx, rmn, rmx)
	}
}

// TestBornesInvalidesRefusees : une boite inversee ou NaN ne dequantifie pas, elle ne se devine pas.
func TestBornesInvalidesRefusees(t *testing.T) {
	a := assetBornes(true)
	posef32(a.info.tag, 20+bboxOffBounds, 50) // min X au-dessus du max X
	if _, _, ok := a.Bounds(0); ok {
		t.Fatal("boite inversee acceptee")
	}
	posef32(a.info.tag, 20+bboxOffBounds, float32(math.NaN()))
	if _, _, ok := a.Bounds(0); ok {
		t.Fatal("boite NaN acceptee")
	}
	a.geo.BoundsAbs = -1
	if _, _, ok := a.Bounds(0); ok {
		t.Fatal("tag sans boite lu quand meme")
	}
}

// TestErreurTagIllisibleGardeSonTexte : le texte de l'erreur de NouvelAsset est celui d'avant la v1.5.0 ;
// la raison du premier candidat se retrouve par errors.Is.
func TestErreurTagIllisibleGardeSonTexte(t *testing.T) {
	_, err := NouvelAsset([]byte{1, 2, 3}, nil, nil, GroupeMode)
	if err == nil || err.Error() != "himap: tag mode illisible" {
		t.Fatalf("erreur = %v", err)
	}
	e := erreurTagIllisible{groupe: GroupeMode, cause: ErrSansSections}
	if !errors.Is(e, ErrSansSections) || e.Error() != "himap: tag mode illisible" {
		t.Fatalf("erreur = %v", e)
	}
}
