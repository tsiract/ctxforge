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
// n8n node the user wired up, the workflow id it lives in and the parameters
// they set. Storing it as a project file keeps the CLI and the UI on one source
// of truth without touching the flat database.

const registryFile = "registry.json"

// Instance is one configured integration: an n8n catalog node plus the workflow
// id it lives in and the parameters the user configured. ctxforge stores no
// secret of its own — credentials belong to n8n.
type Instance struct {
	ID         string            `json:"id"`
	Node       string            `json:"node"`
	WorkflowID string            `json:"workflowId"`
	BaseURL    string            `json:"baseUrl,omitempty"`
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

// AddInstance adds or updates a configured integration. The node must be one of
// the catalog entries, so ctxforge cannot record an integration it does not
// know about; a blank id is generated from the node id.
func AddInstance(root string, in Instance) (Registry, error) {
	in.Node = strings.TrimSpace(in.Node)
	if _, ok := NodeByID(in.Node); !ok {
		return Registry{}, fmt.Errorf("unknown n8n integration %q", in.Node)
	}
	reg, err := LoadRegistry(root)
	if err != nil {
		return Registry{}, err
	}
	in.ID = strings.TrimSpace(in.ID)
	in.WorkflowID = strings.TrimSpace(in.WorkflowID)
	in.BaseURL = strings.TrimSpace(in.BaseURL)
	in.Note = strings.TrimSpace(in.Note)
	if in.Params == nil {
		in.Params = map[string]string{}
	}
	if in.ID == "" {
		in.ID = uniqueInstanceID(reg, in.Node)
	}
	replaced := false
	for i := range reg.Instances {
		if reg.Instances[i].ID == in.ID {
			if in.AddedAt == "" {
				in.AddedAt = reg.Instances[i].AddedAt
			}
			reg.Instances[i] = in
			replaced = true
			break
		}
	}
	if !replaced {
		if in.AddedAt == "" {
			in.AddedAt = now()
		}
		reg.Instances = append(reg.Instances, in)
	}
	return reg, saveRegistry(root, reg)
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

// uniqueInstanceID builds a stable id from the node id, suffixing a counter if
// that id is already taken so two instances of one integration can coexist.
func uniqueInstanceID(reg Registry, node string) string {
	taken := map[string]bool{}
	for _, in := range reg.Instances {
		taken[in.ID] = true
	}
	id := node
	if id == "" {
		id = "integration"
	}
	for n := 2; taken[id]; n++ {
		id = fmt.Sprintf("%s-%d", node, n)
	}
	return id
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }
