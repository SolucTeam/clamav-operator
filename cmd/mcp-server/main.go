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

// Command mcp-server is a read-only MCP (Model Context Protocol) server
// exposing the ClamAV Operator custom resources to AI agents.
//
// Two transports are supported:
//
//   - stdio (default): a local process launched by the MCP client,
//     authenticated with the ambient kubeconfig or in-cluster credentials.
//
//   - http: a Streamable HTTP endpoint for in-cluster team deployment.
//     Callers authenticate with a Bearer token validated via the
//     Kubernetes TokenReview API; every request then runs with the
//     caller's own RBAC.
//
//     clamav-operator-mcp --transport=http --http-addr=:8080 --auth=tokenreview
//
// Multi-cluster: pass several comma-separated kubeconfig paths to
// --kubeconfig (one mono-context kubeconfig per target cluster, the
// context name being the cluster name). Tools then aggregate results
// across clusters and accept an optional "cluster" parameter. Requires
// auth=oidc or auth=none.
//
// On stdio, all logging goes to stderr (stdout carries the MCP protocol).
// On HTTP, logs go to stdout for container log collection.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	"github.com/SolucTeam/clamav-operator/internal/mcpserver"
)

// mcpVersion is overridden at build time via -ldflags.
var mcpVersion = "dev"

func main() {
	var transport string
	var httpAddr string
	var authRaw string
	var namespace string
	var oidcCfg mcpserver.OIDCConfig

	// NOTE: controller-runtime auto-registers the --kubeconfig flag.
	flag.StringVar(&transport, "transport", "stdio",
		"MCP transport: \"stdio\" (local MCP client) or \"http\" (in-cluster Streamable HTTP)")
	flag.StringVar(&httpAddr, "http-addr", ":8080",
		"listen address in http transport mode")
	flag.StringVar(&authRaw, "auth", "tokenreview",
		"HTTP caller authentication: \"tokenreview\" (Bearer token validated via TokenReview, per-user RBAC), \"oidc\" (Bearer JWT validated against an OIDC issuer, per-identity impersonation) or \"none\" (ambient credentials)")
	flag.StringVar(&namespace, "namespace", "",
		"restrict every tool to this namespace (defaults to all namespaces readable by the caller's RBAC)")

	// OIDC options (auth=oidc).
	flag.StringVar(&oidcCfg.IssuerURL, "oidc-issuer-url", "",
		"auth=oidc: issuer URL whose tokens are accepted (must match the \"iss\" claim)")
	flag.StringVar(&oidcCfg.Audience, "oidc-audience", "",
		"auth=oidc: expected \"aud\" claim of accepted tokens (e.g. one audience per environment)")
	flag.StringVar(&oidcCfg.JWKSURL, "oidc-jwks-url", "",
		"auth=oidc: JSON Web Key Set URL (defaults to discovery on --oidc-issuer-url)")
	flag.StringVar(&oidcCfg.GroupsClaim, "oidc-groups-claim", "groups",
		"auth=oidc: JWT claim carrying the caller's groups")
	flag.StringVar(&oidcCfg.UsernameClaim, "oidc-username-claim", "preferred_username",
		"auth=oidc: JWT claim used as the impersonated user name (falls back to \"sub\")")
	flag.StringVar(&oidcCfg.RequiredGroup, "oidc-required-group", "",
		"auth=oidc: group the token must carry (empty disables the check)")
	flag.StringVar(&oidcCfg.IntrospectionURL, "oidc-introspection-url", "",
		"auth=oidc: RFC 7662 introspection endpoint for revocation checks (empty disables them)")
	flag.StringVar(&oidcCfg.ClientID, "oidc-client-id", "",
		"auth=oidc: client id for the introspection endpoint (optional)")
	flag.StringVar(&oidcCfg.ClientSecret, "oidc-client-secret", "",
		"auth=oidc: client secret for the introspection endpoint (optional)")
	caFile := flag.String("oidc-ca-file", "",
		"auth=oidc: PEM file with the CA bundle verifying the issuer's TLS certificate (private CA)")

	showVersion := flag.Bool("version", false, "print version and exit")

	opts := zap.Options{
		Development: false,
	}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	if *showVersion {
		fmt.Println(mcpVersion)
		return
	}

	if transport != "stdio" && transport != "http" {
		fmt.Fprintf(os.Stderr, "invalid --transport %q (expected \"stdio\" or \"http\")\n", transport)
		os.Exit(1)
	}
	authMode, err := mcpserver.ParseAuthMode(authRaw)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}

	// OIDC configuration is only meaningful in auth=oidc mode.
	var oidcCfgPtr *mcpserver.OIDCConfig
	if authMode == mcpserver.AuthOIDC {
		if oidcCfg.IssuerURL == "" || oidcCfg.Audience == "" {
			fmt.Fprintln(os.Stderr, "auth=oidc requires --oidc-issuer-url and --oidc-audience")
			os.Exit(1)
		}
		if *caFile != "" {
			caPEM, err := os.ReadFile(*caFile)
			if err != nil {
				fmt.Fprintf(os.Stderr, "reading --oidc-ca-file: %v\n", err)
				os.Exit(1)
			}
			oidcCfg.CABundle = caPEM
		}
		oidcCfgPtr = &oidcCfg
	}

	// stdio: logs on stderr (stdout is the MCP protocol).
	// http: logs on stdout (container log collection).
	logger := zap.New(zap.UseFlagOptions(&opts))
	logf.SetLogger(logger)
	log := logger.WithName("mcp-server")

	mcpserver.SetVersion(mcpVersion)

	// controller-runtime registers the --kubeconfig flag; read its value
	// after Parse. Comma-separated paths enable multi-cluster mode (one
	// mono-context kubeconfig per target cluster; the context name is the
	// cluster name). Empty selects the ambient credentials.
	var kubeconfigs []string
	if f := flag.Lookup("kubeconfig"); f != nil {
		kubeconfigs = mcpserver.SplitKubeconfigPaths(f.Value.String())
	}
	if len(kubeconfigs) > 1 && authMode == mcpserver.AuthTokenReview {
		fmt.Fprintln(os.Stderr, "auth=tokenreview only supports a single cluster; use --auth=oidc or --auth=none for multi-cluster deployments")
		os.Exit(1)
	}

	clusters, err := mcpserver.NewKubeconfigClusterSet(kubeconfigs)
	if err != nil {
		log.Error(err, "unable to build Kubernetes clients")
		os.Exit(1)
	}
	log.Info("kubernetes clusters configured", "names", clusters.Names())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch transport {
	case "stdio":
		if err := mcpserver.Run(ctx, clusters, namespace); err != nil {
			log.Error(err, "MCP server exited with error")
			os.Exit(1)
		}
	case "http":
		if err := mcpserver.RunHTTP(ctx, httpAddr, authMode, clusters, namespace, oidcCfgPtr); err != nil {
			log.Error(err, "MCP server exited with error")
			os.Exit(1)
		}
	}
}
