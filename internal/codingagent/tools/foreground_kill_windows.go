// SPDX-License-Identifier: MIT

package tools

import "os"

// interruptForeground ends the whole tree, background jobs included: Windows has no process groups and no SIGINT to send to one.
func interruptForeground(p *os.Process) { _ = killProcessGroup(p) }

// killForeground has nothing left to do after interruptForeground.
func killForeground(*os.Process) {}
