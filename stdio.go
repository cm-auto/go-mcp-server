package mcp

import (
	"bufio"
	"bytes"
	"io"
)

// ServeStdio reads newline-delimited JSON-RPC messages from in and writes
// responses to out. It returns when in reaches EOF or another error occurs.
//
// Callers must not write non-protocol output (logs, diagnostics) to out;
// route those to stderr instead.
func (s *Server) ServeStdio(in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		body := append([]byte(nil), line...)

		resp := s.HandleMessage(body)
		if resp == nil {
			continue
		}
		if _, err := out.Write(append(resp, '\n')); err != nil {
			return err
		}
	}
	return scanner.Err()
}
