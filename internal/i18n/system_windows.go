package i18n

import (
	"strings"

	"golang.org/x/sys/windows"
)

// System 按当前用户的 Windows 显示语言列表选取首个支持的语言。
// 日期格式、键盘布局和浏览器语言都可能与 Windows 的界面语言不同。
func System() Lang {
	languages, _ := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	return displayLanguage(languages)
}

func displayLanguage(languages []string) Lang {
	for _, tag := range languages {
		primary, _, _ := strings.Cut(tag, "-")
		switch strings.ToLower(primary) {
		case "zh":
			return Zh
		case "en":
			return En
		}
	}
	return En
}
