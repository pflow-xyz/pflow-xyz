package main

// shape_cid beside cid (internal/shape, pflow-rs docs/shape-cid.md): the CID
// of a net's canonical shape, names and layout left out, so isomorphic nets
// share it. Additive: nothing here changes a document, its cid or what is
// stored. Served as
//
//	GET  /api/shape?cid=<cid>   the stored net's {cid, shape_cid, shape,
//	                            design_cid, design}
//	POST /api/shape             a net in the body: the same without cid
//	X-Shape-CID                 on GET /o/<cid> for a stored net
//	shape_cid                   in POST /api/save's answer for a net, and in
//	                            the share page's JSON-LD projection
//
// design_cid keeps the names shape_cid drops (pflow-rs docs/design-cid.md).
// A net can have a shape and no design (a label that is not text, say): the
// answer then has design_error, why, in place of the design fields.
//
// A composition or plan has no shape: /api/shape answers 422 with why, and
// the other surfaces leave the field out.

import (
	"encoding/json"
	"io"
	"net/http"
	"sync"

	"github.com/pflow-xyz/pflow-xyz/internal/shape"
)

// shapeTerm is the ontology term the JSON-LD field maps to.
const shapeTerm = "https://ontology.pflow.xyz/ns#shapeCID"

type shapeResult struct {
	c   shape.Canonical
	err error
}

// shapeCache holds the shape of stored objects by cid: a cid names fixed
// bytes, so an entry never goes stale. Bounded so a crawl cannot grow it
// without limit.
var shapeCache = struct {
	sync.Mutex
	m map[string]shapeResult
}{m: map[string]shapeResult{}}

const shapeCacheMax = 4096

func shapeOfStored(cid string, raw []byte) (shape.Canonical, error) {
	shapeCache.Lock()
	r, ok := shapeCache.m[cid]
	shapeCache.Unlock()
	if ok {
		return r.c, r.err
	}
	c, err := shape.Of(raw)
	shapeCache.Lock()
	if len(shapeCache.m) >= shapeCacheMax {
		shapeCache.m = map[string]shapeResult{}
	}
	shapeCache.m[cid] = shapeResult{c, err}
	shapeCache.Unlock()
	return c, err
}

func (s *Server) handleShape(w http.ResponseWriter, r *http.Request) {
	if s.handleCORS(w, r) {
		return
	}
	var (
		cid string
		raw []byte
		c   shape.Canonical
		err error
	)
	switch r.Method {
	case http.MethodGet:
		cid = r.URL.Query().Get("cid")
		if !cidPattern.MatchString(cid) {
			http.Error(w, "cid: a stored net's CID", http.StatusBadRequest)
			return
		}
		raw, err = s.storage.GetObject(cid)
		if err != nil {
			http.Error(w, "Object not found", http.StatusNotFound)
			return
		}
		c, err = shapeOfStored(cid, raw)
	case http.MethodPost:
		raw, err = io.ReadAll(io.LimitReader(r.Body, 8<<20))
		if err != nil {
			http.Error(w, "could not read the body", http.StatusBadRequest)
			return
		}
		c, err = shape.Of(raw)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	out := map[string]any{"shape_cid": c.ShapeCID, "shape": c.Shape, "shape_version": shape.Version}
	if d, derr := shape.DesignOf(raw); derr != nil {
		out["design_error"] = derr.Error()
	} else {
		out["design_cid"], out["design"], out["design_version"] = d.DesignCID, d.Design, shape.DesignVersion
	}
	if cid != "" {
		out["cid"] = cid
	}
	json.NewEncoder(w).Encode(out)
}
