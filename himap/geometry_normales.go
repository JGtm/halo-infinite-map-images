// Package himap — geometry_normales.go : les normales de sommets du jeu pour un LOD.
//
// Les 19 index de tampons d'un LOD sont un par usage (geometry_uv.go) : positions a l'emplacement
// 0, les trois jeux de coordonnees de texture aux emplacements 1 a 3, la NORMALE a l'emplacement 5,
// les index et les poids de peau aux emplacements 7 et 8. L'emplacement 5 porte un mot de 32 bits
// par sommet (format 15, pas de 4) :
//
//	bits  0-9   x   non signe, lu v / 1023 * 2 - 1
//	bits 10-19  y   idem
//	bits 20-29  z   idem
//	bits 30-31  un champ de 2 bits (1 et 3 seulement sur les sections du Spartan), non lu
//
// Les trois champs portent la DIRECTION de la normale, pas un vecteur unitaire : leur longueur va
// de 0 a 1,5 sans rapport avec l'accord de la direction avec la surface, donc la lecture la
// normalise. Mesure sur le `mode` du Spartan (3db5318c : ses 1 218 sections portent toutes
// l'emplacement 5 au format 15 ; 2,46 M de sommets), contre la normale des triangles de chaque
// sommet pondérée par l'aire : produit scalaire moyen 0,86, 73 % des sommets a moins de 30 degres
// (ceux-la a 0,98 en moyenne), exact sur les panneaux plats ; le reste se courbe pareillement des
// deux cotes du corps (un sommet et son miroir dévient de la même façon), signe de normales
// dessinees a la main plutot que d'une mauvaise lecture. Les champs bruts lus en 10 bits signes ou
// en octaedre ne s'accordent avec rien (produit scalaire moyen sous 0,55).
//
// L'emplacement 6 (format 19, pas de 4, octet de poids fort toujours 0x80) n'est pas lu.
//
// Un maillage ne lit ses normales que sur demande (MeshAvecNormales) : Mesh reste ce qu'il etait.
package himap

import (
	"encoding/binary"
	"math"
)

// Grammaire du tampon de normales d'un LOD.
const (
	emplacementNormales  = 5
	formatNormales101010 = 15
	pasNormales          = 4
	normale10BitsMax     = 1023
)

// normales lit les normales du LOD `l` pour ses `nVerts` sommets ; nil quand l'emplacement est
// vide, d'un autre format, d'un autre pas ou d'un autre nombre de sommets, ou hors du blob.
func (a *RuntimeGeoAsset) normales(l LodEntry, nVerts int) [][3]float32 {
	k := int(int16(binary.LittleEndian.Uint16(a.info.tag[l.abs+lodOffVertexBuffer+2*emplacementNormales:])))
	if k < 0 || k >= len(a.vertexDescs) {
		return nil
	}
	d := a.vertexDescs[k]
	if d.Usage != formatNormales101010 || d.Stride != pasNormales || d.Count != nVerts || d.Offset < 0 || d.Offset+d.Size > len(a.blob) {
		return nil
	}
	return normalesDuTampon(a.blob[d.Offset:d.Offset+d.Size], nVerts)
}

// normalesDuTampon decode `n` normales empaquetees (decodeNormale) ; nil quand `b` est trop court.
func normalesDuTampon(b []byte, n int) [][3]float32 {
	if len(b) < n*pasNormales {
		return nil
	}
	out := make([][3]float32, n)
	for i := range out {
		out[i] = decodeNormale(binary.LittleEndian.Uint32(b[i*pasNormales:]))
	}
	return out
}

// decodeNormale lit une normale empaquetee comme un vecteur unitaire, dans les axes du modele.
// Chaque champ vaut (2v - 1023) / 1023, un multiple impair de 1/1023 : le vecteur n'est jamais nul.
func decodeNormale(p uint32) [3]float32 {
	var v [3]float64
	l := 0.0
	for c := range v {
		v[c] = float64(p>>(10*c)&normale10BitsMax)/normale10BitsMax*2 - 1
		l += v[c] * v[c]
	}
	l = math.Sqrt(l)
	return [3]float32{float32(v[0] / l), float32(v[1] / l), float32(v[2] / l)}
}

// MeshAvecNormales est Mesh avec les normales du LOD (Mesh.Normales, nil quand le LOD n'en porte
// aucune lisible).
func (a *RuntimeGeoAsset) MeshAvecNormales(meshIndex int) *Mesh {
	m := a.Mesh(meshIndex)
	if m == nil {
		return nil
	}
	if l, ok := a.ChooseLOD(meshIndex); ok {
		m.Normales = a.normales(l, len(m.Vertices))
	}
	return m
}
