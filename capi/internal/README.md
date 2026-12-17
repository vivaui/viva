# Extending the C ABI

1. Keep a domain's operations, structs and constants together in `abi/<domain>.go`. For a new domain, append one `Spec` to `assemble` in `abi/spec.go`. Each slice follows registration order. Keep the existing interleaved fragments in place; do not sort by opcode. Declare structs before their users.
2. Give each operation a unique code and C constant, binding target, dispatch expression and lifetime rules. Leave `Out` empty or use a declared struct pointer or a supported scalar pointer (`float *`, `uint32_t *`, `uint64_t *`).
3. Put inline C wrappers in `capigen/helpers_<domain>.go` and append the block to `declarationHelpers` in `capigen/helpers.go`. Keep a blank line after each wrapper.
4. From the repository root, run `go run ./capi/cmd/capigen -root .` and `go test ./capi/internal/...`. Review generated diffs; never edit generated files by hand.
