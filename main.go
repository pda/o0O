package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

const wrapWidth = 40

type interpreter struct {
	stack    []int
	lastLine string
	args     []string
	in       *bufio.Reader
	out      io.Writer

	metaProgram []string
	metaPC      int
	metaCurrent string
	metaPayload string
	metaStack   []int
}

func main() {
	formatMode := flag.Bool("fmt", false, "format source file in place")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: %s [-fmt] <program.o0O> [args...]\n", os.Args[0])
		flag.PrintDefaults()
	}
	flag.Parse()

	if flag.NArg() < 1 {
		flag.Usage()
		os.Exit(2)
	}

	programPath := flag.Arg(0)
	source, err := os.ReadFile(programPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "o0O error: read program: %v\n", err)
		os.Exit(1)
	}

	if *formatMode {
		formatted, err := formatSource(string(source))
		if err != nil {
			fmt.Fprintf(os.Stderr, "o0O error: format: %v\n", err)
			os.Exit(1)
		}
		info, err := os.Stat(programPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "o0O error: stat program: %v\n", err)
			os.Exit(1)
		}
		if err := os.WriteFile(programPath, []byte(formatted), info.Mode().Perm()); err != nil {
			fmt.Fprintf(os.Stderr, "o0O error: write program: %v\n", err)
			os.Exit(1)
		}
		return
	}

	vm := interpreter{
		args: append([]string(nil), flag.Args()[1:]...),
		in:   bufio.NewReader(os.Stdin),
		out:  os.Stdout,
	}
	if err := vm.run(string(source)); err != nil {
		fmt.Fprintf(os.Stderr, "o0O error: %v\n", err)
		os.Exit(1)
	}
}

func (vm *interpreter) run(source string) error {
	program, err := parseProgram(source)
	if err != nil {
		return err
	}

	pc := 0
	for pc < len(program) {
		insNo := pc + 1
		ins := program[pc]
		op := ins[:3]
		arg := ins[3:]
		nextPC := pc + 1

		switch op {
		case "ooo":
			lit, err := decodePackedBytes(arg)
			if err != nil {
				return fmt.Errorf("instruction %d: %w", insNo, err)
			}
			if _, err := vm.out.Write(lit); err != nil {
				return fmt.Errorf("instruction %d: write output: %w", insNo, err)
			}
		case "oo0":
			n, err := decodeTritNumber(arg)
			if err != nil {
				return fmt.Errorf("instruction %d: %w", insNo, err)
			}
			vm.stack = append(vm.stack, n)
		case "ooO":
			if len(vm.stack) < 2 {
				return fmt.Errorf("instruction %d: ooO needs 2 stack values", insNo)
			}
			b := vm.pop()
			a := vm.pop()
			vm.stack = append(vm.stack, (a+b)&0xFF)
		case "o0o":
			if len(vm.stack) < 1 {
				return fmt.Errorf("instruction %d: o0o needs 1 stack value", insNo)
			}
			if _, err := fmt.Fprintf(vm.out, "%c", byte(vm.pop())); err != nil {
				return fmt.Errorf("instruction %d: write output: %w", insNo, err)
			}
		case "o00":
			if len(vm.stack) < 1 {
				return fmt.Errorf("instruction %d: o00 needs 1 stack value", insNo)
			}
			vm.stack = append(vm.stack, vm.stack[len(vm.stack)-1])
		case "oO0":
			if len(vm.stack) < 1 {
				return fmt.Errorf("instruction %d: oO0 needs 1 stack value", insNo)
			}
			vm.pop()
		case "oOO":
			if len(vm.stack) < 2 {
				return fmt.Errorf("instruction %d: oOO needs 2 stack values", insNo)
			}
			b := vm.pop()
			a := vm.pop()
			vm.stack = append(vm.stack, b, a)
		case "000":
			if len(vm.stack) < 1 {
				return fmt.Errorf("instruction %d: 000 needs 1 stack value", insNo)
			}
			target, err := decodeJumpTarget(arg, len(program))
			if err != nil {
				return fmt.Errorf("instruction %d: %w", insNo, err)
			}
			if vm.pop() == 0 {
				nextPC = target - 1
			}
		case "00o":
			target, err := decodeJumpTarget(arg, len(program))
			if err != nil {
				return fmt.Errorf("instruction %d: %w", insNo, err)
			}
			nextPC = target - 1
		case "00O":
			if len(vm.stack) < 2 {
				return fmt.Errorf("instruction %d: 00O needs 2 stack values", insNo)
			}
			b := vm.pop()
			a := vm.pop()
			vm.stack = append(vm.stack, a-b)
		case "0oo":
			line, err := vm.readLine()
			if err != nil {
				return fmt.Errorf("instruction %d: read input: %w", insNo, err)
			}
			vm.lastLine = line
		case "0o0":
			if _, err := io.WriteString(vm.out, vm.lastLine); err != nil {
				return fmt.Errorf("instruction %d: write output: %w", insNo, err)
			}
		case "0O0":
			n, err := strconv.Atoi(strings.TrimSpace(vm.lastLine))
			if err != nil {
				return fmt.Errorf("instruction %d: line register is not a valid decimal integer", insNo)
			}
			vm.stack = append(vm.stack, n)
		case "0OO":
			if len(vm.stack) < 1 {
				return fmt.Errorf("instruction %d: 0OO needs 1 stack value", insNo)
			}
			if _, err := fmt.Fprintf(vm.out, "%d", vm.pop()); err != nil {
				return fmt.Errorf("instruction %d: write output: %w", insNo, err)
			}
		case "0oO":
			if len(vm.stack) < 1 {
				return fmt.Errorf("instruction %d: 0oO needs 1 stack value", insNo)
			}
			vm.metaStack = append(vm.metaStack, vm.pop())
		case "0Oo":
			if len(vm.metaStack) < 1 {
				return fmt.Errorf("instruction %d: 0Oo needs 1 target stack value", insNo)
			}
			vm.stack = append(vm.stack, vm.metaPop())
		case "O0o":
			if len(vm.args) < 1 {
				return fmt.Errorf("instruction %d: O0o needs at least 1 program argument", insNo)
			}
			vm.lastLine = vm.args[0]
			vm.args = vm.args[1:]
		case "O00":
			n, err := decodeTritNumber(vm.metaPayload)
			if err != nil {
				return fmt.Errorf("instruction %d: %w", insNo, err)
			}
			vm.stack = append(vm.stack, n)
		case "O0O":
			lit, err := decodePackedBytes(vm.metaPayload)
			if err != nil {
				return fmt.Errorf("instruction %d: %w", insNo, err)
			}
			if _, err := vm.out.Write(lit); err != nil {
				return fmt.Errorf("instruction %d: write output: %w", insNo, err)
			}
		case "Ooo":
			path := strings.TrimSpace(vm.lastLine)
			if path == "" {
				return fmt.Errorf("instruction %d: Ooo needs a non-empty path in line register", insNo)
			}
			source, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("instruction %d: read program %q: %w", insNo, path, err)
			}
			child := interpreter{
				args: append([]string(nil), vm.args...),
				in:   vm.in,
				out:  vm.out,
			}
			if err := child.run(string(source)); err != nil {
				return fmt.Errorf("instruction %d: execute %q: %w", insNo, path, err)
			}
		case "OO0":
			path := strings.TrimSpace(vm.lastLine)
			if path == "" {
				return fmt.Errorf("instruction %d: OO0 needs a non-empty path in line register", insNo)
			}
			source, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("instruction %d: read target program %q: %w", insNo, path, err)
			}
			program, err := parseProgram(string(source))
			if err != nil {
				return fmt.Errorf("instruction %d: parse target program %q: %w", insNo, path, err)
			}
			vm.metaProgram = program
			vm.metaPC = 1
			vm.metaCurrent = ""
			vm.metaPayload = ""
			vm.metaStack = vm.metaStack[:0]
		case "OOO":
			if vm.metaPC < 1 || vm.metaPC > len(vm.metaProgram) {
				vm.stack = append(vm.stack, 0)
				vm.metaCurrent = ""
				vm.metaPayload = ""
				break
			}
			vm.metaCurrent = vm.metaProgram[vm.metaPC-1]
			vm.metaPC++
			vm.metaPayload = ""
			vm.stack = append(vm.stack, 1)
		case "OOo":
			if vm.metaCurrent == "" {
				return fmt.Errorf("instruction %d: OOo needs a fetched target instruction", insNo)
			}
			if len(vm.metaCurrent) < 3 {
				return fmt.Errorf("instruction %d: fetched target instruction is too short", insNo)
			}
			metaOp := vm.metaCurrent[:3]
			id, ok := metaOpcodeID(metaOp)
			if !ok {
				return fmt.Errorf("instruction %d: unsupported target opcode %q", insNo, metaOp)
			}
			vm.metaPayload = vm.metaCurrent[3:]
			vm.stack = append(vm.stack, id)
		case "Oo0":
			if len(vm.stack) < 1 {
				return fmt.Errorf("instruction %d: Oo0 needs 1 stack value", insNo)
			}
			target := vm.pop()
			if target < 1 || target > len(vm.metaProgram) {
				return fmt.Errorf("instruction %d: target pc %d out of range 1..%d", insNo, target, len(vm.metaProgram))
			}
			vm.metaPC = target
		case "OoO":
			if len(vm.stack) < 2 {
				return fmt.Errorf("instruction %d: OoO needs 2 stack values", insNo)
			}
			target := vm.pop()
			cond := vm.pop()
			if cond == 0 {
				if target < 1 || target > len(vm.metaProgram) {
					return fmt.Errorf("instruction %d: target pc %d out of range 1..%d", insNo, target, len(vm.metaProgram))
				}
				vm.metaPC = target
			}
		case "o0O":
			return nil
		default:
			return fmt.Errorf("instruction %d: unknown opcode %q", insNo, op)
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

func (vm *interpreter) metaPop() int {
	last := len(vm.metaStack) - 1
	v := vm.metaStack[last]
	vm.metaStack = vm.metaStack[:last]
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

func parseProgram(source string) ([]string, error) {
	compact := make([]rune, 0, len(source))
	for i, c := range source {
		switch c {
		case 'o', '0', 'O', ' ':
			compact = append(compact, c)
		case '\n', '\r':
			// Newlines are ignored completely.
		default:
			return nil, fmt.Errorf("invalid token %q at byte %d", c, i)
		}
	}

	raw := strings.Split(string(compact), " ")
	program := make([]string, 0, len(raw))
	for _, ins := range raw {
		if ins == "" {
			continue
		}
		if len(ins) < 3 {
			return nil, fmt.Errorf("instruction %d is too short", len(program)+1)
		}
		program = append(program, ins)
	}
	return program, nil
}

func formatSource(source string) (string, error) {
	program, err := parseProgram(source)
	if err != nil {
		return "", err
	}

	normalized := strings.Join(program, " ")
	if normalized == "" {
		return "", nil
	}

	var b strings.Builder
	for start := 0; start < len(normalized); {
		end := start + wrapWidth
		if end >= len(normalized) {
			b.WriteString(normalized[start:])
			b.WriteByte('\n')
			break
		}

		segment := normalized[start:end]
		if lastSpace := strings.LastIndex(segment, " "); lastSpace > 0 {
			end = start + lastSpace
		}

		b.WriteString(normalized[start:end])
		b.WriteByte('\n')
		start = end
	}

	return b.String(), nil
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

func metaOpcodeID(op string) (int, bool) {
	switch op {
	case "ooo":
		return 1, true
	case "oo0":
		return 2, true
	case "ooO":
		return 3, true
	case "o0o":
		return 4, true
	case "o00":
		return 5, true
	case "000":
		return 6, true
	case "00o":
		return 7, true
	case "00O":
		return 8, true
	case "0oo":
		return 9, true
	case "0o0":
		return 10, true
	case "0O0":
		return 11, true
	case "0OO":
		return 12, true
	case "o0O":
		return 13, true
	default:
		return 0, false
	}
}
