package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"syscall"

	"github.com/spf13/cobra"
)

// The payload follows a fixed header so ordinary file operators can seek and
// read to EOF without a temporary copy. New snapshots use owner-only permissions.
type snapshotHeader struct {
	Magic       [8]byte
	Size, Lines uint64
	Last        byte
	Trigrams    [8192]byte
	Digest      [32]byte
}

var snapshotMagic = [8]byte{'P', 'I', 'P', 'E', 'C', 1, 0, 0}

func trigram(b []byte) uint16 {
	return uint16((uint32(b[0])*257+uint32(b[1]))*263 + uint32(b[2]))
}

func (h *snapshotHeader) absent(pattern string) bool {
	for i := 2; i < len(pattern); i++ {
		k := trigram([]byte(pattern[i-2 : i+1]))
		if h.Trigrams[k/8]&(1<<(k%8)) == 0 {
			return true
		}
	}

	return false
}

func prepareSnapshot(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()

	var h snapshotHeader
	if _, err = out.Seek(int64(binary.Size(h)+32), io.SeekStart); err != nil {
		return err
	}

	hash := sha256.New()
	w := io.MultiWriter(out, hash)
	buf := make([]byte, 256<<10)

	carry := 0
	for {
		n, e := in.Read(buf[carry:])
		if n > 0 {
			data := buf[carry : carry+n]
			if _, err = w.Write(data); err != nil {
				return err
			}

			h.Lines += uint64(bytes.Count(data, []byte{'\n'}))
			h.Size += uint64(n)
			h.Last = data[n-1]

			end := carry + n
			for i := 2; i < end; i++ {
				k := trigram(buf[i-2 : i+1])
				h.Trigrams[k/8] |= 1 << (k % 8)
			}

			carry = min(end, 2)
			copy(buf, buf[end-carry:end])
		}

		if e == io.EOF {
			break
		}

		if e != nil {
			return e
		}
	}

	h.Magic = snapshotMagic
	copy(h.Digest[:], hash.Sum(nil))

	raw, err := binary.Append(nil, binary.LittleEndian, h)
	if err != nil {
		return err
	}

	sum := sha256.Sum256(raw)
	if _, err = out.WriteAt(append(raw, sum[:]...), 0); err != nil {
		return err
	}

	return out.Sync()
}

type snapshot struct {
	scratch [][]uint32
	raw     bool
	mapped  []byte
	file    *os.File
	header  snapshotHeader
	offset  int64
	recent  []countResult
	session bool
	ranked  plan
	ranks   ranking
}

type countResult struct {
	pattern string
	matches uint64
}

func openSnapshot(path string, verify bool) (*snapshot, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	s := &snapshot{file: f}
	if err = s.load(verify); err != nil {
		_ = f.Close()
		return nil, err
	}

	return s, nil
}

func (s *snapshot) load(verify bool) error {
	raw := make([]byte, binary.Size(s.header))

	var sum [32]byte

	if _, err := io.ReadFull(s.file, raw); err != nil {
		return err
	}

	if _, err := io.ReadFull(s.file, sum[:]); err != nil {
		return err
	}

	st, err := s.file.Stat()
	if err != nil {
		return err
	}

	s.offset = int64(len(raw) + 32)
	if _, err = binary.Decode(raw, binary.LittleEndian, &s.header); err != nil {
		return err
	}

	if sum != sha256.Sum256(raw) || s.header.Magic != snapshotMagic || s.header.Size != uint64(st.Size()-s.offset) || s.header.Lines > s.header.Size {
		return errors.New("invalid prepared file")
	}

	if verify {
		hash := sha256.New()
		if _, err = io.Copy(hash, s.file); err != nil {
			return err
		}

		if !bytes.Equal(hash.Sum(nil), s.header.Digest[:]) {
			return errors.New("prepared data checksum mismatch")
		}
	}

	return nil
}

// Cache positive counts independent of inversion. Bound retained patterns
// even when a session receives many distinct queries.
func (s *snapshot) literalCount(op operation) (uint64, error) {
	if s.header.absent(op.Pattern) {
		return 0, nil
	}

	for i, v := range s.recent {
		if v.pattern == op.Pattern {
			s.recent = append(slices.Delete(s.recent, i, i+1), v)
			return v.matches, nil
		}
	}

	op.Invert = false

	a := accumulator{plan: plan{Sink: "count", Ops: []operation{op}}, out: bufio.NewWriter(io.Discard)}
	if err := a.readFile(s.file); err != nil {
		return 0, err
	}

	if len(op.Pattern) <= 4096 {
		if len(s.recent) == 128 {
			s.recent = slices.Delete(s.recent, 0, 1)
		}

		s.recent = append(s.recent, countResult{op.Pattern, a.count})
	}

	return a.count, nil
}

func (s *snapshot) run(p pipeline, out *os.File) error {
	if len(p.Inputs) > 0 {
		return errors.New("queries on a bound file cannot specify other inputs")
	}

	for _, stage := range p.Stages {
		if len(stage.Args) > 0 {
			return errors.New("prepared queries require native commands")
		}
	}

	if _, err := s.file.Seek(s.offset, io.SeekStart); err != nil {
		return err
	}

	if s.raw {
		if len(p.Stages) == 1 {
			stage := p.Stages[0]
			stage.mapped = s.mapped

			stage.scratch = &s.scratch
			if code := stage.run(s.file, out); code != 0 {
				return exitStatus(code)
			}

			return nil
		}
	} else if !p.Stats && len(p.Stages) == 1 {
		stage := p.Stages[0]
		// Only deterministic single-stage queries over this immutable input
		// can share a ranking. Arbitrary jq expressions can depend on time.
		if s.session && stage.Sink == "top" && (!stage.JSON || stage.MatchKey != "" || projection().MatchString(stage.Query)) {
			key := stage

			key.N, key.AllRanks, key.Labels = 0, false, nil
			if s.ranks != nil && reflect.DeepEqual(key, s.ranked) {
				a := accumulator{plan: stage, out: bufio.NewWriter(out)}
				if err := a.writeRanks(s.ranks); err != nil {
					return err
				}

				return a.out.Flush()
			}

			var ranks ranking

			stage.retain = &ranks
			if code := stage.run(s.file, out); code != 0 {
				return exitStatus(code)
			}

			s.ranked, s.ranks = key, ranks

			return nil
		}

		if stage.Sink == "count" && !stage.JSON {
			if len(stage.Ops) == 0 {
				lines := s.header.Lines
				if stage.CountRecords && s.header.Size > 0 && s.header.Last != '\n' {
					lines++
				}

				_, err := fmt.Fprintln(out, lines)

				return err
			}

			if len(stage.Ops) == 1 {
				op := stage.Ops[0]
				if op.Kind == "grep" && !op.Regex && !op.Word && !op.Only && !op.Number {
					n, err := s.literalCount(op)
					if err != nil {
						return err
					}

					if op.Invert {
						total := s.header.Lines
						if s.header.Size > 0 && s.header.Last != '\n' {
							total++
						}

						n = total - n
					}

					if _, err = fmt.Fprintln(out, n); err != nil {
						return err
					}

					if stage.CheckMatches && n == 0 {
						return exitStatus(1)
					}

					return nil
				}
			}
		}
	}

	if code := p.execute(s.file, out); code != 0 {
		return exitStatus(code)
	}

	return nil
}

func addPreparedCommands(root *cobra.Command) {
	var output, path, input string

	prep := &cobra.Command{Use: "prepare FILE -o SNAPSHOT", Short: "Create an indexed, independent input snapshot", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		if output == "" {
			return errors.New("prepare requires -o FILE")
		}

		return prepareSnapshot(args[0], output)
	}}
	prep.Flags().StringVarP(&output, "output", "o", "", "New snapshot path")

	session := &cobra.Command{Use: "session (--input FILE | --prepared SNAPSHOT)", Short: "Run one native pipeline per input line", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error {
		var s *snapshot

		if input != "" {
			f, err := os.Open(input)
			if err != nil {
				return err
			}
			defer func() { _ = f.Close() }()

			st, err := f.Stat()
			if err != nil {
				return err
			}

			if !st.Mode().IsRegular() {
				return errors.New("session input must be a regular file")
			}

			s = &snapshot{file: f, raw: true}
			if st.Size() >= 4<<20 && st.Size() < 1<<32 {
				if data, e := syscall.Mmap(int(f.Fd()), 0, int(st.Size()), syscall.PROT_READ, syscall.MAP_PRIVATE); e == nil {
					defer func() { _ = syscall.Munmap(data) }()

					s.mapped = data
				}
			}
		} else {
			var err error

			s, err = openSnapshot(path, true)
			if err != nil {
				return err
			}

			defer func() { _ = s.file.Close() }()

			s.session = true
		}

		scanner := bufio.NewScanner(os.Stdin)
		scanner.Buffer(nil, 1<<20)

		failed := false

		var (
			previous string
			cached   pipeline
		)

		for scanner.Scan() {
			query := scanner.Text()
			if query == "" {
				continue
			}

			p := cached

			var e error
			if previous != query {
				p, e = parse(query, false)
				if e == nil && len(query) <= 4096 {
					previous, cached = query, p
				}
			}

			if e == nil {
				e = s.run(p, os.Stdout)
			}

			if e != nil {
				failed = true

				var status exitStatus
				if !errors.As(e, &status) {
					fmt.Fprintln(os.Stderr, "pipec:", e)
				}
			}
		}

		if err := scanner.Err(); err != nil {
			return err
		}

		if failed {
			return exitStatus(1)
		}

		return nil
	}}
	session.Flags().StringVar(&path, "prepared", "", "Prepared file")
	session.Flags().StringVarP(&input, "input", "i", "", "Regular file to rescan without storing results")
	session.MarkFlagsMutuallyExclusive("prepared", "input")
	session.MarkFlagsOneRequired("prepared", "input")
	root.AddCommand(prep, session)
}
