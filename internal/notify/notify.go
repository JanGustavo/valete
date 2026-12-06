// Package notify avisa no desktop quando uma tarefa do Valete termina ou
// precisa de um humano, para quem deixou os agentes trabalhando e foi fazer
// outra coisa.
//
// O envio usa a biblioteca beeep, sem depender de comandos instalados: no
// Linux fala direto com o serviço de notificações via D-Bus (Go puro), no
// macOS usa a Central de Notificações e no Windows o toast nativo. Onde não
// há serviço de notificações (Termux, SSH sem sessão gráfica), o envio
// falha em silêncio: notificação nunca derruba nem atrasa uma tarefa.
package notify

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/gen2brain/beeep"
)

// EnvDisable desliga as notificações quando tem qualquer valor não vazio.
const EnvDisable = "VALETE_NO_NOTIFY"

// sendTimeout limita o envio: o macOS espera até 2 s pela confirmação.
const sendTimeout = 4 * time.Second

// Notification é um aviso de desktop.
type Notification struct {
	Title string
	Body  string
}

// Notifier envia avisos de desktop.
type Notifier interface {
	Notify(ctx context.Context, n Notification) error
}

// Nop é o Notifier que não faz nada (testes, --no-notify, VALETE_NO_NOTIFY).
type Nop struct{}

// Notify implementa Notifier sem efeito.
func (Nop) Notify(context.Context, Notification) error { return nil }

// SendFunc envia uma notificação; é a forma da beeep.Notify.
type SendFunc func(title, body string, icon any) error

// Desktop envia pelo serviço de notificações do sistema operacional.
type Desktop struct {
	send SendFunc
}

// NewDesktop cria o Notifier real. Com VALETE_NO_NOTIFY definido devolve
// Nop, para scripts, CI e testes nunca abrirem notificações.
func NewDesktop() Notifier {
	if os.Getenv(EnvDisable) != "" {
		return Nop{}
	}
	beeep.AppName = "Valete"
	return &Desktop{send: beeep.Notify}
}

// NewDesktopWith cria um Desktop com um envio injetado (testes).
func NewDesktopWith(send SendFunc) *Desktop {
	return &Desktop{send: send}
}

// Notify envia sem bloquear além de sendTimeout ou do ctx.
func (d *Desktop) Notify(ctx context.Context, n Notification) error {
	if d == nil || d.send == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		// Ícone "": cada sistema usa o ícone padrão do app/terminal.
		done <- d.send(clean(n.Title, 80), clean(n.Body, 240), "")
	}()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("notify: enviar: %w", err)
		}
		return nil
	case <-ctx.Done():
		return fmt.Errorf("notify: enviar: %w", ctx.Err())
	}
}

// clean deixa o texto curto e sem quebras, como os servidores de
// notificação esperam.
func clean(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > limit {
		s = string(r[:limit-1]) + "…"
	}
	return s
}
