package theme

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func luminance(c lipgloss.Color) float64 {
	h := strings.TrimPrefix(string(c), "#")
	ch := make([]float64, 3)
	for i := range ch {
		v, err := strconv.ParseUint(h[i*2:i*2+2], 16, 8)
		if err != nil {
			panic(fmt.Sprintf("cor inválida %q", c))
		}
		x := float64(v) / 255
		if x <= 0.03928 {
			ch[i] = x / 12.92
		} else {
			ch[i] = math.Pow((x+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*ch[0] + 0.7152*ch[1] + 0.0722*ch[2]
}

func contrast(a, b lipgloss.Color) float64 {
	la, lb := luminance(a), luminance(b)
	if lb > la {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// Todo texto da paleta passa WCAG AA (4.5:1) em todos os fundos, e nenhum
// chega a "vibrar" (acima de 13:1, perto do branco puro sobre preto).
func TestTextContrastIsReadableAndSoft(t *testing.T) {
	texts := map[string]lipgloss.Color{
		"Text": Text, "Muted": Muted, "Accent": Accent, "Success": Success,
		"Warning": Warning, "Info": Info, "Danger": Danger,
	}
	backgrounds := map[string]lipgloss.Color{
		"Ink": Ink, "Surface": Surface, "ErrorSurface": ErrorSurface,
		"CodeSurface": CodeSurface, "QuoteSurface": QuoteSurface, "InlineSurface": InlineSurface,
	}
	for tn, tc := range texts {
		for bn, bc := range backgrounds {
			r := contrast(tc, bc)
			if r < 4.5 {
				t.Errorf("%s sobre %s = %.2f:1, quer >= 4.5", tn, bn, r)
			}
			if r > 13 {
				t.Errorf("%s sobre %s = %.2f:1, forte demais (> 13)", tn, bn, r)
			}
		}
	}
}

// A borda de foco é um indicador não textual: precisa de 3:1 (WCAG 1.4.11).
func TestFocusBorderContrast(t *testing.T) {
	for name, bg := range map[string]lipgloss.Color{"Ink": Ink, "Surface": Surface} {
		if r := contrast(FocusBorder, bg); r < 3 {
			t.Errorf("FocusBorder sobre %s = %.2f:1, quer >= 3", name, r)
		}
	}
}

func TestBannerShapeAndContent(t *testing.T) {
	out := Banner(BannerInfo{Version: "v0.9.1", Dev: "claude · opus", QA: "agy · gemini", Dir: "~/proj"}, BannerOptions{})
	lines := strings.Split(out, "\n")
	if len(lines) != len(cardArt) {
		t.Fatalf("banner com %d linhas, quer %d:\n%s", len(lines), len(cardArt), out)
	}
	for _, want := range []string{"Valete v0.9.1", "claude · opus", "agy · gemini", "~/proj", "♥", "♠"} {
		if !strings.Contains(out, want) {
			t.Fatalf("banner sem %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "vv") {
		t.Fatalf("versão com v duplicado:\n%s", out)
	}
}

func TestCardArtRowsHaveEqualWidth(t *testing.T) {
	for name, art := range map[string][]string{"unicode": cardArt, "ascii": cardArtASCII} {
		w := lipgloss.Width(art[0])
		for i, row := range art {
			if got := lipgloss.Width(row); got != w {
				t.Fatalf("%s linha %d com %d células, quer %d: %q", name, i, got, w, row)
			}
		}
	}
	for _, row := range cardArtASCII {
		for _, r := range row {
			if r > 127 {
				t.Fatalf("arte ASCII com rune não ASCII %q em %q", r, row)
			}
		}
	}
}

func TestBannerASCIIHasNoUnicode(t *testing.T) {
	out := Banner(BannerInfo{Version: "1", Dev: "fake", QA: "fake", Dir: "/p"}, BannerOptions{ASCII: true})
	for _, r := range out {
		if r > 127 && r != '—' {
			t.Fatalf("banner ASCII com %q:\n%s", r, out)
		}
	}
}

func TestBannerRespectsWidth(t *testing.T) {
	info := BannerInfo{Version: "1", Dev: strings.Repeat("d", 80), QA: "q", Dir: strings.Repeat("x", 80)}
	for _, width := range []int{30, 60, 100} {
		out := Banner(info, BannerOptions{Width: width})
		for _, line := range strings.Split(out, "\n") {
			if lipgloss.Width(line) > width {
				t.Fatalf("largura %d: linha com %d células: %q", width, lipgloss.Width(line), line)
			}
		}
	}
	if out := Banner(info, BannerOptions{Width: 30}); strings.Contains(out, "╭") {
		t.Fatalf("em 30 colunas a carta deveria sumir:\n%s", out)
	}
}
