package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/pflow-xyz/pflow-xyz/internal/auth"
	"github.com/pflow-xyz/pflow-xyz/internal/model"
	"github.com/pflow-xyz/pflow-xyz/internal/record"
	"github.com/pflow-xyz/pflow-xyz/internal/seal"
	"github.com/pflow-xyz/pflow-xyz/internal/static"
	"github.com/pflow-xyz/pflow-xyz/internal/store"
	"github.com/pflow-xyz/pflow-xyz/internal/svg"
)

// Storage interface abstracts filesystem backends
type Storage interface {
	GetObject(cid string) ([]byte, error)
	SaveObject(cid string, raw []byte, canonical []byte) error
	SaveObjectWithAuthor(cid string, raw []byte, canonical []byte, githubUser, githubID string) error
	GetLatest(user, slug string) (string, error)
	GetHistory(user, slug string) ([]store.HistoryEntry, error)
	UpdateLatest(user, slug, cid string) error
	AppendHistory(user, slug, cid string) error
	DeleteObject(cid string) error
	GetObjectAuthor(cid string) (githubUser, githubID string, err error)
	ListUserDiagrams(githubID string) ([]store.DiagramInfo, error)
	ListCIDs() ([]string, error)
}

// FSStorage implements Storage using filesystem
type FSStorage struct {
	store *store.FSStore
}

func NewFSStorage(basePath string) *FSStorage {
	return &FSStorage{store: store.NewFSStore(basePath)}
}

// GetObject reads a stored object, or a catalog net by its CID when nothing
// is stored under it (catalog.go).
func (fs *FSStorage) GetObject(cid string) ([]byte, error) {
	raw, err := fs.store.ReadObject(cid)
	if err != nil {
		if body, ok := catalogNetByCID(cid); ok {
			return body, nil
		}
	}
	return raw, err
}

func (fs *FSStorage) SaveObject(cid string, raw []byte, canonical []byte) error {
	return fs.store.SaveObject(cid, raw, canonical)
}

func (fs *FSStorage) SaveObjectWithAuthor(cid string, raw []byte, canonical []byte, githubUser, githubID string) error {
	return fs.store.SaveObjectWithAuthor(cid, raw, canonical, githubUser, githubID)
}

func (fs *FSStorage) GetLatest(user, slug string) (string, error) {
	return fs.store.ReadLatest(user, slug)
}

func (fs *FSStorage) GetHistory(user, slug string) ([]store.HistoryEntry, error) {
	return fs.store.ReadHistory(user, slug)
}

func (fs *FSStorage) UpdateLatest(user, slug, cid string) error {
	return fs.store.UpdateLatest(user, slug, cid)
}

func (fs *FSStorage) AppendHistory(user, slug, cid string) error {
	return fs.store.AppendHistory(user, slug, cid)
}

func (fs *FSStorage) DeleteObject(cid string) error {
	return fs.store.DeleteObject(cid)
}

func (fs *FSStorage) GetObjectAuthor(cid string) (string, string, error) {
	return fs.store.GetObjectAuthor(cid)
}

func (fs *FSStorage) ListCIDs() ([]string, error) {
	return fs.store.ListCIDs()
}

func (fs *FSStorage) ListUserDiagrams(githubID string) ([]store.DiagramInfo, error) {
	return fs.store.ListUserDiagrams(githubID)
}

// validateJSONLD validates the structure and content of a JSON-LD document
func validateJSONLD(doc map[string]interface{}) error {
	// Check for required @context field
	context, hasContext := doc["@context"]
	if !hasContext {
		return fmt.Errorf("missing @context field")
	}

	// Validate @context is a valid type (string, object, or array)
	switch context.(type) {
	case string, map[string]interface{}, []interface{}:
		// Valid types
	default:
		return fmt.Errorf("@context must be a string, object, or array")
	}

	// Validate there are no excessively deep nested structures (prevent DoS)
	if err := validateDepth(doc, 0, 50); err != nil {
		return err
	}

	// Validate keys don't contain control characters or other dangerous content
	if err := validateKeys(doc); err != nil {
		return err
	}

	return nil
}

// validateDepth recursively checks the nesting depth of a structure
func validateDepth(data interface{}, current, max int) error {
	if current > max {
		return fmt.Errorf("document exceeds maximum nesting depth of %d", max)
	}

	switch v := data.(type) {
	case map[string]interface{}:
		for _, val := range v {
			if err := validateDepth(val, current+1, max); err != nil {
				return err
			}
		}
	case []interface{}:
		for _, val := range v {
			if err := validateDepth(val, current+1, max); err != nil {
				return err
			}
		}
	}

	return nil
}

// validateKeys checks that all keys in the document are safe
func validateKeys(data interface{}) error {
	switch v := data.(type) {
	case map[string]interface{}:
		for key, val := range v {
			// Check for control characters or null bytes
			for _, ch := range key {
				if ch < 32 || ch == 127 {
					return fmt.Errorf("keys cannot contain control characters")
				}
			}
			// Recursively validate nested structures
			if err := validateKeys(val); err != nil {
				return err
			}
		}
	case []interface{}:
		for _, val := range v {
			if err := validateKeys(val); err != nil {
				return err
			}
		}
	}

	return nil
}

// Server represents the web server
type Server struct {
	storage           Storage
	publicFS          fs.FS
	assets            assetCache   // ETags and gzip of the embedded files (static_assets.go)
	files             *fileService // /api/files, each account's own files (files.go)
	googleAnalyticsID string
	schemaCache       schemaCache
	mcpVerifier       auth.Verifier // /mcp's pflow_save sign-in check (mcp.go); built on first use
	mcpOAuth          *mcpOAuth     // /mcp's OAuth authorization server (mcp_oauth.go); nil when off
	tabs              *tabService   // tab push (tabs.go); nil when PFLOW_TAB_PUSH=0
}

// handleCORS handles CORS preflight requests
func (s *Server) handleCORS(w http.ResponseWriter, r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin != "" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
	}

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return true
	}

	return false
}

// cssNamedColors is the CSS Color Module Level 4 named-color set plus transparent/currentcolor.
var cssNamedColors = map[string]struct{}{
	"aliceblue": {}, "antiquewhite": {}, "aqua": {}, "aquamarine": {}, "azure": {},
	"beige": {}, "bisque": {}, "black": {}, "blanchedalmond": {}, "blue": {},
	"blueviolet": {}, "brown": {}, "burlywood": {}, "cadetblue": {}, "chartreuse": {},
	"chocolate": {}, "coral": {}, "cornflowerblue": {}, "cornsilk": {}, "crimson": {},
	"cyan": {}, "darkblue": {}, "darkcyan": {}, "darkgoldenrod": {}, "darkgray": {},
	"darkgreen": {}, "darkgrey": {}, "darkkhaki": {}, "darkmagenta": {}, "darkolivegreen": {},
	"darkorange": {}, "darkorchid": {}, "darkred": {}, "darksalmon": {}, "darkseagreen": {},
	"darkslateblue": {}, "darkslategray": {}, "darkslategrey": {}, "darkturquoise": {}, "darkviolet": {},
	"deeppink": {}, "deepskyblue": {}, "dimgray": {}, "dimgrey": {}, "dodgerblue": {},
	"firebrick": {}, "floralwhite": {}, "forestgreen": {}, "fuchsia": {}, "gainsboro": {},
	"ghostwhite": {}, "gold": {}, "goldenrod": {}, "gray": {}, "green": {},
	"greenyellow": {}, "grey": {}, "honeydew": {}, "hotpink": {}, "indianred": {},
	"indigo": {}, "ivory": {}, "khaki": {}, "lavender": {}, "lavenderblush": {},
	"lawngreen": {}, "lemonchiffon": {}, "lightblue": {}, "lightcoral": {}, "lightcyan": {},
	"lightgoldenrodyellow": {}, "lightgray": {}, "lightgreen": {}, "lightgrey": {}, "lightpink": {},
	"lightsalmon": {}, "lightseagreen": {}, "lightskyblue": {}, "lightslategray": {}, "lightslategrey": {},
	"lightsteelblue": {}, "lightyellow": {}, "lime": {}, "limegreen": {}, "linen": {},
	"magenta": {}, "maroon": {}, "mediumaquamarine": {}, "mediumblue": {}, "mediumorchid": {},
	"mediumpurple": {}, "mediumseagreen": {}, "mediumslateblue": {}, "mediumspringgreen": {}, "mediumturquoise": {},
	"mediumvioletred": {}, "midnightblue": {}, "mintcream": {}, "mistyrose": {}, "moccasin": {},
	"navajowhite": {}, "navy": {}, "oldlace": {}, "olive": {}, "olivedrab": {},
	"orange": {}, "orangered": {}, "orchid": {}, "palegoldenrod": {}, "palegreen": {},
	"paleturquoise": {}, "palevioletred": {}, "papayawhip": {}, "peachpuff": {}, "peru": {},
	"pink": {}, "plum": {}, "powderblue": {}, "purple": {}, "rebeccapurple": {},
	"red": {}, "rosybrown": {}, "royalblue": {}, "saddlebrown": {}, "salmon": {},
	"sandybrown": {}, "seagreen": {}, "seashell": {}, "sienna": {}, "silver": {},
	"skyblue": {}, "slateblue": {}, "slategray": {}, "slategrey": {}, "snow": {},
	"springgreen": {}, "steelblue": {}, "tan": {}, "teal": {}, "thistle": {},
	"tomato": {}, "turquoise": {}, "violet": {}, "wheat": {}, "white": {},
	"whitesmoke": {}, "yellow": {}, "yellowgreen": {},
	"transparent": {}, "currentcolor": {},
}

// hexColorRe matches bare hex color codes (no leading #): 3, 4, 6, or 8 hex digits.
var hexColorRe = regexp.MustCompile(`^[0-9a-f]{3}$|^[0-9a-f]{4}$|^[0-9a-f]{6}$|^[0-9a-f]{8}$`)

// normalizeColor lowercases and validates a single color segment. Returns the
// normalized form and whether it is a hex code. Empty/invalid returns ok=false.
func normalizeColor(s string) (normalized string, isHex, ok bool) {
	s = strings.ToLower(s)
	if s == "" {
		return "", false, false
	}
	if hexColorRe.MatchString(s) {
		return s, true, true
	}
	if _, found := cssNamedColors[s]; found {
		return s, false, true
	}
	return "", false, false
}

// Handler for GET /tokens/{color} - return JSON-LD describing the token type
func (s *Server) handleTokenType(w http.ResponseWriter, r *http.Request) {
	if s.handleCORS(w, r) {
		return
	}

	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/tokens/"), "/")
	if path == "" {
		http.Error(w, "token color required", http.StatusBadRequest)
		return
	}
	rawSegments := strings.Split(path, ",")
	colors := make([]string, 0, len(rawSegments))
	isHex := make([]bool, 0, len(rawSegments))
	for _, seg := range rawSegments {
		norm, hex, ok := normalizeColor(seg)
		if !ok {
			http.Error(w, fmt.Sprintf("invalid color %q: must be a CSS named color or bare hex code (3,4,6,8 digits)", seg), http.StatusBadRequest)
			return
		}
		colors = append(colors, norm)
		isHex = append(isHex, hex)
	}
	name := strings.Join(colors, ",")

	var description string
	switch {
	case len(colors) == 1 && colors[0] == "black":
		description = "Single-color token for standard Petri net places."
	case len(colors) == 1:
		description = fmt.Sprintf("Single-color token (%s) for colored Petri net places.", colors[0])
	default:
		description = fmt.Sprintf("Multi-color token signature (%s) for colored Petri net places.", name)
	}

	if wantsHTML(r) {
		if err := renderTokenHTML(w, name, description, colors, isHex); err != nil {
			http.Error(w, "render error", http.StatusInternalServerError)
		}
		return
	}

	doc := map[string]interface{}{
		"@context":     "https://pflow.xyz/schema",
		"@type":        "TokenType",
		"@id":          "https://pflow.xyz/tokens/" + name,
		"name":         name,
		"colorCount":   len(colors),
		"description":  description,
		"rdfs:seeAlso": "https://pflow.xyz/schema",
	}

	w.Header().Set("Content-Type", "application/ld+json")
	w.Header().Set("Link", `</tokens/`+name+`>; rel="alternate"; type="text/html"`)
	json.NewEncoder(w).Encode(doc)
}

// Handler for GET /o/{cid} - get object by CID
func (s *Server) handleGetObject(w http.ResponseWriter, r *http.Request) {
	if s.handleCORS(w, r) {
		return
	}

	// Extract CID from path
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/o/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.Error(w, "CID required", http.StatusBadRequest)
		return
	}
	cid := parts[0]

	data, err := s.storage.GetObject(cid)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "Object not found", http.StatusNotFound)
			return
		}
		log.Printf("Error getting object %s: %v", cid, err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	if c, err := shapeOfStored(cid, data); err == nil {
		w.Header().Set("X-Shape-CID", c.ShapeCID)
		w.Header().Set("Access-Control-Expose-Headers", "X-Shape-CID")
	}
	w.Header().Set("Content-Type", "application/ld+json")
	w.Write(data)
}

// Handler for GET /img/{cid}.svg - generate SVG representation of a Petri net
func (s *Server) handleGetSVG(w http.ResponseWriter, r *http.Request) {
	if s.handleCORS(w, r) {
		return
	}

	// Extract CID from path - remove /img/ prefix and .svg suffix
	path := strings.TrimPrefix(r.URL.Path, "/img/")
	cid := strings.TrimSuffix(path, ".svg")

	if cid == "" {
		http.Error(w, "CID required", http.StatusBadRequest)
		return
	}

	// Get the object data
	data, err := s.storage.GetObject(cid)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "Object not found", http.StatusNotFound)
			return
		}
		log.Printf("Error getting object %s: %v", cid, err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Get layout parameter from query string
	layoutAlgorithm := r.URL.Query().Get("layout")

	// A composition is drawn as its flat net, a plan as a placeholder; a net
	// as it is (internal/model).
	data, _, _ = drawableNet(s.storage, data)

	// Generate SVG from the JSON-LD data with optional layout
	svgContent, err := svg.GenerateSVGWithLayout(data, layoutAlgorithm)
	if err != nil {
		log.Printf("Error generating SVG for %s: %v", cid, err)
		http.Error(w, "Failed to generate SVG", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=31536000") // Cache for 1 year
	w.Write([]byte(svgContent))
}

// Handler for POST /api/svg - generate SVG from posted JSON-LD with optional layout
func (s *Server) handlePostSVG(w http.ResponseWriter, r *http.Request) {
	if s.handleCORS(w, r) {
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Read the JSON body
	data, err := io.ReadAll(io.LimitReader(r.Body, 1<<20)) // 1MB limit
	if err != nil {
		http.Error(w, "Failed to read body", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	// Get layout parameter from query string
	layoutAlgorithm := r.URL.Query().Get("layout")

	// A composition is drawn as its flat net, a plan as a placeholder; a net
	// as it is (internal/model).
	data, _, _ = drawableNet(s.storage, data)

	// Generate SVG from the JSON-LD data with optional layout
	svgContent, err := svg.GenerateSVGWithLayout(data, layoutAlgorithm)
	if err != nil {
		log.Printf("Error generating SVG: %v", err)
		http.Error(w, "Failed to generate SVG", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "image/svg+xml")
	w.Write([]byte(svgContent))
}

// Handler for GET /api/ownership/{cid} - check if current user owns the object
func (s *Server) handleCheckOwnership(w http.ResponseWriter, r *http.Request) {
	if s.handleCORS(w, r) {
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Extract CID from path
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/ownership/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.Error(w, "CID required", http.StatusBadRequest)
		return
	}
	cid := parts[0]

	// Extract and validate authentication token
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		// Return not owned if not authenticated
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"owned": false})
		return
	}

	userInfo, err := auth.ExtractUserFromToken(authHeader)
	if err != nil {
		// Return not owned if authentication fails
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"owned": false})
		return
	}

	// Get the object author
	authorUser, authorID, err := s.storage.GetObjectAuthor(cid)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "Object not found", http.StatusNotFound)
			return
		}
		log.Printf("Error getting object author for %s: %v", cid, err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Check if the user is the author
	// Priority: GitHub ID (most secure) > username (for backward compatibility)
	isOwned := (authorID != "" && userInfo.GitHubID != "" && authorID == userInfo.GitHubID) ||
		(authorUser != "" && userInfo.UserName != "" && authorUser == userInfo.UserName)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"owned": isOwned})
}

// Handler for POST /api/save - save JSON-LD and return CID
func (s *Server) handleSave(w http.ResponseWriter, r *http.Request) {
	if s.handleCORS(w, r) {
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Extract and validate authentication token
	authHeader := r.Header.Get("Authorization")
	var userInfo *auth.GitHubUserInfo
	var err error

	if authHeader != "" {
		userInfo, err = auth.ExtractUserFromToken(authHeader)
		if err != nil {
			log.Printf("Invalid authentication token: %v", err)
			http.Error(w, "Invalid authentication token", http.StatusUnauthorized)
			return
		}
	}

	// Read and validate request body
	var doc map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&doc); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	// A save is a bare net, or a ModelRecord carrying the net in "model"
	// (lineage.go, docs/lineage.md): the record is kept beside the net and
	// never sealed into it.
	doc, recDoc, err := unwrapSave(doc)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Validate JSON-LD structure
	if err := validateJSONLD(doc); err != nil {
		http.Error(w, fmt.Sprintf("Invalid JSON-LD: %v", err), http.StatusBadRequest)
		return
	}

	// Convert to raw JSON
	raw, err := json.Marshal(doc)
	if err != nil {
		http.Error(w, "Failed to serialize JSON", http.StatusInternalServerError)
		return
	}

	// Compositions and plans take the identity rule (internal/model); a net
	// takes the path below, unchanged.
	if model.KindOf(raw) != model.KindNet {
		if recDoc != nil {
			http.Error(w, "a model record travels with a single net; a composition or plan is saved bare", http.StatusBadRequest)
			return
		}
		status, out, err := s.saveModelDoc(raw, userInfo)
		if err != nil {
			http.Error(w, err.Error(), status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
		return
	}

	// Seal the JSON-LD (canonicalize and compute CID)
	cid, canonical, err := seal.SealJSONLD(raw)
	if err != nil {
		log.Printf("Sealing failed: %v", err)
		http.Error(w, fmt.Sprintf("Sealing failed: %v", err), http.StatusBadRequest)
		return
	}

	// The record is checked before anything is stored: a private or
	// all-rights-reserved model is refused, since this server keeps only
	// Creative Commons models.
	rec, err := recordForSave(recDoc, cid)
	if err != nil {
		status := http.StatusBadRequest
		var fe *record.FieldError
		if errors.As(err, &fe) && (fe.Field == "visibility" || (fe.Field == "license" && strings.Contains(fe.Msg, "Creative Commons"))) {
			status = http.StatusUnprocessableEntity
		}
		http.Error(w, err.Error(), status)
		return
	}

	// Save with or without author info
	if userInfo != nil {
		err = s.storage.SaveObjectWithAuthor(cid, raw, canonical, userInfo.UserName, userInfo.GitHubID)
	} else {
		err = s.storage.SaveObject(cid, raw, canonical)
	}

	if err != nil {
		log.Printf("Failed to save object: %v", err)
		http.Error(w, "Failed to save object", http.StatusInternalServerError)
		return
	}

	s.lineageIx().invalidate()
	saved, err := s.saveRecordFor(cid, rec)
	if err != nil {
		log.Printf("record for %s: %v", cid, err)
	}

	// Return CID, and shape_cid beside it (shape.go), and the record's licence.
	answer := map[string]string{"cid": cid}
	if c, err := shapeOfStored(cid, raw); err == nil {
		answer["shape_cid"] = c.ShapeCID
	}
	if saved != nil {
		answer["license"] = saved.License
		answer["lineage"] = "/o/" + cid + "/lineage"
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(answer)
}

// Handler for DELETE /o/{cid} - delete object (author only)
func (s *Server) handleDeleteObject(w http.ResponseWriter, r *http.Request) {
	if s.handleCORS(w, r) {
		return
	}

	if r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Extract CID from path
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/o/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.Error(w, "CID required", http.StatusBadRequest)
		return
	}
	cid := parts[0]

	// Extract and validate authentication token
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		http.Error(w, "Authentication required", http.StatusUnauthorized)
		return
	}

	userInfo, err := auth.ExtractUserFromToken(authHeader)
	if err != nil {
		log.Printf("Invalid authentication token: %v", err)
		http.Error(w, "Invalid authentication token", http.StatusUnauthorized)
		return
	}

	// Get the object author
	authorUser, authorID, err := s.storage.GetObjectAuthor(cid)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "Object not found", http.StatusNotFound)
			return
		}
		log.Printf("Error getting object author for %s: %v", cid, err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Verify the requesting user is the author
	// Priority: GitHub ID (most secure) > username (for backward compatibility)
	isAuthor := false
	if authorID != "" && userInfo.GitHubID != "" && authorID == userInfo.GitHubID {
		isAuthor = true
	} else if authorUser != "" && userInfo.UserName != "" && authorUser == userInfo.UserName {
		// Username fallback for backward compatibility
		isAuthor = true
	}

	if !isAuthor {
		log.Printf("Delete denied: user %s (ID: %s) tried to delete object authored by %s (ID: %s)",
			userInfo.UserName, userInfo.GitHubID, authorUser, authorID)
		http.Error(w, "Forbidden: only the author can delete this object", http.StatusForbidden)
		return
	}

	// Delete the object
	if err := s.storage.DeleteObject(cid); err != nil {
		log.Printf("Error deleting object %s: %v", cid, err)
		http.Error(w, "Failed to delete object", http.StatusInternalServerError)
		return
	}

	log.Printf("Object %s deleted by author %s (ID: %s)", cid, userInfo.UserName, userInfo.GitHubID)
	w.WriteHeader(http.StatusNoContent)
}

// getRequestScheme determines the appropriate URL scheme (http/https) based on the request
func (s *Server) getRequestScheme(r *http.Request) string {
	// Check X-Forwarded-Proto header first (for reverse proxy scenarios)
	if forwardedProto := r.Header.Get("X-Forwarded-Proto"); forwardedProto != "" {
		return forwardedProto
	}

	// Check if it's a localhost request
	if strings.Contains(r.Host, "localhost") || strings.Contains(r.Host, "127.0.0.1") {
		return "http"
	}

	// Check if TLS is enabled
	if r.TLS != nil {
		return "https"
	}

	return "http"
}

// Handler for GET /auth/github - initiate GitHub OAuth flow
func (s *Server) handleGitHubAuth(w http.ResponseWriter, r *http.Request) {
	if s.handleCORS(w, r) {
		return
	}

	clientID := os.Getenv("GITHUB_CLIENT_ID")
	if clientID == "" {
		log.Printf("GITHUB_CLIENT_ID not configured")
		http.Error(w, "GitHub OAuth not configured", http.StatusServiceUnavailable)
		return
	}

	// Get the redirect URL from query params or use current origin
	redirectURL := r.URL.Query().Get("redirect_url")
	if redirectURL == "" {
		// Default redirect URL (callback endpoint)
		scheme := s.getRequestScheme(r)
		redirectURL = fmt.Sprintf("%s://%s/auth/github/callback", scheme, r.Host)
	}

	// Build GitHub OAuth URL
	githubAuthURL := fmt.Sprintf(
		"https://github.com/login/oauth/authorize?client_id=%s&redirect_uri=%s&scope=read:user,user:email,gist",
		url.QueryEscape(clientID),
		url.QueryEscape(redirectURL),
	)

	http.Redirect(w, r, githubAuthURL, http.StatusTemporaryRedirect)
}

// Handler for GET /auth/github/callback - handle GitHub OAuth callback
func (s *Server) handleGitHubCallback(w http.ResponseWriter, r *http.Request) {
	if s.handleCORS(w, r) {
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "Missing authorization code", http.StatusBadRequest)
		return
	}

	clientID := os.Getenv("GITHUB_CLIENT_ID")
	clientSecret := os.Getenv("GITHUB_CLIENT_SECRET")

	if clientID == "" || clientSecret == "" {
		log.Printf("GitHub OAuth credentials not configured")
		http.Error(w, "GitHub OAuth not configured", http.StatusServiceUnavailable)
		return
	}

	// Exchange code for access token
	tokenResp, err := http.PostForm("https://github.com/login/oauth/access_token", url.Values{
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"code":          {code},
	})
	if err != nil {
		log.Printf("Failed to exchange code for token: %v", err)
		http.Error(w, "Failed to authenticate with GitHub", http.StatusInternalServerError)
		return
	}
	defer tokenResp.Body.Close()

	body, err := io.ReadAll(tokenResp.Body)
	if err != nil {
		log.Printf("Failed to read token response: %v", err)
		http.Error(w, "Failed to authenticate with GitHub", http.StatusInternalServerError)
		return
	}

	// Parse access token from response
	values, err := url.ParseQuery(string(body))
	if err != nil {
		log.Printf("Failed to parse token response: %v", err)
		http.Error(w, "Failed to authenticate with GitHub", http.StatusInternalServerError)
		return
	}

	accessToken := values.Get("access_token")
	if accessToken == "" {
		// Check if response is JSON (error case)
		log.Printf("No access token in response: %s", string(body))
		http.Error(w, "Failed to get access token from GitHub", http.StatusInternalServerError)
		return
	}

	// Redirect to the frontend with the GitHub access token directly
	// The token will be verified via GitHub API on each authenticated request
	scheme := s.getRequestScheme(r)

	// Redirect to frontend with token in URL fragment (more secure than query param)
	redirectURL := fmt.Sprintf("%s://%s/#access_token=%s", scheme, r.Host, url.QueryEscape(accessToken))
	http.Redirect(w, r, redirectURL, http.StatusTemporaryRedirect)
}

// GitHubUserResponse represents the GitHub API user response
type GitHubUserResponse struct {
	ID        int64  `json:"id"`
	Login     string `json:"login"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	AvatarURL string `json:"avatar_url"`
}

// GitHubEmailResponse represents a GitHub email entry
type GitHubEmailResponse struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}

// getGitHubUser fetches user information from GitHub API
func (s *Server) getGitHubUser(accessToken string) (*auth.GitHubUserInfo, error) {
	req, err := http.NewRequest("GET", "https://api.github.com/user", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/vnd.github.v3+json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("GitHub API error: %s - %s", resp.Status, string(body))
	}

	var ghUser GitHubUserResponse
	if err := json.NewDecoder(resp.Body).Decode(&ghUser); err != nil {
		return nil, err
	}

	email := ghUser.Email
	// If email is not in the user response, fetch from emails endpoint
	if email == "" {
		email, _ = s.getGitHubPrimaryEmail(accessToken)
	}

	return &auth.GitHubUserInfo{
		ID:       strconv.FormatInt(ghUser.ID, 10),
		Email:    email,
		UserName: ghUser.Login,
		FullName: ghUser.Name,
		GitHubID: strconv.FormatInt(ghUser.ID, 10),
	}, nil
}

// getGitHubPrimaryEmail fetches the primary email from GitHub API
func (s *Server) getGitHubPrimaryEmail(accessToken string) (string, error) {
	req, err := http.NewRequest("GET", "https://api.github.com/user/emails", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/vnd.github.v3+json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub API error: %s", resp.Status)
	}

	var emails []GitHubEmailResponse
	if err := json.NewDecoder(resp.Body).Decode(&emails); err != nil {
		return "", err
	}

	// Find primary email
	for _, e := range emails {
		if e.Primary && e.Verified {
			return e.Email, nil
		}
	}

	// Fallback to first verified email
	for _, e := range emails {
		if e.Verified {
			return e.Email, nil
		}
	}

	return "", nil
}

// Handler for GET /api/diagrams - list current user's diagrams
func (s *Server) handleListDiagrams(w http.ResponseWriter, r *http.Request) {
	if s.handleCORS(w, r) {
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Require authentication
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		http.Error(w, "Authentication required", http.StatusUnauthorized)
		return
	}

	userInfo, err := auth.ExtractUserFromToken(authHeader)
	if err != nil {
		log.Printf("Invalid authentication token: %v", err)
		http.Error(w, "Invalid authentication token", http.StatusUnauthorized)
		return
	}

	// List diagrams for this user
	diagrams, err := s.storage.ListUserDiagrams(userInfo.GitHubID)
	if err != nil {
		log.Printf("Error listing diagrams for user %s: %v", userInfo.GitHubID, err)
		http.Error(w, "Failed to list diagrams", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"diagrams": diagrams,
	})
}

// Handler for GET /auth/user - get current user info
func (s *Server) handleGetUser(w http.ResponseWriter, r *http.Request) {
	if s.handleCORS(w, r) {
		return
	}

	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"user": nil})
		return
	}

	userInfo, err := auth.ExtractUserFromToken(authHeader)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"user": nil})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"user": map[string]string{
			"id":        userInfo.ID,
			"email":     userInfo.Email,
			"user_name": userInfo.UserName,
			"full_name": userInfo.FullName,
			"github_id": userInfo.GitHubID,
		},
	})
}

// getAnalyticsScript returns the Google Analytics script tag if configured
func (s *Server) getAnalyticsScript() string {
	// The ID is written into a URL and a JS string: only a tag-ID-shaped one is
	// (static_pages.go).
	if !validAnalyticsID(s.googleAnalyticsID) {
		return ""
	}
	return fmt.Sprintf(`<!-- Google Analytics -->
<script async src="https://www.googletagmanager.com/gtag/js?id=%s"></script>
<script>
  window.dataLayer = window.dataLayer || [];
  function gtag(){dataLayer.push(arguments);}
  gtag('js', new Date());
  gtag('config', '%s');
</script>
`, s.googleAnalyticsID, s.googleAnalyticsID)
}

// injectAnalytics injects Google Analytics script into HTML content
func (s *Server) injectAnalytics(html []byte) []byte {
	script := s.getAnalyticsScript()
	if script == "" {
		return html
	}
	// Inject before </head>
	return bytes.Replace(html, []byte("</head>"), []byte(script+"</head>"), 1)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	log.Printf("%s %s", r.Method, r.URL.Path)

	// Health check (no auth, used by Datadog synthetic tests).
	if r.URL.Path == "/health" && r.Method == "GET" {
		w.Header().Set("Content-Type", "application/json")
		setBuildHeader(w)
		w.Write([]byte(`{"ok":true}`))
		return
	}

	// Prometheus metrics, scraped by the Datadog agent on pflow.dev.
	if r.URL.Path == "/metrics" && r.Method == "GET" {
		handleMetrics(w, r)
		return
	}

	// Deploy endpoints (no auth required, self-authenticated)
	if r.URL.Path == "/webhook/github" && r.Method == "POST" {
		handleWebhook(w, r)
		return
	}
	if r.URL.Path == "/admin/deploy" && r.Method == "POST" {
		handleAdminDeploy(w, r)
		return
	}
	if r.URL.Path == "/admin/logs" && r.Method == "GET" {
		handleAdminLogs(w, r)
		return
	}
	if r.URL.Path == "/admin/deploy-status" && r.Method == "GET" {
		handleDeployStatus(w, r)
		return
	}

	// Authentication routes
	if r.URL.Path == "/auth/github" {
		s.handleGitHubAuth(w, r)
		return
	}
	if r.URL.Path == "/auth/github/callback" {
		s.handleGitHubCallback(w, r)
		return
	}
	// /mcp's OAuth (mcp_oauth.go). Discovery is at the RFC 9728/8414 paths;
	// the rest sits under /auth/, which nginx already proxies.
	if r.URL.Path == protectedMetaPath || r.URL.Path == protectedMetaPath+"/mcp" {
		s.handleProtectedResourceMetadata(w, r)
		return
	}
	if r.URL.Path == authServerMetaPath {
		s.handleAuthServerMetadata(w, r)
		return
	}
	switch r.URL.Path {
	case mcpAuthorizePath:
		s.handleAuthorize(w, r)
		return
	case mcpLoginPath:
		s.handleLogin(w, r)
		return
	case mcpContinuePath:
		s.handleContinue(w, r)
		return
	case mcpTokenPath:
		s.handleToken(w, r)
		return
	case mcpRegisterPath:
		s.handleRegister(w, r)
		return
	case githubCallbackPath:
		s.handleGitHubMCPCallback(w, r)
		return
	case googleCallbackPath:
		s.handleGoogleCallback(w, r)
		return
	}
	if r.URL.Path == "/auth/user" {
		s.handleGetUser(w, r)
		return
	}

	// API routes
	if r.URL.Path == "/api/save" {
		s.handleSave(w, r)
		return
	}
	if r.URL.Path == "/api/diagrams" {
		s.handleListDiagrams(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/ownership/") {
		s.handleCheckOwnership(w, r)
		return
	}
	if r.URL.Path == "/api/svg" {
		s.handlePostSVG(w, r)
		return
	}
	// shape_cid (shape.go): a net's isomorphism-class identity.
	if r.URL.Path == "/api/shape" {
		s.handleShape(w, r)
		return
	}
	// The pflow notation (notation.go): a net as text and back, for the shell's notation panel.
	if r.URL.Path == "/api/notation" {
		s.handleNotation(w, r)
		return
	}
	// Tab push (tabs.go): signed-in page <-> MCP link; on unless PFLOW_TAB_PUSH=0.
	if r.URL.Path == tabPrefix || strings.HasPrefix(r.URL.Path, tabPrefix+"/") {
		s.handleTab(w, r)
		return
	}

	// Account files (files.go): signed-in, same-origin only, no handleCORS.
	if r.URL.Path == filesPrefix || strings.HasPrefix(r.URL.Path, filesPrefix+"/") {
		s.handleFiles(w, r)
		return
	}

	// pflow.xyz as an MCP server (mcp.go): stateless JSON-RPC over POST.
	if r.URL.Path == "/mcp" {
		s.handleMCP(w, r)
		return
	}

	// Token type route
	if strings.HasPrefix(r.URL.Path, "/tokens/") {
		s.handleTokenType(w, r)
		return
	}

	// The JSON Schema for a net document (net_schema.go)
	if r.URL.Path == netSchemaPath {
		s.handleNetSchema(w, r)
		return
	}

	// The numbered, immutable copies of the context (schema_version.go)
	if strings.HasPrefix(r.URL.Path, schemaVersionPrefix) {
		s.handleSchemaVersion(w, r)
		return
	}

	// Schema reference (content-negotiated: JSON-LD or HTML)
	if r.URL.Path == "/schema" {
		s.handleSchema(w, r)
		return
	}

	// Sitemap derived from the object store — a static one listed models
	// that had been deleted, which crawl as the bare landing page.
	if r.URL.Path == "/sitemap.xml" {
		s.handleSitemap(w, r)
		return
	}

	// SVG generation route
	if strings.HasPrefix(r.URL.Path, "/img/") && strings.HasSuffix(r.URL.Path, ".svg") {
		s.handleGetSVG(w, r)
		return
	}

	// Social share cards: /share-card/{cid}.{svg,png}
	if strings.HasPrefix(r.URL.Path, "/share-card/") {
		shareCardHandler(s.storage, schemeHost).ServeHTTP(w, r)
		return
	}

	// Lineage and model records (lineage.go)
	if s.handleLineageRoutes(w, r) {
		return
	}

	// Object routes
	if strings.HasPrefix(r.URL.Path, "/o/") {
		if r.Method == http.MethodDelete {
			s.handleDeleteObject(w, r)
		} else {
			s.handleGetObject(w, r)
		}
		return
	}

	// Serve static files from embedded filesystem
	if s.publicFS != nil {
		// A composition CID opens on the composition page; the editor cannot read a bundle.
		if r.URL.Path == "/" && s.compositionRedirect(w, r) {
			return
		}

		if r.URL.Path == "/compose.html" && r.URL.Query().Get("cid") != "" {
			s.serveComposePage(w, r)
			return
		}

		// For root path, serve index.html
		if r.URL.Path == "/" {
			data, err := fs.ReadFile(s.publicFS, "index.html")
			if err != nil {
				http.Error(w, "Not found", http.StatusNotFound)
				return
			}
			data, status := s.decorateIndexForShare(r, data)
			data = s.injectAnalytics(data)
			w.Header().Set("Content-Type", "text/html")
			// Short cache so unfurl bots don't thrash, but not immutable —
			// a re-deployed card template should propagate within minutes.
			if r.URL.Query().Get("cid") != "" {
				w.Header().Set("Cache-Control", "public, max-age=300")
			}
			w.WriteHeader(status)
			w.Write(data)
			return
		}

		// /compose.html: a static page with its own share head, counted like "/"
		// (static_pages.go).
		if s.serveComposeStatic(w, r) {
			return
		}

		// The vendored wasm shim is stored gzip-compressed only (wasm.go).
		if s.serveGzippedWasm(w, r) {
			return
		}

		// Serve other static files. The browser modules (petri-solver.js,
		// petri-sim.js, petri-view.js, …) are meant to be importable from
		// ad-hoc pages on other origins — module scripts are always
		// CORS-checked, so without this header a scratch HTML file can't
		// `import "https://pflow.xyz/petri-solver.js"`.
		if strings.HasSuffix(r.URL.Path, ".js") || strings.HasSuffix(r.URL.Path, ".mjs") ||
			strings.HasSuffix(r.URL.Path, ".css") || strings.HasSuffix(r.URL.Path, ".txt") {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		}
		s.serveStatic(w, r)
		return
	}

	http.NotFound(w, r)
}

func main() {
	port := flag.Int("port", 8080, "Port to listen on")
	dataDir := flag.String("data", "./data", "Data directory for storage")
	tabPush := flag.Bool("tab-push", false, "let a Claude session drive linked pflow.xyz pages over /mcp (on by default; PFLOW_TAB_PUSH=0 turns it off, this flag forces it on)")
	flag.Parse()

	// Create storage
	storage := NewFSStorage(*dataDir)

	// Get embedded public filesystem
	publicFS, err := static.Public()
	if err != nil {
		log.Fatalf("Failed to get public filesystem: %v", err)
	}

	// Create server
	server := &Server{
		storage:  storage,
		publicFS: publicFS,
	}

	// The server makes no model calls: people bring their own AI and drive the page over /mcp
	// (docs/design/tab-push.md). The Gemini proxy that used to sit here was removed on 2026-12-06.
	server.configureMCPOAuth(*dataDir)

	// Configure Google Analytics if set
	if gaID := analyticsIDFromEnv(os.Getenv("GOOGLE_ANALYTICS_ID")); gaID != "" {
		server.googleAnalyticsID = gaID
		log.Printf("Google Analytics: %s", gaID)
	}

	server.configureFiles(*dataDir)
	server.configureTabs(os.Getenv, *tabPush)
	configureMCPHide(os.Getenv)
	configureDeploy(*dataDir)
	configureLeanRemote(*dataDir, os.Getenv)

	// Start server
	addr := fmt.Sprintf(":%d", *port)
	log.Printf("Starting server on %s", addr)
	log.Printf("Data directory: %s", *dataDir)
	if err := http.ListenAndServe(addr, server); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

// writeJSON answers with v as JSON, never cached.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
