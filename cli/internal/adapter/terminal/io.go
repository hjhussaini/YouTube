// Package terminal implements terminal input and output for the CLI.
package terminal

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// IO reads and writes terminal streams.
type IO struct {
	reader      *bufio.Reader
	out         io.Writer
	inputFD     int
	hasInputFD  bool
	interactive bool
}

// New creates an IO from in and out.
func New(in io.Reader, out io.Writer) *IO {
	io := &IO{reader: bufio.NewReader(in), out: out}
	if file, ok := in.(*os.File); ok {
		info, err := file.Stat()
		io.interactive = err == nil && info.Mode()&os.ModeCharDevice != 0
		io.inputFD = int(file.Fd())
		io.hasInputFD = true
	}
	return io
}

// ReadLine reads one line, optionally without echoing it.
func (i *IO) ReadLine(ctx context.Context, prompt string, hidden bool) (string, error) {
	if prompt != "" {
		fmt.Fprint(i.out, prompt)
	}
	type result struct {
		line string
		err  error
	}
	resultCh := make(chan result, 1)
	go func() {
		if hidden {
			if !i.hasInputFD {
				resultCh <- result{err: errors.New("hidden input requires a terminal file")}
				return
			}
			secret, err := term.ReadPassword(i.inputFD)
			fmt.Fprintln(i.out)
			if err != nil {
				resultCh <- result{err: fmt.Errorf("read hidden input: %w", err)}
				return
			}
			resultCh <- result{line: string(secret)}
			return
		}
		line, err := i.reader.ReadString('\n')
		if err != nil {
			resultCh <- result{line: line, err: err}
			return
		}
		resultCh <- result{line: line}
	}()

	select {
	case <-ctx.Done():
		fmt.Fprintln(i.out)
		return "", ctx.Err()
	case got := <-resultCh:
		if got.err != nil {
			return "", got.err
		}
		return strings.TrimRight(got.line, "\r\n"), nil
	}
}

// Print writes text to the output stream.
func (i *IO) Print(ctx context.Context, args ...any) {
	if ctx.Err() != nil {
		return
	}
	fmt.Fprint(i.out, args...)
}

// Printf writes formatted text to the output stream.
func (i *IO) Printf(ctx context.Context, format string, args ...any) {
	if ctx.Err() != nil {
		return
	}
	fmt.Fprintf(i.out, format, args...)
}

// Println writes a line to the output stream.
func (i *IO) Println(ctx context.Context, args ...any) {
	if ctx.Err() != nil {
		return
	}
	fmt.Fprintln(i.out, args...)
}

// IsInteractive reports whether input is attached to a terminal.
func (i *IO) IsInteractive(ctx context.Context) bool {
	return ctx.Err() == nil && i.interactive
}
