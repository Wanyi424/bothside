package i18n

import "testing"

func TestDisplayLanguage(t *testing.T) {
	for _, tc := range []struct {
		languages []string
		want      Lang
	}{
		{[]string{"zh-CN", "en-US"}, Zh},
		{[]string{"zh-Hant-TW"}, Zh},
		{[]string{"zh-HK"}, Zh},
		{[]string{"ZH"}, Zh},
		{[]string{"en-GB", "zh-CN"}, En},
		{[]string{"fr-FR", "zh-Hans", "en"}, Zh},
		{[]string{"de-DE"}, En},
		{nil, En},
	} {
		if got := displayLanguage(tc.languages); got != tc.want {
			t.Errorf("displayLanguage(%v) = %q, want %q", tc.languages, got, tc.want)
		}
	}
}
