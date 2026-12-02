package httpapi

import (
	"context"
	"fmt"
	"net/http"

	"git.juzo.io/juzo/hashi/internal/firewall"
	"git.juzo.io/juzo/hashi/internal/httpapi/gen"
	"git.juzo.io/juzo/hashi/internal/scripts"
)

// hostUnreachable answers a login removal or host delete whose host Hashi couldn't clear: the admin decides whether the
// files may stay on it (09 §1).
func hostUnreachable(name string, err error) *Problem {
	return &Problem{Type: "/problems/host-unreachable", Title: "Host unreachable", Status: http.StatusConflict,
		Detail: fmt.Sprintf("%s: scripts not removed (%v)", name, err)}
}

// takeScriptsOff runs before a host's login goes or the host is deleted (09 §1): open script plans for it are dropped,
// Hashi's files come off it over SSH, and the host leaves every script's list. An unreachable host stops here unless
// force is set; then the files stay and the audit says so.
func (s *Server) takeScriptsOff(ctx context.Context, hostID string, force bool) (filesLeft bool, err error) {
	ri := info(ctx)
	row, err := s.Store.R.GetFirewallHost(ctx, hostID)
	if err != nil {
		return false, notFound("No such firewall host.")
	}
	if s.Scripts == nil {
		return false, nil
	}
	if s.Sync != nil {
		if open, err := s.Sync.Open(ctx); err == nil {
			for _, p := range open {
				if p.Subsystem == scripts.Subsystem && p.Target == hostID {
					_ = s.Sync.Discard(ctx, p.ID, s.actor(ri), ri.ipString())
				}
			}
		}
	}
	if scripts.Eligible(row) {
		if err := s.Scripts.Clear(ctx, hostID); err != nil {
			if !force {
				return false, hostUnreachable(row.Name, err)
			}
			filesLeft = true
		}
	}
	return filesLeft, s.Scripts.Detach(ctx, s.actor(ri), ri.ipString(), hostID, filesLeft)
}

func (s *Server) GetFirewallHostScriptImpact(ctx context.Context, req gen.GetFirewallHostScriptImpactRequestObject) (gen.GetFirewallHostScriptImpactResponseObject, error) {
	if _, err := s.Store.R.GetFirewallHost(ctx, req.Id); err != nil {
		return nil, notFound("No such firewall host.")
	}
	imp, err := s.Scripts.Impacts(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	out := gen.ScriptImpactList{Scripts: []struct {
		Effect gen.ScriptImpactListScriptsEffect `json:"effect"`
		Id     string                            `json:"id"`
		Name   string                            `json:"name"`
	}{}}
	for _, i := range imp {
		out.Scripts = append(out.Scripts, struct {
			Effect gen.ScriptImpactListScriptsEffect `json:"effect"`
			Id     string                            `json:"id"`
			Name   string                            `json:"name"`
		}{Effect: gen.ScriptImpactListScriptsEffect(i.Effect), Id: i.ID, Name: i.Name})
	}
	return gen.GetFirewallHostScriptImpact200JSONResponse(out), nil
}

func (s *Server) RemoveFirewallHostLogin(ctx context.Context, req gen.RemoveFirewallHostLoginRequestObject) (gen.RemoveFirewallHostLoginResponseObject, error) {
	ri := info(ctx)
	row, err := s.Store.R.GetFirewallHost(ctx, req.Id)
	if err != nil {
		return nil, firewallError(err)
	}
	if row.EdgeMode != firewall.ModeExternalNAT {
		return nil, invalid("Hashi manages this host's firewall over its login")
	}
	left, err := s.takeScriptsOff(ctx, req.Id, req.Params.Force != nil && *req.Params.Force)
	if err != nil {
		return nil, err
	}
	if err := s.Firewall.RemoveLogin(ctx, s.actor(ri), ri.ipString(), req.Id, left); err != nil {
		return nil, firewallError(err)
	}
	if row, err = s.Store.R.GetFirewallHost(ctx, req.Id); err != nil {
		return nil, err
	}
	return gen.RemoveFirewallHostLogin200JSONResponse(firewallBody(row)), nil
}
