/*
Copyright 2025 The ClamAV Operator Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package mcpserver

import (
	"fmt"
	"os"
	"strings"

	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"
	ctrlcfg "sigs.k8s.io/controller-runtime/pkg/client/config"
)

// Cluster is one Kubernetes cluster exposed by the MCP server.
type Cluster struct {
	// Name identifies the cluster in tool outputs and in the optional
	// "cluster" parameter of the tools. It is the kubeconfig context
	// name. It is empty for the single ambient cluster, in which case
	// results are not tagged (single-cluster deployments keep the exact
	// pre-multi-cluster output shape).
	Name string

	// Client lists the ClamAV resources on this cluster.
	Client client.Client

	// Config is the rest.Config behind Client. It is cloned per request
	// when the authenticator needs per-caller variants (impersonation,
	// caller tokens).
	Config *rest.Config
}

// label renders the cluster for error messages.
func (c *Cluster) label() string {
	if c.Name == "" {
		return "cluster"
	}
	return fmt.Sprintf("cluster %q", c.Name)
}

// ClusterSet is the ordered set of Kubernetes clusters this MCP server
// exposes. A one-cluster set is the single-cluster mode: tools then never
// tag results and reject a non-empty cluster parameter.
type ClusterSet struct {
	clusters []*Cluster
}

// NewClusterSet validates and wraps the given clusters. Names must be
// unique (the empty name is reserved for the single ambient cluster).
func NewClusterSet(clusters []*Cluster) (*ClusterSet, error) {
	if len(clusters) == 0 {
		return nil, fmt.Errorf("empty cluster set")
	}
	seen := map[string]bool{}
	for i, c := range clusters {
		if c == nil || c.Client == nil {
			return nil, fmt.Errorf("cluster %d is not initialized", i)
		}
		if c.Name == "" && len(clusters) > 1 {
			return nil, fmt.Errorf("the empty cluster name is reserved for single-cluster mode")
		}
		if c.Name != "" {
			if seen[c.Name] {
				return nil, fmt.Errorf("duplicate cluster name %q", c.Name)
			}
			seen[c.Name] = true
		}
	}
	return &ClusterSet{clusters: clusters}, nil
}

// NewAmbientClusterSet builds a one-cluster set from the standard
// configuration resolution order (handled by controller-runtime):
//
//  1. the --kubeconfig flag (auto-registered by controller-runtime)
//  2. the KUBECONFIG environment variable
//  3. the in-cluster service account config
//  4. $HOME/.kube/config
func NewAmbientClusterSet() (*ClusterSet, error) {
	cfg, err := ctrlcfg.GetConfig()
	if err != nil {
		return nil, fmt.Errorf("resolving Kubernetes configuration: %w", err)
	}
	c, err := client.New(cfg, client.Options{Scheme: Scheme()})
	if err != nil {
		return nil, fmt.Errorf("building Kubernetes client: %w", err)
	}
	return NewClusterSet([]*Cluster{{Client: c, Config: cfg}})
}

// NewKubeconfigClusterSet builds a multi-cluster set from kubeconfig
// files, one cluster per file. The cluster name is the kubeconfig context
// name: each file must therefore hold exactly one context, or set
// current-context. An empty path list selects the ambient configuration
// (see NewAmbientClusterSet).
func NewKubeconfigClusterSet(paths []string) (*ClusterSet, error) {
	if len(paths) == 0 {
		return NewAmbientClusterSet()
	}
	clusters := make([]*Cluster, 0, len(paths))
	for _, p := range paths {
		c, err := clusterFromKubeconfig(p)
		if err != nil {
			return nil, err
		}
		clusters = append(clusters, c)
	}
	return NewClusterSet(clusters)
}

// clusterFromKubeconfig builds one Cluster from a kubeconfig file.
func clusterFromKubeconfig(path string) (*Cluster, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading kubeconfig: %w", err)
	}
	raw, err := clientcmd.Load(data)
	if err != nil {
		return nil, fmt.Errorf("parsing kubeconfig %s: %w", path, err)
	}

	name := raw.CurrentContext
	if name == "" {
		if len(raw.Contexts) != 1 {
			return nil, fmt.Errorf(
				"kubeconfig %s holds %d contexts and no current-context: set current-context or provide one context per file",
				path, len(raw.Contexts))
		}
		for ctxName := range raw.Contexts {
			name = ctxName
		}
	}
	if _, ok := raw.Contexts[name]; !ok {
		return nil, fmt.Errorf("kubeconfig %s: current-context %q not found", path, name)
	}

	cfg, err := clientcmd.NewNonInteractiveClientConfig(*raw, name, &clientcmd.ConfigOverrides{}, nil).ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("building config from kubeconfig %s: %w", path, err)
	}
	c, err := client.New(cfg, client.Options{Scheme: Scheme()})
	if err != nil {
		return nil, fmt.Errorf("building client for cluster %q: %w", name, err)
	}
	return &Cluster{Name: name, Client: c, Config: cfg}, nil
}

// SplitKubeconfigPaths splits a --kubeconfig flag value into individual
// file paths. Paths are separated by commas and trimmed. An empty or
// blank value yields nil.
func SplitKubeconfigPaths(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Single reports whether the set holds at most one cluster (single-cluster
// mode).
func (cs *ClusterSet) Single() bool { return len(cs.clusters) <= 1 }

// All returns the clusters in declaration order.
func (cs *ClusterSet) All() []*Cluster { return cs.clusters }

// First returns the first cluster (the only one in single-cluster mode).
func (cs *ClusterSet) First() *Cluster {
	if len(cs.clusters) == 0 {
		return nil
	}
	return cs.clusters[0]
}

// Get returns the cluster with the given name.
func (cs *ClusterSet) Get(name string) (*Cluster, bool) {
	for _, c := range cs.clusters {
		if c.Name == name {
			return c, true
		}
	}
	return nil, false
}

// Names returns the cluster names in declaration order. The empty ambient
// name is skipped.
func (cs *ClusterSet) Names() []string {
	out := make([]string, 0, len(cs.clusters))
	for _, c := range cs.clusters {
		if c.Name != "" {
			out = append(out, c.Name)
		}
	}
	return out
}

// impersonate derives a new ClusterSet whose clients impersonate the given
// groups on every cluster. The source set is left untouched. Used by the
// OIDC authenticator: only groups are ever impersonated (never arbitrary
// users), and the impersonation permission is restricted by resourceNames
// to the expected group.
func (cs *ClusterSet) impersonate(groups []string) (*ClusterSet, error) {
	out := make([]*Cluster, 0, len(cs.clusters))
	for _, c := range cs.clusters {
		cfg := rest.CopyConfig(c.Config)
		cfg.BearerToken = ""
		cfg.BearerTokenFile = ""
		cfg.Username = ""
		cfg.Password = ""
		cfg.ExecProvider = nil
		cfg.AuthProvider = nil
		cfg.Impersonate = rest.ImpersonationConfig{Groups: groups}

		client, err := client.New(cfg, client.Options{Scheme: Scheme()})
		if err != nil {
			return nil, fmt.Errorf("%s: building impersonated Kubernetes client: %w", c.label(), err)
		}
		out = append(out, &Cluster{Name: c.Name, Client: client, Config: cfg})
	}
	return &ClusterSet{clusters: out}, nil
}
