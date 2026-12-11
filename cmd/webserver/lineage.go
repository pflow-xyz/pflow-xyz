package main

// Lineage, licence, verdicts and marks for stored models (docs/lineage.md).
//
// Each stored net may have a model record beside it (internal/record): where it
// came from (derivedFrom, with the kind of each edge), how it was made, its
// licence and visibility, the curator's verdict and the marks pinned to its
// places and transitions, and optionally a signature. The record never goes
// inside the net, so the net's CID and shape_cid are unchanged by it.
//
// Routes:
//
//	GET  /api/lineage/{cid}   the model's tree as JSON-LD (parents, children, forks, siblings, ancestors)
//	GET  /o/{cid}/lineage     the same tree as a page (JSON-LD when the client does not ask for HTML)
//	GET  /o/{cid}/record      the model record (404 when there is none)
//	POST /o/{cid}/record      the author sets the verdict, marks, licence or a signature
//
// The server stores only Creative Commons models: a save whose record is
// private or all rights reserved is refused (record.StorableOnServer).

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/pflow-xyz/pflow-xyz/internal/auth"
	"github.com/pflow-xyz/pflow-xyz/internal/ethsig"
	"github.com/pflow-xyz/pflow-xyz/internal/record"
)

// recordStorage is the part of the store that keeps model records. FSStorage
// has it; a store without it simply has no lineage beyond the nets' parents.
type recordStorage interface {
	GetRecord(cid string) ([]byte, error)
	PutRecord(cid string, data []byte) error
	ListRecordCIDs() ([]string, error)
}

func (fs *FSStorage) GetRecord(cid string) ([]byte, error)    { return fs.store.ReadRecord(cid) }
func (fs *FSStorage) PutRecord(cid string, data []byte) error { return fs.store.SaveRecord(cid, data) }
func (fs *FSStorage) ListRecordCIDs() ([]string, error)       { return fs.store.ListRecordCIDs() }

// lineageEdge is one edge as the tree reports it. Via says where it was read:
// "record" (the model record's derivedFrom, which has a kind) or "parents"
// (the net's own sealed parents list, which has none).
type lineageEdge struct {
	CID  string `json:"cid"`
	Kind string `json:"kind,omitempty"`
	Via  string `json:"via"`
	Note string `json:"note,omitempty"`
}

// lineageIndex maps each model to the models that grew from it. It is built
// from every record and every stored net's parents on first use, and rebuilt
// after a save or a record change marks it stale.
type lineageIndex struct {
	mu       sync.Mutex
	fresh    bool
	children map[string][]lineageEdge
}

func (ix *lineageIndex) invalidate() {
	ix.mu.Lock()
	ix.fresh = false
	ix.mu.Unlock()
}

var lineageIndexes sync.Map // *Server -> *lineageIndex

func (s *Server) lineageIx() *lineageIndex {
	v, _ := lineageIndexes.LoadOrStore(s, &lineageIndex{})
	return v.(*lineageIndex)
}

// readRecord returns a stored model's record, or nil when it has none.
func (s *Server) readRecord(cid string) (*record.Record, error) {
	rs, ok := s.storage.(recordStorage)
	if !ok {
		return nil, nil
	}
	raw, err := rs.GetRecord(cid)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return record.Parse(raw)
}

func (s *Server) writeRecord(r *record.Record) error {
	rs, ok := s.storage.(recordStorage)
	if !ok {
		return errors.New("this store keeps no model records")
	}
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := rs.PutRecord(r.ModelCID, raw); err != nil {
		return err
	}
	s.lineageIx().invalidate()
	return nil
}

// netParents reads a stored net's sealed parents list.
func netParents(raw []byte) []string {
	var doc struct {
		Parents []any `json:"parents"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return nil
	}
	var out []string
	for _, p := range doc.Parents {
		if c, ok := p.(string); ok && record.IsCID(c) {
			out = append(out, c)
		}
	}
	return out
}

// parentsOf merges a model's record edges (first) with its net's parents.
func (s *Server) parentsOf(cid string, rec *record.Record, raw []byte) []lineageEdge {
	var out []lineageEdge
	seen := map[string]bool{}
	if rec != nil {
		for _, d := range rec.DerivedFrom {
			out = append(out, lineageEdge{CID: d.CID, Kind: d.Kind, Via: "record", Note: d.Note})
			seen[d.CID] = true
		}
	}
	for _, p := range netParents(raw) {
		if !seen[p] && p != cid {
			out = append(out, lineageEdge{CID: p, Via: "parents"})
			seen[p] = true
		}
	}
	return out
}

func (s *Server) childrenOf(cid string) ([]lineageEdge, error) {
	ix := s.lineageIx()
	ix.mu.Lock()
	defer ix.mu.Unlock()
	if !ix.fresh {
		children := map[string][]lineageEdge{}
		cids, err := s.storage.ListCIDs()
		if err != nil {
			return nil, err
		}
		for _, c := range cids {
			raw, err := s.storage.GetObject(c)
			if err != nil {
				continue
			}
			rec, _ := s.readRecord(c)
			if rec != nil && rec.Visibility == record.Private {
				continue
			}
			for _, e := range s.parentsOf(c, rec, raw) {
				children[e.CID] = append(children[e.CID], lineageEdge{CID: c, Kind: e.Kind, Via: e.Via, Note: e.Note})
			}
		}
		for _, es := range children {
			sort.Slice(es, func(i, j int) bool { return es[i].CID < es[j].CID })
		}
		ix.children, ix.fresh = children, true
	}
	return append([]lineageEdge(nil), ix.children[cid]...), nil
}

// lineageTree is the JSON-LD a model's lineage answers with.
func (s *Server) lineageTree(cid, base string) (map[string]any, error) {
	raw, err := s.storage.GetObject(cid)
	if err != nil {
		return nil, err
	}
	rec, err := s.readRecord(cid)
	if err != nil {
		log.Printf("lineage: record of %s: %v", cid, err)
		rec = nil
	}
	parents := s.parentsOf(cid, rec, raw)
	children, err := s.childrenOf(cid)
	if err != nil {
		return nil, err
	}

	// Ancestors, nearest first, through every edge kind; a chain stops at a
	// model this store does not hold or at a cycle.
	var ancestors []string
	seen := map[string]bool{cid: true}
	frontier := []string{}
	for _, p := range parents {
		frontier = append(frontier, p.CID)
	}
	for len(frontier) > 0 && len(ancestors) < 256 {
		next := []string{}
		for _, c := range frontier {
			if seen[c] {
				continue
			}
			seen[c] = true
			ancestors = append(ancestors, c)
			praw, err := s.storage.GetObject(c)
			if err != nil {
				continue
			}
			prec, _ := s.readRecord(c)
			for _, e := range s.parentsOf(c, prec, praw) {
				next = append(next, e.CID)
			}
		}
		frontier = next
	}

	// Descendants, every generation.
	descendants := 0
	dseen := map[string]bool{cid: true}
	queue := []string{cid}
	for len(queue) > 0 && descendants < 10000 {
		c := queue[0]
		queue = queue[1:]
		kids, _ := s.childrenOf(c)
		for _, k := range kids {
			if !dseen[k.CID] {
				dseen[k.CID] = true
				descendants++
				queue = append(queue, k.CID)
			}
		}
	}

	var forks []string
	for _, c := range children {
		if c.Kind == record.KindFork {
			forks = append(forks, c.CID)
		}
	}
	// Siblings: the other forks of this model's fork parent.
	var siblings []string
	for _, p := range parents {
		if p.Kind != record.KindFork {
			continue
		}
		kids, _ := s.childrenOf(p.CID)
		for _, k := range kids {
			if k.Kind == record.KindFork && k.CID != cid {
				siblings = append(siblings, k.CID)
			}
		}
	}

	base = strings.TrimRight(base, "/")
	describe := func(c string) map[string]any {
		m := map[string]any{"cid": c, "@id": base + "/o/" + c, "url": base + "/?cid=" + c, "lineage": base + "/o/" + c + "/lineage"}
		if b, err := s.storage.GetObject(c); err == nil {
			var d struct {
				Name string `json:"name"`
			}
			if json.Unmarshal(b, &d) == nil && d.Name != "" {
				m["name"] = d.Name
			}
		} else {
			m["stored"] = false
		}
		if r, _ := s.readRecord(c); r != nil {
			m["licenseId"] = r.License
			if r.Verdict != "" {
				m["verdict"] = r.Verdict
			}
		}
		return m
	}
	edges := func(es []lineageEdge) []any {
		out := make([]any, 0, len(es))
		for _, e := range es {
			m := describe(e.CID)
			if e.Kind != "" {
				m["kind"] = e.Kind
			}
			m["via"] = e.Via
			if e.Note != "" {
				m["note"] = e.Note
			}
			out = append(out, m)
		}
		return out
	}

	var name string
	{
		var d struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(raw, &d)
		name = d.Name
	}
	types := []any{"CreativeWork", "ns:LineageNode"}
	if len(parents) == 0 {
		types = append(types, "ns:Root")
	}
	if len(parents) > 1 {
		types = append(types, "ns:Cross")
	}
	out := map[string]any{
		"@context": []any{"https://schema.org", map[string]any{
			"prov":                "http://www.w3.org/ns/prov#",
			"ns":                  "https://ontology.pflow.xyz/ns#",
			"pflow":               "https://pflow.xyz/schema#",
			"prov:wasDerivedFrom": map[string]any{"@type": "@id"},
			"ns:forkOf":           map[string]any{"@type": "@id"},
			"ns:graftOf":          map[string]any{"@type": "@id"},
			"ns:refinementOf":     map[string]any{"@type": "@id"},
			"ns:grewFrom":         map[string]any{"@type": "@id"},
		}},
		"@id":             base + "/o/" + cid,
		"@type":           types,
		"identifier":      cid,
		"url":             base + "/?cid=" + cid,
		"parents":         edges(parents),
		"children":        edges(children),
		"forks":           nonNil(forks),
		"siblings":        nonNil(siblings),
		"ancestors":       nonNil(ancestors),
		"forkCount":       len(forks),
		"descendantCount": descendants,
		"authorship":      "Unsigned fields are what the saver said. A signature shows that a key vouched for the signed fields; it does not prove who made the model. pflow.xyz makes no authorship guarantee.",
	}
	if name != "" {
		out["name"] = name
	}
	if len(parents) > 0 {
		var derived []string
		byKind := map[string][]string{}
		for _, p := range parents {
			derived = append(derived, base+"/o/"+p.CID)
			prop := map[string]string{record.KindFork: "ns:forkOf", record.KindGraft: "ns:graftOf", record.KindRefine: "ns:refinementOf"}[p.Kind]
			if prop == "" {
				prop = "ns:grewFrom"
			}
			byKind[prop] = append(byKind[prop], base+"/o/"+p.CID)
		}
		out["prov:wasDerivedFrom"] = derived
		for k, v := range byKind {
			out[k] = v
		}
	}
	if rec == nil {
		out["licenseId"] = nil
		out["licenseNote"] = "No licence was recorded when this model was saved."
		return out, nil
	}
	out["licenseId"] = rec.License
	if u := record.LicenseURL(rec.License); u != "" {
		out["license"] = u
	}
	out["visibility"] = rec.Visibility
	for k, v := range map[string]string{"madeWith": rec.MadeWith, "author": rec.Author, "verdict": rec.Verdict, "judgedBy": rec.JudgedBy} {
		if v != "" {
			out[k] = v
		}
	}
	if len(rec.Marks) > 0 {
		out["marks"] = rec.Marks
	}
	if rec.Signature != nil {
		out["signed"] = true
		sig := map[string]any{"signedFields": rec.SignedFields()}
		for _, k := range []string{"sigType", "publicKey"} {
			if v, ok := rec.Signature[k]; ok {
				sig[k] = v
			}
		}
		out["signature"] = sig
	} else {
		out["signed"] = false
	}
	return out, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// handleLineageRoutes answers /api/lineage/{cid} and /o/{cid}/lineage and
// /o/{cid}/record. It reports whether the path was one of them.
func (s *Server) handleLineageRoutes(w http.ResponseWriter, r *http.Request) bool {
	var cid, what string
	switch {
	case strings.HasPrefix(r.URL.Path, "/api/lineage/"):
		cid, what = strings.TrimPrefix(r.URL.Path, "/api/lineage/"), "api"
	case strings.HasPrefix(r.URL.Path, "/o/") && strings.HasSuffix(r.URL.Path, "/lineage"):
		cid, what = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/o/"), "/lineage"), "page"
	case strings.HasPrefix(r.URL.Path, "/o/") && strings.HasSuffix(r.URL.Path, "/record"):
		cid, what = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/o/"), "/record"), "record"
	default:
		return false
	}
	if s.handleCORS(w, r) {
		return true
	}
	if !record.IsCID(cid) {
		http.Error(w, "not a CID", http.StatusNotFound)
		return true
	}
	if what == "record" {
		s.handleRecord(w, r, cid)
		return true
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return true
	}
	tree, err := s.lineageTree(cid, schemeHost(r))
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "Object not found", http.StatusNotFound)
			return true
		}
		log.Printf("lineage %s: %v", cid, err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return true
	}
	if what == "page" && wantsHTML(r) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Vary", "Accept")
		io.WriteString(w, lineagePage(tree))
		return true
	}
	if what == "page" {
		w.Header().Set("Vary", "Accept")
	}
	w.Header().Set("Content-Type", "application/ld+json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(tree)
	return true
}

// recordUpdate is what the author may change on a stored model's record.
// A field left out is left as it is; an empty verdict clears it.
type recordUpdate struct {
	Verdict   *string        `json:"verdict"`
	Marks     *[]record.Mark `json:"marks"`
	License   *string        `json:"license"`
	MadeWith  *string        `json:"madeWith"`
	Signature map[string]any `json:"signature"`
	Author    *string        `json:"author"`
}

func (s *Server) handleRecord(w http.ResponseWriter, r *http.Request, cid string) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		if _, err := s.storage.GetObject(cid); err != nil {
			http.Error(w, "Object not found", http.StatusNotFound)
			return
		}
		rec, err := s.readRecord(cid)
		if err != nil || rec == nil {
			http.Error(w, "This model has no record: no licence was recorded when it was saved.", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/ld+json")
		json.NewEncoder(w).Encode(rec)
		return
	case http.MethodPost:
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		http.Error(w, "Sign in to change a model's record", http.StatusUnauthorized)
		return
	}
	user, err := auth.ExtractUserFromToken(authHeader)
	if err != nil {
		http.Error(w, "Invalid authentication token", http.StatusUnauthorized)
		return
	}
	authorUser, authorID, err := s.storage.GetObjectAuthor(cid)
	if err != nil {
		http.Error(w, "Object not found", http.StatusNotFound)
		return
	}
	isAuthor := (authorID != "" && user.GitHubID != "" && authorID == user.GitHubID) ||
		(authorUser != "" && user.UserName != "" && authorUser == user.UserName)
	if !isAuthor {
		http.Error(w, "Only the person who saved this model can change its record", http.StatusForbidden)
		return
	}

	var up recordUpdate
	if err := json.NewDecoder(io.LimitReader(r.Body, 256<<10)).Decode(&up); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	rec, err := s.readRecord(cid)
	if err != nil {
		http.Error(w, "The stored record does not read: "+err.Error(), http.StatusInternalServerError)
		return
	}
	cur := map[string]any{"modelCID": cid}
	if rec != nil {
		cur = rec.Map()
	}
	if up.Verdict != nil {
		if *up.Verdict == "" {
			delete(cur, "verdict")
			delete(cur, "judgedBy")
		} else {
			cur["verdict"] = *up.Verdict
			cur["judgedBy"] = "github:" + user.UserName
		}
	}
	if up.Marks != nil {
		if len(*up.Marks) == 0 {
			delete(cur, "marks")
		} else {
			cur["marks"] = *up.Marks
		}
	}
	if up.License != nil {
		cur["license"] = *up.License
	}
	if up.MadeWith != nil {
		cur["madeWith"] = *up.MadeWith
	}
	if up.Author != nil {
		cur["author"] = *up.Author
	}
	if up.Signature != nil {
		cur["signature"] = up.Signature
	}
	// A change to a signed field breaks a signature that is not sent again.
	if up.Signature == nil && rec != nil && rec.Signature != nil && (up.License != nil || up.MadeWith != nil || up.Author != nil) {
		delete(cur, "signature")
	}
	raw, _ := json.Marshal(cur)
	next, err := record.Parse(raw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := next.StorableOnServer(); err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	if up.Signature != nil {
		if err := verifyRecordSignature(next); err != nil {
			http.Error(w, "signature: "+err.Error(), http.StatusBadRequest)
			return
		}
	}
	if err := s.writeRecord(next); err != nil {
		log.Printf("record %s: %v", cid, err)
		http.Error(w, "Failed to save the record", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/ld+json")
	json.NewEncoder(w).Encode(next)
}

// verifyRecordSignature checks a record's signature over its signing payload
// (record.SigningPayload). eip191: personal_sign by publicKey, an 0x address.
// ed25519: publicKey and sig in hex. The payload must cover modelCID.
func verifyRecordSignature(r *record.Record) error {
	covers := false
	for _, f := range r.SignedFields() {
		if f == "modelCID" {
			covers = true
		}
	}
	if !covers {
		return errors.New("signedFields must include modelCID")
	}
	payload, err := record.SigningPayload(r)
	if err != nil {
		return err
	}
	sigType, _ := r.Signature["sigType"].(string)
	pub, _ := r.Signature["publicKey"].(string)
	sig, _ := r.Signature["sig"].(string)
	if pub == "" || sig == "" {
		return errors.New("publicKey and sig are required")
	}
	switch sigType {
	case "eip191":
		ok, err := ethsig.VerifyEthereumSignature(payload, sig, pub, true)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("does not verify")
		}
	case "ed25519":
		pk, err1 := hex.DecodeString(strings.TrimPrefix(pub, "0x"))
		sg, err2 := hex.DecodeString(strings.TrimPrefix(sig, "0x"))
		if err1 != nil || err2 != nil || len(pk) != ed25519.PublicKeySize || len(sg) != ed25519.SignatureSize {
			return errors.New("ed25519 publicKey and sig are hex (32 and 64 bytes)")
		}
		if !ed25519.Verify(ed25519.PublicKey(pk), payload, sg) {
			return errors.New("does not verify")
		}
	default:
		return fmt.Errorf("sigType %q: eip191 or ed25519", sigType)
	}
	return nil
}

// saveRecordFor writes or extends the record of a model just saved. in is the
// record the save carried (nil for a bare net). An existing record keeps its
// licence, verdict, marks and signature; new parent edges are added to it.
func (s *Server) saveRecordFor(cid string, in *record.Record) (*record.Record, error) {
	if _, ok := s.storage.(recordStorage); !ok {
		return nil, nil
	}
	old, err := s.readRecord(cid)
	if err != nil {
		old = nil
	}
	if old == nil {
		if in == nil {
			in, _ = record.Parse([]byte(`{"modelCID":"` + cid + `"}`))
		}
		in.ModelCID = cid
		return in, s.writeRecord(in)
	}
	if in == nil {
		return old, nil
	}
	have := map[string]bool{}
	forked := false
	for _, d := range old.DerivedFrom {
		have[d.CID] = true
		forked = forked || d.Kind == record.KindFork
	}
	changed := false
	for _, d := range in.DerivedFrom {
		if have[d.CID] || (d.Kind == record.KindFork && forked) {
			continue
		}
		old.DerivedFrom = append(old.DerivedFrom, d)
		have[d.CID] = true
		forked = forked || d.Kind == record.KindFork
		changed = true
	}
	if old.MadeWith == "" && in.MadeWith != "" {
		old.MadeWith, changed = in.MadeWith, true
	}
	if !changed {
		return old, nil
	}
	if old.Signature != nil {
		old.Signature = nil // the signed edges changed
	}
	return old, s.writeRecord(old)
}

// unwrapSave reads a save body: a bare net, or a ModelRecord carrying the net
// in "model". It returns the net and the record (nil for a bare net). Edges to
// the saved model itself (a fork saved with no change) are dropped, because the
// model they would name is the same model.
func unwrapSave(doc map[string]any) (net map[string]any, rec map[string]any, err error) {
	if t, _ := doc["@type"].(string); t != record.Type {
		return doc, nil, nil
	}
	m, ok := doc["model"].(map[string]any)
	if !ok {
		return nil, nil, errors.New("a ModelRecord saved here carries its net in \"model\"")
	}
	rec = map[string]any{}
	for k, v := range doc {
		if k != "model" {
			rec[k] = v
		}
	}
	return m, rec, nil
}

// recordForSave turns the record part of a save into a checked record for cid.
func recordForSave(rec map[string]any, cid string) (*record.Record, error) {
	if rec == nil {
		return nil, nil
	}
	if given, ok := rec["modelCID"].(string); ok && given != "" && given != cid {
		return nil, &record.FieldError{Field: "modelCID", Msg: fmt.Sprintf("is %s, but the net seals to %s", given, cid)}
	}
	rec["modelCID"] = cid
	if ds, ok := rec["derivedFrom"].([]any); ok {
		kept := ds[:0]
		for _, d := range ds {
			if m, ok := d.(map[string]any); ok && m["cid"] == cid {
				continue
			}
			kept = append(kept, d)
		}
		if len(kept) == 0 {
			delete(rec, "derivedFrom")
		} else {
			rec["derivedFrom"] = kept
		}
	}
	// A save cannot carry a verdict, marks or a signature: those are set on
	// the stored record by its author (POST /o/{cid}/record).
	for _, k := range []string{"verdict", "judgedBy", "marks", "signature"} {
		delete(rec, k)
	}
	raw, _ := json.Marshal(rec)
	r, err := record.Parse(raw)
	if err != nil {
		return nil, err
	}
	if err := r.StorableOnServer(); err != nil {
		return nil, err
	}
	return r, nil
}

// lineagePage is the browsable tree. Plain HTML, no script, no third-party asset.
func lineagePage(t map[string]any) string {
	e := html.EscapeString
	str := func(k string) string { s, _ := t[k].(string); return s }
	cid := str("identifier")
	name := str("name")
	if name == "" {
		name = "Untitled model"
	}
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">`)
	fmt.Fprintf(&b, `<title>Lineage of %s · pflow.xyz</title>`, e(name))
	fmt.Fprintf(&b, `<link rel="alternate" type="application/ld+json" href="/api/lineage/%s">`, e(cid))
	b.WriteString(`<style>body{font:16px/1.55 system-ui,sans-serif;max-width:46rem;margin:2rem auto;padding:0 1rem;color:#1d1d1f;background:#fff}` +
		`@media(prefers-color-scheme:dark){body{color:#e8e8ea;background:#151517}a{color:#8ab4ff}}` +
		`h1{font-size:1.5rem;margin-bottom:.2rem}h2{font-size:1.05rem;margin-top:1.8rem}code{font-size:.85em;word-break:break-all}` +
		`ul{padding-left:1.2rem}li{margin:.35rem 0}.k{display:inline-block;min-width:4.5rem;font-size:.8rem;text-transform:uppercase;letter-spacing:.04em;opacity:.7}` +
		`.badge{display:inline-block;border:1px solid currentColor;border-radius:.3rem;padding:0 .35rem;font-size:.8rem;margin-left:.3rem}.muted{opacity:.7}</style></head><body>`)
	fmt.Fprintf(&b, `<p class="muted"><a href="/">pflow.xyz</a> · lineage</p><h1>%s</h1>`, e(name))
	fmt.Fprintf(&b, `<p><code>%s</code></p>`, e(cid))
	fmt.Fprintf(&b, `<p><a href="/?cid=%s">Open in the editor</a> · <a href="/api/lineage/%s">JSON-LD</a> · <a href="/licence.html">Licences</a></p>`, e(cid), e(cid))

	b.WriteString(`<h2>About this model</h2><ul>`)
	if lic, ok := t["licenseId"].(string); ok {
		label := e(licenseLabel(lic))
		if u := str("license"); u != "" {
			label = fmt.Sprintf(`<a href="%s" rel="license">%s</a>`, e(u), label)
		}
		fmt.Fprintf(&b, `<li><span class="k">Licence</span> %s</li>`, label)
	} else {
		b.WriteString(`<li><span class="k">Licence</span> no licence was recorded when this model was saved</li>`)
	}
	if v := str("verdict"); v != "" {
		by := ""
		if j := str("judgedBy"); j != "" {
			by = " by " + e(j)
		}
		fmt.Fprintf(&b, `<li><span class="k">Verdict</span> %s%s</li>`, e(v), by)
	} else {
		b.WriteString(`<li><span class="k">Verdict</span> not judged yet</li>`)
	}
	if v := str("madeWith"); v != "" {
		fmt.Fprintf(&b, `<li><span class="k">Made</span> %s</li>`, e(madeWithLabel(v)))
	}
	if v := str("author"); v != "" {
		fmt.Fprintf(&b, `<li><span class="k">Author</span> %s</li>`, e(v))
	}
	if signed, _ := t["signed"].(bool); signed {
		b.WriteString(`<li><span class="k">Signed</span> yes: a key vouched for this record</li>`)
	}
	b.WriteString(`</ul>`)

	if marks, ok := t["marks"].([]record.Mark); ok && len(marks) > 0 {
		b.WriteString(`<h2>Marks</h2><ul>`)
		for _, m := range marks {
			fmt.Fprintf(&b, `<li><span class="k">%s</span> <code>%s</code>: %s</li>`, e(m.TargetKind), e(m.Target), e(m.Note))
		}
		b.WriteString(`</ul>`)
	}

	section := func(title, key, empty string) {
		fmt.Fprintf(&b, `<h2>%s</h2>`, e(title))
		items, _ := t[key].([]any)
		if len(items) == 0 {
			fmt.Fprintf(&b, `<p class="muted">%s</p>`, e(empty))
			return
		}
		b.WriteString(`<ul>`)
		for _, it := range items {
			m, _ := it.(map[string]any)
			c, _ := m["cid"].(string)
			n, _ := m["name"].(string)
			if n == "" {
				n = "Untitled model"
			}
			line := fmt.Sprintf(`<a href="/o/%s/lineage">%s</a>`, e(c), e(n))
			if k, _ := m["kind"].(string); k != "" {
				line += fmt.Sprintf(`<span class="badge">%s</span>`, e(k))
			} else {
				line += `<span class="badge">parent</span>`
			}
			if v, _ := m["verdict"].(string); v != "" {
				line += fmt.Sprintf(`<span class="badge">%s</span>`, e(v))
			}
			if l, _ := m["licenseId"].(string); l != "" {
				line += fmt.Sprintf(`<span class="badge">%s</span>`, e(licenseLabel(l)))
			}
			if note, _ := m["note"].(string); note != "" {
				line += ` <span class="muted">` + e(note) + `</span>`
			}
			if stored, ok := m["stored"].(bool); ok && !stored {
				line += ` <span class="muted">(not stored here)</span>`
			}
			fmt.Fprintf(&b, `<li>%s<br><code class="muted">%s</code></li>`, line, e(c))
		}
		b.WriteString(`</ul>`)
	}
	section("Grew from", "parents", "Nothing: this model is a root.")
	section("Grew into", "children", "Nothing has grown from this model yet.")

	if sibs, _ := t["siblings"].([]string); len(sibs) > 0 {
		fmt.Fprintf(&b, `<h2>Sibling forks</h2><p>%d other fork(s) of the same parent.</p>`, len(sibs))
	}
	fmt.Fprintf(&b, `<p class="muted">%d fork(s), %d descendant(s) in all.</p>`, t["forkCount"], t["descendantCount"])
	b.WriteString(`<h2>About lineage</h2><p class="muted">What a model grew from is what its saver said.</p>` +
		`<p class="muted">A signature shows that a key vouched for the signed fields. It does not prove who made the model, and pflow.xyz makes no authorship guarantee.</p>` +
		`<p class="muted">Private models are never stored here, so a chain that passes through one stops there.</p>`)
	b.WriteString(`</body></html>`)
	return b.String()
}

func licenseLabel(id string) string { return record.LicenseName(id) }

func madeWithLabel(v string) string {
	switch v {
	case "hand":
		return "by hand"
	case "mcp":
		return "through an MCP client"
	}
	return "with " + v
}
