package integrations

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The n8n integration registry is a project file, not a table: ctxforge keeps no
// connector of its own, so a configured integration is just a record of which
// n8n node the user enabled and the parameters its node needs. Both the
// workflow id and the n8n base URL are managed for the user — the id is derived
// from the node and the base URL lives once in Settings — so the page never
// asks for either. Storing the registry as a project file keeps the CLI and the
// UI on one source of truth without touching the flat database.

const registryFile = "registry.json"

// Instance is one configured integration: an n8n catalog node, whether it is
// enabled, and the parameters its node needs. ctxforge stores no secret of its
// own — credentials belong to n8n. The workflow id is derived from the node so
// ctxforge manages it; the base URL is shared across every integration and set
// once in Settings.
type Instance struct {
	ID         string            `json:"id"`
	Node       string            `json:"node"`
	WorkflowID string            `json:"workflowId"`
	Enabled    bool              `json:"enabled"`
	Params     map[string]string `json:"params,omitempty"`
	Note       string            `json:"note,omitempty"`
	AddedAt    string            `json:"addedAt,omitempty"`
}

// Registry is the project file that records the integrations a user added.
type Registry struct {
	Host      string     `json:"host"`
	Schema    int        `json:"schema_version"`
	Instances []Instance `json:"instances"`
}

// registryPath returns the project file that holds the added integrations.
func registryPath(root string) string { return filepath.Join(Dir(root), registryFile) }

// LoadRegistry reads the n8n integration registry. A missing file is not an
// error: it returns an empty registry so the page opens before anything is
// added.
func LoadRegistry(root string) (Registry, error) {
	data, err := os.ReadFile(registryPath(root))
	if err != nil {
		if os.IsNotExist(err) {
			return Registry{Host: Host, Schema: SchemaVersion, Instances: []Instance{}}, nil
		}
		return Registry{}, err
	}
	var reg Registry
	if err := json.Unmarshal(data, &reg); err != nil {
		return Registry{}, fmt.Errorf("read n8n registry: %w", err)
	}
	reg.Host = Host
	reg.Schema = SchemaVersion
	if reg.Instances == nil {
		reg.Instances = []Instance{}
	}
	return reg, nil
}

// saveRegistry writes the registry atomically so a crash cannot truncate it.
func saveRegistry(root string, reg Registry) error {
	dir := Dir(root)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	reg.Host = Host
	reg.Schema = SchemaVersion
	if reg.Instances == nil {
		reg.Instances = []Instance{}
	}
	data, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	path := registryPath(root)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// AddInstance adds or updates the configuration for one catalog node. The node
// must be one of the catalog entries, so ctxforge cannot record an integration
// it does not know about. There is one configuration per node: the node id is
// its instance id and the workflow id is derived from it, so adding a service
// that is already present updates it in place rather than creating a duplicate.
func AddInstance(root string, in Instance) (Registry, error) {
	in.Node = strings.TrimSpace(in.Node)
	if _, ok := NodeByID(in.Node); !ok {
		return Registry{}, fmt.Errorf("unknown n8n integration %q", in.Node)
	}
	reg, err := LoadRegistry(root)
	if err != nil {
		return Registry{}, err
	}
	in.Note = strings.TrimSpace(in.Note)
	if in.Params == nil {
		in.Params = map[string]string{}
	}
	in.ID = in.Node
	in.WorkflowID = workflowIDFor(in.Node)
	for i := range reg.Instances {
		if reg.Instances[i].Node == in.Node {
			in.AddedAt = reg.Instances[i].AddedAt
			reg.Instances[i] = in
			return reg, saveRegistry(root, reg)
		}
	}
	if in.AddedAt == "" {
		in.AddedAt = now()
	}
	reg.Instances = append(reg.Instances, in)
	return reg, saveRegistry(root, reg)
}

// SetEnabled flips the enabled flag of a configured node without touching its
// parameters, so disabling an integration keeps its configuration for later.
func SetEnabled(root, node string, enabled bool) (Registry, error) {
	reg, err := LoadRegistry(root)
	if err != nil {
		return Registry{}, err
	}
	for i := range reg.Instances {
		if reg.Instances[i].Node == node {
			reg.Instances[i].Enabled = enabled
			return reg, saveRegistry(root, reg)
		}
	}
	return Registry{}, fmt.Errorf("%s is not in the integration registry", node)
}

// RemoveInstance deletes a configured integration.
func RemoveInstance(root, id string) (Registry, error) {
	reg, err := LoadRegistry(root)
	if err != nil {
		return Registry{}, err
	}
	kept := reg.Instances[:0]
	found := false
	for _, in := range reg.Instances {
		if in.ID == id {
			found = true
			continue
		}
		kept = append(kept, in)
	}
	if !found {
		return Registry{}, fmt.Errorf("%s is not in the integration registry", id)
	}
	reg.Instances = kept
	return reg, saveRegistry(root, reg)
}

// workflowIDFor derives the stable n8n workflow id for a node. ctxforge manages
// the id so the user never types one; it is deterministic so re-saving a node
// resolves to the same workflow.
func workflowIDFor(node string) string { return "ctxforge-" + node }

func now() string { return time.Now().UTC().Format(time.RFC3339) }
