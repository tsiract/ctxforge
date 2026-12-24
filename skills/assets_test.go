package skills

import (
	"regexp"
	"strings"
	"testing"
)

func TestSkillBundleLinksAndScope(t *testing.T) {
	files, err := Files()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 54 {
		t.Fatalf("expected skill, twenty-two references, and thirty-one workflows, got %d", len(files))
	}
	skill := string(files["SKILL.md"])
	for _, phrase := range []string{"name: ctxforge-analyze", "without seeing or translating the original code", ".ai-context/", "developer-confirmed", "unknown"} {
		if !strings.Contains(skill, phrase) {
			t.Errorf("missing %q", phrase)
		}
	}
	refs := regexp.MustCompile("`(references/[^`]+\\.md)`").FindAllStringSubmatch(skill, -1)
	seen := map[string]bool{}
	for _, r := range refs {
		seen[r[1]] = true
	}
	if len(seen) != 22 {
		t.Fatalf("expected twenty-two unique links, got %d", len(seen))
	}
	for _, ref := range refs {
		if len(files[ref[1]]) < 500 {
			t.Errorf("missing or short reference %s", ref[1])
		}
	}
}

func TestRequestedDocumentsAndWorkflowsAreBundled(t *testing.T) {
	files, err := Files()
	if err != nil {
		t.Fatal(err)
	}
	workflows := []string{"onboarding", "unfamiliar-codebase-orientation", "scope-management", "application-topology", "endpoint-discovery", "integration-discovery", "security-assessment", "cicd-and-deployment", "cross-language-reconstruction", "functional-reverse-engineering", "legacy-quality-assessment", "architecture-normalization", "documentation-engineering", "clarification-interview", "reconstruction-readiness", "context-generation", "context-validation", "context-maintenance", "context-coverage-audit", "code-structure-deep-dive", "task-context-retrieval", "technology-neutral-rebuild", "skill-sharing", "laravel-and-php-apps", "mobile-apps", "desktop-apps", "game-projects", "nodejs-bun-and-serverless", "web-front-ends", "frontend-styling-and-animations", "design-trackers-and-knowledge-tools"}
	for _, name := range workflows {
		if len(files["workflows/"+name+".md"]) < 350 {
			t.Errorf("missing or short workflow %s", name)
		}
	}
	doc := string(files["references/09-document-catalog.md"])
	for _, name := range []string{"product-overview", "functional-capabilities", "domain-model", "business-workflows", "business-rules", "state-machines", "data-contracts", "api-contracts", "integration-contracts", "authorization-model", "security-requirements", "cicd-and-release", "deployment-architecture", "operational-requirements", "failure-behavior", "non-functional-requirements", "acceptance-criteria", "target-architecture", "known-deviations", "external-services", "rebuild-guide"} {
		if !strings.Contains(doc, "`"+name+".md`") {
			t.Errorf("missing output %s", name)
		}
	}
	for _, name := range []string{"10-documentation-standard", "11-capability-abstraction", "12-rebuild-blueprint", "13-third-party-services", "14-ctxforge-cli", "15-language-and-platform-neutrality", "16-rag-and-external-knowledge", "17-reverse-engineering-pattern", "18-context-index-and-wiring", "19-external-skills", "20-coverage-and-evidence-integrity", "21-code-structure-and-deep-dive", "22-skill-sharing"} {
		if len(files["references/"+name+".md"]) < 500 {
			t.Errorf("missing or short reference %s", name)
		}
	}
}
