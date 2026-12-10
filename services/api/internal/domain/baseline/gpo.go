package baseline

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// ---- Group Policy registry.pol ---------------------------------------------
//
// The file Group Policy stores under Machine\registry.pol (and that
// Microsoft's security baselines ship inside each GPO backup): a "PReg"
// header, version 1, then entries [key;value;type;size;data] in UTF-16LE.
// It holds data only. Keys are relative to HKLM for the Machine file,
// which is the only one accepted (user settings don't apply to a twin's
// security posture).

var polSignature = []byte("PReg")

const (
	polSZ        = 1
	polExpandSZ  = 2
	polBinary    = 3
	polDword     = 4
	polDwordBE   = 5
	polMultiSZ   = 7
	polQword     = 11
	polMaxString = 1024 // UTF-16 code units in a key or value name
)

type polReader struct {
	b   []byte
	pos int
}

func (r *polReader) char(want rune) error {
	if r.pos+2 > len(r.b) {
		return io.ErrUnexpectedEOF
	}
	got := rune(binary.LittleEndian.Uint16(r.b[r.pos:]))
	if got != want {
		return fmt.Errorf("expected %q at byte %d", want, r.pos)
	}
	r.pos += 2
	return nil
}

func (r *polReader) str() (string, error) {
	var units []uint16
	for {
		if r.pos+2 > len(r.b) {
			return "", io.ErrUnexpectedEOF
		}
		u := binary.LittleEndian.Uint16(r.b[r.pos:])
		r.pos += 2
		if u == 0 {
			return string(utf16.Decode(units)), nil
		}
		if len(units) >= polMaxString {
			return "", errors.New("a name is too long")
		}
		units = append(units, u)
	}
}

func (r *polReader) u32() (uint32, error) {
	if r.pos+4 > len(r.b) {
		return 0, io.ErrUnexpectedEOF
	}
	v := binary.LittleEndian.Uint32(r.b[r.pos:])
	r.pos += 4
	return v, nil
}

func parseRegistryPol(raw []byte) (Plan, error) {
	if len(raw) < 8 || !bytes.Equal(raw[:4], polSignature) {
		return Plan{}, invalid("not a registry.pol file (no PReg header)")
	}
	if v := binary.LittleEndian.Uint32(raw[4:8]); v != 1 {
		return Plan{}, invalid("unsupported registry.pol version %d", v)
	}
	r := &polReader{b: raw, pos: 8}
	b := newBuilder(FormatRegistryPol, true)
	for n := 1; r.pos < len(raw); n++ {
		if n > maxEntries {
			return Plan{}, invalid("the file has more than %d entries", maxEntries)
		}
		origin := fmt.Sprintf("entry %d", n)
		e, err := r.entry()
		if err != nil {
			return Plan{}, invalid("registry.pol is damaged at %s: %s", origin, err.Error())
		}
		e.admit(b, origin)
	}
	return b.finish(), nil
}

type polEntry struct {
	key, value string
	typ        uint32
	data       []byte
}

func (r *polReader) entry() (polEntry, error) {
	var e polEntry
	var err error
	if err = r.char('['); err != nil {
		return e, err
	}
	if e.key, err = r.str(); err != nil {
		return e, err
	}
	if err = r.char(';'); err != nil {
		return e, err
	}
	if e.value, err = r.str(); err != nil {
		return e, err
	}
	if err = r.char(';'); err != nil {
		return e, err
	}
	if e.typ, err = r.u32(); err != nil {
		return e, err
	}
	if err = r.char(';'); err != nil {
		return e, err
	}
	size, err := r.u32()
	if err != nil {
		return e, err
	}
	if err = r.char(';'); err != nil {
		return e, err
	}
	if int64(size) > int64(len(r.b)-r.pos) {
		return e, io.ErrUnexpectedEOF
	}
	e.data = r.b[r.pos : r.pos+int(size)]
	r.pos += int(size)
	return e, r.char(']')
}

func (e polEntry) admit(b *builder, origin string) {
	path := `HKLM\` + strings.Trim(e.key, `\`)
	desc := path + `\` + e.value
	lower := strings.ToLower(e.value)
	switch {
	case e.value == "":
		b.skip(origin, path, "creates an empty key only; there is no value to apply")
		return
	case strings.HasPrefix(lower, "**del."):
		name := e.value[len("**del."):]
		b.admit(candidate{setting: protocol.Setting{Op: protocol.OpRegistryDelete, Path: path, Name: name}, label: fmt.Sprintf(`Delete %s\%s`, path, name), origin: origin})
		return
	case strings.HasPrefix(e.value, "**"):
		b.skip(origin, desc, "a Group Policy instruction to delete or protect several values at once is not applied; list the values instead")
		return
	}
	s := protocol.Setting{Op: protocol.OpRegistrySet, Path: path, Name: e.value}
	switch e.typ {
	case polDword, polDwordBE:
		if len(e.data) != 4 {
			b.skip(origin, desc, "a REG_DWORD value that is not 4 bytes long")
			return
		}
		v := binary.LittleEndian.Uint32(e.data)
		if e.typ == polDwordBE {
			v = binary.BigEndian.Uint32(e.data)
		}
		s.Type, s.Value = "REG_DWORD", fmt.Sprintf("0x%x", v)
	case polQword:
		if len(e.data) != 8 {
			b.skip(origin, desc, "a REG_QWORD value that is not 8 bytes long")
			return
		}
		s.Type, s.Value = "REG_QWORD", fmt.Sprintf("0x%x", binary.LittleEndian.Uint64(e.data))
	case polSZ, polExpandSZ:
		if len(e.data)%2 != 0 {
			b.skip(origin, desc, "a text value with an odd number of bytes")
			return
		}
		units := make([]uint16, 0, len(e.data)/2)
		for i := 0; i+1 < len(e.data); i += 2 {
			units = append(units, binary.LittleEndian.Uint16(e.data[i:]))
		}
		for len(units) > 0 && units[len(units)-1] == 0 {
			units = units[:len(units)-1]
		}
		s.Type, s.Value = "REG_SZ", string(utf16.Decode(units))
		if e.typ == polExpandSZ {
			s.Type = "REG_EXPAND_SZ"
		}
	case polBinary:
		s.Type, s.Value = "REG_BINARY", hex.EncodeToString(e.data)
	case polMultiSZ:
		b.skip(origin, desc, "multi-string (REG_MULTI_SZ) values are not applied to twins yet")
		return
	default:
		b.skip(origin, desc, fmt.Sprintf("registry value type %d is not supported", e.typ))
		return
	}
	b.admit(candidate{setting: s, label: describe(s), origin: origin})
}

// ---- auditpol backup (audit.csv) -------------------------------------------
//
// "auditpol /backup" output, which Group Policy also stores as
// Machine\Microsoft\Windows NT\Audit\audit.csv: one row per subcategory
// with its GUID and a Setting Value of 0 (none), 1 (success), 2 (failure)
// or 3 (both). Rows without a subcategory GUID (global object access
// auditing, "Option:" switches) are not applied.

func parseAuditCSV(raw []byte) (Plan, error) {
	text, err := decodeText(raw)
	if err != nil {
		return Plan{}, err
	}
	cr := csv.NewReader(strings.NewReader(text))
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = false
	header, err := cr.Read()
	if err != nil {
		return Plan{}, invalid("not a CSV file: %s", clip(err.Error(), 120))
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	gi, ok1 := col["subcategory guid"]
	vi, ok2 := col["setting value"]
	ni, hasName := col["subcategory"]
	if !ok1 || !ok2 {
		return Plan{}, invalid("not an audit policy backup: the header needs \"Subcategory GUID\" and \"Setting Value\" columns")
	}
	b := newBuilder(FormatAuditCSV, true)
	for line := 2; ; line++ {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Plan{}, invalid("the CSV is damaged near line %d", line)
		}
		if line > maxEntries {
			return Plan{}, invalid("the file has more than %d rows", maxEntries)
		}
		origin := fmt.Sprintf("line %d", line)
		field := func(i int) string {
			if i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		name := ""
		if hasName {
			name = field(ni)
		}
		guid := field(gi)
		if guid == "" {
			b.skip(origin, clip(strings.Join(rec, ","), 120), "not an audit subcategory (global object access auditing and audit options are not applied)")
			continue
		}
		id, ok := auditGUID(guid)
		if !ok {
			b.skip(origin, name, "the subcategory GUID is not valid")
			continue
		}
		v := field(vi)
		switch v {
		case "0", "1", "2", "3":
		default:
			b.skip(origin, name, "the setting value must be 0, 1, 2 or 3")
			continue
		}
		s := protocol.Setting{Op: protocol.OpAuditPolicy, Name: id, Value: v}
		label := describe(s)
		if name != "" && !strings.HasSuffix(id, auditGUIDSuffix) {
			label = fmt.Sprintf("Audit %s: %s", name, map[string]string{"0": "no auditing", "1": "success", "2": "failure", "3": "success and failure"}[v])
		}
		b.admit(candidate{setting: s, label: label, origin: origin})
	}
	return b.finish(), nil
}

// decodeText reads UTF-8 (with or without a BOM) or UTF-16LE with a BOM.
func decodeText(raw []byte) (string, error) {
	if bytes.HasPrefix(raw, []byte{0xff, 0xfe}) {
		body := raw[2:]
		if len(body)%2 != 0 {
			return "", invalid("the file is not valid UTF-16 text")
		}
		units := make([]uint16, len(body)/2)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(body[2*i:])
		}
		return string(utf16.Decode(units)), nil
	}
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(raw) {
		return "", invalid("the file is not UTF-8 or UTF-16 text")
	}
	return string(raw), nil
}
