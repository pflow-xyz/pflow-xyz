package leancert

// Remote checking: the server that takes a request (pflow.dev) generates the
// file to answer at once, but runs no Lean. It queues a Job, which holds the
// net and the properties, never Lean source; a worker on another machine
// pulls the job, writes the file again with its own copy of this codegen,
// refuses it unless the bytes hash to the same sha256 the server got, lints
// it, and only then runs the kernel. So no Lean text crosses the wire, and
// a worker never runs a file its own codegen did not write.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/pflow-xyz/go-pflow/verify"
)

// Bounds on a job, checked by the server when it queues one and again by the
// worker before it generates anything.
const (
	MaxJobNetBytes   = 256 << 10 // the net document, as JSON
	MaxJobProperties = 50
	MaxJobStates     = 20000 // the explicit search, as pflow_verify's cap
	MaxJobPlaces     = 500
	MaxJobTrans      = 500
	MaxJobArcs       = 4000
	MaxJobIDBytes    = 128     // a place or transition id
	MaxJobSource     = 2 << 20 // the generated file
)

// JobSpec is what a worker needs to write the file itself.
type JobSpec struct {
	Net        json.RawMessage   `json:"net"`
	Properties []verify.Property `json:"properties"`
	MaxStates  int               `json:"max_states"`
	Mathlib    bool              `json:"mathlib"`
	Version    string            `json:"version"`  // LibraryVersion of the codegen that wrote SourceSHA
	Requires   string            `json:"requires"` // core or verify
	SourceSHA  string            `json:"source_sha256"`
}

// SourceKey names a generated file: the hex sha256 of its bytes. The file
// names the pflow-lean version it targets, so the key does too.
func SourceKey(src string) string {
	h := sha256.Sum256([]byte(src))
	return hex.EncodeToString(h[:])
}

var hexKey = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ValidKey reports whether s is a job key (a hex sha256).
func ValidKey(s string) bool { return hexKey.MatchString(s) }

// NewJobSpec builds the spec for a file Generate just wrote.
func NewJobSpec(doc map[string]any, props []verify.Property, opt Options, res *Result) (*JobSpec, error) {
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	s := &JobSpec{Net: raw, Properties: props, MaxStates: opt.MaxStates, Mathlib: opt.Mathlib,
		Version: LibraryVersion, Requires: res.Requires, SourceSHA: SourceKey(res.LeanSource)}
	if len(res.LeanSource) > MaxJobSource {
		return nil, fmt.Errorf("the Lean file is %d bytes, over the %d a remote check takes", len(res.LeanSource), MaxJobSource)
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return s, nil
}

// Validate checks the bounds: the net's size and shape, the property count,
// the search budget, and that the key is a sha256.
func (s *JobSpec) Validate() error {
	if len(s.Net) == 0 || len(s.Net) > MaxJobNetBytes {
		return fmt.Errorf("net: 1 to %d bytes of JSON", MaxJobNetBytes)
	}
	if len(s.Properties) == 0 || len(s.Properties) > MaxJobProperties {
		return fmt.Errorf("properties: 1 to %d", MaxJobProperties)
	}
	if s.MaxStates < 0 || s.MaxStates > MaxJobStates {
		return fmt.Errorf("max_states: at most %d", MaxJobStates)
	}
	if !ValidKey(s.SourceSHA) {
		return errors.New("source_sha256: a hex sha256")
	}
	if s.Requires != RequiresCore && s.Requires != RequiresVerify {
		return errors.New("requires: core or verify")
	}
	var doc struct {
		Places      map[string]json.RawMessage `json:"places"`
		Transitions map[string]json.RawMessage `json:"transitions"`
		Arcs        []json.RawMessage          `json:"arcs"`
	}
	if err := json.Unmarshal(s.Net, &doc); err != nil {
		return fmt.Errorf("net: %v", err)
	}
	if len(doc.Places) > MaxJobPlaces || len(doc.Transitions) > MaxJobTrans || len(doc.Arcs) > MaxJobArcs {
		return fmt.Errorf("net: at most %d places, %d transitions and %d arcs", MaxJobPlaces, MaxJobTrans, MaxJobArcs)
	}
	for id := range doc.Places {
		if len(id) > MaxJobIDBytes {
			return fmt.Errorf("net: a place id over %d bytes", MaxJobIDBytes)
		}
	}
	for id := range doc.Transitions {
		if len(id) > MaxJobIDBytes {
			return fmt.Errorf("net: a transition id over %d bytes", MaxJobIDBytes)
		}
	}
	return nil
}

// Regenerate writes the file again from the spec with this binary's codegen
// and returns it only when it is byte for byte the file the server keyed.
func (s *JobSpec) Regenerate() (string, error) {
	if err := s.Validate(); err != nil {
		return "", err
	}
	if s.Version != LibraryVersion {
		return "", fmt.Errorf("the job targets pflow-lean %s and this worker's codegen %s", s.Version, LibraryVersion)
	}
	var doc map[string]any
	if err := json.Unmarshal(s.Net, &doc); err != nil {
		return "", fmt.Errorf("net: %v", err)
	}
	res, err := Generate(doc, s.Properties, Options{MaxStates: s.MaxStates, Mathlib: s.Mathlib})
	if err != nil {
		return "", err
	}
	if got := SourceKey(res.LeanSource); got != s.SourceSHA {
		return "", fmt.Errorf("this worker's codegen wrote a different file (sha256 %s, the job's %s): the server and worker builds differ", got[:12], s.SourceSHA[:12])
	}
	if err := Lint(res.LeanSource); err != nil {
		return "", err
	}
	return res.LeanSource, nil
}

// allowedImports are the only modules a generated file may import.
var allowedImports = map[string]bool{coreModule: true, verifyModule: true}

// forbidden are Lean commands and names that run code, reach the system or
// change how the kernel is trusted. The codegen never writes them; Lint
// refuses a file that has one outside comments and «quoted names», so a hole
// in identifier escaping cannot reach the elaborator.
var forbidden = regexp.MustCompile(`(#eval|#exit|#print|#check_failure|#reduce|#synth|#exec|run_cmd|run_elab|run_meta|` +
	`\binitialize\b|\bbuiltin_initialize\b|\bunsafe\b|\bimplemented_by\b|\bextern\b|\bmacro\b|\bmacro_rules\b|\bsyntax\b|` +
	`\belab\b|\belab_rules\b|\bnotation\b|\binfix\b|\binfixl\b|\binfixr\b|\bprefix\b|\bpostfix\b|\baxiom\b|\bopaque\b|` +
	`\bset_option\b|\battribute\b|\bsorry\b|\bnative_decide\b|\bIO\b|\bSystem\b|\bLean\.|\bLake\b|\bunsafeIO\b|\bdbg_trace\b)`)

// Lint refuses a file that imports anything but pflow-lean's modules or uses
// a command that could run code. It reads the file without comments, string
// literals or «quoted names», which is where model ids and text land.
func Lint(src string) error {
	code := stripLean(src)
	for i, line := range strings.Split(code, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "import ") {
			if !allowedImports[strings.TrimSpace(strings.TrimPrefix(t, "import "))] {
				return fmt.Errorf("lint: line %d imports %q", i+1, t)
			}
			continue
		}
		if m := forbidden.FindString(line); m != "" {
			return fmt.Errorf("lint: line %d uses %q", i+1, m)
		}
	}
	return nil
}

// stripLean blanks block comments (nested), line comments, string and char
// literals and «quoted names», keeping newlines so line numbers hold.
func stripLean(src string) string {
	r := []rune(src)
	out := make([]rune, 0, len(r))
	depth := 0
	inQuote, inStr := false, false
	for i := 0; i < len(r); i++ {
		c := r[i]
		next := rune(0)
		if i+1 < len(r) {
			next = r[i+1]
		}
		keep := func(x rune) {
			if x == '\n' {
				out = append(out, '\n')
			} else {
				out = append(out, ' ')
			}
		}
		switch {
		case depth > 0:
			if c == '/' && next == '-' {
				depth++
				i++
				out = append(out, ' ', ' ')
			} else if c == '-' && next == '/' {
				depth--
				i++
				out = append(out, ' ', ' ')
			} else {
				keep(c)
			}
		case inQuote:
			if c == '»' {
				inQuote = false
				out = append(out, 'q') // a name: an identifier character
			} else {
				keep(c)
			}
		case inStr:
			if c == '\\' && next != 0 {
				i++
				out = append(out, ' ', ' ')
			} else if c == '"' {
				inStr = false
				out = append(out, ' ')
			} else {
				keep(c)
			}
		case c == '/' && next == '-':
			depth = 1
			i++
			out = append(out, ' ', ' ')
		case c == '-' && next == '-':
			for i < len(r) && r[i] != '\n' {
				i++
			}
			if i < len(r) {
				out = append(out, '\n')
			}
		case c == '«':
			inQuote = true
			out = append(out, 'q')
		case c == '"':
			inStr = true
			out = append(out, ' ')
		default:
			out = append(out, c)
		}
	}
	return string(out)
}
