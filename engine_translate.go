package main

import (
	"encoding/binary"
	"io"
	"os"
)

func translation(base byte) [256]byte {
	var table [256]byte
	for i := range table {
		c := byte(i)

		table[i] = c
		if lower := c | 0x20; lower >= 'a' && lower <= 'z' {
			table[i] = lower - 'a' + base
		}
	}

	return table
}

var uppercase = translation('A')
var lowercase = translation('a')

func translate(data []byte, base byte) {
	table := &uppercase
	if base == 'a' {
		table = &lowercase
	}

	// Compare eight independent seven-bit lanes against 'a' and 'z'.
	// Neither addition can carry across bytes. Suppress high-bit input
	// lanes so arbitrary binary data and UTF-8 pass through unchanged.
	const ones uint64 = 0x0101010101010101

	var target uint64
	if base == 'a' {
		target = ones * 0x20
	}

	for len(data) >= 8 {
		word := binary.LittleEndian.Uint64(data)
		folded := (word & (ones * 0x7f)) | ones*0x20
		letters := (folded + ones*0x1f) &^ (folded + ones*0x05) &^ word & (ones * 0x80)
		word ^= (word ^ target) & (letters >> 2)
		binary.LittleEndian.PutUint64(data, word)
		data = data[8:]
	}

	for i, b := range data {
		data[i] = table[b]
	}
}

// A series of ASCII case conversions has the effect of its last operation.
// Process bytes directly to preserve arbitrary records and final newlines.
func copyTranslated(input *os.File, output io.Writer, ops []operation) error {
	var err error
	if len(ops) == 0 {
		_, err = io.Copy(output, input)
	} else {
		buf := make([]byte, 256<<10)
		for {
			n, e := input.Read(buf)
			if n > 0 {
				translate(buf[:n], ops[len(ops)-1].Delim)

				if _, err = output.Write(buf[:n]); err != nil {
					break
				}
			}

			if e != nil {
				if e != io.EOF {
					err = e
				}

				break
			}
		}
	}

	return err
}
