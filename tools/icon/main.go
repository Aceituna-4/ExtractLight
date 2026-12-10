// Genera el icono de ExtractLight desde geometría: una pluma blanca ("ligero")
// sobre una ficha verde redondeada, para que se lea en temas claros y oscuros.
//
//	go run ./tools/icon   # escribe ExtractLight.ico y ExtractLight-logo.png
//
// Solo usa la biblioteca estándar.
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"sort"
)

type pt struct{ x, y float64 }

const ss = 4 // supermuestreo por eje

type paint = func(x, y int) color.NRGBA

// Todo se define en una rejilla de 32×32 unidades. El raquis es una Bézier.
var spine = [4]pt{{5, 29.5}, {11.5, 21}, {16.5, 11}, {28, 3}}

func bezier(u float64) pt {
	v := 1 - u
	a, b, c, d := v*v*v, 3*v*v*u, 3*v*u*u, u*u*u
	return pt{
		a*spine[0].x + b*spine[1].x + c*spine[2].x + d*spine[3].x,
		a*spine[0].y + b*spine[1].y + c*spine[2].y + d*spine[3].y,
	}
}

// at devuelve el punto del raquis en u (0 a 1) desplazado d en perpendicular.
func at(u, d float64) pt {
	s := math.Min(math.Max(u, 0), 0.998)
	p, q := bezier(s), bezier(s+0.002)
	l := math.Hypot(q.x-p.x, q.y-p.y)
	c := bezier(u)
	return pt{c.x + (q.y-p.y)/l*d, c.y - (q.x-p.x)/l*d}
}

// curve interpola pares {u, valor} sin sobrepasarlos (cúbica monótona).
func curve(k [][2]float64) func(float64) float64 {
	n := len(k)
	h, s, m := make([]float64, n-1), make([]float64, n-1), make([]float64, n)
	for i := range h {
		h[i] = k[i+1][0] - k[i][0]
		s[i] = (k[i+1][1] - k[i][1]) / h[i]
	}
	m[0], m[n-1] = s[0], s[n-2]
	for i := 1; i < n-1; i++ {
		if s[i-1]*s[i] > 0 {
			a, b := 2*h[i]+h[i-1], h[i]+2*h[i-1]
			m[i] = (a + b) / (a/s[i-1] + b/s[i])
		}
	}
	return func(u float64) float64 {
		i := 0
		for i < n-2 && u > k[i+1][0] {
			i++
		}
		t := math.Min(math.Max((u-k[i][0])/h[i], 0), 1)
		t2, t3 := t*t, t*t*t
		return (2*t3-3*t2+1)*k[i][1] + (t3-2*t2+t)*h[i]*m[i] + (3*t2-2*t3)*k[i+1][1] + (t3-t2)*h[i]*m[i+1]
	}
}

// band es la forma comprendida entre dos anchuras a lo largo del raquis.
func band(u0, u1 float64, hi, lo func(float64) float64) []pt {
	const n = 300
	var a, b []pt
	for i := 0; i <= n; i++ {
		u := u0 + (u1-u0)*float64(i)/n
		a = append(a, at(u, hi(u)))
		b = append([]pt{at(u, lo(u))}, b...)
	}
	return append(a, b...)
}

func symmetric(img *image.NRGBA, r func(float64) float64, u0, u1 float64, col paint) {
	fill(img, band(u0, u1, r, func(u float64) float64 { return -r(u) }), col)
}

// barb pinta un trazo curvo que sale del raquis hacia la punta.
// radius da el grosor según el avance t (0 a 1).
func barb(img *image.NRGBA, u, du, from, mid, to float64, radius func(float64) float64, col paint) {
	k := float64(img.Bounds().Dx()) / 32
	quad := func(a, b, c, t float64) float64 { return (1-t)*(1-t)*a + 2*(1-t)*t*b + t*t*c }
	for i := 0; i < 90; i++ {
		t := float64(i) / 89
		p := at(math.Min(quad(u, u+du*0.25, u+du, t), 0.999), quad(from, mid, to, t))
		cx, cy, r := p.x*k, p.y*k, radius(t)*k
		for y := max(0, int(cy-r)); y <= min(img.Bounds().Dy()-1, int(cy+r)); y++ {
			for x := max(0, int(cx-r)); x <= min(img.Bounds().Dx()-1, int(cx+r)); x++ {
				if math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) <= r {
					img.SetNRGBA(x, y, col(x, y))
				}
			}
		}
	}
}

// feather dibuja la pluma barba a barba, sobre la ficha ya pintada con bg.
func feather(img *image.NRGBA, bg, fg paint) {
	right := curve([][2]float64{{0.18, 1.2}, {0.30, 2.8}, {0.50, 3.5}, {0.70, 3.2}, {0.86, 2.1}, {0.95, 1.0}, {1, 0}})
	left := curve([][2]float64{{0.18, 1.8}, {0.28, 4.0}, {0.45, 5.0}, {0.65, 4.6}, {0.82, 3.2}, {0.93, 1.6}, {1, 0}})
	thick := func(r float64) func(float64) float64 {
		return func(t float64) float64 { return r*(1-t*t*t) + 0.03 }
	}
	for _, side := range []struct {
		sign   float64
		width  func(float64) float64
		splits []float64
	}{{1, right, []float64{0.58}}, {-1, left, []float64{0.47, 0.66}}} {
		for i := 0; i < 57; i++ {
			u := 0.22 + 0.012*float64(i)
			w := side.sign * side.width(math.Min(u+0.10, 1))
			barb(img, u, 0.13, 0, w*0.8, w, thick(0.34), fg)
		}
		for _, u := range side.splits {
			w := side.sign * side.width(u+0.1)
			barb(img, u, 0.13, side.sign*0.7, w*0.8, w*1.25, func(t float64) float64 { return 0.04 + 0.3*t }, bg)
		}
	}
	symmetric(img, func(u float64) float64 { return 0.9*(1-u)/0.14 + 0.03 }, 0.86, 1, fg)

	// Plumón suelto en la base: {u, anchura}.
	for _, d := range [][2]float64{{0.17, -3.8}, {0.145, -2.9}, {0.19, 2.6}, {0.15, 1.8}} {
		barb(img, d[0], 0.09, 0, d[1]*0.8, d[1], thick(0.2), fg)
	}

	// Cañón con el extremo redondo.
	quill := func(u float64) float64 {
		if u < 0.18 {
			return 0.55 - 0.09*u/0.18
		}
		return 0.46 - 0.16*(u-0.18)/0.12
	}
	symmetric(img, quill, 0, 0.30, fg)
	barb(img, 0, 0, 0, 0, 0, func(float64) float64 { return 0.55 }, fg)

	// Raquis: nace dentro del estandarte.
	shaft := func(x, y int) color.NRGBA { return color.NRGBA{45, 140, 95, 255} }
	symmetric(img, func(u float64) float64 {
		if u < 0.46 {
			return 0.36 * (u - 0.29) / 0.17
		}
		return 0.36 - 0.34*(u-0.46)/0.47
	}, 0.29, 0.93, shaft)
}

func fill(img *image.NRGBA, poly []pt, col paint) {
	size := img.Bounds().Dx()
	k := float64(size) / 32
	for y := 0; y < size; y++ {
		cy := (float64(y) + 0.5) / k
		var xs []float64
		for i, a := range poly {
			b := poly[(i+1)%len(poly)]
			if (a.y <= cy) != (b.y <= cy) {
				xs = append(xs, a.x+(cy-a.y)/(b.y-a.y)*(b.x-a.x))
			}
		}
		sort.Float64s(xs)
		for i := 0; i+1 < len(xs); i += 2 {
			for x := max(0, int(math.Ceil(xs[i]*k-0.5))); x < size && (float64(x)+0.5)/k < xs[i+1]; x++ {
				img.SetNRGBA(x, y, col(x, y))
			}
		}
	}
}

func tile() []pt {
	const m, r = 0.5, 7.0
	var p []pt
	for _, c := range []struct{ x, y, from float64 }{
		{32 - m - r, m + r, -90}, {32 - m - r, 32 - m - r, 0}, {m + r, 32 - m - r, 90}, {m + r, m + r, 180},
	} {
		for i := 0; i <= 24; i++ {
			a := (c.from + 90*float64(i)/24) * math.Pi / 180
			p = append(p, pt{c.x + r*math.Cos(a), c.y + r*math.Sin(a)})
		}
	}
	return p
}

func render(size int) *image.NRGBA {
	big := size * ss
	img := image.NewNRGBA(image.Rect(0, 0, big, big))
	// Degradado diagonal: verde bosque abajo, verde claro arriba.
	bg := func(x, y int) color.NRGBA {
		t := (float64(x) + float64(big-y)) / float64(2*big)
		mix := func(a, b float64) uint8 { return uint8(a + (b-a)*t + 0.5) }
		return color.NRGBA{mix(0x0B, 0x3D), mix(0x4F, 0xC4), mix(0x3C, 0x74), 255}
	}
	white := func(x, y int) color.NRGBA { return color.NRGBA{0xFF, 0xFF, 0xFF, 255} }

	fill(img, tile(), bg)
	feather(img, bg, white)

	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var r, g, b, a int
			for j := 0; j < ss; j++ {
				for i := 0; i < ss; i++ {
					c := img.NRGBAAt(x*ss+i, y*ss+j)
					r += int(c.R) * int(c.A)
					g += int(c.G) * int(c.A)
					b += int(c.B) * int(c.A)
					a += int(c.A)
				}
			}
			if a > 0 {
				out.SetNRGBA(x, y, color.NRGBA{uint8(r / a), uint8(g / a), uint8(b / a), uint8(a / (ss * ss))})
			}
		}
	}
	return out
}

func encode(img image.Image) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func main() {
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 128, 256}
	var hdr, body bytes.Buffer
	hdr.Write([]byte{0, 0, 1, 0, byte(len(sizes)), 0})
	offset := 6 + 16*len(sizes)
	for _, s := range sizes {
		data := encode(render(s))
		hdr.Write([]byte{byte(s), byte(s), 0, 0, 1, 0, 32, 0}) // 256 se codifica como 0
		binary.Write(&hdr, binary.LittleEndian, uint32(len(data)))
		binary.Write(&hdr, binary.LittleEndian, uint32(offset))
		offset += len(data)
		body.Write(data)
	}
	if err := os.WriteFile("ExtractLight.ico", append(hdr.Bytes(), body.Bytes()...), 0o644); err != nil {
		panic(err)
	}
	if err := os.WriteFile("ExtractLight-logo.png", encode(render(1024)), 0o644); err != nil {
		panic(err)
	}
}
