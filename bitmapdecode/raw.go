package bitmapdecode

// Les formats 16 bits non compresses et les formats signes que bcn ne lit pas, d'apres les
// definitions de format DXGI (petit-boutiste, R en premier en memoire) :
// DXGI_FORMAT_R16G16B16A16_UNORM, R16G16B16A16_SNORM, R8G8B8A8_SNORM, R16G16_UNORM, R16_UNORM.
// UNORM sur n bits envoie v sur round(v * 255 / (2^n - 1)) ; SNORM envoie v (borne a
// -(2^(n-1) - 1) .. 2^(n-1) - 1, comme D3D le lit) de facon lineaire sur 0 .. 255, la
// correspondance que bcn utilise pour ses propres formats SNORM (RG8S, BC4S, BC5S).

import (
	"encoding/binary"
	"image"
)

// unorm16 envoie une valeur UNORM 16 bits sur 8 bits avec arrondi au plus proche.
func unorm16(v uint16) byte { return byte((uint32(v)*255 + 32767) / 65535) }

// snorm8 envoie une valeur SNORM 8 bits sur 0..255 exactement comme u8FromSNORM de bcn
// (-127 -> 0, 0 -> 128, 127 -> 255).
func snorm8(b byte) byte {
	v := min(max(int(int8(b)), -127), 127) + 127
	return byte(v + (v+129)>>8)
}

// snorm16 envoie une valeur SNORM 16 bits sur 0..255 avec arrondi au plus proche
// (-32767 -> 0, 32767 -> 255).
func snorm16(v uint16) byte {
	s := min(max(int(int16(v)), -32767), 32767) + 32767
	return byte((s*255 + 32767) / 65534)
}

// eachPixel appelle fn avec les octets de chaque pixel (bpp octets) et ses 4 octets de sortie.
func eachPixel(px []byte, w, h, bpp int, fn func(p, out []byte)) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range w * h {
		fn(px[i*bpp:(i+1)*bpp], img.Pix[i*4:i*4+4])
	}
	return img
}

func decodeRGBA16(px []byte, w, h int) *image.NRGBA {
	return eachPixel(px, w, h, 8, func(p, out []byte) {
		for c := range 4 {
			out[c] = unorm16(binary.LittleEndian.Uint16(p[c*2:]))
		}
	})
}

func decodeRGBA16S(px []byte, w, h int) *image.NRGBA {
	return eachPixel(px, w, h, 8, func(p, out []byte) {
		for c := range 4 {
			out[c] = snorm16(binary.LittleEndian.Uint16(p[c*2:]))
		}
	})
}

func decodeRGBA8S(px []byte, w, h int) *image.NRGBA {
	return eachPixel(px, w, h, 4, func(p, out []byte) {
		for c := range 4 {
			out[c] = snorm8(p[c])
		}
	})
}

// decodeRG16 ecrit R et G, avec B = 0 et A = 255, comme bcn le fait pour RG8.
func decodeRG16(px []byte, w, h int) *image.NRGBA {
	return eachPixel(px, w, h, 4, func(p, out []byte) {
		out[0], out[1] = unorm16(binary.LittleEndian.Uint16(p)), unorm16(binary.LittleEndian.Uint16(p[2:]))
		out[2], out[3] = 0, 255
	})
}

// decodeR16 est r16_unorm_rrr0 : un canal, copie dans R, G et B avec un alpha de 255 (la convention
// un canal du paquet, et non le 0 du swizzle, qui rendrait l'image invisible).
func decodeR16(px []byte, w, h int) *image.NRGBA {
	return eachPixel(px, w, h, 2, func(p, out []byte) {
		v := unorm16(binary.LittleEndian.Uint16(p))
		out[0], out[1], out[2], out[3] = v, v, v, 255
	})
}
