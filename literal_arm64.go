package main

//go:noescape
func literalStarts(data *byte, blocks int, pattern uint64, dst *uint32, offset, start int) int

func init() {
	maskBlocks = literalStarts
}
