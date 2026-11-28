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
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	clamavv1beta1 "github.com/SolucTeam/clamav-operator/api/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// testKubeconfig writes a mono-context kubeconfig for the given context
// name and server URL, and returns its path.
func testKubeconfig(t *testing.T, dir, name, server string) string {
	t.Helper()
	content := `apiVersion: v1
kind: Config
clusters:
- cluster:
    server: ` + server + `
    insecure-skip-tls-verify: true
  name: ` + name + `
users:
- name: agent
  user:
    token: agent-token
contexts:
- context:
    cluster: ` + name + `
    user: agent
  name: ` + name + `
current-context: ` + name + `
`
	path := filepath.Join(dir, name+".kubeconfig")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestSplitKubeconfigPaths(t *testing.T) {
	assert.Nil(t, SplitKubeconfigPaths(""))
	assert.Nil(t, SplitKubeconfigPaths("  "))
	assert.Equal(t, []string{"/a/kubeconfig"}, SplitKubeconfigPaths("/a/kubeconfig"))
	assert.Equal(t, []string{"/a/kubeconfig", "/b/kubeconfig"}, SplitKubeconfigPaths("/a/kubeconfig, /b/kubeconfig"))
	// Trailing separators and blanks are dropped.
	assert.Equal(t, []string{"/a"}, SplitKubeconfigPaths(",/a, "))
}

func TestNewKubeconfigClusterSet(t *testing.T) {
	dir := t.TempDir()
	main := testKubeconfig(t, dir, "zex-prod-main", "https://main.example.com:6443")
	dmz := testKubeconfig(t, dir, "zex-prod-dmz", "https://dmz.example.com:6443")

	cs, err := NewKubeconfigClusterSet([]string{main, dmz})
	require.NoError(t, err)
	assert.False(t, cs.Single())
	assert.Equal(t, []string{"zex-prod-main", "zex-prod-dmz"}, cs.Names())

	c, ok := cs.Get("zex-prod-dmz")
	require.True(t, ok)
	assert.Equal(t, "https://dmz.example.com:6443", c.Config.Host)

	_, ok = cs.Get("unknown")
	assert.False(t, ok)
}

func TestNewKubeconfigClusterSet_Errors(t *testing.T) {
	dir := t.TempDir()

	// Missing file.
	_, err := NewKubeconfigClusterSet([]string{filepath.Join(dir, "nope")})
	require.Error(t, err)

	// Duplicate context names across files.
	a := testKubeconfig(t, dir, "dup", "https://a.example.com")
	b := testKubeconfig(t, dir, "dup", "https://b.example.com")
	_, err = NewKubeconfigClusterSet([]string{a, b})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate cluster name")

	// Multi-context file without current-context.
	multi := filepath.Join(dir, "multi.kubeconfig")
	require.NoError(t, os.WriteFile(multi, []byte(`apiVersion: v1
kind: Config
clusters:
- cluster: {server: "https://a.example.com"}
  name: a
- cluster: {server: "https://b.example.com"}
  name: b
contexts:
- context: {cluster: a, user: u}
  name: a
- context: {cluster: b, user: u}
  name: b
users:
- name: u
  user: {}
`), 0o600))
	_, err = NewKubeconfigClusterSet([]string{multi})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no current-context")
}

func TestNewClusterSet_Validation(t *testing.T) {
	c := fake.NewClientBuilder().WithScheme(Scheme()).Build()

	_, err := NewClusterSet(nil)
	require.Error(t, err)

	_, err = NewClusterSet([]*Cluster{nil})
	require.Error(t, err)

	// Duplicate names.
	_, err = NewClusterSet([]*Cluster{
		{Name: "main", Client: c},
		{Name: "main", Client: c},
	})
	require.Error(t, err)

	// Empty name only allowed for a single cluster.
	_, err = NewClusterSet([]*Cluster{
		{Name: "", Client: c},
		{Name: "main", Client: c},
	})
	require.Error(t, err)

	cs, err := NewClusterSet([]*Cluster{{Name: "", Client: c}})
	require.NoError(t, err)
	assert.True(t, cs.Single())
}

// newFakeCluster builds a named one-entry cluster set around a fake
// client preloaded with objs.
func newFakeCluster(name string, objs ...client.Object) *Cluster {
	builder := fake.NewClientBuilder().WithScheme(Scheme())
	for _, o := range objs {
		builder.WithObjects(o)
	}
	return &Cluster{Name: name, Client: builder.Build()}
}

// newMultiServer builds a Server over the given clusters.
func newMultiServer(t *testing.T, clusters ...*Cluster) *Server {
	t.Helper()
	cs, err := NewClusterSet(clusters)
	require.NoError(t, err)
	return &Server{clusters: cs}
}

func TestTargets_SingleCluster(t *testing.T) {
	s := newFakeServer(t, "")

	// Empty request resolves to the only cluster.
	targets, err := s.clustersFor("")
	require.NoError(t, err)
	require.Len(t, targets, 1)

	// A non-empty unknown name is rejected.
	_, err = s.clustersFor("nowhere")
	require.Error(t, err)
	_, err = s.oneCluster("nowhere")
	require.Error(t, err)
}

func TestTargets_MultiCluster(t *testing.T) {
	s := newMultiServer(t, newFakeCluster("main"), newFakeCluster("dmz"))

	// Empty request aggregates all clusters.
	targets, err := s.clustersFor("")
	require.NoError(t, err)
	require.Len(t, targets, 2)

	// A known name targets exactly that cluster.
	targets, err = s.clustersFor("dmz")
	require.NoError(t, err)
	require.Len(t, targets, 1)
	assert.Equal(t, "dmz", targets[0].Name)

	// Unknown name rejected with the available names.
	_, err = s.clustersFor("nowhere")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "main, dmz")

	// Point lookups require an explicit cluster.
	_, err = s.oneCluster("")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cluster is required")
}

func TestListScans_MultiCluster_Aggregates(t *testing.T) {
	now := metav1.NewTime(time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC))
	scanOn := func(name string) *clamavv1beta1.ClusterScan {
		return &clamavv1beta1.ClusterScan{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "clamav-system", CreationTimestamp: now},
			Status:     clamavv1beta1.ClusterScanStatus{Phase: clamavv1beta1.ClusterScanPhaseCompleted},
		}
	}
	s := newMultiServer(t,
		newFakeCluster("main", scanOn("cs-main")),
		newFakeCluster("dmz", scanOn("cs-dmz")),
	)

	// Aggregated: both clusters, entries tagged.
	_, out, err := s.listScans(context.Background(), nil, listScansIn{})
	require.NoError(t, err)
	require.Len(t, out.Scans, 2)
	assert.Equal(t, 2, out.Count)
	byName := map[string]string{}
	for _, sc := range out.Scans {
		byName[sc.Name] = sc.Cluster
	}
	assert.Equal(t, "main", byName["cs-main"])
	assert.Equal(t, "dmz", byName["cs-dmz"])

	// Targeted: one cluster only.
	_, out, err = s.listScans(context.Background(), nil, listScansIn{Cluster: "dmz"})
	require.NoError(t, err)
	require.Len(t, out.Scans, 1)
	assert.Equal(t, "dmz", out.Scans[0].Cluster)
	assert.Equal(t, "cs-dmz", out.Scans[0].Name)

	// Unknown cluster rejected.
	_, _, err = s.listScans(context.Background(), nil, listScansIn{Cluster: "nope"})
	require.Error(t, err)
}

func TestListInfections_MultiCluster_Aggregates(t *testing.T) {
	infected := func(name, node string) *clamavv1beta1.NodeScan {
		return testInfectedNodeScan(name, node,
			clamavv1beta1.InfectedFile{Path: "/etc/passwd", Viruses: []string{"EICAR"}, Size: 68})
	}
	s := newMultiServer(t,
		newFakeCluster("main", infected("scan-a", "node-1")),
		newFakeCluster("dmz", infected("scan-b", "node-2")),
	)

	_, out, err := s.listInfections(context.Background(), nil, listInfectionsIn{})
	require.NoError(t, err)
	require.Len(t, out.Infections, 2)
	assert.Equal(t, 2, out.Count)
	// Sorted by cluster then node (dmz < main alphabetically).
	assert.Equal(t, "dmz", out.Infections[0].Cluster)
	assert.Equal(t, "node-2", out.Infections[0].Node)
	assert.Equal(t, "main", out.Infections[1].Cluster)
	assert.Equal(t, "node-1", out.Infections[1].Node)
}

func TestGetScan_MultiCluster_RequiresCluster(t *testing.T) {
	scan := &clamavv1beta1.ClusterScan{
		ObjectMeta: metav1.ObjectMeta{Name: "cs-1", Namespace: "clamav-system"},
		Status:     clamavv1beta1.ClusterScanStatus{Phase: clamavv1beta1.ClusterScanPhaseCompleted},
	}
	s := newMultiServer(t, newFakeCluster("main", scan), newFakeCluster("dmz"))

	// Missing cluster -> explicit error.
	_, _, err := s.getScan(context.Background(), nil, getScanIn{Name: "cs-1"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cluster is required")

	// With cluster -> found and tagged.
	_, out, err := s.getScan(context.Background(), nil, getScanIn{Name: "cs-1", Namespace: "clamav-system", Cluster: "main"})
	require.NoError(t, err)
	assert.Equal(t, "main", out.Cluster)
	assert.Equal(t, "cs-1", out.Name)
}

func TestGetClusterStatus_MultiCluster_Totals(t *testing.T) {
	scan := func(name string, infected int64) *clamavv1beta1.NodeScan {
		return testNodeScan(name, "node-"+name, clamavv1beta1.NodeScanPhaseCompleted, 100, infected)
	}
	s := newMultiServer(t,
		newFakeCluster("main", scan("a", 3)),
		newFakeCluster("dmz", scan("b", 5)),
	)

	_, out, err := s.getClusterStatus(context.Background(), nil, getClusterStatusIn{})
	require.NoError(t, err)
	require.Len(t, out.Clusters, 2)
	assert.Equal(t, "main", out.Clusters[0].Cluster)
	assert.Equal(t, "dmz", out.Clusters[1].Cluster)

	assert.Equal(t, 2, out.Totals.Clusters)
	assert.Equal(t, 2, out.Totals.TotalNodeScans)
	assert.Equal(t, int64(200), out.Totals.TotalFilesScanned)
	assert.Equal(t, int64(8), out.Totals.TotalFilesInfected)
	assert.Equal(t, 2, out.Totals.InfectedNodes)

	// Targeted: totals cover one cluster only.
	_, out, err = s.getClusterStatus(context.Background(), nil, getClusterStatusIn{Cluster: "dmz"})
	require.NoError(t, err)
	require.Len(t, out.Clusters, 1)
	assert.Equal(t, int64(5), out.Totals.TotalFilesInfected)
}
