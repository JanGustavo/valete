package main

import "github.com/jangustavo/valete/internal/notify"

// notifier escolhe quem avisa no desktop quando a tarefa termina:
// --no-notify e deps sem newNotifier (testes) não avisam.
func (d cliDeps) notifier(opts execOptions) notify.Notifier {
	if opts.noNotify || d.newNotifier == nil {
		return notify.Nop{}
	}
	return d.newNotifier()
}
