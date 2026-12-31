package handlers

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"

	"github.com/creack/pty"
)

func ShellCommand() {
	fmt.Println("Shell started")

	cmd := exec.Command("bash", "-i")
	cmd.Env = append(os.Environ(),
		"TERM=vt100",
		"LINES=24",
		"COLUMNS=79",
	)

	ws := pty.Winsize{
		Cols: 79,
		Rows: 24,
	}

	ptmx, err := pty.StartWithSize(cmd, &ws)
	if err != nil {
		fmt.Printf("Shell startup failed: %v\n", err)
		comm.WriteByte(0)
		return
	}

	done := make(chan struct{})
	outputComplete := make(chan struct{}, 1)
	userCancelled := make(chan struct{}, 1)

	var workers sync.WaitGroup
	workers.Add(2)

	go func() {
		defer workers.Done()
		var b [1]byte

		for {
			select {
			case <-done:
				return
			default:
			}

			n, err := ptmx.Read(b[:])

			if n > 0 {
				select {
				case <-done:
					return
				default:
					comm.SendCharacter(b[0])
				}
			}

			if err != nil {
				outputComplete <- struct{}{}
				return
			}
		}
	}()

	go func() {
		defer workers.Done()

		for {
			select {
			case <-done:
				return
			default:
			}

			s, err := comm.ReadCharacter()
			if err != nil {
				continue
			}

			if s == "\x00" {
				userCancelled <- struct{}{}
				return
			}

			if _, err := io.WriteString(ptmx, s); err != nil {
				return
			}
		}
	}()

	cancelled := false

	select {
	case <-outputComplete:
		fmt.Println("Shell output complete")
	case <-userCancelled:
		fmt.Println("User cancelled shell")
		cancelled = true
	}

	close(done)

	if cancelled {
		_ = cmd.Process.Kill()
	}

	_ = ptmx.Close()
	workers.Wait()
	_ = cmd.Wait()

	{
		if err := comm.WriteByte(0); err != nil {
			fmt.Printf("Shell synchronization failed: %v\n", err)
		}
	}

	fmt.Println("Shell session cleaned up")
}
