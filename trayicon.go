package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// trayIconPNG 运行时画一个托盘图标。
//
// 不引入 assets/ 里的二进制图标文件：托盘需要的 size 很小（16/32 px），
// 用代码画一个向下的箭头+圆角底，改颜色/改形状都不用重新导资源，
// 也让仓库里少一堆二进制。
func trayIconPNG() []byte {
	const size = 32
	img := image.NewRGBA(image.Rect(0, 0, size, size))

	// 圆角方形底
	radius := 8.0
	bg := color.RGBA{R: 0xbd, G: 0x48, B: 0x1b, A: 0xff}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if insideRounded(float64(x)+.5, float64(y)+.5, radius, size) {
				img.Set(x, y, bg)
			}
		}
	}

	// 向下的箭头：竖杆 + 三角头
	fg := color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	// 竖杆
	for y := 7; y < 18; y++ {
		for x := 14; x < 18; x++ {
			img.Set(x, y, fg)
		}
	}
	// 箭头
	for i := 0; i < 8; i++ {
		y := 17 + i
		for x := 9 + i; x < 23-i; x++ {
			img.Set(x, y, fg)
		}
	}
	// 底部托盘横线
	for y := 25; y < 27; y++ {
		for x := 10; x < 22; x++ {
			img.Set(x, y, fg)
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}

// insideRounded 判断点是否落在圆角矩形内
func insideRounded(x, y, radius float64, size int) bool {
	s := float64(size)
	corners := [4][2]float64{
		{radius, radius},
		{s - radius, radius},
		{radius, s - radius},
		{s - radius, s - radius},
	}
	// 在中间十字区域内直接算在内
	if (x >= radius && x <= s-radius) || (y >= radius && y <= s-radius) {
		return true
	}
	for _, cc := range corners {
		dx, dy := x-cc[0], y-cc[1]
		if (dx < 0) != (cc[0] < s/2) && (dy < 0) != (cc[1] < s/2) {
			continue
		}
		if math.Hypot(dx, dy) <= radius {
			return true
		}
	}
	return false
}
