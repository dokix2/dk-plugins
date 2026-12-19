package integration

import (
	"bytes"
	"context"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// No server, real credential or network is required. Even a wrapper whose
// child closes both output pipes must not leak after success or cancellation.
func testStreamCleanup(t *testing.T, m machine, ref string) {
	t.Helper()
	bin := m.file("bin/search-server")
	old := read(t, bin)
	defer write(t, bin, old, 0700)
	for _, mode := range []string{"exit", "cancel"} {
		t.Run("stdio "+mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			end := "exit 0"
			if mode == "cancel" {
				end = "wait"
			}
			pidPath := m.file("child-" + mode)
			write(t, bin, `#!/bin/sh
sleep 12 </dev/null >/dev/null 2>&1 &
printf 'protocol\n'
printf '%s\n' "$!" > "$HOME/child-`+mode+`"
`+end+"\n", 0700)
			cmd := m.command(ctx, "plugin", "invoke", ref)
			var data bytes.Buffer
			cmd.Stdout = &data
			if e := cmd.Start(); e != nil {
				t.Fatal(e)
			}
			var pid int
			for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); {
				b, _ := os.ReadFile(pidPath)
				pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
				if pid > 1 {
					break
				}
				time.Sleep(time.Millisecond * 10)
			}
			if mode == "cancel" {
				if e := cmd.Process.Signal(syscall.SIGTERM); e != nil {
					t.Error(e)
				}
			}
			e := cmd.Wait()
			if (e == nil) != (mode == "exit") || ctx.Err() != nil || pid <= 1 || data.String() != "protocol\n" {
				t.Fatal("unexpected exit or stream", e, pid, data.String())
			}
			for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
				if syscall.Kill(pid, 0) == syscall.ESRCH {
					return
				}
				if b, e := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status"); e == nil && strings.Contains(string(b), "State:\tZ") {
					return
				}
				time.Sleep(time.Millisecond * 10)
			}
			t.Fatal("stdio child outlived its provider")
		})
	}
}
