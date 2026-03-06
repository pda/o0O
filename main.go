package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

type instruction struct {
	lineNo int
	text   string
}

type interpreter struct {
	stack    []int
	lastLine string
	in       *bufio.Reader
	out      io.Writer
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintf(os.Stderr, "usage: %s <program.o0O>\n", os.Args[0])
		os.Exit(2)
	}

	source, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "o0O error: read program: %v\n", err)
		os.Exit(1)
	}

	vm := interpreter{
		in:  bufio.NewReader(os.Stdin),
		out: os.Stdout,
	}
	if err := vm.run(string(source)); err != nil {
		fmt.Fprintf(os.Stderr, "o0O error: %v\n", err)
		os.Exit(1)
	}
}

func (vm *interpreter) run(source string) error {
	lines := strings.Split(source, "\n")
	program := make([]instruction, 0, len(lines))

	for i, line := range lines {
		lineNo := i + 1
		if line == "" {
			continue
		}
		if err := validateLine(line); err != nil {
			return fmt.Errorf("line %d: %w", lineNo, err)
		}
		if len(line) < 3 {
			return fmt.Errorf("line %d: instruction too short", lineNo)
		}
		program = append(program, instruction{
			lineNo: lineNo,
			text:   line,
		})
	}

	pc := 0
	for pc < len(program) {
		ins := program[pc]
		op := ins.text[:3]
		arg := ins.text[3:]
		nextPC := pc + 1

		switch op {
		case "ooo":
			lit, err := decodePackedBytes(arg)
			if err != nil {
				return fmt.Errorf("line %d: %w", ins.lineNo, err)
			}
			if _, err := vm.out.Write(lit); err != nil {
				return fmt.Errorf("line %d: write output: %w", ins.lineNo, err)
			}
		case "oo0":
			n, err := decodeTritNumber(arg)
			if err != nil {
				return fmt.Errorf("line %d: %w", ins.lineNo, err)
			}
			vm.stack = append(vm.stack, n)
		case "ooO":
			if len(vm.stack) < 2 {
				return fmt.Errorf("line %d: ooO needs 2 stack values", ins.lineNo)
			}
			b := vm.pop()
			a := vm.pop()
			vm.stack = append(vm.stack, (a+b)&0xFF)
		case "o0o":
			if len(vm.stack) < 1 {
				return fmt.Errorf("line %d: o0o needs 1 stack value", ins.lineNo)
			}
			if _, err := fmt.Fprintf(vm.out, "%c", byte(vm.pop())); err != nil {
				return fmt.Errorf("line %d: write output: %w", ins.lineNo, err)
			}
		case "o00":
			if len(vm.stack) < 1 {
				return fmt.Errorf("line %d: o00 needs 1 stack value", ins.lineNo)
			}
			vm.stack = append(vm.stack, vm.stack[len(vm.stack)-1])
		case "000":
			if len(vm.stack) < 1 {
				return fmt.Errorf("line %d: 000 needs 1 stack value", ins.lineNo)
			}
			target, err := decodeJumpTarget(arg, len(program))
			if err != nil {
				return fmt.Errorf("line %d: %w", ins.lineNo, err)
			}
			if vm.pop() == 0 {
				nextPC = target - 1
			}
		case "00o":
			target, err := decodeJumpTarget(arg, len(program))
			if err != nil {
				return fmt.Errorf("line %d: %w", ins.lineNo, err)
			}
			nextPC = target - 1
		case "00O":
			if len(vm.stack) < 2 {
				return fmt.Errorf("line %d: 00O needs 2 stack values", ins.lineNo)
			}
			b := vm.pop()
			a := vm.pop()
			vm.stack = append(vm.stack, a-b)
		case "0oo":
			line, err := vm.readLine()
			if err != nil {
				return fmt.Errorf("line %d: read input: %w", ins.lineNo, err)
			}
			vm.lastLine = line
		case "0o0":
			if _, err := io.WriteString(vm.out, vm.lastLine); err != nil {
				return fmt.Errorf("line %d: write output: %w", ins.lineNo, err)
			}
		case "0O0":
			n, err := strconv.Atoi(strings.TrimSpace(vm.lastLine))
			if err != nil {
				return fmt.Errorf("line %d: line register is not a valid decimal integer", ins.lineNo)
			}
			vm.stack = append(vm.stack, n)
		case "0OO":
			if len(vm.stack) < 1 {
				return fmt.Errorf("line %d: 0OO needs 1 stack value", ins.lineNo)
			}
			if _, err := fmt.Fprintf(vm.out, "%d", vm.pop()); err != nil {
				return fmt.Errorf("line %d: write output: %w", ins.lineNo, err)
			}
		case "o0O":
			return nil
		default:
			return fmt.Errorf("line %d: unknown opcode %q", ins.lineNo, op)
		}
		pc = nextPC
	}
	return nil
}

func (vm *interpreter) pop() int {
	last := len(vm.stack) - 1
	v := vm.stack[last]
	vm.stack = vm.stack[:last]
	return v
}

func (vm *interpreter) readLine() (string, error) {
	line, err := vm.in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	line = strings.TrimSuffix(line, "\n")
	line = strings.TrimSuffix(line, "\r")
	return line, nil
}

func validateLine(line string) error {
	for _, c := range line {
		if c != 'o' && c != '0' && c != 'O' {
			return fmt.Errorf("invalid token %q", c)
		}
	}
	return nil
}

func decodePackedBytes(payload string) ([]byte, error) {
	if len(payload)%6 != 0 {
		return nil, fmt.Errorf("string literal payload length must be a multiple of 6")
	}

	out := make([]byte, 0, len(payload)/6)
	for i := 0; i < len(payload); i += 6 {
		n := 0
		for j := 0; j < 6; j++ {
			n = n*3 + tritValue(payload[i+j])
		}
		if n > 255 {
			return nil, fmt.Errorf("literal chunk %q decodes to %d (must be <=255)", payload[i:i+6], n)
		}
		out = append(out, byte(n))
	}
	return out, nil
}

func decodeTritNumber(s string) (int, error) {
	n := 0
	for i := 0; i < len(s); i++ {
		n = n*3 + tritValue(s[i])
	}
	return n, nil
}

func decodeJumpTarget(payload string, maxTarget int) (int, error) {
	if payload == "" {
		return 0, fmt.Errorf("jump target payload is required")
	}
	target, err := decodeTritNumber(payload)
	if err != nil {
		return 0, err
	}
	if target < 1 || target > maxTarget {
		return 0, fmt.Errorf("jump target %d is out of range 1..%d", target, maxTarget)
	}
	return target, nil
}

func tritValue(c byte) int {
	switch c {
	case 'o':
		return 0
	case '0':
		return 1
	case 'O':
		return 2
	default:
		panic("tritValue called with invalid token")
	}
}
