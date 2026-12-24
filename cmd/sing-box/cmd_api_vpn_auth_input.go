package main

import (
	"context"
	"os"
	"slices"
	"strconv"
	"strings"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"
	E "github.com/sagernet/sing/common/exceptions"

	"golang.org/x/term"
)

var authInputIsTerminal = term.IsTerminal(int(os.Stdin.Fd())) && stderrIsTerminal

type interactiveReadResult struct {
	line string
	err  error
}

type interactiveReadRequest struct {
	hidden bool
	result chan interactiveReadResult
}

func readInteractiveInput(requests <-chan interactiveReadRequest) {
	for request := range requests {
		line, err := readTerminalLine(request.hidden)
		request.result <- interactiveReadResult{line: line, err: err}
	}
}

func readTerminalLine(hidden bool) (string, error) {
	if hidden {
		line, err := term.ReadPassword(int(os.Stdin.Fd()))
		os.Stderr.WriteString("\n")
		if err != nil {
			return "", err
		}
		return string(line), nil
	}
	var builder strings.Builder
	buffer := make([]byte, 1)
	for {
		n, err := os.Stdin.Read(buffer)
		if n > 0 {
			if buffer[0] == '\n' {
				break
			}
			builder.WriteByte(buffer[0])
		}
		if err != nil {
			if builder.Len() == 0 {
				return "", err
			}
			break
		}
	}
	return strings.TrimSuffix(builder.String(), "\r"), nil
}

type authPrompter struct {
	ctx     context.Context
	input   chan<- interactiveReadRequest
	pending chan interactiveReadResult
	link    *daemon.VPNAuthURL
}

func (p *authPrompter) read(prompt string, hidden bool) (string, error) {
	select {
	case <-p.pending:
		p.pending = nil
	default:
	}
	if p.pending == nil {
		result := make(chan interactiveReadResult, 1)
		select {
		case p.input <- interactiveReadRequest{hidden: hidden, result: result}:
			p.pending = result
		case <-p.ctx.Done():
			return "", context.Cause(p.ctx)
		}
	}
	os.Stderr.WriteString(prompt)
	select {
	case value := <-p.pending:
		p.pending = nil
		return value.line, value.err
	case <-p.ctx.Done():
		return "", context.Cause(p.ctx)
	}
}

func (p *authPrompter) promptText(label string, value string, hidden bool) (string, error) {
	prompt := strings.TrimSuffix(label, ":")
	if value != "" {
		if hidden {
			prompt += " (unchanged)"
		} else {
			prompt += " [" + value + "]"
		}
	}
	line, err := p.read(prompt+": ", hidden)
	if err != nil {
		return "", err
	}
	if line == "" {
		return value, nil
	}
	return line, nil
}

func (p *authPrompter) promptConfirm(prompt string) (bool, error) {
	line, err := p.read(prompt, false)
	if err != nil {
		return false, err
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "y", "yes":
		return true, nil
	default:
		return false, nil
	}
}

func writeAuthLine(message string) {
	os.Stderr.WriteString(message + "\n")
}

func writeAuthError(command string, message string) {
	os.Stderr.WriteString(command + ": " + message + "\n")
}

func writeAuthHeader(endpointTag string, title string) {
	os.Stderr.WriteString("\n" + endpointTag + ": " + title + "\n")
}

func writeAuthBanner(banner string) {
	var output strings.Builder
	for line := range strings.SplitSeq(strings.ReplaceAll(banner, "\r\n", "\n"), "\n") {
		output.WriteString("  " + line + "\n")
	}
	os.Stderr.WriteString(output.String())
}

func (p *authPrompter) promptField(field *daemon.VPNAuthFormField) (string, error) {
	switch field.Kind {
	case C.VPNFieldKindText, C.VPNFieldKindPassword:
		return p.promptText(field.Label, field.Value, field.Kind == C.VPNFieldKindPassword)
	case C.VPNFieldKindSelect:
		return p.promptSelect(field.Label, field.Options, field.Value)
	default:
		return "", E.New("unsupported authentication field kind: ", field.Kind)
	}
}

func (p *authPrompter) promptSelect(label string, options []*daemon.VPNAuthFormChoice, defaultValue string) (string, error) {
	prompt := strings.TrimSuffix(label, ":")
	var menu strings.Builder
	menu.WriteString(prompt + ":\n")
	for index, option := range options {
		optionLabel := option.GetLabel()
		if optionLabel == "" {
			optionLabel = option.GetValue()
		}
		menu.WriteString("  " + strconv.Itoa(index+1) + ") " + optionLabel)
		if option.GetValue() == defaultValue {
			menu.WriteString("  [default]")
		}
		menu.WriteString("\n")
	}
	os.Stderr.WriteString(menu.String())
	for {
		line, err := p.read(prompt+": ", false)
		if err != nil {
			return "", err
		}
		line = strings.TrimSpace(line)
		if line == "" && defaultValue != "" {
			return defaultValue, nil
		}
		selected, parseErr := strconv.Atoi(line)
		if parseErr == nil && selected >= 1 && selected <= len(options) {
			return options[selected-1].GetValue(), nil
		}
		if slices.ContainsFunc(options, func(it *daemon.VPNAuthFormChoice) bool {
			return it.GetValue() == line
		}) {
			return line, nil
		}
		writeAuthLine("select a number between 1 and " + strconv.Itoa(len(options)))
	}
}
