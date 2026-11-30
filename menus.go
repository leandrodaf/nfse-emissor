package main

import (
	"context"
	"fmt"
	goruntime "runtime"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/leandrodaf/nfse-emissor/internal/aplicacao"
)

// menuDoApp monta a barra de menus do Mac (no Windows e no Linux a janela fica
// sem barra de menus, como apps modernos; os atalhos com Ctrl vêm da tela).
// Sem o menu Editar o ⌘C/⌘V não funcionam no Mac.
func menuDoApp(ctxJanela *context.Context) *menu.Menu {
	if goruntime.GOOS != "darwin" {
		return nil
	}
	ir := func(tela string) menu.Callback {
		return func(*menu.CallbackData) {
			if *ctxJanela != nil {
				runtime.EventsEmit(*ctxJanela, "menu:ir", tela)
			}
		}
	}
	m := menu.NewMenu()
	m.Append(menu.AppMenu())
	m.Append(menu.EditMenu())
	ver := m.AddSubmenu("Ir")
	ver.AddText("Clientes", keys.CmdOrCtrl("1"), ir("clientes"))
	ver.AddText("Envios", keys.CmdOrCtrl("2"), ir("envios"))
	ver.AddText("Histórico", keys.CmdOrCtrl("3"), ir("historico"))
	ver.AddText("Honorários", keys.CmdOrCtrl("4"), ir("honorarios"))
	ver.AddSeparator()
	ver.AddText("Configurações…", keys.CmdOrCtrl(","), ir("configuracoes"))
	ver.AddSeparator()
	ver.AddText("Bloquear", keys.CmdOrCtrl("l"), ir("bloquear"))
	m.Append(menu.WindowMenu())
	return m
}

// confirmarFechar: fechar com notas na fila pede confirmação (spec, "Limite de
// ser desktop": a fila só anda com o app aberto).
func confirmarFechar(app *aplicacao.App) func(ctx context.Context) bool {
	return func(ctx context.Context) bool {
		s, err := app.SituacaoDaFila()
		if err != nil || s.NaFila == 0 {
			return false
		}
		r, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
			Type:          runtime.QuestionDialog,
			Title:         "Há notas na fila",
			Message:       fmt.Sprintf("%d %s ainda não foram enviadas. Elas só saem com o app aberto (continuam guardadas e saem quando você abrir de novo).\n\nFechar mesmo assim?", s.NaFila, map[bool]string{true: "nota", false: "notas"}[s.NaFila == 1]),
			Buttons:       []string{"Fechar", "Continuar aberto"},
			DefaultButton: "Continuar aberto",
			CancelButton:  "Continuar aberto",
		})
		return err == nil && r != "Fechar" && r != "Yes" && r != "Sim"
	}
}
