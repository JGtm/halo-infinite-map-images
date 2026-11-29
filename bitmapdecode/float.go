package bitmapdecode

// Les formats flottants, d'apres les definitions de format DXGI (petit-boutiste, R en premier en
// memoire) : DXGI_FORMAT_R32G32B32A32_FLOAT (IEEE 754 binary32), R16G16B16A16_FLOAT (binary16) et
// R11G11B10_FLOAT (R dans les bits 0-10 et G dans les bits 11-21, chacun avec 5 bits d'exposant
// sur 6 bits de mantisse ; B dans les bits 22-31, 5 bits d'exposant sur 5 bits de mantisse ; pas de
// signe, biais d'exposant 15, exposant 31 : un infini ou un NaN, exposant 0 : un denormal). Leurs
// valeurs sont en lumiere lineaire, compressees sur 8 bits par toneMap (voir l'en-tete du paquet).

import (
	"encoding/binary"
	"image"
	"math"
)

// maxHalf est la plus grande valeur finie de binary16, qui tient lieu d'infini avant la
// compression de la dynamique.
const maxHalf = 65504

// halfToFloat convertit une valeur IEEE 754 binary16.
func halfToFloat(h uint16) float32 {
	return smallFloat(uint32(h>>10)&0x1f, uint32(h)&0x3ff, 10, h&0x8000 != 0)
}

// smallFloat est la valeur d'un flottant a exposant de 5 bits (biais 15) et mantisse de m bits.
func smallFloat(exp, mant uint32, m uint, neg bool) float32 {
	var v float64
	switch exp {
	case 0:
		v = math.Ldexp(float64(mant), -14-int(m))
	case 31:
		v = math.Inf(1)
		if mant != 0 {
			v = math.NaN()
		}
	default:
		v = math.Ldexp(1+float64(mant)/float64(uint32(1)<<m), int(exp)-15)
	}
	if neg {
		v = -v
	}
	return float32(v)
}

// r11g11b10 depaquete un pixel DXGI_FORMAT_R11G11B10_FLOAT.
func r11g11b10(p uint32) (r, g, b float32) {
	r = smallFloat(p>>6&0x1f, p&0x3f, 6, false)
	g = smallFloat(p>>17&0x1f, p>>11&0x3f, 6, false)
	b = smallFloat(p>>27&0x1f, p>>22&0x1f, 5, false)
	return r, g, b
}

// floatPixels lit chaque pixel en flottants RGBA lineaires avec fn, puis compresse leur dynamique.
func floatPixels(px []byte, w, h, bpp int, fn func(p []byte, out []float32)) *image.NRGBA {
	hdr := make([]float32, w*h*4)
	for i := range w * h {
		fn(px[i*bpp:(i+1)*bpp], hdr[i*4:i*4+4])
	}
	return toneMap(hdr, w, h)
}

func decodeRGBA32F(px []byte, w, h int) *image.NRGBA {
	return floatPixels(px, w, h, 16, func(p []byte, out []float32) {
		for c := range 4 {
			out[c] = math.Float32frombits(binary.LittleEndian.Uint32(p[c*4:]))
		}
	})
}

func decodeRGBA16F(px []byte, w, h int) *image.NRGBA {
	return floatPixels(px, w, h, 8, func(p []byte, out []float32) {
		for c := range 4 {
			out[c] = halfToFloat(binary.LittleEndian.Uint16(p[c*2:]))
		}
	})
}

func decodeR11G11B10F(px []byte, w, h int) *image.NRGBA {
	return floatPixels(px, w, h, 4, func(p []byte, out []float32) {
		out[0], out[1], out[2] = r11g11b10(binary.LittleEndian.Uint32(p))
		out[3] = 1
	})
}

// sanitize rend une valeur lineaire utilisable : NaN et negatifs valent 0, les valeurs au-dela de
// maxHalf (un infini compris) valent maxHalf.
func sanitize(v float32) float64 {
	if !(v > 0) {
		return 0
	}
	return math.Min(float64(v), maxHalf)
}

// toneMap convertit des flottants RGBA lineaires (4 par pixel) en image sRGB 8 bits : par canal
// l'operateur de Reinhard etendu L(1 + L/W^2)/(1 + L), W la plus grande valeur RGB de l'image (au
// moins 1, de sorte que les valeurs comprises dans [0, 1] sont conservees), puis la fonction de
// transfert sRGB. L'alpha est borne a [0, 1].
func toneMap(hdr []float32, w, h int) *image.NRGBA {
	white := 1.0
	for i, v := range hdr {
		if i%4 != 3 {
			white = math.Max(white, sanitize(v))
		}
	}
	w2 := white * white
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i, v := range hdr {
		if i%4 == 3 {
			img.Pix[i] = byte(math.Round(math.Min(sanitize(v), 1) * 255))
			continue
		}
		l := sanitize(v)
		img.Pix[i] = byte(math.Round(srgb(math.Min(l*(1+l/w2)/(1+l), 1)) * 255))
	}
	return img
}

// srgb est la fonction de transfert sRGB (IEC 61966-2-1) d'une valeur lineaire dans [0, 1].
func srgb(l float64) float64 {
	if l <= 0.0031308 {
		return 12.92 * l
	}
	return 1.055*math.Pow(l, 1/2.4) - 0.055
}
