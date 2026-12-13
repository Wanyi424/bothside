// Package icon 画出 bothside 的图标，供托盘、快捷方式和卸载信息使用。
package icon

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"math"
)

// 图标颜色，对应托盘上的同步状态。
var (
	// Normal 是一切正常时的颜色。
	Normal = color.NRGBA{R: 0x2e, G: 0x9e, B: 0x5b, A: 0xff}
	// Warning 是有冲突或出错时的颜色。
	Warning = color.NRGBA{R: 0xd9, G: 0x8a, B: 0x00, A: 0xff}
	// Stopped 与控制面板的错误色一致。
	Stopped = color.NRGBA{R: 0xd6, G: 0x38, B: 0x2d, A: 0xff}
	Idle    = color.NRGBA{R: 0x9a, G: 0xa1, B: 0xa8, A: 0xff}
)

const iconSize = 32

// ICO 画出 bothside 的图标：左右两个相交的圆，代表两台电脑。
// 返回 Windows 托盘需要的 .ico 文件内容（32×32 像素，32 位色）。
func ICO(c color.NRGBA) []byte {
	light := color.NRGBA{R: mix(c.R, 0xff, 0.45), G: mix(c.G, 0xff, 0.45), B: mix(c.B, 0xff, 0.45), A: 0xff}

	img := image.NewNRGBA(image.Rect(0, 0, iconSize, iconSize))
	drawDisc(img, 20.5, 16, 9, light) // 右边的圆，颜色浅一些
	drawDisc(img, 11.5, 16, 9, c)     // 左边的圆，压在上面
	return encodeICO(img)
}

func mix(a, b uint8, t float64) uint8 {
	return uint8(math.Round(float64(a)*(1-t) + float64(b)*t))
}

// drawDisc 画一个实心圆，边缘做了平滑处理。
func drawDisc(img *image.NRGBA, cx, cy, r float64, c color.NRGBA) {
	for y := 0; y < iconSize; y++ {
		for x := 0; x < iconSize; x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			coverage := math.Max(0, math.Min(1, r+0.5-d))
			if coverage > 0 {
				blendOver(img, x, y, c, coverage)
			}
		}
	}
}

// blendOver 把颜色 c（覆盖比例为 coverage）叠加到已有像素上。
func blendOver(img *image.NRGBA, x, y int, c color.NRGBA, coverage float64) {
	dst := img.NRGBAAt(x, y)
	srcA := float64(c.A) / 255 * coverage
	dstA := float64(dst.A) / 255
	outA := srcA + dstA*(1-srcA)
	if outA == 0 {
		return
	}
	channel := func(s, d uint8) uint8 {
		return uint8(math.Round((float64(s)*srcA + float64(d)*dstA*(1-srcA)) / outA))
	}
	img.SetNRGBA(x, y, color.NRGBA{
		R: channel(c.R, dst.R),
		G: channel(c.G, dst.G),
		B: channel(c.B, dst.B),
		A: uint8(math.Round(outA * 255)),
	})
}

// encodeICO 把图片编码成只含一张图的 .ico 文件。
// 格式：文件头（6 字节）+ 图片目录（16 字节）+ 位图信息头（40 字节）+ 像素（自下而上，BGRA）+ 透明掩码。
func encodeICO(img *image.NRGBA) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	pixelBytes := w * h * 4
	maskBytes := (w + 31) / 32 * 4 * h // 每行按 4 字节对齐的 1 位掩码；透明度已由 alpha 表示，全部填 0
	const headerBytes = 6 + 16

	var buf bytes.Buffer
	put := func(v any) { _ = binary.Write(&buf, binary.LittleEndian, v) }

	// 文件头：保留字段、类型（1 表示图标）、图片数量
	put(uint16(0))
	put(uint16(1))
	put(uint16(1))
	// 图片目录
	buf.WriteByte(byte(w))
	buf.WriteByte(byte(h))
	buf.WriteByte(0) // 调色板颜色数
	buf.WriteByte(0) // 保留
	put(uint16(1))   // 色彩平面数
	put(uint16(32))  // 每像素位数
	put(uint32(40 + pixelBytes + maskBytes))
	put(uint32(headerBytes))
	// 位图信息头。高度要写成两倍，因为像素后面还跟着同样大小的掩码。
	put(uint32(40))
	put(int32(w))
	put(int32(h * 2))
	put(uint16(1))
	put(uint16(32))
	put(uint32(0)) // 不压缩
	put(uint32(pixelBytes + maskBytes))
	put(int32(0))
	put(int32(0))
	put(uint32(0))
	put(uint32(0))
	// 像素，从最下面一行开始
	for y := h - 1; y >= 0; y-- {
		for x := 0; x < w; x++ {
			p := img.NRGBAAt(x, y)
			buf.Write([]byte{p.B, p.G, p.R, p.A})
		}
	}
	buf.Write(make([]byte, maskBytes))
	return buf.Bytes()
}
