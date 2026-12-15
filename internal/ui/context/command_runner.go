package context

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/askpass"
	"github.com/idursun/jjui/internal/screen"
	"github.com/idursun/jjui/internal/ui/common"
)

type CommandRunner interface {
	RunCommandImmediate(args []string) ([]byte, error)
	RunCommandImmediateWithEnv(args []string, env []string) ([]byte, error)
	RunCommandImmediateWithContext(ctx context.Context, args []string, env []string) ([]byte, error)
	RunCommandStreaming(ctx context.Context, args []string) (*StreamingCommand, error)
	RunCommand(args []string, continuations ...tea.Cmd) tea.Cmd
	RunCommandWithInput(args []string, input string, continuations ...tea.Cmd) tea.Cmd
	RunInteractiveCommand(args []string, continuation tea.Cmd) tea.Cmd
}

type MainCommandRunner struct {
	Location  string
	Askpass   *askpass.Server
	idCounter atomic.Int64
}

func (a *MainCommandRunner) RunCommandImmediateWithEnv(args []string, env []string) ([]byte, error) {
	return a.RunCommandImmediateWithContext(context.Background(), args, env)
}

func (a *MainCommandRunner) RunCommandImmediateWithContext(ctx context.Context, args []string, env []string) ([]byte, error) {
	c := exec.CommandContext(ctx, "jj", args...)
	c.Dir = a.Location
	if len(env) > 0 {
		c.Env = append(os.Environ(), env...)
	}
	if output, err := c.Output(); err != nil {
		if exitError, ok := errors.AsType[*exec.ExitError](err); ok {
			return nil, stderrError(string(exitError.Stderr))
		}
		return nil, err
	} else {
		return bytes.Trim(output, "\n"), nil
	}
}

func (a *MainCommandRunner) RunCommandImmediate(args []string) ([]byte, error) {
	return a.RunCommandImmediateWithEnv(args, nil)
}

func (a *MainCommandRunner) RunCommandStreaming(ctx context.Context, args []string) (*StreamingCommand, error) {
	c := exec.CommandContext(ctx, "jj", args...)
	c.Dir = a.Location
	pipe, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	errPipe, err := c.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err = c.Start(); err != nil {
		return nil, err
	}
	return &StreamingCommand{
		ReadCloser: pipe,
		ErrPipe:    errPipe,
		cmd:        c,
		ctx:        ctx,
	}, nil
}

func (a *MainCommandRunner) runCommandWithInput(args []string, input *string, continuations []tea.Cmd) tea.Cmd {
	id := int(a.idCounter.Add(1))
	command := "jj " + strings.Join(args, " ")
	run := func() tea.Msg {
		started, cancel, env := a.Askpass.NewSubprocess(strings.Join(args, " "))
		defer cancel()
		if !slices.Contains(args, "--color") {
			args = append([]string{"--color", "always"}, args...)
		}
		c := exec.Command("jj", args...)
		c.Dir = a.Location
		c.Env = append(os.Environ(), env...)

		if input != nil {
			stdin, err := c.StdinPipe()
			if err != nil {
				return common.CommandCompletedMsg{
					ID:  id,
					Err: err,
				}
			}
			go func() {
				defer stdin.Close()
				io.WriteString(stdin, *input)
			}()
		}

		var output bytes.Buffer
		c.Stderr = &output
		if err := c.Start(); err != nil {
			return common.CommandCompletedMsg{
				ID:  id,
				Err: err,
			}
		}
		started(c.Process.Pid)

		err := c.Wait()
		if err != nil {
			if _, ok := errors.AsType[*exec.ExitError](err); ok {
				err = stderrError(output.String())
			}
		}
		completed := common.CommandCompletedMsg{ID: id, Output: screen.StripLabels(output.String()), Err: err}
		if err != nil {
			return completed
		}
		// continuations run only after a successful command
		return tea.Sequence(append([]tea.Cmd{func() tea.Msg { return completed }}, continuations...)...)()
	}
	return tea.Batch(
		func() tea.Msg {
			return common.CommandRunningMsg{ID: id, Command: command}
		},
		run,
	)
}

func (a *MainCommandRunner) RunCommandWithInput(args []string, input string, continuations ...tea.Cmd) tea.Cmd {
	return a.runCommandWithInput(args, &input, continuations)
}

func (a *MainCommandRunner) RunCommand(args []string, continuations ...tea.Cmd) tea.Cmd {
	return a.runCommandWithInput(args, nil, continuations)
}

func (a *MainCommandRunner) RunInteractiveCommand(args []string, continuation tea.Cmd) tea.Cmd {
	c := exec.Command("jj", args...)
	errBuffer := &bytes.Buffer{}
	c.Stderr = errBuffer
	c.Dir = a.Location
	return tea.ExecProcess(c, func(err error) tea.Msg {
		if err != nil {
			return common.CommandCompletedMsg{Err: stderrError(errBuffer.String())}
		}
		if continuation != nil {
			return continuation()
		}
		return nil
	})
}

// stderrError turns jj's stderr into an error, removing the labels that
// `--color=debug` adds.
func stderrError(stderr string) error {
	return errors.New(screen.StripLabels(stderr))
}

type StreamingCommand struct {
	io.ReadCloser
	ErrPipe io.ReadCloser
	cmd     *exec.Cmd
	ctx     context.Context
	once    sync.Once
}

func (c *StreamingCommand) Close() error {
	var err error
	c.once.Do(func() {
		log.Println("closing streaming command")
		pipeErr := c.ReadCloser.Close()
		if c.cmd == nil {
			err = pipeErr
			return
		}

		if c.ctx.Err() != nil {
			log.Println("killing process due to context cancellation")
			if killErr := c.cmd.Process.Kill(); killErr != nil {
				err = killErr
				return
			}
		}

		log.Println("waiting for command to finish")
		err = c.cmd.Wait()
		if err != nil && (c.ctx.Err() != nil || errors.Is(err, os.ErrClosed)) {
			err = nil
		}

		if pipeErr != nil && err == nil {
			err = pipeErr
		}
	})
	return err
}

func (c *StreamingCommand) Wait() error {
	return c.cmd.Wait()
}
