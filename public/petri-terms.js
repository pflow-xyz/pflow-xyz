// Generated from cmd/webserver/mcp_glossary.go and the locked ontology by `make terms`: do not edit by hand.
// The terms a result uses, with the page that explains each (petri-term-links.js draws the links).

/** term -> its label and its page */
export const TERMS = {
    "arc": {
        "iri": "https://ontology.pflow.xyz/term/arc",
        "label": "Arc"
    },
    "bounded": {
        "iri": "https://ontology.pflow.xyz/term/bounded",
        "label": "Bounded"
    },
    "cid": {
        "iri": "https://ontology.pflow.xyz/term/cid",
        "label": "CID"
    },
    "conservation-law": {
        "iri": "https://ontology.pflow.xyz/term/conservation-law",
        "label": "Conservation law"
    },
    "deadlock": {
        "iri": "https://ontology.pflow.xyz/term/deadlock",
        "label": "Deadlock"
    },
    "enabled": {
        "iri": "https://ontology.pflow.xyz/term/enabled",
        "label": "Enabled"
    },
    "firing-rule": {
        "iri": "https://ontology.pflow.xyz/term/firing-rule",
        "label": "Firing rule"
    },
    "incidence-matrix": {
        "iri": "https://ontology.pflow.xyz/term/incidence-matrix",
        "label": "Incidence matrix"
    },
    "liveness": {
        "iri": "https://ontology.pflow.xyz/term/liveness",
        "label": "Liveness"
    },
    "marking": {
        "iri": "https://ontology.pflow.xyz/term/marking",
        "label": "Marking"
    },
    "mass-action-kinetics": {
        "iri": "https://ontology.pflow.xyz/term/mass-action-kinetics",
        "label": "Mass-action kinetics"
    },
    "ode": {
        "iri": "https://ontology.pflow.xyz/term/ode",
        "label": "ODE"
    },
    "p-invariant": {
        "iri": "https://ontology.pflow.xyz/term/p-invariant",
        "label": "P-invariant"
    },
    "place": {
        "iri": "https://ontology.pflow.xyz/term/place",
        "label": "Place"
    },
    "reachability-graph": {
        "iri": "https://ontology.pflow.xyz/term/reachability-graph",
        "label": "Reachability graph"
    },
    "sde": {
        "iri": "https://ontology.pflow.xyz/term/sde",
        "label": "SDE"
    },
    "ssa": {
        "iri": "https://ontology.pflow.xyz/term/ssa",
        "label": "SSA"
    },
    "transition": {
        "iri": "https://ontology.pflow.xyz/term/transition",
        "label": "Transition"
    }
};

/** a verdict's property kind -> its term */
export const KIND_TERMS = {
    "bounded": "bounded",
    "conserves": "conservation-law",
    "deadlock-free": "deadlock",
    "l4-live": "liveness",
    "live": "liveness",
    "reachable": "reachability-graph",
    "unreachable": "reachability-graph"
};

/** tool -> a field of its answer -> its term */
export const FIELD_TERMS = {
    "pflow_artifact": {
        "cid": "cid",
        "p_invariants": "p-invariant",
        "verdicts": "deadlock"
    },
    "pflow_cid": {
        "cid": "cid"
    },
    "pflow_fire": {
        "enabled": "enabled",
        "fired": "firing-rule",
        "marking": "marking"
    },
    "pflow_incidence": {
        "matrix": "incidence-matrix"
    },
    "pflow_info": {
        "arcs": "arc",
        "enabled": "enabled",
        "marking": "marking",
        "places": "place",
        "transitions": "transition"
    },
    "pflow_invariants": {
        "conservative": "conservation-law",
        "p_invariants": "p-invariant",
        "structurally_bounded": "bounded"
    },
    "pflow_reachability": {
        "bounded": "bounded",
        "deadlocks": "deadlock",
        "live": "liveness",
        "states": "reachability-graph"
    },
    "pflow_sde": {
        "final_sd": "sde"
    },
    "pflow_simulate": {
        "engine": "ode",
        "rates": "mass-action-kinetics"
    },
    "pflow_ssa": {
        "times": "ssa"
    }
};
