package httpapi

import (
	"context"
	"net/url"
	"sort"
	"strings"

	"git.juzo.io/juzo/hashi/internal/httpapi/gen"
	"git.juzo.io/juzo/hashi/internal/pq"
)

// GetConnectionsPostQuantum lists the outbound connections whose last handshake Hashi saw (invariant 23). Sign-in
// requests are recorded by host; each provider takes its issuer host's entry.
func (s *Server) GetConnectionsPostQuantum(ctx context.Context, _ gen.GetConnectionsPostQuantumRequestObject) (gen.GetConnectionsPostQuantumResponseObject, error) {
	seen := s.PQ.All()
	out := gen.GetConnectionsPostQuantum200JSONResponse{Connections: []struct {
		Key         string `json:"key"`
		PostQuantum bool   `json:"post_quantum"`
	}{}}
	add := func(k string, v bool) {
		out.Connections = append(out.Connections, struct {
			Key         string `json:"key"`
			PostQuantum bool   `json:"post_quantum"`
		}{k, v})
	}
	for k, v := range seen {
		if !strings.HasPrefix(k, pq.KeySignInHost) {
			add(k, v)
		}
	}
	rows, err := s.Store.R.ListOIDCProviders(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range rows {
		u, err := url.Parse(p.Issuer)
		if err != nil {
			continue
		}
		if v, ok := seen[pq.KeySignInHost+u.Hostname()]; ok {
			add("signin:"+p.ID, v)
		}
	}
	sort.Slice(out.Connections, func(i, j int) bool { return out.Connections[i].Key < out.Connections[j].Key })
	return out, nil
}
