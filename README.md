# o0O

`o0O` is a tiny esoteric language where the only tokens are `o`, `0`, and `O`.

## Source format

- Programs are newline-separated instructions.
- Each non-empty line must contain only `o`, `0`, `O`.
- No spaces, tabs, or other characters are allowed.

## Trit mapping

The language treats tokens as base-3 digits (trits):

- `o` => `0`
- `0` => `1`
- `O` => `2`

## Instructions

Each line starts with a 3-token opcode.

- `ooo<literal>`: print a packed string literal.
  - The literal is encoded as 6 trits per byte (big-endian base-3).
  - Every 6-token chunk must decode to `0..255`.
- `oo0<number>`: push base-3 integer onto stack.
- `ooO`: pop two values, push `(a+b) mod 256`.
- `o0o`: pop one value and print it as a byte.
- `o00`: duplicate top stack value.
- `o0O`: halt immediately.

## Example

Run:

```bash
go run . helloworld.o0O
```

Output:

```text
Hello0O world!
```
