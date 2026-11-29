package himap

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

// packeNormale empaquette (x, y, z) de [-1, 1] comme l'emplacement 5 du jeu, avec le champ de 2 bits.
func packeNormale(x, y, z float64, haut uint32) uint32 {
	q := func(v float64) uint32 { return uint32(math.Round((v + 1) / 2 * normale10BitsMax)) }
	return q(x) | q(y)<<10 | q(z)<<20 | haut<<30
}

func presDe(t *testing.T, got [3]float32, want [3]float64, tol float64) {
	t.Helper()
	for k := 0; k < 3; k++ {
		if math.Abs(float64(got[k])-want[k]) > tol {
			t.Fatalf("obtenu %v, attendu %v (tolerance %g)", got, want, tol)
		}
	}
}

func TestDecodeNormaleNormaliseLaDirection(t *testing.T) {
	// Les vecteurs stockes sont des directions de longueur quelconque : celles du Spartan vont de 0 a 1,5.
	for _, c := range []struct {
		raw  [3]float64
		haut uint32
		want [3]float64
	}{
		{[3]float64{0, 0, 1}, 1, [3]float64{0, 0, 1}},
		{[3]float64{0, 0, -0.37}, 3, [3]float64{0, 0, -1}},
		{[3]float64{0.818, -0.916, -0.638}, 1, [3]float64{0.591, -0.662, -0.461}},
		{[3]float64{-0.367, 0.003, 0.052}, 1, [3]float64{-0.990, 0.008, 0.140}},
	} {
		n := decodeNormale(packeNormale(c.raw[0], c.raw[1], c.raw[2], c.haut))
		presDe(t, n, c.want, 0.01)
		if l := math.Sqrt(float64(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])); math.Abs(l-1) > 1e-5 {
			t.Fatalf("%v : longueur %g", n, l)
		}
	}
	// Le champ le plus proche de zero vaut +-1/1023, jamais 0 : le plus petit vecteur a encore une direction.
	n := decodeNormale(packeNormale(0, 0, 0, 1))
	if l := float64(n[0]*n[0] + n[1]*n[1] + n[2]*n[2]); math.IsNaN(l) || math.Abs(l-1) > 1e-5 {
		t.Fatalf("champ nul : %v", n)
	}
}

func TestNormalesDuTampon(t *testing.T) {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, []uint32{packeNormale(1, 0, 0, 1), packeNormale(0, -0.5, 0, 3)})
	got := normalesDuTampon(b.Bytes(), 2)
	if len(got) != 2 {
		t.Fatalf("%d normales", len(got))
	}
	// Un champ nul se lit +-1/1023 : on s'ecarte d'autant sur la longueur du vecteur.
	presDe(t, got[0], [3]float64{1, 0, 0}, 3e-3)
	presDe(t, got[1], [3]float64{0, -1, 0}, 3e-3)
	if normalesDuTampon(b.Bytes(), 3) != nil {
		t.Fatal("un tampon plus court que ses sommets ne doit lire aucune normale")
	}
}
