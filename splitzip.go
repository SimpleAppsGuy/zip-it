package main

import (
	"bufio"
	"compress/flate"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"time"
)

// SplitZipWriter writes a standard split (spanned) ZIP archive,
// byte-compatible with Samsung My Files / Info-ZIP and with the Zip It
// Android app: one logical byte stream chopped into fixed-size parts.
// Part 1 starts with split signature PK\x07\x08; central directory
// entries carry disk number + disk-relative offsets.
// Entries are deflate level 0 (stored) with data descriptors.
type SplitZipWriter struct {
	partSize int64
	openPart func(index int) (*os.File, error)
	out      *bufio.Writer
	file     *os.File
	disk     int
	diskPos  int64
	finished bool
	entries  []entry
}

type entry struct {
	name       []byte
	dosTime    uint16
	dosDate    uint16
	crc        uint32
	csize      int64
	usize      int64
	diskStart  int
	localOff   int64
	zip64      bool
}

const zip64Limit = 0xFFFFFFFF

func NewSplitZipWriter(partSize int64, openPart func(int) (*os.File, error)) (*SplitZipWriter, error) {
	if partSize < 1024 {
		return nil, fmt.Errorf("part size too small")
	}
	w := &SplitZipWriter{partSize: partSize, openPart: openPart, disk: -1}
	if err := w.nextPart(); err != nil {
		return nil, err
	}
	if err := w.writeInt(0x08074b50); err != nil { // split signature
		return nil, err
	}
	return w, nil
}

func (w *SplitZipWriter) nextPart() error {
	if w.out != nil {
		if err := w.out.Flush(); err != nil {
			return err
		}
		if err := w.file.Close(); err != nil {
			return err
		}
	}
	w.disk++
	if w.disk > 0xFFFE {
		return fmt.Errorf("too many parts")
	}
	f, err := w.openPart(w.disk)
	if err != nil {
		return err
	}
	w.file = f
	w.out = bufio.NewWriterSize(f, 65536)
	w.diskPos = 0
	return nil
}

func (w *SplitZipWriter) write(b []byte) error {
	for len(b) > 0 {
		room := w.partSize - w.diskPos
		if room == 0 {
			if err := w.nextPart(); err != nil {
				return err
			}
			room = w.partSize
		}
		n := int64(len(b))
		if n > room {
			n = room
		}
		if _, err := w.out.Write(b[:n]); err != nil {
			return err
		}
		w.diskPos += n
		b = b[n:]
	}
	return nil
}

func (w *SplitZipWriter) writeShort(v uint16) error {
	var b [2]byte
	binary.LittleEndian.PutUint16(b[:], v)
	return w.write(b[:])
}
func (w *SplitZipWriter) writeInt(v uint32) error {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	return w.write(b[:])
}
func (w *SplitZipWriter) writeLong(v uint64) error {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], v)
	return w.write(b[:])
}

func dosDateTime(t time.Time) (uint16, uint16) {
	if t.Year() < 1980 {
		t = time.Date(1980, 1, 1, 0, 0, 0, 0, t.Location())
	}
	date := uint16((t.Year()-1980)<<9 | int(t.Month())<<5 | t.Day())
	tm := uint16(t.Hour()<<11 | t.Minute()<<5 | t.Second()/2)
	return tm, date
}

func (w *SplitZipWriter) AddEntry(name string, r io.Reader, mod time.Time, expectedSize int64) error {
	if w.finished {
		return fmt.Errorf("already finished")
	}
	if w.diskPos == w.partSize {
		if err := w.nextPart(); err != nil {
			return err
		}
	}
	e := entry{name: []byte(name), diskStart: w.disk, localOff: w.diskPos, zip64: expectedSize >= zip64Limit}
	e.dosTime, e.dosDate = dosDateTime(mod)

	ver := uint16(20)
	if e.zip64 {
		ver = 45
	}
	steps := []func() error{
		func() error { return w.writeInt(0x04034b50) },
		func() error { return w.writeShort(ver) },
		func() error { return w.writeShort(0x0808) }, // data descriptor + UTF-8
		func() error { return w.writeShort(8) },      // deflate
		func() error { return w.writeShort(e.dosTime) },
		func() error { return w.writeShort(e.dosDate) },
		func() error { return w.writeInt(0) },
		func() error { return w.writeInt(0) },
		func() error { return w.writeInt(0) },
		func() error { return w.writeShort(uint16(len(e.name))) },
	}
	for _, s := range steps {
		if err := s(); err != nil {
			return err
		}
	}
	if e.zip64 {
		if err := w.writeShort(20); err != nil {
			return err
		}
		if err := w.write(e.name); err != nil {
			return err
		}
		if err := w.writeShort(0x0001); err != nil {
			return err
		}
		if err := w.writeShort(16); err != nil {
			return err
		}
		if err := w.writeLong(0); err != nil {
			return err
		}
		if err := w.writeLong(0); err != nil {
			return err
		}
	} else {
		if err := w.writeShort(0); err != nil {
			return err
		}
		if err := w.write(e.name); err != nil {
			return err
		}
	}

	crc := crc32.NewIEEE()
	// counting writer into the split stream
	cw := &countWriter{w: w}
	fw, err := flate.NewWriter(cw, flate.NoCompression)
	if err != nil {
		return err
	}
	buf := make([]byte, 65536)
	for {
		n, rerr := r.Read(buf)
		if n > 0 {
			crc.Write(buf[:n])
			e.usize += int64(n)
			if _, err := fw.Write(buf[:n]); err != nil {
				return err
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if err := fw.Close(); err != nil {
		return err
	}
	e.csize = cw.n
	e.crc = crc.Sum32()
	if e.usize >= zip64Limit || e.csize >= zip64Limit {
		e.zip64 = true
	}
	if err := w.writeInt(0x08074b50); err != nil { // data descriptor
		return err
	}
	if err := w.writeInt(e.crc); err != nil {
		return err
	}
	if e.zip64 {
		if err := w.writeLong(uint64(e.csize)); err != nil {
			return err
		}
		if err := w.writeLong(uint64(e.usize)); err != nil {
			return err
		}
	} else {
		if err := w.writeInt(uint32(e.csize)); err != nil {
			return err
		}
		if err := w.writeInt(uint32(e.usize)); err != nil {
			return err
		}
	}
	w.entries = append(w.entries, e)
	return nil
}

type countWriter struct {
	w *SplitZipWriter
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	if err := c.w.write(p); err != nil {
		return 0, err
	}
	c.n += int64(len(p))
	return len(p), nil
}

func (w *SplitZipWriter) Finish() (int, error) {
	if w.finished {
		return 0, fmt.Errorf("already finished")
	}
	w.finished = true
	if w.diskPos == w.partSize {
		if err := w.nextPart(); err != nil {
			return 0, err
		}
	}
	cdDisk := w.disk
	cdOffset := w.diskPos
	cdStartLogical := int64(cdDisk)*w.partSize + cdOffset

	for _, e := range w.entries {
		ver := uint16(20)
		if e.zip64 {
			ver = 45
		}
		csize := uint32(e.csize)
		usize := uint32(e.usize)
		if e.zip64 {
			csize = zip64Limit
			usize = zip64Limit
		}
		extra := uint16(0)
		if e.zip64 {
			extra = 28
		}
		seq := []func() error{
			func() error { return w.writeInt(0x02014b50) },
			func() error { return w.writeShort(ver) },
			func() error { return w.writeShort(ver) },
			func() error { return w.writeShort(0x0808) },
			func() error { return w.writeShort(8) },
			func() error { return w.writeShort(e.dosTime) },
			func() error { return w.writeShort(e.dosDate) },
			func() error { return w.writeInt(e.crc) },
			func() error { return w.writeInt(csize) },
			func() error { return w.writeInt(usize) },
			func() error { return w.writeShort(uint16(len(e.name))) },
			func() error { return w.writeShort(extra) },
			func() error { return w.writeShort(0) },
			func() error { return w.writeShort(uint16(e.diskStart)) },
			func() error { return w.writeShort(0) },
			func() error { return w.writeInt(0) },
			func() error { return w.writeInt(uint32(e.localOff)) },
			func() error { return w.write(e.name) },
		}
		for _, s := range seq {
			if err := s(); err != nil {
				return 0, err
			}
		}
		if e.zip64 {
			if err := w.writeShort(0x0001); err != nil {
				return 0, err
			}
			if err := w.writeShort(24); err != nil {
				return 0, err
			}
			if err := w.writeLong(uint64(e.usize)); err != nil {
				return 0, err
			}
			if err := w.writeLong(uint64(e.csize)); err != nil {
				return 0, err
			}
			if err := w.writeLong(uint64(e.localOff)); err != nil {
				return 0, err
			}
		}
	}
	cdSize := (int64(w.disk)*w.partSize + w.diskPos) - cdStartLogical
	if len(w.entries) > 0xFFFE {
		return 0, fmt.Errorf("too many entries")
	}
	seq := []func() error{
		func() error { return w.writeInt(0x06054b50) },
		func() error { return w.writeShort(uint16(w.disk)) },
		func() error { return w.writeShort(uint16(cdDisk)) },
		func() error { return w.writeShort(uint16(len(w.entries))) },
		func() error { return w.writeShort(uint16(len(w.entries))) },
		func() error { return w.writeInt(uint32(cdSize)) },
		func() error { return w.writeInt(uint32(cdOffset)) },
		func() error { return w.writeShort(0) },
	}
	for _, s := range seq {
		if err := s(); err != nil {
			return 0, err
		}
	}
	if err := w.out.Flush(); err != nil {
		return 0, err
	}
	if err := w.file.Close(); err != nil {
		return 0, err
	}
	w.out = nil
	return w.disk + 1, nil
}
