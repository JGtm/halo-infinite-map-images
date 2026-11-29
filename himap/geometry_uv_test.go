package himap

import (
	"encoding/binary"
	"testing"
)

// TestCoordonneesDeTexture : deux u16 normalises par sommet, dequantifies entre les bornes U/V du
// premier enregistrement de boites.
func TestCoordonneesDeTexture(t *testing.T) {
	a := assetBornes(true)
	// Bornes du jeu 0 : u dans [1, 3], v dans [-1, 1].
	for i, v := range []float32{1, 3, -1, 1} {
		posef32(a.info.tag, 20+bboxOffUVBornes+4*i, v)
	}
	const abs = 400 // enregistrement du LOD
	l := LodEntry{abs: abs}
	binary.LittleEndian.PutUint16(a.info.tag[abs+lodOffUV0:], 0) // le jeu 0 vit au descripteur 0
	binary.LittleEndian.PutUint16(a.info.tag[abs+lodOffUV0+2:], 0xFFFF)
	a.blob = make([]byte, 8)
	binary.LittleEndian.PutUint16(a.blob[0:], 0)
	binary.LittleEndian.PutUint16(a.blob[2:], 65535)
	binary.LittleEndian.PutUint16(a.blob[4:], 65535)
	binary.LittleEndian.PutUint16(a.blob[6:], 0)
	a.vertexDescs = []BufferDesc{{Usage: vertexFormatUV, Stride: vertexStrideUV, Count: 2, Offset: 0, Size: 8}}

	uv := a.LitUV(l, 0, 2)
	if len(uv) != 2 || uv[0] != [2]float32{1, 1} || uv[1] != [2]float32{3, -1} {
		t.Fatalf("UV = %v", uv)
	}
	if a.LitUV(l, 0, 3) != nil {
		t.Fatal("un nombre de sommets different des positions doit se lire vide")
	}
	if a.LitUV(l, 1, 2) != nil {
		t.Fatal("le jeu 1 designe un descripteur hors de la table : il doit se lire vide")
	}
	if tous := a.LitUVs(l, 2); tous[0] == nil || tous[1] != nil {
		t.Fatalf("LitUVs = %v", tous)
	}

	// Le meme emplacement, lu par l'acces aux tampons du LOD : le jeu j vit a l'emplacement j+1.
	if d, ok := a.DescripteurTampon(l, 1); !ok || d != a.vertexDescs[0] {
		t.Fatalf("DescripteurTampon(1) = %v %v", d, ok)
	}
	if _, ok := a.DescripteurTampon(l, 2); ok {
		t.Fatal("un emplacement qui designe hors de la table ne doit pas se lire")
	}
}
