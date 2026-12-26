package cli

// endInputAfterReplacement writes new_session and a prompt for an extension command in one write, then ends stdin. Pi reads both lines before the replacement runs, and exits before new_session answers; the command and the quit shutdown run on the replaced Session. Pig's queued replacement builds a Session after stdin ended.
func endInputAfterReplacement(p *rpcProcess, command string) []rpcRecord {
	p.t.Helper()
	p.send(`{"id":"n","type":"new_session"}` + "\n" + `{"id":"c","type":"prompt","message":"/` + command + `"}`)
	p.closeInput()
	return drainRPCOutput(p)
}
