// Package rewrite recommends optimized migration targets for a project and
// tracks a migration as a Kanban board.
//
// The catalog is a curated, editorial ranking, not a benchmark: every entry
// names the official documentation it comes from. A target is offered only as
// an upgrade over the stack the project already uses in that area; a target the
// project already meets or beats is listed as not offered, so ctxforge never
// proposes a downgrade. Nothing here rewrites, transpiles or runs code: the
// board records a plan the user drives.
package rewrite

import (
	"sort"
	"strconv"
	"strings"

	"github.com/tsiract/ctxforge/internal/extract"
)

// Target is one curated, optimized stack a project could migrate to.
type Target struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Area      string   `json:"area"` // backend | data | frontend | mobile | edge | desktop
	Language  string   `json:"language"`
	Toolchain string   `json:"toolchain"`
	Level     int      `json:"level"` // optimization tier within Area; higher is more optimized
	Parts     []string `json:"parts"` // parts of an app this target would own
	Strengths []string `json:"strengths"`
	Tradeoffs []string `json:"tradeoffs"`
	Docs      string   `json:"docs"`
}

// Catalog returns the curated target list in a stable order: by area, then by
// descending level, then by id.
func Catalog() []Target {
	targets := []Target{
		{
			ID: "rust", Label: "Rust", Area: "backend", Language: "Rust",
			Toolchain: "Cargo, tokio, axum", Level: 3,
			Parts:     []string{"http-api", "domain-logic", "background-jobs"},
			Strengths: []string{"memory safety without a garbage collector", "predictable latency and low memory", "a single static binary per service"},
			Tradeoffs: []string{"steeper learning curve", "slower to write than a scripting language", "longer compile times"},
			Docs:      "https://www.rust-lang.org/",
		},
		{
			ID: "go", Label: "Go", Area: "backend", Language: "Go",
			Toolchain: "the standard library, net/http", Level: 2,
			Parts:     []string{"http-api", "domain-logic", "background-jobs"},
			Strengths: []string{"fast builds and a small learning curve", "excellent concurrency for services", "a single static binary per service"},
			Tradeoffs: []string{"less expressive type system", "garbage-collected", "no built-in null safety"},
			Docs:      "https://go.dev/",
		},
		{
			ID: "sqlc", Label: "sqlc", Area: "data", Language: "SQL",
			Toolchain: "sqlc code generation over SQL", Level: 2,
			Parts:     []string{"schema", "queries"},
			Strengths: []string{"SQL is the source of truth", "type-safe generated query code", "no runtime ORM or hidden queries"},
			Tradeoffs: []string{"requires writing SQL", "a code-generation step in the build", "no entity graph or lazy loading"},
			Docs:      "https://sqlc.dev/",
		},
		{
			ID: "svelte-vite", Label: "Svelte 5 + Vite", Area: "frontend", Language: "Svelte",
			Toolchain: "Svelte 5 runes, Vite", Level: 2,
			Parts:     []string{"components", "state", "routing", "build"},
			Strengths: []string{"compiles to small, fast bundles", "no virtual DOM at runtime", "fine-grained reactivity with runes"},
			Tradeoffs: []string{"smaller ecosystem than React", "another framework to learn", "less third-party component choice"},
			Docs:      "https://svelte.dev/",
		},
		{
			ID: "android-kotlin", Label: "Android · Kotlin", Area: "mobile", Language: "Kotlin",
			Toolchain: "Kotlin, Jetpack Compose", Level: 2,
			Parts:     []string{"screens", "platform-integration"},
			Strengths: []string{"native performance and platform APIs", "first-class tooling", "no cross-platform bridge"},
			Tradeoffs: []string{"one platform only", "a separate codebase from iOS", "Kotlin/Gradle learning curve"},
			Docs:      "https://developer.android.com/kotlin",
		},
		{
			ID: "ios-swift", Label: "iOS · Swift", Area: "mobile", Language: "Swift",
			Toolchain: "Swift, SwiftUI", Level: 2,
			Parts:     []string{"screens", "platform-integration"},
			Strengths: []string{"native performance and platform APIs", "first-class tooling", "no cross-platform bridge"},
			Tradeoffs: []string{"one platform only", "a separate codebase from Android", "requires an Apple toolchain"},
			Docs:      "https://developer.apple.com/swift/",
		},
		{
			ID: "cloudflare-worker", Label: "Cloudflare Workers", Area: "edge", Language: "TypeScript",
			Toolchain: "Workers, wrangler", Level: 2,
			Parts:     []string{"routing", "edge-logic"},
			Strengths: []string{"runs in every edge location", "no server to operate", "cold starts measured in milliseconds"},
			Tradeoffs: []string{"vendor-specific runtime and APIs", "CPU and size limits per request", "state needs Durable Objects or a database"},
			Docs:      "https://developers.cloudflare.com/workers/",
		},
		{
			ID: "cloudflare-pages", Label: "Cloudflare Pages", Area: "edge", Language: "TypeScript",
			Toolchain: "Pages, Functions", Level: 2,
			Parts:     []string{"static-assets", "routing"},
			Strengths: []string{"global static delivery with a CDN", "preview deployments per branch", "functions colocated with the assets"},
			Tradeoffs: []string{"best for static and edge output", "runtime limits on Functions", "vendor-specific configuration"},
			Docs:      "https://developers.cloudflare.com/pages/",
		},
		{
			ID: "tauri", Label: "Tauri", Area: "desktop", Language: "Rust",
			Toolchain: "Tauri, a system webview", Level: 2,
			Parts:     []string{"window", "native-integration"},
			Strengths: []string{"small binaries using the system webview", "a Rust core for privileged work", "lower memory than a bundled browser"},
			Tradeoffs: []string{"a Rust core to maintain", "webview differences per OS", "a smaller plugin ecosystem than Electron"},
			Docs:      "https://tauri.app/",
		},
	}
	sort.SliceStable(targets, func(i, j int) bool {
		if targets[i].Area != targets[j].Area {
			return targets[i].Area < targets[j].Area
		}
		if targets[i].Level != targets[j].Level {
			return targets[i].Level > targets[j].Level
		}
		return targets[i].ID < targets[j].ID
	})
	return targets
}

// TargetByID returns the catalog entry with the given id.
func TargetByID(id string) (Target, bool) {
	for _, t := range Catalog() {
		if t.ID == id {
			return t, true
		}
	}
	return Target{}, false
}

// tierRule maps a set of source signals to an optimization tier within an area.
type tierRule struct {
	tier    int
	signals []string
}

// areaRule is the ranked ladder of source stacks for one area. A higher tier
// means a more optimized starting point, so a target is only an upgrade when its
// level is above the project's current tier in the same area.
type areaRule struct {
	area  string
	tiers []tierRule
}

var areaRules = []areaRule{
	{"backend", []tierRule{
		{1, []string{"php", "python", "ruby", "javascript", "typescript", "laravel", "php-composer", "django", "python-project", "ruby-project", "nodejs-backend", "javascript-package"}},
		{2, []string{"java", "kotlin", "c#", "go", "java-maven", "java-gradle", "dotnet", "go-project"}},
		{3, []string{"rust", "c++", "c", "rust-project", "kernel"}},
	}},
	{"data", []tierRule{
		{1, []string{"prisma", "sql"}},
	}},
	{"frontend", []tierRule{
		{1, []string{"react", "vue", "angular", "nextjs", "nuxt", "front-end"}},
		{2, []string{"svelte"}},
	}},
	{"mobile", []tierRule{
		{1, []string{"react-native", "expo", "flutter"}},
		{2, []string{"android", "ios", "kotlin", "swift"}},
	}},
	{"edge", []tierRule{
		{1, []string{"serverless", "hosted-deployment", "vercel", "netlify", "firebase", "procfile"}},
		{2, []string{"cloudflare-workers"}},
	}},
	{"desktop", []tierRule{
		{1, []string{"electron"}},
		{2, []string{"tauri"}},
	}},
}

// areaState is the detected stack for one area.
type areaState struct {
	Area    string
	Present bool
	Tier    int
	Stack   string
}

// tokens collects every lowercase signal a project exposes: languages, platform
// ids/names/kinds, manifest kinds and declared dependency names.
func tokens(f extract.Facts) map[string]bool {
	set := map[string]bool{}
	add := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" {
			set[s] = true
		}
	}
	for _, l := range f.Languages {
		add(l.Name)
	}
	for _, p := range f.Platforms {
		add(p.ID)
		add(p.Name)
		add(p.Kind)
	}
	for _, m := range f.Manifests {
		add(m.Kind)
	}
	for _, d := range f.Dependencies {
		for _, n := range d.Names {
			add(n)
		}
	}
	return set
}

// languageSignals are bare programming-language names. A framework, manifest or
// platform signal is more specific and should name the detected stack, so a
// Node.js backend that also has a stray Python file is reported as a Node.js
// server, never as Python.
var languageSignals = map[string]bool{
	"php": true, "python": true, "ruby": true, "javascript": true, "typescript": true,
	"java": true, "kotlin": true, "c#": true, "go": true, "rust": true, "c++": true,
	"c": true, "swift": true, "sql": true,
}

func sourceStates(f extract.Facts) map[string]areaState {
	set := tokens(f)
	states := map[string]areaState{}
	for _, rule := range areaRules {
		st := areaState{Area: rule.area}
		for _, tr := range rule.tiers {
			// Within a tier, a specific signal (framework, manifest, platform)
			// names the stack; a bare language is only a fallback. This keeps a
			// real backend framework from being masked by any stray source file.
			specific, fallback := "", ""
			for _, sig := range tr.signals {
				if !set[sig] {
					continue
				}
				if languageSignals[sig] {
					if fallback == "" {
						fallback = displaySignal(sig)
					}
					continue
				}
				if specific == "" {
					specific = displaySignal(sig)
				}
			}
			name := specific
			if name == "" {
				name = fallback
			}
			if name == "" {
				continue
			}
			st.Present = true
			if tr.tier > st.Tier {
				st.Tier = tr.tier
				st.Stack = name
			}
		}
		states[rule.area] = st
	}
	return states
}

// displaySignal renders a raw signal as a readable stack name.
func displaySignal(s string) string {
	if d, ok := displayNames[s]; ok {
		return d
	}
	return s
}

var displayNames = map[string]string{
	"php": "PHP", "python": "Python", "ruby": "Ruby", "javascript": "JavaScript", "typescript": "TypeScript",
	"java": "Java", "kotlin": "Kotlin", "c#": "C#", "go": "Go", "rust": "Rust", "c++": "C++", "c": "C",
	"laravel": "Laravel", "php-composer": "PHP (Composer)", "django": "Django", "python-project": "Python",
	"ruby-project": "Ruby", "nodejs-backend": "Node.js server", "javascript-package": "JavaScript/TypeScript",
	"java-maven": "Java (Maven)", "java-gradle": "JVM (Gradle)", "dotnet": ".NET", "go-project": "Go",
	"rust-project": "Rust", "kernel": "a kernel/driver tree",
	"react": "React", "vue": "Vue", "angular": "Angular", "nextjs": "Next.js", "nuxt": "Nuxt",
	"front-end": "a browser front end", "svelte": "Svelte",
	"prisma": "Prisma", "sql": "SQL",
	"react-native": "React Native", "expo": "Expo", "flutter": "Flutter",
	"android": "Android", "ios": "iOS", "swift": "Swift",
	"serverless": "serverless functions", "hosted-deployment": "a hosted deployment",
	"vercel": "Vercel", "netlify": "Netlify", "firebase": "Firebase", "procfile": "a Procfile process",
	"cloudflare-workers": "Cloudflare Workers",
	"electron":           "Electron", "tauri": "Tauri",
}

// Source is the detected stack for one area, as reported to the user.
type Source struct {
	Area  string `json:"area"`
	Stack string `json:"stack"`
	Tier  int    `json:"tier"`
}

// Offer is a target the project can move to. Upgrade is false when the target
// adds a stack the project does not have yet rather than replacing one.
type Offer struct {
	Target  Target `json:"target"`
	Reason  string `json:"reason"`
	Upgrade bool   `json:"upgrade"`
}

// Blocked is a target that is not offered because the project already meets or
// beats it in that area. It is reported, never hidden, so the reason is visible.
type Blocked struct {
	Target Target `json:"target"`
	Reason string `json:"reason"`
}

// Recommendation is the curated brain's single verdict for a project, derived
// from the extracted facts and the catalog — not a dump of every target. It is
// one of:
//
//   - "rewrite": there is a genuine best-fit upgrade; Target names it.
//   - "improvement": every detected area is already on the most optimized
//     curated stack, so a rewrite is not warranted; Improvements lists concrete
//     (optional) additions instead.
//   - "unknown": too little signal to recommend anything.
//
// Alternatives carries the rest of the offer set so the UI can offer a full
// browse without leading with it.
type Recommendation struct {
	Verdict      string        `json:"verdict"` // rewrite | improvement | unknown
	Area         string        `json:"area,omitempty"`
	From         string        `json:"from,omitempty"`   // the project's current stack in Area
	Target       *Target       `json:"target,omitempty"` // the recommended upgrade, when Verdict == rewrite
	Rationale    string        `json:"rationale"`
	Alternatives []Offer       `json:"alternatives"`
	Improvements []Improvement `json:"improvements"`
}

// Improvement is an optional, non-rewrite gain: either a curated addition for
// an area the project does not run yet, or — when there is nothing to add — a
// note that the current stack is already optimal.
type Improvement struct {
	Title  string  `json:"title"`
	Area   string  `json:"area"`
	Detail string  `json:"detail"`
	Target *Target `json:"target,omitempty"`
}

// Suggestion is the whole offer set for a project plus the single
// recommendation the UI leads with.
type Suggestion struct {
	Source         []Source       `json:"source"`
	Offers         []Offer        `json:"offers"`
	Blocked        []Blocked      `json:"blocked"`
	Recommendation Recommendation `json:"recommendation"`
}

// Suggest ranks the catalog against the project's detected stack. It only
// offers upgrades (or genuinely new areas) and lists everything else as
// blocked with a reason, so a downgrade is never proposed. It also reduces all
// of that to one recommendation derived from the analysis so the UI can lead
// with the brain's decision instead of every target.
func Suggest(f extract.Facts) Suggestion {
	states := sourceStates(f)
	su := Suggestion{Source: []Source{}, Offers: []Offer{}, Blocked: []Blocked{}}
	for _, st := range states {
		if st.Present {
			su.Source = append(su.Source, Source{Area: st.Area, Stack: st.Stack, Tier: st.Tier})
		}
	}
	sort.Slice(su.Source, func(i, j int) bool { return su.Source[i].Area < su.Source[j].Area })
	for _, t := range Catalog() {
		st := states[t.Area]
		switch {
		case !st.Present:
			su.Offers = append(su.Offers, Offer{
				Target: t, Upgrade: false,
				Reason: "no " + t.Area + " stack detected; this adds " + t.Label,
			})
		case t.Level > st.Tier:
			su.Offers = append(su.Offers, Offer{
				Target: t, Upgrade: true,
				Reason: st.Stack + " is optimization tier " + strconv.Itoa(st.Tier) + "; " + t.Label + " is tier " + strconv.Itoa(t.Level),
			})
		default:
			su.Blocked = append(su.Blocked, Blocked{
				Target: t,
				Reason: "already at tier " + strconv.Itoa(st.Tier) + " (" + st.Stack + "); " + t.Label + " is tier " + strconv.Itoa(t.Level),
			})
		}
	}
	su.Recommendation = recommend(states, su.Offers)
	return su
}

// recommend reduces the offer set to one verdict. A genuine upgrade for a
// detected area always wins; otherwise, when the project is already optimized,
// it recommends improvements and never a rewrite; with no signal at all it
// declines to recommend.
func recommend(states map[string]areaState, offers []Offer) Recommendation {
	rec := Recommendation{Alternatives: []Offer{}, Improvements: []Improvement{}}

	// Genuine upgrades: a detected area with a strictly more optimized target.
	upgrades := make([]Offer, 0, len(offers))
	for _, o := range offers {
		if o.Upgrade {
			upgrades = append(upgrades, o)
		}
	}
	// Lead with the largest tier jump, then the most optimized target, then id.
	sort.SliceStable(upgrades, func(i, j int) bool {
		di := upgrades[i].Target.Level - states[upgrades[i].Target.Area].Tier
		dj := upgrades[j].Target.Level - states[upgrades[j].Target.Area].Tier
		if di != dj {
			return di > dj
		}
		if upgrades[i].Target.Level != upgrades[j].Target.Level {
			return upgrades[i].Target.Level > upgrades[j].Target.Level
		}
		return upgrades[i].Target.ID < upgrades[j].Target.ID
	})

	if len(upgrades) > 0 {
		best := upgrades[0]
		st := states[best.Target.Area]
		t := best.Target
		rec.Verdict = "rewrite"
		rec.Area = t.Area
		rec.From = st.Stack
		rec.Target = &t
		rec.Rationale = "Your " + t.Area + " stack is " + st.Stack + " (optimization tier " + strconv.Itoa(st.Tier) +
			"). " + t.Label + " is tier " + strconv.Itoa(t.Level) + " and brings " + t.Strengths[0] + "."
		// Everything else stays browsable, without the chosen target.
		for _, o := range offers {
			if o.Target.ID != t.ID {
				rec.Alternatives = append(rec.Alternatives, o)
			}
		}
		return rec
	}

	if len(presentAreas(states)) == 0 {
		rec.Verdict = "unknown"
		rec.Rationale = "No stack was recognized yet, so there is nothing to recommend. Add source files or run extraction first."
		rec.Alternatives = offers
		return rec
	}

	// Already optimized in every detected area: improve, do not rewrite.
	rec.Verdict = "improvement"
	rec.Rationale = "Every area you run is already on the most optimized curated stack, so a rewrite is not warranted. Consider these improvements instead."
	rec.Alternatives = offers
	for _, o := range offers {
		if o.Upgrade {
			continue
		}
		t := o.Target
		rec.Improvements = append(rec.Improvements, Improvement{
			Title:  "Add " + t.Label + " for " + t.Area,
			Area:   t.Area,
			Detail: o.Reason,
			Target: &t,
		})
	}
	if len(rec.Improvements) == 0 {
		rec.Improvements = append(rec.Improvements, Improvement{
			Title:  "Stay the course",
			Area:   "",
			Detail: "No area needs a new stack or a higher tier; keep optimizing in place.",
		})
	}
	return rec
}

// presentAreas returns the detected areas, sorted by area name, for a stable UI.
func presentAreas(states map[string]areaState) []areaState {
	out := make([]areaState, 0, len(states))
	for _, st := range states {
		if st.Present {
			out = append(out, st)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Area < out[j].Area })
	return out
}
