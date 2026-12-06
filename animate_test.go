package main

// 验证页签切换确实产生了中间帧（动画在跑），而不是瞬间替换。
// 做法：用 Tester 切页签，然后逐帧采样像素差异。
// 如果立即完成，切换后的第一帧就与最终帧完全一致。

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/shells/sidebar"
)

// diffRatio 返回两张图不同像素的占比
func diffRatio(a, b *image.RGBA) float64 {
	ba, bb := a.Bounds(), b.Bounds()
	if ba != bb {
		return 1
	}
	total := 0
	diff := 0
	for y := ba.Min.Y; y < ba.Max.Y; y += 2 {
		for x := ba.Min.X; x < ba.Max.X; x += 2 {
			total++
			ia := a.PixOffset(x, y)
			ib := b.PixOffset(x, y)
			if a.Pix[ia] != b.Pix[ib] || a.Pix[ia+1] != b.Pix[ib+1] ||
				a.Pix[ia+2] != b.Pix[ib+2] || a.Pix[ia+3] != b.Pix[ib+3] {
				diff++
			}
		}
	}
	if total == 0 {
		return 0
	}
	return float64(diff) / float64(total)
}

// TestTabSwitchAnimates 检查切页签后存在过渡中间帧。
func TestTabSwitchAnimates(t *testing.T) {
	a := renderApplication(t)
	seedTasks(a)

	view := func(c *ui.Context) {
		// 直接构建内容区：页签切换的过渡就挂在 contentView 里
		a.contentView(c)
	}
	tt := ui.NewTester(view, 900, 640)
	settle := func() {
		// Tester 的时钟不动，动画就不会前进；用 Advance 一点点推进
		for i := 0; i < 40; i++ {
			tt.Advance(8 * time.Millisecond)
		}
	}
	settle()
	first := tt.Image()

	// 切到设置页，进入过渡后立刻取一帧
	a.tab = 2
	tt.Frame()
	early := tt.Image()

	// 走完过渡
	settle()
	settled := tt.Image()

	if diffRatio(first, early) == 0 && diffRatio(early, settled) == 0 {
		t.Fatal("切换页签没有任何中间帧，Enter 过渡没生效")
	}
	if diffRatio(early, settled) == 0 {
		t.Fatal("过渡首帧就等同于最终帧，动画被一次性跑完了")
	}

	t.Logf("差异: 起始→过渡首帧 %.4f, 过渡首帧→稳定 %.4f",
		diffRatio(first, early), diffRatio(early, settled))

	// 切回下载页，最终应恢复到与起始一致的画面
	a.tab = 0
	tt.Frame()
	settle()
	back := tt.Image()

	if r := diffRatio(first, back); r > 0.02 {
		t.Errorf("切回原页签后画面未复原，差异 %.3f", r)
	}
}

// TestTaskCardAnimates 新任务卡片应该有淡入过程
func TestTaskCardAnimates(t *testing.T) {
	a := renderApplication(t)
	a.tab = 0

	view := func(c *ui.Context) { a.contentView(c) }
	tt := ui.NewTester(view, 900, 640)
	for i := 0; i < 40; i++ {
		tt.Advance(8 * time.Millisecond)
	}
	empty := tt.Image()

	seedTasks(a)
	tt.Frame()
	early := tt.Image()
	for i := 0; i < 40; i++ {
		tt.Advance(8 * time.Millisecond)
	}
	settled := tt.Image()

	if diffRatio(early, settled) == 0 {
		t.Fatal("任务卡片没有过渡中间帧")
	}
	t.Logf("卡片差异: 空→首帧 %.4f, 首帧→稳定 %.4f",
		diffRatio(empty, early), diffRatio(early, settled))
}

var _ = sidebar.HeaderHeight
