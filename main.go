package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

type interpreter struct {
	stack []int
	out   io.Writer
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

	vm := interpreter{out: os.Stdout}
	if err := vm.run(string(source)); err != nil {
		fmt.Fprintf(os.Stderr, "o0O error: %v\n", err)
		os.Exit(1)
	}
}

func (vm *interpreter) run(source string) error {
	lines := strings.Split(source, "\n")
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

		op := line[:3]
		arg := line[3:]

		switch op {
		case "ooo":
			lit, err := decodePackedBytes(arg)
			if err != nil {
				return fmt.Errorf("line %d: %w", lineNo, err)
			}
			if _, err := vm.out.Write(lit); err != nil {
				return fmt.Errorf("line %d: write output: %w", lineNo, err)
			}
		case "oo0":
			n, err := decodeTritNumber(arg)
			if err != nil {
				return fmt.Errorf("line %d: %w", lineNo, err)
			}
			vm.stack = append(vm.stack, n)
		case "ooO":
			if len(vm.stack) < 2 {
				return fmt.Errorf("line %d: ooO needs 2 stack values", lineNo)
			}
			b := vm.pop()
			a := vm.pop()
			vm.stack = append(vm.stack, (a+b)&0xFF)
		case "o0o":
			if len(vm.stack) < 1 {
				return fmt.Errorf("line %d: o0o needs 1 stack value", lineNo)
			}
			if _, err := fmt.Fprintf(vm.out, "%c", byte(vm.pop())); err != nil {
				return fmt.Errorf("line %d: write output: %w", lineNo, err)
			}
		case "o00":
			if len(vm.stack) < 1 {
				return fmt.Errorf("line %d: o00 needs 1 stack value", lineNo)
			}
			vm.stack = append(vm.stack, vm.stack[len(vm.stack)-1])
		case "o0O":
			return nil
		default:
			return fmt.Errorf("line %d: unknown opcode %q", lineNo, op)
		}
	}
	return nil
}

func (vm *interpreter) pop() int {
	last := len(vm.stack) - 1
	v := vm.stack[last]
	vm.stack = vm.stack[:last]
	return v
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
