// Package bitmapdecode decode un niveau de mip d'un bitmap Halo Infinite (`bitm`) en image 8 bits.
// C'est le chemin de decodage unique des lecteurs de bitmaps de himap (LitBitmap et ceux qui
// s'appuient sur ses niveaux), et il porte une seule fois la table des formats du moteur. Il ne
// depend que de bcn et de la bibliotheque standard.
//
// FORMATS. L'enumeration des formats du moteur (Ekur `BitmapFormat` ; les noms sont ceux de
// Z-15/Halo-Infinite-Tag-Editor `Tag_Structures/bitm.xml`) renvoie a un decodeur : les formats
// par blocs BCn et les formats 8 bits passent par github.com/woozymasta/bcn, BC6H par l'API
// demi-flottant de bcn (DecodeBC6H), et les formats 16 bits, 32 bits et flottants empaquetes sont
// lus ici d'apres leur disposition de bits DXGI (float.go, raw.go). Tout decodage rend une
// *image.NRGBA, le type que prennent les consommateurs.
//
// HDR. BC6H et les formats flottants contiennent des valeurs en lumiere lineaire qui peuvent
// depasser 1. Pour les consommateurs 8 bits, elles sont compressees par l'operateur de Reinhard
// etendu (Reinhard et al. 2002, "Photographic Tone Reproduction for Digital Images", eq. 4),
// applique par canal avec la plus grande valeur RGB de l'image comme point blanc (au moins 1, de
// sorte qu'une image comprise dans [0, 1] passe inchangee), puis encodees avec la fonction de
// transfert sRGB (IEC 61966-2-1). Les valeurs negatives et NaN valent 0. L'alpha (rgba16f,
// rgba32f) est borne a [0, 1], jamais compresse.
//
// UN CANAL. Un format mono (a8, r8, bc4, r16_unorm_rrr0) voit son canal copie dans R, G et B avec
// un alpha de 255 : la convention sur laquelle s'appuient les consommateurs (`Monocanal` de
// himap).
//
// PAS DE LIGNE. Un niveau stocke dans une entree de ressource a chaque ligne (de pixels, ou de
// blocs 4x4) completee jusqu'a un multiple de 256 octets, l'alignement de pas des donnees de
// texture D3D12 ; les pixels en ligne (apres les donnees du tag) sont compacts. Mesure sur toute
// l'installation (2026-11-21) : parmi les bitmaps en ressource dont la ligne compacte n'est pas un
// multiple de 256 octets, le niveau du haut a exactement la taille avec pas sur les 97 bitmaps a
// image unique (70 2D, 5 tableaux, 6 dans une entree conteneur, 16 premieres images d'un bitmap a
// plusieurs enregistrements) et la taille compacte sur aucun ; parmi ceux en ligne dont la chaine
// de mips differe entre les deux dispositions, 9602 ont la chaine compacte et 2 la chaine avec pas.
//
// ERREURS. DecodeImage de bcn repartit une grande image entre des goroutines de travail et perd
// leurs erreurs (bcn v0.7.0, decode_pool.go : `_ = decodeBlockRange(...)`), si bien qu'un format
// que son decodeur par blocs refuse (BC6H) revenait en image vide avec une erreur nil. Decode ne
// confie a bcn que les formats de bcnSafe, que son decodeur par blocs ne refuse jamais
// (TestBCnSafeNeverRefused) ; tout autre format est decode ailleurs, et un tampon trop court est
// une erreur avant qu'aucun decodeur ne s'execute.
package bitmapdecode

import (
	"errors"
	"fmt"
	"image"

	"github.com/woozymasta/bcn"
)

// Erreurs de Decode.
var (
	// ErrShortData : le tampon contient moins d'octets que n'en demande le niveau.
	ErrShortData = errors.New("bitmapdecode: moins d'octets que n'en demande le niveau")
	// ErrDimensions : une largeur ou une hauteur qui n'est pas positive.
	ErrDimensions = errors.New("bitmapdecode: dimensions invalides")
	// ErrUnsafeBCn : un format bcn hors de bcnSafe allait atteindre bcn.DecodeImage.
	ErrUnsafeBCn = errors.New("bitmapdecode: format bcn dont bcn peut perdre les erreurs")
)

// pitchAlign est l'alignement des lignes d'un niveau stocke dans une entree de ressource, en octets.
const pitchAlign = 256

// Layout est la facon dont les lignes d'un niveau sont rangees dans son tampon.
type Layout uint8

const (
	// Tight : les lignes se suivent sans espace (pixels en ligne).
	Tight Layout = iota
	// Pitched : les lignes sont completees jusqu'a un multiple de 256 octets (entrees de ressource).
	Pitched
)

// kind choisit le decodeur d'un format.
type kind uint8

const (
	viaBCn  kind = iota // bcn.DecodeImage
	viaBC6H             // bcn.DecodeBC6H, puis compression de la dynamique
	viaRaw              // un decodeur de raw.go ou de float.go
)

// Format est un format de bitmap du moteur tel que le decodeur le lit.
type Format struct {
	// Name est le nom du format dans bitm.xml.
	Name       string
	mono       bool
	compressed bool
	bytes      int // par bloc 4x4 si compresse, par pixel sinon
	k          kind
	bc         bcn.Format // viaBCn
	signed     bool       // viaBC6H
	raw        func(px []byte, w, h int) *image.NRGBA
}

// Mono dit si le format contient un seul canal, copie dans R, G et B au decodage.
func (f Format) Mono() bool { return f.mono }

// Compressed dit si le format est stocke en blocs 4x4.
func (f Format) Compressed() bool { return f.compressed }

// rowBytes est la taille compacte en octets d'une ligne de pixels (d'une ligne de blocs si
// compresse) d'un niveau w x h, et le nombre de ces lignes.
func (f Format) rowBytes(w, h int) (row, rows int) {
	if f.compressed {
		return (w + 3) / 4 * f.bytes, (h + 3) / 4
	}
	return w * f.bytes, h
}

// LevelSize est la taille en octets d'un niveau w x h range sans espace.
func (f Format) LevelSize(w, h int) int {
	row, rows := f.rowBytes(w, h)
	return row * rows
}

// PitchedSize est la taille en octets d'un niveau w x h dont les lignes sont completees jusqu'a
// 256 octets.
func (f Format) PitchedSize(w, h int) int {
	row, rows := f.rowBytes(w, h)
	return (row + pitchAlign - 1) / pitchAlign * pitchAlign * rows
}

// ResourceLayout est la disposition d'un niveau w x h stocke seul dans une entree de ressource de
// n octets : Pitched quand l'entree a la taille avec pas, Tight sinon (les lignes sont alors deja
// alignees, ou l'entree est trop courte pour l'une comme pour l'autre et Decode le signale).
func (f Format) ResourceLayout(n, w, h int) Layout {
	if p := f.PitchedSize(w, h); p != f.LevelSize(w, h) && n >= p {
		return Pitched
	}
	return Tight
}

// formats associe l'enumeration des formats du moteur a son decodeur. Les valeurs absentes ne sont
// pas lues.
var formats = map[int]Format{
	0:  bcnFormat("a8_unorm", bcn.FormatA8, true, 1),
	1:  bcnFormat("r8_unorm_rrr1", bcn.FormatR8, true, 1),
	2:  bcnFormat("r8_unorm_rrrr", bcn.FormatR8, true, 1),
	3:  bcnFormat("r8g8_unorm_rrrg", bcn.FormatRG8, false, 2),
	10: bcnFormat("b8g8r8x8_unorm", bcn.FormatBGRX8, false, 4),
	11: bcnFormat("b8g8r8a8_unorm", bcn.FormatBGRA8, false, 4),
	14: bcnFormat("bc1_unorm", bcn.FormatBC1, false, 8),
	15: bcnFormat("bc2_unorm", bcn.FormatBC2, false, 16),
	16: bcnFormat("bc3_unorm", bcn.FormatBC3, false, 16),
	22: bcnFormat("r8g8_snorm", bcn.FormatRG8S, false, 2),
	24: rawFormat("r32g32b32a32_float", 16, false, decodeRGBA32F),
	25: rawFormat("r16g16b16a16_float", 8, false, decodeRGBA16F),
	28: rawFormat("r8g8b8a8_snorm", 4, false, decodeRGBA8S),
	29: bcnFormat("r10g10b10a2_unorm", bcn.FormatRGB10A2, false, 4),
	30: rawFormat("r16g16b16a16_unorm", 8, false, decodeRGBA16),
	32: rawFormat("r16_unorm_rrr0", 2, true, decodeR16),
	33: rawFormat("r16g16_unorm", 4, false, decodeRG16),
	34: rawFormat("r16g16b16a16_snorm", 8, false, decodeRGBA16S),
	36: bcnFormat("bc4_unorm_rrrr", bcn.FormatBC4, true, 8),
	37: bcnFormat("bc4_snorm_rrrr", bcn.FormatBC4S, true, 8),
	39: bcnFormat("bc5_snorm", bcn.FormatBC5S, false, 16),
	43: bcnFormat("bc4_unorm_000r", bcn.FormatBC4, true, 8),
	44: bcnFormat("bc4_unorm_rrr1", bcn.FormatBC4, true, 8),
	45: bcnFormat("bc5_unorm_rrrg", bcn.FormatBC5, false, 16),
	46: bcnFormat("bc5_snorm_rrrg", bcn.FormatBC5S, false, 16),
	47: {Name: "bc6h_uf16", compressed: true, bytes: 16, k: viaBC6H},
	48: {Name: "bc6h_sf16", compressed: true, bytes: 16, k: viaBC6H, signed: true},
	49: bcnFormat("bc7_unorm", bcn.FormatBC7, false, 16),
	51: rawFormat("r11g11b10_float", 4, false, decodeR11G11B10F),
}

// bcnSafe sont les formats bcn que bcn.DecodeImage decode sans erreur que son chemin parallele
// pourrait perdre : son decodeur par blocs les prend tous en charge pour les formats compresses, et
// son chemin non compresse (mono-thread) renvoie ses erreurs.
var bcnSafe = map[bcn.Format]bool{
	bcn.FormatA8: true, bcn.FormatR8: true, bcn.FormatRG8: true, bcn.FormatRG8S: true,
	bcn.FormatBGRX8: true, bcn.FormatBGRA8: true, bcn.FormatRGB10A2: true,
	bcn.FormatBC1: true, bcn.FormatBC2: true, bcn.FormatBC3: true, bcn.FormatBC4: true,
	bcn.FormatBC4S: true, bcn.FormatBC5: true, bcn.FormatBC5S: true, bcn.FormatBC7: true,
}

func bcnFormat(name string, f bcn.Format, mono bool, bytes int) Format {
	compressed := f != bcn.FormatA8 && f != bcn.FormatR8 && f != bcn.FormatRG8 && f != bcn.FormatRG8S &&
		f != bcn.FormatBGRX8 && f != bcn.FormatBGRA8 && f != bcn.FormatRGB10A2
	return Format{Name: name, mono: mono, compressed: compressed, bytes: bytes, k: viaBCn, bc: f}
}

func rawFormat(name string, bytes int, mono bool, fn func(px []byte, w, h int) *image.NRGBA) Format {
	return Format{Name: name, mono: mono, bytes: bytes, k: viaRaw, raw: fn}
}

// Lookup rend le decodeur du format v du moteur, false quand le format n'est pas lu.
func Lookup(v int) (Format, bool) {
	f, ok := formats[v]
	return f, ok
}

// Decode decode le premier niveau w x h de data, range selon l. Les octets au-dela du niveau
// (niveaux plus petits, remplissage) sont ignores.
func (f Format) Decode(data []byte, w, h int, l Layout) (*image.NRGBA, error) {
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("%w: %dx%d", ErrDimensions, w, h)
	}
	px, err := f.tight(data, w, h, l)
	if err != nil {
		return nil, err
	}
	var img *image.NRGBA
	switch f.k {
	case viaBC6H:
		img, err = decodeBC6H(px, w, h, f.signed)
	case viaRaw:
		img = f.raw(px, w, h)
	default:
		img, err = decodeBCn(px, w, h, f.bc)
	}
	if err != nil {
		return nil, fmt.Errorf("bitmapdecode: %s %dx%d: %w", f.Name, w, h, err)
	}
	if f.mono && f.k == viaBCn {
		alpha := f.bc == bcn.FormatA8
		for i := 0; i+3 < len(img.Pix); i += 4 {
			v := img.Pix[i]
			if alpha {
				v = img.Pix[i+3]
			}
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = v, v, v, 255
		}
	}
	return img, nil
}

// tight rend les octets du niveau avec ses lignes compactees, ou ErrShortData.
func (f Format) tight(data []byte, w, h int, l Layout) ([]byte, error) {
	size := f.LevelSize(w, h)
	if l == Tight {
		if len(data) < size {
			return nil, fmt.Errorf("%w: %d octets pour un niveau de %dx%d en %s, il en faut %d", ErrShortData, len(data), w, h, f.Name, size)
		}
		return data[:size], nil
	}
	row, rows := f.rowBytes(w, h)
	pitch := (row + pitchAlign - 1) / pitchAlign * pitchAlign
	// La derniere ligne n'a pas besoin de remplissage apres elle.
	if need := pitch*(rows-1) + row; len(data) < need {
		return nil, fmt.Errorf("%w: %d octets pour un niveau de %dx%d en %s, il en faut %d (lignes completees jusqu'a %d)", ErrShortData, len(data), w, h, f.Name, need, pitch)
	}
	if pitch == row {
		return data[:size], nil
	}
	out := make([]byte, size)
	for y := range rows {
		copy(out[y*row:(y+1)*row], data[y*pitch:y*pitch+row])
	}
	return out, nil
}

// decodeBCn decode par bcn.DecodeImage un format de bcnSafe, et refuse tout autre : le chemin
// parallele de bcn perdrait son erreur et rendrait une image vide.
func decodeBCn(px []byte, w, h int, f bcn.Format) (*image.NRGBA, error) {
	if !bcnSafe[f] {
		return nil, fmt.Errorf("%w: %v", ErrUnsafeBCn, f)
	}
	return bcn.DecodeImage(px, w, h, f)
}

// decodeBC6H decode BC6H par l'API demi-flottant de bcn (un portage de bcdec_bc6h_half de bcdec,
// dont les deux chemins de distribution renvoient leurs erreurs) et compresse la dynamique du
// resultat.
func decodeBC6H(px []byte, w, h int, signed bool) (*image.NRGBA, error) {
	rgb, err := bcn.DecodeBC6HFloat32(px, w, h, signed)
	if err != nil {
		return nil, err
	}
	hdr := make([]float32, w*h*4)
	for i := range w * h {
		hdr[i*4], hdr[i*4+1], hdr[i*4+2], hdr[i*4+3] = rgb[i*3], rgb[i*3+1], rgb[i*3+2], 1
	}
	return toneMap(hdr, w, h), nil
}
