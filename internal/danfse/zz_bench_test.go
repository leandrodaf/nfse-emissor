package danfse

import (
	"context"
	"os"
	"testing"
)

func BenchmarkGerar(b *testing.B) {
	x, _ := os.ReadFile("testdata/nfse-meepp-ibscbs.xml")
	_, _ = Gerar(context.Background(), x, Opcoes{})
	b.ResetTimer()
	for b.Loop() {
		if _, err := Gerar(context.Background(), x, Opcoes{Canhoto: true}); err != nil {
			b.Fatal(err)
		}
	}
}
