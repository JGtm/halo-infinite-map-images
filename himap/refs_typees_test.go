package himap

import (
	"encoding/binary"
	"slices"
	"testing"

	"github.com/JGtm/halo-infinite-files-reader/himodule"
)

// indexDeTest fabrique un index sans module : les GlobalID du dictionnaire se resolvent vers leur groupe.
func indexDeTest(groupes map[uint32]string) *ModuleIndex {
	idx := &ModuleIndex{chemins: []string{"test"}, parID: map[uint32]refEntree{}}
	for id, g := range groupes {
		idx.parID[id] = refEntree{fichier: himodule.File{GlobalID: id, Group: g}}
	}
	return idx
}

// TestRefsTypeesExigentLeFourCC : une valeur qui tombe sur le GlobalID d'un tag connu n'est une
// reference que si le fourCC du groupe, ecrit a l'envers, suit a refOffGroupe ; RefsInline, lui,
// la prend pour une reference.
func TestRefsTypeesExigentLeFourCC(t *testing.T) {
	const entier, vraie = 0x79, 0x4833
	idx := indexDeTest(map[uint32]string{entier: "scen", vraie: "scen"})

	tag := make([]byte, 64)
	// Un entier de propriete : 0x79, suivi de zeros, sans fourCC.
	binary.LittleEndian.PutUint32(tag[0:], entier)
	// Une vraie reference : le GlobalID, puis a +0xc le fourCC « scen » ecrit a l'envers.
	binary.LittleEndian.PutUint32(tag[16:], vraie)
	copy(tag[16+refOffGroupe:], "necs")

	if got := RefsTypeesDuGroupe(tag, idx, "scen"); !slices.Equal(got, []uint32{vraie}) {
		t.Fatalf("RefsTypeesDuGroupe = %#x, attendu la seule vraie reference", got)
	}
	balayage := RefsInlineDuGroupe(tag, idx, "scen")
	if !slices.Equal(balayage, []uint32{entier, vraie}) {
		t.Fatalf("RefsInlineDuGroupe = %#x, attendu les deux valeurs (le balayage ne distingue pas)", balayage)
	}
	if got := RefsTypeesDuGroupe(tag, idx, "mode"); got != nil {
		t.Fatalf("un autre groupe ne retient rien : %#x", got)
	}
}

// TestRefsTypeesSansDoublonDansLOrdre : l'ordre du tag, un GlobalID une seule fois.
func TestRefsTypeesSansDoublonDansLOrdre(t *testing.T) {
	idx := indexDeTest(map[uint32]string{1: "rtgo", 2: "rtgo"})
	tag := make([]byte, 96)
	for i, id := range []uint32{2, 1, 2} {
		o := i * 32
		binary.LittleEndian.PutUint32(tag[o:], id)
		copy(tag[o+refOffGroupe:], "ogtr")
	}
	if got := RefsTypeesDuGroupe(tag, idx, "rtgo"); !slices.Equal(got, []uint32{2, 1}) {
		t.Fatalf("%#x", got)
	}
}
