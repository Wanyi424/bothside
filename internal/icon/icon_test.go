package icon

import (
	"encoding/binary"
	"testing"
)

func TestIconICOLayout(t *testing.T) {
	ico := ICO(Normal)
	le := binary.LittleEndian

	const wantLen = 6 + 16 + 40 + 32*32*4 + 32*4
	if len(ico) != wantLen {
		t.Fatalf("长度 = %d，应为 %d", len(ico), wantLen)
	}
	if le.Uint16(ico[2:]) != 1 || le.Uint16(ico[4:]) != 1 {
		t.Error("文件头应表示一个图标、一张图")
	}
	if ico[6] != 32 || ico[7] != 32 || le.Uint16(ico[12:]) != 32 {
		t.Error("图片目录应为 32×32、32 位色")
	}
	if le.Uint32(ico[18:]) != 22 || le.Uint32(ico[22:]) != 40 {
		t.Error("图片数据应紧跟在目录后面，并以 40 字节的位图信息头开始")
	}

	// 左边圆的圆心应完全不透明；左上角应完全透明。
	pixel := func(x, y int) []byte {
		row := 31 - y // 像素是自下而上存放的
		off := 22 + 40 + (row*32+x)*4
		return ico[off : off+4]
	}
	if a := pixel(11, 16)[3]; a != 255 {
		t.Errorf("圆心透明度 = %d，应为 255", a)
	}
	if a := pixel(0, 0)[3]; a != 0 {
		t.Errorf("角落透明度 = %d，应为 0", a)
	}
}
