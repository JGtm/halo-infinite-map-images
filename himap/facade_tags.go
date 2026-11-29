// Package himap — facade_tags.go : la lecture d'un tag du jeu, ouverte aux lecteurs qui vivent hors
// du paquet.
//
// Le lecteur de tags (TagInfo et ses methodes) est celui dont la brique se sert pour lire les
// cartes ; un consommateur qui lit d'autres groupes de tags (materiaux, animations, armes, ...) s'y
// appuie au lieu de le recopier. Les champs de TagInfo restent prives : ces accesseurs en donnent
// une lecture seule. Les nombres de disposition du format (tailles d'enregistrement, decalages de
// champs) ne sont pas exportes : ils sont des constats sur le jeu, a poser chez qui les lit.

package himap

// Octets rend les octets du tag decompresse que cet en-tete decrit (lecture seule : ne pas les
// modifier).
func (ti TagInfo) Octets() []byte { return ti.tag }

// TailleEntete rend la taille de la section d'en-tete du tag.
func (ti TagInfo) TailleEntete() int { return ti.headerSize }

// NbBlocs rend le nombre de data-blocks du tag : les indices valides de BlockAbs vont de 0 a
// NbBlocs()-1.
func (ti TagInfo) NbBlocs() int { return ti.dataBlocks }

// NbStructs rend le nombre d'entrees de la table des structs.
func (ti TagInfo) NbStructs() int { return ti.structs }

// NbDeps rend le nombre d'entrees de la table des dependances.
func (ti TagInfo) NbDeps() int { return ti.deps }

// NbRefsDonnees rend le nombre d'entrees de la table des references de donnees, qui suit la table
// des structs.
func (ti TagInfo) NbRefsDonnees() int { return ti.dataRefs }

// PosTableBlocs rend la position, dans les octets du tag, de la table des data-blocks.
func (ti TagInfo) PosTableBlocs() int { return ti.blockTab }

// PosTableStructs rend la position, dans les octets du tag, de la table des structs.
func (ti TagInfo) PosTableStructs() int { return ti.structTab }

// EstBlocRessource dit si le data-block `idx` vit dans la section des donnees de ressource
// (BlockAbsSection tient compte de cette section).
func (ti TagInfo) EstBlocRessource(idx int) bool {
	return idx >= 0 && idx < ti.dataBlocks && u16(ti.tag, ti.blockTab+idx*blockEntrySize+6) == sectionRessource
}

// Tag rend l'en-tete lu du tag du maillage (lecture seule).
func (a *RuntimeGeoAsset) Tag() TagInfo { return a.info }

// Geo rend ce que la lecture de la racine du tag a retenu.
func (a *RuntimeGeoAsset) Geo() RuntimeGeo { return a.geo }

// VertexDescs rend la table des descripteurs de tampons de sommets (les index d'un LodEntry
// s'y rapportent). La tranche est celle de l'asset : y ecrire un descripteur change l'asset.
func (a *RuntimeGeoAsset) VertexDescs() []BufferDesc { return a.vertexDescs }

// IndexDescs rend la table des descripteurs de tampons d'indices (meme remarque que VertexDescs).
func (a *RuntimeGeoAsset) IndexDescs() []BufferDesc { return a.indexDescs }

// DescripteurTampon rend le descripteur du tampon de sommets que le LOD `l` range a l'emplacement
// `emplacement` (0 : positions, 1 a 3 : coordonnees de texture, 5 : normales, 7 et 8 : index et
// poids de peau). false quand l'emplacement est vide ou designe hors de la table.
func (a *RuntimeGeoAsset) DescripteurTampon(l LodEntry, emplacement int) (BufferDesc, bool) {
	o := l.abs + lodOffVertexBuffer + 2*emplacement
	if emplacement < 0 || l.abs < 0 || o+2 > len(a.info.tag) {
		return BufferDesc{}, false
	}
	k := int(int16(u16(a.info.tag, o)))
	if k < 0 || k >= len(a.vertexDescs) {
		return BufferDesc{}, false
	}
	return a.vertexDescs[k], true
}

// Remplace pose le blob de ressources et la table des descripteurs de sommets d'un asset dont les
// tampons ne vivent pas dans les ressources du tag (un tag dont les donnees sont rangees ailleurs).
// A appeler une fois, avant tout usage de l'asset.
func (a *RuntimeGeoAsset) Remplace(blob []byte, vertexDescs []BufferDesc) {
	a.blob, a.vertexDescs = blob, vertexDescs
}

// OctetsSection rend l'enregistrement du bloc `Sections` du maillage `meshIndex` (60
// octets), ou nil quand le maillage ou le bloc est hors des octets du tag.
func (a *RuntimeGeoAsset) OctetsSection(meshIndex int) []byte {
	if meshIndex < 0 || meshIndex >= a.geo.MeshCount {
		return nil
	}
	abs, _ := a.info.BlockAbs(a.geo.SectionsTarget)
	o := abs + meshIndex*sectionStride
	if abs < 0 || o+sectionStride > len(a.info.tag) {
		return nil
	}
	return a.info.tag[o : o+sectionStride]
}
