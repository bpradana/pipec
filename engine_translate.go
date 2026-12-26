package main

import (
	"fmt"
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

	for len(data) >= 4 {
		data[0], data[1], data[2], data[3] = table[data[0]], table[data[1]], table[data[2]], table[data[3]]
		data = data[4:]
	}

	for i, b := range data {
		data[i] = table[b]
	}
}

// A series of ASCII case conversions has the effect of its last operation.
// Process bytes directly to preserve arbitrary records and final newlines.
func copyTranslated(input, output *os.File, ops []operation) int {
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

	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	return 0
}
