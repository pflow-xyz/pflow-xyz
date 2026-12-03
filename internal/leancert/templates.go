package leancert

import (
	"embed"
	"strings"
	"text/template"
)

// The file is assembled from templates. Each part of a certificate says which
// pflow-lean package it needs: Core (PflowLean.Core, no Mathlib) or the
// verification package (PflowLeanVerify, Core + Mathlib). A file imports
// Core alone unless some part needs the verification package.

// Requirements.
const (
	RequiresCore   = "core"
	RequiresVerify = "verify"
)

// Lean modules each requirement imports.
const (
	coreModule   = "PflowLean.Core"
	verifyModule = "PflowLeanVerify"
)

//go:embed templates/*.tmpl
var templateFS embed.FS

var templates = template.Must(template.New("").ParseFS(templateFS, "templates/*.tmpl"))

func render(name string, data any) string {
	var b strings.Builder
	if err := templates.ExecuteTemplate(&b, name, data); err != nil {
		panic("leancert: template " + name + ": " + err.Error()) // templates are embedded and tested
	}
	return b.String()
}

// stmt is a proved universal or existential statement about the reachable
// markings, `∀ m, RReach … → Phi` or `∃ m, RReach … ∧ Phi`, kept so it can
// be restated over Mathlib's `Set`.
type stmt struct {
	Name   string
	Phi    string
	Exists bool
}

func (g *gen) record(name, phi string, exists bool) {
	g.stmts = append(g.stmts, stmt{name, phi, exists})
}

func (g *gen) requires() string {
	if g.opt.Mathlib && len(g.stmts) > 0 {
		return RequiresVerify
	}
	return RequiresCore
}

func (g *gen) header() string {
	req := g.requires()
	imports := []string{coreModule}
	if req == RequiresVerify {
		imports = []string{verifyModule}
	}
	return render("header.lean.tmpl", struct {
		Version string
		Verify  bool
		Imports []string
	}{LibraryVersion, req == RequiresVerify, imports})
}

func (g *gen) mathlibSection() string {
	if g.requires() != RequiresVerify {
		return ""
	}
	return render("mathlib.lean.tmpl", struct {
		Finite bool
		States int
		Stmts  []stmt
	}{g.needClosed, len(g.space.states), g.stmts})
}
