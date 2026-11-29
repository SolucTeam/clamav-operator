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
	"fmt"

	clamavv1beta1 "github.com/SolucTeam/clamav-operator/api/v1beta1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// listSchedulesIn is the input of the list_schedules tool.
type listSchedulesIn struct {
	// Namespace to list schedules in. Omit for all namespaces (unless the server was started with --namespace).
	Namespace string `json:"namespace,omitempty"`
	// Cluster to list schedules on. Omit to aggregate every cluster the
	// server exposes (single-cluster servers ignore it).
	Cluster string `json:"cluster,omitempty" jsonschema:"cluster name; omit to aggregate all clusters"`
}

// scheduleSummary is a compact view of a ScanSchedule.
type scheduleSummary struct {
	// Cluster the schedule belongs to. Set only in multi-cluster mode.
	Cluster            string  `json:"cluster,omitempty"`
	Namespace          string  `json:"namespace"`
	Name               string  `json:"name"`
	Cron               string  `json:"cron"`
	Suspended          bool    `json:"suspended"`
	ConcurrencyPolicy  string  `json:"concurrencyPolicy,omitempty"`
	ActiveScans        int     `json:"activeScans,omitempty"`
	LastScheduleTime   *string `json:"lastScheduleTime,omitempty"`
	LastSuccessfulTime *string `json:"lastSuccessfulTime,omitempty"`
	NextScheduleTime   *string `json:"nextScheduleTime,omitempty"`
	LastClusterScan    string  `json:"lastClusterScan,omitempty"`
	ScanPolicy         string  `json:"scanPolicy,omitempty"`
}

type listSchedulesOut struct {
	Count     int               `json:"count"`
	Schedules []scheduleSummary `json:"schedules"`
}

func (s *Server) listSchedules(ctx context.Context, req *mcp.CallToolRequest, in listSchedulesIn) (*mcp.CallToolResult, listSchedulesOut, error) {
	ns := s.resolveNamespace(in.Namespace)

	targets, err := s.clustersFor(in.Cluster)
	if err != nil {
		return nil, listSchedulesOut{}, err
	}
	multi := !s.clusters.Single()

	out := listSchedulesOut{}
	for _, t := range targets {
		schedules, err := listSchedulesOnCluster(ctx, t.Client, ns)
		if err != nil {
			return nil, listSchedulesOut{}, fmt.Errorf("%s: %w", t.label(), err)
		}
		if multi {
			for i := range schedules {
				schedules[i].Cluster = t.Name
			}
		}
		out.Schedules = append(out.Schedules, schedules...)
	}
	out.Count = len(out.Schedules)
	return nil, out, nil
}

// listSchedulesOnCluster lists the ScanSchedules of one cluster.
func listSchedulesOnCluster(ctx context.Context, c client.Client, ns string) ([]scheduleSummary, error) {
	var list clamavv1beta1.ScanScheduleList
	if err := c.List(ctx, &list, client.InNamespace(ns)); err != nil {
		return nil, fmt.Errorf("listing ScanSchedules: %w", err)
	}

	out := make([]scheduleSummary, 0, len(list.Items))
	for i := range list.Items {
		sched := &list.Items[i]
		out = append(out, scheduleSummary{
			Namespace:          sched.Namespace,
			Name:               sched.Name,
			Cron:               sched.Spec.Schedule,
			Suspended:          sched.Spec.Suspend,
			ConcurrencyPolicy:  sched.Spec.ConcurrencyPolicy,
			ActiveScans:        len(sched.Status.Active),
			LastScheduleTime:   timeStr(sched.Status.LastScheduleTime),
			LastSuccessfulTime: timeStr(sched.Status.LastSuccessfulTime),
			NextScheduleTime:   timeStr(sched.Status.NextScheduleTime),
			LastClusterScan:    sched.Status.LastClusterScan,
			ScanPolicy:         sched.Spec.ClusterScan.ScanPolicy,
		})
	}
	return out, nil
}

// auditInfo exposes list_schedules counters for the audit trail.
func (o listSchedulesOut) auditInfo() []any { return []any{"count", o.Count} }
